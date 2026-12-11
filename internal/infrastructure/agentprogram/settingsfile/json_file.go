// Package settingsfile edits an Agent Program's own JSON settings file the way the Developer's own edits survive it.
package settingsfile

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/CodeMachine0121/cajex/internal/utilities/orderedjson"
)

const (
	// BackupSuffix names the copy of a file as it was before Cajex first changed it.
	BackupSuffix   = ".cajex-backup"
	ownerOnlyMode  = 0o600
	ownerOnlyTree  = 0o700
	temporaryInfix = ".cajex-"
	// indentation is how the programs themselves lay their files out.
	indentation = "  "
)

// ErrUnavailable says the file is missing, unreadable or not understood and was left alone.
var ErrUnavailable = errors.New("settings file unavailable")

// JSONFile is one JSON settings file of an Agent Program. It is not safe for concurrent edits: its owner serialises
// them.
type JSONFile struct {
	path string
	// createMissing makes a missing file (in a folder that exists) start as an empty object.
	createMissing bool
}

// NewJSONFile describes the file; createMissing lets an edit create a missing file, owner-only.
func NewJSONFile(path string, createMissing bool) JSONFile {
	return JSONFile{path: path, createMissing: createMissing}
}

// Edit reads the file (through a link, to the file it names), lets change decide on its top-level object and writes
// it back only when change reports a change. Before the change, the content as it was is kept in <path>.cajex-backup
// (owner-only, made once: a backup already there is the Developer's own content and is kept); the new content reaches the disk and replaces the file in one rename,
// keeping its mode. Every key and value change leaves alone keeps its place and text; only the white space between
// them is laid out again with a two-space indent. A file that is missing (unless created), unreadable or not a JSON
// object is left alone and ErrUnavailable is returned.
func (f JSONFile) Edit(change func(orderedjson.Object) (orderedjson.Object, bool, error)) error {
	// The file may be a link (kept with the Developer's other settings): the change goes to the file it names.
	target, original, mode := f.path, []byte(nil), fs.FileMode(ownerOnlyMode)
	resolved, err := filepath.EvalSymlinks(f.path)
	switch {
	case errors.Is(err, fs.ErrNotExist) && f.createMissing:
		if err := os.MkdirAll(filepath.Dir(f.path), ownerOnlyTree); err != nil {
			return fmt.Errorf("%w: %w", ErrUnavailable, err)
		}
	case err != nil:
		return fmt.Errorf("%w: %w", ErrUnavailable, err)
	default:
		target = resolved
		content, readErr := os.ReadFile(target) // #nosec G304 -- an Agent Program's own settings file, found from the user's home
		info, statErr := os.Stat(target)
		if err := errors.Join(readErr, statErr); err != nil {
			return fmt.Errorf("%w: %w", ErrUnavailable, err)
		}
		original, mode = content, info.Mode().Perm()
	}
	content := original
	if len(bytes.TrimSpace(content)) == 0 {
		content = []byte("{}")
	}
	object, err := orderedjson.NewObject(content)
	if err != nil {
		return fmt.Errorf("%w: %s is not a JSON object", ErrUnavailable, f.path)
	}
	updated, changed, err := change(object)
	if err != nil || !changed {
		return err
	}
	var laidOut bytes.Buffer
	// Every value was read or built as valid JSON, so the object always indents.
	_ = json.Indent(&laidOut, updated.Encode(), "", indentation)
	laidOut.WriteByte('\n')

	if original != nil {
		backup, err := os.OpenFile(f.path+BackupSuffix, os.O_WRONLY|os.O_CREATE|os.O_EXCL, ownerOnlyMode)
		switch {
		case errors.Is(err, fs.ErrExist):
			// The file as it was before Cajex's first change is already kept.
		case err != nil:
			return fmt.Errorf("back up %s: %w", f.path, err)
		default:
			_, writeErr := backup.Write(original)
			if err := errors.Join(writeErr, backup.Close()); err != nil {
				return fmt.Errorf("back up %s: %w", f.path, err)
			}
		}
	}
	temporary, err := os.CreateTemp(filepath.Dir(target), filepath.Base(target)+temporaryInfix)
	if err == nil {
		defer func() { _ = os.Remove(temporary.Name()) }()
		_, writeErr := temporary.Write(laidOut.Bytes())
		err = errors.Join(writeErr, temporary.Chmod(mode), temporary.Sync(), temporary.Close())
	}
	if err == nil {
		err = os.Rename(temporary.Name(), target)
	}
	if err != nil {
		return fmt.Errorf("write %s: %w", f.path, err)
	}
	return nil
}
