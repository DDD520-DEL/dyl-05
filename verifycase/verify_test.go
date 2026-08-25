package verifycase

import (
	"testing"
	"time"

	"github.com/dyl-05/configc/internal/harness"
)

func TestPurgeKeepsNewerVersions(t *testing.T) {
	t0 := time.Date(2026, 8, 25, 0, 0, 0, 0, time.UTC)
	w := harness.New(t0)
	item := w.PutDraft("a", "text", "x", nil)
	if _, err := w.Versions.Publish("a", "x", "op"); err != nil {
		t.Fatalf("publish1: %v", err)
	}
	w.Clock.Advance(time.Minute)
	if _, err := w.Versions.Publish("a", "y", "op"); err != nil {
		t.Fatalf("publish2: %v", err)
	}
	w.Store.PurgeVersionsBefore(item.ID, t0.Add(30*time.Second))
	hist := w.Store.Versions(item.ID)
	last := hist[len(hist)-1]
	if last.Number != 2 {
		t.Fatalf("latest remaining version %d, want 2", last.Number)
	}
}
