//go:build acceptance

package acceptance

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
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
	if err := os.Setenv("STAND_IN_CODEX_SERVER", filepath.Join(WakeProgramsDir, "codex")); err != nil {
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
	if err := os.WriteFile(filepath.Join(bin, "claude"), []byte(standInClaudeScript), 0o700); err != nil { // #nosec G306 -- a program the tests run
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

// standInCodexHosted makes a shell stand-in for Codex work both started directly and as one of the two programs of
// Cajex's Codex host: it plays the private server ("codex app-server --listen unix://<socket>") with ./standin, and as
// the screen it drops "--remote unix://<socket>", so that what is left is what Codex is given either way. It also tells
// its version, which is no start of an agent. For every other program it does nothing.
const standInCodexHosted = `if [ "$(basename "$0")" = codex ]; then
  case " $* " in
    *" --version "*) echo "codex-cli 0.150.0"; exit 0 ;;
    *" app-server "*) exec "$STAND_IN_CODEX_SERVER" "$@" ;;
  esac
  n=$#
  i=0
  while [ "$i" -lt "$n" ]; do
    a=$1; shift; i=$((i+1))
    case "$a" in
      --remote) shift; i=$((i+1)) ;;
      --remote=*) ;;
      *) set -- "$@" "$a" ;;
    esac
  done
fi
`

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
var standInClaudeScript = "#!/bin/sh\n" + standInFraming
