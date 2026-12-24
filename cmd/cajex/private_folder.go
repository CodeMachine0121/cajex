package main

import (
	"fmt"
	"os"
	"path/filepath"
)

// privateFolder is a folder the Daemon keeps something in.
type privateFolder struct {
	// label is what an error calls the folder.
	label string
	path  string
	// ownerOnly takes everyone else's access away when the folder already exists; one the Developer chose may be theirs
	// to share.
	ownerOnly bool
}

// Make creates the folder, for its owner only, when it is missing.
func (f privateFolder) Make() error {
	if err := os.MkdirAll(f.path, 0o700); err != nil {
		return fmt.Errorf("cannot create %s %s: %w", f.label, f.path, err)
	}
	if !f.ownerOnly {
		return nil
	}
	if err := os.Chmod(f.path, 0o700); err != nil { // #nosec G302 -- a directory needs the execute bit; 0700 is owner-only
		return fmt.Errorf("cannot restrict %s %s: %w", f.label, f.path, err)
	}
	return nil
}

// MakeResolved creates the folder, whose place has to be absolute, and returns the place with links resolved.
func (f privateFolder) MakeResolved() (string, error) {
	if !filepath.IsAbs(f.path) {
		return "", fmt.Errorf("%s %s must be an absolute path", f.label, f.path)
	}
	if err := f.Make(); err != nil {
		return "", err
	}
	resolved, err := filepath.EvalSymlinks(f.path)
	if err != nil {
		return "", fmt.Errorf("cannot resolve %s %s: %w", f.label, f.path, err)
	}
	return resolved, nil
}
