package meter_test

import (
	"context"
	"testing"
	"time"

	"campusmicrogrid/internal/meter"
)

type fixedSource struct{}

func (s *fixedSource) Open(ctx context.Context, addr string) (*meter.Conn, error) {
	return meter.NewConn(addr), nil
}

func (s *fixedSource) Read(ctx context.Context, conn *meter.Conn) (meter.Reading, error) {
	return meter.Reading{
		Address: conn.Addr(),
		Line:    conn.Addr(),
		PowerKW: 55,
		Voltage: 220,
		At:      time.Now(),
	}, nil
}

func TestMeterConnClosed(t *testing.T) {
	reg := meter.NewRegistry()
	collector := meter.NewCollector(reg, &fixedSource{}, nil)
	for i := 0; i < 8; i++ {
		if _, err := collector.Poll(context.Background(), "sim-meter-L1"); err != nil {
			t.Fatal(err)
		}
	}
	if reg.OpenCount() != 8 {
		t.Fatalf("open count = %d, want 8", reg.OpenCount())
	}
	if reg.CloseCount() != 8 {
		t.Fatalf("close count = %d, want 8, handle leak detected", reg.CloseCount())
	}
	if reg.ActiveCount() != 0 {
		t.Fatalf("active handles = %d, want 0", reg.ActiveCount())
	}
}
