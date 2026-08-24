package load

import (
	"testing"

	"campusmicrogrid/internal/dispatch"
	"campusmicrogrid/internal/pv"
)

// Regression: a known line that has not reported a load yet must never
// panic the dispatch planner when it reads the store. The store must
// surface an explicit empty (zero-power) entry instead of a nil
// pointer, and the planner must skip it rather than dereference it.
//
// This locks in the fix for "空负荷被解引用没判空" — an empty load
// returns an explicit empty result instead of crashing the cycle.
func TestEmptyKnownLineDoesNotPanicPlanner(t *testing.T) {
	store := NewStore([]string{"L1", "L2"}, 4) // L2 known but never reports

	// Direct Store.Line lookup: known-but-unreported must be a real
	// zero-power entry, never nil, so callers can dereference safely.
	entry := store.Line("L2")
	if entry == nil {
		t.Fatal("known but unreported line must return an empty entry, not nil")
	}
	if entry.Line != "L2" || entry.PowerKW != 0 {
		t.Fatalf("unexpected empty entry: %+v", entry)
	}

	// AllLines feeds the planner; every entry must be safe to read.
	all := store.AllLines()
	for _, e := range all {
		if e == nil {
			t.Fatal("AllLines must not return nil entries for known lines")
		}
	}

	peaks := dispatch.NewPeakConfig(1000)
	forecast := pv.NewForecast(50)
	planner := dispatch.NewPlanner(peaks, forecast)

	// This is exactly the read path runCycle uses. It must not panic.
	plan := planner.BuildPlan(store, 1000)

	if plan.TotalKW != 0 {
		t.Fatalf("total = %v, want 0 for all-empty lines", plan.TotalKW)
	}
}
