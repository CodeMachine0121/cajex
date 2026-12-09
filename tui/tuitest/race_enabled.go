//go:build race

package tuitest

// raceSlowdown stretches the deadline under the race detector, which slows a command that does real work (a fetch
// answered by a mock, a diff laid out) 5–20 times; without it such a command could pass for one that waits.
const raceSlowdown = 5
