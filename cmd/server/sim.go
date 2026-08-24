package main

import (
	"context"
	"time"

	"campusmicrogrid/internal/meter"
	"campusmicrogrid/internal/storage"
)

type simSource struct {
	lines []string
	seed  int64
}

func newSimSource(lines []string) *simSource {
	return &simSource{lines: lines, seed: time.Now().UnixNano() % 1000}
}

func (s *simSource) Open(ctx context.Context, addr string) (*meter.Conn, error) {
	return meter.NewConn(addr), nil
}

func (s *simSource) Read(ctx context.Context, conn *meter.Conn) (meter.Reading, error) {
	line := conn.Addr()
	for _, candidate := range s.lines {
		if conn.Addr() == "sim-meter-"+candidate {
			line = candidate
			break
		}
	}
	base := float64(int64(conn.ID())*37%140) + float64(s.seed%7)
	power := base + 45
	return meter.Reading{
		Address:  conn.Addr(),
		Line:     line,
		PowerKW:  power,
		Voltage:  220,
		CurrentA: power * 1000 / 220,
		At:       time.Now(),
	}, nil
}

type simDevice struct{}

func newSimDevice() *simDevice {
	return &simDevice{}
}

func (d *simDevice) Apply(ctx context.Context, m storage.Mode) error {
	return nil
}

func (d *simDevice) Ack(ctx context.Context) bool {
	select {
	case <-ctx.Done():
		return false
	case <-time.After(50 * time.Millisecond):
		return true
	}
}
