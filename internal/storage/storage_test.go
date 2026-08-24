package storage

import (
	"context"
	"errors"
	"strings"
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

// flakyDevice fails the first `failBefore` Apply calls, then succeeds. This
// models a PCS that transiently rejects a discharge command during peak load
// but recovers on retry — the scenario the late-peak bug was masking.
type flakyDevice struct {
	failBefore int
	acks       int
	acksOK     bool
}

func (d *flakyDevice) Apply(ctx context.Context, m Mode) error {
	d.acks++
	if d.acks <= d.failBefore {
		return errDeviceFail
	}
	return nil
}

func (d *flakyDevice) Ack(ctx context.Context) bool {
	return d.acksOK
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

// TestSetModeRetriesThenSucceeds ensures a transient discharge rejection is
// retried until the device accepts, so the late peak actually gets shed.
func TestSetModeRetriesThenSucceeds(t *testing.T) {
	dev := &flakyDevice{failBefore: 2}
	ctrl := NewController(dev, 800, alarm.NewManager(alarm.NewDeduplicator(time.Minute), nil))
	ctrl.SetRetry(RetryConfig{Attempts: 3, Interval: time.Millisecond})
	if err := ctrl.SetMode(context.Background(), ModeDischarge); err != nil {
		t.Fatalf("retry must heal transient failure: %v", err)
	}
	mode, power := ctrl.State()
	if mode != ModeDischarge || power <= 0 {
		t.Fatalf("state = %v/%v, want discharging/>0", mode, power)
	}
	if dev.acks != 3 {
		t.Fatalf("acks = %d, want 3", dev.acks)
	}
}

// TestSetModeExhaustsRetriesAndAlarms locks in the core fix: when every retry
// fails the controller must report the error, keep the prior mode so the
// dashboard no longer claims a discharge, and raise a switch-failure alarm.
func TestSetModeExhaustsRetriesAndAlarms(t *testing.T) {
	notifier := alarm.NewLogNotifier()
	alarms := alarm.NewManager(alarm.NewDeduplicator(time.Minute), notifier)
	ctrl := NewController(&testDevice{fail: true}, 800, alarms)
	ctrl.SetRetry(RetryConfig{Attempts: 2, Interval: time.Millisecond})

	err := ctrl.SetMode(context.Background(), ModeDischarge)
	if err == nil {
		t.Fatal("exhausted retries must surface an error, not nil")
	}
	if !errors.Is(err, ErrSwitchFailed) {
		t.Fatalf("err = %v, want ErrSwitchFailed", err)
	}
	if !strings.Contains(err.Error(), "ModeDischarge") && !strings.Contains(err.Error(), "discharging") {
		t.Fatalf("err = %v, want message referencing discharge target", err)
	}

	// Prior mode preserved — the phantom "已切放电" must be gone.
	mode, power := ctrl.State()
	if mode != ModeIdle || power != 0 {
		t.Fatalf("state = %v/%v, want idle/0 (prior mode kept)", mode, power)
	}
	if notifier.Len() != 1 {
		t.Fatalf("notifier len = %d, want 1 switch-failure alarm", notifier.Len())
	}
	ev := notifier.Buffer()[0]
	if ev.Source != "storage" || ev.Kind != "switch-failure" {
		t.Fatalf("alarm = %+v, want storage/switch-failure", ev)
	}
}

// TestSetModeAlarmDedup prevents a persistent failure from spamming operators
// on every dispatch cycle while still keeping the failure visible.
func TestSetModeAlarmDedup(t *testing.T) {
	notifier := alarm.NewLogNotifier()
	alarms := alarm.NewManager(alarm.NewDeduplicator(time.Minute), notifier)
	ctrl := NewController(&testDevice{fail: true}, 800, alarms)
	ctrl.SetRetry(RetryConfig{Attempts: 1, Interval: time.Millisecond})

	_ = ctrl.SetMode(context.Background(), ModeDischarge)
	_ = ctrl.SetMode(context.Background(), ModeDischarge)
	if notifier.Len() != 1 {
		t.Fatalf("notifier len = %d, want dedup to 1", notifier.Len())
	}
}

// TestSetModeRetryCancelled ensures a cancelled dispatch cycle aborts the
// retry loop instead of blocking on a dead context.
func TestSetModeRetryCancelled(t *testing.T) {
	ctrl := NewController(&testDevice{fail: true}, 800, alarm.NewManager(alarm.NewDeduplicator(time.Minute), nil))
	ctrl.SetRetry(RetryConfig{Attempts: 5, Interval: 50 * time.Millisecond})

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Millisecond)
	defer cancel()
	err := ctrl.SetMode(ctx, ModeDischarge)
	if err == nil {
		t.Fatal("cancelled retry must surface an error")
	}
	if !errors.Is(err, ErrSwitchFailed) {
		t.Fatalf("err = %v, want ErrSwitchFailed", err)
	}
	mode, _ := ctrl.State()
	if mode != ModeIdle {
		t.Fatalf("mode = %v, want idle (prior kept after cancel)", mode)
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
