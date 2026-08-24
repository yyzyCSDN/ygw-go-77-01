package meter

import (
	"context"
	"errors"
	"testing"
	"time"
)

type testSource struct {
	readErr bool
}

func (s *testSource) Open(ctx context.Context, addr string) (*Conn, error) {
	return NewConn(addr), nil
}

func (s *testSource) Read(ctx context.Context, conn *Conn) (Reading, error) {
	if s.readErr {
		return Reading{}, errors.New("read failure")
	}
	return Reading{
		Address: conn.Addr(),
		Line:    conn.Addr(),
		PowerKW: 42,
		Voltage: 220,
		At:      time.Now(),
	}, nil
}

func TestCollectorCollectsReadings(t *testing.T) {
	reg := NewRegistry()
	src := &testSource{}
	collector := NewCollector(reg, src, nil)
	for i := 0; i < 5; i++ {
		if _, err := collector.Poll(context.Background(), "sim-meter-L1"); err != nil {
			t.Fatal(err)
		}
	}
	if reg.OpenCount() != 5 {
		t.Fatalf("open = %d, want 5", reg.OpenCount())
	}
	if len(collector.Readings()) != 5 {
		t.Fatalf("readings = %d, want 5", len(collector.Readings()))
	}
}

func TestConnCloseIdempotent(t *testing.T) {
	reg := NewRegistry()
	conn := NewConn("sim-meter-L2")
	reg.Register(conn)
	if err := conn.Close(); err != nil {
		t.Fatal(err)
	}
	if err := conn.Close(); err != nil {
		t.Fatal(err)
	}
	if reg.CloseCount() > 1 {
		t.Fatalf("closed = %d, want at most 1", reg.CloseCount())
	}
}

func TestRegistryCounts(t *testing.T) {
	reg := NewRegistry()
	for i := 0; i < 3; i++ {
		conn := NewConn("addr")
		reg.Register(conn)
		_ = conn.Close()
	}
	if reg.OpenCount() != 3 {
		t.Fatalf("open = %d, want 3", reg.OpenCount())
	}
}
