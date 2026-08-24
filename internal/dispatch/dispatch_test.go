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

// TestStorageStatusMirrorsController reproduces the field symptom: dispatch
// drives a discharge while, concurrently, the operator path drives the storage
// mode directly through the Scheduler/Controller (which bypasses the Executor).
// StorageStatus() must report the live controller state, not a stale Executor
// cache. Before the fix, the Executor cached the mode it last set; once the
// operator flipped it to charging, StorageStatus() still reported discharging,
// so /api/dispatch/plan and /api/storage/state disagreed and the console
// "flapped" between charging and discharging.
func TestStorageStatusMirrorsController(t *testing.T) {
	alarms := alarm.NewManager(alarm.NewDeduplicator(time.Minute), nil)
	storageCtrl := storage.NewController(&ackDevice{}, 800, alarms)
	pvCtrl := pv.NewController(500)
	gear := grid.NewSwitchGear([]string{"B1"})
	sync := grid.NewPhaseSync(time.Second)
	sync.MarkAligned()
	gridCtrl := grid.NewController(gear, sync, alarms)
	executor := NewExecutor(storageCtrl, pvCtrl, gridCtrl, 200*time.Millisecond)

	// Dispatch settles the storage into discharging via the Executor.
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := executor.Execute(ctx, Plan{
		Commands: []Command{{Kind: "storage", Mode: "discharge"}},
	}); err != nil {
		t.Fatal(err)
	}
	if mode, _ := executor.StorageStatus(); mode != "discharging" {
		t.Fatalf("after discharge plan: status = %s, want discharging", mode)
	}

	// Operator path flips storage to charging directly through the
	// Controller (as the HTTP handler does via the Scheduler -> Drain).
	if err := storageCtrl.SetMode(ctx, storage.ModeIdle); err != nil {
		t.Fatal(err)
	}
	if err := storageCtrl.SetMode(ctx, storage.ModeCharge); err != nil {
		t.Fatal(err)
	}

	// Both views must now agree on charging.
	ctrlMode, ctrlPower := storageCtrl.State()
	execMode, execPower := executor.StorageStatus()
	if ctrlMode.String() != execMode {
		t.Fatalf("mode disagreement: controller=%v executor=%v", ctrlMode, execMode)
	}
	if ctrlPower != execPower {
		t.Fatalf("power disagreement: controller=%v executor=%v", ctrlPower, execPower)
	}
	if execMode != "charging" {
		t.Fatalf("status = %s, want charging after operator switch", execMode)
	}
}
