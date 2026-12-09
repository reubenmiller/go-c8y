package model

import (
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/tidwall/gjson"
)

// MeasurementSeriesDefinition represents information about a single series
type MeasurementSeriesDefinition struct {
	Unit string `json:"unit"`
	Name string `json:"name"`
	Type string `json:"type"`
}

// MeasurementSeriesValueGroup represents multiple values for multiple series for a single timestamp
type MeasurementSeriesValueGroup struct {
	Timestamp time.Time `json:"timestamp,omitempty,omitzero"`
	Values    []float64 `json:"values"`
}

// MeasurementSeriesAggregateValueGroup represents multiple aggregate values for multiple series for a single timestamp
type MeasurementSeriesAggregateValueGroup struct {
	Timestamp time.Time                   `json:"timestamp"`
	Values    []MeasurementAggregateValue `json:"values"`
}

// MeasurementSeriesGroup represents a group of series values (no aggregate values)
type MeasurementSeriesGroup struct {
	DeviceID  string                        `json:"deviceId"`
	Series    []MeasurementSeriesDefinition `json:"series"`
	Values    []MeasurementSeriesValueGroup `json:"values"`
	DateFrom  time.Time                     `json:"dateFrom"`
	DateTo    time.Time                     `json:"dateTo"`
	Truncated bool                          `json:"truncated"`
}

// MeasurementSeriesAggregateGroup represents a group of aggregate series
type MeasurementSeriesAggregateGroup struct {
	Series    []MeasurementSeriesDefinition          `json:"series"`
	Values    []MeasurementSeriesAggregateValueGroup `json:"values"`
	DateFrom  time.Time                              `json:"dateFrom"`
	DateTo    time.Time                              `json:"dateTo"`
	Truncated bool                                   `json:"truncated"`
}

// MeasurementAggregateValue represents the aggregate value of a single measurement.
type MeasurementAggregateValue struct {
	Min Number `json:"min"`
	Max Number `json:"max"`
}

// UnmarshalJSON converts the Cumulocity measurement Series response to a format which is easier to parse.
//
//	// not Go
//	{
//	    "series": [ "c8y_Temperature.A", "c8y_Temperature.B" ],
//	    "unit": [ "degC", "degC" ],
//	    "truncated": true,
//	    "values": [
//	        { "timestamp": "2018-11-11T23:20:00.000+01:00", values: [0.0001, 0.1001] },
//	        { "timestamp": "2018-11-11T23:20:01.000+01:00", values: [0.1234, 2.2919] },
//	        { "timestamp": "2018-11-11T23:20:02.000+01:00", values: [0.8370, 4.8756] }
//	    ]
//	}
func (d *MeasurementSeriesGroup) UnmarshalJSON(data []byte) error {
	c8ySeries := gjson.ParseBytes(data)

	// Get the series definitions
	var seriesDefinitions []MeasurementSeriesDefinition

	c8ySeries.Get("series").ForEach(func(_, item gjson.Result) bool {
		v := &MeasurementSeriesDefinition{}
		// a definition which cannot be read is kept as an empty one, so the
		// series stay aligned with the data of the response
		_ = json.Unmarshal([]byte(item.String()), &v)

		seriesDefinitions = append(seriesDefinitions, *v)
		return true
	})

	d.Series = seriesDefinitions
	d.Truncated = c8ySeries.Get("truncated").Bool()

	totalSeries := len(seriesDefinitions)

	// Get each series values
	var allSeries []MeasurementSeriesValueGroup
	var parseErr error
	c8ySeries.Get("values").ForEach(func(key, values gjson.Result) bool {
		timestamp, err := time.Parse(time.RFC3339, key.Str)

		if err != nil {
			parseErr = fmt.Errorf("invalid timestamp %q: %w", key.Str, err)
			return false
		}

		seriesValues := &MeasurementSeriesValueGroup{
			Timestamp: timestamp,
			Values:    make([]float64, totalSeries),
		}

		index := 0
		values.ForEach(func(_, value gjson.Result) bool {
			// Note: min and max values are the same when no aggregation is being used!
			// so technically we could get the value from either min or max.
			seriesValues.Values[index] = value.Get("max").Float()
			index++
			return true
		})

		allSeries = append(allSeries, *seriesValues)
		return true
	})

	if parseErr != nil {
		return parseErr
	}

	// Store the first and last timestamps
	if len(allSeries) > 0 {
		d.DateFrom = allSeries[0].Timestamp
		d.DateTo = allSeries[len(allSeries)-1].Timestamp
	}

	d.Values = allSeries
	return nil
}

// UnmarshalJSON controls the conversion of json bytes to the MeasurementSeriesAggregateGroup struct
func (d *MeasurementSeriesAggregateGroup) UnmarshalJSON(data []byte) error {
	c8ySeries := gjson.ParseBytes(data)

	// Get the series definitions
	var seriesDefinitions []MeasurementSeriesDefinition

	c8ySeries.Get("series").ForEach(func(_, item gjson.Result) bool {
		v := &MeasurementSeriesDefinition{}
		// a definition which cannot be read is kept as an empty one, so the
		// series stay aligned with the data of the response
		_ = json.Unmarshal([]byte(item.String()), &v)

		seriesDefinitions = append(seriesDefinitions, *v)
		return true
	})

	d.Series = seriesDefinitions
	d.Truncated = c8ySeries.Get("truncated").Bool()

	totalSeries := len(seriesDefinitions)

	// Get each series values
	var allSeries []MeasurementSeriesAggregateValueGroup
	var parseErr error
	c8ySeries.Get("values").ForEach(func(key, values gjson.Result) bool {

		timestamp, err := time.Parse(time.RFC3339, key.Str)

		if err != nil {
			parseErr = fmt.Errorf("invalid timestamp %q: %w", key.Str, err)
			return false
		}

		seriesValues := &MeasurementSeriesAggregateValueGroup{
			Timestamp: timestamp,
			Values:    make([]MeasurementAggregateValue, totalSeries),
		}

		index := 0
		values.ForEach(func(_, value gjson.Result) bool {
			v := &MeasurementAggregateValue{}
			json.Unmarshal([]byte(value.String()), &v)

			seriesValues.Values[index] = *v
			index++
			return true
		})

		allSeries = append(allSeries, *seriesValues)
		return true
	})

	if parseErr != nil {
		return parseErr
	}

	// Store the first and last timestamps
	if len(allSeries) > 0 {
		d.DateFrom = allSeries[0].Timestamp
		d.DateTo = allSeries[len(allSeries)-1].Timestamp
	}

	d.Values = allSeries
	return nil
}

// MarshalCSV converts the measurement series group to a csv output so it can be more easily parsed by other languages
// Example output
// timestamp,c8y_Temperature.A,c8y_Temperature.B
// 2018-11-23T00:45:39+01:00,60.699993,44.300003
// 2018-11-23T01:45:39+01:00,67.63333,47.199997
func (d *MeasurementSeriesGroup) MarshalCSV(delimiter string) ([]byte, error) {

	useDelimiter := delimiter
	if useDelimiter == "" {
		useDelimiter = ","
	}

	totalSeries := len(d.Series)

	// First column is the timestamp
	headers := make([]string, totalSeries+1)
	row := make([]string, totalSeries+1)

	headers[0] = "timestamp"

	var output string

	for i, header := range d.Series {
		headers[i+1] = fmt.Sprintf("%s.%s", header.Type, header.Name)
		output = strings.Join(headers, useDelimiter) + "\n"
	}

	for _, datapoint := range d.Values {
		row[0] = datapoint.Timestamp.Format(time.RFC3339)
		for i := 0; i < totalSeries; i++ {
			row[i+1] = fmt.Sprintf("%f", datapoint.Values[i])
		}
		output += strings.Join(row, useDelimiter) + "\n"
	}

	return []byte(output), nil
}

// MeasurementFragment is a measurement fragment with one or more series: the
// value of a fragment such as c8y_Temperature, which holds the series T with
// its value and unit. It is a [Fragment], so it goes into the Fragments of a
// create or update body without nested maps.
//
//	model.MeasurementValue("c8y_Temperature", "T", 21.5, "C")
//	model.Series("c8y_Power").Value("L1", 1.2, "kW").Value("L2", 1.4, "kW")
//
// The fragment marshals to {"<series>":{"value":v,"unit":"u"}} in the order of
// its series. An empty unit is left out. A NaN or infinite value makes the
// marshal fail, so a create that holds it fails before the request is sent.
type MeasurementFragment struct {
	key    string
	series []measurementSeries
}

type measurementSeries struct {
	name  string
	value float64
	unit  string
}

// MeasurementValue returns the fragment with one series.
func MeasurementValue(fragment, series string, value float64, unit string) MeasurementFragment {
	return Series(fragment).Value(series, value, unit)
}

// Series returns an empty fragment, to which Value adds the series.
func Series(fragment string) MeasurementFragment {
	return MeasurementFragment{key: fragment}
}

// Value returns a copy of the fragment with one more series. A series which is
// already there is replaced. The receiver is not changed, so a fragment can be
// the base of several measurements.
func (m MeasurementFragment) Value(series string, value float64, unit string) MeasurementFragment {
	next := make([]measurementSeries, 0, len(m.series)+1)
	replaced := false
	for _, s := range m.series {
		if s.name == series {
			s = measurementSeries{name: series, value: value, unit: unit}
			replaced = true
		}
		next = append(next, s)
	}
	if !replaced {
		next = append(next, measurementSeries{name: series, value: value, unit: unit})
	}
	return MeasurementFragment{key: m.key, series: next}
}

// FragmentKey implements [Fragment]. It is the name of the fragment, for
// example c8y_Temperature.
func (m MeasurementFragment) FragmentKey() string { return m.key }

// MarshalJSON implements json.Marshaler. It fails for a NaN or an infinite value.
func (m MeasurementFragment) MarshalJSON() ([]byte, error) {
	var b strings.Builder
	b.WriteByte('{')
	for i, s := range m.series {
		if math.IsNaN(s.value) || math.IsInf(s.value, 0) {
			return nil, fmt.Errorf("measurement %s.%s: value %v is not a finite number", m.key, s.name, s.value)
		}
		if i > 0 {
			b.WriteByte(',')
		}
		name, err := json.Marshal(s.name)
		if err != nil {
			return nil, err
		}
		value, err := json.Marshal(s.value)
		if err != nil {
			return nil, err
		}
		b.Write(name)
		b.WriteString(`:{"value":`)
		b.Write(value)
		if s.unit != "" {
			unit, err := json.Marshal(s.unit)
			if err != nil {
				return nil, err
			}
			b.WriteString(`,"unit":`)
			b.Write(unit)
		}
		b.WriteByte('}')
	}
	b.WriteByte('}')
	return []byte(b.String()), nil
}
