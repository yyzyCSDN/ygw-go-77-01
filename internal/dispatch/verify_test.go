package dispatch_test

import (
	"testing"

	"campusmicrogrid/internal/dispatch"
	"campusmicrogrid/internal/pv"
)

type singleView struct {
	lines []*dispatch.LineEntry
}

func (v *singleView) AllLines() []*dispatch.LineEntry {
	return v.lines
}

func TestPeakUsesLatestThreshold(t *testing.T) {
	peaks := dispatch.NewPeakConfig(100)
	forecast := pv.NewForecast(50)
	planner := dispatch.NewPlanner(peaks, forecast)
	view := &singleView{lines: []*dispatch.LineEntry{{Line: "L1", PowerKW: 150}}}
	first := planner.BuildPlan(view, 100)
	if !first.Shave {
		t.Fatal("150 kW must shave when threshold is 100 kW")
	}
	peaks.Set(250)
	second := planner.BuildPlan(view, 250)
	if second.Shave {
		t.Fatalf("150 kW must not shave after threshold raised to 250, plan threshold = %v", second.ThresholdKW)
	}
	if second.ThresholdKW != 250 {
		t.Fatalf("plan threshold = %v, want 250", second.ThresholdKW)
	}
}
