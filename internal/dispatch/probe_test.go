package dispatch

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"campusmicrogrid/internal/alarm"
	"campusmicrogrid/internal/grid"
	"campusmicrogrid/internal/pv"
	"campusmicrogrid/internal/storage"
)

// ackFailDevice accepts every switch (Apply=nil) but never confirms it took
// effect (Ack=false). It models a PCS that acks the command bus yet never
// actually closes the discharge path — the late-peak "shows switched, no
// discharge" symptom. The discharge failure must surface as an error and the
// reported storage mode must roll back to idle, never stay on a phantom
// "discharging".
type ackFailDevice struct{}

func (d *ackFailDevice) Apply(ctx context.Context, m storage.Mode) error { return nil }
func (d *ackFailDevice) Ack(ctx context.Context) bool                   { return false }

// TestExecutorAckFailNoPhantomDischarge guards the original bug: the PCS
// accepted the discharge command (so Apply is nil) but never confirmed it
// executed (Ack false). Execute must surface an ack-timeout error, leave the
// executor "failed", and — critically — the storage controller must roll back
// to idle so the console no longer advertises a discharge the battery never
// made, with a switch-failure alarm raised so the failure is not swallowed.
func TestExecutorAckFailNoPhantomDischarge(t *testing.T) {
	notifier := alarm.NewLogNotifier()
	alarms := alarm.NewManager(alarm.NewDeduplicator(time.Minute), notifier)
	storageCtrl := storage.NewController(&ackFailDevice{}, 800, alarms)
	pvCtrl := pv.NewController(500)
	gear := grid.NewSwitchGear([]string{"B1"})
	sync := grid.NewPhaseSync(time.Second)
	sync.MarkAligned()
	gridCtrl := grid.NewController(gear, sync, alarms)
	executor := NewExecutor(storageCtrl, pvCtrl, gridCtrl, 200*time.Millisecond)
	plan := Plan{
		Shave:       true,
		StorageMode: "discharging",
		Commands:    []Command{{Kind: "storage", Mode: "discharge", Value: 200}},
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	err := executor.Execute(ctx, plan)
	if err == nil {
		t.Fatal("ack failure must surface as an error, not nil")
	}
	if !errors.Is(err, ErrAckTimeout) {
		t.Fatalf("err = %v, want ErrAckTimeout", err)
	}
	if executor.State() != "failed" {
		t.Fatalf("state = %s, want failed", executor.State())
	}
	// No phantom discharge: storage must report its prior idle state.
	mode, power := executor.StorageStatus()
	if mode != "idle" || power != 0 {
		t.Fatalf("storage = %s/%v, want idle/0 (reverted after ack failure)", mode, power)
	}
	// The failure must be visible to operators, not silently swallowed.
	if notifier.Len() != 1 {
		t.Fatalf("notifier len = %d, want 1 switch-failure alarm", notifier.Len())
	}
	ev := notifier.Buffer()[0]
	if ev.Source != "storage" || ev.Kind != "switch-failure" {
		t.Fatalf("alarm = %+v, want storage/switch-failure", ev)
	}
	if !strings.Contains(ev.Message, "discharging") {
		t.Fatalf("alarm message = %q, want discharge target referenced", ev.Message)
	}
}

// ackTimeoutDevice never returns from Ack, forcing the settle context to
// expire. This covers the timeout branch of the same rollback path: the
// reported mode must still revert to idle instead of advertising a discharge
// the device never confirmed.
type ackTimeoutDevice struct{}

func (d *ackTimeoutDevice) Apply(ctx context.Context, m storage.Mode) error { return nil }
func (d *ackTimeoutDevice) Ack(ctx context.Context) bool {
	<-ctx.Done()
	return false
}

func TestExecutorAckTimeoutNoPhantomDischarge(t *testing.T) {
	notifier := alarm.NewLogNotifier()
	alarms := alarm.NewManager(alarm.NewDeduplicator(time.Minute), notifier)
	storageCtrl := storage.NewController(&ackTimeoutDevice{}, 800, alarms)
	pvCtrl := pv.NewController(500)
	gear := grid.NewSwitchGear([]string{"B1"})
	sync := grid.NewPhaseSync(time.Second)
	sync.MarkAligned()
	gridCtrl := grid.NewController(gear, sync, alarms)
	executor := NewExecutor(storageCtrl, pvCtrl, gridCtrl, 80*time.Millisecond)
	plan := Plan{
		Shave:       true,
		StorageMode: "discharging",
		Commands:    []Command{{Kind: "storage", Mode: "discharge", Value: 200}},
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	err := executor.Execute(ctx, plan)
	if err == nil {
		t.Fatal("ack timeout must surface as an error, not nil")
	}
	if executor.State() != "failed" {
		t.Fatalf("state = %s, want failed", executor.State())
	}
	mode, power := executor.StorageStatus()
	if mode != "idle" || power != 0 {
		t.Fatalf("storage = %s/%v, want idle/0 (reverted after ack timeout)", mode, power)
	}
	if notifier.Len() != 1 {
		t.Fatalf("notifier len = %d, want 1 switch-failure alarm", notifier.Len())
	}
}
