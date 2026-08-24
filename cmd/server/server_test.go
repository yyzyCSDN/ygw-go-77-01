package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestRoutesHealthAndReport(t *testing.T) {
	app := BuildApp("")
	handler := app.server.routes()
	health := httptest.NewRecorder()
	handler.ServeHTTP(health, httptest.NewRequest(http.MethodGet, "/health", nil))
	if health.Code != http.StatusOK {
		t.Fatalf("health code = %d", health.Code)
	}

	payload := bytes.NewBufferString(`{"line":"L1","powerKW":120,"voltage":220,"currentA":5}`)
	report := httptest.NewRecorder()
	handler.ServeHTTP(report, httptest.NewRequest(http.MethodPost, "/api/load/report", payload))
	if report.Code != http.StatusOK {
		t.Fatalf("report code = %d body=%s", report.Code, report.Body.String())
	}

	snapshot := httptest.NewRecorder()
	handler.ServeHTTP(snapshot, httptest.NewRequest(http.MethodGet, "/api/load/snapshot", nil))
	if snapshot.Code != http.StatusOK {
		t.Fatalf("snapshot code = %d", snapshot.Code)
	}
	var snapBody map[string]any
	if err := json.Unmarshal(snapshot.Body.Bytes(), &snapBody); err != nil {
		t.Fatal(err)
	}
	if snapBody["totalKW"] == nil {
		t.Fatal("snapshot missing totalKW")
	}

	table := httptest.NewRecorder()
	handler.ServeHTTP(table, httptest.NewRequest(http.MethodGet, "/api/load/table", nil))
	if table.Code != http.StatusOK {
		t.Fatalf("table code = %d", table.Code)
	}
}

func TestRoutesStorageAndDispatch(t *testing.T) {
	app := BuildApp("")
	handler := app.server.routes()
	mode := httptest.NewRecorder()
	handler.ServeHTTP(mode, httptest.NewRequest(http.MethodPost, "/api/storage/mode", bytes.NewBufferString(`{"mode":"charging"}`)))
	if mode.Code != http.StatusOK {
		t.Fatalf("mode code = %d body=%s", mode.Code, mode.Body.String())
	}
	state := httptest.NewRecorder()
	handler.ServeHTTP(state, httptest.NewRequest(http.MethodGet, "/api/storage/state", nil))
	if state.Code != http.StatusOK {
		t.Fatalf("state code = %d", state.Code)
	}
	var stateBody map[string]any
	if err := json.Unmarshal(state.Body.Bytes(), &stateBody); err != nil {
		t.Fatal(err)
	}
	if stateBody["mode"] != "charging" {
		t.Fatalf("mode = %v, want charging", stateBody["mode"])
	}

	run := httptest.NewRecorder()
	handler.ServeHTTP(run, httptest.NewRequest(http.MethodPost, "/api/dispatch/run", nil))
	if run.Code != http.StatusOK {
		t.Fatalf("dispatch run code = %d body=%s", run.Code, run.Body.String())
	}
	plan := httptest.NewRecorder()
	handler.ServeHTTP(plan, httptest.NewRequest(http.MethodGet, "/api/dispatch/plan", nil))
	if plan.Code != http.StatusOK {
		t.Fatalf("plan code = %d", plan.Code)
	}
}

func TestRoutesGridAndAlarms(t *testing.T) {
	app := BuildApp("")
	handler := app.server.routes()
	loss := httptest.NewRecorder()
	handler.ServeHTTP(loss, httptest.NewRequest(http.MethodPost, "/api/grid/loss", nil))
	if loss.Code != http.StatusOK {
		t.Fatalf("grid loss code = %d body=%s", loss.Code, loss.Body.String())
	}
	gridState := httptest.NewRecorder()
	handler.ServeHTTP(gridState, httptest.NewRequest(http.MethodGet, "/api/grid/state", nil))
	if gridState.Code != http.StatusOK {
		t.Fatalf("grid state code = %d", gridState.Code)
	}
	alarms := httptest.NewRecorder()
	handler.ServeHTTP(alarms, httptest.NewRequest(http.MethodGet, "/api/alarms", nil))
	if alarms.Code != http.StatusOK {
		t.Fatalf("alarms code = %d", alarms.Code)
	}
	var alarmsBody map[string]any
	if err := json.Unmarshal(alarms.Body.Bytes(), &alarmsBody); err != nil {
		t.Fatal(err)
	}
	if alarmsBody["count"].(float64) < 1 {
		t.Fatalf("expected at least one island alarm, got %v", alarmsBody["count"])
	}
}
