package dispatch

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"sync"
	"time"

	"campusmicrogrid/internal/grid"
	"campusmicrogrid/internal/pv"
	"campusmicrogrid/internal/storage"
)

var ErrAckTimeout = errors.New("dispatch ack timeout")

type Table struct {
	mu    sync.Mutex
	lines map[string]*LineEntry
	total float64
}

func NewTable() *Table {
	return &Table{lines: make(map[string]*LineEntry)}
}

func (t *Table) Apply(e LineEntry) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if prev, ok := t.lines[e.Line]; ok {
		e.Count = prev.Count + 1
	} else {
		e.Count = 1
	}
	t.lines[e.Line] = &e
	t.recompute()
}

func (t *Table) ApplyDelta(delta []LineEntry) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, e := range delta {
		if prev, ok := t.lines[e.Line]; ok {
			e.Count = prev.Count + 1
		} else {
			e.Count = 1
		}
		t.lines[e.Line] = &e
	}
	t.recompute()
}

func (t *Table) ApplySnapshot(snapshot []LineEntry) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, e := range snapshot {
		if cur, ok := t.lines[e.Line]; ok && cur.UpdatedAt.After(e.UpdatedAt) {
			continue
		}
		if prev, ok := t.lines[e.Line]; ok {
			e.Count = prev.Count + 1
		} else {
			e.Count = 1
		}
		t.lines[e.Line] = &e
	}
	t.recompute()
}

func (t *Table) recompute() {
	total := 0.0
	for _, entry := range t.lines {
		total += entry.PowerKW
	}
	t.total = total
}

func (t *Table) AllLines() []LineEntry {
	t.mu.Lock()
	defer t.mu.Unlock()
	ids := make([]string, 0, len(t.lines))
	for id := range t.lines {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	out := make([]LineEntry, 0, len(ids))
	for _, id := range ids {
		out = append(out, *t.lines[id])
	}
	return out
}

func (t *Table) Total() float64 {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.total
}

func (t *Table) Count() int {
	t.mu.Lock()
	defer t.mu.Unlock()
	return len(t.lines)
}

func (t *Table) Entry(line string) (LineEntry, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	entry, ok := t.lines[line]
	if !ok {
		return LineEntry{}, false
	}
	return *entry, true
}

type Planner struct {
	peaks    *PeakConfig
	forecast *pv.Forecast
}

func NewPlanner(peaks *PeakConfig, forecast *pv.Forecast) *Planner {
	return &Planner{peaks: peaks, forecast: forecast}
}

func (p *Planner) BuildPlan(view LoadView, threshold float64) Plan {
	lines := view.AllLines()
	_, version := p.peaks.Current()
	updatedAt := p.peaks.UpdatedAt()
	plan := Plan{
		GeneratedAt:        time.Now(),
		ThresholdKW:        threshold,
		ThresholdVersion:   version,
		ThresholdUpdatedAt: updatedAt,
	}
	total := 0.0
	for _, entry := range lines {
		if entry == nil || entry.PowerKW <= 0 {
			plan.Skipped++
			continue
		}
		total += entry.PowerKW
		plan.Commands = append(plan.Commands, Command{
			Kind:  "load",
			Line:  entry.Line,
			Value: entry.PowerKW,
		})
		plan.LoadedLines = append(plan.LoadedLines, entry.Line)
	}
	plan.TotalKW = total
	if total > threshold {
		plan.Shave = true
		plan.StorageMode = "discharging"
		plan.Commands = append(plan.Commands, Command{
			Kind:  "storage",
			Mode:  "discharge",
			Value: total - threshold,
		})
	} else if total < threshold*0.6 {
		plan.Fill = true
		plan.StorageMode = "charging"
		plan.Commands = append(plan.Commands, Command{
			Kind:  "storage",
			Mode:  "charge",
			Value: threshold*0.6 - total,
		})
	} else {
		plan.StorageMode = "idle"
	}
	plan.Commands = append(plan.Commands, Command{
		Kind:  "pv",
		Value: p.forecast.Predict(time.Now().Hour()),
	})
	return plan
}

type Executor struct {
	mu           sync.Mutex
	storage      *storage.Controller
	pv           *pv.Controller
	grid         *grid.Controller
	state        string
	ackTimeout   time.Duration
	lastPlan     Plan
	cuts         []string
	lastSettleAt time.Time
}

func NewExecutor(s *storage.Controller, pv *pv.Controller, g *grid.Controller, ackTimeout time.Duration) *Executor {
	return &Executor{
		storage:    s,
		pv:         pv,
		grid:       g,
		state:      "idle",
		ackTimeout: ackTimeout,
	}
}

func (e *Executor) Execute(ctx context.Context, plan Plan) error {
	e.setState("dispatching")
	for _, cmd := range plan.Commands {
		if cmd.Kind == "load" {
			continue
		}
		if err := e.applyCommand(ctx, cmd); err != nil {
			e.setState("failed")
			return err
		}
	}
	e.mu.Lock()
	e.lastPlan = plan
	e.mu.Unlock()
	return e.settle(ctx, plan)
}

func (e *Executor) applyCommand(ctx context.Context, cmd Command) error {
	switch cmd.Kind {
	case "storage":
		mode := storage.ModeIdle
		switch cmd.Mode {
		case "charge":
			mode = storage.ModeCharge
		case "discharge":
			mode = storage.ModeDischarge
		}
		if err := e.storage.SetMode(ctx, mode); err != nil {
			return err
		}
		switch mode {
		case storage.ModeCharge:
			return e.storage.ApplyCharge(ctx, cmd.Value)
		case storage.ModeDischarge:
			return e.storage.ApplyDischarge(ctx, cmd.Value)
		}
		return nil
	case "pv":
		return e.pv.SetOutput(ctx, cmd.Value)
	case "grid":
		if cmd.Mode == "island" {
			return e.grid.Island(ctx, []string{cmd.Line})
		}
		return e.PeakShave(ctx, []string{cmd.Line})
	default:
		return fmt.Errorf("dispatch: unknown command kind %s", cmd.Kind)
	}
}

func (e *Executor) PeakShave(ctx context.Context, cut []string) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	for _, id := range cut {
		if !e.grid.CanShave(id) {
			continue
		}
		e.cuts = append(e.cuts, id)
		if err := e.grid.Shave(ctx, []string{id}); err != nil {
			return err
		}
	}
	return nil
}

func (e *Executor) CutCount() int {
	e.mu.Lock()
	defer e.mu.Unlock()
	return len(e.cuts)
}

func (e *Executor) settle(ctx context.Context, plan Plan) error {
	waitCtx, cancel := context.WithTimeout(ctx, e.ackTimeout)
	defer cancel()
	ackCh := make(chan bool, 1)
	go func() {
		ackCh <- e.storage.Ack(waitCtx)
	}()
	select {
	case ok := <-ackCh:
		if !ok {
			// The PCS accepted the command but never confirmed it took effect,
			// i.e. storage never actually discharged. Roll the reported mode
			// back so /storage/state stops advertising a phantom discharge and
			// the evening peak is no longer carried by the grid in silence.
			e.storage.RevertUnconfirmed(ctx)
			return e.failSettle(ErrAckTimeout)
		}
	case <-waitCtx.Done():
		e.storage.RevertUnconfirmed(ctx)
		return e.failSettle(waitCtx.Err())
	}
	// Ack succeeded — the device confirmed the switch actually executed, so
	// the reported mode is now real. Clear the unconfirmed marker.
	e.storage.Confirm()
	e.mu.Lock()
	e.lastSettleAt = time.Now()
	e.mu.Unlock()
	e.setState("settled")
	return nil
}

func (e *Executor) LastSettleAt() time.Time {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.lastSettleAt
}

func (e *Executor) failSettle(err error) error {
	e.setState("failed")
	return fmt.Errorf("dispatch settle: %w", err)
}

func (e *Executor) State() string {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.state
}

func (e *Executor) StorageStatus() (string, float64) {
	mode, power := e.storage.State()
	return mode.String(), power
}

func (e *Executor) LastPlan() Plan {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.lastPlan
}

func (e *Executor) setState(state string) {
	e.mu.Lock()
	e.state = state
	e.mu.Unlock()
}
