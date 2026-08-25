package store

import (
	"errors"
	"testing"

	"github.com/dyl-05/configc/internal/clock"
	"github.com/dyl-05/configc/internal/model"
)

var testClock clock.Clock = clock.Wall{}

func TestSaveBatchRollsBackOnDuplicate(t *testing.T) {
	st := NewConfigStore(testClock)

	// Pre-existing online config that collides with the 6th batch entry.
	st.Save(&model.ConfigItem{ID: "cfg-x", Name: "conf-5", Kind: "text", Value: "prod", State: model.StateDraft})

	batch := []*model.ConfigItem{}
	for i := 0; i < 10; i++ {
		batch = append(batch, &model.ConfigItem{
			ID:    "cfg-" + string(rune('a'+i)),
			Name:  "conf-" + string(rune('0'+i)),
			Kind:  "text",
			Value: "v",
			State: model.StateDraft,
		})
	}

	before := st.Count()
	err := st.SaveBatch(batch)
	if !errors.Is(err, ErrDuplicateName) {
		t.Fatalf("want ErrDuplicateName, got %v", err)
	}
	if got := st.Count(); got != before {
		t.Fatalf("batch leaked after conflict: before=%d after=%d", before, got)
	}
	for _, item := range batch {
		if st.Exists(item.Name) && item.Name != "conf-5" {
			t.Fatalf("leading item %q persisted despite rollback", item.Name)
		}
	}
}

func TestSaveBatchCommitsAllWhenClean(t *testing.T) {
	st := NewConfigStore(testClock)

	batch := []*model.ConfigItem{
		{ID: "a", Name: "n1", Kind: "text", Value: "v", State: model.StateDraft},
		{ID: "b", Name: "n2", Kind: "text", Value: "v", State: model.StateDraft},
	}
	if err := st.SaveBatch(batch); err != nil {
		t.Fatalf("clean batch failed: %v", err)
	}
	if got := st.Count(); got != 2 {
		t.Fatalf("want 2 committed, got %d", got)
	}
}

func TestSaveBatchRejectsInternalDuplicate(t *testing.T) {
	st := NewConfigStore(testClock)

	batch := []*model.ConfigItem{
		{ID: "a", Name: "dup", Kind: "text", Value: "v", State: model.StateDraft},
		{ID: "b", Name: "dup", Kind: "text", Value: "v", State: model.StateDraft},
	}
	if err := st.SaveBatch(batch); !errors.Is(err, ErrDuplicateName) {
		t.Fatalf("want ErrDuplicateName for intra-batch dup, got %v", err)
	}
	if st.Count() != 0 {
		t.Fatalf("intra-batch dup leaked into store: %d", st.Count())
	}
}
