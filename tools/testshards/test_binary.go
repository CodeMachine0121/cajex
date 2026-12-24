package main

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// testBinary is the compiled tests of one package.
type testBinary struct {
	path string
	// directory is the folder of the package, where go test runs its tests too.
	directory string
}

// newTestBinary compiles the tests of the package into the folder.
func newTestBinary(packagePath, tags string, detectsRaces bool, folder string) (testBinary, error) {
	directory, err := exec.Command("go", "list", "-tags", tags, "-f", "{{.Dir}}", packagePath).CombinedOutput()
	if err != nil {
		return testBinary{}, fmt.Errorf("find %s: %w\n%s", packagePath, err, directory)
	}
	binary := testBinary{path: filepath.Join(folder, "package.test"), directory: strings.TrimSpace(string(directory))}
	arguments := []string{"test", "-c", "-tags", tags, "-o", binary.path}
	if detectsRaces {
		arguments = append(arguments, "-race")
	}
	if output, err := exec.Command("go", append(arguments, packagePath)...).CombinedOutput(); err != nil {
		return testBinary{}, fmt.Errorf("build the tests of %s: %w\n%s", packagePath, err, output)
	}
	return binary, nil
}

// Tests are the names of everything go test runs in the package, in the order of its files.
func (b testBinary) Tests() ([]string, error) {
	list := exec.Command(b.path, "-test.list", ".")
	list.Dir = b.directory
	output, err := list.Output()
	if err != nil {
		return nil, fmt.Errorf("list the tests: %w", err)
	}
	var names []string
	for name := range strings.Lines(string(output)) {
		if !strings.HasPrefix(name, "Benchmark") {
			names = append(names, strings.TrimSpace(name))
		}
	}
	if len(names) == 0 {
		return nil, fmt.Errorf("%s has no tests", b.directory)
	}
	return names, nil
}

// Run runs the named tests and returns what they printed.
func (b testBinary) Run(names []string, timeout time.Duration) (string, error) {
	run := exec.Command(b.path, "-test.run", "^("+strings.Join(names, "|")+")$", "-test.timeout", timeout.String())
	run.Dir = b.directory
	output, err := run.CombinedOutput()
	return string(output), err
}
