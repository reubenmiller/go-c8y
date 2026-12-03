package api

// round3aGolden are the requests of round3aCases recorded before round 3, part a, of the change one-crud-shape.
// One request differs from the recorded one on purpose: ListByName sent the name
// also as the query parameter "Name" (the options field had no url tag); the
// name is only the path of the request now.
var round3aGolden = map[string][]string{
	"alarms.UpdateList": {
		"PUT /alarm/alarms?source=7&status=ACTIVE | ct=application/json | accept=application/json | {\"name\":\"n\",\"x\":1}\n",
	},
	"applications.DeleteBinary": {
		"DELETE /application/applications/7/binaries/b1 | ct= | accept= | ",
	},
	"applications.DeployHosted create": {
		"GET /application/applications?name=myapp&type=HOSTED | ct= | accept=application/json | ",
		"POST /application/applications | ct=application/json | accept=application/json | {\"key\":\"k1\",\"name\":\"myapp\",\"type\":\"HOSTED\",\"contextPath\":\"myapp\",\"resourcesUrl\":\"/\"}\n",
	},
	"applications.DeployHosted default key": {
		"GET /application/applications?name=myapp&type=HOSTED | ct= | accept=application/json | ",
		"POST /application/applications | ct=application/json | accept=application/json | {\"key\":\"myapp-application-key\",\"name\":\"myapp\",\"type\":\"HOSTED\",\"contextPath\":\"myapp\",\"resourcesUrl\":\"/\"}\n",
	},
	"applications.DeployHosted upload": {
		"GET /application/applications?name=myapp&type=HOSTED | ct= | accept=application/json | ",
		"POST /application/applications | ct=application/json | accept=application/json | {\"key\":\"k1\",\"name\":\"myapp\",\"type\":\"HOSTED\",\"contextPath\":\"myapp\",\"resourcesUrl\":\"/\"}\n",
		"POST /application/applications/7/binaries | ct=multipart/form-data; boundary=X | accept=application/json | --X\r\nContent-Disposition: form-data; name=\"file\"; filename=\"app.zip\"\r\nContent-Type: text/plain; charset=utf-8\r\n\r\nPK-not-a-real-zip\r\n--X--\r\n",
	},
	"applications.DownloadBinary": {
		"GET /application/applications/7/binaries/b1 | ct= | accept=application/octet-stream | ",
	},
	"applications.ListBinaries": {
		"GET /application/applications/7/binaries | ct= | accept=application/json | ",
	},
	"applications.ListByName": {
		"GET /application/applicationsByName/cockpit?pageSize=5 | ct= | accept=application/json | ",
	},
	"applications.ResetAuthType": {
		"PUT /application/applications/7/authType | ct=application/json | accept=application/json | {\"requiredAuthType\":\"NONE\"}\n",
	},
	"applications.Unsubscribe": {
		"DELETE /tenant/tenants/t2/applications/7 | ct= | accept= | ",
	},
	"applications.Upload": {
		"POST /application/applications/7/binaries | ct=multipart/form-data; boundary=X | accept=application/json | --X\r\nContent-Disposition: form-data; name=\"file\"; filename=\"app.zip\"\r\nContent-Type: text/plain; charset=utf-8\r\n\r\nPK-not-a-real-zip\r\n--X--\r\n",
	},
	"currentapplication.ListSubscriptions": {
		"GET /application/currentApplication/subscriptions | ct= | accept=application/json | ",
	},
	"currentapplication.SetAuthType": {
		"PUT /application/currentApplication/authType | ct=application/json | accept=application/json | {\"requiredAuthType\":\"CERTIFICATES\"}\n",
	},
	"datahub jobs.Cancel": {
		"POST /service/datahub/dremio/api/v3/job/7/cancel | ct= | accept=application/json | ",
	},
	"datahub jobs.GetResults": {
		"GET /service/datahub/dremio/api/v3/job/7/results?offset=3 | ct= | accept=application/json | ",
	},
	"datahub.GetTenant": {
		"GET /service/datahub/tenant | ct= | accept=application/json | ",
	},
	"datahub.ListUsers": {
		"GET /service/datahub/dremio/users | ct= | accept=application/json | ",
	},
	"datahub.Query": {
		"POST /service/datahub/sql?version=v1 | ct=application/json | accept=application/json | {\"zeta\":1,\"name\":\"n\",\"b\":[2,1],\"a\":1.50}\n",
	},
	"datahub.Query no version": {
		"POST /service/datahub/sql | ct=application/json | accept=application/json | {\"name\":\"n\",\"x\":1}\n",
	},
	"dataprep rules.GetDraft": {
		"GET /service/dataprep/v1/rules/r1/draft | ct= | accept=application/json | ",
	},
	"dataprep tests.Run": {
		"POST /service/dataprep/v1/run-tests | ct=application/json | accept=application/json | {\"config\":{\"a\":1},\"jsCode\":\"export function onMessage(){}\",\"tests\":{\"t\":{\"inputs\":[{\"payload\":\"{}\",\"payloadFormat\":\"json\",\"topic\":\"t/1\",\"clientID\":\"c1\",\"time\":\"2024-01-01T00:00:00Z\"}]}}}\n",
	},
	"devices.ListSupportedMeasurements": {
		"GET /inventory/managedObjects/7/supportedMeasurements | ct= | accept=application/json | ",
	},
	"devices.ListSupportedSeries": {
		"GET /inventory/managedObjects/7/supportedSeries | ct= | accept=application/json | ",
	},
	"dtm assets.GetByExternalID": {
		"GET /service/dtm/assets/externalIds/x1?withParents=true | ct= | accept=application/json | ",
	},
	"dtm definitions.Compose": {
		"POST /service/dtm/definitions/properties/compose | ct=application/json | accept=application/json | [{\"identifier\":\"p1\",\"context\":\"asset\"},{\"identifier\":\"p2\"}]\n",
	},
	"dtm devices.Assign": {
		"POST /service/dtm/assets/9/devices/42 | ct= | accept=application/json | ",
	},
	"dtm devices.Unassign": {
		"DELETE /service/dtm/assets/9/devices/42 | ct= | accept=application/json | ",
	},
	"dtm linkedseries.DeleteSource": {
		"DELETE /service/dtm/assets/9/linkedSeries/frag/ser/source | ct= | accept= | ",
	},
	"dtm linkedseries.GetSource": {
		"GET /service/dtm/assets/9/linkedSeries/frag/ser/source | ct= | accept=application/json | ",
	},
	"dtm linkedseries.Set": {
		"POST /service/dtm/assets/9/linkedSeries?fetchTypeFromSource=true | ct=application/json | accept=application/json | [{\"fragment\":\"frag\",\"series\":\"ser\",\"label\":\"L\"}]\n",
	},
	"dtm linkedseries.SetLabel": {
		"PUT /service/dtm/assets/9/linkedSeries/frag/ser/label | ct=text/plain | accept=application/json | New label",
	},
	"dtm linkedseries.SetSource": {
		"POST /service/dtm/assets/9/linkedSeries/frag/ser/source?fetchTypeFromSource=true | ct=application/json | accept=application/json | {\"id\":\"42\",\"fragment\":\"f\",\"series\":\"s\",\"type\":\"t\"}\n",
	},
	"dtm subassets.Assign": {
		"POST /service/dtm/assets/9/subAssets/10 | ct= | accept=application/json | ",
	},
	"dtm subassets.Unassign": {
		"DELETE /service/dtm/assets/9/subAssets/10 | ct= | accept=application/json | ",
	},
	"dtm.Apply": {
		"GET /service/dtm/assets/externalIds/a1 | ct= | accept=application/json | ",
		"POST /service/dtm/assets?fetchTypeFromSource=true | ct=application/json | accept=application/json | {\"c8y_ExternalId\":\"a1\",\"name\":\"n\"}\n",
	},
	"dtm.Plan": {
		"GET /service/dtm/assets/externalIds/a1 | ct= | accept=application/json | ",
	},
	"registration.CreateBulk": {
		"POST /devicecontrol/bulkNewDeviceRequests | ct=multipart/form-data; boundary=X | accept=application/json | --X\r\nContent-Disposition: form-data; name=\"file\"; filename=\"devices.csv\"\r\nContent-Type: text/csv\r\n\r\nID\tNAME\ndev1\tn\n\r\n--X--\r\n",
	},
	"registration.CreateCredentials body": {
		"POST /devicecontrol/deviceCredentials | ct=application/vnd.com.nsn.cumulocity.devicecredentials+json | accept=application/json | {\"zeta\":1,\"name\":\"n\",\"b\":[2,1],\"a\":1.50,\"id\":\"dev1\"}\n",
	},
	"registration.CreateCredentials id only": {
		"POST /devicecontrol/deviceCredentials | ct=application/vnd.com.nsn.cumulocity.devicecredentials+json | accept=application/json | {\"id\":\"dev1\"}\n",
	},
	"registration.CreateCredentials typed": {
		"POST /devicecontrol/deviceCredentials | ct=application/vnd.com.nsn.cumulocity.devicecredentials+json | accept=application/json | {\"id\":\"dev1\",\"securityToken\":\"s\"}\n",
	},
	"registration.Register": {
		"POST /devicecontrol/bulkNewDeviceRequests | ct=multipart/form-data; boundary=X | accept=application/json | --X\r\nContent-Disposition: form-data; name=\"file\"\r\n\r\nID\tAUTH_TYPE\tENROLLMENT_OTP\tNAME\tTYPE\tIDTYPE\tcom_cumulocity_model_Agent.active\ndev1\tCERTIFICATES\totp\tDevice 1\tt\tc8y_Serial\ttrue\n\r\n--X--\r\n",
		"GET /identity/externalIds/c8y_Serial/dev1 | ct= | accept=application/json | ",
	},
	"registration.Register defaults": {
		"POST /devicecontrol/bulkNewDeviceRequests | ct=multipart/form-data; boundary=X | accept=application/json | --X\r\nContent-Disposition: form-data; name=\"file\"\r\n\r\nID\tNAME\tIDTYPE\ndev1\tdev1\tc8y_Serial\n\r\n--X--\r\n",
		"GET /identity/externalIds/c8y_Serial/dev1 | ct= | accept=application/json | ",
	},
	"versions.CreateFromFile": {
		"POST /application/applications/7/versions | ct=multipart/form-data; boundary=X | accept=application/json | --X\r\nContent-Disposition: form-data; name=\"applicationBinary\"; filename=\"app.zip\"\r\nContent-Type: application/octet-stream\r\n\r\nPK-not-a-real-zip\r\n--X\r\nContent-Disposition: form-data; name=\"applicationVersion\"\r\nContent-Type: application/json\r\n\r\n{\"version\":\"1.0.0\",\"tags\":[\"latest\",\"stable\"]}\r\n--X--\r\n",
	},
	"versions.CreateFromFile no tags": {
		"POST /application/applications/7/versions | ct=multipart/form-data; boundary=X | accept=application/json | --X\r\nContent-Disposition: form-data; name=\"applicationBinary\"; filename=\"app.zip\"\r\nContent-Type: application/octet-stream\r\n\r\nPK-not-a-real-zip\r\n--X\r\nContent-Disposition: form-data; name=\"applicationVersion\"\r\nContent-Type: application/json\r\n\r\n{\"version\":\"1.0.0\",\"tags\":null}\r\n--X--\r\n",
	},
	"versions.DeleteByTag": {
		"DELETE /application/applications/7/versions?tag=latest | ct= | accept= | ",
	},
	"versions.DeleteByVersion": {
		"DELETE /application/applications/7/versions?version=1.0.0 | ct= | accept= | ",
	},
	"versions.ListByTag": {
		"GET /application/applications/7/versions?tag=latest | ct= | accept=application/vnd.com.nsn.cumulocity.applicationversion+json | ",
	},
	"versions.ListByVersion": {
		"GET /application/applications/7/versions?version=1.0.0 | ct= | accept=application/vnd.com.nsn.cumulocity.applicationversion+json | ",
	},
}
