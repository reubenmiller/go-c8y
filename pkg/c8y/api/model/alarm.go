package model

import "github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/types"

// AlarmUpdateProperties properties which can be updated on an existing alarm
type AlarmUpdateProperties struct {
	Text     string              `json:"text,omitempty"`
	Status   types.AlarmStatus   `json:"status,omitempty"`
	Severity types.AlarmSeverity `json:"severity,omitempty"`
}
