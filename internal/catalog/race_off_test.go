//go:build !race

package catalog

// raceOn says the tests run under -race, where a regexp keeps no machine
// between calls: a test that bounds allocations gives it room.
const raceOn = false
