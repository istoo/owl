package provider

import "testing"

// keyBalanceCache is read under its lock, as KeyBalances does (balance.go,
// "c := &keyBalanceCache; c.Lock()"), so a test's setup or cleanup that
// writes c.data must take it too: written outside, a read under the lock
// still raced it (P43). probeSandbox's writes did before this change; the
// reader here is still running when probeSandbox's cleanup writes, and
// -race reported the write at balance_probe_test.go's setup and cleanup.
func TestBalanceCacheWritesHoldItsLock(t *testing.T) {
	stop := make(chan struct{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			select {
			case <-stop:
				return
			default:
				keyBalanceCache.Lock()
				_ = keyBalanceCache.data
				keyBalanceCache.Unlock()
			}
		}
	}()
	t.Cleanup(func() { close(stop); <-done })
	probeSandbox(t)
}
