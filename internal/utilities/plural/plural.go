// Package plural words a number of things.
package plural

import "fmt"

// Count is the number with the word for what is counted, one or many: "1 file changed", "2 files changed".
func Count(count int, one, many string) string {
	if count == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", count, many)
}
