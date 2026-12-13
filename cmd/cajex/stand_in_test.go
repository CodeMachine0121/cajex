package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

// standInScript stands in for Claude Code in these tests: it drops what Cajex frames a Claude Code launch with (its
// launch files, level, model and, after "--", the task) and runs what is left, so "claude sleep 30" runs "sleep 30";
// with nothing left it waits.
const standInScript = `#!/bin/sh
n=$#
i=0
while [ "$i" -lt "$n" ]; do
  a=$1; shift; i=$((i+1))
  case "$a" in
    --mcp-config|--settings|--permission-mode|--model|--session-id|--resume) shift; i=$((i+1)) ;;
    --) while [ "$i" -lt "$n" ]; do shift; i=$((i+1)); done ;;
    *) set -- "$@" "$a" ;;
  esac
done
[ "$#" -gt 0 ] && exec "$@"
exec sleep 300
`

// standInProgram writes the stand-in as a program called claude and returns the Daemon options that make it Claude
// Code's place.
func standInProgram(t *testing.T) []string {
	t.Helper()
	program := filepath.Join(t.TempDir(), "claude")
	require.NoError(t, os.WriteFile(program, []byte(standInScript), 0o700)) // #nosec G306 -- a program the test runs
	return []string{"--program-path", "claude-code=" + program}
}

// writeTestScript writes a shell script into t.TempDir() so tests run "sh <script>" without passing "-c", which
// Claude Code's proxy strips as its own "--continue" switch.
func writeTestScript(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "script.sh")
	require.NoError(t, os.WriteFile(path, []byte(body+"\n"), 0o600))
	return path
}
