package model

import "time"

// TenantUsageResources is the CPU and memory which a tenant uses.
type TenantUsageResources struct {
	CPU    int64                        `json:"cpu,omitzero"`
	Memory int64                        `json:"memory,omitzero"`
	UsedBy []TenantUsageResourcesUsedBy `json:"usedBy,omitzero"`
}

// TenantUsageResourcesUsedBy is the share of the resources which one
// microservice or cause uses.
type TenantUsageResourcesUsedBy struct {
	CPU    int64  `json:"cpu,omitzero"`
	Memory int64  `json:"memory,omitzero"`
	Name   string `json:"name,omitempty"`
	Cause  string `json:"cause,omitempty"`
}

// TenantUsageStatisticsFile describes one usage statistics file of the
// platform.
type TenantUsageStatisticsFile struct {
	ID             string    `json:"id,omitempty"`
	InstanceName   string    `json:"instanceName,omitempty"`
	GenerationDate time.Time `json:"generationDate,omitzero"`
	DateFrom       time.Time `json:"dateFrom,omitzero"`
	DateTo         time.Time `json:"dateTo,omitzero"`
	Type           string    `json:"type,omitempty"`
}

// TenantUsageStatisticsFileCollection is the response of a usage statistics
// file list.
type TenantUsageStatisticsFileCollection struct {
	*BaseResponse

	StatisticsFiles []TenantUsageStatisticsFile `json:"statisticsFiles,omitempty"`
}
