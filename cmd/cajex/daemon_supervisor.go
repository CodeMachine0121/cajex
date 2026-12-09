package main

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"syscall"
)

const (
	// supervisedEnvironment tells a Daemon that its supervisor started it; the Daemon removes it at once, so nothing it
	// starts inherits it.
	supervisedEnvironment = "CAJEX_DAEMON_SUPERVISED"
	// supervisorLinkDescriptor is the inherited end of a pipe whose other end only the supervisor holds: it reads
	// end-of-file once the supervisor is gone, however it ended.
	supervisorLinkDescriptor = 3
)

// launchDaemon runs the Daemon in this process when the process already leads its process group (an interactive
// shell's job, launchd, systemd) or was started by its supervisor. Otherwise — the foreground command of a script —
// it supervises the Daemon: the Daemon must lead its own process group so the programs it runs stay recognisable,
// which would take it out of the group the terminal sends Ctrl-C to.
func launchDaemon(args []string, stderr io.Writer) int {
	if syscall.Getpgrp() == os.Getpid() || os.Getenv(supervisedEnvironment) != "" {
		return runDaemon(args, stderr)
	}
	return superviseDaemon(args, stderr)
}

// superviseDaemon starts the Daemon as the leader of a new process group, stays in the terminal's group to pass
// Ctrl-C, terminate and hang-up on to it (a hang-up as terminate, so it stops cleanly), suspends and resumes it with
// itself on Ctrl-Z, and ends the way the Daemon ended: its exit code, or 128 plus the signal that ended it.
func superviseDaemon(args []string, stderr io.Writer) int {
	programPath, err := os.Executable()
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "cajex daemon: cannot find the running program: %v\n", err)
		return 1
	}
	linkReader, linkWriter, err := os.Pipe()
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "cajex daemon: cannot link to the daemon: %v\n", err)
		return 1
	}
	defer func() { _ = linkWriter.Close() }()
	daemon := exec.Command(programPath, append([]string{"daemon"}, args...)...) // #nosec G204 -- re-runs cajex itself with its own arguments, no shell
	daemon.Stdin, daemon.Stdout, daemon.Stderr = os.Stdin, os.Stdout, stderr
	daemon.Env = append(os.Environ(), supervisedEnvironment+"=1")
	daemon.ExtraFiles = []*os.File{linkReader}
	daemon.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}

	// Listening starts before the Daemon does, so a Ctrl-C that comes at once is passed on, not taken by this process.
	signals := make(chan os.Signal, 4)
	signal.Notify(signals, syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP, syscall.SIGTSTP, syscall.SIGCONT)
	defer signal.Stop(signals)
	if err := daemon.Start(); err != nil {
		_ = linkReader.Close()
		_, _ = fmt.Fprintf(stderr, "cajex daemon: cannot start the daemon: %v\n", err)
		return 1
	}
	_ = linkReader.Close()
	ended := make(chan struct{})
	go func() {
		_ = daemon.Wait()
		close(ended)
	}()
	for {
		select {
		case received := <-signals:
			switch received {
			case syscall.SIGHUP:
				_ = daemon.Process.Signal(syscall.SIGTERM)
			case syscall.SIGTSTP:
				// Ctrl-Z suspends the Daemon with the job, as it did when it shared the terminal's group.
				_ = daemon.Process.Signal(syscall.SIGSTOP)
				_ = syscall.Kill(os.Getpid(), syscall.SIGSTOP)
			default:
				_ = daemon.Process.Signal(received)
			}
		case <-ended:
			return exitCodeOf(daemon.ProcessState)
		}
	}
}

// exitCodeOf is the code a shell reports for the ended process: its exit code, or 128 plus the signal that ended it.
func exitCodeOf(state *os.ProcessState) int {
	if status, ok := state.Sys().(syscall.WaitStatus); ok && status.Signaled() {
		return 128 + int(status.Signal())
	}
	return state.ExitCode()
}

// takeSupervisorLink returns the link to the supervisor of a supervised Daemon, nil otherwise, and keeps both the mark
// and the link from everything the Daemon starts. A mark without an inherited pipe (one leaked into a normal start) is
// dropped, so whatever else holds that descriptor is never taken for the link.
func takeSupervisorLink() *os.File {
	if os.Getenv(supervisedEnvironment) == "" {
		return nil
	}
	_ = os.Unsetenv(supervisedEnvironment)
	var status syscall.Stat_t
	if err := syscall.Fstat(supervisorLinkDescriptor, &status); err != nil || status.Mode&syscall.S_IFMT != syscall.S_IFIFO {
		return nil
	}
	syscall.CloseOnExec(supervisorLinkDescriptor)
	return os.NewFile(supervisorLinkDescriptor, "supervisor link")
}
