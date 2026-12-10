package project

// skippedFolderNames are folders that hold installed dependencies or build output, never a Project Repository.
var skippedFolderNames = []string{"node_modules", "bower_components", "vendor", "venv", "__pycache__", "target", "Pods"}

// RepositorySearchVo is how the repositories of a Project are searched for: from StartFolder down, never into a
// hidden folder (leading ".") or a folder named in SkippedNames, never into ExcludedFolder (the Worktree Home), never
// inside a repository already found, and never through a link.
type RepositorySearchVo struct {
	StartFolder    string
	SkippedNames   []string
	ExcludedFolder string
}

// NewRepositorySearchVo is the search of the folder that keeps worktrees out.
func NewRepositorySearchVo(startFolder, worktreeHome string) RepositorySearchVo {
	return RepositorySearchVo{StartFolder: startFolder, SkippedNames: append([]string(nil), skippedFolderNames...), ExcludedFolder: worktreeHome}
}
