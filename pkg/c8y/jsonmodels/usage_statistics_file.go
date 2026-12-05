package jsonmodels

import (
	"time"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsondoc"
)

// UsageStatisticsFile is the response view of a usage statistics file. Read a field with a typed accessor, or with
// Get and a gjson path for a field which has none.
type UsageStatisticsFile struct {
	jsondoc.Facade
}

// NewUsageStatisticsFile wraps the JSON document b as an UsageStatisticsFile.
func NewUsageStatisticsFile(b []byte) UsageStatisticsFile {
	return UsageStatisticsFile{jsondoc.Facade{JSONDoc: jsondoc.New(b)}}
}

// ID returns the "id" property.
func (u UsageStatisticsFile) ID() string {
	return u.Get("id").String()
}

// InstanceName returns the "instanceName" property.
func (u UsageStatisticsFile) InstanceName() string {
	return u.Get("instanceName").String()
}

// GenerationDate returns the "generationDate" property.
func (u UsageStatisticsFile) GenerationDate() time.Time {
	return u.Get("generationDate").Time()
}

// DateFrom returns the "dateFrom" property.
func (u UsageStatisticsFile) DateFrom() time.Time {
	return u.Get("dateFrom").Time()
}

// DateTo returns the "dateTo" property.
func (u UsageStatisticsFile) DateTo() time.Time {
	return u.Get("dateTo").Time()
}

// Type returns the "type" property.
func (u UsageStatisticsFile) Type() string {
	return u.Get("type").String()
}
