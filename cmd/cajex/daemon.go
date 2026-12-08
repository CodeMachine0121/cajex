package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"gorm.io/gorm"

	"github.com/CodeMachine0121/cajex/internal/daemon"
	"github.com/CodeMachine0121/cajex/internal/health"
	"github.com/CodeMachine0121/cajex/internal/infrastructure/git"
	"github.com/CodeMachine0121/cajex/internal/infrastructure/sqlite"
	"github.com/CodeMachine0121/cajex/internal/infrastructure/uds"
	"github.com/CodeMachine0121/cajex/internal/project"
)

// registerFeatures is the only place features are wired: one statement per feature.
func registerFeatures(mux *http.ServeMux, store *gorm.DB, programVersion string) error {
	health.Register(mux, health.Deps{Version: programVersion})

	projectRepository, err := sqlite.NewProjectRepository(store)
	if err != nil {
		return err
	}
	project.Register(mux, project.Deps{ProjectRepository: projectRepository, RepositoryProxy: git.NewRepositoryProxy()})
	return nil
}

// runDaemon owns the home folder, serves the features on the private socket until stopped, and returns the exit code.
func runDaemon(args []string, stderr io.Writer) int {
	flags := flag.NewFlagSet("cajex daemon", flag.ContinueOnError)
	flags.SetOutput(stderr)
	chosenHome := flags.String("home", "", "Cajex home folder (default $CAJEX_HOME, else ~/.cajex)")
	chosenDatabase := flags.String("database", "", "record store location (default $CAJEX_DATABASE, else <home>/cajex.db)")
	if err := flags.Parse(args); err != nil {
		return 2
	}
	logger := slog.New(slog.NewTextHandler(stderr, nil))

	userHome, err := os.UserHomeDir()
	if err != nil && *chosenHome == "" && os.Getenv("CAJEX_HOME") == "" {
		_, _ = fmt.Fprintf(stderr, "cajex daemon: cannot find the user's home folder: %v\n", err)
		return 1
	}
	home := daemon.NewHomeDomain(*chosenHome, os.Getenv("CAJEX_HOME"), userHome)
	if err := os.MkdirAll(home.Directory(), 0o700); err != nil {
		_, _ = fmt.Fprintf(stderr, "cajex daemon: cannot create home %s: %v\n", home.Directory(), err)
		return 1
	}
	if err := os.Chmod(home.Directory(), 0o700); err != nil {
		_, _ = fmt.Fprintf(stderr, "cajex daemon: cannot restrict home %s: %v\n", home.Directory(), err)
		return 1
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	listener, err := uds.Listen(home.SocketPath(), home.LockPath())
	if errors.Is(err, uds.ErrAlreadyRunning) {
		_, _ = fmt.Fprintf(stderr, "cajex daemon: %v (home %s)\n", err, home.Directory())
		return 1
	}
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "cajex daemon: %v\n", err)
		return 1
	}
	defer func() { _ = listener.Close() }()

	store, err := sqlite.Open(home.DatabaseDsn(*chosenDatabase, os.Getenv("CAJEX_DATABASE")))
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "cajex daemon: %v\n", err)
		return 1
	}
	defer func() {
		if sqlDB, err := store.DB(); err == nil {
			_ = sqlDB.Close()
		}
	}()

	mux := http.NewServeMux()
	if err := registerFeatures(mux, store, version); err != nil {
		_, _ = fmt.Fprintf(stderr, "cajex daemon: %v\n", err)
		return 1
	}

	logger.Info("cajex daemon listening on " + home.SocketPath())
	if err := uds.Serve(ctx, listener.NetListener(), mux); err != nil {
		_, _ = fmt.Fprintf(stderr, "cajex daemon: %v\n", err)
		return 1
	}
	return 0
}
