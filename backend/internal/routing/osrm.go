package routing

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"strconv"
	"strings"
)

type OSRM struct {
	URL      string
	Client   *http.Client
	Fallback StraightLine
}

func coordinate(p Point) string { return fmt.Sprintf("%.7f,%.7f", p.Lon, p.Lat) }

func (o OSRM) fetch(ctx context.Context, path string, dest any) string {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(o.URL, "/")+path, nil)
	if err != nil {
		return "invalid_url"
	}
	res, err := o.Client.Do(req)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			return "osrm_timeout"
		}
		return "osrm_unavailable"
	}
	defer res.Body.Close()
	if res.StatusCode >= 500 {
		return "osrm_unavailable"
	}
	if json.NewDecoder(io.LimitReader(res.Body, 4<<20)).Decode(dest) != nil {
		return "invalid_response"
	}
	return ""
}

func (o OSRM) Route(ctx context.Context, from, to Point) (Estimate, error) {
	var response struct {
		Code   string
		Routes []struct {
			Distance *float64
			Duration *float64
			Geometry Geometry
		}
	}
	path := "/route/v1/driving/" + coordinate(from) + ";" + coordinate(to) + "?overview=full&geometries=geojson"
	reason := o.fetch(ctx, path, &response)
	if ctx.Err() != nil {
		return Estimate{}, ctx.Err()
	}
	if reason == "" && response.Code == "Ok" && len(response.Routes) > 0 {
		r := response.Routes[0]
		if r.Distance != nil && r.Duration != nil && *r.Distance >= 0 && *r.Duration >= 0 && r.Geometry.Type == "LineString" && len(r.Geometry.Coordinates) >= 2 {
			return Estimate{DistanceMeters: *r.Distance, DurationSeconds: *r.Duration, Estimator: "osrm", Geometry: r.Geometry}, nil
		}
	}
	if reason == "" {
		reason = "no_route"
	}
	e, err := o.Fallback.Route(ctx, from, to)
	e.FallbackReason = reason
	return e, err
}

func (o OSRM) PickupETAs(ctx context.Context, drivers []Point, pickup Point) ([]Estimate, error) {
	if len(drivers) == 0 {
		return nil, nil
	}
	coords := make([]string, 0, len(drivers)+1)
	sources := make([]string, len(drivers))
	for i, p := range drivers {
		coords = append(coords, coordinate(p))
		sources[i] = strconv.Itoa(i)
	}
	coords = append(coords, coordinate(pickup))
	path := "/table/v1/driving/" + strings.Join(coords, ";") + "?sources=" + strings.Join(sources, ";") + "&destinations=" + strconv.Itoa(len(drivers))
	var response struct {
		Code      string
		Durations [][]*float64
	}
	reason := o.fetch(ctx, path, &response)
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	results, err := o.Fallback.PickupETAs(ctx, drivers, pickup)
	if err != nil {
		return nil, err
	}
	if reason == "" && response.Code == "Ok" && len(response.Durations) == len(drivers) {
		// Keep the index of a null cell but exclude it from matching.
		valid := 0
		table := make([]Estimate, len(drivers))
		for i, row := range response.Durations {
			if len(row) != 1 || (row[0] != nil && *row[0] < 0) {
				reason = "invalid_table"
				break
			}
			if row[0] == nil {
				table[i].Unreachable = true
				continue
			}
			table[i] = Estimate{DistanceMeters: results[i].DistanceMeters, DurationSeconds: *row[0], Estimator: "osrm"}
			valid++
		}
		if valid > 0 && reason == "" {
			return table, nil
		}
	}
	if reason == "" {
		reason = "no_table"
	}
	for i := range results {
		results[i].FallbackReason = reason
	}
	return results, nil
}

func (e Estimate) Rounded() Estimate {
	e.DistanceMeters = math.Round(e.DistanceMeters)
	e.DurationSeconds = math.Round(e.DurationSeconds)
	return e
}
