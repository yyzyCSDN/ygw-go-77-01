package storage_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"campusmicrogrid/internal/alarm"
	"campusmicrogrid/internal/dispatch"
	"campusmicrogrid/internal/grid"
	"campusmicrogrid/internal/pv"
	"campusmicrogrid/internal/storage"
)

type quickDevice struct{}

func (d *quickDevice) Apply(ctx context.Context, m storage.Mode) error {
	return nil
}

func (d *quickDevice) Ack(ctx context.Context) bool {
	return true
}

func TestStorageStateConsistentOnSwitch(t *testing.T) {
	alarms := alarm.NewManager(alarm.NewDeduplicator(time.Minute), nil)
	ctrl := storage.NewController(&quickDevice{}, 800, alarms)
	pvCtrl := pv.NewController(500)
	gear := grid.NewSwitchGear([]string{"B1"})
	phaseSync := grid.NewPhaseSync(time.Second)
	phaseSync.MarkAligned()
	gridCtrl := grid.NewController(gear, phaseSync, alarms)
	executor := dispatch.NewExecutor(ctrl, pvCtrl, gridCtrl, 200*time.Millisecond)
	planCharge := dispatch.Plan{Commands: []dispatch.Command{{Kind: "storage", Mode: "charge"}}}
	planDischarge := dispatch.Plan{Commands: []dispatch.Command{{Kind: "storage", Mode: "discharge"}}}
	var wg sync.WaitGroup
	for i := 0; i < 40; i++ {
		wg.Add(2)
		go func() {
			defer wg.Done()
			_ = ctrl.SetMode(context.Background(), storage.ModeCharge)
		}()
		go func() {
			defer wg.Done()
			_ = executor.Execute(context.Background(), planDischarge)
		}()
	}
	wg.Wait()
	mode, power := ctrl.State()
	if mode == storage.ModeCharge && power != 240 {
		t.Fatalf("inconsistent charge state: mode=%v power=%v", mode, power)
	}
	if mode == storage.ModeDischarge && power != 400 {
		t.Fatalf("inconsistent discharge state: mode=%v power=%v", mode, power)
	}
	statusMode, _ := executor.StorageStatus()
	if mode != storage.ModeIdle && statusMode != mode.String() {
		t.Fatalf("executor status %s diverged from controller state %s", statusMode, mode.String())
	}
	_ = planCharge
}
