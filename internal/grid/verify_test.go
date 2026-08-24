package grid_test

import (
	"context"
	"testing"
	"time"

	"campusmicrogrid/internal/alarm"
	"campusmicrogrid/internal/grid"
)

func TestGridSyncTimeoutNotSwallowed(t *testing.T) {
	alarms := alarm.NewManager(alarm.NewDeduplicator(time.Minute), nil)
	gear := grid.NewSwitchGear([]string{"B1", "B2"})
	sync := grid.NewPhaseSync(40 * time.Millisecond)
	ctrl := grid.NewController(gear, sync, alarms)
	if err := ctrl.Island(context.Background(), []string{"B1", "B2"}); err != nil {
		t.Fatal(err)
	}
	err := ctrl.Reconnect(context.Background(), []string{"B1", "B2"})
	if err == nil {
		t.Fatal("phase sync timeout must be reported to the caller")
	}
	if ctrl.State() == grid.StateGridConnected {
		t.Fatal("grid must not be marked connected before phase alignment")
	}
	if ctrl.State() != grid.StateIslanded {
		t.Fatalf("state = %v, want islanded", ctrl.State())
	}
}
