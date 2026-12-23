package api

// restGolden are the requests of restCases recorded before step 4c of the change one-crud-shape.
var restGolden = map[string][]string{
	"accessmappings.Create": {
		"POST /tenant/loginOptions/OAUTH2/accessMappings | ct=application/json | accept=application/json | {\"zeta\":1,\"name\":\"n\",\"b\":[2,1],\"a\":1.50}\n",
	},
	"accessmappings.Delete": {
		"DELETE /tenant/loginOptions/OAUTH2/accessMappings/5 | ct= | accept= | ",
	},
	"accessmappings.Get": {
		"GET /tenant/loginOptions/OAUTH2/accessMappings/5 | ct= | accept=application/json | ",
	},
	"accessmappings.List": {
		"GET /tenant/loginOptions/OAUTH2/accessMappings | ct= | accept=application/json | ",
	},
	"accessmappings.Update": {
		"PUT /tenant/loginOptions/OAUTH2/accessMappings/5 | ct=application/json | accept=application/json | {\"name\":\"n\",\"x\":1}\n",
	},
	"applications.Create": {
		"POST /application/applications | ct=application/json | accept=application/json | {\"zeta\":1,\"name\":\"n\",\"b\":[2,1],\"a\":1.50}\n",
	},
	"applications.Get": {
		"GET /application/applications/7 | ct= | accept=application/json | ",
	},
	"applications.Get name": {
		"GET /application/applications?pageSize=2000 | ct= | accept=application/json | ",
		"GET /application/applications/7 | ct= | accept=application/json | ",
	},
	"applications.Update": {
		"PUT /application/applications/7 | ct=application/json | accept=application/json | {\"zeta\":1,\"name\":\"n\",\"b\":[2,1],\"a\":1.50}\n",
	},
	"applications.Update name": {
		"GET /application/applications?pageSize=2000 | ct= | accept=application/json | ",
		"PUT /application/applications/7 | ct=application/json | accept=application/json | {\"name\":\"n\",\"x\":1}\n",
	},
	"bootstrapuser.Get": {
		"GET /application/applications/7/bootstrapUser | ct= | accept=application/json | ",
	},
	"certificateauthority.GetOrCreate": {
		"POST /certificate-authority | ct= | accept=application/json | ",
		"GET /tenant/tenants/t2/trusted-certificates?certificateAuthority=true | ct= | accept= | ",
	},
	"certificateauthority.Update": {
		"GET /tenant/tenants/t2/trusted-certificates?certificateAuthority=true | ct= | accept= | ",
		"PUT /tenant/tenants/t2/trusted-certificates/ab12 | ct=application/json | accept=application/json | {\"name\":\"n\",\"x\":1}\n",
	},
	"currentapplication.Get": {
		"GET /application/currentApplication | ct= | accept=application/json | ",
	},
	"currentapplication.Update": {
		"PUT /application/currentApplication | ct=application/json | accept=application/json | {\"zeta\":1,\"name\":\"n\",\"b\":[2,1],\"a\":1.50}\n",
	},
	"currentmicroservice.Get": {
		"GET /application/currentApplication | ct= | accept=application/json | ",
	},
	"currentuser.Get": {
		"GET /user/currentUser | ct= | accept=application/json | ",
	},
	"currentuser.Update": {
		"PUT /user/currentUser | ct=application/json | accept=application/json | {\"zeta\":1,\"name\":\"n\",\"b\":[2,1],\"a\":1.50}\n",
	},
	"databroker.Get": {
		"GET /databroker/connectors/7 | ct= | accept=application/json | ",
	},
	"databroker.Update": {
		"PUT /databroker/connectors/7 | ct=application/json | accept=application/json | {\"zeta\":1,\"name\":\"n\",\"b\":[2,1],\"a\":1.50}\n",
	},
	"datahub jobs.Create": {
		"POST /service/datahub/dremio/api/v3/sql | ct=application/json | accept=application/json | {\"zeta\":1,\"name\":\"n\",\"b\":[2,1],\"a\":1.50}\n",
	},
	"datahub jobs.Get": {
		"GET /service/datahub/dremio/api/v3/job/7 | ct= | accept=application/json | ",
	},
	"dataprep diagnostics.Download": {
		"GET /service/dataprep/v1/diagnostics | ct= | accept=application/zip | ",
	},
	"dataprep rules.Delete": {
		"DELETE /service/dataprep/v1/rules/r1 | ct= | accept= | ",
	},
	"dataprep rules.Get": {
		"GET /service/dataprep/v1/rules/r1/deployed | ct= | accept=application/json | ",
	},
	"dtm assets.Create": {
		"POST /service/dtm/assets?fetchTypeFromSource=true | ct=application/json | accept=application/json | {\"zeta\":1,\"name\":\"n\",\"b\":[2,1],\"a\":1.50}\n",
	},
	"dtm assets.GetOrCreate": {
		"POST /service/dtm/assets | ct=application/json | accept=application/json | {\"c8y_ExternalId\":\"x1\",\"name\":\"n\",\"x\":1}\n",
	},
	"dtm assets.Update": {
		"PUT /service/dtm/assets/9 | ct=application/json | accept=application/json | {\"name\":\"n\",\"x\":1}\n",
	},
	"dtm assets.Upsert": {
		"POST /service/dtm/assets | ct=application/json | accept=application/json | {\"c8y_ExternalId\":\"x1\",\"name\":\"n\",\"x\":1}\n",
	},
	"dtm definitions.Create": {
		"POST /service/dtm/definitions/assets | ct=application/json | accept=application/json | {\"identifier\":\"d1\",\"tags\":[\"a\"]}\n",
	},
	"dtm definitions.Delete": {
		"DELETE /service/dtm/definitions/assets/d1 | ct= | accept= | ",
	},
	"dtm definitions.Get": {
		"GET /service/dtm/definitions/assets/d1 | ct= | accept=application/json | ",
	},
	"dtm definitions.GetOrCreate": {
		"GET /service/dtm/definitions/assets/d1 | ct= | accept=application/json | ",
	},
	"dtm definitions.Update": {
		"PUT /service/dtm/definitions/assets | ct=application/json | accept=application/json | {\"identifier\":\"d1\"}\n",
	},
	"dtm definitions.Upsert": {
		"GET /service/dtm/definitions/assets/d1 | ct= | accept=application/json | ",
	},
	"dtm linkedseries.Delete": {
		"DELETE /service/dtm/assets/9/linkedSeries?fragment=frag&series=ser | ct= | accept= | ",
	},
	"dtm subassets.Create": {
		"POST /service/dtm/assets/9/subAssets | ct=application/json | accept=application/json | {\"name\":\"n\",\"x\":1}\n",
	},
	"dtm subassets.GetOrCreate": {
		"GET /service/dtm/assets/externalIds/x2 | ct= | accept=application/json | ",
		"POST /service/dtm/assets/9/subAssets/9 | ct= | accept=application/json | ",
	},
	"features.Delete": {
		"DELETE /features/f1/by-tenant | ct= | accept= | ",
	},
	"features.Get": {
		"GET /features/f1 | ct= | accept=application/json | ",
	},
	"features.List": {
		"GET /features | ct= | accept=application/json | ",
	},
	"features.Update": {
		"PUT /features/f1/by-tenant | ct=application/json | accept=application/json | {\"zeta\":1,\"name\":\"n\",\"b\":[2,1],\"a\":1.50}\n",
	},
	"identity.Create": {
		"POST /identity/globalIds/42/externalIds | ct=application/json | accept=application/json | {\"externalId\":\"x1\",\"type\":\"c8y_Serial\"}\n",
	},
	"identity.Create default type": {
		"POST /identity/globalIds/42/externalIds | ct=application/json | accept=application/json | {\"externalId\":\"x1\",\"type\":\"c8y_Global\"}\n",
	},
	"identity.Delete": {
		"DELETE /identity/externalIds/c8y_Serial/x1 | ct= | accept= | ",
	},
	"identity.Get": {
		"GET /identity/externalIds/c8y_Serial/x1 | ct= | accept=application/json | ",
	},
	"identity.Get default type": {
		"GET /identity/externalIds/c8y_Global/x1 | ct= | accept=application/json | ",
	},
	"identity.List": {
		"GET /identity/globalIds/42/externalIds | ct= | accept=application/json | ",
	},
	"inventoryaccessmappings.Create": {
		"POST /tenant/loginOptions/OAUTH2/inventoryAccessMappings | ct=application/json | accept=application/json | {\"zeta\":1,\"name\":\"n\",\"b\":[2,1],\"a\":1.50}\n",
	},
	"inventoryaccessmappings.Delete": {
		"DELETE /tenant/loginOptions/OAUTH2/inventoryAccessMappings/5 | ct= | accept= | ",
	},
	"inventoryaccessmappings.Get": {
		"GET /tenant/loginOptions/OAUTH2/inventoryAccessMappings/5 | ct= | accept=application/json | ",
	},
	"inventoryaccessmappings.List": {
		"GET /tenant/loginOptions/OAUTH2/inventoryAccessMappings | ct= | accept=application/json | ",
	},
	"inventoryaccessmappings.Update": {
		"PUT /tenant/loginOptions/OAUTH2/inventoryAccessMappings/5 | ct=application/json | accept=application/json | {\"name\":\"n\",\"x\":1}\n",
	},
	"loggers.Get": {
		"GET /service/ms/loggers/log1 | ct= | accept=application/json | ",
	},
	"loggers.List": {
		"GET /service/ms/loggers | ct= | accept=application/json | ",
	},
	"loginoptions.Create": {
		"POST /tenant/loginOptions | ct=application/json | accept=application/json | {\"zeta\":1,\"name\":\"n\",\"b\":[2,1],\"a\":1.50}\n",
	},
	"loginoptions.Delete": {
		"DELETE /tenant/loginOptions/OAUTH2 | ct= | accept= | ",
	},
	"loginoptions.Get": {
		"GET /tenant/loginOptions/OAUTH2 | ct= | accept=application/json | ",
	},
	"loginoptions.Update": {
		"PUT /tenant/loginOptions/OAUTH2 | ct=application/json | accept=application/json | {\"zeta\":1,\"name\":\"n\",\"b\":[2,1],\"a\":1.50}\n",
	},
	"logintokens.Create": {
		"POST /tenant/oauth/token?tenant_id=t2 | ct=application/x-www-form-urlencoded | accept=application/json | grant_type=PASSWORD&password=p&tfa_code=1&username=u",
	},
	"microservices.Create": {
		"POST /application/applications | ct=application/json | accept=application/json | {\"zeta\":1,\"name\":\"n\",\"b\":[2,1],\"a\":1.50}\n",
	},
	"microservices.Get": {
		"GET /application/applications/7 | ct= | accept=application/json | ",
	},
	"microservices.Update": {
		"PUT /application/applications/7 | ct=application/json | accept=application/json | {\"name\":\"n\",\"x\":1}\n",
	},
	"notification2.CreateRaw": {
		"GET /inventory/managedObjects?pageSize=2&query=%24filter%3D%28name+eq+%27dev01%27%29+%24orderby%3Dname%2CcreationTime | ct= | accept=application/json | ",
		"POST /notification2/subscriptions | ct=application/json | accept=application/json | {\"context\":\"mo\",\"source\":{\"id\":\"42\"},\"subscription\":\"s\"}\n",
	},
	"notification2.CreateRaw id": {
		"POST /notification2/subscriptions | ct=application/json | accept=application/json | {\"zeta\":1,\"name\":\"n\",\"b\":[2,1],\"a\":1.50}\n",
	},
	"notification2.CreateTokenRaw": {
		"POST /notification2/token | ct=application/json | accept=application/json | {\"zeta\":1,\"name\":\"n\",\"b\":[2,1],\"a\":1.50}\n",
	},
	"notification2.Delete": {
		"DELETE /notification2/subscriptions/7 | ct= | accept= | ",
	},
	"notification2.Get": {
		"GET /notification2/subscriptions/7 | ct= | accept=application/json | ",
	},
	"registration.Create typed": {
		"POST /devicecontrol/newDeviceRequests | ct=application/vnd.com.nsn.cumulocity.newdevicerequest+json | accept=application/json | {\"id\":\"dev1\",\"groupId\":\"5\",\"type\":\"t\",\"enrollmentToken\":\"tok\"}\n",
	},
	"registration.CreateCredentials typed": {
		"POST /devicecontrol/deviceCredentials | ct=application/vnd.com.nsn.cumulocity.devicecredentials+json | accept=application/json | {\"id\":\"dev1\",\"securityToken\":\"s\"}\n",
	},
	"registration.CreateCredentialsRaw": {
		"POST /devicecontrol/deviceCredentials | ct=application/vnd.com.nsn.cumulocity.devicecredentials+json | accept=application/json | {\"zeta\":1,\"name\":\"n\",\"b\":[2,1],\"a\":1.50}\n",
	},
	"registration.CreateRaw": {
		"POST /devicecontrol/newDeviceRequests | ct=application/vnd.com.nsn.cumulocity.newdevicerequest+json | accept=application/json | {\"groupId\":\"5\",\"id\":\"dev1\"}\n",
	},
	"registration.CreateRaw group name": {
		"GET /inventory/managedObjects?pageSize=2&query=%24filter%3Dhas%28c8y_IsDeviceGroup%29+and+%28name+eq+%27grp%27%29+%24orderby%3Dname&withChildren=false | ct= | accept= | ",
		"POST /devicecontrol/newDeviceRequests | ct=application/vnd.com.nsn.cumulocity.newdevicerequest+json | accept=application/json | {\"groupId\":\"42\",\"id\":\"dev1\"}\n",
	},
	"registration.Delete": {
		"DELETE /devicecontrol/newDeviceRequests/7 | ct= | accept= | ",
	},
	"registration.Get": {
		"GET /devicecontrol/newDeviceRequests/7 | ct= | accept=application/json | ",
	},
	"registration.Update typed": {
		"PUT /devicecontrol/newDeviceRequests/7 | ct=application/vnd.com.nsn.cumulocity.newdevicerequest+json | accept=application/json | {\"status\":\"ACCEPTED\",\"securityToken\":\"s\"}\n",
	},
	"registration.UpdateRaw": {
		"PUT /devicecontrol/newDeviceRequests/7 | ct=application/vnd.com.nsn.cumulocity.newdevicerequest+json | accept=application/json | {\"zeta\":1,\"name\":\"n\",\"b\":[2,1],\"a\":1.50}\n",
	},
	"remoteaccess.Delete": {
		"DELETE /service/remoteaccess/devices/42/configurations/3 | ct= | accept= | ",
	},
	"remoteaccess.Get": {
		"GET /service/remoteaccess/devices/42/configurations/3 | ct= | accept=application/json | ",
	},
	"remoteaccess.Get name": {
		"GET /inventory/managedObjects?pageSize=2&query=%24filter%3D%28name+eq+%27dev01%27%29+%24orderby%3Dname%2CcreationTime | ct= | accept=application/json | ",
		"GET /service/remoteaccess/devices/42/configurations/3 | ct= | accept=application/json | ",
	},
	"remoteaccess.Update": {
		"GET /inventory/managedObjects?pageSize=2&query=%24filter%3D%28name+eq+%27dev01%27%29+%24orderby%3Dname%2CcreationTime | ct= | accept=application/json | ",
		"PUT /service/remoteaccess/devices/42/configurations/3 | ct=application/json | accept=application/json | {\"zeta\":1,\"name\":\"n\",\"b\":[2,1],\"a\":1.50}\n",
	},
	"retentionrules.Create": {
		"POST /retention/retentions | ct=application/json | accept=application/json | {\"zeta\":1,\"name\":\"n\",\"b\":[2,1],\"a\":1.50}\n",
	},
	"retentionrules.Delete": {
		"DELETE /retention/retentions/7 | ct= | accept= | ",
	},
	"retentionrules.Get": {
		"GET /retention/retentions/7 | ct= | accept=application/json | ",
	},
	"retentionrules.Update": {
		"PUT /retention/retentions/7 | ct=application/json | accept=application/json | {\"name\":\"n\",\"x\":1}\n",
	},
	"smartresttemplates.Delete": {
		"GET /identity/externalIds/c8y_SmartRest2DeviceIdentifier/tpl | ct= | accept=application/json | ",
	},
	"smartresttemplates.Get": {
		"GET /identity/externalIds/c8y_SmartRest2DeviceIdentifier/tpl | ct= | accept=application/json | ",
	},
	"systemoptions.Get": {
		"GET /tenant/system/options/c8y/key1 | ct= | accept=application/json | ",
	},
	"tenantoptions.Create": {
		"POST /tenant/options | ct=application/json | accept=application/json | {\"zeta\":1,\"name\":\"n\",\"b\":[2,1],\"a\":1.50}\n",
	},
	"tenantoptions.Delete": {
		"DELETE /tenant/options/c8y/key1 | ct= | accept= | ",
	},
	"tenantoptions.Get": {
		"GET /tenant/options/c8y/key1 | ct= | accept=application/json | ",
	},
	"tenantoptions.Update": {
		"PUT /tenant/options/c8y/key1 | ct=application/json | accept=application/json | {\"zeta\":1,\"name\":\"n\",\"b\":[2,1],\"a\":1.50}\n",
	},
	"tenantoverrides.Delete": {
		"DELETE /features/f1/by-tenant | ct= | accept= | ",
	},
	"tenantoverrides.List": {
		"GET /features/f1/by-tenant | ct= | accept=application/json | ",
	},
	"tenants.Create": {
		"POST /tenant/tenants | ct=application/json | accept=application/json | {\"zeta\":1,\"name\":\"n\",\"b\":[2,1],\"a\":1.50}\n",
	},
	"tenants.Get": {
		"GET /tenant/tenants/t2 | ct= | accept=application/json | ",
	},
	"tenants.Update": {
		"PUT /tenant/tenants/t2 | ct=application/json | accept=application/json | {\"zeta\":1,\"name\":\"n\",\"b\":[2,1],\"a\":1.50}\n",
	},
	"trustedcertificates.Create": {
		"POST /tenant/tenants/t100/trusted-certificates?addToTrustStore=true | ct=application/json | accept=application/json | {\"zeta\":1,\"name\":\"n\",\"b\":[2,1],\"a\":1.50}\n",
	},
	"trustedcertificates.Create tenant": {
		"POST /tenant/tenants/t2/trusted-certificates | ct=application/json | accept=application/json | {\"name\":\"n\",\"x\":1}\n",
	},
	"trustedcertificates.Delete": {
		"DELETE /tenant/tenants/t2/trusted-certificates/ab12 | ct= | accept= | ",
	},
	"trustedcertificates.Get": {
		"GET /tenant/tenants/t100/trusted-certificates/ab12 | ct= | accept=application/json | ",
	},
	"trustedcertificates.Get tenant": {
		"GET /tenant/tenants/t2/trusted-certificates/ab12 | ct= | accept=application/json | ",
	},
	"trustedcertificates.Update": {
		"PUT /tenant/tenants/t100/trusted-certificates/ab12 | ct=application/json | accept=application/json | {\"zeta\":1,\"name\":\"n\",\"b\":[2,1],\"a\":1.50}\n",
	},
	"uiapplicationplugins.Delete": {
		"GET /application/applications/7 | ct= | accept=application/json | ",
		"GET /application/applications?hasVersions=true&pageSize=2000&type=HOSTED | ct= | accept=application/json | ",
		"GET /application/applications?availability=SHARED&hasVersions=true&pageSize=2000 | ct= | accept=application/json | ",
		"PUT /application/applications/7 | ct=application/json | accept=application/json | {\"config\":{\"remotes\":{}},\"id\":\"7\"}\n",
	},
	"uiapplicationplugins.List": {
		"GET /application/applications/7 | ct= | accept=application/json | ",
	},
	"uiplugins.Create": {
		"POST /application/applications | ct=application/json | accept=application/json | {\"name\":\"p\",\"key\":\"p-key\",\"contextPath\":\"p\",\"manifest\":{\"isPackage\":true}}\n",
	},
	"uiplugins.Delete": {
		"DELETE /application/applications/7 | ct= | accept= | ",
	},
	"uiplugins.Get": {
		"GET /application/applications/7 | ct= | accept=application/json | ",
	},
	"uiplugins.Update": {
		"PUT /application/applications/7 | ct=application/json | accept=application/json | {\"zeta\":1,\"name\":\"n\",\"b\":[2,1],\"a\":1.50}\n",
	},
	"usagestatisticsfiles.Create": {
		"POST /tenant/statistics/files | ct= | accept=application/json | ",
	},
	"usagestatisticsfiles.Get": {
		"GET /tenant/statistics/files/7 | ct= | accept= | ",
	},
	"usergroups.Create raw": {
		"POST /user/t100/groups | ct=application/json | accept=application/json | {\"zeta\":1,\"name\":\"n\",\"b\":[2,1],\"a\":1.50}\n",
	},
	"usergroups.Delete": {
		"DELETE /user/t100/groups/7?forceLogout=true | ct= | accept= | ",
	},
	"usergroups.Delete name": {
		"GET /user/t2/groupByName/admins | ct= | accept=application/json | ",
		"DELETE /user/t2/groups/77 | ct= | accept= | ",
	},
	"usergroups.Get": {
		"GET /user/t100/groups/7 | ct= | accept=application/json | ",
	},
	"usergroups.Get name": {
		"GET /user/t2/groupByName/admins | ct= | accept=application/json | ",
		"GET /user/t2/groups/77 | ct= | accept=application/json | ",
	},
	"usergroups.Update": {
		"PUT /user/t100/groups/7?forceLogout=true | ct=application/json | accept=application/json | {\"name\":\"n\",\"x\":1}\n",
	},
	"usergroups.Update name": {
		"GET /user/t100/groupByName/admins | ct= | accept=application/json | ",
		"PUT /user/t100/groups/77 | ct=application/json | accept=application/json | {\"zeta\":1,\"name\":\"n\",\"b\":[2,1],\"a\":1.50}\n",
	},
	"userroles.Get": {
		"GET /user/roles/ROLE_X | ct= | accept=application/json | ",
	},
	"userroles.Inventory.Create": {
		"POST /user/inventoryroles | ct=application/json | accept=application/json | {\"zeta\":1,\"name\":\"n\",\"b\":[2,1],\"a\":1.50}\n",
	},
	"userroles.Inventory.Delete": {
		"DELETE /user/inventoryroles/7 | ct= | accept= | ",
	},
	"userroles.Inventory.Get": {
		"GET /user/inventoryroles/7 | ct= | accept=application/json | ",
	},
	"userroles.Inventory.Update": {
		"PUT /user/inventoryroles/7 | ct=application/json | accept=application/json | {\"name\":\"n\",\"x\":1}\n",
	},
	"users.Create raw": {
		"POST /user/t100/users | ct=application/json | accept=application/json | {\"zeta\":1,\"name\":\"n\",\"b\":[2,1],\"a\":1.50}\n",
	},
	"users.Delete": {
		"DELETE /user/t100/users/u1 | ct= | accept= | ",
	},
	"users.Delete tenant": {
		"DELETE /user/t2/users/u1 | ct= | accept= | ",
	},
	"users.Get": {
		"GET /user/t100/users/u1 | ct= | accept=application/json | ",
	},
	"users.Get tenant": {
		"GET /user/t2/users/u1?withCertificates=true | ct= | accept=application/json | ",
	},
	"users.Update": {
		"PUT /user/t100/users/u1 | ct=application/json | accept=application/json | {\"name\":\"n\",\"x\":1}\n",
	},
	"users.Update tenant": {
		"PUT /user/t2/users/u1 | ct=application/json | accept=application/json | {\"zeta\":1,\"name\":\"n\",\"b\":[2,1],\"a\":1.50}\n",
	},
	"versions.Update": {
		"PUT /application/applications/7/versions/1.0.0 | ct=application/json | accept=application/vnd.com.nsn.cumulocity.applicationVersion+json | {\"tags\":[\"latest\",\"stable\"]}\n",
	},
	"versions.Update nil tags": {
		"PUT /application/applications/7/versions/1.0.0 | ct=application/json | accept=application/vnd.com.nsn.cumulocity.applicationVersion+json | {\"tags\":null}\n",
	},
}
