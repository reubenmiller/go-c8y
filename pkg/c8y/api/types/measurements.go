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

// MeasurementAggregationFunction is an aggregation function of the measurement
// series: the value of the query parameter aggregationFunction.
type MeasurementAggregationFunction string

// The aggregation functions of the measurement series.
const (
	MeasurementAggregationMin        MeasurementAggregationFunction = "min"
	MeasurementAggregationMax        MeasurementAggregationFunction = "max"
	MeasurementAggregationAvg        MeasurementAggregationFunction = "avg"
	MeasurementAggregationSum        MeasurementAggregationFunction = "sum"
	MeasurementAggregationCount      MeasurementAggregationFunction = "count"
	MeasurementAggregationStdDevPop  MeasurementAggregationFunction = "stdDevPop"
	MeasurementAggregationStdDevSamp MeasurementAggregationFunction = "stdDevSamp"
)
