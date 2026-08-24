package storage

import (
	"context"
	"errors"
	"testing"
	"time"

	"campusmicrogrid/internal/alarm"
)

var errDeviceFail = errors.New("device failure")

type testDevice struct {
	fail bool
	ack  bool
}

func (d *testDevice) Apply(ctx context.Context, m Mode) error {
	if d.fail {
		return errDeviceFail
	}
	return nil
}

func (d *testDevice) Ack(ctx context.Context) bool {
	return d.ack
}

func TestModeTransitions(t *testing.T) {
	ctrl := NewController(&testDevice{}, 800, alarm.NewManager(alarm.NewDeduplicator(time.Minute), nil))
	if err := ctrl.SetMode(context.Background(), ModeCharge); err != nil {
		t.Fatal(err)
	}
	if err := ctrl.SetMode(context.Background(), ModeIdle); err != nil {
		t.Fatal(err)
	}
	if err := ctrl.SetMode(context.Background(), ModeDischarge); err != nil {
		t.Fatal(err)
	}
	if err := ctrl.SetMode(context.Background(), ModeCharge); err == nil {
		t.Fatal("direct discharge to charge must fail")
	}
}

func TestSetModeErrorKeepsState(t *testing.T) {
	ctrl := NewController(&testDevice{fail: true}, 800, alarm.NewManager(alarm.NewDeduplicator(time.Minute), nil))
	if err := ctrl.SetMode(context.Background(), ModeDischarge); err == nil {
		t.Fatal("device failure must surface")
	}
	mode, power := ctrl.State()
	if mode != ModeIdle || power != 0 {
		t.Fatalf("state = %v/%v, want idle/0", mode, power)
	}
}

func TestSoCAndChargeDischarge(t *testing.T) {
	ctrl := NewController(&testDevice{}, 800, alarm.NewManager(alarm.NewDeduplicator(time.Minute), nil))
	if err := ctrl.SetMode(context.Background(), ModeCharge); err != nil {
		t.Fatal(err)
	}
	if err := ctrl.ApplyCharge(context.Background(), 80); err != nil {
		t.Fatal(err)
	}
	if ctrl.SoC() <= 50 {
		t.Fatalf("soc = %v, want > 50", ctrl.SoC())
	}
	if err := ctrl.ApplyCharge(context.Background(), 100000); err != nil {
		t.Fatal(err)
	}
	if ctrl.SoC() > 100 {
		t.Fatalf("soc = %v, want <= 100", ctrl.SoC())
	}
}

func TestSchedulerQueue(t *testing.T) {
	ctrl := NewController(&testDevice{}, 800, alarm.NewManager(alarm.NewDeduplicator(time.Minute), nil))
	sched := NewScheduler(ctrl)
	if err := sched.Enqueue(ModeCharge); err != nil {
		t.Fatal(err)
	}
	if sched.Pending() != 1 {
		t.Fatalf("pending = %d, want 1", sched.Pending())
	}
	if err := sched.Drain(context.Background()); err != nil {
		t.Fatal(err)
	}
	if sched.Pending() != 0 {
		t.Fatalf("pending = %d, want 0", sched.Pending())
	}
	mode, _ := ctrl.State()
	if mode != ModeCharge {
		t.Fatalf("mode = %v, want charging", mode)
	}
}
