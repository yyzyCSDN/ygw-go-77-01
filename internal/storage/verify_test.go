package storage_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"campusmicrogrid/internal/alarm"
	"campusmicrogrid/internal/storage"
)

var errRefused = errors.New("device refused apply")

type refusedDevice struct{}

func (d *refusedDevice) Apply(ctx context.Context, m storage.Mode) error {
	return errRefused
}

func (d *refusedDevice) Ack(ctx context.Context) bool {
	return true
}

func TestStorageErrorNotSwallowed(t *testing.T) {
	alarms := alarm.NewManager(alarm.NewDeduplicator(time.Minute), nil)
	ctrl := storage.NewController(&refusedDevice{}, 800, alarms)
	err := ctrl.SetMode(context.Background(), storage.ModeDischarge)
	if err == nil {
		t.Fatal("storage switch failure must be returned to the caller")
	}
	mode, power := ctrl.State()
	if mode == storage.ModeDischarge {
		t.Fatalf("state must not be marked discharging after failure, got mode=%v power=%v", mode, power)
	}
	if alarms.Count() == 0 {
		t.Fatal("switch failure must raise an alarm")
	}
}
