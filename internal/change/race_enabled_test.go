//go:build race

package change

// raceDetectorSlowdown is how much slower code runs under the race detector, so timing budgets stay meaningful.
const raceDetectorSlowdown = 20
