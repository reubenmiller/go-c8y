package api

// shapeExceptions lists what TestServiceShape accepts although it breaks the
// shape rule (docs/API_DESIGN.md, R1 to R9). Every entry is
// permanent and has a reason "permanent: <why>". An entry which matches nothing
// fails the test.
var shapeExceptions = map[string]string{
	"alarms.Service.Upsert":             "permanent: the platform matches the alarm by source and type in the body (POST /alarm/alarms/upsert), so the SDK looks nothing up and there is no reference to pass",
	"dtm.DefinitionService.Delete":      "permanent: AssetService declares DeleteOptions in the same package with other fields; the options of a definition are DeleteDefinitionOptions",
	"dtm.DefinitionService.Get":         "permanent: AssetService declares GetOptions in the same package with other fields; the options of a definition are GetDefinitionOptions",
	"dtm.DefinitionService.GetOrCreate": "permanent: a definition is found by the identifier (and, for property definitions, the contexts) in opt.Body, which is read to do the lookup; there is no single reference string",
	"dtm.DefinitionService.Update":      "permanent: AssetService declares UpdateOptions in the same package with other fields; the options of a definition are UpdateDefinitionOptions",
	"dtm.DefinitionService.Upsert":      "permanent: a definition is found by the identifier (and, for property definitions, the contexts) in opt.Body, which is read to do the lookup; there is no single reference string",
	"smartresttemplates.Service.Upsert": "permanent: the collection is found by its external id (type c8y_SmartRestTemplateCollection) which is opt.Name, a field of what Create sends; there is no separate reference",
}
