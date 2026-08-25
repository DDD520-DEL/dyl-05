package verifycase

import (
	"sync"
	"testing"
	"time"

	"github.com/dyl-05/configc/internal/harness"
)

func TestHubConcurrentWritesSafe(t *testing.T) {
	t0 := time.Date(2026, 8, 25, 0, 0, 0, 0, time.UTC)
	w := harness.New(t0)
	const n = 8
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			if i%2 == 0 {
				_, _ = w.Hub.Subscribe("a", "shared", "addr")
			} else {
				_ = w.Hub.Heartbeat("shared", t0)
			}
		}(i)
	}
	close(start)
	wg.Wait()
	if got := w.Hub.CountSubscriptions(); got != 1 {
		t.Fatalf("subscriptions %d, want 1", got)
	}
}
