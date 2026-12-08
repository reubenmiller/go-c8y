package api

// surfaceExceptions lists what TestAPISurfaceRules accepts although it breaks
// the surface rules (docs/API_DESIGN.md, R2 to R9). The reasons are those of
// shapeExceptions. An entry which matches nothing fails the test.
var surfaceExceptions = map[string]string{
	// The query of these options types is the query of the Digital Twin Manager API (/service/dtm), with its own
	// filters; the inventory matrix does not measure it.
	"dtm.CountOptions":           "permanent: the query and the filters go to /service/dtm, which is not the inventory API that TestLive_InventoryQueryMatrix measures",
	"dtm.ListDefinitionsOptions": "permanent: the query and the filters go to /service/dtm, which is not the inventory API that TestLive_InventoryQueryMatrix measures",
	"dtm.ListOptions":            "permanent: the query and the filters go to /service/dtm, which is not the inventory API that TestLive_InventoryQueryMatrix measures",
	// A method named List... reads a collection (R7). These read one JSON document which holds a list, a
	// summary or a set of series; the platform pages none of them.
	"datahub.Service.ListLatestJobs":                             "permanent: reads the one document with the latest job of each scheduler, which the platform does not page",
	"dataprep.RuleService.List":                                  "permanent: reads the one document with the rules of the data preparation service, which the platform does not page",
	"dtm.LinkedSeriesService.List":                               "permanent: reads the one document with the linked series of an asset, which the platform does not page",
	"inventory/managedobjects.Service.ListSupportedMeasurements": "permanent: reads the one document with the supported measurements of a device, which the platform does not page",
	"inventory/managedobjects.Service.ListSupportedSeries":       "permanent: reads the one document with the supported series of a device, which the platform does not page",
	"measurements.Service.ListSeries":                            "permanent: reads the one document with the series of a query, which the platform does not page",
	"microservices/currentmicroservice.Service.ListSettings":     "permanent: reads the one document with the settings of the microservice, which the platform does not page",
	"tenants/restrictedroles.Service.List":                       "permanent: reads the one array with the restricted roles of a tenant, which the platform does not page",
	"tenants/tenantoptions.Service.ListByCategory":               "permanent: reads the one object with the options of a category, which the platform does not page",
	"tenants/usagestatistics.Service.ListSummary":                "permanent: reads the one document with the usage summary of a tenant, which the platform does not page",
	"ui/applicationplugins.Service.List":                         "permanent: reads the one application document with its plugins, which the platform does not page",
	"ui/applicationplugins.Service.ListPlugins":                  "permanent: reads the plugins of the one application document, which the platform does not page",
}
