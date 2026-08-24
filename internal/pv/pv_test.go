package pv

import (
	"context"
	"testing"
)

func TestOutputClamp(t *testing.T) {
	ctrl := NewController(500)
	if err := ctrl.SetOutput(context.Background(), 300); err != nil {
		t.Fatal(err)
	}
	if ctrl.Output() != 300 {
		t.Fatalf("output = %v, want 300", ctrl.Output())
	}
	if err := ctrl.SetOutput(context.Background(), 900); err != nil {
		t.Fatal(err)
	}
	if ctrl.Output() != 500 {
		t.Fatalf("output = %v, want 500", ctrl.Output())
	}
	if err := ctrl.SetOutput(context.Background(), -1); err == nil {
		t.Fatal("negative output must fail")
	}
}

func TestForecastShape(t *testing.T) {
	forecast := NewForecast(200)
	if forecast.Predict(3) != 0 {
		t.Fatalf("night output = %v, want 0", forecast.Predict(3))
	}
	if forecast.Predict(12) != 200 {
		t.Fatalf("noon output = %v, want 200", forecast.Predict(12))
	}
	if forecast.Peak() != 200 {
		t.Fatalf("peak = %v, want 200", forecast.Peak())
	}
	forecast.Adjust(0.5)
	if forecast.Predict(12) != 100 {
		t.Fatalf("adjusted noon = %v, want 100", forecast.Predict(12))
	}
}

func TestAvailablePower(t *testing.T) {
	ctrl := NewController(400)
	if ctrl.Available() != 400 {
		t.Fatalf("available = %v, want 400", ctrl.Available())
	}
	_ = ctrl.SetOutput(context.Background(), 150)
	if ctrl.Available() != 250 {
		t.Fatalf("available = %v, want 250", ctrl.Available())
	}
}
