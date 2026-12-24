package main

import (
	"bytes"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestShardedRun_Run(t *testing.T) {
	tests := []struct {
		name             string
		run              shardedRun
		expectedExitCode int
		expectedOutput   []string
		unexpectedOutput string
		expectedError    string
	}{
		{
			name:           "every shard passes",
			run:            shardedRun{packagePath: "./testdata/passing", shards: 2},
			expectedOutput: []string{"shard 1 of 2: ok, 2 test functions", "shard 2 of 2: ok, 2 test functions"},
		},
		{
			name:           "more shards than tests",
			run:            shardedRun{packagePath: "./testdata/passing", shards: 5},
			expectedOutput: []string{"shard 4 of 5: ok, 1 test function in", "shard 5 of 5: ok, 0 test functions"},
		},
		{
			name:             "a failed test fails the run and its output is shown",
			run:              shardedRun{packagePath: "./testdata/failing", shards: 3},
			expectedExitCode: 1,
			expectedOutput:   []string{"shard 1 of 3: ok", "shard 2 of 3: FAILED", "this one is wrong"},
		},
		{
			name:             "one shard runs its own tests only",
			run:              shardedRun{packagePath: "./testdata/failing", shards: 3, only: 1},
			expectedOutput:   []string{"shard 1 of 3: ok, 1 test function in"},
			unexpectedOutput: "shard 2 of 3",
		},
		{
			name:             "a package that does not exist",
			run:              shardedRun{packagePath: "./testdata/missing", shards: 2},
			expectedExitCode: 2,
			expectedError:    "./testdata/missing",
		},
		{name: "no package", run: shardedRun{shards: 2}, expectedExitCode: 2, expectedError: "name the package"},
		{name: "no shards", run: shardedRun{packagePath: "."}, expectedExitCode: 2, expectedError: "-shards must be at least 1"},
		{
			name: "a shard that does not exist", run: shardedRun{packagePath: ".", shards: 2, only: 3},
			expectedExitCode: 2, expectedError: "between 1 and 2",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.run.timeout = time.Minute
			var stdout, stderr bytes.Buffer

			exitCode := tt.run.Run(&stdout, &stderr)

			assert.Equal(t, tt.expectedExitCode, exitCode, stdout.String()+stderr.String())
			for _, expected := range tt.expectedOutput {
				assert.Contains(t, stdout.String(), expected)
			}
			if tt.unexpectedOutput != "" {
				assert.NotContains(t, stdout.String(), tt.unexpectedOutput)
			}
			assert.Contains(t, stderr.String(), tt.expectedError)
		})
	}
}

func TestNewTestShards_EveryTestIsInExactlyOneShard(t *testing.T) {
	names := []string{"TestA", "TestB", "TestC", "TestD", "TestE", "TestF", "TestG"}
	for count := 1; count <= len(names)+1; count++ {
		shards := newTestShards(names, count)

		require.Len(t, shards, count)
		var dealt []string
		for _, shard := range shards {
			dealt = append(dealt, shard.names...)
		}
		assert.ElementsMatch(t, names, dealt)
	}
}
