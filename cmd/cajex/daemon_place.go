package main

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"gorm.io/gorm"

	"github.com/CodeMachine0121/cajex/internal/daemon"
	"github.com/CodeMachine0121/cajex/internal/infrastructure/sqlite"
	"github.com/CodeMachine0121/cajex/internal/infrastructure/uds"
	"github.com/CodeMachine0121/cajex/internal/job"
)

// daemonPlace is where one Daemon runs, every folder made ready.
type daemonPlace struct {
	home     daemon.HomeDomain
	userHome string
	// worktreeHome has its links resolved, and so has programPath, the running cajex program.
	worktreeHome string
	programPath  string
	// shellProgram is what every Terminal runs.
	shellProgram string
}

// newDaemonPlace finds the running program and makes the folders the settings and the environment name.
func newDaemonPlace(settings daemonSettings) (daemonPlace, error) {
	programPath, err := runningProgramPath()
	if err != nil {
		return daemonPlace{}, err
	}
	home, userHome, err := prepareHome(settings.chosenHome)
	if err != nil {
		return daemonPlace{}, err
	}
	worktreeFolder, isDefault := home.WorktreeHome(settings.chosenWorktreeHome, os.Getenv("CAJEX_WORKTREE_HOME"))
	worktreeHome, err := privateFolder{label: "worktree home", path: worktreeFolder, ownerOnly: isDefault}.MakeResolved()
	if err != nil {
		return daemonPlace{}, err
	}
	return daemonPlace{
		home: home, userHome: userHome, worktreeHome: worktreeHome, programPath: programPath, shellProgram: cmp.Or(os.Getenv("SHELL"), "/bin/sh"),
	}, nil
}

// Hold takes the home for this Daemon alone and opens its record store; a home another Daemon holds is refused.
func (p daemonPlace) Hold(chosenDatabase string) (*heldHome, error) {
	listener, err := uds.Listen(p.home.SocketPath(), p.home.LockPath())
	if errors.Is(err, uds.ErrAlreadyRunning) {
		return nil, fmt.Errorf("%w (home %s)", err, p.home.Directory())
	}
	if err != nil {
		return nil, err
	}
	// Only the Daemon holding the home lock owns the snapshots: whatever a Daemon that crashed left there goes now.
	if err := os.RemoveAll(p.home.SnapshotsDirectory()); err != nil {
		_ = listener.Close()
		return nil, fmt.Errorf("cannot clear %s: %w", p.home.SnapshotsDirectory(), err)
	}
	store, err := sqlite.Open(p.home.DatabaseSource(chosenDatabase, os.Getenv("CAJEX_DATABASE")))
	if err != nil {
		_ = listener.Close()
		return nil, err
	}
	return &heldHome{listener: listener, store: store}, nil
}

// heldHome is what only the one Daemon of a home has: the socket with the home's lock, the open record store, and the
// background jobs that work on that store.
type heldHome struct {
	listener *uds.Listener
	store    *gorm.DB
	// scheduler runs the jobs until cancelJobs is called; both are nil before StartJobs.
	scheduler  *job.JobScheduler
	cancelJobs context.CancelFunc
}

// StartJobs starts the scheduler's jobs, once. They end with StopJobs, with Close, or with ctx.
func (h *heldHome) StartJobs(ctx context.Context, scheduler *job.JobScheduler) {
	jobContext, cancelJobs := context.WithCancel(ctx)
	h.scheduler, h.cancelJobs = scheduler, cancelJobs
	scheduler.Start(jobContext)
}

// StopJobs ends the background jobs and waits for them. Without running jobs it does nothing.
func (h *heldHome) StopJobs() {
	if h.scheduler == nil {
		return
	}
	h.cancelJobs()
	h.scheduler.Wait()
}

// Close ends the jobs that still run, so that none touches a closed store, closes the store, then lets the home go.
func (h *heldHome) Close() {
	h.StopJobs()
	if connection, err := h.store.DB(); err == nil {
		_ = connection.Close()
	}
	_ = h.listener.Close()
}

// runningProgramPath is the running cajex program, links resolved.
func runningProgramPath() (string, error) {
	programPath, err := os.Executable()
	if err == nil {
		programPath, err = filepath.EvalSymlinks(programPath)
	}
	if err != nil {
		return "", fmt.Errorf("cannot find the running program: %w", err)
	}
	return programPath, nil
}

// prepareHome resolves the Cajex Home (chosen, else $CAJEX_HOME, else in the user's home folder), creates it owner-only
// and returns it with the user's home folder.
func prepareHome(chosen string) (daemon.HomeDomain, string, error) {
	userHome, err := userHomeFolder()
	if err != nil && chosen == "" && os.Getenv("CAJEX_HOME") == "" {
		return daemon.HomeDomain{}, "", fmt.Errorf("cannot find the user's home folder: %w", err)
	}
	home := daemon.NewHomeDomain(chosen, os.Getenv("CAJEX_HOME"), userHome)
	if err := (privateFolder{label: "home", path: home.Directory(), ownerOnly: true}).Make(); err != nil {
		return daemon.HomeDomain{}, "", err
	}
	return home, userHome, nil
}
