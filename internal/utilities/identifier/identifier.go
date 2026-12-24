// Package identifier makes the random identifiers of the things Cajex records.
package identifier

import (
	"crypto/rand"
	"encoding/hex"
)

// New returns the prefix followed by byteCount random bytes, two lower-case hexadecimal digits each.
func New(prefix string, byteCount int) string {
	random := make([]byte, byteCount)
	// crypto/rand.Read never fails: it fills the slice entirely or the program ends.
	_, _ = rand.Read(random)
	return prefix + hex.EncodeToString(random)
}
