package filesystem

import "os"

// FolderProxy implements agent.IFolderProxy on the local disk.
type FolderProxy struct{}

// NewFolderProxy creates the proxy.
func NewFolderProxy() *FolderProxy {
	return &FolderProxy{}
}

// Exists reports whether folder exists on disk and is a directory.
func (p *FolderProxy) Exists(folder string) bool {
	info, err := os.Stat(folder)
	return err == nil && info.IsDir()
}
