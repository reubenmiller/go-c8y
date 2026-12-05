// Package usagestatisticsfiles provides generated usage statistics files (the
// monthly reports of a tenant, /tenant/statistics/files). It is reachable as
// api.Client.Tenants.UsageStatisticsFiles.
//
// List returns one page: the Data of its result is the page as a JSON array, so
// Data.ID() is empty. Read the page with Items() or Collect(), and use ListAll
// to read every page.
package usagestatisticsfiles
