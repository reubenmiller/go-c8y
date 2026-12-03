package api

// shapeExceptions lists what TestServiceShape accepts although it breaks the
// shape rule (docs/API_DESIGN.md, R1 to R9). Each entry has a reason: "round 2:
// PR <n>" (the PR of openspec/changes/one-crud-shape which fixes it and deletes
// the entry) or "permanent: <why>". An entry which matches nothing fails the
// test.
var shapeExceptions = map[string]string{
	"dtm.DefinitionService.Delete":                      "permanent: AssetService declares DeleteOptions in the same package with other fields; the options of a definition are DeleteDefinitionOptions",
	"dtm.DefinitionService.Get":                         "permanent: AssetService declares GetOptions in the same package with other fields; the options of a definition are GetDefinitionOptions",
	"dtm.DefinitionService.Update":                      "permanent: AssetService declares UpdateOptions in the same package with other fields; the options of a definition are UpdateDefinitionOptions",
	"inventory/managedobjects.Service.CreateBulkStream": "permanent: streams the created managed objects of the opt.Items sequence batch by batch; it is not a list, so the result is an iterator",
	"users.Service.LogoutAllUsers":                      "permanent: the name is the operation of the Cumulocity API (logoutAllUsers, POST /user/logout/{tenantId}/allUsers); it ends every session of a tenant and is not a list, so the All prefix rule does not apply",
	"inventory/managedobjects.Service.UpdateBulkStream": "permanent: streams the updated managed objects of the opt.Items sequence batch by batch; it is not a list, so the result is an iterator",
}
