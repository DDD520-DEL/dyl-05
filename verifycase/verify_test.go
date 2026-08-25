package verifycase

import (
	"testing"
	"time"

	"github.com/dyl-05/configc/internal/harness"
)

func TestRollbackNotifiesSubscribers(t *testing.T) {
	t0 := time.Date(2026, 8, 25, 0, 0, 0, 0, time.UTC)
	w := harness.New(t0)
	_ = w.PutDraft("a", "text", "x", nil)
	if _, err := w.Versions.Publish("a", "x", "op"); err != nil {
		t.Fatalf("publish1: %v", err)
	}
	if _, err := w.Hub.Subscribe("a", "c1", "addr"); err != nil {
		t.Fatalf("subscribe: %v", err)
	}
	if _, err := w.Versions.Publish("a", "y", "op"); err != nil {
		t.Fatalf("publish2: %v", err)
	}
	if _, err := w.Versions.Rollback("a", 1, "op"); err != nil {
		t.Fatalf("rollback: %v", err)
	}
	if got := w.Hub.Pending("c1"); got != 2 {
		t.Fatalf("pending %d, want 2 (publish + rollback)", got)
	}
}
