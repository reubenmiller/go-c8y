package model

// AuditSeverity represents the severity level of an audit record
type AuditSeverity string

const (
	AuditSeverityCritical AuditSeverity = "CRITICAL"
	AuditSeverityMajor    AuditSeverity = "MAJOR"
	AuditSeverityMinor    AuditSeverity = "MINOR"
	AuditSeverityWarning  AuditSeverity = "WARNING"
)
