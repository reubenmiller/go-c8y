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
}
