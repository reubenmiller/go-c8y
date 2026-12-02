package model

import "time"

type TenantUsageResources struct {
	CPU    int64                        `json:"cpu,omitzero"`
	Memory int64                        `json:"memory,omitzero"`
	UsedBy []TenantUsageResourcesUsedBy `json:"usedBy,omitzero"`
}

type TenantUsageResourcesUsedBy struct {
	CPU    int64  `json:"cpu,omitzero"`
	Memory int64  `json:"memory,omitzero"`
	Name   string `json:"name,omitempty"`
	Cause  string `json:"cause,omitempty"`
}

type TenantUsageStatisticsFile struct {
	ID             string    `json:"id,omitempty"`
	InstanceName   string    `json:"instanceName,omitempty"`
	GenerationDate time.Time `json:"generationDate,omitzero"`
	DateFrom       time.Time `json:"dateFrom,omitzero"`
	DateTo         time.Time `json:"dateTo,omitzero"`
	Type           string    `json:"type,omitempty"`
}

type TenantUsageStatisticsFileCollection struct {
	*BaseResponse

	StatisticsFiles []TenantUsageStatisticsFile `json:"statisticsFiles,omitempty"`
}
