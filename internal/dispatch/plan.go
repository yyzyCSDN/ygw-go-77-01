package dispatch

import "time"

type LineEntry struct {
	Line      string
	PowerKW   float64
	Voltage   float64
	CurrentA  float64
	Count     int
	UpdatedAt time.Time
}

type LoadView interface {
	AllLines() []*LineEntry
}

type Command struct {
	Kind  string
	Mode  string
	Value float64
	Line  string
}

type Plan struct {
	GeneratedAt        time.Time
	TotalKW            float64
	ThresholdKW        float64
	ThresholdVersion   int
	ThresholdUpdatedAt time.Time
	Shave              bool
	Fill               bool
	StorageMode        string
	Skipped            int
	LoadedLines        []string
	Commands           []Command
}
