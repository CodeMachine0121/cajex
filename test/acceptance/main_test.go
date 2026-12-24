//go:build acceptance

package acceptance

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"syscall"
	"testing"

	"github.com/stretchr/testify/require"
)

// ScriptDir holds the shell scripts agents of the suite run as "sh <file>"; it is removed with the built binary.
var ScriptDir string

// WakeProgramsDir holds the stand-in Agent Programs of the Agent Wake tests under their usual names.
var WakeProgramsDir string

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
	ScriptDir = filepath.Join(dir, "scripts")
	if err := os.MkdirAll(ScriptDir, 0o700); err != nil {
		fmt.Fprintln(os.Stderr, "make script dir:", err)
		return 1
	}
	build := exec.Command("go", "build", "-o", BinaryPath, "./cmd/cajex")
	build.Dir = "../.."
	if out, err := build.CombinedOutput(); err != nil {
		fmt.Fprintf(os.Stderr, "build cajex: %v\n%s", err, out)
		return 1
	}
	// Built before HOME moves, so that the build cache is found.
	WakeProgramsDir = filepath.Join(dir, "wake-programs")
	if err := buildWakePrograms(WakeProgramsDir); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	restore, err := isolateUserFiles(dir)
	if err != nil {
		fmt.Fprintln(os.Stderr, "isolate the user's files:", err)
		return 1
	}
	defer restore()
	return m.Run()
}

// buildWakePrograms builds the stand-in of ./standin once and puts a copy under each program's usual name: Cajex tells
// an agent's own program from others by its executable, so each needs a file of its own.
func buildWakePrograms(dir string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	built := filepath.Join(dir, "standin")
	if out, err := exec.Command("go", "build", "-tags", "acceptance", "-o", built, "./standin").CombinedOutput(); err != nil { // #nosec G204 -- fixed arguments
		return fmt.Errorf("build the stand-in programs: %w\n%s", err, out)
	}
	content, err := os.ReadFile(built) // #nosec G304 -- the file just built
	if err != nil {
		return err
	}
	for _, name := range []string{"claude", "codex", "opencode", "junie", "agy"} {
		if err := os.WriteFile(filepath.Join(dir, name), content, 0o700); err != nil { // #nosec G306 -- a program the tests run
			return err
		}
	}
	return os.Remove(built)
}

// isolateUserFiles points every place an Agent Program keeps its own settings (HOME, CODEX_HOME, JUNIE_HOME,
// XDG_CONFIG_HOME) at a throwaway folder, so no test can touch the Developer's real ~/.claude*, ~/.codex, ~/.gemini,
// ~/.junie or ~/.config/opencode, and puts the stand-in Claude Code first on PATH.
func isolateUserFiles(dir string) (func(), error) {
	home, bin := filepath.Join(dir, "home"), filepath.Join(dir, "stand-ins")
	for _, folder := range []string{home, bin} {
		if err := os.MkdirAll(folder, 0o700); err != nil {
			return nil, err
		}
	}
	if err := placeStandIn(filepath.Join(bin, "claude"), standInClaudeScript); err != nil {
		return nil, err
	}
	previous := map[string]string{}
	for name, value := range map[string]string{
		"HOME": home, "CODEX_HOME": filepath.Join(home, ".codex"), "JUNIE_HOME": filepath.Join(home, ".junie"),
		"XDG_CONFIG_HOME": filepath.Join(home, ".config"), "PATH": bin + string(os.PathListSeparator) + os.Getenv("PATH"),
	} {
		previous[name] = os.Getenv(name)
		if err := os.Setenv(name, value); err != nil {
			return nil, err
		}
	}
	return func() {
		for name, value := range previous {
			_ = os.Setenv(name, value)
		}
	}, nil
}

// standInVersion makes a shell stand-in tell its version and end when it is asked for it: that is no start of an agent.
const standInVersion = `if [ "$*" = --version ]; then echo "2.99.0"; exit 0; fi
`

// startedStandIns holds, for each script, the function that returns the one file of this run with that script.
var startedStandIns sync.Map

// startedStandIn returns a file with the script that was started once already. macOS checks each new program file at its
// first start, one at a time for the whole machine, so a test that starts a new file may wait for many seconds. The script
// has to begin with standInVersion's answer. The file is read-only, because every test links to it.
func startedStandIn(script string) (string, error) {
	write := func() (string, error) {
		folder, err := os.MkdirTemp(ScriptDir, "stand-in-")
		if err != nil {
			return "", err
		}
		program := filepath.Join(folder, "program")
		// Linux refuses to start a file that is still open for writing, also in a program another test starts meanwhile.
		syscall.ForkLock.RLock()
		err = os.WriteFile(program, []byte(script), 0o500) // #nosec G306 -- a program the tests run
		syscall.ForkLock.RUnlock()
		if err != nil {
			return "", err
		}
		if out, err := exec.Command(program, "--version").CombinedOutput(); err != nil { // #nosec G204 -- the stand-in just written
			return "", fmt.Errorf("start the stand-in program once: %w\n%s", err, out)
		}
		return program, nil
	}
	once, _ := startedStandIns.LoadOrStore(script, sync.OnceValues(write))
	return once.(func() (string, error))()
}

// placeStandIn puts the program with the script at place, as a hard link: macOS does not check a link to a file it knows.
func placeStandIn(place, script string) error {
	program, err := startedStandIn(script)
	if err != nil {
		return err
	}
	return os.Link(program, place)
}

// breakStandIn replaces the program at place with one that cannot be started, because its interpreter does not exist.
func breakStandIn(t *testing.T, place string) {
	t.Helper()
	// Removed first: the file is shared with other tests, only the link is this test's own.
	require.NoError(t, os.Remove(place))
	require.NoError(t, os.WriteFile(place, []byte("#!/nonexistent/interpreter\n"), 0o700)) // #nosec G306 -- a program the test runs
}

// writeStandIn makes a shell script the program at place. Codex runs its hooks in two programs beneath Cajex's host and
// is known there by its executable, which for a script is the shell. So "codex" is ./standin, which runs the script
// beside it beneath itself; it is a file of its own, because a program is told from others by its executable.
func writeStandIn(t *testing.T, place, script string) {
	t.Helper()
	if filepath.Base(place) != "codex" {
		require.NoError(t, placeStandIn(place, script))
		return
	}
	require.NoError(t, os.WriteFile(place+".script", []byte(script), 0o600))
	program, err := os.ReadFile(filepath.Join(WakeProgramsDir, "codex")) // #nosec G304 -- the stand-in just built
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(place, program, 0o700)) // #nosec G306 -- a program the test runs
}

// standInFramingThen drops what Cajex frames a Claude Code launch with (launch files, level, model, conversation and,
// after "--", the task) and runs what is left, so an agent started as "claude sleep 30" runs "sleep 30"; with nothing left, or only
// the Developer's extra options, it runs idle instead.
func standInFramingThen(idle string) string {
	return `n=$#
i=0
while [ "$i" -lt "$n" ]; do
  a=$1; shift; i=$((i+1))
  case "$a" in
    --mcp-config|--settings|--permission-mode|--model|--session-id|--resume) shift; i=$((i+1)) ;;
    --) while [ "$i" -lt "$n" ]; do shift; i=$((i+1)); done ;;
    *) set -- "$@" "$a" ;;
  esac
done
case "$1" in
  ""|-*)
` + idle + `
    ;;
esac
exec "$@"
`
}

// standInFraming is standInFramingThen waiting idle.
var standInFraming = standInFramingThen("exec sleep 300")

// standInClaudeScript is the Claude Code every Daemon of the suite finds on PATH.
var standInClaudeScript = "#!/bin/sh\n" + standInVersion + standInFraming
