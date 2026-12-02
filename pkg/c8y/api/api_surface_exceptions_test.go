package api

// surfaceExceptions lists what TestAPISurfaceRules accepts although it breaks
// the surface rules (docs/API_DESIGN.md, R2 to R9). The reasons are those of
// shapeExceptions. An entry which matches nothing fails the test.
var surfaceExceptions = map[string]string{
	"devices.Service.Get": "round 2: PR 4a",
}
