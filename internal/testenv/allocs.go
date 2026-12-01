package testenv

import "testing"

// allocRounds is how many times Allocs measures f.
const allocRounds = 5

// Allocs is testing.AllocsPerRun(runs, f) at its lowest of a few rounds.
// AllocsPerRun counts every allocation the process makes while f runs,
// so a goroutine an earlier test left finishing (a server's conn, a
// sweep, a timer's closure) adds its own to f's: TestCCUsageReadInPlace
// read 4 for a decode that makes 1, in a full macOS CI run. What f
// allocates is the same each round and the stray work isn't, so the
// lowest round is f's own; f made to allocate more is more in every
// round, and still fails a bound.
func Allocs(runs int, f func()) float64 {
	low := testing.AllocsPerRun(runs, f)
	for range allocRounds - 1 {
		if low == 0 {
			break
		}
		low = min(low, testing.AllocsPerRun(runs, f))
	}
	return low
}
