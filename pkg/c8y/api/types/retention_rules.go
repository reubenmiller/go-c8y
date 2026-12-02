package types

// RetentionRuleDataType is the type of document a retention rule applies to.
type RetentionRuleDataType string

const (
	RetentionRuleDataTypeAlarm       RetentionRuleDataType = "ALARM"
	RetentionRuleDataTypeAudit       RetentionRuleDataType = "AUDIT"
	RetentionRuleDataTypeEvent       RetentionRuleDataType = "EVENT"
	RetentionRuleDataTypeMeasurement RetentionRuleDataType = "MEASUREMENT"
	RetentionRuleDataTypeOperation   RetentionRuleDataType = "OPERATION"
	RetentionRuleDataTypeAll         RetentionRuleDataType = "*"
)
