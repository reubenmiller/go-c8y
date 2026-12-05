package jsonmodels

import (
	"encoding/json"
	"iter"
	"time"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsondoc"
)

// Measurement is the response view of a measurement. Read a field with a typed accessor, or with
// Get and a gjson path for a field which has none.
type Measurement struct {
	jsondoc.Facade
}

// NewMeasurement wraps the JSON document b as a Measurement.
func NewMeasurement(b []byte) Measurement {
	return Measurement{jsondoc.Facade{JSONDoc: jsondoc.New(b)}}
}

// NewMeasurementWithType returns a measurement document for the source with
// the type, the current time, and the extra fragments (the series).
func NewMeasurementWithType(sourceID, measurementType string, fragments map[string]any) Measurement {
	data := map[string]any{
		"source": map[string]any{
			"id": sourceID,
		},
		"type": measurementType,
		"time": time.Now(),
	}
	for k, v := range fragments {
		data[k] = v
	}
	b, _ := json.Marshal(data)
	return Measurement{jsondoc.Facade{JSONDoc: jsondoc.New(b)}}
}

// SourceID returns the id of the managed object the measurement is associated with.
// Hand-written: the OAS models `source` as a nested object, so this accessor is not
// mechanically derivable. The scalar accessors (ID, Type, Time, ...) are generated in
// zz_generated_measurement.go.
func (m Measurement) SourceID() string {
	return m.Get("source.id").String()
}

// IterAs returns an iterator over measurements in the collection.
// This properly constructs Measurement instances from the underlying JSON data.
func (m Measurement) IterAs() iter.Seq[Measurement] {
	return jsondoc.IterWith(m.Iter(), NewMeasurement)
}
