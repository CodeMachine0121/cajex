// Package claudecode holds the Proxies to Claude Code's own files. It is the only code that knows their layout.
package claudecode

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sync"

	"github.com/CodeMachine0121/cajex/internal/orchestrator"
	"github.com/CodeMachine0121/cajex/internal/utilities/orderedjson"
)

const (
	// configDirectoryVariable is the setting that moves Claude Code's config folder away from the user's home.
	configDirectoryVariable = "CLAUDE_CONFIG_DIR"
	configFileName          = ".claude.json"
	backupSuffix            = ".cajex-backup"
	projectsKey             = "projects"
	trustAcceptedKey        = "hasTrustDialogAccepted"
	backupFileMode          = 0o600
	temporaryFilePrefix     = configFileName + ".cajex-"
	// indentation is how Claude Code itself lays the file out.
	indentation = "  "
)

// FolderTrustProxy implements orchestrator.IFolderTrustProxy on Claude Code's user config file: a folder is trusted
// when its entry under "projects" (or the entry of a folder above it) has "hasTrustDialogAccepted": true.
type FolderTrustProxy struct {
	configDirectory string
	userHome        string
	// mutex keeps two agents starting at once from losing each other's trust mark.
	mutex sync.Mutex
}

// NewFolderTrustProxy keeps where the Daemon itself finds Claude Code's config folder: its CLAUDE_CONFIG_DIR, else
// the user's home.
func NewFolderTrustProxy(configDirectory, userHome string) *FolderTrustProxy {
	return &FolderTrustProxy{configDirectory: configDirectory, userHome: userHome}
}

// Trust marks exactly the folder (its links resolved, as Claude Code sees it) trusted in the config file the agent will
// read: the agent's own CLAUDE_CONFIG_DIR when its environment sets one, else the Daemon's, else the user's home holds
// .claude.json. Before the file changes, its content as it was is kept in <config>.cajex-backup (owner-only); the new
// content reaches the disk and replaces the file in one rename, keeping its mode. Only the folder's trust key is set:
// every other key and value keeps its place and its text, and only the white space between them is laid out again with
// Claude Code's two-space indent.
func (p *FolderTrustProxy) Trust(folder string, environment map[string]string) error {
	p.mutex.Lock()
	defer p.mutex.Unlock()
	configDirectory, chosen := environment[configDirectoryVariable]
	if !chosen {
		configDirectory = p.configDirectory
	}
	if configDirectory == "" {
		configDirectory = p.userHome
	}
	if configDirectory == "" {
		return fmt.Errorf("%w: no home folder to find Claude Code's settings in", orchestrator.ErrFolderTrustUnavailable)
	}
	configPath := filepath.Join(configDirectory, configFileName)
	if !filepath.IsAbs(folder) {
		return fmt.Errorf("%w: folder %q is not absolute", orchestrator.ErrFolderTrustUnavailable, folder)
	}
	resolved, err := filepath.EvalSymlinks(folder)
	if err != nil {
		return fmt.Errorf("%w: %w", orchestrator.ErrFolderTrustUnavailable, err)
	}
	// The file itself may be a link (kept with the Developer's other settings): the change goes to the file it names.
	// A file that is missing or cannot be read is left alone, whichever step finds it.
	configFile, resolveErr := filepath.EvalSymlinks(configPath)
	original, readErr := os.ReadFile(configFile) // #nosec G304 -- Claude Code's own config file, found from the user's home
	info, statErr := os.Stat(configFile)
	if err := errors.Join(resolveErr, readErr, statErr); err != nil {
		return fmt.Errorf("%w: %w", orchestrator.ErrFolderTrustUnavailable, err)
	}
	config, err := orderedjson.NewObject(original)
	if err != nil {
		return fmt.Errorf("%w: %s is not a JSON object", orchestrator.ErrFolderTrustUnavailable, configPath)
	}
	projects := orderedjson.Object{}
	if raw, found := config.Get(projectsKey); found {
		if projects, err = orderedjson.NewObject(raw); err != nil {
			return fmt.Errorf("%w: %s holds no folder list it understands", orchestrator.ErrFolderTrustUnavailable, configPath)
		}
	}
	for candidate := resolved; ; candidate = filepath.Dir(candidate) {
		raw, _ := projects.Get(candidate)
		if entry, err := orderedjson.NewObject(raw); err == nil && entry.HasTrue(trustAcceptedKey) {
			return nil
		}
		if filepath.Dir(candidate) == candidate {
			break
		}
	}

	// The folder's own entry keeps everything it holds; an entry that is null starts empty, anything else that is not
	// an object is not understood and left alone.
	entry := orderedjson.Object{}
	if raw, found := projects.Get(resolved); found && !bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		if entry, err = orderedjson.NewObject(raw); err != nil {
			return fmt.Errorf("%w: %s holds a folder entry it does not understand", orchestrator.ErrFolderTrustUnavailable, configPath)
		}
	}
	projects = projects.With(resolved, entry.With(trustAcceptedKey, json.RawMessage("true")).Encode())
	var updated bytes.Buffer
	// Every value was read as valid JSON, so the object always indents.
	_ = json.Indent(&updated, config.With(projectsKey, projects.Encode()).Encode(), "", indentation)
	updated.WriteByte('\n')

	// The config as it was is kept next to it: a fresh owner-only file replacing an older backup.
	backupPath := configPath + backupSuffix
	if err := os.Remove(backupPath); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("replace the backup of Claude Code's settings: %w", err)
	}
	if err := os.WriteFile(backupPath, original, backupFileMode); err != nil {
		return fmt.Errorf("back up Claude Code's settings: %w", err)
	}

	// The new content reaches the disk, then takes the file's place in one rename with the file's mode; a temporary
	// file that did not take its place is removed.
	temporary, err := os.CreateTemp(filepath.Dir(configFile), temporaryFilePrefix)
	if err == nil {
		defer func() { _ = os.Remove(temporary.Name()) }()
		_, writeErr := temporary.Write(updated.Bytes())
		err = errors.Join(writeErr, temporary.Chmod(info.Mode().Perm()), temporary.Sync(), temporary.Close())
	}
	if err == nil {
		err = os.Rename(temporary.Name(), configFile)
	}
	if err != nil {
		return fmt.Errorf("write Claude Code's settings: %w", err)
	}
	return nil
}
