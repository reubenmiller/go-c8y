package smartrest

// Device returns the row 100, which creates the device of the client ID if it
// does not exist. Both values can be empty.
func Device(name, deviceType string) Record {
	return Row("100", name, deviceType)
}

// SupportedOperations returns the row 114, which sets the operations the
// device supports, for example c8y_Restart.
func SupportedOperations(operations ...string) Record {
	return Row("114", operations)
}

// Measurement returns the row 200, a measurement with one fragment and series.
// The unit can be empty. The platform sets the time.
func Measurement(fragment, series string, value float64, unit string) Record {
	return Row("200", fragment, series, value, unit)
}

// Temperature returns the row 211, a temperature measurement in degrees
// Celsius. The platform sets the time.
func Temperature(celsius float64) Record {
	return Row("211", celsius)
}

// CriticalAlarm returns the row 301, which raises a critical alarm. The text
// can be empty.
func CriticalAlarm(alarmType, text string) Record {
	return Row("301", alarmType, text)
}

// MajorAlarm returns the row 302, which raises a major alarm. The text can be
// empty.
func MajorAlarm(alarmType, text string) Record {
	return Row("302", alarmType, text)
}

// MinorAlarm returns the row 303, which raises a minor alarm. The text can be
// empty.
func MinorAlarm(alarmType, text string) Record {
	return Row("303", alarmType, text)
}

// WarningAlarm returns the row 304, which raises a warning alarm. The text can
// be empty.
func WarningAlarm(alarmType, text string) Record {
	return Row("304", alarmType, text)
}

// Event returns the row 400, which creates an event. The platform sets the
// time.
func Event(eventType, text string) Record {
	return Row("400", eventType, text)
}

// PendingOperations returns the row 500, which asks the platform to send the
// pending operations.
func PendingOperations() Record {
	return Row("500")
}

// Executing returns the row 501, which sets the oldest pending operation with
// the fragment to EXECUTING.
func Executing(fragment string) Record {
	return Row("501", fragment)
}

// Failed returns the row 502, which sets the oldest executing operation with
// the fragment to FAILED. The reason can be empty.
func Failed(fragment, reason string) Record {
	return Row("502", fragment, reason)
}

// Successful returns the row 503, which sets the oldest executing operation
// with the fragment to SUCCESSFUL. Some operations take results, for example
// the output of c8y_Command.
func Successful(fragment string, results ...string) Record {
	return Row("503", fragment, results)
}
