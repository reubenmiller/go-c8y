package types

// RetentionRuleDataType is the type of document a retention rule applies to.
type RetentionRuleDataType string

// The types of document a retention rule applies to. RetentionRuleDataTypeAll
// ("*") applies to every type.
const (
	RetentionRuleDataTypeAlarm       RetentionRuleDataType = "ALARM"
	RetentionRuleDataTypeAudit       RetentionRuleDataType = "AUDIT"
	RetentionRuleDataTypeEvent       RetentionRuleDataType = "EVENT"
	RetentionRuleDataTypeMeasurement RetentionRuleDataType = "MEASUREMENT"
	RetentionRuleDataTypeOperation   RetentionRuleDataType = "OPERATION"
	RetentionRuleDataTypeAll         RetentionRuleDataType = "*"
)
