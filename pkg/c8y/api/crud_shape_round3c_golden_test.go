package api

// round3cGolden are the requests of round3cCases recorded before round 3, part c, of the change one-crud-shape.
var round3cGolden = map[string][]string{
	"applicationplugins.Install": {
		"GET /application/applications/7 | ct= | accept=application/json | ",
		"GET /application/applications?hasVersions=true&pageSize=2000&type=HOSTED | ct= | accept=application/json | ",
		"GET /application/applications?availability=SHARED&hasVersions=true&pageSize=2000 | ct= | accept=application/json | ",
	},
	"applicationplugins.Install none": {
		"GET /application/applications/7 | ct= | accept=application/json | ",
		"PUT /application/applications/7 | ct=application/json | accept=application/json | {\"config\":{\"remotes\":{}},\"id\":\"7\"}\n",
	},
	"applicationplugins.ListPlugins": {
		"GET /application/applications/7 | ct= | accept=application/json | ",
		"GET /application/applications?hasVersions=true&pageSize=2000&type=HOSTED | ct= | accept=application/json | ",
		"GET /application/applications?availability=SHARED&hasVersions=true&pageSize=2000 | ct= | accept=application/json | ",
	},
	"applicationplugins.Replace": {
		"GET /application/applications/7 | ct= | accept=application/json | ",
		"GET /application/applications?hasVersions=true&pageSize=2000&type=HOSTED | ct= | accept=application/json | ",
		"GET /application/applications?availability=SHARED&hasVersions=true&pageSize=2000 | ct= | accept=application/json | ",
	},
	"applicationplugins.Replace none": {
		"GET /application/applications/7 | ct= | accept=application/json | ",
		"PUT /application/applications/7 | ct=application/json | accept=application/json | {\"config\":{\"remotes\":{}},\"id\":\"7\"}\n",
	},
	"certificateauthority.Renew": {
		"POST /certificate-authority/renew | ct= | accept=application/json | ",
	},
	"certificaterevocationlist.Add": {
		"PUT /tenant/trusted-certificates/settings/crl | ct=application/json | accept= | {\"crls\":[{\"name\":\"n\",\"x\":1}]}\n",
	},
	"certificaterevocationlist.Add raw": {
		"PUT /tenant/trusted-certificates/settings/crl | ct=application/json | accept= | {\"zeta\":1,\"name\":\"n\",\"b\":[2,1],\"a\":1.50}\n",
	},
	"certificaterevocationlist.AddFile": {
		"PUT /tenant/trusted-certificates/settings/crl | ct=multipart/form-data; boundary=X | accept= | --X\r\nContent-Disposition: form-data; name=\"file\"; filename=\"crl.pem\"\r\nContent-Type: application/pkix-crl\r\n\r\n-----BEGIN X509 CRL-----\nabc\n-----END X509 CRL-----\n\r\n--X\r\nContent-Disposition: form-data; name=\"object\"\r\n\r\n{\"name\":\"crl.pem\",\"type\":\"application/pkix-crl\"}\r\n--X--\r\n",
	},
	"currenttenant.GetVersion": {
		"GET /tenant/system/options/system/version | ct= | accept=application/json | ",
	},
	"currenttenant.ListApplications": {
		"GET /tenant/currentTenant | ct= | accept=application/json | ",
	},
	"currentuser.SetRequiredAuthType": {
		"PUT /user/currentUser | ct=application/json | accept=application/json | {\"requiredAuthType\":\"NONE\"}\n",
	},
	"devicepermissions.AssignInventoryRole": {
		"POST /user/t2/users/u1/roles/inventory | ct=application/json | accept=application/json | {\"managedObject\":\"7\",\"roles\":[{\"id\":1}]}\n",
	},
	"devicepermissions.AssignInventoryRole raw": {
		"POST /user/t100/users/u1/roles/inventory | ct=application/json | accept=application/json | {\"zeta\":1,\"name\":\"n\",\"b\":[2,1],\"a\":1.50}\n",
	},
	"devicepermissions.DeleteInventoryRoleAssignment": {
		"DELETE /user/t2/users/u1/roles/inventory/5 | ct= | accept= | ",
	},
	"devicepermissions.GetDevicePermissions": {
		"GET /user/devicePermissions/7 | ct= | accept=application/json | ",
	},
	"devicepermissions.GetInventoryRoleAssignment": {
		"GET /user/t2/users/u1/roles/inventory/5 | ct= | accept=application/json | ",
	},
	"devicepermissions.ListAllInventoryRoleAssignments": {
		"GET /user/t100/users/u1/roles/inventory?pageSize=5 | ct= | accept=application/json | ",
	},
	"devicepermissions.ListInventoryRoleAssignments": {
		"GET /user/t2/users/u1/roles/inventory?pageSize=5 | ct= | accept=application/json | ",
	},
	"devicepermissions.UpdateDevicePermissions": {
		"PUT /user/devicePermissions/7 | ct=application/json | accept= | {\"users\":[{\"name\":\"n\",\"x\":1}]}\n",
	},
	"devicepermissions.UpdateDevicePermissions raw": {
		"PUT /user/devicePermissions/7 | ct=application/json | accept= | {\"zeta\":1,\"name\":\"n\",\"b\":[2,1],\"a\":1.50}\n",
	},
	"devicepermissions.UpdateInventoryRoleAssignment": {
		"PUT /user/t100/users/u1/roles/inventory/5 | ct=application/json | accept=application/json | {\"managedObject\":\"7\"}\n",
	},
	"devicepermissions.UpdateInventoryRoleAssignment raw": {
		"PUT /user/t100/users/u1/roles/inventory/5 | ct=application/json | accept=application/json | {\"zeta\":1,\"name\":\"n\",\"b\":[2,1],\"a\":1.50}\n",
	},
	"devicestatistics.ListAllDaily": {
		"GET /tenant/statistics/device/t2/daily/2024-01-02?pageSize=5 | ct= | accept=application/json | ",
	},
	"devicestatistics.ListAllMonthly": {
		"GET /tenant/statistics/device/t100/monthly/2024-01-02?deviceId=7&pageSize=5 | ct= | accept=application/json | ",
	},
	"devicestatistics.ListDaily": {
		"GET /tenant/statistics/device/t2/daily/2024-01-02?deviceId=7&pageSize=5 | ct= | accept=application/json | ",
	},
	"devicestatistics.ListMonthly": {
		"GET /tenant/statistics/device/t100/monthly/2024-01-02 | ct= | accept=application/json | ",
	},
	"logintokens.CreateWithCertificate": {
		"POST /tenant/oauth/certificate?tenant_id=t2 | ct=application/x-pem-file | accept=application/json | -----BEGIN CERTIFICATE-----\nabc\n-----END CERTIFICATE-----\n",
	},
	"logintokens.CreateWithCertificate no tfa": {
		"POST /tenant/oauth/certificate?tenant_id=t2 | ct=application/x-pem-file | accept=application/json | pem",
	},
	"plugins.Activate": {
		"PUT /application/applications/7 | ct=application/json | accept=application/json | {\"activeVersionId\":\"b9\"}\n",
	},
	"restrictedroles.Add": {
		"POST /tenant/tenants/t2/applications/restricted-roles/ROLE_A | ct= | accept=application/json | ",
	},
	"restrictedroles.List": {
		"GET /tenant/tenants/t2/applications/restricted-roles | ct= | accept=application/json | ",
	},
	"restrictedroles.Remove": {
		"DELETE /tenant/tenants/t100/applications/restricted-roles/ROLE_A | ct= | accept=application/json | ",
	},
	"restrictedroles.Replace": {
		"PUT /tenant/tenants/t2/applications/restricted-roles | ct=application/json | accept=application/json | [\"ROLE_A\",\"ROLE_B\"]\n",
	},
	"restrictedroles.Replace nil": {
		"PUT /tenant/tenants/t100/applications/restricted-roles | ct=application/json | accept=application/json | []\n",
	},
	"smartresttemplates.BindExternalID": {
		"POST /inventory/templates/globalId/7/externalId | ct=application/vnd.com.nsn.cumulocity.externalid+json | accept=application/json | {\"externalId\":\"xid-1\",\"type\":\"c8y_SmartRestDeviceIdentifier\"}\n",
	},
	"tenantoptions.ListByCategory": {
		"GET /tenant/options/access?pageSize=5 | ct= | accept=application/json | ",
	},
	"tenantoptions.UpdateByCategory": {
		"PUT /tenant/options/access | ct=application/json | accept=application/json | {\"a\":\"1\",\"b\":\"2\"}\n",
	},
	"tenantoptions.UpdateEditableFlag": {
		"PUT /tenant/options/access/k/editable | ct=application/json | accept=application/json | {\"editable\":true}\n",
	},
	"tenantoptions.UpdateEditableFlag false": {
		"PUT /tenant/options/access/k/editable | ct=application/json | accept=application/json | {\"editable\":false}\n",
	},
	"tenants.GetTFA": {
		"GET /tenant/tenants/t2/tfa | ct= | accept=application/json | ",
	},
	"tenants.GetTFA current": {
		"GET /tenant/tenants/t100/tfa | ct= | accept=application/json | ",
	},
	"tenants.UnsubscribeApplication": {
		"DELETE /tenant/tenants/t2/applications/7 | ct= | accept= | ",
	},
	"tenants.UpdateTFA map": {
		"PUT /tenant/tenants/t2/tfa | ct=application/json | accept=application/json | {\"strategy\":\"TOTP\"}\n",
	},
	"tenants.UpdateTFA raw": {
		"PUT /tenant/tenants/t2/tfa | ct=application/json | accept=application/json | {\"zeta\":1,\"name\":\"n\",\"b\":[2,1],\"a\":1.50}\n",
	},
	"totp.GenerateSecret": {
		"POST /user/currentUser/totpSecret | ct= | accept=application/json | ",
	},
	"totp.GetActivity": {
		"GET /user/currentUser/totpSecret/activity | ct= | accept=application/json | ",
	},
	"totp.SetActivity false": {
		"POST /user/currentUser/totpSecret/activity | ct=application/json | accept=application/json | {\"isActive\":false}\n",
	},
	"totp.SetActivity true": {
		"POST /user/currentUser/totpSecret/activity | ct=application/json | accept=application/json | {\"isActive\":true}\n",
	},
	"totp.VerifyCode": {
		"POST /user/currentUser/totpSecret/verify | ct=application/json | accept=application/json | {\"code\":\"123456\"}\n",
	},
	"trustedcertificates.Confirm": {
		"POST /tenant/tenants/t2/trusted-certificates-pop/ab12/confirmed | ct= | accept=application/json | ",
	},
	"trustedcertificates.CreateBulk": {
		"POST /tenant/tenants/t2/trusted-certificates/bulk | ct=application/json | accept=application/json | {\"certificates\":[{\"name\":\"n\",\"x\":1}]}\n",
	},
	"trustedcertificates.CreateBulk raw": {
		"POST /tenant/tenants/t100/trusted-certificates/bulk | ct=application/json | accept=application/json | {\"zeta\":1,\"name\":\"n\",\"b\":[2,1],\"a\":1.50}\n",
	},
	"trustedcertificates.CreateMultiple": {
		"POST /tenant/tenants/t2/trusted-certificates | ct=application/json | accept=application/json | {\"certificates\":[{\"name\":\"n\",\"x\":1}]}\n",
	},
	"trustedcertificates.CreateMultiple raw": {
		"POST /tenant/tenants/t100/trusted-certificates?addToTrustStore=false | ct=application/json | accept=application/json | {\"zeta\":1,\"name\":\"n\",\"b\":[2,1],\"a\":1.50}\n",
	},
	"trustedcertificates.CreateVerificationCode": {
		"POST /tenant/tenants/t100/trusted-certificates-pop/ab12/verification-code | ct= | accept=application/json | ",
	},
	"trustedcertificates.Proof": {
		"POST /tenant/tenants/t2/trusted-certificates-pop/ab12/pop | ct=application/json | accept=application/json | {\"proofOfPossessionSignedVerificationCode\":\"c0de\"}\n",
	},
	"trustedcertificates.ProofEndToEnd": {
		"POST /tenant/tenants/t100/trusted-certificates-pop/ab12/pop | ct=application/json | accept=application/json | {\"proofOfPossessionSignedVerificationCode\":\"c0de\"}\n",
	},
	"usagestatistics.ListTenantSummaries": {
		"GET /tenant/statistics/allTenantsSummary?dateFrom=2024-01-02T03%3A04%3A05Z&dateTo=2024-01-04T03%3A04%3A05Z | ct= | accept= | ",
	},
	"usagestatistics.ListTenantSummaries empty": {
		"GET /tenant/statistics/allTenantsSummary | ct= | accept= | ",
	},
	"usergroups.users.AssignUser": {
		"POST /user/t2/groups/7/users | ct=application/vnd.com.nsn.cumulocity.userreference+json | accept=application/json | {\"user\":{\"self\":\"http://x/user/t2/users/u1\"}}\n",
	},
	"usergroups.users.AssignUser raw": {
		"POST /user/t100/groups/7/users | ct=application/vnd.com.nsn.cumulocity.userreference+json | accept=application/json | {\"zeta\":1,\"name\":\"n\",\"b\":[2,1],\"a\":1.50}\n",
	},
	"userroles.usergroups.AssignRole": {
		"POST /user/t2/groups/7/roles | ct=application/json | accept=application/json | {\"role\":{\"self\":\"http://x/user/roles/ROLE_A\"}}\n",
	},
	"userroles.usergroups.AssignRole raw": {
		"POST /user/t100/groups/7/roles | ct=application/json | accept=application/json | {\"zeta\":1,\"name\":\"n\",\"b\":[2,1],\"a\":1.50}\n",
	},
	"userroles.users.AssignRole": {
		"POST /user/t2/users/u1/roles | ct=application/json | accept=application/json | {\"role\":{\"self\":\"http://x/user/roles/ROLE_A\"}}\n",
	},
	"userroles.users.AssignRole raw": {
		"POST /user/t100/users/u1/roles | ct=application/json | accept=application/json | {\"zeta\":1,\"name\":\"n\",\"b\":[2,1],\"a\":1.50}\n",
	},
	"users.GetTFA": {
		"GET /user/t2/users/u1/tfa | ct= | accept=application/json | ",
	},
	"users.GetTFA current tenant": {
		"GET /user/t100/users/u1/tfa | ct= | accept=application/json | ",
	},
	"users.ListAllGroupsWithUser": {
		"GET /user/t100/users/u1/groups?pageSize=5 | ct= | accept=application/json | ",
	},
	"users.ListGroupsWithUser": {
		"GET /user/t2/users/u1/groups?pageSize=5 | ct= | accept=application/json | ",
	},
	"users.Logout": {
		"POST /user/logout | ct= | accept= | ",
	},
	"users.LogoutAllUsers": {
		"POST /user/logout/t2/allUsers | ct= | accept= | ",
	},
	"users.RevokeTOTPSecret": {
		"DELETE /user/t2/users/u1/totpSecret/revoke | ct= | accept= | ",
	},
}
