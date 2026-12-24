package launch

import "path/filepath"

// Folder is the place of a folder an agent works in.
type Folder string

// Resolved is the folder with its links resolved, as programs and the Daemon see it; one that cannot be resolved stays
// as it is, for whoever uses it to refuse.
func (f Folder) Resolved() string {
	resolved, err := filepath.EvalSymlinks(string(f))
	if err != nil {
		return string(f)
	}
	return resolved
}
