package config

import "math"

type Pricing struct {
	Base          int64   `yaml:"base_idr"`
	PerKM         int64   `yaml:"per_km_idr"`
	PerMinute     int64   `yaml:"per_minute_idr"`
	Minimum       int64   `yaml:"minimum_idr"`
	TTL           int     `yaml:"quote_ttl_seconds"`
	Size          float64 `yaml:"cell_size_meters"`
	Sample        int     `yaml:"sample_seconds"`
	Window        int     `yaml:"window_seconds"`
	Target        float64 `yaml:"target_ratio"`
	Gain          float64 `yaml:"gain"`
	Alpha         float64 `yaml:"alpha"`
	MaxBPS        int64   `yaml:"max_surge_bps"`
	SpikeRate     int     `yaml:"spike_orders_per_minute"`
	SpikeDuration int     `yaml:"spike_duration_seconds"`
}

func (p Pricing) valid() bool {
	return p.Base >= 0 && p.PerKM >= 0 && p.PerMinute >= 0 && p.Minimum >= 0 &&
		p.TTL > 0 && p.TTL <= 86400 && p.Size >= 1 && !math.IsInf(p.Size, 0) &&
		p.Sample > 0 && p.Window >= p.Sample && p.Window <= 86400 &&
		p.Target >= 0 && p.Gain >= 0 && !math.IsInf(p.Gain+p.Target, 0) &&
		p.Alpha > 0 && p.Alpha <= 1 && p.MaxBPS >= 10000 && p.MaxBPS <= 1000000 &&
		p.SpikeRate > 0 && p.SpikeRate <= 600 && p.SpikeDuration > 0 && p.SpikeDuration <= 3600
}
