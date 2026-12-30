package config

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"go.yaml.in/yaml/v3"
)

type App struct {
	OSRMTimeout    time.Duration `yaml:"osrm_timeout"`
	Listen         string        `yaml:"listen"`
	RequestTimeout time.Duration `yaml:"request_timeout"`
	MaxConnections int32         `yaml:"max_connections"`
	West           float64       `yaml:"west"`
	East           float64       `yaml:"east"`
	South          float64       `yaml:"south"`
	North          float64       `yaml:"north"`
}

type Matching struct {
	Strategy    string        `yaml:"strategy"`
	BatchWindow time.Duration `yaml:"batch_window"`
	Radius      float64       `yaml:"radius_meters"`
	Limit       int           `yaml:"candidate_limit"`
	MaxAge      time.Duration `yaml:"max_location_age"`
	Poll        time.Duration `yaml:"poll_interval"`
	PageSize    int           `yaml:"page_size"`
	Speed       float64       `yaml:"speed_mps"`
	EarthRadius float64       `yaml:"earth_radius_meters"`
}

type Config struct {
	Events     Events
	Pricing    Pricing
	Simulation Simulation
	App        App
	Matching   Matching
}

func Load(dir string) (Config, error) {
	var c Config
	for name, target := range map[string]any{"events.yaml": &c.Events, "pricing.yaml": &c.Pricing, "app.yaml": &c.App, "matching.yaml": &c.Matching, "simulation.yaml": &c.Simulation} {
		f, err := os.Open(filepath.Join(dir, name))
		if err != nil {
			return c, err
		}
		decoder := yaml.NewDecoder(f)
		decoder.KnownFields(true)
		err = decoder.Decode(target)
		f.Close()
		if err != nil {
			return c, fmt.Errorf("%s: %w", name, err)
		}
	}
	return c, c.validate()
}

func (c Config) validate() error {
	a, m := c.App, c.Matching
	if !c.Events.valid() {
		return fmt.Errorf("invalid settings in events.yaml")
	}
	if !c.Pricing.valid() {
		return fmt.Errorf("invalid pricing settings in pricing.yaml")
	}
	if !c.Simulation.valid(a, m.MaxAge) {
		return fmt.Errorf("invalid simulation settings")
	}
	if a.Listen == "" || a.RequestTimeout <= 0 || a.MaxConnections <= 0 || a.OSRMTimeout <= 0 || a.OSRMTimeout >= a.RequestTimeout {
		return fmt.Errorf("invalid server settings in app.yaml")
	}
	if !(a.West >= -180 && a.West < a.East && a.East <= 180 && a.South >= -85 && a.South < a.North && a.North <= 85) {
		return fmt.Errorf("invalid area in app.yaml")
	}
	if (m.Strategy != "greedy" && m.Strategy != "batched") || m.BatchWindow <= 0 {
		return fmt.Errorf("matching requires strategy greedy or batched and a positive batch_window")
	}
	if m.MaxAge <= 0 || m.MaxAge > 30*time.Second {
		return fmt.Errorf("max_location_age must be in (0s, 30s]")
	}
	if !(m.Radius > 0 && m.Limit > 0 && m.PageSize > 0 && m.Speed > 0 && m.EarthRadius > 0 && m.Poll > 0) {
		return fmt.Errorf("matching settings must be positive")
	}
	return nil
}
