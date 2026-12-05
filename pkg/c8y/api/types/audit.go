package types

// AuditSeverity is the severity level of an audit record.
type AuditSeverity string

// The severities of an audit record.
const (
	AuditSeverityCritical AuditSeverity = "CRITICAL"
	AuditSeverityMajor    AuditSeverity = "MAJOR"
	AuditSeverityMinor    AuditSeverity = "MINOR"
	AuditSeverityWarning  AuditSeverity = "WARNING"
)
