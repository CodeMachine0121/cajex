package settingsfile

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

const (
	ownerOnlyMode  = 0o600
	ownerOnlyTree  = 0o700
	temporaryInfix = ".cajex-"
)

// settingsCopy is a settings file as an edit found it.
type settingsCopy struct {
	// path is where the file is looked for, target the file itself: path may be a link, kept with the Developer's other
	// settings, and a change goes to the file it names.
	path   string
	target string
	// content is nil for a file that is still to be created.
	content []byte
	mode    fs.FileMode
}

// newSettingsCopy reads the file. One that may be created gets its folder when it is missing.
func newSettingsCopy(file JSONFile) (settingsCopy, error) {
	target, err := filepath.EvalSymlinks(file.path)
	if errors.Is(err, fs.ErrNotExist) && file.createMissing {
		if err := os.MkdirAll(filepath.Dir(file.path), ownerOnlyTree); err != nil {
			return settingsCopy{}, fmt.Errorf("%w: %w", ErrUnavailable, err)
		}
		return settingsCopy{path: file.path, target: file.path, mode: ownerOnlyMode}, nil
	}
	if err != nil {
		return settingsCopy{}, fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	content, readErr := os.ReadFile(target) // #nosec G304 -- an Agent Program's own settings file, found from the user's home
	info, statErr := os.Stat(target)
	if err := errors.Join(readErr, statErr); err != nil {
		return settingsCopy{}, fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	return settingsCopy{path: file.path, target: target, content: content, mode: info.Mode().Perm()}, nil
}

// BackUp keeps the content beside the file, owner-only, unless the file is new or a backup is already there.
func (c settingsCopy) BackUp() error {
	if c.content == nil {
		return nil
	}
	backup, err := os.OpenFile(c.path+BackupSuffix, os.O_WRONLY|os.O_CREATE|os.O_EXCL, ownerOnlyMode)
	if errors.Is(err, fs.ErrExist) {
		// The file as it was before Cajex's first change is already kept.
		return nil
	}
	if err != nil {
		return fmt.Errorf("back up %s: %w", c.path, err)
	}
	_, writeErr := backup.Write(c.content)
	if err := errors.Join(writeErr, backup.Close()); err != nil {
		return fmt.Errorf("back up %s: %w", c.path, err)
	}
	return nil
}

// Replace puts the new content in the file's place in one rename, once it reached the disk, keeping the mode.
func (c settingsCopy) Replace(content []byte) error {
	temporary, err := os.CreateTemp(filepath.Dir(c.target), filepath.Base(c.target)+temporaryInfix)
	if err != nil {
		return fmt.Errorf("write %s: %w", c.path, err)
	}
	defer func() { _ = os.Remove(temporary.Name()) }()
	_, writeErr := temporary.Write(content)
	if err := errors.Join(writeErr, temporary.Chmod(c.mode), temporary.Sync(), temporary.Close()); err != nil {
		return fmt.Errorf("write %s: %w", c.path, err)
	}
	if err := os.Rename(temporary.Name(), c.target); err != nil {
		return fmt.Errorf("write %s: %w", c.path, err)
	}
	return nil
}
