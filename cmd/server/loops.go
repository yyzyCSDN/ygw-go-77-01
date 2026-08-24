package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"time"

	"campusmicrogrid/internal/dispatch"
	"campusmicrogrid/internal/grid"
	"campusmicrogrid/internal/load"
)

type Loops struct {
	app     *App
	dataDir string
}

func newLoops(app *App, dataDir string) *Loops {
	return &Loops{app: app, dataDir: dataDir}
}

func (l *Loops) Run(ctx context.Context) {
	go l.meterLoop(ctx)
	go l.dispatchLoop(ctx)
	go l.gridLoop(ctx)
	go l.checkpointLoop(ctx)
}

func (l *Loops) meterLoop(ctx context.Context) {
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			l.pollMeters(ctx)
		}
	}
}

func (l *Loops) pollMeters(ctx context.Context) {
	for _, line := range l.app.store.KnownLines() {
		reading, err := l.app.meterColl.Poll(ctx, "sim-meter-"+line)
		if err != nil {
			continue
		}
		_ = l.app.collector.Report(ctx, load.Reading{
			Line:     reading.Line,
			PowerKW:  reading.PowerKW,
			Voltage:  reading.Voltage,
			CurrentA: reading.CurrentA,
			At:       reading.At,
		})
	}
}

func (l *Loops) dispatchLoop(ctx context.Context) {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			_ = l.runCycle(ctx)
		}
	}
}

func (l *Loops) runCycle(ctx context.Context) error {
	snap := l.app.agg.Aggregate()
	l.app.agg.Writeback(l.app.table, snap)
	plan := l.app.planner.BuildPlan(l.app.store, snap.ThresholdKW)
	cycleCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	err := l.app.executor.Execute(cycleCtx, plan)
	record := dispatch.CycleRecord{
		At:          time.Now(),
		State:       l.app.executor.State(),
		TotalKW:     plan.TotalKW,
		ThresholdKW: plan.ThresholdKW,
		Shave:       plan.Shave,
		Fill:        plan.Fill,
	}
	if err != nil {
		record.Err = err.Error()
	}
	l.app.history.Record(record)
	return err
}

func (l *Loops) gridLoop(ctx context.Context) {
	ticker := time.NewTicker(3 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			sourceOK := l.app.grid.SourceOK()
			switch l.app.grid.State() {
			case grid.StateGridConnected:
				if !sourceOK {
					_ = l.app.grid.Island(ctx, []string{"B1", "B2"})
				}
			case grid.StateIslanded:
				if sourceOK {
					l.app.phaseSync.MarkAligned()
					_ = l.app.grid.Reconnect(ctx, []string{"B1", "B2"})
				}
			}
		}
	}
}

func (l *Loops) checkpointLoop(ctx context.Context) {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			l.writeCheckpoint(ctx)
		}
	}
}

func (l *Loops) writeCheckpoint(ctx context.Context) {
	if l.dataDir == "" {
		return
	}
	if err := os.MkdirAll(l.dataDir, 0o755); err != nil {
		return
	}
	mode, power := l.app.storage.State()
	payload := map[string]any{
		"time":           time.Now().Format(time.RFC3339),
		"gridState":      l.app.grid.State().String(),
		"storageMode":    mode.String(),
		"storagePowerKW": power,
		"totalKW":        l.app.store.TotalKW(),
		"activeHandles":  l.app.meterReg.ActiveCount(),
	}
	data, err := json.Marshal(payload)
	if err != nil {
		return
	}
	_ = os.WriteFile(filepath.Join(l.dataDir, "runtime-state.json"), data, 0o644)
}
