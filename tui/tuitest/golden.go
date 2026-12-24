package tuitest

import (
	"flag"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// rewriteGolden rewrites the golden files after a wanted change of what is drawn:
//
//	go test ./tui/review -run Golden -update
var rewriteGolden = flag.Bool("update", false, "rewrite the golden files in testdata")

// AssertGolden compares what was drawn, escape sequences included, with testdata/<name>.golden of the package under
// test. The file holds every line as a quoted Go string, so that nothing in it is invisible.
func AssertGolden(t testing.TB, name, drawn string) {
	t.Helper()
	lines := strings.Split(drawn, "\n")
	for index, line := range lines {
		lines[index] = strconv.QuoteToGraphic(line)
	}
	path := filepath.Join("testdata", name+".golden")
	if *rewriteGolden {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	stored, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("no golden file, write it with -update: %v", err)
	}
	expected := strings.Split(strings.TrimSuffix(string(stored), "\n"), "\n")
	if len(expected) != len(lines) {
		t.Errorf("%s: %d lines are drawn, %d are expected", path, len(lines), len(expected))
	}
	for index := range min(len(expected), len(lines)) {
		if expected[index] != lines[index] {
			t.Errorf("%s: line %d differs\nexpected %s\ndrawn    %s", path, index+1, expected[index], lines[index])
			return
		}
	}
}
