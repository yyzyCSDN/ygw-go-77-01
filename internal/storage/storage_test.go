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

// slowDevice stalls inside Apply so that two concurrent SetMode calls overlap
// in the validate -> apply -> commit window. This is what reproduces the
// "state written by overlapping switches" symptom from the field.
type slowDevice struct {
	applyDelay time.Duration
}

func (d *slowDevice) Apply(ctx context.Context, m Mode) error {
	select {
	case <-time.After(d.applyDelay):
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (d *slowDevice) Ack(ctx context.Context) bool { return true }

// TestSetModeConcurrentSerializes ensures concurrent mode switches are
// serialized: after a set of parallel charge/idle/discharge calls settle, the
// controller must be in exactly one consistent mode and its reported power
// must match that mode. Before SetMode took c.mu, overlapping switches tore
// c.mode/c.power and State() could report charging while the mode was
// actually discharging (or vice versa).
func TestSetModeConcurrentSerializes(t *testing.T) {
	ctrl := NewController(&slowDevice{applyDelay: 5 * time.Millisecond}, 800,
		alarm.NewManager(alarm.NewDeduplicator(time.Minute), nil))

	modes := []Mode{ModeCharge, ModeIdle, ModeDischarge, ModeIdle, ModeCharge, ModeDischarge}
	done := make(chan error, len(modes))
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	for _, m := range modes {
		m := m
		go func() { done <- ctrl.SetMode(ctx, m) }()
	}
	for range modes {
		<-done
	}

	mode, power := ctrl.State()
	wantPower := powerFor(mode, 800)
	if power != wantPower {
		t.Fatalf("after concurrent switches: mode=%v power=%v, want power=%v (power must match reported mode)",
			mode, power, wantPower)
	}
	// mode/power must not disagree: a torn write would leave power matching the
	// "other" mode. powerFor is the source of truth for the post-commit power.
	if (mode == ModeIdle) != (power == 0) {
		t.Fatalf("inconsistent state: mode=%v power=%v", mode, power)
	}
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
