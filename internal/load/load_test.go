package load

import (
	"context"
	"testing"
	"time"

	"campusmicrogrid/internal/dispatch"
)

func TestStoreApplyAndSnapshot(t *testing.T) {
	store := NewStore([]string{"L1", "L2", "L3"}, 4)
	now := time.Now()
	if err := store.Apply(Reading{Line: "L1", PowerKW: 100, Voltage: 220, At: now}); err != nil {
		t.Fatal(err)
	}
	if err := store.Apply(Reading{Line: "L2", PowerKW: 60, At: now.Add(time.Second)}); err != nil {
		t.Fatal(err)
	}
	if store.Count() != 2 {
		t.Fatalf("count = %d, want 2", store.Count())
	}
	snap := store.Snapshot()
	if snap.TotalKW != 160 {
		t.Fatalf("total = %v, want 160", snap.TotalKW)
	}
	if len(snap.Lines) != 3 {
		t.Fatalf("snapshot lines = %d, want 3", len(snap.Lines))
	}
	for _, line := range snap.Lines {
		if line.Line == "L3" && line.PowerKW != 0 {
			t.Fatalf("L3 must be present with zero power: %+v", line)
		}
	}
}

func TestStoreEmptyKnownLine(t *testing.T) {
	store := NewStore([]string{"L1", "L2"}, 4)
	entry := store.Line("L2")
	if entry == nil {
		t.Fatal("known but unreported line must not return nil")
	}
	if entry.Line != "L2" || entry.PowerKW != 0 {
		t.Fatalf("unexpected empty entry: %+v", entry)
	}
	lines := store.AllLines()
	if len(lines) != 2 {
		t.Fatalf("all lines = %d, want 2", len(lines))
	}
}

func TestStoreSlotCounts(t *testing.T) {
	store := NewStore([]string{"L1", "L2", "L3", "L4"}, 2)
	now := time.Now()
	for _, line := range []string{"L1", "L2", "L3", "L4"} {
		if err := store.Apply(Reading{Line: line, PowerKW: 10, At: now}); err != nil {
			t.Fatal(err)
		}
	}
	counts := store.SlotCounts()
	total := 0
	for _, count := range counts {
		total += count
	}
	if total != 4 {
		t.Fatalf("slot counts sum = %d, want 4", total)
	}
}

func TestCollectorWritesTable(t *testing.T) {
	store := NewStore([]string{"L1"}, 2)
	table := dispatch.NewTable()
	collector := NewCollector(store, table)
	now := time.Now()
	if err := collector.Report(context.Background(), Reading{Line: "L1", PowerKW: 80, At: now}); err != nil {
		t.Fatal(err)
	}
	entry, ok := table.Entry("L1")
	if !ok || entry.PowerKW != 80 {
		t.Fatalf("table entry missing or wrong: %+v ok=%v", entry, ok)
	}
	if err := collector.Report(context.Background(), Reading{Line: "L1", PowerKW: 90, At: now.Add(time.Second)}); err != nil {
		t.Fatal(err)
	}
	entry, ok = table.Entry("L1")
	if !ok || entry.Count != 2 {
		t.Fatalf("table count = %d, want 2", entry.Count)
	}
}

func TestAggregatorWritebackKeepsNewerLines(t *testing.T) {
	store := NewStore([]string{"L1", "L2"}, 2)
	table := dispatch.NewTable()
	collector := NewCollector(store, table)
	peaks := dispatch.NewPeakConfig(1000)
	agg := NewAggregator(store, peaks)
	now := time.Now()
	if err := collector.Report(context.Background(), Reading{Line: "L1", PowerKW: 100, At: now}); err != nil {
		t.Fatal(err)
	}
	snap := agg.Aggregate()
	if err := collector.Report(context.Background(), Reading{Line: "L2", PowerKW: 50, At: now.Add(time.Minute)}); err != nil {
		t.Fatal(err)
	}
	agg.Writeback(table, snap)
	if table.Count() != 2 {
		t.Fatalf("table count = %d, want 2", table.Count())
	}
	if _, ok := table.Entry("L2"); !ok {
		t.Fatal("L2 must survive stale writeback")
	}
}
