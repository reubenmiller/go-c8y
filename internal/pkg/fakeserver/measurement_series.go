package fakeserver

import (
	"encoding/json"
	"math"
	"net/http"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"
)

// maxSeriesValues is the most keys the series endpoint answers (the OAS says "a
// maximum of 5,000 values"). More are cut off and truncated is true.
const maxSeriesValues = 5000

// seriesIntervalPattern is the format of aggregationInterval: an integer of 1 to
// 999 without a leading zero, and a unit (OAS).
var seriesIntervalPattern = regexp.MustCompile(`^([1-9][0-9]{0,2})([smhdwMqy])$`)

// seriesFunctions are the values of aggregationFunction (OAS).
var seriesFunctions = []string{"min", "max", "avg", "sum", "count", "stdDevPop", "stdDevSamp"}

// measurementReservedKeys are the keys of a measurement which are not fragments.
var measurementReservedKeys = map[string]bool{
	"id": true, "self": true, "source": true, "type": true, "time": true,
	"creationTime": true, "lastUpdated": true,
}

// seriesID is a series of a measurement: the fragment and the series key.
type seriesID struct{ Type, Name string }

func (s seriesID) key() string { return s.Type + "." + s.Name }

// seriesSample is one value of a series.
type seriesSample struct {
	at    time.Time
	value float64
}

// handleMeasurementSeries handles /measurement/measurements/series. It computes
// the platform's shape from the stored measurements (see the spec
// fake-server-fidelity): values keyed by time with one entry per series, the
// series with their unit, and truncated.
func (fs *FakeServer) handleMeasurementSeries(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "general/methodNotAllowed", "Method not allowed")
		return
	}
	q := r.URL.Query()

	// aggregationInterval wins over aggregationType.
	var bucket func(time.Time) time.Time
	aggregated := false
	if interval := q.Get("aggregationInterval"); interval != "" {
		b, ok := intervalBucket(interval)
		if !ok {
			writeError(w, http.StatusUnprocessableEntity, "measurements/Invalid Data", "Invalid aggregation interval: "+interval)
			return
		}
		bucket, aggregated = b, true
	} else if typ := q.Get("aggregationType"); typ != "" {
		interval, ok := map[string]string{"MINUTELY": "1m", "HOURLY": "1h", "DAILY": "1d"}[typ]
		if !ok {
			writeError(w, http.StatusBadRequest, "measurements/Bad Request", "The aggregationType param value is incorrect. Possible values: [HOURLY, DAILY, MINUTELY]")
			return
		}
		bucket, _ = intervalBucket(interval)
		aggregated = true
	}

	functions := []string{"min", "max"}
	if given := splitParams(q["aggregationFunction"]); len(given) > 0 {
		for _, f := range given {
			if !slices.Contains(seriesFunctions, f) {
				writeError(w, http.StatusUnprocessableEntity, "measurements/Invalid Data", "Invalid aggregation function: "+f)
				return
			}
		}
		functions = given
	}

	samples := collectSeriesSamples(FilterItems(r, fs.Measurements.List()))
	order := seriesOrder(samples, splitParams(q["series"]))

	// keys maps the time key to the samples of every series at that key.
	type cell = []float64
	keys := map[time.Time][]cell{}
	for i, id := range order {
		for _, smp := range samples[id].samples {
			at := smp.at
			if aggregated {
				at = bucket(at)
			}
			cells := keys[at]
			if cells == nil {
				cells = make([]cell, len(order))
				keys[at] = cells
			}
			cells[i] = append(cells[i], smp.value)
		}
	}
	times := make([]time.Time, 0, len(keys))
	for at := range keys {
		times = append(times, at)
	}
	sort.Slice(times, func(i, j int) bool { return times[i].Before(times[j]) })
	truncated := len(times) > maxSeriesValues
	if truncated {
		times = times[:maxSeriesValues]
	}

	values := make(map[string][]any, len(times))
	for _, at := range times {
		entries := make([]any, len(order))
		for i, c := range keys[at] {
			switch {
			case len(c) == 0:
				entries[i] = nil
			case aggregated:
				entries[i] = aggregate(c, functions)
			default:
				entries[i] = map[string]any{"min": c[len(c)-1], "max": c[len(c)-1]}
			}
		}
		values[at.UTC().Format("2006-01-02T15:04:05.000Z")] = entries
	}
	seriesList := make([]map[string]string, 0, len(order))
	for _, id := range order {
		seriesList = append(seriesList, map[string]string{"name": id.Name, "type": id.Type, "unit": samples[id].unit})
	}
	out, _ := json.Marshal(map[string]any{"series": seriesList, "values": values, "truncated": truncated})
	writeJSON(w, http.StatusOK, out)
}

// splitParams splits repeated parameters which may also hold comma lists.
func splitParams(params []string) []string {
	var out []string
	for _, p := range params {
		for _, v := range strings.Split(p, ",") {
			if v = strings.TrimSpace(v); v != "" {
				out = append(out, v)
			}
		}
	}
	return out
}

// seriesSamples are the samples of a series in time order, and its unit (the
// unit of the first sample).
type seriesSamples struct {
	unit    string
	samples []seriesSample
}

// collectSeriesSamples reads the numeric series of the measurements, in time
// order (a stable sort keeps the stored order of equal times).
func collectSeriesSamples(items []json.RawMessage) map[seriesID]*seriesSamples {
	type timed struct {
		at time.Time
		m  map[string]any
	}
	var list []timed
	for _, item := range items {
		var m map[string]any
		if json.Unmarshal(item, &m) != nil {
			continue
		}
		ts, _ := m["time"].(string)
		at, err := time.Parse(time.RFC3339Nano, ts)
		if err != nil {
			continue
		}
		list = append(list, timed{at: at, m: m})
	}
	sort.SliceStable(list, func(i, j int) bool { return list[i].at.Before(list[j].at) })

	out := map[seriesID]*seriesSamples{}
	for _, t := range list {
		for frag, v := range t.m {
			if measurementReservedKeys[frag] {
				continue
			}
			fragment, ok := v.(map[string]any)
			if !ok {
				continue
			}
			for name, sv := range fragment {
				obj, ok := sv.(map[string]any)
				if !ok {
					continue
				}
				val, ok := obj["value"].(float64)
				if !ok {
					continue
				}
				id := seriesID{Type: frag, Name: name}
				s := out[id]
				if s == nil {
					unit, _ := obj["unit"].(string)
					s = &seriesSamples{unit: unit}
					out[id] = s
				}
				s.samples = append(s.samples, seriesSample{at: t.at, value: val})
			}
		}
	}
	return out
}

// seriesOrder returns the series of the answer: the requested ones which have
// values, in the order of the parameter, or all of them sorted by type and name.
func seriesOrder(samples map[seriesID]*seriesSamples, requested []string) []seriesID {
	var order []seriesID
	if len(requested) == 0 {
		for id := range samples {
			order = append(order, id)
		}
		sort.Slice(order, func(i, j int) bool {
			if order[i].Type != order[j].Type {
				return order[i].Type < order[j].Type
			}
			return order[i].Name < order[j].Name
		})
		return order
	}
	for _, key := range requested {
		for id := range samples {
			if id.key() == key && !slices.Contains(order, id) {
				order = append(order, id)
			}
		}
	}
	return order
}

// intervalBucket returns the function which gives the start of the bucket of a
// time for the interval, in UTC. Seconds, minutes, hours and days are multiples
// of the interval since the Unix epoch (probe); weeks start on Monday, months,
// quarters and years on their first day (a convention of the fake).
func intervalBucket(interval string) (func(time.Time) time.Time, bool) {
	m := seriesIntervalPattern.FindStringSubmatch(interval)
	if m == nil {
		return nil, false
	}
	n := 0
	for _, c := range m[1] {
		n = n*10 + int(c-'0')
	}
	var unit time.Duration
	switch m[2] {
	case "s":
		unit = time.Second
	case "m":
		unit = time.Minute
	case "h":
		unit = time.Hour
	case "d":
		unit = 24 * time.Hour
	case "w":
		// The Unix epoch was a Thursday: the first Monday is 1970-01-05.
		origin := time.Date(1970, 1, 5, 0, 0, 0, 0, time.UTC)
		step := time.Duration(n) * 7 * 24 * time.Hour
		return func(t time.Time) time.Time {
			d := t.UTC().Sub(origin)
			return origin.Add(time.Duration(math.Floor(float64(d)/float64(step))) * step)
		}, true
	default:
		months := map[string]int{"M": 1, "q": 3, "y": 12}[m[2]] * n
		return func(t time.Time) time.Time {
			t = t.UTC()
			idx := (t.Year()-1970)*12 + int(t.Month()) - 1
			idx -= ((idx % months) + months) % months
			return time.Date(1970, time.Month(1+idx), 1, 0, 0, 0, 0, time.UTC)
		}, true
	}
	step := time.Duration(n) * unit
	return func(t time.Time) time.Time {
		// Truncate counts from the year 1, not from the Unix epoch.
		ns := t.UnixNano()
		return time.Unix(0, ns-((ns%int64(step))+int64(step))%int64(step)).UTC()
	}, true
}

// aggregate computes the functions over the values of one bucket.
func aggregate(vals []float64, functions []string) map[string]any {
	out := map[string]any{}
	count := float64(len(vals))
	var sum float64
	lo, hi := vals[0], vals[0]
	for _, v := range vals {
		sum += v
		lo, hi = math.Min(lo, v), math.Max(hi, v)
	}
	avg := sum / count
	var sq float64
	for _, v := range vals {
		sq += (v - avg) * (v - avg)
	}
	for _, f := range functions {
		switch f {
		case "min":
			out[f] = lo
		case "max":
			out[f] = hi
		case "avg":
			out[f] = avg
		case "sum":
			out[f] = sum
		case "count":
			out[f] = len(vals)
		case "stdDevPop":
			out[f] = math.Sqrt(sq / count)
		case "stdDevSamp":
			if len(vals) > 1 {
				out[f] = math.Sqrt(sq / (count - 1))
			} else {
				out[f] = 0.0
			}
		}
	}
	return out
}
