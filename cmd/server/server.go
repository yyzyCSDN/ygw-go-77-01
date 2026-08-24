package main

import (
	"context"
	"net/http"
	"os"
	"time"
)

type Server struct {
	app        *App
	httpServer *http.Server
	console    []byte
}

func newServer(app *App) *Server {
	return &Server{app: app, console: loadConsoleHTML()}
}

func loadConsoleHTML() []byte {
	content, err := os.ReadFile("web/console.html")
	if err != nil {
		return []byte("console unavailable")
	}
	return content
}

func (s *Server) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/", s.handleIndex)
	mux.HandleFunc("/health", s.handleHealth)
	mux.HandleFunc("/api/load/report", s.handleLoadReport)
	mux.HandleFunc("/api/load/snapshot", s.handleLoadSnapshot)
	mux.HandleFunc("/api/load/table", s.handleLoadTable)
	mux.HandleFunc("/api/load/rank", s.handleLoadRank)
	mux.HandleFunc("/api/storage/mode", s.handleStorageMode)
	mux.HandleFunc("/api/storage/state", s.handleStorageState)
	mux.HandleFunc("/api/dispatch/run", s.handleDispatchRun)
	mux.HandleFunc("/api/dispatch/peak", s.handleDispatchPeak)
	mux.HandleFunc("/api/dispatch/plan", s.handleDispatchPlan)
	mux.HandleFunc("/api/dispatch/history", s.handleDispatchHistory)
	mux.HandleFunc("/api/grid/loss", s.handleGridLoss)
	mux.HandleFunc("/api/grid/restore", s.handleGridRestore)
	mux.HandleFunc("/api/grid/state", s.handleGridState)
	mux.HandleFunc("/api/grid/breakers", s.handleGridBreakers)
	mux.HandleFunc("/api/pv/output", s.handlePvOutput)
	mux.HandleFunc("/api/pv/forecast", s.handlePvForecast)
	mux.HandleFunc("/api/meter/readings", s.handleMeterReadings)
	mux.HandleFunc("/api/alarms", s.handleAlarms)
	mux.HandleFunc("/api/alarms/clear", s.handleAlarmsClear)
	mux.HandleFunc("/api/system/status", s.handleSystemStatus)
	return mux
}

func (s *Server) Start(ctx context.Context, addr string) error {
	s.httpServer = &http.Server{
		Addr:              addr,
		Handler:           s.routes(),
		ReadHeaderTimeout: 5 * time.Second,
	}
	errCh := make(chan error, 1)
	go func() {
		errCh <- s.httpServer.ListenAndServe()
	}()
	select {
	case err := <-errCh:
		return err
	case <-time.After(80 * time.Millisecond):
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (s *Server) Shutdown(ctx context.Context) error {
	if s.httpServer == nil {
		return nil
	}
	return s.httpServer.Shutdown(ctx)
}

func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write(s.console)
}
