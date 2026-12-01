package provider

import (
	"runtime"
)

// leastBytes is the fewest bytes a run of f allocated, over five rounds of
// runs: another goroutine's left running lands in one round now and then,
// never in all five.
func leastBytes(runs int, f func()) uint64 {
	var least uint64
	for i := range 5 {
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		for range runs {
			f()
		}
		runtime.ReadMemStats(&after)
		if n := (after.TotalAlloc - before.TotalAlloc) / uint64(runs); i == 0 || n < least {
			least = n
		}
	}
	return least
}
