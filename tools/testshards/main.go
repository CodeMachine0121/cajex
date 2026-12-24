// Command testshards runs the tests of one package spread over several processes. Most tests of a slow package wait one
// after another, so several processes finish much sooner than one. Every test runs exactly once.
//
// Run it from the root of the repository, for all shards at the same time or, on a machine of CI, for one of them:
//
//	go run ./tools/testshards -tags acceptance ./test/acceptance
//	go run ./tools/testshards -race -shards 4 -only 2 ./tui
package main

import (
	"flag"
	"os"
	"time"
)

func main() {
	run := shardedRun{}
	flag.StringVar(&run.tags, "tags", "", "build tags, as for go test")
	flag.BoolVar(&run.detectsRaces, "race", false, "run with the race detector")
	flag.DurationVar(&run.timeout, "timeout", 15*time.Minute, "longest time one shard may take")
	flag.IntVar(&run.shards, "shards", 6, "how many processes share the tests")
	flag.IntVar(&run.only, "only", 0, "run this shard only, counted from 1; 0 runs all at the same time")
	flag.Parse()
	run.packagePath = flag.Arg(0)
	os.Exit(run.Run(os.Stdout, os.Stderr))
}
