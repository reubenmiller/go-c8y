package api

// round3bGolden are the requests of round3bCases recorded before round 3, part b, of the change one-crud-shape.
var round3bGolden = map[string][]string{
	"childadditions.Assign id": {
		"POST /inventory/managedObjects/7/childAdditions | ct=application/vnd.com.nsn.cumulocity.managedobjectreference+json | accept= | {\"managedObject\":{\"id\":\"8\"}}\n",
	},
	"childadditions.Assign ids": {
		"POST /inventory/managedObjects/7/childAdditions | ct=application/vnd.com.nsn.cumulocity.managedobjectreferencecollection+json | accept= | {\"references\":[{\"managedObject\":{\"id\":\"8\"}},{\"managedObject\":{\"id\":\"9\"}}]}\n",
	},
	"childadditions.Assign map": {
		"POST /inventory/managedObjects/7/childAdditions | ct=application/vnd.com.nsn.cumulocity.managedobject+json | accept= | {\"name\":\"n\",\"x\":1}\n",
	},
	"childadditions.Assign raw": {
		"POST /inventory/managedObjects/7/childAdditions | ct=application/vnd.com.nsn.cumulocity.managedobject+json | accept= | {\"zeta\":1,\"name\":\"n\",\"b\":[2,1],\"a\":1.50}\n",
	},
	"childadditions.Unassign": {
		"DELETE /inventory/managedObjects/7/childAdditions/8 | ct= | accept= | ",
	},
	"childadditions.UnassignMany": {
		"DELETE /inventory/managedObjects/7/childAdditions | ct=application/vnd.com.nsn.cumulocity.managedobjectreferencecollection+json | accept= | {\"references\":[{\"managedObject\":{\"id\":\"8\"}},{\"managedObject\":{\"id\":\"9\"}}]}\n",
	},
	"childassets.Assign id": {
		"POST /inventory/managedObjects/7/childAssets | ct=application/vnd.com.nsn.cumulocity.managedobjectreference+json | accept= | {\"managedObject\":{\"id\":\"8\"}}\n",
	},
	"childassets.Assign map": {
		"POST /inventory/managedObjects/7/childAssets | ct=application/vnd.com.nsn.cumulocity.managedobject+json | accept= | {\"name\":\"n\",\"x\":1}\n",
	},
	"childassets.Unassign": {
		"DELETE /inventory/managedObjects/7/childAssets/8 | ct= | accept= | ",
	},
	"childassets.UnassignMany": {
		"DELETE /inventory/managedObjects/7/childAssets | ct=application/vnd.com.nsn.cumulocity.managedobjectreferencecollection+json | accept= | {\"references\":[{\"managedObject\":{\"id\":\"8\"}},{\"managedObject\":{\"id\":\"9\"}}]}\n",
	},
	"childdevices.Assign id": {
		"POST /inventory/managedObjects/7/childDevices | ct=application/vnd.com.nsn.cumulocity.managedobjectreference+json | accept= | {\"managedObject\":{\"id\":\"8\"}}\n",
	},
	"childdevices.Assign map": {
		"POST /inventory/managedObjects/7/childDevices | ct=application/vnd.com.nsn.cumulocity.managedobject+json | accept= | {\"name\":\"n\",\"x\":1}\n",
	},
	"childdevices.Unassign": {
		"DELETE /inventory/managedObjects/7/childDevices/8 | ct= | accept= | ",
	},
	"childdevices.UnassignMany": {
		"DELETE /inventory/managedObjects/7/childDevices | ct=application/vnd.com.nsn.cumulocity.managedobjectreferencecollection+json | accept= | {\"references\":[{\"managedObject\":{\"id\":\"8\"}},{\"managedObject\":{\"id\":\"9\"}}]}\n",
	},
	"currentmicroservice.ListSettings": {
		"GET /application/currentApplication/settings | ct= | accept=application/json | ",
	},
	"currentmicroservice.ListUsers": {
		"GET /application/currentApplication/subscriptions | ct= | accept=application/json | ",
	},
	"features.Disable": {
		"PUT /features/f1/by-tenant | ct=application/json | accept=application/json | {\"active\":false}\n",
	},
	"features.Enable": {
		"PUT /features/f1/by-tenant | ct=application/json | accept=application/json | {\"active\":true}\n",
	},
	"firmwareversions.DeleteAndCreate": {
		"DELETE /inventory/managedObjects/7?forceCascade=false | ct= | accept= | ",
		"POST /inventory/managedObjects/5/childAdditions | ct=application/vnd.com.nsn.cumulocity.managedobject+json | accept=application/json | {\"c8y_Firmware\":{\"url\":\"http://x/fw\",\"version\":\"1.0\"},\"c8y_Global\":{},\"type\":\"c8y_FirmwareBinary\"}\n",
	},
	"loggers.Set": {
		"POST /service/ms1/loggers/com.x | ct=application/json | accept=application/json | {\"configuredLevel\":\"DEBUG\"}\n",
	},
	"loggers.Set reset": {
		"POST /service/ms1/loggers/com.x | ct=application/json | accept=application/json | {\"configuredLevel\":null}\n",
	},
	"loginoptions.ListNoAuth": {
		"GET /tenant/loginOptions?management=true&pageSize=5&tenantId=t2 | ct= | accept=application/json | ",
	},
	"loginoptions.ListNoAuth empty": {
		"GET /tenant/loginOptions | ct= | accept=application/json | ",
	},
	"loginoptions.UpdateAccess": {
		"PUT /tenant/loginOptions/OAUTH2?targetTenant=t2 | ct=application/json | accept=application/json | {\"onlyManagementTenantAccess\":true}\n",
	},
	"loginoptions.UpdateAccess no tenant": {
		"PUT /tenant/loginOptions/BASIC | ct=application/json | accept=application/json | {\"onlyManagementTenantAccess\":false}\n",
	},
	"managedobjects.CreateBulk": {
		"POST /inventory/managedObjects | ct=application/vnd.com.nsn.cumulocity.managedobjectcollection+json | accept=application/json | {\"managedObjects\":[{\"name\":\"n\",\"x\":1},{\"zeta\":1,\"name\":\"n\",\"b\":[2,1],\"a\":1.50}]}\n",
	},
	"managedobjects.CreateBulkStream": {
		"POST /inventory/managedObjects | ct=application/vnd.com.nsn.cumulocity.managedobjectcollection+json | accept=application/json | {\"managedObjects\":[{\"id\":\"0\",\"name\":\"n\"},{\"id\":\"1\",\"name\":\"n\"}]}\n",
		"POST /inventory/managedObjects | ct=application/vnd.com.nsn.cumulocity.managedobjectcollection+json | accept=application/json | {\"managedObjects\":[{\"id\":\"2\",\"name\":\"n\"}]}\n",
	},
	"managedobjects.GetAvailability": {
		"GET /inventory/managedObjects/7/availability | ct= | accept=application/json | ",
	},
	"managedobjects.GetUser": {
		"GET /inventory/managedObjects/7/user | ct= | accept=application/json | ",
	},
	"managedobjects.ListSupportedMeasurements": {
		"GET /inventory/managedObjects/7/supportedMeasurements | ct= | accept=application/json | ",
	},
	"managedobjects.ListSupportedSeries": {
		"GET /inventory/managedObjects/7/supportedSeries | ct= | accept=application/json | ",
	},
	"managedobjects.UpdateBulk": {
		"PUT /inventory/managedObjects | ct=application/vnd.com.nsn.cumulocity.managedobjectcollection+json | accept=application/json | {\"managedObjects\":[{\"id\":\"1\",\"name\":\"a\"},{\"id\":\"2\",\"name\":\"b\"}]}\n",
	},
	"managedobjects.UpdateBulkStream": {
		"PUT /inventory/managedObjects | ct=application/vnd.com.nsn.cumulocity.managedobjectcollection+json | accept=application/json | {\"managedObjects\":[{\"id\":\"0\",\"name\":\"n\"},{\"id\":\"1\",\"name\":\"n\"}]}\n",
		"PUT /inventory/managedObjects | ct=application/vnd.com.nsn.cumulocity.managedobjectcollection+json | accept=application/json | {\"managedObjects\":[{\"id\":\"2\",\"name\":\"n\"}]}\n",
	},
	"managedobjects.UpdateUser map": {
		"PUT /inventory/managedObjects/7/user | ct=application/vnd.com.nsn.cumulocity.managedobjectuser+json | accept=application/vnd.com.nsn.cumulocity.managedobjectuser+json | {\"name\":\"n\",\"x\":1}\n",
	},
	"managedobjects.UpdateUser raw": {
		"PUT /inventory/managedObjects/7/user | ct=application/vnd.com.nsn.cumulocity.managedobjectuser+json | accept=application/vnd.com.nsn.cumulocity.managedobjectuser+json | {\"zeta\":1,\"name\":\"n\",\"b\":[2,1],\"a\":1.50}\n",
	},
	"measurements.CreateMany": {
		"POST /measurement/measurements | ct=application/vnd.com.nsn.cumulocity.measurementcollection+json | accept=application/json | {\"measurements\":[{\"source\":{\"id\":\"7\"},\"type\":\"t\"}]}\n",
	},
	"measurements.CreateMany name source": {
		"GET /inventory/managedObjects?pageSize=2&query=%24filter%3D%28name+eq+%27dev01%27%29+%24orderby%3Dname%2CcreationTime | ct= | accept=application/json | ",
		"POST /measurement/measurements | ct=application/vnd.com.nsn.cumulocity.measurementcollection+json | accept=application/json | {\"measurements\":[{\"type\":\"t\",\"source\":{\"id\":\"42\"}}]}\n",
	},
	"measurements.CreateMany raw": {
		"POST /measurement/measurements | ct=application/vnd.com.nsn.cumulocity.measurementcollection+json | accept=application/json | {\"measurements\":[{\"type\":\"t\",\"source\":{\"id\":\"7\"},\"time\":\"2024-01-01T00:00:00Z\"}]}\n",
	},
	"measurements.Export": {
		"GET /measurement/measurements?pageSize=5&revert=false&source=7&type=t | ct= | accept=text/csv | ",
	},
	"measurements.Export name source": {
		"GET /inventory/managedObjects?pageSize=2&query=%24filter%3D%28name+eq+%27dev01%27%29+%24orderby%3Dname%2CcreationTime | ct= | accept=application/json | ",
		"GET /measurement/measurements?revert=false&source=42 | ct= | accept=application/vnd.ms-excel | ",
	},
	"microservices.Deploy": {
		"GET /application/applications?name=my-ms2&pageSize=1&type=MICROSERVICE | ct= | accept=application/json | ",
		"GET /application/applications/7 | ct= | accept=application/json | ",
		"PUT /application/applications/7 | ct=application/json | accept=application/json | {\"requiredRoles\":[\"ROLE_A\"],\"roles\":[\"ROLE_B\"]}\n",
		"POST /tenant/tenants/t100/applications | ct=application/json | accept=application/json | {\"application\":{\"self\":\"\"}}\n",
	},
	"microservices.Deploy defaults": {
		"GET /application/applications?name=my-ms&pageSize=1&type=MICROSERVICE | ct= | accept=application/json | ",
		"GET /application/applications/7 | ct= | accept=application/json | ",
		"PUT /application/applications/7 | ct=application/json | accept=application/json | {\"requiredRoles\":[\"ROLE_A\"],\"roles\":[\"ROLE_B\"]}\n",
	},
	"microservices.Enable": {
		"POST /tenant/tenants/t100/applications | ct=application/json | accept=application/json | {\"application\":{\"id\":\"7\"}}\n",
	},
	"microservices.Enable raw": {
		"POST /tenant/tenants/t100/applications | ct=application/json | accept=application/json | {\"application\":{\"id\":\"7\"},\"x\":1.50}\n",
	},
	"microservices.GetStatus": {
		"GET /inventory/managedObjects?type=c8y_Application_7 | ct= | accept=application/json | ",
	},
	"microservices.ListServiceUsers": {
		"GET /application/applications/7/bootstrapUser | ct= | accept=application/json | ",
		"GET /application/currentApplication/subscriptions | ct= | accept=application/json | ",
	},
	"microservices.Unsubscribe": {
		"DELETE /tenant/tenants/t2/applications/7 | ct= | accept= | ",
	},
	"microservices.Upload": {
		"POST /application/applications/7/binaries | ct=multipart/form-data; boundary=X | accept=application/json | --X\r\nContent-Disposition: form-data; name=\"file\"; filename=\"cumulocity.json\"\r\nContent-Type: text/plain; charset=utf-8\r\n\r\n{\"name\":\"my-ms\",\"version\":\"1.0.0\",\"requiredRoles\":[\"ROLE_A\"],\"roles\":[\"ROLE_B\"]}\r\n--X--\r\n",
	},
	"notification2.CreateToken": {
		"POST /notification2/token | ct=application/json | accept=application/json | {\"expiresInMinutes\":30,\"subscriber\":\"me\",\"subscription\":\"sub\",\"shared\":true}\n",
	},
	"notification2.CreateToken body": {
		"POST /notification2/token | ct=application/json | accept=application/json | {\"zeta\":1,\"name\":\"n\",\"b\":[2,1],\"a\":1.50,\"subscription\":\"sub\"}\n",
	},
	"notification2.CreateToken default subscriber": {
		"POST /notification2/token | ct=application/json | accept=application/json | {\"subscriber\":\"dflt\",\"subscription\":\"sub\"}\n",
	},
	"notification2.UnsubscribeSubscriber": {
		"POST /notification2/unsubscribe?token=tok.en.x | ct= | accept=application/json | ",
	},
	"softwareversions.DeleteAndCreate": {
		"DELETE /inventory/managedObjects/7?forceCascade=false | ct= | accept= | ",
		"POST /inventory/managedObjects/5/childAdditions | ct=application/vnd.com.nsn.cumulocity.managedobject+json | accept=application/json | {\"c8y_Global\":{},\"c8y_Software\":{\"url\":\"http://x/sw\",\"version\":\"1.0\"},\"type\":\"c8y_SoftwareBinary\"}\n",
	},
	"tenantoverrides.DeleteForTenant": {
		"DELETE /features/f1/by-tenant/t2 | ct= | accept= | ",
	},
	"tenantoverrides.Disable": {
		"PUT /features/f1/by-tenant | ct=application/json | accept=application/json | {\"active\":false}\n",
	},
	"tenantoverrides.DisableForTenant": {
		"PUT /features/f1/by-tenant/t2 | ct=application/json | accept=application/json | {\"active\":false}\n",
	},
	"tenantoverrides.Enable": {
		"PUT /features/f1/by-tenant | ct=application/json | accept=application/json | {\"active\":true}\n",
	},
	"tenantoverrides.EnableForTenant": {
		"PUT /features/f1/by-tenant/t2 | ct=application/json | accept=application/json | {\"active\":true}\n",
	},
	"tenantoverrides.Set false": {
		"PUT /features/f1/by-tenant | ct=application/json | accept=application/json | {\"active\":false}\n",
	},
	"tenantoverrides.Set true": {
		"PUT /features/f1/by-tenant | ct=application/json | accept=application/json | {\"active\":true}\n",
	},
	"tenantoverrides.SetForTenant false": {
		"PUT /features/f1/by-tenant/t2 | ct=application/json | accept=application/json | {\"active\":false}\n",
	},
	"tenantoverrides.SetForTenant true": {
		"PUT /features/f1/by-tenant/t2 | ct=application/json | accept=application/json | {\"active\":true}\n",
	},
}
