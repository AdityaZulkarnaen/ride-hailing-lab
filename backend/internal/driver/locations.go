package driver

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/AdityaZulkarnaen/ride-hailing-lab/backend/internal/routing"
	"github.com/redis/go-redis/v9"
)

type Position struct {
	routing.Point
	ObservedAt time.Time `json:"observed_at"`
	IsEstimate bool      `json:"is_estimate"`
}

func (p Position) Fresh(now time.Time, maxAge time.Duration) bool {
	age := now.Sub(p.ObservedAt)
	return age >= 0 && age <= maxAge
}

type Locations struct {
	Redis  *redis.Client
	RunID  string
	MaxAge time.Duration
}

func (l Locations) geoKey() string       { return "run:{" + l.RunID + "}:geo" }
func (l Locations) key(id string) string { return "run:{" + l.RunID + "}:driver:" + id }

var ErrOutdated = errors.New("outdated location")

// Store exact coordinates alongside the GEO index. Lua checks timestamp and
// updates both keys without allowing a concurrent writer to interleave.
var savePosition = redis.NewScript(`
local previous = redis.call('HGET', KEYS[2], 'us')
if previous and tonumber(previous) > tonumber(ARGV[4]) then return 0 end
redis.call('GEOADD', KEYS[1], ARGV[2], ARGV[3], ARGV[1])
redis.call('HSET', KEYS[2], 'lon', ARGV[2], 'lat', ARGV[3], 'us', ARGV[4], 'estimate', ARGV[6])
redis.call('PEXPIRE', KEYS[2], ARGV[5])
return 1
`)

func (l Locations) Save(ctx context.Context, id string, p Position) error {
	if !p.Fresh(time.Now(), l.MaxAge) {
		return ErrOutdated
	}
	result, err := savePosition.Run(ctx, l.Redis, []string{l.geoKey(), l.key(id)}, id, p.Lon, p.Lat, p.ObservedAt.UnixMicro(), l.MaxAge.Milliseconds()+1, p.IsEstimate).Int()
	if err != nil {
		return err
	}
	if result == 0 {
		return ErrOutdated
	}
	return nil
}

type Candidate struct {
	ID       string
	Distance float64
	Position
}

func (l Locations) Nearby(ctx context.Context, p routing.Point, radius float64) ([]string, error) {
	return l.Redis.GeoSearch(ctx, l.geoKey(), &redis.GeoSearchQuery{
		Longitude: p.Lon, Latitude: p.Lat, Radius: radius, RadiusUnit: "m", Sort: "ASC",
	}).Result()
}

// Read uses a pipeline for a group of drivers. Missing metadata means the
// location expired even if the driver's ID is still in the GEO index.
func (l Locations) Read(ctx context.Context, ids []string) (map[string]Position, error) {
	positions := make(map[string]Position, len(ids))
	if len(ids) == 0 {
		return positions, nil
	}
	pipe := l.Redis.Pipeline()
	cmds := make([]*redis.MapStringStringCmd, len(ids))
	for i, id := range ids {
		cmds[i] = pipe.HGetAll(ctx, l.key(id))
	}
	if _, err := pipe.Exec(ctx); err != nil {
		return nil, err
	}
	now := time.Now()
	for i, cmd := range cmds {
		values := cmd.Val()
		if len(values) == 0 {
			continue
		}
		us, e1 := strconv.ParseInt(values["us"], 10, 64)
		lat, e2 := strconv.ParseFloat(values["lat"], 64)
		lon, e3 := strconv.ParseFloat(values["lon"], 64)
		if e1 != nil || e2 != nil || e3 != nil {
			return nil, fmt.Errorf("invalid position for %s", ids[i])
		}
		pos := Position{Point: routing.Point{Lat: lat, Lon: lon}, ObservedAt: time.UnixMicro(us).UTC(), IsEstimate: values["estimate"] == "1"}
		if pos.Fresh(now, l.MaxAge) {
			positions[ids[i]] = pos
		}
	}
	return positions, nil
}
