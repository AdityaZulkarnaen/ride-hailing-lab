package config

import "time"

type Simulation struct {
	Tick           time.Duration `yaml:"tick"`
	StreamInterval time.Duration `yaml:"stream_interval"`
	TimeScale      float64       `yaml:"time_scale"`
	MaxDrivers     int           `yaml:"max_drivers"`
	MaxRate        int           `yaml:"max_orders_per_minute"`
	CenterLat      float64       `yaml:"center_lat"`
	CenterLon      float64       `yaml:"center_lon"`
	Spread         float64       `yaml:"spread_degrees"`
}

func (s Simulation) valid(a App, maxAge time.Duration) bool {
	return s.Tick > 0 && s.Tick < maxAge && s.StreamInterval > 0 && s.TimeScale > 0 && s.MaxDrivers > 0 && s.MaxRate > 0 && s.Spread > 0 &&
		s.CenterLat-s.Spread >= a.South && s.CenterLat+s.Spread < a.North && s.CenterLon-s.Spread >= a.West && s.CenterLon+s.Spread < a.East
}
