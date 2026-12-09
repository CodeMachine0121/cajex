//go:build acceptance

package acceptance

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestMain(m *testing.M) {
	os.Exit(run(m))
}

func run(m *testing.M) int {
	dir, err := os.MkdirTemp("", "cajex-bin-")
	if err != nil {
		fmt.Fprintln(os.Stderr, "make build dir:", err)
		return 1
	}
	defer func() { _ = os.RemoveAll(dir) }()

	BinaryPath = filepath.Join(dir, "cajex")
	build := exec.Command("go", "build", "-o", BinaryPath, "./cmd/cajex")
	build.Dir = "../.."
	if out, err := build.CombinedOutput(); err != nil {
		fmt.Fprintf(os.Stderr, "build cajex: %v\n%s", err, out)
		return 1
	}
	return m.Run()
}
