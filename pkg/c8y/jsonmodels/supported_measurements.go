package jsonmodels

import "github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsondoc"

// SupportedMeasurements is the response view of the measurement fragments a device supports. Read a field with a typed accessor, or with
// Get and a gjson path for a field which has none.
type SupportedMeasurements struct {
	jsondoc.JSONDoc
}

// NewSupportedMeasurements wraps the JSON document b as a SupportedMeasurements.
func NewSupportedMeasurements(b []byte) SupportedMeasurements {
	return SupportedMeasurements{jsondoc.New(b)}
}

// Values returns the list of supported measurement types
func (s SupportedMeasurements) Values() []string {
	result := s.Get("c8y_SupportedMeasurements")
	if !result.Exists() {
		return []string{}
	}
	values := []string{}
	for _, v := range result.Array() {
		values = append(values, v.String())
	}
	return values
}

// SupportedSeries is the response view of the measurement series a device supports. Read a field with a typed accessor, or with
// Get and a gjson path for a field which has none.
type SupportedSeries struct {
	jsondoc.JSONDoc
}

// NewSupportedSeries wraps the JSON document b as a SupportedSeries.
func NewSupportedSeries(b []byte) SupportedSeries {
	return SupportedSeries{jsondoc.New(b)}
}

// Values returns the list of supported measurement series in the form of "<fragment>.<series>"
func (s SupportedSeries) Values() []string {
	result := s.Get("c8y_SupportedSeries")
	if !result.Exists() {
		return []string{}
	}
	values := []string{}
	for _, v := range result.Array() {
		values = append(values, v.String())
	}
	return values
}
