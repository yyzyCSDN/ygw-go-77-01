package pv

import "sync"

type Forecast struct {
	mu    sync.Mutex
	base  float64
	curve []float64
}

func NewForecast(base float64) *Forecast {
	curve := make([]float64, 24)
	for hour := 0; hour < 24; hour++ {
		curve[hour] = base * solarFactor(hour)
	}
	return &Forecast{base: base, curve: curve}
}

func solarFactor(hour int) float64 {
	switch {
	case hour < 6 || hour > 18:
		return 0
	case hour < 9 || hour > 16:
		return 0.4
	case hour < 12:
		return 0.7
	default:
		return 1
	}
}

func (f *Forecast) Predict(hour int) float64 {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.curve[hour%24]
}

func (f *Forecast) Adjust(factor float64) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for i := range f.curve {
		f.curve[i] *= factor
	}
}

func (f *Forecast) Peak() float64 {
	f.mu.Lock()
	defer f.mu.Unlock()
	peak := 0.0
	for _, value := range f.curve {
		if value > peak {
			peak = value
		}
	}
	return peak
}

func (f *Forecast) Base() float64 {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.base
}
