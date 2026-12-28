package api

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// shapeExceptions lists what TestServiceShape accepts although it breaks the
// shape rule (docs/API_DESIGN.md, R1 to R9). Every entry is
// permanent and has a reason "permanent: <why>". An entry which matches nothing
// fails the test.
var shapeExceptions = map[string]string{
	"alarms.Service.Upsert":                                   "permanent: the platform matches the alarm by source and type in the body (POST /alarm/alarms/upsert), so the SDK looks nothing up and there is no reference to pass",
	"dtm.DefinitionService.Delete":                            "permanent: AssetService declares DeleteOptions in the same package with other fields; the options of a definition are DeleteDefinitionOptions",
	"dtm.DefinitionService.Get":                               "permanent: AssetService declares GetOptions in the same package with other fields; the options of a definition are GetDefinitionOptions",
	"dtm.DefinitionService.GetOrCreate":                       "permanent: a definition is found by the identifier (and, for property definitions, the contexts) in opt.Body, which is read to do the lookup; there is no single reference string",
	"dtm.DefinitionService.Update":                            "permanent: AssetService declares UpdateOptions in the same package with other fields; the options of a definition are UpdateDefinitionOptions",
	"dtm.DefinitionService.Upsert":                            "permanent: a definition is found by the identifier (and, for property definitions, the contexts) in opt.Body, which is read to do the lookup; there is no single reference string",
	"identity.Service.Upsert":                                 "permanent: the external id and its type are the lookup and the whole body, as in CreateOptions, and the reference is the id of the managed object; the options are UpsertOptions like those of the other upserts",
	"notification2.Service.Upsert":                            "permanent: a subscription is found by the context, name and source of the options, so there is no reference string; KeepExisting and Replace only make sense for an upsert, so the options are UpsertOptions",
	"repository/configuration.Service.Upsert":                 "permanent: KeepExisting and CreateFragments only make sense for an upsert (a default of a created configuration must not overwrite the one of an existing one), so the options are UpsertOptions",
	"repository/firmware/firmwareitems.Service.Upsert":        "permanent: KeepExisting and CreateFragments only make sense for an upsert (a default of a created firmware must not overwrite the one of an existing one), so the options are UpsertOptions",
	"repository/software/softwareitems.Service.Upsert":        "permanent: KeepExisting and CreateFragments only make sense for an upsert (a default of a created software item must not overwrite the one of an existing one), so the options are UpsertOptions",
	"applications.Service.Upsert":                             "permanent: KeepExisting and Owner only make sense for an upsert, so the options are UpsertOptions",
	"deviceprofiles.Service.Upsert":                           "permanent: KeepExisting and CreateFragments only make sense for an upsert (the type and the fragments of a device profile must not overwrite those of an existing one), so the options are UpsertOptions",
	"remoteaccess/configurations.Service.Upsert":              "permanent: KeepExisting and CreateFragments only make sense for an upsert (a default hostname or port must not overwrite the one of an existing configuration), so the options are UpsertOptions",
	"retentionrules.Service.Upsert":                           "permanent: a rule is found by the dataType, fragmentType, type and source in opt.Body, so there is no reference string; KeepExisting and CreateFragments only make sense for an upsert, so the options are UpsertOptions",
	"tenants.Service.Upsert":                                  "permanent: KeepExisting only makes sense for an upsert, so the options are UpsertOptions",
	"tenants/tenantoptions.Service.Upsert":                    "permanent: KeepExisting only makes sense for an upsert, so the options are UpsertOptions",
	"trustedcertificates.Service.Upsert":                      "permanent: a certificate is found by the fingerprint of the certificate in opt.Body, so there is no reference string; KeepExisting and CreateFragments only make sense for an upsert, so the options are UpsertOptions",
	"trustedcertificates/certificateauthority.Service.Upsert": "permanent: KeepExisting only makes sense for an upsert, so the options are UpsertOptions",
	"usergroups.Service.Upsert":                               "permanent: KeepExisting only makes sense for an upsert, so the options are UpsertOptions",
	"usergroups/groupusers.Service.Upsert":                    "permanent: a membership is found by the group and the user, and there is no create of it besides AssignUser; the options are UpsertOptions like those of the other upserts",
	"users.Service.Upsert":                                    "permanent: KeepExisting only makes sense for an upsert, so the options are UpsertOptions",
	"devices.Service.Upsert":                                  "permanent: KeepExisting and CreateFragments only make sense for an upsert (the c8y_IsDevice marker must not overwrite the one of an existing device), so the options are UpsertOptions",
	"inventory/managedobjects.Service.Upsert":                 "permanent: KeepExisting and CreateFragments only make sense for an upsert (a default of a created object must not overwrite the one of an existing object), so the options are UpsertOptions",
	"agents.Service.Upsert":                                   "permanent: KeepExisting and CreateFragments only make sense for an upsert (the markers of an agent must not overwrite those of an existing object), so the options are UpsertOptions",
	"devicegroups.Service.Upsert":                             "permanent: KeepExisting and CreateFragments only make sense for an upsert (the type and the marker of a device group must not overwrite those of an existing object), so the options are UpsertOptions",
	"smartgroups.Service.Upsert":                              "permanent: KeepExisting and CreateFragments only make sense for an upsert (the type and the marker of a smart group must not overwrite those of an existing object), so the options are UpsertOptions",
	"smartresttemplates.Service.Upsert":                       "permanent: the collection is found by its external id (type c8y_SmartRestTemplateCollection) which is opt.Name, a field of what Create sends; there is no separate reference",
	// The fields below hold a filter, a header or a value of the request body, not a path segment of the
	// addressed resource (the extended check of design.md D3 looks at every request method).
	"dataprep.RuleService.List":                                     "permanent: Name is a wildcard filter of the listed rules, applied by the SDK after the request",
	"deploymentmanager/deployments.Service.Update":                  "permanent: IfMatch is the value of the If-Match header",
	"deploymentmanager/deployments.Service.UpdateGateConfiguration": "permanent: IfMatch is the value of the If-Match header",
	"devices/registration.Service.Create":                           "permanent: ID and GroupID are values of the request body (the device to register and the group it joins), not a path segment",
	"dtm.DefinitionService.Compose":                                 "permanent: Items are the definitions to compose, the body of the request",
	"dtm.LinkedSeriesService.Set":                                   "permanent: Series is the body of the request (the linked series of the asset)",
	"dtm.LinkedSeriesService.SetSource":                             "permanent: Source is the body of the request (the source of the series)",
	"identity.Service.Create":                                       "permanent: ExternalID is the external id to create, a value of the request body; the managed object is the positional parameter",
	"loginoptions.Service.UpdateAccess":                             "permanent: OnlyManagementTenantAccess is a value of the request body",
	"repository/configuration.Service.Create":                       "permanent: Name is the name of the configuration to create, a value of the request body",
	"repository/configuration.Service.List":                         "permanent: the fields are filters of an inventory query, not path segments",
	"repository/firmware/firmwareitems.Service.Create":              "permanent: Name is the name of the firmware to create, a value of the request body",
	"repository/firmware/firmwareitems.Service.List":                "permanent: the fields are filters of an inventory query, not path segments",
	"repository/firmware/firmwarepatches.Service.CreatePatch":       "permanent: the parent of a get-or-create which may also create the parent, so it is input data",
	"repository/firmware/firmwarepatches.Service.List":              "permanent: FirmwareID is a bygroupid filter of an inventory query, not a path segment; the other fields are filters too",
	"repository/firmware/firmwareversions.Service.CreateVersion":    "permanent: the parent of a get-or-create which may also create the parent, so it is input data",
	"repository/firmware/firmwareversions.Service.DeleteAndCreate":  "permanent: the parent of a get-or-create which may also create the parent, so it is input data",
	"repository/firmware/firmwareversions.Service.List":             "permanent: FirmwareID is a bygroupid filter of an inventory query, not a path segment; the other fields are filters too",
	"repository/software/softwareitems.Service.Delete":              "permanent: ForceCascade is a flag which the SDK turns into the query parameter itself; it is not a path segment",
	"repository/software/softwareitems.Service.List":                "permanent: the fields are filters of an inventory query, not path segments",
	"repository/software/softwareversions.Service.CreateVersion":    "permanent: the parent of a get-or-create which may also create the parent, so it is input data",
	"repository/software/softwareversions.Service.DeleteAndCreate":  "permanent: the parent of a get-or-create which may also create the parent, so it is input data",
	"repository/software/softwareversions.Service.List":             "permanent: SoftwareID is a bygroupid filter of an inventory query, not a path segment; the other fields are filters too",
	"smartresttemplates.Service.Create":                             "permanent: Name is the external id of the template collection to create, a value of the request body",
	"tenants/devicestatistics.Service.ListDaily":                    "permanent: Date selects the period of the collection (a path segment which is not the identity of a resource)",
	"tenants/devicestatistics.Service.ListMonthly":                  "permanent: Date selects the period of the collection (a path segment which is not the identity of a resource)",
	"tenants/logintokens.Service.Create":                            "permanent: RequestOrigin is the value of the Origin header",
	"tenants/tenantoptions.Service.UpdateEditableFlag":              "permanent: Editable is the value of the request body",
	"trustedcertificates.Service.Proof":                             "permanent: Code and PrivateKey are the inputs of the proof of possession, values of the request body",
	"trustedcertificates.Service.ProofEndToEnd":                     "permanent: Code and PrivateKey are the inputs of the proof of possession, values of the request body",
	"users.Service.ResetPassword":                                   "permanent: Token, Email, NewPassword and PasswordStrength are values of the request body, tagged url:\"-\" so that they never reach the query string",
}

// Every exception table holds only permanent entries: a table entry is a
// decision with a reason, not a debt. (checkExceptions applies the same pattern
// when a rule runs; this test also covers the tables of other shapes.)
func TestExceptionTablesArePermanent(t *testing.T) {
	tables := map[string]map[string]string{
		"shapeExceptions":       shapeExceptions,
		"swallowExceptions":     swallowExceptions,
		"dryRunExceptions":      dryRunExceptions,
		"queryNameExceptions":   queryNameExceptions,
		"surfaceExceptions":     surfaceExceptions,
		"surfaceNameExceptions": surfaceNameExceptions,
	}
	uploads := map[string]string{}
	for k, e := range uploadExceptions {
		uploads[k] = e.reason
	}
	tables["uploadExceptions"] = uploads
	for name, table := range tables {
		for k, reason := range table {
			assert.Regexp(t, shapeReasonPattern, reason, "%s[%s]: every entry is permanent and says why", name, k)
		}
	}
}
