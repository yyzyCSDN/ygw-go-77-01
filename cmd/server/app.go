package main

import (
	"context"
	"time"

	"campusmicrogrid/internal/alarm"
	"campusmicrogrid/internal/dispatch"
	"campusmicrogrid/internal/grid"
	"campusmicrogrid/internal/load"
	"campusmicrogrid/internal/meter"
	"campusmicrogrid/internal/pv"
	"campusmicrogrid/internal/storage"
)

type App struct {
	knownLines   []string
	store        *load.Store
	collector    *load.Collector
	agg          *load.Aggregator
	table        *dispatch.Table
	peaks        *dispatch.PeakConfig
	planner      *dispatch.Planner
	executor     *dispatch.Executor
	history      *dispatch.History
	storage      *storage.Controller
	storageSched *storage.Scheduler
	pv           *pv.Controller
	forecast     *pv.Forecast
	grid         *grid.Controller
	phaseSync    *grid.PhaseSync
	gear         *grid.SwitchGear
	meterReg     *meter.Registry
	meterColl    *meter.Collector
	quality      *meter.Quality
	ranker       *load.Ranker
	alarms       *alarm.Manager
	alarmDedup   *alarm.Deduplicator
	server       *Server
	loops        *Loops
}

func BuildApp(dataDir string) *App {
	knownLines := []string{"L1", "L2", "L3", "L4", "L5"}
	store := load.NewStore(knownLines, 4)
	peaks := dispatch.NewPeakConfig(1200)
	table := dispatch.NewTable()
	collector := load.NewCollector(store, table)
	agg := load.NewAggregator(store, peaks)
	forecast := pv.NewForecast(320)
	planner := dispatch.NewPlanner(peaks, forecast)
	alarmDedup := alarm.NewDeduplicator(30 * time.Second)
	notifier := alarm.NewLogNotifier()
	alarms := alarm.NewManager(alarmDedup, notifier)
	storageCtrl := storage.NewController(newSimDevice(), 800, alarms)
	storageSched := storage.NewScheduler(storageCtrl)
	pvCtrl := pv.NewController(500)
	gear := grid.NewSwitchGear([]string{"B1", "B2", "B3", "B4"})
	phaseSync := grid.NewPhaseSync(800 * time.Millisecond)
	gridCtrl := grid.NewController(gear, phaseSync, alarms)
	executor := dispatch.NewExecutor(storageCtrl, pvCtrl, gridCtrl, 1500*time.Millisecond)
	history := dispatch.NewHistory(50)
	meterReg := meter.NewRegistry()
	meterSrc := newSimSource(knownLines)
	quality := meter.NewQuality(220, 0, 500)
	meterColl := meter.NewCollector(meterReg, meterSrc, quality)
	ranker := load.NewRanker()

	app := &App{
		knownLines:   knownLines,
		store:        store,
		collector:    collector,
		agg:          agg,
		table:        table,
		peaks:        peaks,
		planner:      planner,
		executor:     executor,
		history:      history,
		storage:      storageCtrl,
		storageSched: storageSched,
		pv:           pvCtrl,
		forecast:     forecast,
		grid:         gridCtrl,
		phaseSync:    phaseSync,
		gear:         gear,
		meterReg:     meterReg,
		meterColl:    meterColl,
		quality:      quality,
		ranker:       ranker,
		alarms:       alarms,
		alarmDedup:   alarmDedup,
	}
	app.server = newServer(app)
	app.loops = newLoops(app, dataDir)
	return app
}

func (a *App) Start(ctx context.Context, addr string) error {
	a.loops.Run(ctx)
	return a.server.Start(ctx, addr)
}

func (a *App) Shutdown(ctx context.Context) error {
	return a.server.Shutdown(ctx)
}
