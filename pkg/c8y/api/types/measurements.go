package types

// MeasurementAggregationType is the type of aggregation applied to measurement
// series data.
type MeasurementAggregationType string

const (
	// MeasurementAggregationTypeDaily aggregates minutely values per day
	MeasurementAggregationTypeDaily MeasurementAggregationType = "DAILY"
	// MeasurementAggregationTypeHourly aggregates minutely values per hour
	MeasurementAggregationTypeHourly MeasurementAggregationType = "HOURLY"
	// MeasurementAggregationTypeMinutely aggregates raw values per minute
	MeasurementAggregationTypeMinutely MeasurementAggregationType = "MINUTELY"
)
