package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"sync"
	"time"
)

// shardedRun is one call of the command: which package, how it is built, and which shards run.
type shardedRun struct {
	packagePath  string
	tags         string
	detectsRaces bool
	timeout      time.Duration
	shards       int
	// only is the one shard to run, counted from 1; 0 for all.
	only int
}

// Validate says what is wrong with the arguments.
func (r shardedRun) Validate() error {
	switch {
	case r.packagePath == "":
		return errors.New("name the package to test, for example ./test/acceptance")
	case r.shards < 1:
		return errors.New("-shards must be at least 1")
	case r.only < 0 || r.only > r.shards:
		return fmt.Errorf("-only must be between 1 and %d, or 0 for all shards", r.shards)
	}
	return nil
}

// Run builds the tests once, runs the shards at the same time and returns the exit code: 0 when every test passed, 1 when
// one failed, 2 when the tests could not be run.
func (r shardedRun) Run(stdout, stderr io.Writer) int {
	shards, err := r.Execute()
	if err != nil {
		_, _ = fmt.Fprintln(stderr, "testshards:", err)
		return 2
	}
	exitCode := 0
	for _, shard := range shards {
		_, _ = fmt.Fprintln(stdout, shard.Summary())
		if shard.failure != nil {
			exitCode = 1
			_, _ = fmt.Fprintf(stdout, "%s\n%v\n", shard.output, shard.failure)
		}
	}
	return exitCode
}

// Execute builds the tests and returns the shards that ran, with how each ended.
func (r shardedRun) Execute() ([]*testShard, error) {
	if err := r.Validate(); err != nil {
		return nil, err
	}
	folder, err := os.MkdirTemp("", "testshards-")
	if err != nil {
		return nil, err
	}
	defer func() { _ = os.RemoveAll(folder) }()
	binary, err := newTestBinary(r.packagePath, r.tags, r.detectsRaces, folder)
	if err != nil {
		return nil, err
	}
	names, err := binary.Tests()
	if err != nil {
		return nil, err
	}

	shards := newTestShards(names, r.shards)
	if r.only > 0 {
		shards = shards[r.only-1 : r.only]
	}
	var running sync.WaitGroup
	for _, shard := range shards {
		running.Go(func() { shard.Run(binary, r.timeout) })
	}
	running.Wait()
	return shards, nil
}
