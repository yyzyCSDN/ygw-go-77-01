package load_test

import (
	"testing"

	"campusmicrogrid/internal/dispatch"
	"campusmicrogrid/internal/load"
	"campusmicrogrid/internal/pv"
)

func TestEmptyLoadNoNilPanic(t *testing.T) {
	store := load.NewStore([]string{"L1", "L2"}, 2)
	peaks := dispatch.NewPeakConfig(1000)
	forecast := pv.NewForecast(50)
	planner := dispatch.NewPlanner(peaks, forecast)
	plan := planner.BuildPlan(store, 1000)
	if plan.TotalKW != 0 {
		t.Fatalf("total = %v, want 0 for empty lines", plan.TotalKW)
	}
	entry := store.Line("L2")
	if entry == nil {
		t.Fatal("known line without reports must return a zero value, not nil")
	}
	if entry.Line != "L2" || entry.PowerKW != 0 {
		t.Fatalf("unexpected empty entry: %+v", entry)
	}
}
