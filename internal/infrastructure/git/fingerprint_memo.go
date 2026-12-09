package git

import (
	"os"
	"sync"
	"syscall"
)

// keptFingerprintCount is how many files keep a remembered fingerprint before they are all forgotten.
const keptFingerprintCount = 4096

// fileStampVo is what tells, without reading it, that a regular file is still the one that was read.
type fileStampVo struct {
	size    int64
	modTime int64
	inode   uint64
}

func stampOf(info os.FileInfo) fileStampVo {
	stamp := fileStampVo{size: info.Size(), modTime: info.ModTime().UnixNano()}
	if system, ok := info.Sys().(*syscall.Stat_t); ok {
		stamp.inode = uint64(system.Ino)
	}
	return stamp
}

type fingerprintMemo struct {
	stamp       fileStampVo
	fingerprint string
}

// fingerprintMemoStore remembers the content fingerprint of regular files by their size, modification time and inode,
// so a file that has not changed is not read again. It is safe for concurrent use.
type fingerprintMemoStore struct {
	mutex sync.Mutex
	memos map[string]fingerprintMemo
}

func newFingerprintMemoStore() *fingerprintMemoStore {
	return &fingerprintMemoStore{memos: map[string]fingerprintMemo{}}
}

// Of returns the fingerprint of the path inside the root, remembered under its absolute path. Only the content hash of
// a regular file is remembered; everything else costs no read and is worked out again.
func (s *fingerprintMemoStore) Of(root *os.Root, absolutePath, path string) string {
	info, err := root.Lstat(path)
	if err != nil || !info.Mode().IsRegular() {
		return fingerprintIn(root, path)
	}
	stamp := stampOf(info)
	s.mutex.Lock()
	remembered, found := s.memos[absolutePath]
	s.mutex.Unlock()
	if found && remembered.stamp == stamp {
		return remembered.fingerprint
	}
	fingerprint := fingerprintIn(root, path)
	if !isContentFingerprint(fingerprint) {
		return fingerprint
	}
	s.mutex.Lock()
	if len(s.memos) >= keptFingerprintCount {
		clear(s.memos)
	}
	s.memos[absolutePath] = fingerprintMemo{stamp: stamp, fingerprint: fingerprint}
	s.mutex.Unlock()
	return fingerprint
}

// isContentFingerprint tells a content hash from the named fingerprints ("unreadable", "link:…", …) of things that are
// not read.
func isContentFingerprint(fingerprint string) bool {
	return len(fingerprint) == contentFingerprintLength
}
