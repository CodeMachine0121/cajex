package settingsfile

import (
	"fmt"
	"io"
	"os"
	"syscall"
)

// maximumFileBytes is the largest file Content reads.
const maximumFileBytes = 1 << 20

// File is the path of a small file that whoever can write to its folder may have replaced by anything.
type File string

// Content reads the file, through a link too. Only a regular file of at most 1 MiB is read, and nothing it may be
// instead (a pipe, a device) keeps the caller waiting; anything else is a wrapped ErrUnavailable.
func (f File) Content() ([]byte, error) {
	// Without O_NONBLOCK, opening a pipe waits for its writer.
	file, err := os.OpenFile(string(f), os.O_RDONLY|syscall.O_NONBLOCK, 0) // #nosec G304 -- only read, and only when small and regular
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	defer func() { _ = file.Close() }()
	// The opened file is asked, not its path: the path may lead elsewhere by now.
	info, err := file.Stat()
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%w: %s is not a regular file", ErrUnavailable, string(f))
	}
	// The file may grow while it is read, so what is read is bounded, not what it says its size is.
	content, err := io.ReadAll(io.LimitReader(file, maximumFileBytes+1))
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	if len(content) > maximumFileBytes {
		return nil, fmt.Errorf("%w: %s is larger than %d bytes", ErrUnavailable, string(f), maximumFileBytes)
	}
	return content, nil
}
