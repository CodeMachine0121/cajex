package pty

import (
	"errors"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CodeMachine0121/cajex/internal/agent"
)

// TestRunningProcess_HangUpEndsBackgroundJobs runs interactive shells on a real terminal: a job started with "&" must
// be gone once the shell is hung up and its terminal released.
func TestRunningProcess_HangUpEndsBackgroundJobs(t *testing.T) {
	for _, program := range []string{"/bin/sh", "/bin/bash", "/bin/zsh"} {
		t.Run(program, func(t *testing.T) {
			if _, err := exec.LookPath(program); err != nil {
				t.Skipf("%s is not installed", program)
			}
			t.Setenv("HOME", t.TempDir())
			process, err := NewProcessProxy().Start(spec(t, program))
			require.NoError(t, err)

			var mutex sync.Mutex
			var output []byte
			go func() {
				buffer := make([]byte, 4096)
				for {
					count, err := process.Read(buffer)
					mutex.Lock()
					output = append(output, buffer[:count]...)
					mutex.Unlock()
					if err != nil {
						return
					}
				}
			}()

			jobNumber := regexp.MustCompile(`JOB=(\d+)`)
			var job int
			_, err = process.Write([]byte("\rsleep 600 & echo JOB=$!\r"))
			require.NoError(t, err)
			require.Eventually(t, func() bool {
				mutex.Lock()
				defer mutex.Unlock()
				found := jobNumber.FindSubmatch(output)
				if found == nil {
					return false
				}
				job, _ = strconv.Atoi(string(found[1]))
				return job > 0
			}, 15*time.Second, 100*time.Millisecond, "the shell never started the background job")
			require.NoError(t, syscall.Kill(job, 0), "the job is running")
			t.Cleanup(func() { _ = syscall.Kill(job, syscall.SIGKILL) })
			// The hang-up must find a settled shell and a job that already runs sleep: "$!" is printed as soon as the
			// shell forked, while the child may still run the shell's own code (and its hang-up handler) before exec, and
			// a hang-up caught there is lost. So wait until the shell answers the next command at its prompt, and until
			// the job's process is sleep itself.
			_, err = process.Write([]byte("echo READY_$((40+2))\r"))
			require.NoError(t, err)
			require.Eventually(t, func() bool {
				mutex.Lock()
				defer mutex.Unlock()
				return strings.Contains(string(output), "READY_42")
			}, 15*time.Second, 50*time.Millisecond, "the shell never came back to its prompt")
			require.Eventually(t, func() bool {
				name, err := exec.Command("ps", "-o", "comm=", "-p", strconv.Itoa(job)).Output()
				return err == nil && filepath.Base(strings.TrimSpace(string(name))) == "sleep"
			}, 15*time.Second, 50*time.Millisecond, "the job never became sleep")

			require.NoError(t, process.Signal(agent.ProcessSignalHangUp))
			exited := make(chan struct{})
			go func() {
				process.Wait()
				_ = process.Close()
				close(exited)
			}()

			select {
			case <-exited:
			case <-time.After(10 * time.Second):
				t.Fatal("the shell did not end after the hang-up")
			}
			assert.Eventually(t, func() bool { return errors.Is(syscall.Kill(job, 0), syscall.ESRCH) }, 5*time.Second, 20*time.Millisecond,
				"the background job outlived its shell")
		})
	}
}
