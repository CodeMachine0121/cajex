package main

import (
	"fmt"
	"time"

	"github.com/CodeMachine0121/cajex/internal/utilities/plural"
)

// testShard is the share of the tests that one process runs, and how that ended.
type testShard struct {
	number, count int
	names         []string

	output  string
	failure error
	took    time.Duration
}

// newTestShards deals the tests out in turn, like cards: neighbours in a file take about as long as each other, so every
// shard gets some of the slow ones.
func newTestShards(names []string, count int) []*testShard {
	shards := make([]*testShard, count)
	for index := range shards {
		shards[index] = &testShard{number: index + 1, count: count}
	}
	for index, name := range names {
		shard := shards[index%count]
		shard.names = append(shard.names, name)
	}
	return shards
}

// Run runs the tests of the shard and keeps how they ended. A shard without tests passes.
func (s *testShard) Run(binary testBinary, timeout time.Duration) {
	if len(s.names) == 0 {
		return
	}
	started := time.Now()
	s.output, s.failure = binary.Run(s.names, timeout)
	s.took = time.Since(started)
}

// Summary is one line on how the shard ended.
func (s *testShard) Summary() string {
	outcome := "ok"
	if s.failure != nil {
		outcome = "FAILED"
	}
	return fmt.Sprintf("shard %d of %d: %s, %s in %s", s.number, s.count, outcome, plural.Count(len(s.names), "test function", "test functions"), s.took.Round(time.Second))
}
