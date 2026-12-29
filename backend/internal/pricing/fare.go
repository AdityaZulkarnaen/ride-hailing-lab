package pricing

import (
	"errors"
	"math"

	"github.com/AdityaZulkarnaen/ride-hailing-lab/backend/internal/config"
)

const One int64 = 10000

type Fare struct {
	Currency   string `json:"currency"`
	Base       int64  `json:"base_idr"`
	Distance   int64  `json:"distance_idr"`
	Time       int64  `json:"time_idr"`
	Subtotal   int64  `json:"subtotal_idr"`
	BPS        int64  `json:"surge_bps"`
	Extra      int64  `json:"surge_extra_idr"`
	Adjustment int64  `json:"minimum_adjustment_idr"`
	Total      int64  `json:"total_idr"`
}

var errRange = errors.New("fare inputs out of range")

// Round each component half up. Check both the product and the rounding offset.
func charge(units, rate, divisor int64) (int64, error) {
	if units < 0 || rate < 0 || (rate > 0 && units > (math.MaxInt64-divisor/2)/rate) {
		return 0, errRange
	}
	return (units*rate + divisor/2) / divisor, nil
}

func Calculate(p config.Pricing, meters, seconds, bps int64) (Fare, error) {
	if bps < One || bps > p.MaxBPS {
		return Fare{}, errRange
	}
	distance, err := charge(meters, p.PerKM, 1000)
	if err != nil {
		return Fare{}, err
	}
	duration, err := charge(seconds, p.PerMinute, 60)
	if err != nil {
		return Fare{}, err
	}
	if p.Base > math.MaxInt64-distance || p.Base+distance > math.MaxInt64-duration {
		return Fare{}, errRange
	}
	subtotal := p.Base + distance + duration
	surged, err := charge(subtotal, bps, One)
	if err != nil {
		return Fare{}, err
	}
	total := max(surged, p.Minimum)
	return Fare{Currency: "IDR", Base: p.Base, Distance: distance, Time: duration, Subtotal: subtotal, BPS: bps, Extra: surged - subtotal, Adjustment: total - surged, Total: total}, nil
}
