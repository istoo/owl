//go:build race

package agent

// raceOn says the tests run under -race, where every allocation is
// instrumented and a test's allocation bound must be measured there.
const raceOn = true
