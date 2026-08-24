package dispatch

import (
	"context"
	"testing"
	"time"

	"campusmicrogrid/internal/alarm"
	"campusmicrogrid/internal/grid"
	"campusmicrogrid/internal/pv"
	"campusmicrogrid/internal/storage"
)

type fakeView struct {
	lines []*LineEntry
}

func (v *fakeView) AllLines() []*LineEntry {
	return v.lines
}

type ackDevice struct{}

func (d *ackDevice) Apply(ctx context.Context, m storage.Mode) error {
	return nil
}

func (d *ackDevice) Ack(ctx context.Context) bool {
	return true
}

func TestPlannerShaveAboveThreshold(t *testing.T) {
	peaks := NewPeakConfig(100)
	forecast := pv.NewForecast(50)
	planner := NewPlanner(peaks, forecast)
	view := &fakeView{lines: []*LineEntry{{Line: "L1", PowerKW: 120}, {Line: "L2", PowerKW: 30}}}
	plan := planner.BuildPlan(view, 100)
	if !plan.Shave {
		t.Fatal("plan must shave above threshold")
	}
	if plan.StorageMode != "discharging" {
		t.Fatalf("storage mode = %s, want discharging", plan.StorageMode)
	}
	if plan.TotalKW != 150 {
		t.Fatalf("total = %v, want 150", plan.TotalKW)
	}
}

func TestPlannerFillBelowThreshold(t *testing.T) {
	peaks := NewPeakConfig(1000)
	forecast := pv.NewForecast(50)
	planner := NewPlanner(peaks, forecast)
	view := &fakeView{lines: []*LineEntry{{Line: "L1", PowerKW: 100}}}
	plan := planner.BuildPlan(view, 1000)
	if !plan.Fill {
		t.Fatal("plan must fill below 60% threshold")
	}
	if plan.StorageMode != "charging" {
		t.Fatalf("storage mode = %s, want charging", plan.StorageMode)
	}
}

func TestPlannerSkipsEmptyEntries(t *testing.T) {
	peaks := NewPeakConfig(100)
	forecast := pv.NewForecast(50)
	planner := NewPlanner(peaks, forecast)
	view := &fakeView{lines: []*LineEntry{nil, {Line: "L2", PowerKW: 0}, {Line: "L3", PowerKW: 40}}}
	plan := planner.BuildPlan(view, 100)
	if plan.TotalKW != 40 {
		t.Fatalf("total = %v, want 40", plan.TotalKW)
	}
}

func TestTableApplySnapshotMerges(t *testing.T) {
	table := NewTable()
	now := time.Now()
	table.Apply(LineEntry{Line: "L1", PowerKW: 100, UpdatedAt: now})
	table.ApplySnapshot([]LineEntry{{Line: "L1", PowerKW: 110, UpdatedAt: now.Add(time.Second)}, {Line: "L2", PowerKW: 50, UpdatedAt: now}})
	if table.Count() != 2 {
		t.Fatalf("count = %d, want 2", table.Count())
	}
	entry, ok := table.Entry("L1")
	if !ok || entry.PowerKW != 110 {
		t.Fatalf("L1 = %+v, want 110", entry)
	}
}

func TestExecutorSettleAck(t *testing.T) {
	alarms := alarm.NewManager(alarm.NewDeduplicator(time.Minute), nil)
	storageCtrl := storage.NewController(&ackDevice{}, 800, alarms)
	pvCtrl := pv.NewController(500)
	gear := grid.NewSwitchGear([]string{"B1"})
	sync := grid.NewPhaseSync(time.Second)
	sync.MarkAligned()
	gridCtrl := grid.NewController(gear, sync, alarms)
	executor := NewExecutor(storageCtrl, pvCtrl, gridCtrl, 200*time.Millisecond)
	plan := Plan{
		Commands: []Command{{Kind: "storage", Mode: "discharge"}},
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := executor.Execute(ctx, plan); err != nil {
		t.Fatal(err)
	}
	if executor.State() != "settled" {
		t.Fatalf("state = %s, want settled", executor.State())
	}
}
