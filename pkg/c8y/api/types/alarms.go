package types

// AlarmSeverity is the severity of an alarm.
type AlarmSeverity string

// The severities of an alarm.
const (
	AlarmSeverityCritical AlarmSeverity = "CRITICAL"
	AlarmSeverityMajor    AlarmSeverity = "MAJOR"
	AlarmSeverityMinor    AlarmSeverity = "MINOR"
	AlarmSeverityWarning  AlarmSeverity = "WARNING"
)

// NewAlarmSeverity returns the severities as a slice, for the Severity filter
// of the alarm list options.
func NewAlarmSeverity(v ...AlarmSeverity) []AlarmSeverity {
	return v
}

// AlarmStatus is the status of an alarm.
type AlarmStatus string

// The statuses of an alarm.
const (
	AlarmStatusActive       AlarmStatus = "ACTIVE"
	AlarmStatusAcknowledged AlarmStatus = "ACKNOWLEDGED"
	AlarmStatusCleared      AlarmStatus = "CLEARED"
)
