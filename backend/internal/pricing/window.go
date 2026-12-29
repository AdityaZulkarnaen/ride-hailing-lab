package pricing

import (
	"github.com/AdityaZulkarnaen/ride-hailing-lab/backend/internal/config"
	"math"
	"time"
)

type Counts struct{ Demand, Supply int }
type Sample struct {
	At    time.Time
	Cells map[string]Counts
}
type Window struct {
	Samples []Sample
	EMA     map[string]float64
}

func (w Window) Last() time.Time {
	if len(w.Samples) == 0 {
		return time.Time{}
	}
	return w.Samples[len(w.Samples)-1].At
}

func (w Window) BPS(id string) int64 {
	return max(One, int64(math.Round(w.EMA[id]*float64(One))))
}

// A cell absent from a successful sample counts as zero. A failed read never
// calls Add, so missing observations don't manufacture a supply shortage.
func (w *Window) Add(p config.Pricing, s Sample) bool {
	if s.At.Sub(w.Last()) < time.Duration(p.Sample)*time.Second {
		return false
	}
	cutoff := s.At.Add(-time.Duration(p.Window) * time.Second)
	for len(w.Samples) > 0 && !w.Samples[0].At.After(cutoff) {
		w.Samples = w.Samples[1:]
	}
	w.Samples = append(w.Samples, s)
	if w.EMA == nil {
		w.EMA = map[string]float64{}
	}
	totals := map[string]Counts{}
	for id := range w.EMA {
		totals[id] = Counts{}
	}
	for _, sample := range w.Samples {
		for id, c := range sample.Cells {
			t := totals[id]
			t.Demand += c.Demand
			t.Supply += c.Supply
			totals[id] = t
		}
	}
	for id, t := range totals {
		// Dividing both means by the same sample count cancels the denominator.
		ratio := float64(t.Demand) / float64(max(len(w.Samples), t.Supply))
		ceiling := float64(p.MaxBPS) / float64(One)
		raw := min(ceiling, 1+p.Gain*max(0, ratio-p.Target))
		prior := max(1, w.EMA[id])
		w.EMA[id] = min(ceiling, prior+p.Alpha*(raw-prior))
		if w.BPS(id) == One && t.Demand == 0 {
			delete(w.EMA, id)
		}
	}
	return true
}
