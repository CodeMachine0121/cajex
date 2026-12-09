// Package filesystem touches files on the local disk for the features that need owner-only content.
package filesystem

import (
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

const (
	privateDirectoryMode = 0o700
	privateFileMode      = 0o600
	secretBytes          = 32
)

// PrivateFileProxy implements orchestrator.IPrivateFileProxy: every file it writes is readable by the owner only.
type PrivateFileProxy struct{}

// NewPrivateFileProxy creates the proxy.
func NewPrivateFileProxy() *PrivateFileProxy {
	return &PrivateFileProxy{}
}

// WriteFile replaces the file with the content, creating its folders (owner-only) when needed.
func (p *PrivateFileProxy) WriteFile(path string, content []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), privateDirectoryMode); err != nil {
		return fmt.Errorf("create folder for %s: %w", path, err)
	}
	// Writing to a sibling and renaming keeps a reader from ever seeing half a file, and gives the file the owner-only
	// mode even when an older, looser file was there.
	temporary, err := os.CreateTemp(filepath.Dir(path), ".private-*")
	if err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	defer func() { _ = os.Remove(temporary.Name()) }()
	if err := temporary.Chmod(privateFileMode); err != nil {
		_ = temporary.Close()
		return fmt.Errorf("write %s: %w", path, err)
	}
	if _, err := temporary.Write(content); err != nil {
		_ = temporary.Close()
		return fmt.Errorf("write %s: %w", path, err)
	}
	if err := temporary.Close(); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	if err := os.Rename(temporary.Name(), path); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	return nil
}

// ReadOrCreateSecret returns the secret kept at path; when there is none, 32 random bytes are created and kept.
// An existing file is tightened to owner-only.
func (p *PrivateFileProxy) ReadOrCreateSecret(path string) ([]byte, error) {
	content, err := os.ReadFile(path) // #nosec G304 -- the secret path is derived from the daemon home, not from a request
	if errors.Is(err, os.ErrNotExist) {
		secret := make([]byte, secretBytes)
		if _, err := rand.Read(secret); err != nil {
			return nil, fmt.Errorf("create secret: %w", err)
		}
		return secret, p.WriteFile(path, secret)
	}
	if err != nil {
		return nil, fmt.Errorf("read secret %s: %w", path, err)
	}
	if err := os.Chmod(path, privateFileMode); err != nil {
		return nil, fmt.Errorf("restrict secret %s: %w", path, err)
	}
	return content, nil
}

// RemoveDirectory deletes the folder with everything in it; a missing folder is success.
func (p *PrivateFileProxy) RemoveDirectory(path string) error {
	if err := os.RemoveAll(path); err != nil {
		return fmt.Errorf("remove %s: %w", path, err)
	}
	return nil
}
