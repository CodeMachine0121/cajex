package antigravity

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"

	"github.com/CodeMachine0121/cajex/internal/infrastructure/agentprogram/settingsfile"
	"github.com/CodeMachine0121/cajex/internal/orchestrator"
	"github.com/CodeMachine0121/cajex/internal/utilities/orderedjson"
)

// trustMarkVo records, in the agent's own files folder, the folder the agent's start relied on being trusted and
// whether Cajex put it in the trusted folder list (Added), so Release takes back only what Cajex added and nothing the
// Developer trusted.
type trustMarkVo struct {
	Settings string `json:"settings"`
	Folder   string `json:"folder"`
	Added    bool   `json:"added"`
}

// folderTrust is the trusted folder list of the Antigravity one agent uses, with the marks Cajex keeps of what it put
// there. Its methods read and write in several steps: the proxy holds its mutex around each.
type folderTrust struct {
	settingsPath     string
	agentFilesFolder string
	files            orchestrator.IPrivateFileProxy
}

// newFolderTrust finds the list in the home folder the agent's Antigravity uses.
func newFolderTrust(home, agentFilesFolder string, files orchestrator.IPrivateFileProxy) folderTrust {
	return folderTrust{settingsPath: filepath.Join(home, cliSettingsFile), agentFilesFolder: agentFilesFolder, files: files}
}

// Trust lists the folder, unless it is listed already, and marks for the agent whether the entry is Cajex's.
func (t folderTrust) Trust(folder string) error {
	listed := false
	err := t.edit(func(trusted []string) []string {
		listed = slices.Contains(trusted, folder)
		return trusted
	})
	if err != nil {
		return err
	}
	// Cajex owns the entry when it adds it now, or when another agent's mark (also one whose trust could not be
	// taken back) says Cajex added it. The mark is written before the entry, so whatever Cajex trusts can
	// always be taken back.
	mark := trustMarkVo{Settings: t.settingsPath, Folder: folder}
	running, notReleased := t.marksAddedFor(mark)
	mark.Added = !listed || len(running)+len(notReleased) > 0
	// A struct of strings always encodes.
	content, _ := json.Marshal(mark)
	if err := t.files.WriteFile(filepath.Join(t.agentFilesFolder, trustMarkFileName), content); err != nil {
		return err
	}
	if listed {
		return nil
	}
	return t.edit(func(trusted []string) []string { return append(trusted, folder) })
}

// TakeBack takes the mark's folder out of the list when Cajex put it there and no running agent's start relies on it,
// and then clears the marks kept for agents that could not.
func (t folderTrust) TakeBack(mark trustMarkVo) error {
	if mark.Settings != t.settingsPath {
		// The settings file is only ever found from the agent's home, never from what a file in its folder says.
		return fmt.Errorf("the agent's Antigravity settings %s are not %s", mark.Settings, t.settingsPath)
	}
	if !mark.Added {
		return nil
	}
	running, notReleased := t.marksAddedFor(mark)
	if len(running) > 0 {
		return nil
	}
	err := t.edit(func(trusted []string) []string {
		return slices.DeleteFunc(trusted, func(folder string) bool { return folder == mark.Folder })
	})
	if err != nil {
		return err
	}
	// The entry is gone: the marks of agents that could not take it back have nothing left to record.
	for _, kept := range notReleased {
		if removeErr := os.Remove(kept); removeErr != nil {
			slog.Warn("forget a trust mark that is taken back", "mark", kept, "error", removeErr)
		}
	}
	return nil
}

// marksAddedFor lists the marks of other agents, in files folders next to this agent's, that say Cajex added the same
// folder to the same settings file as wanted: those of running agents, and those kept for agents whose trust could not
// be taken back. Every agent's files folder lives in the same agent files folder.
func (t folderTrust) marksAddedFor(wanted trustMarkVo) (running, notReleased []string) {
	agentsFolder := filepath.Dir(t.agentFilesFolder)
	agents, err := os.ReadDir(agentsFolder)
	if err != nil {
		return nil, nil
	}
	for _, other := range agents {
		if other.Name() == filepath.Base(t.agentFilesFolder) {
			continue
		}
		for _, name := range []string{trustMarkFileName, failedTrustMarkFileName} {
			path := filepath.Join(agentsFolder, other.Name(), name)
			content, err := os.ReadFile(path) // #nosec G304 -- an agent files folder
			mark := trustMarkVo{}
			if err != nil || json.Unmarshal(content, &mark) != nil || !mark.Added || mark.Folder != wanted.Folder || mark.Settings != wanted.Settings {
				continue
			}
			if name == trustMarkFileName {
				running = append(running, path)
			} else {
				notReleased = append(notReleased, path)
			}
		}
	}
	return running, notReleased
}

// edit changes the list; nothing is written when it stays the same.
func (t folderTrust) edit(change func(trusted []string) []string) error {
	return settingsfile.NewJSONFile(t.settingsPath).CreatedWhenMissing().Edit(func(config orderedjson.Object) (orderedjson.Object, bool, error) {
		trusted := []string{}
		if raw, found := config.Get(trustedFoldersKey); found {
			if err := json.Unmarshal(raw, &trusted); err != nil {
				return config, false, fmt.Errorf("%w: %s holds a trusted folder list it does not understand", settingsfile.ErrUnavailable, t.settingsPath)
			}
		}
		changed := change(slices.Clone(trusted))
		if slices.Equal(changed, trusted) {
			return config, false, nil
		}
		// A list of strings always encodes.
		listed, _ := json.Marshal(changed)
		return config.With(trustedFoldersKey, listed), true, nil
	})
}
