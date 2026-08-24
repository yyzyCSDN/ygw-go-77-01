package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"time"

	"campusmicrogrid/internal/load"
	"campusmicrogrid/internal/storage"
)

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func readJSON(r *http.Request, dst any) error {
	return json.NewDecoder(r.Body).Decode(dst)
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"status": "ok",
		"time":   time.Now().Format(time.RFC3339),
	})
}

func (s *Server) handleLoadReport(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "POST required"})
		return
	}
	var payload struct {
		Line     string  `json:"line"`
		PowerKW  float64 `json:"powerKW"`
		Voltage  float64 `json:"voltage"`
		CurrentA float64 `json:"currentA"`
	}
	if err := readJSON(r, &payload); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	err := s.app.collector.Report(r.Context(), load.Reading{
		Line:     payload.Line,
		PowerKW:  payload.PowerKW,
		Voltage:  payload.Voltage,
		CurrentA: payload.CurrentA,
		At:       time.Now(),
	})
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleLoadSnapshot(w http.ResponseWriter, r *http.Request) {
	snap := s.app.agg.Aggregate()
	store := s.app.collector.Store()
	writeJSON(w, http.StatusOK, map[string]any{
		"generatedAt":        snap.GeneratedAt,
		"totalKW":            snap.TotalKW,
		"thresholdKW":        snap.ThresholdKW,
		"thresholdVersion":   snap.ThresholdVersion,
		"thresholdUpdatedAt": snap.ThresholdUpdatedAt,
		"thresholdUpdated":   s.app.agg.ThresholdUpdated(),
		"emptyCount":         store.EmptyCount(),
		"lines":              snap.Lines,
	})
}

func (s *Server) handleLoadTable(w http.ResponseWriter, r *http.Request) {
	table := s.app.collector.Table()
	if line := r.URL.Query().Get("line"); line != "" {
		entry, ok := table.Entry(line)
		if !ok {
			writeJSON(w, http.StatusNotFound, map[string]any{"error": "line not found"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"line": entry})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"lines": table.AllLines(),
		"total": table.Total(),
		"count": table.Count(),
	})
}

func (s *Server) handleLoadRank(w http.ResponseWriter, r *http.Request) {
	limit := 0
	if raw := r.URL.Query().Get("limit"); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err == nil {
			limit = parsed
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"items": s.app.ranker.Top(s.app.store, limit),
	})
}

func parseMode(text string) (storage.Mode, error) {
	switch text {
	case "charging":
		return storage.ModeCharge, nil
	case "discharging":
		return storage.ModeDischarge, nil
	case "idle":
		return storage.ModeIdle, nil
	default:
		return storage.ModeIdle, errors.New("unknown storage mode")
	}
}

func (s *Server) handleStorageMode(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "POST required"})
		return
	}
	var payload struct {
		Mode string `json:"mode"`
	}
	if err := readJSON(r, &payload); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	mode, err := parseMode(payload.Mode)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	if err := s.app.storageSched.Enqueue(mode); err != nil {
		writeJSON(w, http.StatusConflict, map[string]any{"error": err.Error()})
		return
	}
	if err := s.app.storageSched.Drain(r.Context()); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "mode": mode.String()})
}

func (s *Server) handleStorageState(w http.ResponseWriter, r *http.Request) {
	mode, power := s.app.storage.State()
	next, hasNext := s.app.storageSched.Peek()
	writeJSON(w, http.StatusOK, map[string]any{
		"mode":            mode.String(),
		"powerKW":         power,
		"soc":             s.app.storage.SoC(),
		"capacityKW":      s.app.storage.Capacity(),
		"chargeRateKW":    s.app.storage.Rate(storage.ModeCharge),
		"dischargeRateKW": s.app.storage.Rate(storage.ModeDischarge),
		"ackWaits":        s.app.storage.AckWaits(),
		"pendingOps":      s.app.storageSched.Pending(),
		"nextMode":        nextModeString(next, hasNext),
	})
}

func nextModeString(next storage.Mode, hasNext bool) string {
	if !hasNext {
		return ""
	}
	return next.String()
}

func (s *Server) handleDispatchRun(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "POST required"})
		return
	}
	if err := s.app.loops.runCycle(r.Context()); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":    true,
		"state": s.app.executor.State(),
	})
}

func (s *Server) handleDispatchPeak(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "POST required"})
		return
	}
	var payload struct {
		ThresholdKW float64 `json:"thresholdKW"`
	}
	if err := readJSON(r, &payload); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	s.app.peaks.Set(payload.ThresholdKW)
	threshold, version := s.app.peaks.Current()
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":               true,
		"thresholdKW":      threshold,
		"thresholdVersion": version,
	})
}

func (s *Server) handleDispatchPlan(w http.ResponseWriter, r *http.Request) {
	snap := s.app.agg.Aggregate()
	plan := s.app.planner.BuildPlan(s.app.store, snap.ThresholdKW)
	statusMode, statusPower := s.app.executor.StorageStatus()
	lastPlan := s.app.executor.LastPlan()
	writeJSON(w, http.StatusOK, map[string]any{
		"state":                s.app.executor.State(),
		"generatedAt":          plan.GeneratedAt,
		"totalKW":              plan.TotalKW,
		"thresholdKW":          plan.ThresholdKW,
		"shave":                plan.Shave,
		"fill":                 plan.Fill,
		"storageMode":          plan.StorageMode,
		"storageStatusMode":    statusMode,
		"storageStatusPowerKW": statusPower,
		"skipped":              plan.Skipped,
		"loadedCount":          len(plan.LoadedLines),
		"thresholdVersion":     plan.ThresholdVersion,
		"lastSettleAt":         s.app.executor.LastSettleAt(),
		"lastExecutedAt":       lastPlan.GeneratedAt,
		"commandCount":         len(plan.Commands),
	})
}

func (s *Server) handleDispatchHistory(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"records":  s.app.history.Recent(20),
		"stats":    s.app.history.Stats(),
		"cutCount": s.app.executor.CutCount(),
	})
}

func (s *Server) handleGridLoss(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "POST required"})
		return
	}
	s.app.grid.SetSource(false)
	if err := s.app.grid.Island(r.Context(), []string{"B1", "B2"}); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "state": s.app.grid.State().String()})
}

func (s *Server) handleGridRestore(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "POST required"})
		return
	}
	s.app.grid.SetSource(true)
	if err := s.app.grid.Reconnect(r.Context(), []string{"B1", "B2"}); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "state": s.app.grid.State().String()})
}

func (s *Server) handleGridState(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"state":        s.app.grid.State().String(),
		"sourceOK":     s.app.grid.SourceOK(),
		"syncAttempts": s.app.grid.SyncAttempts(),
		"syncError":    syncErrString(s.app.phaseSync.LastError()),
	})
}

func syncErrString(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

func (s *Server) handleGridBreakers(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"breakers": s.app.grid.BreakerStatus(),
		"ops":      s.app.grid.OpCount(),
	})
}

func (s *Server) handlePvOutput(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, http.StatusOK, map[string]any{
			"outputKW":       s.app.pv.Output(),
			"ratedKW":        s.app.pv.Rated(),
			"availableKW":    s.app.pv.Available(),
			"forecastPeakKW": s.app.forecast.Peak(),
			"forecastBaseKW": s.app.forecast.Base(),
		})
	case http.MethodPost:
		var payload struct {
			OutputKW float64 `json:"outputKW"`
		}
		if err := readJSON(r, &payload); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		if err := s.app.pv.SetOutput(r.Context(), payload.OutputKW); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "outputKW": s.app.pv.Output()})
	default:
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "GET or POST required"})
	}
}

func (s *Server) handlePvForecast(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "POST required"})
		return
	}
	var payload struct {
		Factor float64 `json:"factor"`
	}
	if err := readJSON(r, &payload); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	s.app.forecast.Adjust(payload.Factor)
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":             true,
		"forecastBaseKW": s.app.forecast.Base(),
		"forecastPeakKW": s.app.forecast.Peak(),
	})
}

func (s *Server) handleMeterReadings(w http.ResponseWriter, r *http.Request) {
	reg := s.app.meterColl.Registry()
	writeJSON(w, http.StatusOK, map[string]any{
		"readings":         s.app.meterColl.Readings(),
		"open":             reg.OpenCount(),
		"closed":           reg.CloseCount(),
		"active":           reg.ActiveCount(),
		"activeAgeSeconds": int(reg.ActiveAge().Seconds()),
		"rejected":         s.app.quality.Rejected(),
		"qualityError":     s.app.quality.LastError(),
		"closeFailures":    s.app.meterColl.CloseFailures(),
	})
}

func (s *Server) handleAlarms(w http.ResponseWriter, r *http.Request) {
	last, hasLast := s.app.alarms.Last()
	lastEvent := map[string]any{}
	if hasLast {
		lastEvent = map[string]any{
			"source":  last.Source,
			"kind":    last.Kind,
			"message": last.Message,
			"at":      last.At,
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"count":              s.app.alarms.Count(),
		"events":             s.app.alarms.Events(),
		"last":               lastEvent,
		"dedupWindowSeconds": int(s.app.alarmDedup.Window().Seconds()),
	})
}

func (s *Server) handleAlarmsClear(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "POST required"})
		return
	}
	s.app.alarms.Clear()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "count": s.app.alarms.Count()})
}

func (s *Server) handleSystemStatus(w http.ResponseWriter, r *http.Request) {
	mode, power := s.app.storage.State()
	snap := s.app.agg.Aggregate()
	writeJSON(w, http.StatusOK, map[string]any{
		"gridState":      s.app.grid.State().String(),
		"storageMode":    mode.String(),
		"storagePowerKW": power,
		"pvOutputKW":     s.app.pv.Output(),
		"totalKW":        snap.TotalKW,
		"thresholdKW":    snap.ThresholdKW,
		"executorState":  s.app.executor.State(),
		"alarmCount":     s.app.alarms.Count(),
		"meterActive":    s.app.meterReg.ActiveCount(),
		"dispatchCycles": s.app.history.Len(),
	})
}
