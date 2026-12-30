# CHANGELOG

## Unreleased

v2 is a new module, `github.com/reubenmiller/go-c8y/v2`. Entries marked **Breaking** change behavior or remove API compared with earlier v2 pre-releases; each one says what to use instead.

### The result of a microservice deployment has the new version

* **Fixed:** `Microservices.Deploy` with a zip file returned the microservice from before the upload, so `manifest.version` and `activeVersionId` were those of the previous version. It is read again after the upload now. When that fails, a warning is logged and the result is the microservice from before the upload, as the deployment itself succeeded (#365).

### Change the manifest of a microservice when it is deployed

* **New:** `microservices.DeployOptions.ManifestPatch` changes the manifest (`cumulocity.json`) of the zip file for one deployment, e.g. other CPU and memory limits for each environment. It is a JSON merge patch (RFC 7396). A copy of the zip file with the new manifest is uploaded; the original file stays as it is, and the docker image is not packed again. The platform uses the new values also for the same version, and replaces the running instances. It does not accept another `isolation` for an existing microservice (422).
* **New:** `microservices.ReadManifest` and `microservices.PatchManifest`, and `microservices.ErrInvalidManifest` for a manifest which is missing or invalid.
* Fake server: the upload of a microservice sets its `manifest`, `roles` and `requiredRoles` from the `cumulocity.json` of the zip file.

### Create or update: identities, certificates, subscriptions, tenants and group members

* **New:** `Identity.Upsert(ctx, id, opt)` binds an external id to a managed object unless it is bound to it already. It never moves one: an external id of another managed object is a conflict (`api.ErrConflict`) which names both.
* **New:** `TrustedCertificates.Upsert` finds a certificate by the fingerprint of `certInPemFormat`, and only updates the name, status and autoRegistrationEnabled. `trustedcertificates.Fingerprint` computes the fingerprint.
* **New:** `TrustedCertificates.CertificateAuthority.Upsert` creates the certificate authority of the tenant, or changes its status and autoRegistrationEnabled.
* **New:** `Tenants.Upsert(ctx, domain, opt)` updates the tenant with the domain or creates it. The domain, id, administrator and password are only sent with a new tenant.
* **New:** `Notification2.Upsert` creates a subscription unless there is one with the name, context and source. The platform cannot update one, so one with other values is `notification2.ErrSubscriptionDiffers`, and `UpsertOptions.Replace` deletes and creates it again. Its consumers get nothing more and are not told.
* **New:** `UserGroups.Users.Upsert(ctx, group, user, opt)` adds a user to a group, and returns `op.StatusSkipped` for a member.

### Create or update other resources

* **New:** `Upsert` of users, user groups, tenant options, retention rules, applications, remote access configurations and device profiles. A missing resource is created, one with other values is updated with the given values, and nothing is sent when it has them already (`op.StatusSkipped`). `KeepExisting` only creates a missing one. A key which is empty, has a `*` or matches more than one resource is an error, and nothing is sent after a lookup which failed. A remote access configuration with a password or private key is only updated when the password or key is given again, because the platform does not accept the update without it.
* **Fixed:** `Firmware.Patches.Upsert` removed the url of an existing patch when no `URL` and no `File` was given, and the dependency when none was given. Both stay now, and a patch which has the values already is not written (`op.StatusSkipped`).
* **New:** `firmwarepatches.CreatePatchOptions.Dependency` and `types.RemoteAccessCredentialsTypePassword` (`PASS_ONLY`).
* **New:** `password`, `sendPasswordResetEmail` and `shouldResetPassword` of a user are only sent with the create of `Users.Upsert`.
* **New:** `Applications.Upsert` only uses an application of the current tenant (or `UpsertOptions.Owner`).
* **Fixed:** the `Upsert` of a new device group, agent or smart group with a nil map as `Body` panicked.

### Small fixes

* **Fixed:** `UserGroups.Upsert` removed all applications of a group when it changed another value. The platform removes them when an update does not send them, so they are now sent with it. Given applications are compared by their ids, so a second call with the same ones sends nothing.
* **New:** `usergroups.ApplicationReferences` returns the applications of a group in the form of a request. `UserGroups.Update` still sends the body as it is: add them to keep them.
* Fake server: a user group has `applications`, with the complete applications. An update without them removes all, one without a `type` is a 500, and an unknown one is a 422 which has changed the list already, as on the platform.
* **Fixed:** `Configuration.Update` with a `File` returned success when the uploaded binary could not be linked to the configuration. It now returns the error of the link, with the updated configuration as `Data`, as `Create` and `Upsert` do.
* **Fixed:** a name or version with a single quote (`it's`) was refused by the platform with a 422 in every lookup, list filter, `GetOrCreate` and `Upsert`. `InventoryQuery.AddFilterOp` and `AddFilterEqStr` now write the quote twice, as the platform wants it. Do not escape the value yourself.
* **New:** `model.EscapeFilterValue` does the same for a query which you write yourself.
* **Fixed:** a name or version with a single quote (`it's`) was refused by the platform with a 422 in every lookup, list filter, `GetOrCreate` and `Upsert`. `InventoryQuery.AddFilterOp` and `AddFilterEqStr` now write the quote twice, as the platform wants it. Do not escape the value yourself.
* **New:** `model.EscapeFilterValue` does the same for a query which you write yourself.
* Godoc: assigning a role to a user twice is a 201 of the platform and not a 409.
* Fake server: a duplicate external id is a 409, and the supported series and measurements of an object are those of its stored measurements.
* Fake server: an unknown sub-path of an object (e.g. `DELETE .../users/{id}/totpSecret/revoke`) no longer changes or deletes the object itself.
* Fake server: inventory queries and `$orderby` work with whole numbers (before: they matched nothing).

### Dry run of a method with several requests

* **Behavior:** the dry run of a method which uploads a file and then writes an item reports every request. The url of the binary is the one of the platform with the placeholder id `{binaryId}` (before: `{host}/inventory/binaries/{id}`, and an empty url for software and firmware versions and patches). The link of the binary is reported with the id `{id}` for a new item (before: not reported).
* **Behavior:** the dry run of `Microservices.Deploy` and `Applications.DeployHosted` also reports the upload, the subscription and the activation. The result is still the one of the lookup or of the create.
* **Fixed:** the dry run of `Applications.DeployHosted` for an existing application returned a value without data.

### Create or update a managed object

* **New:** `ManagedObjects.Upsert` and the `Upsert` of `Devices`, `Agents`, `DeviceGroups` and `SmartGroups` update the object which a reference names, or create it. An external id is bound in the same request as the create. An object which already has the wanted values is not updated (`op.StatusSkipped`). `KeepExisting` only creates a missing object, and `CreateFragments` are not sent with an update. An id or a query only updates, as a created object would not match it.
* **New:** the `Upsert` of software items, firmware items and configurations follows the same rules, and takes an `ext:<type>:<external id>`. A new item gets the type of its kind, and needs a name. With a `File` an existing item is always updated, and nothing is uploaded with `KeepExisting` or when the upsert fails.
* **Breaking:** these three `Upsert` methods take `UpsertOptions`: write `softwareitems.UpsertOptions{CreateOptions: opt}` for `opt` (also `firmwareitems` and `configuration`).
* **Breaking (behavior):** their `Upsert` with an id or a `query:` which matches nothing is a not found error. Before, a query which matched nothing created an item, and each run could create one more. Use `GetOrCreate` first, or a name.
* **Breaking (behavior):** their `Upsert` compares a fragment as a whole, as an update replaces it: an item whose fragment has more keys than the given one is updated (before: skipped). A configuration upsert no longer sends `type`, or an empty `name` or `configurationType`, with an update.

### References by external id, id and query

* **New:** agents, device groups, smart groups, device profiles, software, firmware and configuration items take an `ext:<type>:<external id>` reference (`Get`, `Update`, `Delete`, `ResolveID`). The object is read to check its kind, which is one more request. Their `GetOrCreate` (and, for device profiles and versions, `Upsert`) refuse `ext:`, because the created object would not get the external id. `Agents.GetOrCreate` works as before.
* **New:** `managedobjects.ByDeviceExternalID` and `ByDeviceQuery` (`deviceext:`, `devicequery:`) only match a device, as `ByDeviceName` does.
* **New:** `api.ErrWrongKind` and `api.WrongKindError`: the external id belongs to an object of another kind. It is not a not found error.
* **New:** `id:<id>` for software and firmware items and for remote access configurations.
* **Breaking (behavior):** `Devices.ResolveID` with `ext:` or `query:` only finds a device. Use `ManagedObjects.ResolveID` for any object.
* **Breaking (behavior):** a `query:` reference which matches more than one object is always an error. Before, `NameLookupFirstMatch` took the first match, also for a delete. The mode still holds for names.
* **Fixed:** `id:`, `ext:<type>:` and the `query:` of a software item without a value are an error. Before, `id:` was resolved to an empty id, so a filter such as `Source` was left out of the request. A lookup which returns an object without an id is an error too, and so is an empty reference of a user group, a trusted certificate or a remote access configuration.

### Small differences to go-c8y-cli v2.60.0

* **Fixed:** a reference without a value, such as `name:` or `query:`, is an error. Before, the lookup had no name filter and took the first object, e.g. an operation for `name:` went to the first device. `source.ParseRef` keeps a value of only white space, so a `deviceId` of `devicename: ` in a body looks for that name.
* **Fixed:** an upload with a `FilePath` of only white space, such as `" "`, panicked in the HTTP client. It now fails with the error of the file.
* **New:** `ListOptions.OrderBy` of the software and firmware items.
* **New:** `api.IsResolutionContext` reports whether a request is the lookup of a reference. A request hook (`WithRequestHook`) can use it to change only the request of the call.
* **Fixed:** `Applications.Versions.Create` sends the name of the file as the file name of the upload. Before, it sent `UploadFileOptions.FilePath`, so the local path left the machine.
* **Fixed:** the lists of software, firmware, their versions and firmware patches send `WithTotalElements` and `WithTotalPages`. Before, both options were ignored.
* **Fixed:** `ManagedObjects.CreateWithBinary` no longer panics when `SetURLField` is set and `Body` is nil.
* **New:** `tenantoptions.UpdateEditableFlagOptions.Body` and `firmwarepatches.CreateOptions.Dependency` send a value with the JSON type it has.
* **New:** the result of `Get` and `Assign` of `ChildAdditions`, `ChildAssets` and `ChildDevices` keeps the whole managed object reference. `Data` is still the child, `RawBody` returns the reference with its `self` link.
* **New:** `applicationplugins.ListPluginsOptions.Tenant` lists the plugins of the current tenant with the tenant filter, as go-c8y-cli v2.60.0 did.
* **Behavior:** `Applications.Versions.Update` sends `Accept: application/vnd.com.nsn.cumulocity.applicationVersion+json` (before: `application/json`).

### Names with a ":", the owner of a microservice and linked binaries

Found by the production readiness check of go-c8y-cli v3 against go-c8y-cli v2.60.0.

* **Breaking (behavior):** a name is taken literally. Everything after `name:` is the name, also when it holds a `:` or starts with `name:` or `id:`. Before, software, firmware, configuration and application references split the name, so `name:fwa:2` could select (and delete) the object `fwa`.
* **Breaking (behavior):** a type is no longer part of a `name:` reference. `softwareitems.ByName`, `configuration.ByName` and `Applications.ByName` return `nameType:<type>:<name>` when a type is given. Build such a reference with these functions. A hand-written `name:cockpit:HOSTED` now looks for the name `cockpit:HOSTED`.
* **Breaking (behavior):** a name of an application, a microservice or a UI plugin (and the context path of the last two) must match exactly, as in go-c8y-cli v2.60.0. Before, the match ignored the case and took `*` and `?` as wildcards, so `name:Shop` or `name:sho*` could select (and delete) the application `shop`. For a pattern, use `ListAll` with `pagination.FindWildcard`. The same holds for the name of a remote access configuration in `RemoteAccess.Configurations.ResolveID` (`Detect` is unchanged) and of a plugin in `UIApplicationPlugins`, which ignored the case.
* **Breaking (behavior):** `UIPlugins.ResolveID` (and each method which takes a `name:` reference) looks in the plugins of the current tenant first, then in the shared plugins of other tenants. Before, a plugin of another tenant with the same name could be selected.
* **Behavior:** the `ByVersion*` functions of software versions, firmware versions and firmware patches write a `:` of a value as `%3A` and a `%` as `%25`, so a version such as `1:2.0` and a name such as `sw:2` work. A version reference with a part too many is an error. `ByExternalID` escapes the external id type the same way.
* **Breaking (behavior):** `Microservices.Deploy` only updates a microservice of the current tenant. Before, a microservice of another tenant with the same name got the upload. New: `DeployOptions.Owner` (default the tenant of the client).
* **Fixed:** `Create` and `Upsert` of software versions, firmware versions and firmware patches link the uploaded binary to the item as a child addition. A delete with `ForceCascade` now removes the binary.
* **Breaking (behavior):** a failed link of an uploaded binary fails the call (before: ignored). The result keeps the data of the written item. This holds for configuration and firmware items too. New: `CreateWithBinaryOptions.ReportChildAdditionError`.
* **Fixed:** an `Upsert` of a configuration or firmware item no longer writes a `_childAdditionError` fragment to the item, and it uploads a `File` which has only a `Reader` (before: ignored).
* Fake server: a delete with `forceCascade=true` removes linked binaries.

### MQTT (add-mqtt-and-smartrest, SDK-B)

Everything is new. No existing API, default or behavior changes. The second part of the change `openspec/changes/archive/2026-12-23-add-mqtt-and-smartrest`.

* **New:** package `pkg/c8y/mqtt`: `Connect` to Core MQTT or the MQTT Service, `Publish`, `Subscribe` (a `stream.Stream`), `Close`. It reconnects after a lost connection, but not after the platform closed it on purpose. It uses the TLS, proxy and dial settings of the client, and a password or a device certificate.
* **New:** `stream.Config.Err`, why a stream could not start. `Err` returns it at once, and `Items` and `Documents` yield it once.
* **Fixed (after the first pre-releases):** on Linux, a connection reset which met a write first (a ping or a publish) ended the connection for good with "the platform closed the connection". It is restored now, like after every other network failure.
* **Fixed (after the first pre-releases):** a `Subscribe` which was canceled before its request was sent could leave the topic subscribed at the broker, which then sent the operations of the device to nobody.
* **Dependencies:** `github.com/eclipse/paho.mqtt.golang` v1.5.2 (MQTT 3.1.1, Core MQTT) and `github.com/eclipse/paho.golang` v0.24.0 (MQTT 5, MQTT Service). Only programs which import `pkg/c8y/mqtt` compile them.
* Fake server: an MQTT broker for both endpoints with SmartREST (`MQTTCoreURL`, `MQTTServiceURL`, `FakeServer.MQTT`, `/_fake/mqtt/...`). `c8y-fakeserver` prints `MQTT_CORE_URL=` and `MQTT_SERVICE_URL=` and has the flags `--mqtt-core-addr`, `--mqtt-service-addr`, `--tenant` and `--domain`.

### SmartREST (add-mqtt-and-smartrest, SDK-A)

Everything is new. No existing API, default or behavior changes, and the module has no new dependency. It is the first part of the change `openspec/changes/archive/2026-12-23-add-mqtt-and-smartrest`; the MQTT connection (`pkg/c8y/mqtt`) follows.

* **New:** package `pkg/c8y/smartrest`: SmartREST rows (`Record`, `Row`, `Encode`, `Parse`), the two quoting rules (normal CSV from a device, `\"` from the platform), `Message`, `Topic`, 13 functions for common messages, `Record.Check` and `Record.MarshalJSON`, and a catalog of the static templates (`Templates`, `LookupTemplate`). It does not use the network.
* **New:** package `pkg/c8y/mqttmsg`: `Message`, the MQTT message which `smartrest.Message` returns and the MQTT connection will publish.

### A given token is used first; notifications and list pages are not lost

* **Behavior:** a client with `Auth.Token` and a username and password (or a certificate) sends the token. Before, it signed in with the password first and never sent the token. It signs in when the token has expired (its `exp` claim), when a request with it gets a 401, or when the realtime client reconnects after a lost connection. A `POST` or `PATCH` which got the 401 is not sent again, and the next request signs in. `SetToken` now applies to the next request, also on a client with a password.
* **New:** `AuthOptions.DisableAutoLogin`. The client then never signs in by itself: no token request before a request and none after a 401. `Login` still works.
* **Behavior:** a client with only a token no longer sends a request again after "Token is terminated", as it has nothing to renew the token with.
* **Behavior:** a list whose body is not valid JSON fails with `core.ErrInvalidResponse`. Before, a page which was cut off on a connection without a `Content-Length` read as a shorter, complete list. An answer without a body on purpose (a write with `WithNoAccept`, a 204, a `Content-Length` of 0) is not an error.
* Fix: `NewCachedTransport` does not cache a response which was cut off, and no longer hides the error of the connection. Before, the half response was served as a whole one until the cache expired.
* Fix (notification2): `SendMessageAck` writes the acknowledgement before it returns, so `Close` cannot drop it. It returns the new `ErrNotConnected` while there is no connection (before: nil, and the acknowledgement was lost).
* Fix (notification2): a payload over 64 KB arrived empty. A payload of several lines arrives whole (before: the first line).
* Fix (notification2): data races between a reconnect, the pings and the acknowledgements. A `Close` during a connect closes the new connection too.
* Behavior (notification2): the log records "websocket error" and "Error whilst closing connection before connecting" are at Debug level (before: Info).
* Dependencies: toolchain go1.27.5 and `golang.org/x/net` v0.64.0. CI runs govulncheck.
* Fake server: `createdFrom`, `createdTo`, `lastUpdatedFrom` and `lastUpdatedTo` filter the lists (before: ignored).

### Docs before v2.0.0 (round 11)

PR 11b of the change `openspec/changes/versions-without-patches-and-docs` (round 11). Docs, doc comments and tests only: no exported API, default or behavior changes, so there is no migration table. The platform facts come from the round 11 live probe (go-c8y PR 336, run [50333381792](https://github.com/reubenmiller/go-c8y/actions/runs/50333381792)) and the live check L1 of round 10 (run [50282116952](https://github.com/reubenmiller/go-c8y/actions/runs/50282116952)); the PR body lists each statement with its source.

* Docs: `MeasurementSeries.GetValuesForSeriesByName` takes the series name only (`Series.Name`, for example `"T"`), not the `fragment.series` form, and the first series of that name wins; the godoc says how to read another one (`GetSeries`, then `GetValuesForSeries`). The `fragment.series` form comes after v2.0.0.
* Docs: the README import table lists `api/core`, `api/authentication` and `pkg/microservice`. The README realtime section and the `api/notification2` package doc name `microservice.SubscribeNotifications` for a long-running consumer and say how a service with one tenant gets its tenant (`C8Y_TENANT`, `GetServiceUser("")`).
* Docs: the README and the `SubscribeNotifications` godoc no longer say that a deleted subscription is rejected. It leaves the stream open and quiet (live check L1). `Message.Payload`, `StreamData.Data` and the `api/notification2` package doc say that the payload of an alarm UPDATE has no `source.name`.
* Docs: the `Upsert` godoc of `firmwareversions`, `softwareversions` and `firmwarepatches` says that a `File` is always uploaded as a new binary and when the old binary is deleted (as 11a implements it). The `Delete` godoc of these three services and of `firmwareitems` and `softwareitems` says that the uploaded binary is a separate managed object which a delete leaves, also with `ForceCascade`, and that `client.Binaries.Delete` removes it.
* Docs: a `Download` example in the `binaries` package doc; `Meta.HasNextPage` is true on the last page; `realtime.Client.SetOnStateChange` replaces the earlier function; docs/GROUP_TREES.md has a recipe for the alarms and operations of a group tree (operations have no group filter on the platform); the alarms and operations `List` and `ListAll` say that a missing `Source` or `DeviceID` gives an empty list.
* Tests: `pkg/c8y/api/docs_before_v2_test.go` reads the docs; `test/c8y_api_test/docs_round11_offline_test.go` runs the series rule, the single-tenant service user, an `Upsert` with the same file, the full last page and the missing ids against the fake server; `internal/pkg/exampletests` builds and runs the new recipe.

### Firmware and software versions leave out patches

Round 11, PR 11a of the change `openspec/changes/versions-without-patches-and-docs`. Source: the live probe of go-c8y PR #336 (run [50333381792](https://github.com/reubenmiller/go-c8y/actions/runs/50333381792), 2026-12-18). A firmware patch is a `c8y_FirmwareBinary` with the same `c8y_Firmware` fragment as a version plus `c8y_Patch: {dependency}`; `c8y_Patch` is the only marker. The platform also accepts a software version with `c8y_Patch`, which no SDK call creates.

* **Breaking (behavior):** `firmwareversions` and `softwareversions` leave out patches (managed objects with `c8y_Patch`). `List` and `ListAll` add `not(has(c8y_Patch))` right after the type term of their query, and so does the lookup of `ByVersion` and `ByVersionAndName`, which `Get`, `Update`, `Delete`, `ResolveID`, `GetOrCreate`, `Upsert` and `DeleteAndCreate` use. Before, a firmware patch was listed as a version, and a version reference with the number of a patch returned, updated or deleted the patch; `GetOrCreate` found the patch and created nothing.
* **Breaking (behavior):** `Upsert` of `firmwareversions`, `softwareversions` and `firmwarepatches` deletes the old binary for any `File`, also a `File.Reader` (before: only a `File.FilePath` or a `URL`). It deletes it after the update succeeded, not before the upload, and only when the url changed (before: also when the new url was the item's own hosted binary, which was deleted and then written). A failed upload or update keeps the old binary and the old url. go-c8y-cli passes a path and does not call `Upsert`, so nothing changes for it.
* **Behavior:** the not found error of a version or patch lookup (`ByVersion`, `ByVersionAndName`, `ByVersionAndDependency`) is a `core.NameNotFoundError`: `core.NameNotFound(err)` returns the resource (`firmware version`, `software version`, `firmware patch`) and the version. The message and the 404 status are unchanged, and it still unwraps to the 404 `*core.Error`. go-c8y-cli reports it as an unresolved name, as v2.59.0 did.
* Docs: a delete of a version, a patch or an item leaves the uploaded binary, which is a separate managed object linked only by the `url` (the godoc of `Delete` says so in PR 11b). The godoc of both version packages, `ListOptions`, `List`, `ListAll`, `ByVersion`, `ByVersionAndName` and `GetOrCreate` says that patches are left out and that `Query` is added to the filter as it is.
* Fake server: no change. The facts of the probe are tested (`Test_Repository_FakeServer_StoresPatchesAsThePlatformDoes`) and listed in docs/maintainers/FAKESERVER_COVERAGE.md.
* Tests: the exact `query` of every list form and lookup (`patchfilter_test.go` of the three packages); the probe tree on the fake server (`seedPatchTree`) with the lists, `ListAll` with page size 1, `Get`, `Update`, `Delete`, `GetOrCreate` and `Upsert` by the number of a patch, the patch service, the software patch and the `Upsert` binary cases (`Test_Repository_*`); and `TestLive_RepositoryVersionsWithoutPatches`, which deletes its binaries with `Binaries.Delete`.
* No exported API changes; `TestCompiledFunctionBudget` does not rise.

| Before | After |
|---|---|
| `Versions.List(F)` returned versions and patches | Versions only; read patches with `Firmware.Patches.List` |
| `Versions.Get(ByVersion("1.0.1", F))` returned the patch 1.0.1 | Not found when only a patch has that number |
| `Versions.GetOrCreate(ByVersion("1.0.1", F), ...)` returned the patch, `Meta["found"]` true | Creates the version 1.0.1 |
| `Versions.Delete(ByVersion("1.0.1", F))` deleted the patch | Not found; the patch stays |
| A version and a patch with one number: a strict lookup failed as ambiguous | The version |
| `Software.Versions.List(S)` listed a software version with `c8y_Patch` | It leaves it out |
| To list both | `ManagedObjects.List` with `$filter=(type eq 'c8y_FirmwareBinary') and bygroupid(<id>)` |
| `Upsert` with a `File.Reader` left the old binary | It deletes the old binary, as with a `File.FilePath` |
| `Upsert` deleted the old binary before the upload | It deletes it after the update succeeded, and only when the url changed |

### After the live check: Notification 2.0 group delivery, deleted subscriptions, expired tokens, DescriptionSource

Part 10e of the change `openspec/changes/docs-before-v2` (round 10), after the live check L1 (run [50282116952](https://github.com/reubenmiller/go-c8y/actions/runs/50282116952), 2026-12-18; the probe PR is closed unmerged). The numbers are in docs/maintainers/FAKESERVER_COVERAGE.md.

* **New:** `notification2.DescriptionSource(description) (api, sourceID string, ok bool)` in `pkg/c8y/notification2`, re-exported in `pkg/c8y/api/notification2`. The platform writes the second header line as `/<tenant>/<api>/<sourceId>`; any other text gives `ok` false.
* Docs: `StreamData.Description`, `Message.Description` and the payload of a `DELETE` (a Java object string, not JSON); the package doc of `api/notification2` and docs/OBSERVABILITY.md: what a `mo` subscription on a group delivers per API (only `alarmsWithChildren` and `eventsWithChildren` reach the subgroups and devices below the group), a recipe, what a deleted subscription does (the socket stays open and silent), expired tokens and the `typeFilter` forms.
* **Breaking (behavior):** `Notification2.RenewToken` (and so the token renewal of every connect and reconnect of `CreateClient` and `SubscribeStream`) creates a new token when the old one expires within 5 seconds. Before, it reused a token until 5 seconds after its `exp`. The platform refuses a token from its `exp` on (live check L1, fact 4), and a refused upgrade ends the client with `ErrSubscriptionRejected`, so a reconnect in those 5 seconds ended the stream. `TokenClaim.HasExpired` reports true from 5 seconds before `exp` on, the same rule.
* **Behavior (fake server):** an expired token is refused with no clock skew (it was 5 seconds), with the message of the platform (`... (public key SHA256 signature: <hex>): JWT expired at ..., Allowed clock skew: 0 milliseconds.`); `typeFilter` takes `or` lists of bare, single-quoted and double-quoted types, and refuses `and` with 422 and the platform's error (`reliable-notification/Invalid Data`, `Invalid typeFilter expression: Unsupported operator: and : Unsupported operator: and`). A deleted subscription keeps its consumers open and silent (as before; now pinned by a test), the token request of its name answers 200 and the old token still upgrades.

| Before | After |
|---|---|
| `RenewToken` reused a token until 5 seconds after its `exp`; `HasExpired` was false until then | `RenewToken` renews a token which expires within 5 seconds; `HasExpired` is true from 5 seconds before `exp` |
| The fake refused a token 5 seconds after its `exp` | The fake refuses it from `exp` on with the platform's message (the platform allows no skew) |
| The fake refused a `typeFilter` with `and` with its own message | 422 with the platform's error type and message |
| `typeFilter` `c8y_A or c8y_B` and `"c8y_A" or "c8y_B"` answered 422 in the fake | Accepted, as on the platform |
| `Description` was documented as "treat it as text" | `/<tenant>/<api>/<sourceId>`, read with `DescriptionSource` |

### Fix: ListAll with filters pages by the _id keyset

Round 10 fix-up F2. A v3 regression of go-c8y-cli against `v2.59.0`: `c8y devices list --name x --includeAll` failed with exit 101 (`pagination strategy "id" cannot be combined with plain filter parameters`), because `managedobjects.ResolveListStrategy` counted the device query `q` and the folded `Type`, `FragmentType` and `Owner` as plain filters. The keyset already wraps the query, so with a non-empty query they no longer count.

| Before | After |
|---|---|
| `Devices.ListAll` with a `Query` and `Strategy: StrategyIDKeyset` fails with `cannot be combined with plain filter parameters` | It pages by `_id` inside `q`: `$filter=(_id gt '<last id>' and (<query>)) $orderby=_id asc` |
| `Devices.ListAll` with a `Query` and the strategy `auto` pages by offset | It pages by `_id` (the same items, in id order) |
| `Agents.ListAll`, `DeviceGroups.ListAll`, `SmartGroups.ListAll` and `DeviceProfiles.ListAll` with a `Type` or `FragmentType`: offset with `auto`, an error with `id` | The `_id` keyset, with the type folded into the query |
| `Text`, `OnlyRoots`, child references and `IDs`, and a query without a query to fold into | Unchanged: offset with `auto`, an error with `id` |

Single-page `List` calls and the offset strategy send the same requests. Tests: `TestListAll_QueryPagesByKeyset`, `TestListAll_TypeAndFragmentTypeStayInTheKeysetQuery`, `TestListAll_TypeKeepsTheKeyset`, `TestResolveListStrategy`.

### Docs before v2.0.0: install, dry run, get-or-create, series, Notification 2.0, group trees

Part 10d of the change `openspec/changes/docs-before-v2` (round 10). Docs and examples, with one log level change. Sources of the platform statements: the live probe of PR 324 and docs/c8y-oas.yml; what a Notification 2.0 subscription on a group delivers, what a deleted subscription does and the format of `Description` follow in 10e after the live check.

* **Behavior (log level):** `Microservice.InitConfiguration` logs a missing application.properties at Debug (with the directory it searched), not at Warn. A file which exists but cannot be read or parsed is still a Warn record, now with the attribute `file`. The defaults apply in both cases.
* README: the section "Before v2.0.0" says how to depend on a commit of the `v2` branch (a pseudo-version, no `@v2`, the Go 1.27 toolchain download). The tag PR removes it. The dry-run sentence says what a dry run really does (a create returns a value with `core.DryRunID`, a list yields nothing). The ten examples with their own go.mod link to GitHub, with the sentence that they are not in the module download.
* Godoc: `RetryOptions.Count` (3 retries a refused connection too); the 12 `GetOrCreate` methods which set `Meta["found"]` (statuses, a `bool`, the dry-run id) and the four which do not (certificate authority, DTM assets, sub-assets and definitions); `identity.Service.Create` and `IgnoreConflict`; `measurements.ListSeriesOptions` (`AggregationInterval` takes `1h`, `60s`, `5m` and a unit, `MINUTELY` is 422, it wins over `AggregationType`) and the shape of the `ListSeries` answer; the fields of `notification2.StreamData` and `notification2.Message`; `SubscriptionFilter.TypeFilter` and the note on own writes; the group tree facts in the childassets and devicegroups package docs.
* Docs: docs/GROUP_TREES.md (a `package main` recipe: a tree walk with `bygroupid`, a seen-set and the three tests of a group, a subgroup and a device); docs/OBSERVABILITY.md (the rejected subscription step, the Ctrl-C pattern, `Failed to send JSON message` in the list of records of a lost connection).
* Examples: `examples/device-agent` lists the pending operations again on `StateConnected` after `StateReconnecting` and stops cleanly on Ctrl-C; `examples/microservice/notification2-microservice` has a README, a `TypeFilter` for the type it reads, a summary event for each one, and takes its listen address from `server.port` (`SERVER_PORT=8080` works locally); its manifest is `MULTI_TENANT` and asks for `ROLE_EVENT_ADMIN`; `examples/measurement-series` names the units in the help of `-interval`.
* Tests: doc tests for the README, the godoc, OBSERVABILITY.md and the example READMEs; the contract of the 11 `GetOrCreate` methods of the inventory family and the repository; a dry-run `ListAll` that sends no request; the device-agent against a dropped websocket, the group tree recipe and the own-writes test of the notification2-microservice example, all offline; the two configuration log levels.

| Before | After |
|---|---|
| `InitConfiguration` without an application.properties: a Warn record `Could not read application.properties file` | A Debug record `No application.properties file, using the defaults and the environment` with `searched`; no record at Info |
| The README said a dry run returns no data | A dry run lists nothing, sends the lookups of references and of a `GetOrCreate`, and a create returns `ID() == core.DryRunID` |
| `AggregationInterval` documented as `"MINUTELY"` | `"1h"`, `"60s"`, `"5m"`, `"7d"` (a number from 1 to 999 and a unit); `MINUTELY` is for `AggregationType` only |
| `go get .../pkg/c8y/api@latest` before the tag (fails) | `go get .../pkg/c8y/api@<commit>` of the `v2` branch |

### Fake server: series values, token lifetime, filters and a control endpoint

Part 10a of the change `openspec/changes/fake-series-and-hooks` (round 10). The fake server (`internal/pkg/fakeserver`, binary `c8y-fakeserver`) is internal; there is no public API change and nothing to migrate in an application. A test that relied on the old answers sees the platform's now:

| Before | After |
|---|---|
| The series endpoint answered empty value lists keyed by series | `values` keyed by time, one entry per series, with the unit, buckets and functions; `aggregationInterval=MINUTELY` is 422, an unknown `aggregationType` is 400 |
| `/notification2/token` ignored `expiresInMinutes` (1 hour) | The lifetime is `expiresInMinutes` (1440 without it); `SetTokenLifetime` still wins |
| A refused Notification 2.0 token was a JSON 401 | The HTML error page of the platform: 401 for a malformed or expired token, 400 for an empty one |
| `typeFilter`, `alarmsWithChildren` and `eventsWithChildren` were ignored | They are applied; an unsupported `typeFilter` expression is 422 on create |
| A separate process could not drop or refuse a websocket | `POST /_fake/realtime/drop`, `/_fake/realtime/rejectUpgrades`, `/_fake/notification2/drop`, `/_fake/notification2/rejectUpgrades` and `/_fake/notification2/failTokens` |
| `c8y-fakeserver -help` listed the flags only | It lists the credentials, the seed data and the control endpoint |

New in-process methods: `Notification2.DropConnections(subscription)`, `Notification2.FailUpgradesWithMessage` and `Realtime.FailUpgradesWithMessage`. Docs: docs/OFFLINE_TESTING.md, docs/maintainers/FAKESERVER_COVERAGE.md.

### Scoped lists, connect errors and attempts

Part 10b of the change `openspec/changes/scoped-lists-and-connect-errors` (round 10).

* **Breaking (behavior):** `List` and `ListAll` of `devicegroups`, `agents`, `smartgroups` and `deviceprofiles` with an empty `Query` list only objects of their kind. The query becomes `ScopeToGroups("")` (`has(c8y_IsDeviceGroup)`), `ScopeToAgents("")` (`has(com_cumulocity_model_Agent)`), `ScopeToSmartGroups("")` (type `c8y_DynamicGroup`) or `ScopeToDeviceProfiles("")` (type `c8y_Profile`), with `Type` and `FragmentType` folded into it. Before, an empty `ListOptions` returned the whole inventory (the live probe: 2,381 agents for the fragment, and the whole inventory for the others). A query of the caller is sent as it is and is not scoped. A device subgroup made by hand with the type `c8y_DeviceSubgroup` and without the `c8y_IsDeviceGroup` fragment is not listed by default; use `Type: devicegroups.TypeDeviceSubGroup` with a query of your own. Subgroups made by the UI or by `DeviceGroups.Create` have the fragment.
* **Breaking (behavior):** `agents.ListOptions.Query` is sent as `query`, not `q`, by the lists and the name lookup. `q` matches only objects with `c8y_IsDevice` (2,364 of 2,381 agents in the probe); `query` finds every agent. To list only the agents which are devices, use `Devices.List` with `ScopeToAgents`.
* **Breaking (behavior):** the first connect of a Notification 2.0 client (`ConnectContext`, `SubscribeStream`, the create-again path of `microservice.SubscribeNotifications`) which the platform refuses with a 4xx status other than 408 and 429 returns the error of a refused reconnect: it wraps `notification2.ErrSubscriptionRejected` and names the status and the platform message, and `errors.As` finds the `*notification2.UpgradeError`. The text of the dial error (`websocket: bad handshake`) is at its end, and the log record "Failed to establish connection" keeps it as its `err`.
* **Breaking (behavior):** `Notification2.SubscribeStream` sets `Retryable` of a failed connect from its cause: false for a rejection or a done context, true for a 5xx, 408 or 429 answer and for an error without an HTTP answer. Before it was always false.
* **Breaking (behavior):** the text of `realtime.ConnectError` names the status and the message when the server answered the upgrade (`...: websocket: bad handshake: the websocket upgrade was answered with status 403 (Access Denied)`); a reconnect which is rejected names them once. `ConnectError.Err` is unchanged.
* **Breaking (behavior):** `Attempts` of a get-or-create is the `Attempts` of its last request (the create, or the read of the found object). Before, a get-or-create by external id returned 0.
* `wsdial.UpgradeFailure` reads the message of the HTML error page of the platform (the `<title>`, else the first `<h2>`, without `Error <status>` or `HTTP ERROR <status>`, entities decoded) and keeps at most 300 bytes (was 200). The refused upgrade of the live probe is such a page.
* Tests: the scoped requests of all four lists (`List`, `ListAll`, `Type` without a query, a query of the caller, an agent that is not a device), the first connect with the HTML page (401 and 400), `Retryable` for 403 and 503, the reconnect with an HTML page, the record of the microservice helper, the realtime first connect and reconnect text, `UpgradeFailure` with the two probe pages, and the `Attempts` of a get-or-create (created, found after a 503, dry run, family and repository services).

| Before | After |
|---|---|
| `DeviceGroups.ListAll(ctx, devicegroups.ListOptions{})` returned every managed object | Only the device groups. Pass `Query: "$filter=..."` for other objects |
| `Agents`, `SmartGroups` and `DeviceProfiles` `List` with empty options returned every managed object | Only agents, smart groups or device profiles |
| `Agents.List` sent `q` | `Agents.List` sends `query`; `Devices.List(ctx, devices.ListOptions{Query: agents.ScopeToAgents("")})` keeps the old set (`q`) |
| `ConnectContext` of a refused first connect returned `websocket: bad handshake` | `notification2: subscription rejected: the websocket upgrade was answered with status 401 (<message>): websocket: bad handshake`; `errors.Is(err, websocket.ErrBadHandshake)` and `errors.As(err, &ue)` still work |
| `SubscribeStream` of a failed connect had `Retryable` false | `Retryable` is true for a 5xx, 408, 429 or a network error |
| `realtime.ConnectError` text: `realtime: failed to connect to <url>: <cause>` | The same, then `: the websocket upgrade was answered with status <code> (<message>)` when the server answered |
| `Devices.GetOrCreate(ctx, "ext:...", ...)` had `Attempts` 0 | `Attempts` of the last request (1 without a retry) |

### Small API items: Agents.GetOrCreate with ext:, a subscription source as a reference

Part 10c of the change `openspec/changes/scoped-lists-and-connect-errors` (round 10).

* **Breaking:** `notification2.CreateOptions.Source` is a `string` reference, not `any`. It takes an id, `name:`, `ext:` or `query:`, is resolved with the device resolver and sent as `"source": {"id": "<id>"}` over the `source` of `Body`. An id is sent as it is, so a dry run sends no lookup for it. The `source.id` of `Body` is resolved as before.
* New: `Agents.GetOrCreate` takes an `ext:<type>:<id>` reference, as `Devices.GetOrCreate` does. A new agent gets `c8y_IsDevice` and `com_cumulocity_model_Agent` and the external id is bound to it. The object an external id names is returned as it is. `ext:` works for `GetOrCreate` only; `Agents.Get` and the other methods still refuse it, as do the other scoped services.
* Tests: an agent created and found again by external id, the external id on `DeviceGroups.GetOrCreate` failing before any request, a subscription source by name and by id in a dry run.

| Before | After |
|---|---|
| `notification2.CreateOptions{Source: map[string]any{"id": "12345"}}` | `notification2.CreateOptions{Source: "12345"}` |
| `notification2.CreateOptions{Body: map[string]any{"source": map[string]any{"id": "name:dev01"}}}` | unchanged, or `Source: "name:dev01"` |
| `Agents.GetOrCreate(ctx, "ext:c8y_Serial:A1", ...)` failed with `unknown agent resolver scheme` | creates or returns the agent of that external id |

### Realtime: SubscribeStream waits for the acknowledgement

Part 9c of the change `openspec/changes/realtime-readiness` (round 9).

* **Breaking (behavior):** every realtime `SubscribeStream` (alarms, events, managed objects, measurements, operations and `Realtime().SubscribeStream`) returns when the platform has acknowledged the subscription of every channel, about 130 ms after the call on the platform, not at once. An event created after the return reaches the stream. Before, an event created in the first 100 to 150 ms could be lost.
* **Breaking (behavior):** `SubscribeStream` fails when the platform rejects a channel (the id does not exist): the result has a `*realtime.SubscribeError`, `errors.Is(err, realtime.ErrSubscriptionRejected)` is true and `Retryable` is false. When the platform gives no answer within 10 seconds, it fails with an error that names the channel and `Retryable` is true (a resend is safe). When the context ends first, the error is the one of the context and `Retryable` is false. A failed call has released and unsubscribed its channels and leaves no goroutine running. A dry run does not wait.
* **Breaking (behavior):** after a reconnect, a channel which the platform rejects when the client subscribes again ends the streams of that channel: `Items` yields the `*realtime.SubscribeError` once and `Err` returns it. Before, the stream stayed open and silent. `StateConnected` is reported after these answers.
* **Breaking:** `realtime.NewPatternStream` returns `(*stream.Stream[T], error)`. The stream has no `Ack` any more: the error of a rejected channel is the error of the call.
* New: `realtime.SubscribeRetryable(err)` tells whether a failed subscribe may be sent again (no answer in time).
* Docs: the godoc of every realtime `SubscribeStream` and of `NewPatternStream`, the package doc of `api/realtime`, the README, and the recipe "Receive the operations of a device without missing one" in `docs/OBSERVABILITY.md` (subscribe, list what is pending once, read the stream, list again on `StateConnected` after `StateReconnecting`).
* Tests (with `-race`): a subscribe delay of 150 ms (the call takes at least that long, an event right after the return is delivered, two channels), no poll without a delay, the context ending while the platform holds the answer, no answer (`Retryable` true, names the channel), a rejected channel (`Retryable` false), one rejected pattern of two, a rejection after a reconnect for one and two patterns. A live test, `TestLive_RealtimeSubscribeReady`, subscribes to an agent and to an unknown id.

| Before | After |
|---|---|
| `SubscribeStream` returned at once; an event created right after could be lost | Returns when the platform acknowledged the subscription |
| `SubscribeStream` on an unknown id succeeded and the stream yielded the error from `Items` | The result fails: `errors.Is(res.Err, realtime.ErrSubscriptionRejected)`, `Retryable` false |
| No answer from the platform: the stream yielded `Timeout` from `Items` | The result fails with `Retryable` true, the error names the channel |
| A channel rejected after a reconnect: the stream stayed open and silent | `Items` yields the `*realtime.SubscribeError` once and the stream ends |
| `st := realtime.NewPatternStream(ctx, c, f, opt, patterns...)` | `st, err := realtime.NewPatternStream(ctx, c, f, opt, patterns...)` |

### Realtime: acknowledgement, state callback and one state type

Part 9b of the change `openspec/changes/realtime-readiness` (round 9). `SubscribeStream` still returns at once in this part; part 9c (above) makes it wait for the acknowledgement.

* **Breaking (behavior):** a `/meta/subscribe` reply without `successful: true` (the platform sends it for an id that does not exist) is an error. The low-level `Client.Subscribe` and `WaitForMessage` deliver a `*realtime.SubscribeError` with the channel and the error text of the reply; `errors.Is(err, realtime.ErrSubscriptionRejected)` is true. A stream on such a channel yields the error once from `Items`. Until now the client reported success. The rejection is not logged at Warn, and the rejected channel is not subscribed again after a reconnect.
* **Breaking (behavior):** the acknowledgement completes when the reply is read. The poll of 200 ms is gone: a `Subscribe` of a channel the platform answers in 130 ms is acknowledged after 130 ms, not after 200 ms. The log records and their levels are the same.
* New: `realtime.Message.Error`, the error text of a Bayeux reply. It also shows in the `ws (recv)` debug record of a reply that has one.
* New: `realtime.ClientOptions.OnStateChange` and `(*realtime.Client).SetOnStateChange`. The function gets `StateConnected` after the handshake of the first connect and, after a reconnect, once the server answered the channels that were active again (so a caller that lists what it missed on `StateConnected` misses nothing created after that list), `StateReconnecting` with the cause, `StateRejected` with the error when the client stops for good, and `StateClosed` after `Close`. The calls are serialized and in order, and run in a goroutine of their own, so a callback may call `Close`. Set it on the client that `client.Realtime()` returns before the first connect.
* **Breaking:** there is one state type. `stream.State` (with `StateConnected`, `StateReconnecting`, `StateRejected`, `StateClosed` and `String`) is the type of both websocket clients. `notification2.State` and `realtime.State` are aliases of it, so code that uses `notification2.State` or `microservice.NotificationOptions.OnStateChange` compiles unchanged, and one handler `func(stream.State, error)` serves both clients. `api/notification2` re-exports `State` and the four values, so a microservice needs no import of `pkg/c8y/notification2` for them.
* **Breaking (behavior):** when the platform refuses the websocket upgrade of a reconnect, the error names the HTTP status and the message of the platform instead of only `websocket: bad handshake`. The realtime client ends with an error that wraps `realtime.ErrHandshakeFailed` and the new typed fields `ConnectError.StatusCode` and `ConnectError.Message` for a 401, 403 or 404 (it reports `StateRejected`); any other failure (a dropped connection, a 5xx) is retried as before. The Notification 2.0 client (and so `microservice.SubscribeNotifications`) names the message too, in the new `notification2.UpgradeError`. The text of the error of a first connect is unchanged. New: `wsdial.UpgradeFailure(resp)` reads the status and the message of a refused upgrade.
* Fake server: `Realtime.FailUpgrades(status, count)` makes the next upgrades of `/cep/realtime` fail with a platform error body.
* Docs: the package docs of `api/realtime` and `api/notification2`, the godoc of the client, `ClientOptions`, `SetOnStateChange` and `stream.State`, and `docs/OBSERVABILITY.md` (state callbacks).
* Tests (with `-race`): a rejected channel through `Client.Subscribe` and through a stream; the acknowledgement without the poll, also with a delayed answer; the states of a drop and reconnect with a subscribe delay of 150 ms (the second `StateConnected` after the answer); a rejected handshake after a reconnect with a callback that calls `Close`; `Close` during a reconnect; a 403 with a message on the reconnect of the realtime client, the Notification 2.0 client and `SubscribeNotifications`; a 503 which is retried; one handler for both clients.

| Before | After |
|---|---|
| A subscribe to an unknown id was reported as a success | `*realtime.SubscribeError`, `errors.Is(err, realtime.ErrSubscriptionRejected)` |
| `Subscribe` was acknowledged on the next 200 ms tick | Acknowledged when the reply is read |
| `notification2.State` was its own type; the realtime client had no state | `stream.State` for both (`notification2.State` and `realtime.State` are aliases) |
| `notification2.StateConnected` needed the `pkg/c8y/notification2` import | `notification2api.StateConnected` from `pkg/c8y/api/notification2`, or `stream.StateConnected` |
| No way to see the state of the realtime connection | `realtime.ClientOptions.OnStateChange` or `client.Realtime().SetOnStateChange(fn)` |
| A refused reconnect said `websocket: bad handshake` | The text has the status and the platform message; `errors.Is(err, realtime.ErrHandshakeFailed)` stays true |

### Log records of the websocket clients

Part 9g of the change `openspec/changes/types-docs-and-logs` (round 9).

* **Breaking (log):** a log message is a constant string and the values are attributes. `Retrying in %ds` is `Retrying` with `retryIn` (realtime at Info, Notification 2.0 at Warn). `Establishing connection to %s` is `Establishing connection` with `url`. The Notification 2.0 `Subscribing to %s` is `Subscribing` with `subscription`. The remote access `Proxying traffic to %v via %v for %v` is `Proxying traffic` with `remote`, `via` and `client`. The attribute names that existed stay.
* **Breaking (log):** an attribute that holds a duration is duration text in every handler: `retryIn`, and `duration` and `wait` of the debug records. A JSON handler wrote `1000000000` for `slog.Duration`; it now writes `"1s"`. `time.ParseDuration` reads it back.
* **Breaking (log):** a normal close logs at Debug, not Info: in the realtime client `ws ReadJSON` and `Connection has been closed by the client` (when the close was asked for), `Context cancelled, unsubscribing`, `Context cancelled before subscription completed` and `Successfully disconnected with server`; in the Notification 2.0 client `Channel has been closed`, `Worker is shutting down`, `unsubscribing` and the `websocket error` of a read that failed because the client was closed. A lost connection keeps its Info records.
* **Breaking (log):** a dry run without a dry-run handler logs at Debug, not Info: `DRY RUN` (HTTP and websocket) and `DRY RUN subscribe` (realtime and Notification 2.0, also with a handler, as before). `DRY RUN headers` stays at Debug.
* Docs: the section "The log records of the websocket clients" in `docs/OBSERVABILITY.md`, the godoc of `api.WithDryRun`, and the README.
* Tests: JSON and text handlers for `Retrying` (realtime, Notification 2.0) and the backoff of `microservice.SubscribeNotifications`; a quiet close of a realtime stream, of its context and of both clients at Info level; the dry-run log level.

| Before | After |
|---|---|
| `Retrying in 1s` (message) | message `Retrying`, attribute `retryIn` = `1s` |
| `Establishing connection to wss://...` | message `Establishing connection`, attribute `url` |
| `Subscribing to <name>` (Notification 2.0) | message `Subscribing`, attribute `subscription` |
| `Proxying traffic to <remote> via <addr> for <client>` (remote access) | message `Proxying traffic`, attributes `remote`, `via`, `client` |
| `"retryIn":1000000000` in a JSON log | `"retryIn":"1s"` |
| `"wait"` and `"duration"` of the debug records as `slog.Duration` | duration text, for example `"wait":"20ms"` |
| A close of a stream or client logged Info records | Debug records only |
| A dry run without a handler logged `DRY RUN` at Info | Debug |

### Types, pipeline, bygroupid and recipes

Part 9f of the change `openspec/changes/types-docs-and-logs` (round 9).

* New: `measurements.CreateOptions` has `Values []model.MeasurementFragment`. A slice of values goes in as it is, for `Create` and for each item of `CreateMany`. The values are merged after `Fragments`, so a value wins over a fragment with the same key. `Fragments` stays for other fragments.
* **Breaking:** the `Assign` of `childassets`, `childdevices` and `childadditions` takes the child id as `AssignOptions.ChildID` (a string) instead of an untyped `Body`. An empty `ChildID` fails before the request (`errors.Is(err, core.ErrEmptyID)`). The request is the same: `{"managedObject":{"id":"<id>"}}`. The other forms of `Body` are gone: a list of ids (assign each child with its own call), and a reference or a managed object as a map (use `ChildID`). `repository` and `managedobjects` call it with the typed id.
* **Breaking (behavior):** a create in a dry run (a POST which builds a value) returns a value whose id is `core.DryRunID` (`"dry-run"`), with the fields of the request body copied in, instead of a zero value without an id. `Result.DryRun` is true as before and no request is sent. The id is a placeholder: do not use it in a later call. Other calls keep the zero value.
* New: `pipeline.Options.ReportUnread`. With it, a run that stopped early (the context ended, or `MaxErrors` or `ErrorThreshold` stopped it) reads the rest of the source without calling `fn`, passes each item to `OnSkipped` and counts it in `Stats.Skipped`. Default false: a lazy source would keep sending requests. Use it with `FromSlice`, `Values` of a slice or `FromChannel` of a closed channel.
* Fake server: `bygroupid(<id>)` returns the direct children of `<id>` (child assets, child additions and child devices), not the subtree, as the platform does (live probe, run 48430149920). The subtree of `withSourceAssets` of alarms is unchanged.
* Docs: the scope of `bygroupid` in the `childassets`, `childdevices` and `childadditions` package docs; the outcomes of `CreateMany` including `BatchAppliedPartial` with its marker; the chunking recipe of the measurements package doc; the create-unless-open recipe of the operations package doc; `docs/MICROSERVICE_LOCAL.md` and the `pkg/microservice` doc on running a microservice locally, with the runnable example `examples/microservice/local-run`.
* Tests: `Values` and `Fragments` on the same key, `CreateMany` items with `Values`, `ReportUnread` over a slice (canceled during the third call, 9 items reported, with `-race`), the default which reads nothing after the cancel, the error limit, the fake `bygroupid` tree of the probe (`TestInventoryQuery_ByGroupIDProbeTree`), `Assign` with a typed and an empty id, dry-run creates of a managed object, an alarm and a measurement, the local microservice example against the fake server, and the live test `TestLive_ByGroupIDScope`.

| Before | After |
|---|---|
| `Fragments: []model.Fragment{model.MeasurementValue(...)}` or a conversion of a `[]model.MeasurementFragment` | `Values: values` |
| `childassets.AssignOptions{Body: id}` (also `childdevices`, `childadditions`) | `AssignOptions{ChildID: id}` |
| `AssignOptions{Body: []string{a, b}}` | one `Assign` per child |
| `AssignOptions{Body: map[string]any{"managedObject": ...}}` | `AssignOptions{ChildID: id}` |
| A dry-run `Create` returned a zero value (`ID() == ""`) | A value with `ID() == core.DryRunID` and the body fields |
| `pipeline` never reported the items it did not read | `Options{ReportUnread: true}` with a slice source |
| The fake `bygroupid(G)` returned the subtree | The direct children, as the platform |

### A refused connection fails fast

Part 9e of the change `openspec/changes/lookups-and-fast-failure` (round 9). A call against a host which was down waited 14 to 28 s (3 retries with a wait of 2 to 30 s) before it returned "connection refused". This reopens the round 7 drop of failing fast; the maintainer approved it (Q4 (a)).

* **Breaking (behavior):** with the default retry count (`RetryOptions.Count` 0), a connection that is refused (`ECONNREFUSED`, `WSAECONNREFUSED`) or a host name that does not resolve is not retried. The call fails after one attempt with the dial error, in milliseconds. `Result.Retryable` stays true: nothing was sent, so a resend is safe.
* An explicit `Count` above 0 retries them as before. A reset connection, a dial timeout and other network errors keep the default retries. `RetryNone` sends once, as before. go-c8y-cli always sets a count (`RetryNone` without `--retries`, N with it), so `c8y ... --retries N` against a host which is down still makes N+1 attempts, as v2.59.0 did.
* Docs: the godoc of `RetryOptions.Count`, the README, `docs/API_DESIGN.md` and `docs/OBSERVABILITY.md`.
* Tests: a refused connection and an unknown host with the default options (one attempt, less than 500 ms, `Result.Retryable` true), an explicit count (three attempts), and a reset connection (still retried).

| Before | After |
|---|---|
| A refused connection with the default options was retried 3 times (14 to 28 s) | One attempt, at once |
| To wait for a platform which is starting | `RetryOptions{Count: n, WaitMin: ..., WaitMax: ...}` with n above 0 |

### Strict name lookups

Part 9d of the change `openspec/changes/lookups-and-fast-failure` (round 9). A `name:` reference took the first match and said nothing when a second object had the same name (live probe: two devices with one name, the older one came back three times out of three). The lookup now asks for two items in the same request and fails when it gets two.

* **Breaking (behavior):** a `name:` or `query:` reference of the inventory fails with `*core.AmbiguousError` (`api.IsAmbiguous(err)`, and `api.IsLookupError(err)` where the resolver wraps it) when it matches more than one object. The error lists the ids of the first two matches. This applies to managed objects and devices (also the device reference of alarms, events, measurements and operations), device groups, smart groups, agents, device profiles, software items and versions, firmware items, versions and patches, configurations, and the lookup of every `GetOrCreate`. A `GetOrCreate` with an ambiguous reference creates nothing and leaves `Meta["found"]` unset. The lookup request has `pageSize=2` instead of `pageSize=1`. An `ext:` reference or an id is not affected. User roles, remote access configurations and trusted certificates keep their documented first match.
* New: `api.NameLookup` with `api.NameLookupStrict` (the zero value, the default) and `api.NameLookupFirstMatch`. `ClientOptions.NameLookup` sets the mode of a client and `api.WithNameLookup(ctx, mode)` sets it for one call and wins over the client. With `NameLookupFirstMatch` the request (`pageSize=1`) and the result are the ones of before. A dry run applies the mode, because it reads references for real.
* Docs: the godoc of `ByName`, `ByQuery` and `GetOrCreate`, the README, and `docs/TESTING.md` (a fake with two objects of one name).
* The error text is `ambiguous <resource> "<reference>": matches more than one (<id1>, <id2>)`. It claims no count, because the lookup reads two items and more objects may match.
* With mock responses (`api.WithMockResponses`) a lookup takes the first canned item and asks for one (`pageSize=1`), because the canned collection lists the same two objects for any name. The request goldens of the name lookups say `pageSize=2`. A lookup in the first-match mode takes the first item even when the server returns more than one (a server which ignores `pageSize`).
* Tests: two devices with one name through `ManagedObjects.ResolveID`, `Devices.Get`, `Alarms.List` and `Devices.GetOrCreate`, in both modes, with the `pageSize` of the request checked; one match is one request; device groups, agents and software items; a dry run; mock responses.

| Before | After |
|---|---|
| `name:dev01` with two matches returned the older device with no error | Fails with `api.IsAmbiguous(err)` true and both ids |
| To keep the first match | `ClientOptions{NameLookup: api.NameLookupFirstMatch}`, or `api.WithNameLookup(ctx, api.NameLookupFirstMatch)` for one call |
| Lookup request `pageSize=1` | `pageSize=2` (`pageSize=1` with `NameLookupFirstMatch`) |

### Fake server: realtime acknowledgement

Part 9a of the change `openspec/changes/realtime-readiness` (round 9). The fake server (`internal/pkg/fakeserver`, `c8y-fakeserver`) answers a realtime subscribe like the platform. It is not a public API; the entries matter to the tests of this module and to go-c8y-cli.

* **Breaking (behavior):** the fake refuses a subscribe to `/alarms/`, `/alarmsWithChildren/`, `/events/`, `/managedobjects/`, `/measurements/` or `/operations/` with an id that is not `*` and not a stored managed object (`successful: false`, no error text, empty data). Other channel names are accepted. `Realtime.RejectSubscriptions(false)` restores the old behavior.
* New: `Realtime.SetSubscribeDelay(d)` and `c8y-fakeserver --realtime-subscribe-delay`. The answer (a rejection too) and the activation of the channel come after the delay; a publication during the delay is not delivered, and an unsubscribe during the delay keeps the channel inactive.
* Tests: the delay (lost before the answer, delivered after it), the rule for each standard channel, `*`, a stored id and an unknown channel, and the flag of the binary.

| Before | After |
|---|---|
| The fake accepted a subscribe to any id | A standard channel with an unknown id gets `successful: false` (create the object first, or `RejectSubscriptions(false)`) |
| The fake answered at once and the channel was active at once | `SetSubscribeDelay(d)` delays both, as the platform does (about 130 ms) |

### Time series keyset order

Part 8b of the change `openspec/changes/paging-and-composite-correctness` (round 8). It fixes `ListAll` of measurements and operations with the default (keyset) strategy, which returned too few distinct items (5 of 23 measurements and 5 of 12 operations at page size 5 on the platform). The platform honors `revert` only for a range query (`dateFrom` or `dateTo` set). In a range query it sorts measurements and operations oldest first with `revert=false` and newest first with `revert=true`, events the other way round. Without a range, a collection comes in its default order (measurements and events newest first, operations oldest first) whatever `revert` says. Alarms are always newest first. `ListAll` assumed the events order for all of them.

* **Breaking (behavior):** `measurements.Service.ListAll` and `operations.Service.ListAll` walk the pages in the order of the server (see above). A walk now returns every item once. `events.Service.ListAll` with `Revert: true` and no dates is fixed the same way. The first request of a walk is unchanged; the next pages send the `revert` value that keeps the order of the first page.
* New: `pagination.NewTimeRequest` and `pagination.PageRevert`, the helpers of the three `ListAll` functions.
* `pagination.PageRequest.Ascending` documents which `revert` value gives it for each entity. The `Revert` doc of operations says what `false` does.
* Fake server: it orders each entity as the platform. It honors `revert` only with `dateFrom` or `dateTo`. In a range query measurements and operations are oldest first, events and audit records newest first, and `revert=true` turns that round. Without a range measurements, events and audit records are newest first and operations oldest first. Alarms are always newest first. An offline test that read operations newest first without `Revert`, or measurements newest first in a range query, changes its expectation.
* Tests: a keyset walk against an offset walk for 23 measurements, 12 operations, 23 events and 23 alarms at page size 5 with each `Revert` value, and the live test `TestLive_TimeseriesKeysetOrder`, with and without dates.

| Before | After |
|---|---|
| `measurements.ListAll` and `operations.ListAll` returned 5 distinct items of 23 or 12 (platform) | Every item once |
| Fake server listed every entity newest first, oldest first with `revert=true` (also without a range, and for alarms) | The order of the platform per entity (see above) |
| `events.ListAll` with `Revert: true` and no dates walked forward, then back (platform) | Newest first, every item once (the platform ignores `revert` without a range) |

### Composites, ignore helpers and filters

Part 8c of the change `openspec/changes/paging-and-composite-correctness` (round 8).

* **Breaking (behavior):** every get-or-create (`managedobjects`, `devices`, the four inventory families and the repository services) creates only when the lookup result is a not found. `managedobjects.GetOrCreate` with `name:` or `query:` created a second object after a failed lookup (401, 500, a timeout); with `ext:` it created after any identity error. Now the call ends with the error, and its text names the reference (`getOrCreate "ext:c8y_Serial:SN-1": ...`).
* **Breaking (behavior):** in a dry run the lookup and the read of the found object of a get-or-create are real GET requests. The result of an existing object has its data and `Meta["found"] == true`; before, the read of the found object was a dry-run request with empty data. A missing object returns the dry-run create (`Skipped`, `DryRun`, `Request`). `api.WithDryRun` says so.
* **Breaking (behavior):** `devices.Service.Create` adds `c8y_IsDevice: {}` to a map body and to the typed fields when they do not set it. A raw body (`json.RawMessage`, `[]byte`, `string`, `io.Reader`) is sent unchanged. The map of the caller is not modified.
* **Breaking (behavior):** the `Create` of `agents`, `devicegroups`, `deviceprofiles` and `smartgroups` (and `devices`) adds its fragments to a copy of a map body: the map of the caller is no longer modified. A create with empty options sends the fragments too (it sent no body before).
* **Breaking (behavior):** a failed lookup of a repository `GetOrCreate` or `Upsert` (software, firmware, configuration) names the operation and the reference (`getOrCreate "name:tedge:apt": ...`, `upsert "name:tedge:apt": ...`) and leaves `Meta["found"]` unset (it was `false`). In a dry run `Upsert` reads the found item for real too, as `GetOrCreate` does; the update is a dry-run request.
* **Breaking (behavior):** `Result.IgnoreConflict` and `op.IgnoreStatusCodes` also match an error which carries the status (`core.ErrHasStatus`), so they work on a result built by a test fake with `op.Failed`. This includes a failed name, external id or query lookup: `op.IgnoreStatusCodes(r, 404)` now clears it, as `IgnoreNotFound` does.
* **Breaking (behavior):** `alarms.CountOptions` encodes `Severity`, `Status` and `Type` as one comma separated value, as `alarms.ListOptions` does. A count with two statuses sent two `status` parameters before.
* Added: `alarms.CountOptions.WithSourceChildren` and `WithSourceAdditions`.
* Tests: dry-run get-or-create of an existing and a missing device, an existing group and an existing software item, a failing lookup for five get-or-create forms, a family `Create` which keeps the map of the caller, `Devices.Create` bodies, the ignore helpers on faked errors, the alarm count query, and a drift test of the url tags of the count and list options of alarms, events, measurements and operations.

| Before | After |
|---|---|
| `ManagedObjects.GetOrCreate(ctx, "name:x", ...)` created after a 500 of the lookup | It returns the error and creates nothing |
| Dry-run `GetOrCreate` of an existing device was `Skipped` with empty data | The found device, `Meta["found"] == true`; the lookup and the read are sent |
| `Devices.Create(ctx, devices.CreateOptions{Name: "d"})` had no `c8y_IsDevice` | The body has `c8y_IsDevice: {}` |
| `DeviceGroups.Create(ctx, devicegroups.CreateOptions{Body: m})` added `c8y_IsDeviceGroup` and `type` to `m` | `m` is unchanged; the request body has them |
| A failed lookup of `Repository.Software.Items.GetOrCreate` had `Meta["found"] == false` and the bare cause | `Meta` has no `found`; `Err` is `getOrCreate "<ref>": <cause>` |
| `op.Failed(api.ErrConflict, false).IgnoreConflict()` kept the error | `Err` is nil, `Status == op.StatusDuplicate` |
| `alarms.CountOptions{Status: {"ACTIVE", "CLEARED"}}` sent `status=ACTIVE&status=CLEARED` | `status=ACTIVE,CLEARED` |

### Retry cause and batch retries

Part 8d of the change `openspec/changes/paging-and-composite-correctness` (round 8).

* **Breaking (behavior):** the bulk requests `ManagedObjects.CreateBulk` and `UpdateBulk`, `Measurements.CreateMany` and `TrustedCertificates.CreateBulk` no longer turn the retries off. They follow the rule of a POST, also `UpdateBulk`, which is a PUT: a 429, and a 503 with `Retry-After`, are sent again, and every retryable status with `RetryOptions.RetryNonIdempotent`. A response with a `bulkRequest` object is never sent again. A measurement collection retried on a plain 500 with `RetryNonIdempotent` may write duplicates (as with go-c8y-cli v2.59.0).
* `Devices.Registration.CreateBulk` and `Register` are still sent once: the client cannot send a multipart request again.
* `Result.Retryable` of a throttled batch request (429, or 503 with `Retry-After`) is true, as for any POST. `Result.Idempotent` of `ManagedObjects.UpdateBulk` is false.
* When the context of a call ends while the client waits before a retry, the error is `context deadline exceeded (last attempt: <error>)` instead of only the context error. `errors.Is` matches the context error and the cause (for example `syscall.ECONNREFUSED`).
* Tests: a closed port with a deadline, a measurement collection with 429 then 201, a bulk create with a `bulkRequest` 500 and `RetryNonIdempotent`, `Retryable` of a throttled batch.

| Before | After |
|---|---|
| A 429 on `Measurements.CreateMany` or a bulk create was returned at once | Sent again like any POST |
| A 429 on `ManagedObjects.UpdateBulk` was returned at once | Sent again; a 5xx only with `RetryNonIdempotent` (the rule of a POST) |
| `Retryable` was false for a throttled batch | True for 429 and 503 with `Retry-After` |
| `Result.Idempotent` of `ManagedObjects.UpdateBulk` was true | False: it follows the rule of a POST |
| A deadline during a retry wait returned `context deadline exceeded` only | `context deadline exceeded (last attempt: ...)` |

### Streams and microservice

Part 8f of the change `openspec/changes/streams-and-microservice` (round 8).

* **Breaking**: `Microservice.SubscribeNotifications` takes `microservice.NotificationOptions` instead of `notification2.ClientOptions`. The options embed the old value, so a call site wraps it. The helper creates the subscription when `NotificationOptions.Subscription` is set (before the first connect and again after a rejection; a 409 is not an error), logs every stream error with the tenant, and returns an error that wraps `ErrSubscriptionRejected` when the subscription is rejected and `Subscription` is nil. It returned nil in every case and never ended on a rejection before. It returns nil only when its context ends.
* Added: `NotificationOptions.OnStateChange(tenant, state, err)` and `notification2.ConnectionOptions.OnStateChange(state, err)` with the states `StateConnected`, `StateReconnecting`, `StateRejected` and `StateClosed` (`State.String`). The calls are serialized and in order. `StateRejected` is delivered before the client stops, so a stream on the client ends after the callback ran.
* Added: `api/notification2` exports `ErrSubscriptionRejected`, `ErrClientClosed` (the same values as the ones of `pkg/c8y/notification2`, so `errors.Is` matches either name) and `Client` (an alias). One import is enough to consume a stream.
* Added: `Microservice.AddHealthCheck(name, check)`. `HealthHandler` answers 503 with `{"status":"DOWN","details":{name: error}}` when a check fails, and 200 `{"status":"UP"}` otherwise (as before when no check is added). The platform restarts a service whose liveness probe fails; the docs say how to use a check safely.
* Docs: the package docs of `api/notification2` and `api/realtime` show that both stream message types share `RealtimeAction() string` and `GetJSONDoc() jsondoc.JSONDoc`, with one handler for both. `docs/MICROSERVICE_TENANT_CONTEXT.md` shows a health check fed by `OnStateChange`.

| Before | After |
|---|---|
| `ms.SubscribeNotifications(ctx, tenant, opts, handler)` with `opts` a `notification2.ClientOptions` | `ms.SubscribeNotifications(ctx, tenant, microservice.NotificationOptions{ClientOptions: opts}, handler)` |
| The helper never created the subscription | `NotificationOptions.Subscription: &notification2.CreateOptions{...}` |
| The helper retried a deleted subscription forever and returned nil | It returns an error for which `errors.Is(err, notification2.ErrSubscriptionRejected)` is true (or recreates the subscription when `Subscription` is set) |
| `notification2.ErrSubscriptionRejected` from `pkg/c8y/notification2` (and an import alias) | `notification2.ErrSubscriptionRejected` from `pkg/c8y/api/notification2` (the old name stays) |
| `/health` always answered `{"status":"UP"}` | Same, unless a check from `AddHealthCheck` fails: 503 with `details` |

### Pipeline contract

Part 8e of the change `openspec/changes/paging-and-composite-correctness` (round 8). It changes `pkg/c8y/api/pipeline`. go-c8y-cli v3 does not import the package.

* **Breaking** (changed behavior): `ForEach` and `Collect` return nil only when every item succeeded. A cancelled run returned the context error or nil before, whatever failed. The migration table below shows what to check.
* After the context ends, the pipeline starts no new `fn` call and reads no new item from the source. Items that were running finish, and their results reach `OnError` and the `Stats` (they were dropped before).
* Added `Options.OnSkipped(item any)` and `Stats.Skipped` for the items that were read but not started. `Stats.Total` includes them.
* `OnProgress` is called once more after the last item with the final `Stats`.

| Before | After |
|---|---|
| A run cancelled after some failures returned `context.Canceled` and hid the failures, or nil when the cancel came late | `errors.Join(ctx.Err(), *PipelineError)`: `errors.Is(err, context.Canceled)` and `errors.As(err, &pe)` both match |
| `err == nil` could be true after a cancel | `err == nil` only when every item succeeded |
| Results of items running at cancel were dropped | They go to `OnError` and `Stats` |
| `OnProgress` was called once per item | Once per item and once more with the final `Stats` |
| No way to see the items not started | `Options.OnSkipped` and `Stats.Skipped` |

### Fake server fidelity

Part 8a of the change `openspec/changes/fake-server-fidelity` (round 8). It changes the in-memory fake server (`internal/pkg/fakeserver`, binary `c8y-fakeserver`) only. No exported Go API of the SDK changes and no request changes. The fake server behaves more like the platform now, so an offline test that relied on one of the old gaps changes its expectation (the table below). `docs/maintainers/FAKESERVER_COVERAGE.md` lists each behavior and what is still missing.

* Notification 2.0: a REST write of an alarm, event, measurement, operation or managed object (create, update, delete) is sent to every connected consumer whose subscription matches. A message is kept until it is acknowledged and is sent again on the next connect.
* Notification 2.0: tokens are signed (HS256, a key per server) and the consumer endpoint rejects a token of another server with 401. A second subscription with the same name, context and source answers 409.
* Alarms and events: `withSourceAssets` and `withSourceDevices` include the items of the child assets and child devices of `source` (list and count).
* Child references (`childAssets`, `childDevices`, `childAdditions`) carry the `name` of the child.
* Users and groups: memberships and role assignments are stored. A role assigned twice answers 201 and is kept once; a user added twice to a group answers 409 (as the platform does).
* Measurement collections: an item without `source.id`, `type` or `time` fails with 422 and `bulkRequest.failedIndex`, and nothing is written.

| Before (fake server) | After |
|---|---|
| Every user had every role and every group | A user or a group has what was assigned to it |
| A token of the fake never expired as far as the server knew, and the SDK always renewed it (its signature was `dummy-sig`) | The token is valid until it expires; the SDK renews it only after that |
| A second subscription with the same name answered 201 | 409 |
| A measurement collection was accepted whatever its items | 422 with `bulkRequest.failedIndex` for an item without `source.id`, `type` or `time` |

### Names and types

Part 8g of the change `openspec/changes/names-types-and-docs` (round 8).

* **Breaking (import paths):** the four user role and group packages move, so that no two packages of the user tree have the same name. The `Client` fields and the method names do not change (`client.UserRoles.Users`, `client.UserGroups.Users`). The package docs of `userroles` and `usergroups` list which service assigns what.
* Child lists (`childassets`, `childdevices`, `childadditions`): the godoc and the package docs say that each item is a reference: `ID()`, `Name()` and `Self()` are always set and other fragments are not guaranteed, and show how to read the full objects (`ManagedObjects.ListAll` with `Query: "bygroupid(<id>)"` or `IDs`). No type change. The live test `TestLive_ChildReferenceFields` checks the fields on the platform (it found that the platform returns the stored fragments of the child too, so the docs do not say they are missing).
* Added: `measurements.CreateManyOptions.Items`. Each item is built as `Measurements.Create` builds its body, and each distinct `Source` reference is resolved once. An item with only a raw `Body` (`[]byte`, `string` or `json.RawMessage`) is sent as that JSON. Setting `Items` and `Body` together fails before the request. The godoc of `CreateMany` says what a `*core.BatchError` means for a collection (`Applied` none: nothing written; unknown: read before you resend) and links `ManagedObjects.CreateBulk`. `ListSeriesOptions` has its doc.
* The godoc of `ByName` of managed objects, agents, device groups, device profiles and smart groups says that a name resolves to the first match the platform returns, and how to check for duplicates. Round 9 (part 9d, "Strict name lookups" above) replaced this: a name which matches more than one object now fails by default.
* **Breaking (log):** a dry run without a dry-run handler logs `DRY RUN` with `method` and `url` at Info. The redacted headers moved to a second line, `DRY RUN headers`, at Debug. The same applies to the dry-run report of a websocket connection. A client with a handler (go-c8y-cli) is not affected.
* Tests: `client.UserRoles.Users` and the other fields have the types of the moved packages (one file imports them all without aliases); `Items` and `Body` send the same request; the source of two items is resolved once; both set fails without a request; an item without a type is a `*core.BatchError` with `Applied` none; two devices with one name resolve to the first; the dry-run log line at Info and Debug.

| Before | After |
|---|---|
| `api/userroles/users` (`package users`) | `api/userroles/roleusers` (`package roleusers`) |
| `api/userroles/usergroups` (`package usergroups`) | `api/userroles/rolegroups` (`package rolegroups`) |
| `api/usergroups/users` (`package users`) | `api/usergroups/groupusers` (`package groupusers`) |
| `api/userroles/inventory` (`package inventoryroles`) | `api/userroles/inventoryroles` (`package inventoryroles`) |
| `CreateManyOptions{Body: map[string]any{"measurements": ...}}` built by hand | `CreateManyOptions{Items: []measurements.CreateOptions{...}}` (`Body` still works) |
| Info log of a dry run without a handler had a `headers` attribute | Info has `method` and `url`; Debug has the `DRY RUN headers` line |

### Docs and the doc gate

Part 8h of the change `openspec/changes/names-types-and-docs` (round 8). Docs only: no API, request or output changes, so go-c8y-cli is not affected.

* `task check-docs` (`tools/scripts/check-doc-snippets.sh`) type-checks more code now: the doc comment of every exported function, method, type, var and const of `pkg/` (not only the package docs), and the `go` blocks of `README.md` and `docs/*.md` that are not a `package main` program (the examples gate builds those). `docs/API_DESIGN.md` and `docs/proposals` show proposed code and stay out. A block that is not Go starts with the line `// not Go`. A fragment may leave a value unused, use a variable the text around it declares (a lower-case name) or repeat a `:=`; an unknown function, method or field, a wrong type and a syntax error fail the gate. A test (`internal/pkg/docgate`) plants a bad block in a Markdown fixture and in a doc comment and checks that the gate fails.
* Fixed the code the wider gate found: `pipeline.FromSlice` instead of `slices.Values` (an `iter.Seq`, which the pipeline does not take) and `api.WithProcessingModeTransient` instead of a `c8ycontext` package which does not exist in `docs/V2.md`; `.Items()` instead of `.Seq()`, a `client.Bulk.CreateAlarms` call which does not exist (now `client.Measurements.CreateMany`) and a shadowed `op` in the pipeline docs; `client.Inventory`, `client.Subscribe` and `client.SetLogger` calls which do not exist; fragments with `...` in place of code; a type that clashed with another in `docs/DEVICE_RESOLVER_PATTERN.md`. Pseudo-code and JSON samples are marked `// not Go`.
* README: the install line is `go get github.com/reubenmiller/go-c8y/v2/pkg/c8y/api@latest` (the module path alone has no package) and `go mod tidy` after the first import; a table of the packages you import next to the client; `Error.RetryAfter()` returns `(wait, ok)`; a `RetryNone` example; `IsLookupError` is true for any failure during a lookup and `NameNotFound` means no match.
* `pagination` package doc: a `ListAll` without `PageSize` asks for 2,000 items per page; `DateFrom` and `DateTo` are inclusive, are sent as RFC 3339 with the offset of the `time.Time` kept, and the keyset strategy relies on the inclusive bounds. The godoc of `Operations.Wait` has a recipe with `context.WithTimeout` for each operation in a loop.
* `docs/TESTING.md`: a fake `ListAll` with `pagination.NewIterator`, a failed call with `op.FailedWithStatus`, `api.ErrConflict` with `IgnoreConflict`, and what the stateful fake server offers. `docs/OBSERVABILITY.md`: retries log at Debug (the `retry` record with `attempt` and `wait`) and how to turn that on.
* The godoc of `Create` and `Update` of users, user groups and inventory roles lists the JSON keys the platform takes (decision Q5 (a): typed bodies come after v2.0.0 as additive fields).

### Fixed

* Fixed: `measurements.ListSeriesOptions` sent an unset `DateFrom` or `DateTo` as `0001-01-01T00:00:00Z`, because the tags had `omitzero` without `omitempty`, so a `ListSeries` call without dates got an empty answer. An unset date is not sent now, like in every other options struct (the scan of `pkg/c8y/api` found no other field with this mistake; `Revert` is sent on purpose). The platform documents both dates as required for the series request, so set both; the godoc says so. No migration needed; go-c8y-cli always sets both dates (defaults `-7d` and `0s`).
* Fixed: `notification2.Service.SubscribeStream` connected the client before it registered the listener of the stream, so a message which the platform sends right at connect (the redelivery of the unacknowledged messages) could be dropped. It registers the listener first now. `StreamClient` registers the listener too: call it before `client.Connect` for a client you connect yourself (a client connected earlier still works, but can miss messages sent at connect). The realtime streams are not affected: the platform sends nothing before the subscription. The fake server sends its queue at once on connect now (it waited 200 ms and hid the bug) and has `Notification2.Enqueue`.
* Fixed: an upload which was retried (after a 429, a 503 with Retry-After, or a retried 5xx with `RetryNonIdempotent`) failed with a seek or "reader is not seekable" error instead of being sent again. This hit every multipart upload with an `object` form field (`Binaries.Create`, event binaries, certificate revocation lists, application and microservice uploads) and every upload from a file path, a reader without Seek, or with progress reporting, and also the content of `Binaries.Update` and the event binary update. The HTTP client closes the readers after each attempt and cannot seek a plain form field. The SDK now opens a file path again for each attempt, rewinds readers which can seek (`io.ReadSeeker`, also with debug logging or `Progress`), and does not close them between attempts. An upload from a reader without Seek, or from a pipe or a device (a file path or an open file such as `os.Stdin`), cannot be read again: it is sent once and the result is the original response error (a 429 stays a 429) with `Retryable` false. No API changes; no migration needed. A caller who sends a one-shot reader and wants retries passes a reader which can seek (for example `bytes.NewReader`) or a `FilePath`.
* Fixed: `notification2.Service.RenewToken` took the lifetime of the old token in seconds as minutes, so a renewed token lived 60 times longer (a token of one hour became one of 60 hours) when `Options.ExpiresIn` was not set and the claims matched. It keeps the lifetime of the old token now. This changes the lifetime of renewed tokens; the platform takes whole minutes, so the value is rounded up and is one minute at the least. go-c8y-cli v3 always sets `ExpiresIn` (default 1440 minutes), so the CLI is not affected.
* Fixed: data race on the debug flags of `api.Client`. `SetDebug` and `SetDebugWithAuth` wrote the flags while the debug middleware, `HideSensitive` and the retry log read them without a lock. They are `atomic.Bool` now.

### Godoc, Examples and docs layout

Part 7h of the change `openspec/changes/docs-testing-and-auth` (round 7, the last part). It changes comments, documents, tests and examples. No exported identifier is added, renamed or removed, and no request changes. The CLI (go-c8y-cli v3) needs no code change.

* Docs: every doc comment of an exported declaration starts with its name (72 comments fixed, comment text only). `TestAPISurfaceRules_Docs` enforces it, with a negative fixture. A type may start with `A`, `An` or `The`.
* Docs: the code blocks of every package doc are type-checked by `tools/scripts/check-doc-snippets.sh`, which `task check-docs` and CI run. It found a loop in the package doc of `pkg/c8y/api` that did not compile when copied (`err` was not used), and a few more blocks, which are fixed. A block which is not Go starts with the line `// not Go`.
* Docs: every service field of `api.Client` has a one-line comment, grouped by area, and the dead `ContextService` lines are gone. `ClientOptions.Transport` says what the client does with a transport you give it (TLS settings, `Close`, middleware). `Client.Use`, `Iterator.Err`, the `devices` option aliases, `Result.HTTPStatus`, `op.IgnoreStatusCodes`, the `measurements` `Revert` option, the package docs of `artifact` and `spec`, and the README install section are corrected or extended.
* Examples: runnable `Example` functions, each with a hidden `TestExample` against the fake server, for devices, device groups, binaries, tenant options, user groups, microservices, identity, device registration, Notification 2.0 subscriptions and tokens, and remote access configurations. The README "Examples" list links them.
* Moved (documents): the maintainer documents are in `docs/maintainers/` now. Links in the README, the docs, the generated file headers and the openspec files follow. The status checklist of `docs/V2.md` is replaced by a link to the README feature list.
* Lint: `misspell` uses the US locale (`.golangci.yml`).

| Before | After |
|---|---|
| `docs/assessment.md` | `docs/maintainers/assessment.md` |
| `docs/V2_STABILIZATION_REVIEW.md` | `docs/maintainers/V2_STABILIZATION_REVIEW.md` |
| `docs/API_GEN.md` | `docs/maintainers/API_GEN.md` |
| `docs/API_GEN_DECISIONS.md` | `docs/maintainers/API_GEN_DECISIONS.md` |
| `docs/FAKESERVER_COVERAGE.md` | `docs/maintainers/FAKESERVER_COVERAGE.md` (`TestFakeServerCoverage` writes the new path) |
| `docs/IMPLEMENTATION_PATTERNS.md` | `docs/maintainers/IMPLEMENTATION_PATTERNS.md` |

### Auth constructors, testing guide and request template

Part 7g of the change `openspec/changes/docs-testing-and-auth` (round 7, question Q4 answered (a)). All of it is additive, except one log message that is no longer written for a local test server.

* New (additive): `authentication.Password`, `Basic`, `Bearer`, `Certificate` and `FromTokenSource`. Each returns an `AuthOptions` for `ClientOptions.Auth`, so one call sets one kind of auth. `Password` and `Certificate` leave `AuthType` unset (the client exchanges the credentials for a token), `Basic` sets `AuthTypeBasic` (no token request), `Bearer` and `FromTokenSource` set `AuthTypeBearer`. The README "Configuration" section has a table.
* New (additive): `api.RequestTemplate{Method, Path}` and `api.RequestTemplateFromContext`. Every request of the SDK carries its method and its path template (for example `GET /alarm/alarms/{id}`, placeholders not filled in) on the context of its `*http.Request`, so an `api.Middleware` can label or time a request. A request of `Client.Request` carries the path of `RequestOptions.Path`, without the query and without the host of a full URL. A context of no SDK request returns the zero value and `false`.
* Changed (log): the client no longer logs "Using sensitive credentials in HTTP mode is not secure" for a request to `localhost` or a loopback IP address (127.0.0.0/8, `::1`), where a test server listens. Any other `http://` host still gets the message, once per client, at INFO level. Other messages of the HTTP layer are unchanged. The CLI hides this message already.
* Docs: new `docs/TESTING.md` (how to test code that uses the SDK: an interface you define, `httptest`, a `RoundTripper`, dry run and mock responses; its code blocks build in `task check-docs`, and the `httptest` recipe runs as `Example_testingWithHTTPTest`) and `docs/OBSERVABILITY.md` (middleware that labels requests with the template, the attributes of the debug records, a trace header with `WithRequestHook`). `docs/OFFLINE_TESTING.md` says in its first line that it is for SDK contributors. `docs/V2.md` no longer marks OAuth2 and token renewal as planned.
* Examples: `examples/oauth2-client-credentials` (a `clientcredentials.Config` as the token source, with `-dry-run`) and `examples/tfa-login` (a TOTP code read from stdin), each its own module. `examples/certificate-login` uses `authentication.Certificate`.
* Tests: a request test per constructor (Basic sends one request with a Basic header, Password sends the token request first, Bearer and a token source send the bearer token), the loopback hosts and the remote host of the plain HTTP message, and the request template in a middleware for `Alarms.Get`, `Alarms.List`, `Binaries.Download` and `Client.Request`.

| Before | After |
|---|---|
| `authentication.AuthOptions{Tenant: t, Username: u, Password: p, AuthType: []authentication.AuthType{authentication.AuthTypeBasic}}` | `authentication.Basic(t, u, p)` (optional, the literal still works) |
| `authentication.AuthOptions{Tenant: t, Username: u, Password: p}` | `authentication.Password(t, u, p)` |
| `authentication.AuthOptions{Token: tok, AuthType: []authentication.AuthType{authentication.AuthTypeBearer}}` | `authentication.Bearer(tok)` |
| `authentication.AuthOptions{Certificate: c, CertificateKey: k}` | `authentication.Certificate(c, k)` |
| `authentication.AuthOptions{TokenSource: ts}` | `authentication.FromTokenSource(ts)` (also sets `AuthTypeBearer`) |
| a test that expects the "Using sensitive credentials in HTTP mode" record from an `httptest.NewServer` URL | none: the record is not written for a loopback host; use a non-loopback `http://` host (for example through a `RoundTripper`) to see it |

### Notification 2.0: a rejected subscription ends the stream

Part 7f of the change `openspec/changes/operations-and-streams` (round 7, question Q4 answered (a)).

* **Breaking** (behavior fix): the Notification 2.0 client no longer reconnects forever after the platform rejected the subscription. A websocket upgrade answered with a 4xx status other than 408 and 429, or a token renewal that fails with such a status (the subscription or the user is gone), stops the client. A stream of `SubscribeStream` that used to hang now yields an error for which `errors.Is(err, notification2.ErrSubscriptionRejected)` is true, once, and ends. Network errors, timeouts, certificate errors and 5xx responses keep the retry with a back-off.
* New: `notification2.ErrSubscriptionRejected`, `Client.Err()` (why the client stopped; nil while it runs and after a `Close` by the caller), `Client.Done()` and `Client.Logger()`. `notification2.NewStream` reports `Client.Err()` when the client stops, so every stream built on a client ends with the reason.
* New: `api/notification2.StreamClient(ctx, client, stream.Options)` streams a client that the caller created with `CreateClient` and connected (for example under a dry-run context, or with its own connector). It sends no request. `SubscribeStream` is `CreateClient`, `ConnectContext` and `StreamClient`; its dry run is unchanged.
* Tests: a fake server that drops the connection and then rejects the token renewal (404) or the upgrade (403), 503 upgrades that keep retrying, `StreamClient` with a caller-connected client, the unchanged dry run, and goroutine baseline checks, all with `-race`. The fake server has `Notification2.FailUpgrades`, `FailTokens` and `SetTokenLifetime`.
* Docs: the godoc of `ErrSubscriptionRejected`, `Client.Err`, `Client.Done` and `StreamClient`, the package doc of `pkg/c8y/notification2`, and the README streams section.

| Before | After |
|---|---|
| A stream whose subscription was deleted or whose upgrade was refused retried forever and `Items` never ended | `Items` yields an error that wraps `notification2.ErrSubscriptionRejected` once; create the subscription again and use a new client |
| Own forwarder around `notification2.NewStream` for a connected client | `notification2.StreamClient(ctx, nc, stream.Options{})` |

### Wait, Count and GetOrCreate

Part 7e of the change `openspec/changes/operations-and-streams` (round 7, question Q4 answered (a)). Everything here is new API; no request of an existing method changes. The CLI (go-c8y-cli v3) needs no code change.

* New: `Operations.Wait(ctx, id, operations.WaitOptions{})` reads an operation until it has one of the wanted statuses (SUCCESSFUL by default). The wait starts at `Interval` (1 s) and doubles up to `MaxInterval` (10 s); the context is the only deadline. An operation which ends in a terminal status that was not wanted gives a `*operations.WaitError` (with the operation and the failure reason), and `errors.Is(err, operations.ErrFailed)` is true for FAILED. A temporary read error is repeated, any other read error ends the wait, and a dry run sends one `GET`. Under deferred execution it sends nothing and returns the prepared `GET`; `Execute` runs the wait. `types.OperationStatus.IsTerminal()` is true for SUCCESSFUL and FAILED.
* New: `Count(ctx, CountOptions)` for events, measurements and operations (`CountOptions` is an alias of `ListOptions`). It sends the list request with `pageSize=1&withTotalPages=true` (no `currentPage`, and no `revert` for measurements), which is the request of the `c8y ... assert count` commands, and returns `statistics.totalPages`. A response without it fails with `core.ErrNoTotal`, not with 0.
* New: `GetOrCreate(ctx, ref, CreateOptions)` for agents, device groups, device profiles and smart groups. The lookup is scoped to the kind of resource (a device named like the group is not returned) and a missing resource is created with the defaults of the service's `Create`. The result has `Meta["found"]` and `Status` Created, as `managedobjects.GetOrCreate` has. Two callers which use the same name at the same time can both create one. There is no `Upsert` for the inventory family yet.
* Docs: the "Wait for an operation" and "Device agent" sections of the operations package doc (subscribe first, list the PENDING operations, handle each id once, report with a context a cancel does not end), the operations example (create, update, `Wait`), `docs/API_DESIGN.md` (which services have `GetOrCreate`), the README.
* Tests: `Wait` against a scripted server (PENDING, EXECUTING, SUCCESSFUL; FAILED with a reason; a status that was passed; a 503 and a 404 in the middle; a context that ends; a dry run), the request of every `Count` and the missing `statistics`, `GetOrCreate` of the four services against the fake server (created with the defaults, found the second time, a device with the same name is not returned, an `ext:` reference fails before a request).

There is nothing to migrate. Replace your own poll loops and `pageSize=1` requests when you like:

| Before | After |
|---|---|
| a loop of `Operations.Get` until `Status()` is terminal | `Operations.Wait(ctx, id, operations.WaitOptions{})` |
| `Events.List(ctx, events.ListOptions{..., PaginationOptions: pagination.PaginationOptions{PageSize: 1, WithTotalPages: true}})` and `Meta.TotalPages()` | `Events.Count(ctx, events.CountOptions{...})` |
| `DeviceGroups.Get(ctx, "name:x")` and `Create` when it is not found | `DeviceGroups.GetOrCreate(ctx, "name:x", devicegroups.CreateOptions{Name: "x"})` |

### Names, enums and field types

Part 7c of the change `openspec/changes/names-types-and-surface` (round 7, question Q3 answered (a)). Names, enums and field types freeze at v2.0.0, so the leftovers are fixed now. Every request is byte-identical to the request before the change (dry-run and httptest tests pin them).

* **Breaking** (rename): `Applications.Versions.ListByVersion` and `ListByTag` return one version, so they are `GetByVersion` and `GetByTag` (with `GetByVersionOptions` and `GetByTagOptions`). A method named `List...` reads a page.
* **Breaking** (rename): a write on many items in one request is `<Verb>Many`: `DeleteList` of alarms, events, measurements and operations is `DeleteMany`, `Alarms.UpdateList` is `UpdateMany`, `Measurements.CreateList` and `TrustedCertificates.CreateMultiple` are `CreateMany`, each with its `...ManyOptions`. `*Bulk` stays for the platform's bulk endpoints.
* **Breaking** (types): `Application.Type()` returns `types.ApplicationType`, `BulkOperation.Status()` and `GeneralStatus()` return the typed enums, and so do `Microservice.Type()`, `UIPlugin.Type()`, `Deployment.Status()`, `DeploymentTargetState.Status()`, `TrustedCertificate.Status()`, `DeviceRequest.Status()` and `RemoteAccessCredentials.Type()`. A getter named `Status`, `Severity` or `Type` that still returns `string` is a free-form property (`ManagedObject.Type()`).
* **Breaking** (types): new `types.ApplicationAvailability` (MARKET, PRIVATE and SHARED) and `types.MeasurementAggregationFunction`. The option fields `applications.ListOptions.Type` and `ui/plugins.ListOptions.Type` are `[]types.ApplicationType` (sent as one comma-separated value), the `Availability` fields of the list, `DeployHostedOptions` and `microservices.DeployOptions` are `types.ApplicationAvailability`, `registration.RegisterOptions.AuthType` is `types.BulkRegistrationAuthType` and `measurements.ListSeriesOptions.AggregationFunction` is `[]types.MeasurementAggregationFunction`. A string literal still compiles; a `string` variable needs a conversion.
* **Breaking** (removed): `registration.AuthTypeBasic`, `registration.AuthTypeCertificates`, `plugins.ApplicationTypeHosted` and the variables `applications.TypeMicroservice` and `applications.TypeHosted`. Use the constants of package `types`.
* **Breaking** (types): `notification2.CreateTokenOptions.ExpiresIn` (a `time.Duration`, sent as whole minutes rounded up) replaces `ExpiresInMinutes`, and `notification2.MinTokenMinutes` is gone. `devicestatistics.ListMonthlyOptions.Date` (and `ListDailyOptions.Date`) is a `time.Time`, sent as its own calendar day `2006-01-02`; a zero `Date` fails before the request with `ErrEmptyID` (a `Date` of "" sent `.../monthly/` before).
* **Breaking** (shape): `restrictedroles.Options` is `restrictedroles.ListOptions`. `RemoteAccess.Configurations.Detect(ctx, device, opt)` takes the device as a parameter, and `DetectOptions.ManagedObjectID` is gone.
* Not breaking: the options parameter of the 58 methods that called it `opts` (`ListAll`, `identity.Search`, `versions.Create`, `WriteBanner`, `PollEnroll`, `SubscribeStream`, `UpdatePassword`) is `opt` in the godoc.
* New (additive): `managedobjects.ListAllByCursor`, the shared body of the `ListAll` of managed objects, devices, agents, device groups, device profiles and smart groups (the six copies read the same cursor logic). Their requests are unchanged, and the parallel offset pages (`PaginationOptions.Concurrency` > 1) each keep their own options.
* Tests: `TestAPISurfaceRules` rejects a method that ends in `List` other than `List`, a `List...` method that reads one item, an options parameter that is not named `opt`, and a `jsonmodels` getter named `Status`, `Severity`, `Type` or `GeneralStatus` that returns `string` without a reason; the typed option fields are pinned. New request tests for the collection verbs (the `DeleteMany` of alarms, events, measurements and operations, and `Measurements.CreateMany` with two measurements send the bytes of the old methods), the typed filters, `ExpiresIn` (90 seconds sends 2 minutes, 0 sends none) and `Date` (a time at UTC+13 near midnight keeps its day; zero fails).
* Docs: `docs/API_DESIGN.md` R1, R5, R6 and R7, the godoc of every renamed method and retyped field, and the examples that set `ExpiresInMinutes` or the aggregation functions.

| Before | After |
|---|---|
| `Applications.Versions.ListByVersion(ctx, id, v, versions.ListByVersionOptions{})` | `Applications.Versions.GetByVersion(ctx, id, v, versions.GetByVersionOptions{})` |
| `Applications.Versions.ListByTag(ctx, id, tag, versions.ListByTagOptions{})` | `Applications.Versions.GetByTag(ctx, id, tag, versions.GetByTagOptions{})` |
| `Alarms.DeleteList(ctx, alarms.DeleteListOptions{...})` (also events, measurements, operations) | `Alarms.DeleteMany(ctx, alarms.DeleteManyOptions{...})` |
| `Alarms.UpdateList(ctx, alarms.UpdateListOptions{...})` | `Alarms.UpdateMany(ctx, alarms.UpdateManyOptions{...})` |
| `Measurements.CreateList(ctx, measurements.CreateListOptions{...})` | `Measurements.CreateMany(ctx, measurements.CreateManyOptions{...})` |
| `TrustedCertificates.CreateMultiple(ctx, trustedcertificates.CreateMultipleOptions{...})` | `TrustedCertificates.CreateMany(ctx, trustedcertificates.CreateManyOptions{...})` |
| `app.Type() == "HOSTED"` (a `string`) | `app.Type() == types.ApplicationTypeHosted` (an untyped constant still compiles) |
| `applications.ListOptions{Type: "EXTERNAL,HOSTED"}` | `applications.ListOptions{Type: []types.ApplicationType{types.ApplicationTypeExternal, types.ApplicationTypeHosted}}` |
| `applications.ListOptions{Type: applications.TypeHosted}` | `applications.ListOptions{Type: []types.ApplicationType{types.ApplicationTypeHosted}}` |
| `plugins.ApplicationTypeHosted` | `types.ApplicationTypeHosted` (a `string(...)` conversion in the body of a `plugins.Plugin`) |
| `Availability: s` with `s` a `string` | `Availability: types.ApplicationAvailability(s)` |
| `registration.RegisterOptions{AuthType: registration.AuthTypeBasic}` | `registration.RegisterOptions{AuthType: types.BulkRegistrationAuthTypeBasic}` |
| `AggregationFunction: []string{"min"}` | `AggregationFunction: []types.MeasurementAggregationFunction{types.MeasurementAggregationMin}` |
| `notification2.CreateTokenOptions{ExpiresInMinutes: 30}` | `notification2.CreateTokenOptions{ExpiresIn: 30 * time.Minute}` |
| `notification2.MinTokenMinutes` | removed (the minimum is one minute) |
| `devicestatistics.ListMonthlyOptions{Date: "2026-03-01"}` | `devicestatistics.ListMonthlyOptions{Date: time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)}` |
| `restrictedroles.Options{}` | `restrictedroles.ListOptions{}` |
| `Configurations.Detect(ctx, configurations.DetectOptions{ManagedObjectID: dev, Name: n})` | `Configurations.Detect(ctx, dev, configurations.DetectOptions{Name: n})` |

### Removals and additive helpers

Part 7d of the change `openspec/changes/names-types-and-surface` (round 7). Symbols with no supported use are removed before v2.0.0 (the SDK, the examples and go-c8y-cli use none of them), and three helpers are added.

* **Breaking** (removed): the v1 measurement builders of package `model`: `SimpleMeasurementOptions`, `MeasurementRepresentation`, `MeasurementRepresentationCollection`, `ValueFragmentType`, `ValueFragmentSeries` and `ErrInvalidMeasurementValueType`. Use `model.MeasurementValue` or `model.Series(...).Value(...)` in the `Fragments` of `measurements.CreateOptions`.
* **Breaking** (removed): `api.DecodeJSONBytes`, `api.DecodeJSONFile` and `api.DecodeJSONReader`. Use `json.NewDecoder` with `UseNumber()`, or `jsondoc.New` to read a document with gjson paths.
* **Breaking** (removed): the request statistics `api.StatsMap`, `api.NewStatsMap`, `api.CountRequests` and `api.CountByMethodAndPath`. Count requests with your own `api.Middleware` (see `examples/pipeline`).
* **Breaking** (removed): `notification2.ActionType` and its values `ActionTypeCreate`, `ActionTypeUpdate` and `ActionTypeDelete`. Use `stream.ActionCreate`, `stream.ActionUpdate` and `stream.ActionDelete`.
* **Breaking** (removed): `api.NewBasicAuthString`, `api.KeyringName` and `api.HeaderAuthorization` are no longer exported. For a Basic header use `req.SetBasicAuth(tenant+"/"+user, password)`; the other two have no use outside the client.
* New (additive): `model.MeasurementFragment` with `model.MeasurementValue(fragment, series, value, unit)` and `model.Series(fragment).Value(series, value, unit)`. It is a `model.Fragment`, marshals to `{"<series>":{"value":v,"unit":"u"}}`, leaves out an empty unit, and a NaN or infinite value fails the create before the request (`Retryable` is false).
* New (additive): `jsondoc.JSONDoc.String` and `LogValue`, so `fmt.Println(alarm)` prints the JSON of any `jsonmodels` view and a `slog.JSONHandler` writes it as an embedded object. Before, `%v` of a view printed a list of byte numbers.
* New (additive): `stream.ActionCreate`, `stream.ActionUpdate` and `stream.ActionDelete` (untyped constants) for `stream.Options.Actions` and for the `Action` of a realtime or Notification 2.0 message.
* Docs: `RequestOptions.Body` says which values it takes, `core.NewError` and the `NewCachedTransport` doc no longer describe resty (the cache doc shows `ClientOptions.Transport`), and `SetDebug`, `SetDebugWithAuth`, `SetBaseURL` and `DefaultBrowserOpen` say what they are for. The README, the measurements package doc and `examples/create-measurement` use the new builder.

| Before | After |
|---|---|
| `model.Frag("c8y_Temperature", map[string]any{"T": map[string]any{"value": 21.5, "unit": "C"}})` (still compiles) | `model.MeasurementValue("c8y_Temperature", "T", 21.5, "C")` |
| `model.MeasurementRepresentation{...}`, `model.SimpleMeasurementOptions{...}` | `measurements.CreateOptions{Fragments: []model.Fragment{model.MeasurementValue(...)}}` |
| `api.DecodeJSONBytes(b, &v)` | `d := json.NewDecoder(bytes.NewReader(b)); d.UseNumber(); d.Decode(&v)` |
| `stats := api.NewStatsMap(); client.Use(api.CountByMethodAndPath(stats))` | `client.Use(yourMiddleware)` (an `api.Middleware` that counts `r.Method` and `r.URL.Path`) |
| `client.Use(api.CountRequests(&n))` | `client.Use(yourMiddleware)` with `atomic.AddInt64(&n, 1)` |
| `notification2.ActionTypeCreate` | `stream.ActionCreate` |
| `api.NewBasicAuthString(tenant, user, password)` | `"Basic " + base64.StdEncoding.EncodeToString([]byte(tenant + "/" + user + ":" + password))` |

### Totals, retry options and the debug log

Part 7b of the change `openspec/changes/archive/2026-12-08-result-semantics` (round 7, question Q2 answered (b)). `Meta.TotalPages()` returned 0 when the server sent no total, and the iterator returned -1, so a caller could not tell a missing total from an empty collection. `RetryOptions{}` sent every request once while every other zero value meant the default, and a `Retry-After` of an hour was waited for. The debug output went to standard error whatever the Logger was.

* **Breaking** (API): `Meta.TotalElements()`, `Meta.TotalPages()`, `Iterator.TotalCount()` and `Iterator.TotalPages()` return `(int64, bool)`; `ok` is false when the server did not send the total (the iterator: until `Preview` or a page with the total was read). The iterator no longer returns -1.
* **Breaking** (semantics): `RetryOptions.Count` 0 means the default (3 retries), like every other field. New constant `api.RetryNone` (-1; any negative `Count`) sends every request once. `RetryOptions{}` and `RetryOptions{WaitMin: ...}` now retry.
* **Breaking** (behavior): new field `RetryOptions.RetryAfterMax` (0 means 2 minutes, negative means no cap). A 429 or 503 whose `Retry-After` is longer is not retried: the call returns the response at once, and `Error.RetryAfter()` tells the wait. Before, the client waited for any `Retry-After`.
* **Breaking** (output): `ClientOptions.Debug` logs through `Client.Logger()` at `slog.LevelDebug`: the records `request` and `response` with the attributes `method`, `path`, `status`, `duration`, `attempt` and `request_id`, the headers and the body (redacted as before), and the record `retry` with `wait`. The handler must accept debug level to print them. Nothing is written to standard error, except with `Debug` and no `Logger`, which uses a text handler at debug level on standard error. The text format of the old output is gone.
* Docs: the field docs of `RetryOptions`, `ClientOptions.Timeout` (no default; use a context deadline), `ClientOptions.Debug` and `ClientOptions.Logger`; the godoc of the totals; `docs/API_DESIGN.md` ("Collection Results", "Retry and Idempotency"), README, the examples.
* Tests: totals with and without a total in the page and before the first page of an iterator, `RetryOptions` zero value, `RetryNone` and a negative count, `RetryAfterMax` (an hour is returned at once, no cap waits), and the debug records captured with a `slog` handler. Tests which used `RetryOptions{}` or `Count: 0` for "no retry" use `api.RetryNone`.

| Before | After |
|---|---|
| `n := result.Meta.TotalPages()` (0 when missing) | `n, ok := result.Meta.TotalPages()`; use `n, _ :=` to keep 0 for a missing total |
| `n := result.Meta.TotalElements()` | `n, ok := result.Meta.TotalElements()` |
| `it.TotalCount() == -1` (not known yet) | `n, ok := it.TotalCount()`; `!ok` means not known |
| `it.TotalPages()` | `n, ok := it.TotalPages()` |
| `Retry: &api.RetryOptions{}` or `Count: 0` sent every request once | `Retry: &api.RetryOptions{Count: api.RetryNone}`; `RetryOptions{}` retries 3 times |
| the client waited for any `Retry-After` | it waits up to 2 minutes; `RetryAfterMax: -1` waits for any |
| `Debug: true` printed `~~~ REQUEST ~~~` blocks on standard error | records at debug level through the Logger (give it a handler with `slog.LevelDebug`) |

### Empty ids and one retry answer

Part 7a of the change `openspec/changes/archive/2026-12-08-result-semantics` (round 7, question Q1 answered (a)). A service method called with an empty id built a request for the collection URL: `Events.Delete(ctx, "", ...)` deleted every event the filters did not exclude, and `Alarms.Get(ctx, "", ...)` listed the alarms. `Result.Retryable` said that a POST which failed with a 500 could be sent again, which can create a second event, alarm or operation. The `op` helpers decided by searching the text of the error for "500" or "conflict".

* **Breaking** (behavior): a call with an empty or blank path parameter, or with a path which still holds an unresolved `{name}` placeholder, fails before anything is built or reported to a dry-run handler. `Err` satisfies `errors.Is(err, api.ErrEmptyID)`, `Status` is `op.StatusFailed` and `Retryable` is false, in a dry run and with deferred execution too. `{tenantId}` is exempt (the client fills it). The resolvers' "empty ... reference" errors wrap `api.ErrEmptyID` too; the text of a few changed from "identifier cannot be empty" and similar to "empty identifier".
* **Breaking** (behavior): `Result.Retryable` means that sending the same request again is safe and may succeed: a temporary error of an idempotent request (GET, PUT, DELETE), or of any request the server did not process (429, 503 with `Retry-After`, an open circuit, a refused connection or an unknown host). A POST or PATCH which failed with a 500, a 502, a plain 503 or a timeout is no longer `Retryable`. `api.IsTemporary(err)` keeps the plain classification. A failure before the request (a lookup, a marshal) is unchanged.
* **Breaking** (behavior): `op.TryGetOrCreate` and the upserts classify errors by type. They no longer match "500", "timeout" or "conflict" in the text of the error, so a 404 whose message holds "500" is not retried. A failed create or update step is `Retryable` only when the server did not process the request, so `TryGetOrCreate` does not send a create again after a 500. A lookup is retried on `api.IsTemporary`, a conflict is `errors.Is(err, api.ErrConflict)`.
* New: `api.ErrEmptyID` (`core.ErrEmptyID`).
* Tests: `TestEmptyIDFailsBeforeRequest` (every id-taking method with `""` and `" "`, its exception table holds only `permanent:` entries), `TestEmptyID_Scenarios`, the `validate` and `retryrule.Resendable` unit tests, `TestRetryable_MethodByFailure` (method by status), `TestRetryable_Network`, and the `op` classification tests.
* Docs: the field docs of `Result.Retryable` and `Idempotent`, `docs/API_DESIGN.md` (R10, "Result Type", "Retry and Idempotency", with an example for an update and a paragraph for a create), README.

| Before | After |
|---|---|
| `Events.Delete(ctx, "", ...)` sent `DELETE /event/events` | `Err` with `errors.Is(err, api.ErrEmptyID)`, nothing sent, nothing reported in a dry run |
| `Alarms.Get(ctx, " ", ...)` sent a request for the collection | the same error, nothing sent |
| `Binaries.Download(ctx, "", ...)`, `Events.Binaries.Download` and `Applications.DownloadBinary` with an empty id sent the request | the same error, nothing sent |
| `ManagedObjects.Delete(ctx, "", ...)` failed with the text "empty managedobject reference" | the same text, and `errors.Is(err, api.ErrEmptyID)` is true |
| `Events.Create` failed with a 500: `result.Retryable == true` | `false`: the event may exist. Look it up first, or use `GetOrCreate` where there is one |
| `Events.Create` failed with a 503 with `Retry-After`, a 429, an open circuit or a refused connection: `Retryable == true` | unchanged: the server did not process the request |
| `Events.Create` failed with a timeout: `Retryable == true` | `false` (`api.IsTemporary(result.Err)` is still true) |
| `Operations.Update` (PUT) or any GET failed with a 5xx or a timeout: `Retryable == true` | unchanged |
| `op.TryGetOrCreate` sent a create again after a 500 | the create is sent once; after a 503 with `Retry-After` it is sent again |
| a lookup error whose text held "500" was retried by the `op` helpers | not retried unless `api.IsTemporary` is true; never after the context of the call ended |

### Dry run without a real upload

Part 6b of the change `openspec/changes/archive/2026-12-07-query-filter-residue` (round 6, question Q1 answered (b)). `repoitem.UploadAndSetURL` sent its upload with a context that turned the dry run off, so a dry run of `Configuration.Update` with a `File`, and of `Configuration.Create` and `Firmware.Items.Create` with a `Body` and a `File`, created a binary in the tenant that nothing linked. `TestDryRunSendsNothing` did not see the two creates, because it called them without a `Body`.

* **Breaking** (behavior): in a dry run, `Configuration.Update` with a `File`, `Configuration.Create` and `Firmware.Items.Create` with a `Body` and a `File`, and `ManagedObjects.CreateWithBinary` report the upload (`POST /inventory/binaries`) to the dry-run handler and do not send it. The body of the item gets the placeholder url `{host}/inventory/binaries/{id}` (`CreateWithBinary` wrote an empty url), and the binary is not linked, so no child-addition request is reported, with mock responses too (`CreateWithBinary` reported a link to the mock binary then). Outside a dry run nothing changes: one upload, not passed to the request approver.
* Tests: `TestDryRunSendsNothing` gives a `Body` to the options of every method it calls, so the `Body` plus `File` paths are probed, and the `dryRunExceptions` entry of `Configuration.Update` is gone; `TestDryRunUpload_ReportsTheUploadAndSendsNothing` and `TestRealUploadAndWrite_UploadsOnceWithoutApprovingTheUpload` cover the four methods.
* Docs: the godoc of the three `File` fields and of `UploadAndSetURL`, and `docs/API_DESIGN.md` (dry run). The spec "Dry run is pure" names the upload-then-write methods.

| Before | After |
|---|---|
| a dry run of `Configuration.Update(ctx, id, UpdateOptions{File: f})` created a binary in the tenant and reported `PUT` and the child-addition `POST` with the real url | the handler gets `POST /inventory/binaries` and the `PUT` with the url `{host}/inventory/binaries/{id}`; nothing is sent or created, and no link is reported |
| a dry run of `Configuration.Create` or `Firmware.Items.Create` with a `Body` and a `File` created a binary and reported the `POST` | the upload is reported too, the `POST` has the placeholder url, nothing is sent |
| a dry run of `ManagedObjects.CreateWithBinary` with `SetURLField` wrote an empty url | the url is `{host}/inventory/binaries/{id}` |
| a dry run of `ManagedObjects.CreateWithBinary` with mock responses and `AddChildAddition` reported a child-addition request for the mock binary (`Meta["binaryID"]` set) | no link is reported and `Meta` has no `binaryID` |

### Query filter residue

Part 6a of the change `openspec/changes/archive/2026-12-07-query-filter-residue` (round 6). Part 5f of round 5 fixed `Agents.List`, `ManagedObjects.List` and `Count`, and `Devices.List`; the checks of round 6 found the lists that still sent a filter next to a query, and measured the two child filters. The live matrix now has the objects D (a child addition of A) and E (a child asset of B), a control request without a query for every selective filter, and the candidate query-language conditions of the child filters. The platform ignores `childAdditionId` and `childAssetId` next to `q` and next to `query`, and no condition on the child references matches, so they are rejected like `ChildDeviceID`. go-c8y-cli v3 never combines them with a query, so its requests do not change.

* **Breaking** (behavior): `Devices.Find` with a `Query` folds `Type` and `FragmentType` into it and sends no `type` or `fragmentType` parameter; before, the platform dropped them. It fails when `IDs` is set with a `Query`, without a request. Without a `Query` nothing changes.
* **Breaking** (behavior): `DeviceGroups.List`, `DeviceProfiles.List` and `SmartGroups.List` (and `ListAll`) with a `Query` fold `Type` and `FragmentType` into it; before, the platform dropped them. Without a `Query` nothing changes.
* **Breaking** (behavior): `ManagedObjects.List`, `ListAll` and `Count` with `Query` or `DeviceQuery` fail when `ChildAdditionID` or `ChildAssetID` is set, without a request (`Retryable == false`); before, the platform dropped the filter and returned every object that matches the query.

| Before | After |
|---|---|
| `Devices.Find(ctx, devices.FindOptions{Query: q, Type: "t"})` returned devices of any type | only the devices of type `t` that match `q` |
| `Devices.Find(ctx, devices.FindOptions{Query: q, IDs: ids})` returned every device that matches `q` | `Err` naming `IDs` and `Query`, no request; drop the query or use `ManagedObjects.List` with `IDs` |
| `DeviceGroups.List(ctx, devicegroups.ListOptions{Query: q, FragmentType: "f"})` (also profiles and smart groups, with `Type`) ignored the filter | only the objects with fragment `f` that match `q` |
| `ManagedObjects.List(ctx, ListOptions{DeviceQuery: q, ChildAssetID: id})` returned every object that matches `q` | `Err` naming `ChildAssetID` and `DeviceQuery`, no request; send the filter without a query |

* CI: the matrix test writes its table to the GitHub step summary (`testcore.StepSummary`), and the second matrix run of the `test-live` job is gone: the job ran the test twice and created five more objects in the shared tenant each time.
* Tests: `TestLive_InventoryQueryMatrix` has control rows and asserts the child filters and the candidate conditions; the offline tests `TestDevicesFind_FoldsFiltersIntoQuery`, `TestDevicesFind_RejectsIDsWithQuery`, `TestGroupLists_FoldTypeAndFragmentTypeIntoQuery` and the extended `TestManagedObjectsList_RejectsFiltersThePlatformIgnoresWithQuery` cover the requests; `TestAPISurfaceRules` fails on an options type that combines a query with a filter and does not use `inventoryfold`.
* Docs: the godoc of `FindOptions`, the group-like `ListOptions` and the two child fields, the package comment of `inventoryfold`, and `docs/API_DESIGN.md` (inventory family, with the table of what each method does).

### Doc comments on every exported identifier

Part 5g of the change `openspec/changes/archive/2026-12-07-followup-fixes` (round 5, B4). Docs only: no signature, default or behavior changes, so there is no migration table.

* Docs: 167 exported types, functions and methods and 85 exported vars and consts of the public packages had no doc comment (the count of the review was 168 and 76; the second group now counts every member of a group, and a trailing comment is not a doc comment). Each one has a comment which says what it does for a caller. The doc comment of `SetBaseURL` was on the unexported `registerMiddleware`; it is back on `SetBaseURL`.
* Tests: `TestAPISurfaceRules_Docs` covers every public directory (not only `model`, `jsonmodels` and `jsondoc`) and also vars and consts; its allow-list is gone, so a new undocumented exported identifier fails the test and names it. `TestAPISurfaceRules_DocsAreFound` has a negative fixture for every kind (type, function, method, var, const, group, unexported and internal). `TestExceptionTablesArePermanent` checks that every exception table (shape, status, dry run, upload, query, surface and names) holds only `permanent:` entries.
* Docs: `docs/API_DESIGN.md` (the doc rule has no table; R7 says that the four methods without a `ref` have three reasons) and the README.

### Inventory filters together with a query

Part 5f of the change `openspec/changes/archive/2026-12-07-followup-fixes` (round 5). The live matrix `TestLive_InventoryQueryMatrix` sent every inventory list filter together with `q` and with `query` to a real tenant: `type`, `fragmentType`, `owner`, `childDeviceId` and `ids` are ignored, `text` and `onlyRoots` are applied. A list used to send the ignored ones anyway and return too many objects. go-c8y-cli v3 never combines them, so it is unchanged.

* **Breaking** (behavior): `Agents.List` and `ListAll` with a `Query` fold `Type` and `FragmentType` into it (`(type eq 'x') and has(f)`) and send no `type` or `fragmentType` parameter; before, the platform dropped them.
* **Breaking** (behavior): `ManagedObjects.List`, `ListAll` and `Count` with `Query` or `DeviceQuery` fold `Type`, `FragmentType` and `Owner` into each query that is set. `IDs` and `ChildDeviceID` cannot be expressed in the query language: with `Query` or `DeviceQuery` set the call fails with an error that names both fields (`Retryable == false`) and sends no request. `Text` and `OnlyRoots` are sent as they are.
* **Breaking** (behavior): `Devices.List` and `ListAll` fail when `IDs` is set (they always send `q`, which makes the platform drop `ids`), without a request. Use `ManagedObjects.List` with `IDs`.
* `Devices.ListOptions.Text` stays: the platform applies `text` together with `q` (asserted by the live test), and the godoc says the full-text index is asynchronous.

| Before | After |
|---|---|
| `Agents.List(ctx, agents.ListOptions{Query: q, Type: "t"})` returned every agent that matches `q` (type dropped) | only the agents of type `t` that match `q` |
| `ManagedObjects.List(ctx, ListOptions{DeviceQuery: q, Type: "t", Owner: "u"})` returned objects of any type and owner | only objects of type `t` and owner `u` that match `q` |
| `ManagedObjects.List(ctx, ListOptions{DeviceQuery: q, IDs: ids})` returned every object that matches `q` | `Err` naming `IDs` and `DeviceQuery`, no request; drop the query or put the condition into it |
| `Devices.List(ctx, devices.ListOptions{IDs: ids})` returned every device | `Err` naming `IDs` and `Query`, no request; use `ManagedObjects.List(ctx, managedobjects.ListOptions{IDs: ids})` |

* Tests: `TestLive_InventoryQueryMatrix` asserts all 14 outcomes and the folded forms (test-live job only); the offline tests `TestAgentsList_FoldsTypeAndFragmentTypeIntoQuery`, `TestManagedObjectsListAndCount_FoldFiltersIntoQuery`, `TestManagedObjectsList_RejectsFiltersThePlatformIgnoresWithQuery` and `TestDevicesList_RejectsIDs` cover the requests.
* Docs: the options godoc of the three lists and `docs/API_DESIGN.md` (inventory family).

### Compile cost (fewer methods on Result)

Part 5b of the change `openspec/changes/archive/2026-12-07-compile-cost` (round 5, the maintainer's answer to Q4 is option c). Go compiles every method of `op.Result[T]` for each of its over a hundred instantiations in every package that uses the SDK, so each method removed saves about 131 functions per importing package. go-c8y-cli v3 is updated in the same round (six call sites) and prints the same output.

* **Breaking**: `Result.IsError()` and `Result.IsNotFound()` are removed. `IsError` was `Err != nil || Status == StatusFailed`, and since the honest failures of PR 5d every failed result has `Err` set, so `r.Err != nil` is the same answer. `IsNotFound` only looked at `HTTPStatus == 404`; `api.IsNotFound(r.Err)` also matches a not-found lookup error (a name or external id which matches nothing), and is the one answer to the question.
* **Breaking**: `Result.IsSuccess()`, `IsDeferred()`, `IgnoreStatusCodes(codes...)` and `Seq()` are the package functions `op.IsSuccess(r)`, `op.IsDeferred(r)`, `op.IgnoreStatusCodes(r, codes...)` and `op.Seq(r)`, with the behavior of the methods. `Result` keeps `Unwrap`, `Items`, `First`, `Collect`, `Execute`, `IgnoreNotFound`, `IgnoreConflict`, `Documents` and `RawBody` (and the generic methods `Map`, `FlatMap`, `Decode` and `IterAs`, which cost nothing until they are called). `Iterator.Seq()` stays a method.
* Performance: the probe package (one line that reads `c.BaseURL()`) compiles 2,081 functions and 315 KB on arm64 (Go 1.27.0), down from 2,870 and 411 KB; the cold build of go-c8y-cli for linux/amd64 goes from about 237 to about 205 CPU-s on the research prototype (454 before round 5). `TestCompiledFunctionBudget` budgets go to 2,150 functions and 330 KB (arm64; 420 KB on amd64).
* Tests: `TestAPISurfaceRules_ResultMethodSet` fails with the name of a method which is added to or removed from `op.Result` (it checks the nine methods and that the four functions exist), and the R10 rule of `TestAPISurfaceRules` also catches `return op.IgnoreStatusCodes(...)` in an exported service method. `pkg/c8y/op/success_test.go` and `result_generic_test.go` cover the four functions; `TestIgnoreStatusCodes*` and the deferred tests use them.
* Docs: `pkg/c8y/op/doc.go` ("a method only when callers need it on most results"), `docs/API_DESIGN.md` (the `Result` section, R10, compile cost), `docs/DEFERRED_EXECUTION.md` and the README use the new forms.

| Before | After |
|---|---|
| `if res.IsError() {` | `if res.Err != nil {` |
| `if res.IsNotFound() {` | `if api.IsNotFound(res.Err) {` (also true for a not-found lookup error) |
| `if res.IsSuccess() {` | `if op.IsSuccess(res) {` |
| `res.Request != nil \|\| res.IsDeferred()` | `res.Request != nil \|\| op.IsDeferred(res)` |
| `client.Events.Update(ctx, id, o).IgnoreStatusCodes(404, 409)` | `op.IgnoreStatusCodes(client.Events.Update(ctx, id, o), 404, 409)` |
| `for o := range loginOptions.Seq() {` | `for o := range op.Seq(loginOptions) {` |

### Honest failures: Retryable and Status

Part 5d of the change `openspec/changes/archive/2026-12-07-followup-fixes` (round 5). A failed result says why it failed and whether sending it again can help. go-c8y-cli v3 is updated in the same round and prints the same output.

* **Breaking** (behavior): `Result.Retryable` of a failure before the request is sent is `api.IsTemporary(err)`. A body which does not marshal, a fragment which does not merge, a validation error and a not-found lookup are not retryable (they were all `true` before: the create methods of alarms, events, measurements and operations, the device lookups, the uploads of the repository services, `GetOrCreate` and `Upsert` of the repository items, `remoteaccess/configurations`, `notification2`, `devicepermissions`, `devices/enrollment` and the steps of `managedobjects.CreateWithBinary`/`CreateAddition`). A lookup that failed on the network, with a timeout or with a 5xx response is retryable: this also holds for the lookups of a reference (`name:...`, an external id, a query) in every service, which returned `Retryable == false` for any failure before (for example `Applications.Get`, the agents, groups and profiles, the user and role assignments, the repository and microservice services and `dtm`). Before this a retry loop on `Retryable` resent a request that failed the same way each time, and gave up on a lookup that met a 503.
* **Breaking** (behavior): `CertificateAuthority.Get` and `Delete` return the `404` of a tenant without a certificate authority with `Status == op.StatusFailed` (it was `op.StatusOK`, the status of the list call, next to a non-nil `Err`). The error, `HTTPStatus` (404), `Attempts`, `Duration` and `RequestID` do not change. The results of `applications/versions.CreateFromFile` (temp file, download, copy, seek and open errors) have `Status == op.StatusFailed` too (they had an empty status), and `ui/applicationplugins.ListPlugins` keeps `Retryable` and `Request` of a failed application lookup.
* **Breaking** (behavior): `Result.IgnoreStatusCodes(codes...)` sets `Status` to `op.StatusDuplicate` for 409 and `op.StatusSkipped` for any other code, and `Idempotent`, when it clears an error, like `IgnoreNotFound` and `IgnoreConflict`. It left `op.StatusFailed` before, so `IsError()` stayed true after the opt-in.
* Added `op.FailedWithStatus[T](err, httpStatus, retryable)`: a failed result with its HTTP status, for a failure which is reported for a request.
* Tests: `TestResultStatusAgreesWithErr` (every result with an error is `Failed` or `Partial`, every `Failed` result has an error, the opt-ins clear it, over servers that answer 404, 409 and 500), `TestRetryableMatchesIsTemporary`, `TestCreateMarshalFailureIsNotRetryable`, `TestResolverFailureRetryable` and `TestAPISurfaceRules_FailedResults` (no literal `true` in `op.Failed(err, true)`, no literal `false` for the error of a `Resolve...` lookup, no `op.Result{Err: ...}` outside package `op`).

| Before | After |
|---|---|
| `Retryable == true` after a marshal, merge, validation or not-found failure of a create or a lookup | `Retryable == api.IsTemporary(Err)` |
| `Retryable == false` after the lookup of a reference inside a body (`Body` option of the alarms, events, measurements, operations, bulk operations, notification2 and registration create calls) that failed on the network or with a 5xx response | `Retryable == api.IsTemporary(Err)` (true) |
| `Retryable == false` after a reference lookup that failed on the network or with a 5xx response | `Retryable == api.IsTemporary(Err)` (true) |
| `CertificateAuthority.Get(...)` without a certificate authority: `Err` 404 with `Status == StatusOK` | `Status == StatusFailed` |
| `IgnoreStatusCodes(422)` on a 422: `Err == nil`, `Status == StatusFailed` | `Err == nil`, `Status == StatusSkipped` (`StatusDuplicate` for 409), `Idempotent == true` |
| `op.Result[T]{Err: err, ...}` in service code | `op.Failed[T](err, retryable)` or `op.FailedWithStatus[T](err, status, retryable)` |

### Stream close race and example results

Part 5e of the change `openspec/changes/archive/2026-12-07-followup-fixes` (round 5). No exported signature or default changes, so there is no migration table.

* Fixed: a `Close` that landed between the `isClosed` check and the context check of a stream could make `Items` yield `context.Canceled` (the cancel `Close` itself causes) instead of ending without an error, as documented. `core.step` re-checks `isClosed()` in both context branches. The streams of `pkg/c8y/api/realtime` and `pkg/c8y/notification2` are built on it and close the stream before they cancel anything, so they needed no change.
* Examples: the setup calls of the `alarms`, `operations`, `pagination` and `users` examples check their result like the other examples, and the snippets of `docs/API_DESIGN.md` and `docs/proposals/DATAPREP_AND_DTM.md` that dropped an `op.Result` keep it. `TestAPISurfaceRules_ExamplesCheckResults` fails for a statement in an `Example` function, a program under `examples/` or a Go block of README.md and docs/ that calls a method of the client returning `op.Result` and drops it.

### Compile cost (thin generic methods)

Part 5a of the change `openspec/changes/archive/2026-12-07-compile-cost` (round 5). Performance only: no exported signature, behavior or default changes, so there is no migration table, and go-c8y-cli v3 builds against it with no code change.

* Performance: a package that uses `api.Client` compiled 3,940 functions and 1.0 MB of code for one line of code, because Go compiles every method of every reachable instantiation of `op.Result`, `pagination.Iterator` and `stream.Stream` again in the importing package. The closure-returning methods (`Result.Items`, `First`, `Seq`, `Collect`, `Documents`; `Iterator.Seq`, `Pages`, `Collect`, `Documents`; `Stream.Items`, `Documents`) and the `Result` methods with a body (`Execute`, `IgnoreNotFound`, `IgnoreConflict`, `IgnoreStatusCodes`, `IsSuccess`, `RawBody`) are now one-line calls into `//go:noinline` functions, and the logic of `Result.Documents` is in an unexported function which is not generic. The probe now compiles 2,870 functions and 411 KB on arm64, 517 KB on amd64 (Go 1.27.0), and the cold build of go-c8y-cli for linux/amd64 takes about half the CPU time (454 to 237 CPU-s measured on the research prototype). Cost: one extra heap allocation per `Items()` or `Documents()` call (the closure), not per item; see `BenchmarkResultItems` and `BenchmarkResultDocuments` in `pkg/c8y/op`.
* `TestCompiledFunctionBudget` (pkg/c8y/internal/compilecost) budgets go from 4,175 to 2,950 functions and gain a text budget of 420 KB (arm64; 540 KB on amd64, where the same code is larger). A new check fails when the closure of a method of `Result`, `Iterator` or `Stream` is compiled more often than the type has shapes, and names the method (for example `op.Result.Items: 106 closure copies for 12 shapes`). `TestClosureCheckFindsMissingDirective` runs it on a fixture package.
* Docs: the thin-method rule is in the package documentation of `pkg/c8y/op` and in "Compile cost of generic methods" of `docs/API_DESIGN.md`.

### Request safety (uploads and query strings)

Part 5c of the change `openspec/changes/archive/2026-12-07-followup-fixes` (round 5). go-c8y-cli v3 is pinned to it in the same round; it never calls the affected methods with these inputs, so its behavior does not change.

* **Security fix**: `users.ResetPassword` sent the one-time reset token, the email and the new password in the query string of `PUT /user/passwordReset` as well as in the body, because the options were passed to `httpcore.QueryParameters` and the fields had no `url` tag. Query strings are logged by proxies and servers. Now only `tenantId` is in the query; the token, email and new password are only in the JSON body, as in go-c8y-cli v2.59.0. The four body fields are tagged `url:"-"` so a later change cannot bring them back.
* **Breaking** (behavior): an upload method called without a source no longer panics or sends an empty request. When the options set neither `FilePath` nor `Reader`, `applications.Upload`, `applications/versions.Create`, `binaries.Create` and `Update`, `devices/registration.CreateBulk`, `events/eventbinaries.Create`, `Update` and `Upsert`, `microservices.Upload` and `trustedcertificates/certificaterevocationlist.AddFile` return a failed result (`Status == op.StatusFailed`, `Retryable == false`, `errors.Is(err, core.ErrNoUploadSource)`) and send no request. `Client.Request` does the same for a `FormFile` without a reader. Before, eight of these methods panicked with a nil pointer and `binaries.Update` and `eventbinaries.Update` sent an empty PUT that replaced the binary. A repository `Create`, `GetOrCreate` and `Upsert` with an empty `File`, and `managedobjects.CreateWithBinary`, still mean "no upload".
* Added `core.ErrNoUploadSource` and `core.UploadFileOptions.Validate`.
* Fixed `applications/versions.Create` ignoring `File.FilePath`: with only `FilePath` set it sent a part without content (and panicked on a nil reader). It reads the file now, as the other uploads do.
* **Breaking** (behavior): `applications.ListByTenantOptions.Tenant` and `ListByOwnerOptions.Tenant` are tagged `url:"-"`: the tenant is a path segment, and a `Tenant=` query parameter is no longer sent.
* **Breaking** (behavior): `devicegroups`, `smartgroups` and `deviceprofiles` `ListOptions.Query` is `url:"query,omitempty"`: an empty query sends no `query=` parameter (go-c8y-cli v2.59.0 never sent an empty one: its commands always add the group or profile filter).
* Tests: `TestZeroUploadOptions` calls every method whose options hold upload fields with zero options in a subprocess; `TestNoFieldNamesInQuery` fails when a query key equals the Go name of an option field; `TestAPISurfaceRules` fails when a type passed to `httpcore.QueryParameters` has an exported field without a `url` tag.

| Before | After |
|---|---|
| `client.Binaries.Create(ctx, binaries.CreateOptions{})` panics | `result.Err` matches `core.ErrNoUploadSource`, no request |
| `client.Binaries.Update(ctx, id, binaries.UpdateOptions{})` sends an empty PUT | `result.Err` matches `core.ErrNoUploadSource`, no request |
| `versions.Create` with `File{FilePath: "app.zip"}` sends no content | sends the content of `app.zip` |
| `users.ResetPassword` puts `Token`, `Email`, `NewPassword` and `PasswordStrength` in the query | only `tenantId` is in the query; the rest is in the body |
| `applications.ListByTenant(ctx, ListByTenantOptions{Tenant: "t1"})` adds `?Tenant=t1` | the path has `t1`; no `Tenant` parameter |
| `devicegroups.List(ctx, ListOptions{})` sends `query=` | sends no `query` |

### Client lifecycle

Part 1a of the change `openspec/changes/archive/2026-12-05-client-lifecycle` (round 4): a constructor which sends nothing, a client which can be closed, and no resty type in the public API. go-c8y-cli v3 is updated in the same round and keeps its behavior. Part 1b (retry rule, circuit breaker, `UserAgent`, environment variables) closes the change, see "Retry rule, circuit breaker, User-Agent and configuration" below.

* **Breaking**: `api.NewClient` and `api.NewClientFromEnvironment` send no request and start no goroutine. Before, `NewClient` called `GET /tenant/currentTenant` when no tenant was given (with the full retry policy and no way to cancel it, only logging an error) and started two goroutines for the realtime client. The tenant is now looked up once, on the first request whose path needs `{tenantId}` and for which no tenant is known (not in a dry run, and not when the request carries its own credentials with `WithAuth`); concurrent first requests share one lookup, it ends when the context of that request ends but does not take its options (extra headers or query parameters, hooks, `WithNoAuth`, ...), a failed lookup is the error of that request (the cause is wrapped) and the next request tries again. The tenant is set on the request, so `ResolveTenant` and `SetAuth` no longer change shared client state while requests are in flight; `SetAuth` with credentials without a tenant no longer keeps the previous tenant for `{tenantId}` paths (the next such request looks it up). A program which read `client.Auth().Tenant` right after `NewClient` calls `client.ResolveTenant(ctx)` first.
* **Breaking** (behavior): the realtime client is created on the first `Client.Realtime()` or `SubscribeStream`, not by `NewClient`.
* Added `Client.Close() error`: stops the realtime client (if one was created) and closes the idle connections of the transport the client created. Idempotent and safe from several goroutines; later requests still work and a new websocket connection (`DialWebsocket`, realtime, Notification 2.0, remote access) fails with the new `api.ErrClientClosed`. It does not cancel requests in flight and does not close a `ClientOptions.Transport`.
* **Breaking**: `Client.Resty()` is removed. No exported signature, field or error value names a resty type any more, and `tools/scripts/check-api-surface.sh` has no exception left (`TestAPISurfaceRules` also fails for an exported variable built from a resty value). `v2.0.0` depends on `resty.dev/v3 v3.0.0-rc.4` internally only; a later resty release is an internal change.
* Added `RequestOptions.Output io.Writer` for `Client.Request`: a successful (below 400) response body is streamed to it, `Result.Response` stays empty and the error of a failed write is the error of the result; the body of an error response is still buffered, so `core.Error` keeps its message. This is the replacement for `Resty()` for large bodies.
* `pkg/microservice` keeps the transport it gave its client (`Options.Transport`, or a copy of the default transport with the TLS settings of the client options) and sends the validation requests with it, instead of reading it back through `Resty()`.

| Before | After |
|---|---|
| `ClientOptions.SkipTenantLookup: true` | delete it: the constructor sends no request |
| `ClientOptions.EagerLogin: true` | `client.Login(ctx)` (it returns the token and seeds the token source) |
| `NewClient` looks up the tenant when none is given (`GET /tenant/currentTenant`) | the lookup happens on the first request that needs `{tenantId}`; `client.ResolveTenant(ctx)` to do it early |
| `client.Resty()` | `Middleware` (`ClientOptions.Middleware`, `Client.Use`), the `RequestOptions` hooks, `RequestOptions.Output`, `ClientOptions.Retry` |
| `client.Resty().SetRetryCount(n)`, `SetRetryWaitTime`, `SetRetryMaxWaitTime` | `ClientOptions.Retry` (`Count`, `WaitMin`, `WaitMax`) |
| `client.Resty().BaseURL()` | `client.BaseURL()` |
| (no way to stop the client) | `defer client.Close()` |

#### Retry rule, circuit breaker, User-Agent and configuration

Part 1b of the change `openspec/changes/archive/2026-12-05-client-lifecycle`. go-c8y-cli v3 sets `RetryNonIdempotent` and `UserAgent` so that its requests stay those of v2.59.0.

* **Breaking** (behavior): one retry rule, owned by the SDK instead of the HTTP library. GET, HEAD, OPTIONS, PUT and DELETE are retried on a network error (not on a TLS certificate error, too many redirects, an invalid URL scheme or header, or a canceled context), on 429 and on 5xx except 501. POST and PATCH are retried only on 429 and on 503 with a `Retry-After` header, because Cumulocity has no idempotency key and a POST that reached the server before a gateway error would otherwise create a second alarm, event or operation. Before, a network error was retried only when it was temporary, such as a timeout (the default condition of the HTTP library; the SDK condition only looked at the status), 501 was retried, and a POST or PATCH was never resent, not even after a 429. Bulk requests (`ManagedObjects.CreateBulk`, `UpdateBulk` and the stream variants, `Devices.Registration.CreateBulk`, `TrustedCertificates.CreateBulk`, `Measurements.CreateMany`) and any request whose error response carries a `bulkRequest` object are never retried. A 401 still renews the token and resends GET, HEAD, OPTIONS, PUT and DELETE once; POST and PATCH are not resent after a 401, as before.
* Added `RetryOptions.RetryNonIdempotent`: POST and PATCH follow the rule of GET (network errors, 429, 5xx except 501). Bulk requests are still never retried.
* **Breaking** (behavior): the circuit breaker is off unless `CircuitBreakerOptions.Enabled` is true. Before, every client had one (10 failures, 5 successes, 15 s) unless `Disabled` was set. `CircuitBreakerOptions.Disabled` is removed. A rejected request fails with the new `api.ErrCircuitOpen` (`errors.Is` also still matches the sentinel of the HTTP library), and `api.IsTemporary` reports it as worth sending again later.
* **Breaking**: `ClientOptions.Agent` is renamed `ClientOptions.UserAgent`, a full override sent as it is on HTTP requests and websocket upgrades. The default User-Agent changes from `go-client-v2` to `go-c8y/<module version> (<go version>; <os>/<arch>)`, for example `go-c8y/v2.0.0 (go1.27; linux/amd64)`; the version is read from the build information (`(devel)` inside the module or with a local `replace`). `X-Application` stays `go-client`.
* **Breaking**: the `authentication.Environment*` variables (`EnvironmentHost`, `EnvironmentTenant`, `EnvironmentToken`, `EnvironmentPassword`, `EnvironmentUsername`, `EnvironmentCertificateKeyFile`, `EnvironmentCertificateFile`) are unexported, so nothing can change them at run time. The README has a "Configuration" table with every `C8Y_*` variable, its aliases in order of precedence and the constructor that reads it, and a test keeps the table and the code in step. `authentication.FromEnvironment`, `HostFromEnvironment` and `GetEnvValue` are unchanged. `examples/certificate-login` uses `NewClientFromEnvironment`.
* Docs: the `RetryOptions` godoc and "Retry and Idempotency" in `docs/API_DESIGN.md` state the rule and the defaults (3 retries, 2 s to 30 s, circuit breaker off, no timeout); the same section documents the User-Agent.

| Before | After |
|---|---|
| a POST was never resent | resent on 429 and on 503 with `Retry-After`; `RetryOptions{RetryNonIdempotent: true}` also on network errors and 5xx except 501 |
| only temporary network errors (timeouts) were retried | GET, HEAD, OPTIONS, PUT and DELETE retry every network error (not certificate errors, redirects, invalid scheme or header, canceled context), a refused connection included; POST and PATCH retry none, a timeout included, unless `RetryNonIdempotent` |
| a 501 was retried | a 501 is final |
| `CircuitBreakerOptions{Disabled: true}` | delete it (the default is off); `CircuitBreakerOptions{Enabled: true}` turns it on |
| every client had a circuit breaker | opt-in with `Enabled: true`; `errors.Is(err, api.ErrCircuitOpen)` |
| `ClientOptions{Agent: "x"}` | `ClientOptions{UserAgent: "x"}` |
| User-Agent `go-client-v2` | `go-c8y/<version> (<go version>; <os>/<arch>)`, or `UserAgent: "go-client-v2"` to keep it |
| `authentication.EnvironmentHost`, `EnvironmentTenant`, `EnvironmentToken`, `EnvironmentPassword`, `EnvironmentUsername`, `EnvironmentCertificateKeyFile`, `EnvironmentCertificateFile` | `authentication.FromEnvironment()`, `authentication.HostFromEnvironment()`, `authentication.GetEnvValue(names...)` with the names of the README "Configuration" table |

### Honest results (dry run and errors)

Part 3a of the change `openspec/changes/honest-results` (round 4): a result never says "success" for something that did not happen. go-c8y-cli v3 sets or adds the opt-ins in the same round, so its output, exit codes and requests stay those of v2.59.0. Part 3b (typed getters and update fields, `Devices.List`, null fragments, one retry answer, iterators) is the next section and closes the change `honest-results`.

* **Breaking** (behavior): `api.WithDryRun(ctx, true)` is a pure dry run. No request is sent, `Status` is `op.StatusSkipped`, `Data` is the zero value, `Request` holds the request, and the new field `Result.DryRun` is true. Before, a dry run also turned on mock responses, so `ManagedObjects.Create` returned `Created`, 201 and a "Mock Device" with id `12345`. `api.WithMockResponses(ctx, true)` is the only way to get mock data now, with or without a dry run (a dry run with mocks keeps the mock `Data` and has `DryRun == true`). `Client.Request` follows the same rule. `op.Result.Documents` and `RawBody` read `DryRun`.
* **Breaking** (behavior): rule R10, a response which is not 2xx is an error, for every method. A `Delete`, `Unassign` or `Unsubscribe` of something missing returns the 404, a reference which resolves to nothing (`name:gone`, an external id, a query) returns its lookup error without sending a request, and `Create`, `Assign` and `Subscribe` of something that exists return the 409. Before, 44 methods ignored a 404, 11 ignored a 409 and 19 branches turned a lookup that found nothing into `Skipped`. The 11 methods which ignored a 409 are identity `Create`, `Microservices.Subscribe`, `Applications.Subscribe`, `TrustedCertificates.Create`, `TrustedCertificates.CertificateAuthority.Create`, `Notification2.Create`, user group `AssignUser`, user and user group `AssignRole`, `AssignInventoryRole` and the child `Assign` methods. The same holds for the methods which did it in a different way: `smartresttemplates.Create` (the existing collection came back as a duplicate), `smartresttemplates.Delete`, `dataprep` `Rules.Delete`, `CertificateAuthority.Delete` and the dtm `Delete` and `Unassign` methods, including the 422 "is not a child" of a sub-asset or device which is not assigned.
* The methods which return a 404 (or the not-found error of a lookup) now, by package: `applications` (`Delete`, `DeleteBinary`, `Unsubscribe`), `applications/versions` (`DeleteByTag`, `DeleteByVersion`), `binaries`, `bulkoperations`, `dataprep` (`Rules.Delete`), `deploymentmanager/deployments`, `deploymentmanager/targetstates`, `devices/registration`, `dtm` (`Assets.Delete`, `Definitions.*.Delete`, `Assets.LinkedSeries.Delete` and `DeleteSource`, `Assets.SubAssets.Unassign`, `Assets.Devices.Unassign`), `events`, `events/eventbinaries`, `features`, `features/tenantoverrides` (`Delete`, `DeleteForTenant`), `identity`, `inventory/managedobjects` (`Delete` and the `Unassign` of `ChildAdditions`, `ChildAssets` and `ChildDevices`), `loginoptions`, `measurements`, `microservices` (`Delete`, `Unsubscribe`), `notification2`, `remoteaccess/remoteaccess_configurations`, `repository/configuration`, `repository/firmware` (items, versions, patches), `repository/software` (items, versions), `retentionrules`, `smartresttemplates`, `tenants` (`Delete`, `UnsubscribeApplication`), `tenants/tenantoptions`, `trustedcertificates`, `trustedcertificates/certificateauthority`, `ui/plugins`, `usergroups`, `usergroups/users` (`UnassignUser`), `userroles/inventory`, `userroles/usergroups` and `userroles/users` (`UnassignRole`), `users`, `users/devicepermissions` (`DeleteInventoryRoleAssignment`); the method is `Delete` where none is named.
* The opt-in is at the call site: `.IgnoreNotFound()` gives `Skipped` (and accepts a not-found lookup error), `.IgnoreConflict()` gives `Duplicate`, `.IgnoreStatusCodes(...)` accepts any other status. Methods which do several requests (`DeployHosted`, `Deploy`, `GetOrCreate`, the cleanup of `CreateWithBinary`, `DeleteAndCreate`, the old-binary cleanup of the repository services, `Devices.Enroll`, the stale-definition delete of `dtm.Apply`) ignore a status in a step which is idempotent by design, and `CertificateAuthority.GetOrCreate` still returns the existing authority after a 409.
* **Breaking**: `api.WithNotFoundAsError`, `api.IsNotFoundAsError`, `api.WithConflictAsError`, `api.IsConflictAsError`, `op.WithKeepNotFound`, `op.WithKeepConflict` and the `Result` fields behind them are removed: the rule is always on, so there is nothing to switch.
* New drift tests: `TestAPISurfaceRules` fails for an exported method which returns the result of `IgnoreNotFound`, `IgnoreConflict` or `IgnoreStatusCodes`, or calls `op.Skipped(..., "not found")`; `TestNoSwallowedStatus` calls every `Delete*`, `Unassign*` and `Unsubscribe*` method against a server which answers 404 to everything, and every `Create*`, `Assign*` and `Subscribe*` method against one which answers 409, and fails for a result without an error.
* Docs: `docs/API_DESIGN.md` has the rule R10, "Dry Run Mode" with the two switches, and the rewritten "Deleting resources that do not exist"; the `DEFERRED_EXECUTION.md` and `REQUEST_INSPECTION.md` comparisons and the README follow. The `examples/tenant-sync` example opts in where it relied on `Duplicate` and `Skipped`, and `examples/dry-run` shows both switches.

| Before | After |
|---|---|
| `WithDryRun(ctx, true)` returns mock data with `Created`/201 | `Skipped`, zero `Data`, `DryRun == true`; mocks only with `WithMockResponses(ctx, true)` |
| `WithMockResponses(WithDryRun(ctx, true), false)` for a pure dry run | `WithDryRun(ctx, true)` |
| `Delete(...)`, `Unassign(...)`, `Unsubscribe(...)` of a missing resource: `Err == nil`, `Skipped` | `Err` is the 404 (or the lookup error); `Delete(...).IgnoreNotFound()` gives `Skipped` |
| `Create(...)`, `Assign(...)`, `Subscribe(...)` of an existing resource (11 methods): `Err == nil`, `Duplicate` | `Err` is the 409; `Create(...).IgnoreConflict()` gives `Duplicate` |
| `api.WithNotFoundAsError(ctx, true)`, `api.WithConflictAsError(ctx, true)` | delete them (the default is what they asked for) |
| `api.IsNotFoundAsError(ctx)`, `api.IsConflictAsError(ctx)` | removed |
| `op.WithKeepNotFound(r, true)`, `op.WithKeepConflict(r, true)` | removed |
| `smartresttemplates.Create` of a taken name returns the existing collection as `Duplicate` | the 409 error (`HTTPStatus` 409); `.IgnoreConflict()` gives `Duplicate` without data |
| `CertificateAuthority.Create` of an existing authority returns it as `Duplicate` and applies the settings | the 409 error; `CertificateAuthority.GetOrCreate` returns the existing authority and applies the settings |
| dtm `Assets.SubAssets.Unassign` and `Assets.Devices.Unassign` of a child which is not assigned (422) returned `Skipped` | the 422 error; `.IgnoreStatusCodes(422)` to accept it |
| `Result.Documents()` treated every result with a `Request` as a dry run | it reads `Result.DryRun` |

### Honest results (typed reads and writes, lists, iterators)

Part 3b of the change `openspec/changes/archive/2026-12-05-honest-results` (round 4), which closes it. go-c8y-cli v3 is updated in the same round and keeps its output, exit codes and requests.

* **Breaking**: the generated getters return the typed enum when the OAS property has an enum which has a counterpart in package `types` (found by the schema and property name, so `c8ygen` types any later one too): `Alarm.Severity() types.AlarmSeverity`, `Alarm.Status() types.AlarmStatus` and `Operation.Status() types.OperationStatus`. `op.Status() == types.OperationStatusFailed` compiles now. The types are string types, so `fmt` and `string(x)` work as before; an assignment to a `string` needs `string(...)`.
* Added the typed fields `operations.UpdateOptions{Status, FailureReason, Fragments}` and `alarms.UpdateOptions{Status, Severity, Text, Fragments}`. They are written over `Body` as in `CreateOptions`; with only `Body` set the request body is `Body` as it is.
* Behavior fix: `Devices.List` and `ListAll` never send an empty `q`. With an empty `Query` they send `q=$filter=(has(c8y_IsDevice))` (the platform adds the device criterion to a `q` query, and the OAS gives `q` a minimum length of 1); a `Query` which is set is sent as it is. The live check `TestLive_DevicesList_QueryCombinedWithFilters` showed that the platform ignores `type` and `fragmentType` when `q` is set (it returned every device), so `Devices.List` folds `ListOptions.Type` and `ListOptions.FragmentType` into `q` (`(type eq '<Type>') and has(<FragmentType>)`, ANDed with a `Query` which is set, its `$orderby` kept) and no longer sends them as parameters; `Text` is still sent as `text`. go-c8y-cli does not set them (it builds its own `Query`).
* Behavior fix: `model.MergeFragments` keeps an explicit `null`, at the top level and nested, instead of dropping the key (Cumulocity removes a fragment which gets `"c8y_X": null`). Added `model.RemoveFragment(key)`, which sends `"<key>": null`.
* **Breaking**: `Result.IsRetryable()` is removed; `Result.Retryable` is the one answer (it follows `api.IsTemporary`, so a refused connection is retryable; the method only looked at the status). `op.NoMatch` keeps its `meta` argument.
* **Breaking** (behavior): `Iterator.Seq()` stops at the first error and records it for `Err()` (it skipped every error and went on, so a failed page looked like a short list); an iterator from `pagination.NewIterator` records the first error of its source too. Added `Iterator.Collect() ([]T, error)`, which returns the items read before the first error together with that error.
* Docs: the `doc.go` of every service with a `List` and of `pagination`, and `docs/API_DESIGN.md`, say that the `Data` of a list result is the page as a JSON array (`Data.ID()` is empty) and point to `Items()`, `Collect()` and `ListAll`. `docs/API_DESIGN.md` is corrected: `IsSuccess()` is true for `StatusNoContent`, `Meta` is `op.Meta`, and `StatusNoMatch` is not what `Get` of a missing resource returns (that is a 404 error). `operations/example_test.go` uses `types.OperationStatusSuccessful`.

| Before | After |
|---|---|
| `Alarm.Severity() string`, `Alarm.Status() string`, `Operation.Status() string` | `types.AlarmSeverity`, `types.AlarmStatus`, `types.OperationStatus` (`string(alarm.Status())` where a string is needed) |
| `operations.UpdateOptions{Body: map[string]any{"status": "SUCCESSFUL"}}` | `operations.UpdateOptions{Status: types.OperationStatusSuccessful}` (the `Body` form still works) |
| `alarms.UpdateOptions{Body: map[string]any{"status": "CLEARED"}}` | `alarms.UpdateOptions{Status: types.AlarmStatusCleared}` (the `Body` form still works) |
| `Devices.List(ctx, devices.ListOptions{})` sends `q=` | sends `q=$filter=(has(c8y_IsDevice))` |
| a `null` in a fragment (`Frag("c8y_X", nil)`) or in a nested fragment value is dropped from the body | it is sent as `null`; `model.RemoveFragment("c8y_X")` |
| `result.IsRetryable()` | `result.Retryable` |
| `for item := range it.Seq()` skips failed pages | stops at the first error; check `it.Err()` after the loop, or use `it.Items()` or `it.Collect()` |
| (no way to read an iterator into a slice with its error) | `items, err := it.Collect()` |

### Shape residue (identity, names, surface, enums)

Part 4a of the change `openspec/changes/shape-residue-and-docs` (round 4): the last places where the exported API broke the shape rules or the Go naming rules, and a smaller surface to freeze. go-c8y-cli v3 is updated in the same round and keeps its output, exit codes and requests.

* **Breaking**: the membership services take the identity as positional parameters, outermost first: `UserGroups.Users` (`List`, `ListAll`, `AssignUser`, `UnassignUser`), `UserRoles.Users` and `UserRoles.Groups` (`List`, `ListAll`, `AssignRole`, `UnassignRole`). A group is an id or `name:<name>`, a user is an id, a self link or a name with `*` wildcards, a role is an id, a self link or a name with wildcards; the references are resolved the way the `ResolveID` of `UserGroups`, `Users` and `UserRoles` do. The options keep `Tenant` and `Body`.
* **Breaking**: the SDK builds the membership body. `AssignUser` and `AssignRole` write `user.self` and `role.self` over `opt.Body`: a self link is sent unchanged, an id is turned into the self link in the tenant of the call (the Tenant option, `api.WithTenant`, the tenant of the credentials or of the client, looked up when it is not known) from the base URL of the client, without a request. An empty member sends `opt.Body` as it is. `UnassignUser` and `UnassignRole` reduce a self link to the id. `Users.UserSelfLink`, `Users.UserID`, `UserRoles.RoleSelfLink` and `UserRoles.RoleID` are removed (they parsed CLI input); go-c8y-cli keeps copies.
* **Breaking**: the user of `UserGroups.ListByUser`, `Users.ListGroupsWithUser`, `Users.ListAllGroupsWithUser` and of the inventory role methods of `Users.DevicePermissions` (`List`, `ListAll`, `Assign`, `Get`, `Update`, `Delete` of `InventoryRoleAssignment`) is a positional parameter; `UserScopedOptions` keeps `Tenant`. The user of the device permissions is an id or a self link.
* **Breaking**: `Users.GetByUsername(ctx, username, opt)` and `UserGroups.GetByName(ctx, name, opt)` take the name as a parameter. Each sends one request, `GET /user/{tenant}/userByName/{username}` and `GET /user/{tenant}/groupByName/{name}`.
* **Breaking**: the last options which held the identity are positional: `Applications.ListByUser(ctx, username, opt)`, `RemoteAccess.Configurations.List(ctx, device, opt)` and `Create(ctx, device, opt)` (found by the extended drift test; `DetectOptions.ManagedObjectID` stays, `Detect` is not a request method of the shape rule).
* **Breaking**: the never-read fields `firmwareversions.CreateOptions.FirmwareID`, `firmwarepatches.CreateOptions.FirmwareID` and `softwareversions.CreateOptions.SoftwareID` are removed; the parent is the positional parameter of `Create`.
* **Breaking**: Go names. `Ids` is `IDs` (devices, managed objects and binaries list options; the `binaries` field is renamed in the c8ygen overlay), `ExternalIds` is `ExternalIDs`, `TenantId()` is `TenantID()` (`jsonmodels.Feature`, `jsonmodels.TenantUsageStatisticsSummary`, the field of `model.Feature`), `UserName()` is `Username()` (`jsonmodels.User`, `jsonmodels.ManagedObjectUser`), `microservice.CallerInfo.UserName` is `Username`, `oauth/api.OpenIDConfiguration.JwksUri` is `JWKSURI`, `oauth/api.GetEndpointUrl` is `GetEndpointURL`, `password.WithUrlCompatibleSymbols` is `WithURLCompatibleSymbols`, `notification2.SubscriptionFilter.Apis` is `APIs` (the JSON key stays `apis`) and `jsonmodels.Notification2Subscription.SubscriptionFilterApis()` is `SubscriptionFilterAPIs()`. The package `remoteaccess_configurations` is `configurations`. Exported parameter names are lower case (`id`, not `ID`; not breaking).
* **Breaking**: smaller surface. `pkg/proxy`, `pkg/matcher`, `pkg/wsurl`, `pkg/wsconnadapter`, `pkg/zipUtilities` (now `ziputil`) and `pkg/tools/microservice_builder` are under `internal/`; `pkg/encoding`, `pkg/encrypt` and `pkg/mapbuilder` are deleted. Nothing in go-c8y-cli v3 or in `examples/` imported them, and no exported signature names their types. `tools/scripts/check-api-surface.sh` fails when one comes back under `pkg/`.
* **Breaking**: ten enums moved to package `types`: `AuditSeverity`, `MeasurementAggregationType`, `RemoteAccessProtocol`, `RemoteAccessCredentialsType`, `BulkRegistrationAuthType` (from `model`), `APIVersion`, `BillingMode`, `Isolation`, `Scale` (from `microservices`) and `PasswordStrength` (from `users`), with their constants. `bulkoperations.ListOptions.GeneralStatus` is `[]types.BulkOperationGeneralStatus`; the query is the same.
* **Breaking**: one microservice constructor. `microservice.New(Options{Host, Transport})`; `NewMicroservice` and `Options.HTTPClient` are removed. `Options.Host` is the base URL (empty: `C8Y_BASEURL`), `Options.Transport` is the `http.RoundTripper` of the client and of the validation requests. The bootstrap credentials still come from the `C8Y_BOOTSTRAP_*` environment variables. The API client replaces the `TLSClientConfig` of a `*http.Transport` it is given, so a transport with TLS settings of its own is wrapped in another `http.RoundTripper`.
* New drift tests: `TestServiceShape` checks the options of every request method for the fields `GroupID`, `UserID`, `RoleID`, `Username`, `GroupName`, `FirmwareID` and `SoftwareID`, and for every field tagged `url:"-"` which is not `Tenant` or `Body` (a filter, a header or a body value is a permanent exception with a reason); `TestAPISurfaceRules` rejects the words `Id`, `Ids`, `Url`, `Urls`, `Uri`, `Json`, `Http`, `Api`, `Apis` and `User` `Name` in exported names, package names with an underscore or an upper-case letter, exported parameter names, and a named string type with constants outside `types` (`pkg/c8y/api/spec` is generated and not checked).

| Before | After |
|---|---|
| `UserGroups.Users.AssignUser(ctx, groupusers.AssignUserOptions{GroupID: g, Body: b})` | `AssignUser(ctx, g, user, groupusers.AssignUserOptions{})` (`user` is an id or a self link; `""` with the body in `Body` sends it as it is) |
| `UserGroups.Users.UnassignUser(ctx, UnassignUserOptions{GroupID: g, UserID: u})` | `UnassignUser(ctx, g, u, UnassignUserOptions{})` |
| `UserGroups.Users.List(ctx, ListOptions{GroupID: g})`, `ListAll` | `List(ctx, g, ListOptions{})`, `ListAll(ctx, g, ListOptions{})` |
| `UserRoles.Users.AssignRole(ctx, AssignRoleOptions{UserID: u, Body: b})`, `UserRoles.Groups.AssignRole(ctx, AssignRoleOptions{GroupID: g, Body: b})` | `AssignRole(ctx, u, role, AssignRoleOptions{})`, `AssignRole(ctx, g, role, AssignRoleOptions{})` |
| `UnassignRole(ctx, UnassignRoleOptions{UserID: u, RoleID: r})` (users), `{GroupID: g, RoleID: r}` (groups) | `UnassignRole(ctx, u, r, UnassignRoleOptions{})`, `UnassignRole(ctx, g, r, UnassignRoleOptions{})` |
| `UserRoles.Users.List(ctx, ListOptions{UserID: u})`, `UserRoles.Groups.List(ctx, ListOptions{GroupID: g})`, `ListAll` | `List(ctx, u, ListOptions{})`, `List(ctx, g, ListOptions{})`, `ListAll` likewise |
| `UserGroups.ListByUser(ctx, ListByUserOptions{UserID: u})`, `Users.ListGroupsWithUser(ctx, ListGroupsWithUserOptions{UserID: u})`, `ListAllGroupsWithUser` | `ListByUser(ctx, u, ListByUserOptions{})`, `ListGroupsWithUser(ctx, u, ...)`, `ListAllGroupsWithUser(ctx, u, ...)` |
| `DevicePermissions.ListInventoryRoleAssignments(ctx, ListInventoryRoleAssignmentsOptions{UserScopedOptions: UserScopedOptions{UserID: u}})`, `AssignInventoryRole`, `ListAll...` | `ListInventoryRoleAssignments(ctx, u, ...)`, `AssignInventoryRole(ctx, u, ...)`, `ListAllInventoryRoleAssignments(ctx, u, ...)` |
| `GetInventoryRoleAssignment(ctx, id, opt)`, `UpdateInventoryRoleAssignment`, `DeleteInventoryRoleAssignment` with `UserScopedOptions{UserID: u}` | `GetInventoryRoleAssignment(ctx, u, id, opt)`, `UpdateInventoryRoleAssignment(ctx, u, id, opt)`, `DeleteInventoryRoleAssignment(ctx, u, id, opt)` |
| `Users.UserSelfLink(tenant, ref)`, `Users.UserID(ref)`, `UserRoles.RoleSelfLink(ref)`, `UserRoles.RoleID(ref)` | removed; pass the id or the self link to `AssignUser`, `AssignRole`, `UnassignUser`, `UnassignRole` |
| `Users.GetByUsername(ctx, GetByUsernameOptions{Username: u})` | `Users.GetByUsername(ctx, u, GetByUsernameOptions{})` |
| `UserGroups.GetByName(ctx, GetByNameOptions{GroupName: n})` | `UserGroups.GetByName(ctx, n, GetByNameOptions{})` |
| `Applications.ListByUser(ctx, ListByUserOptions{Username: u})` | `Applications.ListByUser(ctx, u, ListByUserOptions{})` |
| `RemoteAccess.Configurations.List(ctx, ListOptions{ManagedObjectID: d})`, `Create(ctx, CreateOptions{ManagedObjectID: d, Body: b})` | `List(ctx, d, ListOptions{})`, `Create(ctx, d, CreateOptions{Body: b})` |
| `firmwareversions.CreateOptions{FirmwareID: f}`, `firmwarepatches.CreateOptions{FirmwareID: f}`, `softwareversions.CreateOptions{SoftwareID: s}` | delete the field; the parent is the positional parameter of `Create` |
| `devices.ListOptions{Ids: ids}`, `devices.FindOptions{Ids: ids}`, `managedobjects.ListOptions{Ids: ids}`, `binaries.ListOptions{Ids: ids}` | `IDs: ids` |
| `identity.SearchOptions{ExternalIds: ...}` | `ExternalIDs: ...` |
| `feature.TenantId()`, `summary.TenantId()`, `model.Feature{TenantId: t}` | `TenantID()`, `TenantID()`, `model.Feature{TenantID: t}` |
| `user.UserName()`, `managedObjectUser.UserName()`, `CallerInfo.UserName` | `Username()`, `Username()`, `CallerInfo.Username` |
| `OpenIDConfiguration.JwksUri`, `oauth/api.GetEndpointUrl(u, e)`, `password.WithUrlCompatibleSymbols(n)` | `JWKSURI`, `GetEndpointURL(u, e)`, `WithURLCompatibleSymbols(n)` |
| `notification2.SubscriptionFilter{Apis: a}`, `subscription.SubscriptionFilterApis()` (`jsonmodels.Notification2Subscription`) | `SubscriptionFilter{APIs: a}`, `SubscriptionFilterAPIs()` |
| import `pkg/c8y/api/remoteaccess/remoteaccess_configurations` | import `pkg/c8y/api/remoteaccess/configurations` |
| `pkg/proxy`, `pkg/matcher`, `pkg/wsurl`, `pkg/wsconnadapter`, `pkg/zipUtilities`, `pkg/tools/microservice_builder` | internal; no replacement (nothing used them) |
| `pkg/encoding`, `pkg/encrypt`, `pkg/mapbuilder` | deleted |
| `model.AuditSeverity`, `model.MeasurementAggregationType`, `model.RemoteAccessProtocol`, `model.RemoteAccessCredentialsType`, `model.BulkRegistrationAuthType` (and their constants) | `types.AuditSeverity`, `types.MeasurementAggregationType`, `types.RemoteAccessProtocol`, `types.RemoteAccessCredentialsType`, `types.BulkRegistrationAuthType` |
| `microservices.APIVersion`, `BillingMode`, `Isolation`, `Scale` (and their constants), `users.PasswordStrength` | `types.APIVersion`, `types.BillingMode`, `types.Isolation`, `types.Scale`, `types.PasswordStrength` |
| `bulkoperations.ListOptions{GeneralStatus: []string{"FAILED"}}` | `GeneralStatus: []types.BulkOperationGeneralStatus{types.BulkOperationGeneralFailed}` |
| `microservice.NewMicroservice(host, func(o *api.ClientOptions) {...})` | `microservice.New(microservice.Options{Host: host, Transport: t})`; credentials from `C8Y_BOOTSTRAP_*` |
| `microservice.Options{HTTPClient: &http.Client{Transport: t}}` | `microservice.Options{Transport: t}` |

### Docs and examples

Part 4b of the change `openspec/changes/shape-residue-and-docs` (round 4). No exported API of the SDK changes; the examples programs are renamed.

* Package docs: `jsonmodels` and `jsondoc` have a `doc.go` (the Facade, `Get` and the gjson path syntax, `Decode`, `GetAs` and `Fragment[T]`, and when to use `model` for requests and `jsonmodels` for responses). `jsonmodels` has a compiled example which reads a custom fragment with `GetAs` and `Fragment[T]`. `certutil`, `microservice` and `password` have a package comment. Every exported type, function and method of `model`, `jsonmodels` and `jsondoc` has a doc comment (the c8ygen accessors of an OAS property without a description say `returns the "<property>" property`).
* Fixed godoc which named another identifier or the wrong project: `certutil.MakeEllipticPrivateKeyWithCurvePEM`, `RsaPrivateKey.SignSHA256`, `model.BulkRegistrationRecordWriter`, `model.WriteCSV`, `model.Timestamp` (it spoke of the GitHub API), `microservices.NewOption`, `NewManifest`, `OptionFunc` and `ManifestOption`.
* New doc test `TestAPISurfaceRules_Docs`: it fails for a public package with no package comment and for an exported type, function or method of `model`, `jsonmodels` or `jsondoc` with no doc comment. It has no exceptions.
* The `Example` functions of the public packages create their client with `api.NewClientFromEnvironment(api.ClientOptions{})` (the dry-run realtime and the OAuth examples with `api.NewClient`), check the error and close the client, so the whole body can be copied; none uses an internal helper. They have no `// Output:` comment, so `go test` compiles them and does not run them. The offline run is kept by a test in each package (`TestExample`, in `example_run_test.go`) which starts the internal fake server with `examplesetup.Env(t)`, calls the Example function and compares its output. `internal/pkg/examplesetup` gets `Env` and `CaptureStdout`.
* README and package docs read fields with typed accessors (`mo.Name()` instead of `mo.Get("name").String()`) and check `Err`.
* New example programs: `examples/create-measurement`, `examples/device-agent` (receives the operations of a device with `SubscribeStream` and reports `EXECUTING`, then `SUCCESSFUL` or `FAILED` with the typed update fields) and `examples/list-devices-by-query`. The README lists the examples.
* `docs/OFFLINE_TESTING.md` no longer gives the number of passing and skipped tests, and says that the fake server is internal until the public test package after `v2.0.0` (`docs/ROADMAP_AFTER_V2.md`).

| Before | After |
|---|---|
| `examples/client-simple-v2` | `examples/client-quickstart` |
| `examples/cli-demo` (module `.../examples/cli-demo`) | `examples/alarms-cli` (it shows how the SDK option structs become cobra flags; it has no login, so it is not `cli-login`) |
| `examples/issue2-realtime` | removed; `examples/realtime-client-simple` shows the same stream |

### Service shape

Every service method has one shape at v2.0.0, so the SDK reads the same everywhere. The change `openspec/changes/archive/2026-12-04-one-crud-shape` applied it in place, in rounds 1 and 2 (steps 1 to 4c) and round 3 (parts a to c), each round one SDK PR and one go-c8y-cli v3 PR. The rule is R1 to R9 in `docs/API_DESIGN.md`:

* **R1** `Get`, `Create`, `Update`, `Delete`, `List`, `ListAll` and every other method which sends a request are `(ctx, <identity string>..., opt <Method>Options)`: the identity is positional, there is one options struct, last, and the body is `opt.Body`; there are no `...Raw` methods.
* **R2, R3** A reference is a `string` (`managedobjects.ByName(...)` and the other `By*` functions return one). `ResolveID(ctx, [parent,] ref string, meta map[string]any) (string, error)` is the one resolver signature, and an ambiguous reference is a `*core.AmbiguousError`.
* **R4** One iterator type: `*pagination.Iterator[T]`, returned by `ListAll` and by the methods whose name ends in `Stream`.
* **R5, R6** The same concept has the same option field (`Tenant`, `ForceCascade *bool`, typed statuses), and one home (`Repository.Configuration`, the enums in `types`).
* **R7** Method names: `Download`, `GetOrCreate`, `Upsert`, `SubscribeStream`, `All` only in `ListAll` (and in the name of a platform operation which is not a list).
* **R8, R9** Context helpers are `WithX(ctx, enabled bool)` and `IsX(ctx)`; a nested service is a named pointer field, and the constructors are unexported.

`TestServiceShape` and `TestAPISurfaceRules` keep it so. Their exception tables hold only permanent entries, each with a reason. The migration tables (old call -> new call) are below, one subsection per PR; none of them was dropped. Use them in this order when you move a program from a pre-release: [Rule and drift tests](#rule-and-drift-tests), steps 1 to 4c, round 3 parts a to c.

#### Closing the change

No exported API changes in this step. It narrows two rules and ends the temporary exceptions:

* A method whose name ends in `Stream` may return `*pagination.Iterator[T]` (`ManagedObjects.CreateBulkStream` and `UpdateBulkStream`), and a method whose name ends in `Stream` must return one unless it is a `Subscribe*`. Before, only `ListAll` methods could return an iterator, and the two bulk streams were exceptions.
* `All` may appear in the name of a method which is not a list (it is not named `List...` and does not return an iterator) when that is the name of the platform operation: `Users.LogoutAllUsers`. List methods keep the `ListAll` prefix. Before, `LogoutAllUsers` was an exception.
* `GetOrCreate` and `Upsert` take a `ref`, except in the packages of a single resource (`TrustedCertificates.CertificateAuthority`). The permanent exceptions are `Alarms.Upsert(ctx, opt)` (the platform matches the alarm by source and type in the body), the `GetOrCreate` and `Upsert` of the digital twin definitions (found by the identifier and contexts in the body), and `SmartRestTemplates.Upsert` (found by its external id, `opt.Name`).
* The digital twin definition services keep `GetDefinitionOptions`, `UpdateDefinitionOptions` and `DeleteDefinitionOptions` (permanent): the asset services of the package declare `GetOptions`, `UpdateOptions` and `DeleteOptions` with other fields.
* No exception has the reason `round 2` or `round 3`; the reason of every entry is `permanent: ...`. `docs/API_DESIGN.md` says "rule", not "target", and the README, the docs and the package documentation use the new call shapes.

#### Rule and drift tests

The shape every service method has at v2.0.0 is written down as rules R1 to R9 in `docs/API_DESIGN.md` and checked by two tests in `pkg/c8y/api`: `TestServiceShape` (reflection over every service reachable from `Client`) and `TestAPISurfaceRules` (go/ast). What differed was listed in an exception table per test, each entry with the PR of the change `openspec/changes/archive/2026-12-04-one-crud-shape` which removed it (only permanent entries remain, see "Closing the change"); an entry which matches nothing fails the test. There is no API change in this step.

#### Step 1: names and aliases

First step of the change `openspec/changes/archive/2026-12-04-one-crud-shape`. No request changes: every renamed method sends the same method, path, query, headers and body as before. go-c8y-cli v3 is updated in the same round.

* **Breaking**: the 51 per-package iterator aliases are removed. `ListAll` and every `ListAll<Noun>` already returned `*pagination.Iterator[T]`; the alias names were another spelling of that type. The methods of the iterator are listed once in the `pagination` package documentation.

  | Before | After |
  |---|---|
  | `alarms.AlarmIterator`, `users.UserIterator`, `versions.VersionIterator`, ... (51 `<Name>Iterator` types) | `pagination.Iterator[jsonmodels.<Type>]` |
* **Breaking**: the boolean switches of the request context take `enabled bool` and have a getter, and the getters of values are named `<Name>FromContext` and also report whether the value is set:

  | Before | After |
  |---|---|
  | `api.WithNoAuth(ctx)` | `api.WithNoAuth(ctx, true)`; new `api.IsNoAuth(ctx)` |
  | `api.WithConflictAsError(ctx)` | `api.WithConflictAsError(ctx, true)`; new `api.IsConflictAsError(ctx)` |
  | `api.WithNotFoundAsError(ctx)` | `api.WithNotFoundAsError(ctx, true)`; new `api.IsNotFoundAsError(ctx)` |
  | `api.WithApprovalScope(ctx)` | `api.WithApprovalScope(ctx, true)`; new `api.IsApprovalScope(ctx)` |
  | (none) | new `api.IsNoAccept(ctx)` for `api.WithNoAccept` |
  | `api.ShouldRedactHeaders(ctx)` | `api.IsRedactHeaders(ctx)` |
  | `api.ProcessingMode(ctx)` | `mode, ok := api.ProcessingModeFromContext(ctx)` |
  | `api.ExtraHeaders(ctx)` | `headers, ok := api.ExtraHeadersFromContext(ctx)` |
  | `api.ExtraQueryParams(ctx)` | `params, ok := api.ExtraQueryParamsFromContext(ctx)` |

  `WithX(ctx, false)` switches the option off again for the calls made with the returned context.
* **Breaking**: methods which return raw bytes are `Download`, and the two names which contained `All` without being an iterator are changed:

  | Before | After |
  |---|---|
  | `Binaries.Get(ctx, id)` | `Binaries.Download(ctx, id)` |
  | `Events.Binaries.Get(ctx, eventID)` | `Events.Binaries.Download(ctx, eventID)` |
  | `TrustedCertificates.RevocationList.List(ctx, opt)` | `TrustedCertificates.RevocationList.Download(ctx, opt)` |
  | `Users.ListGroupsWithUserAll(ctx, opt)` | `Users.ListAllGroupsWithUser(ctx, opt)` |
  | `Tenants.UsageStatistics.ListSummaryAllTenants(ctx, opt)` | `Tenants.UsageStatistics.ListTenantSummaries(ctx, opt)` |
  | `Alarms.Subscribe(ctx, id, out)` | `Alarms.SubscribeStream(ctx, id)` (as events, measurements and operations) |
* **Breaking**: sub-services and constructors:

  | Before | After |
  |---|---|
  | `microservices.Service.BootstrapUser` and `Loggers` (values) | pointers (`*bootstrapuser.Service`, `*loggers.Service`); method calls are unchanged |
  | `Alarms.DeviceResolver`, `Events.DeviceResolver`, `Measurements.DeviceResolver`, `Operations.DeviceResolver`, `Notification2.DeviceResolver` | unexported; use `managedobjects.ByName`, `ByExternalID`, `ByQuery`, `ByID` |
  | the 76 `NewService(*httpcore.Service, ...)` constructors, `devices.NewServiceWithManagedObjects`, `microservices.NewServiceWithApplications` | unexported; `api.NewClient` is the entry point (no outside code could call them, `httpcore` is internal) |
* The unexported constructors are registered in `pkg/c8y/internal/servicefactory` by the `init` function of each service package, because Go cannot call an unexported function of another package and the `api` package (and parent services) build the services of other packages.

#### Step 2: references and resolvers

Second step of the change `openspec/changes/archive/2026-12-04-one-crud-shape`. No request changes: every call sends the same method, path, query, headers and body as before, and the text of every error is unchanged. go-c8y-cli v3 is updated in the same round.

* **Breaking**: a reference is a plain `string`: an id, or a resolver form (`name:`, `ext:<type>:<id>`, `query:`, or a prefix registered with `RegisterResolver`). The typed references and the empty `Ref` structs with `NewRef()` are removed; the `By*` functions are package functions which return `string`. Pass the string itself, there is nothing to convert.

  | Before | After |
  |---|---|
  | `agents.AgentRef(x)`, `devicegroups.GroupRef(x)`, `deviceprofiles.DeviceProfileRef(x)`, `smartgroups.SmartGroupRef(x)`, `configuration.ConfigurationRef(x)` | `x` |
  | `usergroups.GroupRef`, `users.UserRef` (the `ID` field of the options) | `string` |
  | `managedobjects.DeviceRef`, the type of `Source`, `DeviceID` and `AgentID` in the options of alarms, events, measurements and operations | `string`; `managedobjects.DeviceRef(x)` becomes `x` |
  | `managedobjects.ByName(n)` and the other `By*` functions returned `DeviceRef`, `AgentRef`, `GroupRef`, `UserRef` | return `string` |
  | `dtm.AssetRef`, `dtm.AssetByID`, `dtm.AssetByExternalID`, `dtm.AssetByName`, `dtm.AssetByQuery` | `string`, `dtm.ByID`, `dtm.ByExternalID`, `dtm.ByName`, `dtm.ByQuery` |
  | `firmwareitems.NewRef().ByName(n)`, `softwareitems.NewRef().ByName(n, t)`, `configuration.NewRef().ByID(id)`, ... (six `Ref` types) | `firmwareitems.ByName(n)`, `softwareitems.ByName(n, t)`, `configuration.ByID(id)`, ... |
  | `firmwareversions.NewRef().ByVersion(v, fw)`, `firmwarepatches.NewRef().ByVersionAndDependency(v, d, fw)`, `softwareversions.NewRef().ByVersionAndName(v, n)` | `firmwareversions.ByVersion(v, fw)`, `firmwarepatches.ByVersionAndDependency(v, d, fw)`, `softwareversions.ByVersionAndName(v, n)` |
* **Breaking**: `ResolveID` has one shape, `ResolveID(ctx, [parent string,] ref string, meta map[string]any) (string, error)`, with unnamed results. `meta` may be nil. The tenant of a user group or trusted certificate lookup comes from the context, so the `tenant` parameter is removed.

  | Before | After |
  |---|---|
  | `UserGroups.ResolveID(ctx, tenant, ref)` | `UserGroups.ResolveID(api.WithTenant(ctx, tenant), ref, nil)` (without `WithTenant` the tenant of the client is used) |
  | `TrustedCertificates.ResolveID(ctx, tenant, ref)` | `TrustedCertificates.ResolveID(api.WithTenant(ctx, tenant), ref, nil)` |
  | `RemoteAccess.Configurations.ResolveID(ctx, deviceID, ref)` | `RemoteAccess.Configurations.ResolveID(ctx, deviceID, ref, nil)` |
  | `managedobjects.DeviceResolver.ResolveID(ctx, DeviceRef, meta)` | `ResolveID(ctx, string, meta)` |
  | `repository/*.Resolver`, `repository/*.NewResolver`, the `Resolver` field of the repository services | unexported; use `ResolveID` of the service |

  The lookups of user groups, trusted certificates and remote access configurations now fill `meta` (`id`, `name`, `source`) like the other resolvers.
* **Breaking**: a reference which matches more than one resource returns a `*core.AmbiguousError` (`api.AmbiguousError`), matched by `errors.Is(err, api.ErrAmbiguous)` and `api.IsAmbiguous(err)`, inside the usual `*api.LookupError`. It has `Resource`, `Reference` and `Matches` (the ids). The message is unchanged, so output which prints it does not change.

  | Before | After |
  |---|---|
  | `errors.Is(err, dtm.ErrAmbiguousAssetRef)` | `api.IsAmbiguous(err)` |
  | matching the text `ambiguous user "x": 2 matches (...)` of `ResolveID` of users, tenants and binaries | `api.IsAmbiguous(err)`, or `errors.As` with `*api.AmbiguousError` |
* **Breaking**: `client.Repository.Firmware` and `client.Repository.Software` no longer embed the service of the items; it is the field `Items`, next to `Versions` and `Patches`:

  | Before | After |
  |---|---|
  | `client.Repository.Firmware.Get(ctx, ref, opt)`, `.Create`, `.List`, `.ResolveID`, ... | `client.Repository.Firmware.Items.Get(ctx, ref, opt)`, ... |
  | `client.Repository.Software.Get(ctx, ref, opt)`, `.UpsertByName`, ... | `client.Repository.Software.Items.Get(ctx, ref, opt)`, ... |

#### Step 3: option fields and one home per concept

Third step of the change `openspec/changes/archive/2026-12-04-one-crud-shape`. Every other request is unchanged: the method, path, query, headers and body of each call are those of the step before, which `TestRepositoryConfigurationRequests` and `TestDeleteForceCascadeNilKeepsTheDefault` check. go-c8y-cli v3 is updated in the same round.

* **Breaking**: the tenant of an options struct is `Tenant` (27 fields named `TenantID`: `trustedcertificates` 12, `userroles` 6, `usergroups` 3, `applications` 2, and `loginoptions`, `microservices`, `devicestatistics`, `devicepermissions`). The value goes where it did before (the `{tenantId}` path parameter, or the `tenantId` query parameter of the login options). The generated field is renamed in the overlay (`fields: tenantId: name: Tenant`, new in `tools/c8ygen`):

  | Before | After |
  |---|---|
  | `trustedcertificates.GetOptions{TenantID: t}`, `...ListOptions`, `...CreateOptions`, ... | `trustedcertificates.GetOptions{Tenant: t}`, ... |
  | `userroles/users.ListOptions{TenantID: t}`, `usergroups/users.ListOptions{TenantID: t}`, ... | `Tenant: t` |
  | `applications.ListByTenantOptions{TenantID: t}`, `microservices.CreateOptions{TenantID: t}`, `devicestatistics.ListOptions{TenantID: t}`, `loginoptions.ListOptions{TenantID: t}` | `Tenant: t` |
* **Breaking**: `ForceCascade` of the delete options of configurations, firmware items, versions and patches, and software versions is `*bool`; nil keeps the request of the zero value before (`forceCascade=false`). `softwareitems.DeleteOptions.SkipCascade` is replaced by `ForceCascade *bool`, where nil sends `forceCascade=true` as `SkipCascade: false` did:

  | Before | After |
  |---|---|
  | `firmwareitems.DeleteOptions{ForceCascade: true}` (and versions, patches, `softwareversions`, `configuration`) | `DeleteOptions{ForceCascade: new(true)}` |
  | `firmwareitems.DeleteOptions{}` | `DeleteOptions{}` (sends `forceCascade=false`) |
  | `softwareitems.DeleteOptions{SkipCascade: true}` | `softwareitems.DeleteOptions{ForceCascade: new(false)}` |
  | `softwareitems.DeleteOptions{}` | `softwareitems.DeleteOptions{}` (sends `forceCascade=true`) |
* **Breaking**: three status fields have the typed enum of package `types`:

  | Before | After |
  |---|---|
  | `bulkoperations.ListOperationsOptions{Status: "FAILED"}` | `Status: types.OperationStatusFailed` |
  | `certificateauthority.CreateOptions{Status: "ENABLED"}` | `Status: types.TrustedCertificateStatusEnabled` |
  | `registration.UpdateOptions{Status: "ACCEPTED"}` | `Status: types.DeviceRequestStatusPendingAccepted` |
* Every `ManagedObjectID` of `RemoteAccess.Configurations` (`List`, `Get`, `Create`, `Update`, `Delete`, `Detect`, `ResolveID`) accepts the resolver forms of the `Source` fields (`name:`, `ext:<type>:<id>`, `query:`) besides an id; an id is used without a lookup. **Breaking**: `remoteaccess_configurations.ListOptions.ManagedObjectRef` and `ListOptions.Resolve` are removed, put the reference in `ManagedObjectID`.
* **Breaking**: one configuration service. The package `api/configuration` and `Client.Configuration` are deleted; use `Client.Repository.Configuration`, which gained what was missing. `Update` takes `UpdateOptions{Body, File}` (the file is uploaded as a binary, its url is written onto the body and the binary is linked as a child addition), `CreateOptions` gained `Body` (typed fields which are not empty are applied over it) and `File` works with it, `ListOptions` gained `Description`, `Query` (an extra filter), `OrderBy`, `Unordered` (no `$orderby`) and the detail flags of `GetOptions`, and `ListAll` honors `Strategy`. A reference of `ResolveID` can be `id:<id>`:

  | Before | After |
  |---|---|
  | `client.Configuration.Get(ctx, ref, opt)` | `client.Repository.Configuration.Get(ctx, ref, opt)` (returns `jsonmodels.Configuration`) |
  | `client.Configuration.CreateRaw(ctx, body)` | `client.Repository.Configuration.Create(ctx, configuration.CreateOptions{Body: body})` |
  | `client.Configuration.Create(ctx, configuration.CreateOptions{Body: b, File: f})` | `client.Repository.Configuration.Create(ctx, configuration.CreateOptions{Body: b, File: f})` |
  | `client.Configuration.UpdateRaw(ctx, ref, body)` | `client.Repository.Configuration.Update(ctx, ref, configuration.UpdateOptions{Body: body})` |
  | `client.Configuration.Update(ctx, ref, configuration.UpdateOptions{Body: b, File: f})` | `client.Repository.Configuration.Update(ctx, ref, configuration.UpdateOptions{Body: b, File: f})` |
  | `client.Repository.Configuration.Update(ctx, ref, body)` | `client.Repository.Configuration.Update(ctx, ref, configuration.UpdateOptions{Body: body})` |
  | `client.Configuration.ListAll(ctx, configuration.ListOptions{Query: fullQuery})` | `client.Repository.Configuration.ListAll(ctx, configuration.ListOptions{Name: n, ConfigurationType: t, OrderBy: "name"})` (the type filter is always added) |
  | `client.Configuration.ListAll(ctx, configuration.ListOptions{Query: queryWithoutOrderBy})` | `client.Repository.Configuration.ListAll(ctx, configuration.ListOptions{Name: n, Unordered: true})` |
  | `client.Configuration.Delete(ctx, ref, configuration.DeleteOptions{ForceCascade: p})` | `client.Repository.Configuration.Delete(ctx, ref, configuration.DeleteOptions{ForceCascade: p})` |
  | `configuration.TypeConfiguration`, `configuration.ByName(n)` of `api/configuration` | `repository/configuration.FragmentConfiguration`, `repository/configuration.ByName(n)` |

  Two differences remain: `Delete` of a reference which matches no configuration returns the lookup error as before (it is not skipped), and the error of a lookup by name reads `configuration not found: name=<name>` where the deleted service said `configuration not found: <name>`. A reference `name:<name>:<type>` is a name and a configuration type, as `Repository.Configuration` has always resolved it. Callers of `Repository.Configuration` get the requests of the deleted service: `List` no longer sets the `Accept` header, its filter has `configurationType` before `name`, a lookup by name orders by `name` only, a `query:` lookup sends `type eq 'c8y_ConfigurationDump' and <query>` without the parentheses around the type, and `Delete` of a reference which matches no configuration returns the lookup error where it was skipped before.
* **Breaking**: the 31 copies of `jsonmodels` types in package `model` without a user in the module are deleted (`Alarm`, `ApplicationReference`, `ApplicationVersion`, `AuditRecord`, `Binary`, `BulkNewDeviceRequestDetails`, `DeviceAccessToken`, `Event`, `EventBinary`, `Identity`, `LoginOption`, `Measurement`, `MicroserviceBinary`, `MicroserviceSetting`, `MicroserviceUser`, `OAIToken`, `RemoteAccessConfiguration`, `RetentionRule`, `Software`, `SoftwareVersion`, `SupportedMeasurements`, `SupportedSeries`, `SystemOption`, `Tenant`, `TenantOption`, `TenantUsageStatistics`, `TenantUsageStatisticsSummary`, `TrustedCertificate`, `User`, `UserGroup`, `UserReference`) with the collection types and constructors which used them (`model.NewTrustedCertificate`, `model.NewTrustedCertificateRevocationCollectionFromCertificates`, `model.NewSoftware`, `model.NewApplicationReference`, `model.NewUserReference`). A request body is a `map[string]any`, a `json.RawMessage` or any struct of the caller; a response is read with the `jsonmodels` type. `model.Application`, `Feature`, `ManagedObject`, `Microservice` and `Operation` stay as request types; `model.Application` lost `ApplicationVersions` and `model.ManagedObject` lost `ExternalIDs`, which were typed with deleted types.
* **Breaking**: the five typed enums moved from `model` to `types`; `spec` keeps its generated untyped aliases. The generated `alarms.ListOptions.Status` and `Severity` follow (c8ygen type map in `docs/c8y-oas.overlay.yml`):

  | Before | After |
  |---|---|
  | `model.AlarmSeverity`, `model.AlarmSeverityMajor`, ..., `model.NewAlarmSeverity(...)` | `types.AlarmSeverity`, `types.AlarmSeverityMajor`, ..., `types.NewAlarmSeverity(...)` |
  | `model.AlarmStatus`, `model.AlarmStatusActive`, ... | `types.AlarmStatus`, `types.AlarmStatusActive`, ... |
  | `model.ApplicationType`, `model.ApplicationTypeMicroservice`, `model.ApplicationTypeHosted` (variables) | `types.ApplicationType`, `types.ApplicationTypeMicroservice`, `types.ApplicationTypeHosted` (constants), new `types.ApplicationTypeExternal` |
  | `model.RetentionRuleDataType`, `model.RetentionRuleDataTypeAlarm`, ... | `types.RetentionRuleDataType`, `types.RetentionRuleDataTypeAlarm`, ... |
  | `model.TrustedCertificateStatus`, `model.TrustedCertificateStatusEnabled`, `...Disabled` | `types.TrustedCertificateStatus`, `types.TrustedCertificateStatusEnabled`, `...Disabled` |

#### Step 4a: CRUD shape of the inventory family

Fourth step of the change `openspec/changes/archive/2026-12-04-one-crud-shape`, for managed objects, devices, agents, device groups, device profiles, smart groups, the three child services and the repository services (software, firmware and configuration). Every call which exists before and after sends the same method, path, query, headers and body, and the options have `Body` first: `Create(ctx, CreateOptions{Body: body})` sends `body` as it is. go-c8y-cli v3 is updated in the same round.

* **Breaking**: `Create` and `Update` of the managed-object family take the options, with the body in `opt.Body`. The options also have the typed fields `Name`, `Type` and `Fragments` (a `model.Fragment` is deep-merged under its key); they are applied over `Body` when they are set, and a `Body` which no typed field changes is sent unchanged. `CreateOptions.Document()` and `UpdateOptions.Document()` return the body which will be sent. `agents`, `devicegroups`, `deviceprofiles`, `smartgroups` and `devices` use the options of `managedobjects` (`type CreateOptions = managedobjects.CreateOptions`), and still add the fragments of their kind to a map body.
* **Breaking**: `Update` of software items, software versions, firmware items, firmware versions and firmware patches takes `UpdateOptions` (the options of `managedobjects`); `softwareitems.Create` takes `CreateOptions{Body, Annotations}`; `firmwareitems.CreateOptions` has a `Body` and `CreateRaw` is removed (a `Body` is sent as it is, the typed fields go over it). The child services take `CreateOptions{Body}` to create and an empty `GetOptions` to get.
* **Breaking**: `GetOrCreate(ctx, ref, opt)` and `Upsert(ctx, ref, opt)` replace the `GetOrCreateBy*`, `GetOrCreateWith`, `UpsertBy*` and `UpsertWith` variants. The `ref` is the lookup (an id or a `By*` reference); the options are what `Create` would send. The result has `Meta["found"]`. A lookup which fails with anything but "not found" fails the call (nothing is created).

  | Before | After |
  |---|---|
  | `ManagedObjects.Create(ctx, body)`, `Devices.Create`, `Agents.Create`, `DeviceGroups.Create`, `DeviceProfiles.Create`, `SmartGroups.Create` | `...Create(ctx, managedobjects.CreateOptions{Body: body})`, or `{Name: n, Type: t}` |
  | `ManagedObjects.Update(ctx, ref, body)` (and the same on the other five) | `...Update(ctx, ref, managedobjects.UpdateOptions{Body: body})` |
  | `ChildAdditions.Create(ctx, parent, body)` (also `ChildAssets`, `ChildDevices`) | `...Create(ctx, parent, childadditions.CreateOptions{Body: body})` |
  | `ChildAdditions.Get(ctx, parent, child)` | `...Get(ctx, parent, child, childadditions.GetOptions{})` |
  | `ManagedObjects.GetOrCreateByName(ctx, name, typ, body)` | `ManagedObjects.GetOrCreate(ctx, managedobjects.ByName(name), managedobjects.CreateOptions{Type: typ, Body: body})` (a `Type` narrows the name lookup) |
  | `ManagedObjects.GetOrCreateByFragment(ctx, frag, body)` | `GetOrCreate(ctx, managedobjects.ByQuery("has(" + frag + ")"), CreateOptions{Body: body})` |
  | `ManagedObjects.GetOrCreateWith(ctx, body, query)` | `GetOrCreate(ctx, managedobjects.ByQuery(query), CreateOptions{Body: body})` |
  | `ManagedObjects.GetOrCreateByExternalID(ctx, GetOrCreateByExternalIDOptions{ExternalIDType: t, ExternalID: id, Body: body})` | `GetOrCreate(ctx, managedobjects.ByExternalID(t, id), CreateOptions{Body: body})` (the identity is created together with the managed object, as before) |
  | `Devices.GetOrCreateByName`, `ByFragment`, `With`, `ByExternalID` | `Devices.GetOrCreate(ctx, ref, opt)`, which also adds the `c8y_IsDevice` fragment to a device it creates |
  | `Configuration.GetOrCreate(ctx, opt)`, `Configuration.UpsertByName(ctx, opt)` | `GetOrCreate(ctx, configuration.ByName(name, type), opt)`, `Upsert(ctx, configuration.ByName(name, type), opt)` |
  | `Repository.Firmware.Items.GetOrCreate(ctx, opt)`, `UpsertByName(ctx, opt)`, `CreateRaw(ctx, body)` | `GetOrCreate(ctx, firmwareitems.ByName(name), opt)`, `Upsert(ctx, firmwareitems.ByName(name), opt)`, `Create(ctx, CreateOptions{Body: body})` |
  | `Repository.Software.Items.GetOrCreateByName(ctx, n, t, body, annotations...)`, `UpsertByName(...)` | `GetOrCreate(ctx, softwareitems.ByName(n, t), softwareitems.CreateOptions{Body: body, Annotations: annotations})`, `Upsert(...)` |
  | `Repository.Software.Items.GetOrCreateWith(ctx, query, body)`, `UpsertWith(ctx, query, body)` | `GetOrCreate(ctx, softwareitems.ByQuery(query), CreateOptions{Body: body})`, `Upsert(...)` |
  | `Repository.Firmware.Versions.GetOrCreateVersion(ctx, opt)`, `UpsertByVersion(ctx, opt)` | `GetOrCreate(ctx, firmwareversions.ByVersion(v, id), opt)` or `ByVersionAndName(v, name)`; `Upsert(...)`; the same for software versions |
  | `Repository.Firmware.Versions.UpsertWith(ctx, query, opt)`, `Repository.Software.Versions.UpsertWith(...)` | removed: use `Upsert` with `ByVersion` or `ByVersionAndName`, or `List` with the query and `Update` |
  | `Repository.Firmware.Patches.GetOrCreatePatch(ctx, opt)`, `UpsertByVersionAndDependency(ctx, opt)` | `GetOrCreate(ctx, firmwarepatches.ByVersionAndDependency(v, d, id), opt)`, `Upsert(...)` |
* `GetOrCreate` and `Upsert` of the repository services find the item with its reference resolver and read it with `Get`, so a lookup is a resolve plus a get where the variants listed one page. A name which contains a colon cannot be used in the `ByName` reference of software items, as before for `Get`.
* The three child services (child additions, assets and devices) share one implementation (`managedobjects/internal/childrefs`), and the agents, device groups, device profiles and smart groups share their `Get`, `Update`, `Delete` and `Create` (`internal/lookup.Family`); the repository services share the update, get-or-create and upsert flows (`repository/internal/repoitem`). The public types and their method sets are unchanged.
* `TestServiceShape` accepts the options of the service's own create (`CreateVersionOptions`, `CreatePatchOptions`) for `GetOrCreate` and `Upsert`, and `Name` of `managedobjects.UpdateOptions` is not an identity field.

#### Step 4b: CRUD shape of the time series and file services

Fifth step of the change `openspec/changes/archive/2026-12-04-one-crud-shape`, for alarms, events, measurements, operations, binaries, event binaries, bulk operations and audit records. Every call which exists before and after sends the same method, path, query, headers and body (`TestCRUDShape_TimeSeriesRequestsUnchanged` compares 45 calls with the requests recorded from the API before this step). go-c8y-cli v3 is updated in the same round.

* **Breaking**: `Get`, `Delete` and `Download` of these services take an options struct as the last parameter (`GetOptions`, `DeleteOptions`, `DownloadOptions`: empty, so that a later v2.x can add a field). The identity stays a positional `string`.
* **Breaking**: `CreateRaw` of alarms, events, measurements and operations and `UpsertRaw` of alarms are removed. `CreateOptions` has a `Body` first: it is the base document of the request, the typed fields which are not empty (`Source`, `Type`, `Text`, `Severity`, `Status`, `Time`, `DeviceID`, `Description`, `Fragments`) are applied over it, and a `Body` which no typed field changes is sent as it is. A device reference in the body (`source.id`, `deviceId`, `agentId`) is still resolved, and a typed `Source` or `DeviceID` replaces the one of the body. Without a `Body` the typed options send what they sent before (an alarm without `Time` gets the time of now). `Upsert` of alarms takes the same `CreateOptions`.
* **Breaking**: `Update` of alarms, events, operations and bulk operations takes `UpdateOptions{Body: body}`; `Create` of bulk operations and audit records takes `CreateOptions{Body: body}`.
* **Breaking**: the uploads of `binaries` and `eventbinaries` take `CreateOptions` (`Create`, and `Upsert` of event binaries) and `UpdateOptions` (`Update`). They have the fields of `core.UploadFileOptions` (`FilePath`, `Reader`, `Name`, `ContentType`, `Properties`, `ObjectIndent`, `Progress`); `type CreateOptions core.UploadFileOptions`, so convert with `binaries.CreateOptions(core.UploadFileOptions{...})` when you hold the core type. `binaries.UploadFileOptions` and `eventbinaries.UploadFileOptions` are removed.

  | Before | After |
  |---|---|
  | `Alarms.Get(ctx, id)`, `Events.Get`, `Measurements.Get`, `Operations.Get`, `BulkOperations.Get`, `AuditRecords.Get` | `...Get(ctx, id, alarms.GetOptions{})` (the options of the package) |
  | `Events.Delete(ctx, id)`, `Measurements.Delete`, `BulkOperations.Delete`, `Binaries.Delete`, `Events.Binaries.Delete` | `...Delete(ctx, id, events.DeleteOptions{})` |
  | `Binaries.Download(ctx, id)`, `Events.Binaries.Download(ctx, eventID)` | `Binaries.Download(ctx, id, binaries.DownloadOptions{})` |
  | `Alarms.CreateRaw(ctx, body)`, `Events.CreateRaw`, `Measurements.CreateRaw`, `Operations.CreateRaw` | `...Create(ctx, alarms.CreateOptions{Body: body})` |
  | `Alarms.UpsertRaw(ctx, body)` | `Alarms.Upsert(ctx, alarms.CreateOptions{Body: body})` |
  | `Alarms.Update(ctx, id, body)`, `Events.Update`, `Operations.Update`, `BulkOperations.Update` | `...Update(ctx, id, alarms.UpdateOptions{Body: body})` |
  | `BulkOperations.Create(ctx, body)`, `AuditRecords.Create(ctx, body)` | `...Create(ctx, bulkoperations.CreateOptions{Body: body})` |
  | `Binaries.Create(ctx, binaries.UploadFileOptions{...})`, `Binaries.Update(ctx, id, binaries.UploadFileOptions{...})` | `Binaries.Create(ctx, binaries.CreateOptions{...})`, `Binaries.Update(ctx, id, binaries.UpdateOptions{...})` |
  | `Events.Binaries.Create(ctx, id, eventbinaries.UploadFileOptions{...})`, `Upsert`, `Update` | `Events.Binaries.Create(ctx, id, eventbinaries.CreateOptions{...})`, `Upsert` (the same options), `Update` with `eventbinaries.UpdateOptions` |
* `Count` for events, measurements and operations is not part of this change (it is added after v2.0.0).
* `TestServiceShape` accepts `Name` of the upload options of the binaries (the file name of the multipart body) as it accepts the `Name` of `core.UploadFileOptions`. The create paths of alarms, events, measurements and operations share `internal/bodydoc` (the body of a create from `Body` and typed fields, and the metadata of the resolved source).

#### Step 4c: CRUD shape of the remaining services

Sixth step of the change `openspec/changes/archive/2026-12-04-one-crud-shape`, for users, user groups, user roles, trusted certificates, tenants and their options, identity, remote access configurations, applications, microservices, login options, UI plugins, Notification 2.0, features, retention rules, SMART REST templates, the data broker, DataHub, Data Preparation, device requests (`Devices.Registration`) and the digital twin manager. Every call which exists before and after sends the same method, path, query, headers and body (`TestCRUDShape_RestRequestsUnchanged` compares 132 calls with the requests recorded from the API before this step). go-c8y-cli v3 is updated in the same round.

* **Breaking**: the identity of a resource is a positional `string` parameter, not an options field. The tenant stays `opt.Tenant`. The options of `Get`, `Update` and `Delete` have no `ID`, `Fingerprint`, `Category`, `Key`, `Name`, `ManagedObjectID` or `ConfigurationID` field any more.
* **Breaking**: `Get`, `Delete` and `List` which took only a string take an options struct as the last parameter (`GetOptions`, `DeleteOptions`, `ListOptions`: empty, so that a later v2.x can add a field), and `Create` and `Update` take the body as `opt.Body` (`CreateOptions{Body: body}`, `UpdateOptions{Body: body}`).
* **Breaking**: `CreateRaw`, `UpdateRaw` and `CreateCredentialsRaw` of `Devices.Registration` and `CreateRaw` and `CreateTokenRaw` of `Notification2` are removed. The `CreateOptions`, `UpdateOptions`, `CreateCredentialsOptions` and `TokenOptions` have a `Body` first: it is the base document, the typed fields which are set are written over it, and a `Body` which no typed field changes is sent as it is. A device group reference in `groupId` (device requests) and a device reference in `source.id` (subscriptions) is still resolved. Without a `Body` the typed fields are sent as before.
* **Breaking**: `identity.Create` takes `identity.CreateOptions{ExternalID, Type}` (the whole request body), `Get` and `Delete` take the type and the external id as parameters, and `IdentityOptions` is only used by `SearchOptions` now.
* **Breaking**: `microservices.CreateOptions` (the options of `Deploy`) is `microservices.DeployOptions`, because `CreateOptions` is the options of `Create`. `logintokens.CreateTokenOptions` is `logintokens.CreateOptions`, `usagestatisticsfiles.Create` takes `usagestatisticsfiles.CreateOptions` (it took `ListOptions`; the same fields and the same query), `ui/plugins.CreateOptions` is `{Body}` (its `Plugin`, `SkipActivation` and `Version` fields were not used by any call), and `certificateauthority.GetOrCreate` takes `certificateauthority.CreateOptions`, which it passes to `Create` (it created with the empty options before).
* **Breaking** (digital twin manager): `Assets.Create`, `Assets.Update`, `SubAssets.Create` and `Definitions.Create`, `Update`, `GetOrCreate` and `Upsert` take the body in `dtm.CreateOptions{Body}`, `dtm.UpdateOptions{Body}` and `dtm.UpdateDefinitionOptions{Body}`. `Assets.GetOrCreate` and `Assets.Upsert` take the external id as a parameter and the options of `Create` (`Annotations` replaces the variadic annotations, `SkipCompare` is a field of `CreateOptions`); `SubAssets.GetOrCreate` takes the parent and the external id. `dtm.AssetCreateOptions` and `dtm.AssetUpsertOptions` are removed. `Definitions.Get`, `Update` and `Delete` keep `GetDefinitionOptions`, `UpdateDefinitionOptions` and `DeleteDefinitionOptions` (permanent entries of the exception table: the assets of the package declare `GetOptions`, `UpdateOptions` and `DeleteOptions` with other fields). The digital twin manager is not used by go-c8y-cli.

  | Before | After |
  |---|---|
  | `Users.Get(ctx, users.GetOptions{ID: id, Tenant: t})`, `UserGroups.Get`, `TrustedCertificates.Get` (`Fingerprint`), `UserRoles.Get` (`Name`) | `Users.Get(ctx, id, users.GetOptions{Tenant: t})`, `UserGroups.Get(ctx, id, ...)`, `TrustedCertificates.Get(ctx, fingerprint, ...)`, `UserRoles.Get(ctx, name, userroles.GetOptions{})` |
  | `Users.Delete(ctx, users.DeleteOptions{ID: id})`, `UserGroups.Delete`, `TrustedCertificates.Delete` | `Users.Delete(ctx, id, users.DeleteOptions{})`, ... |
  | `Users.Update(ctx, users.UpdateOptions{ID: id}, body)`, `UserGroups.Update`, `TrustedCertificates.Update` | `Users.Update(ctx, id, users.UpdateOptions{Body: body})`, ... |
  | `Users.Create(ctx, body)`, `UserGroups.Create`, `Tenants.Create`, `Tenants.Options.Create`, `Applications.Create`, `Microservices.Create`, `LoginOptions.Create`, `RetentionRules.Create`, `DataHub.Jobs.Create`, `UserRoles.Inventory.Create` | `...Create(ctx, users.CreateOptions{Body: body})` (the options of the package) |
  | `TrustedCertificates.Create(ctx, opt, body)` | `TrustedCertificates.Create(ctx, trustedcertificates.CreateOptions{Tenant: t, Body: body})` |
  | `TrustedCertificates.CertificateAuthority.Update(ctx, opt, body)` | `...Update(ctx, certificateauthority.UpdateOptions{Tenant: t, Body: body})` |
  | `Tenants.Options.Get(ctx, tenantoptions.GetOptions{Category: c, Key: k})`, `Delete`, `Update(ctx, tenantoptions.UpdateOptions{Category: c, Key: k, Body: b})`, `Tenants.SystemOptions.Get` | `Tenants.Options.Get(ctx, c, k, tenantoptions.GetOptions{})`, `Delete(ctx, c, k, ...)`, `Update(ctx, c, k, tenantoptions.UpdateOptions{Body: b})`, `SystemOptions.Get(ctx, c, k, ...)` |
  | `Identity.Get(ctx, identity.IdentityOptions{Type: t, ExternalID: x})`, `Identity.Delete` | `Identity.Get(ctx, t, x, identity.GetOptions{})`, `Identity.Delete(ctx, t, x, identity.DeleteOptions{})` |
  | `Identity.Create(ctx, id, identity.IdentityOptions{...})`, `Identity.List(ctx, id)` | `Identity.Create(ctx, id, identity.CreateOptions{...})`, `Identity.List(ctx, id, identity.ListOptions{})` |
  | `RemoteAccess.Configurations.Get(ctx, remoteaccess_configurations.GetOptions{ManagedObjectID: d, ConfigurationID: c})`, `Delete`, `Update(ctx, ...UpdateOptions{ManagedObjectID: d, ConfigurationID: c, Body: b})` | `...Get(ctx, d, c, ...GetOptions{})`, `Delete(ctx, d, c, ...DeleteOptions{})`, `Update(ctx, d, c, ...UpdateOptions{Body: b})` |
  | `Tenants.Get(ctx, id)`, `Applications.Get(ctx, id)`, `Microservices.Get`, `LoginOptions.Get`, `UIPlugins.Get`, `Notification2.Get`, `Features.Get`, `RetentionRules.Get`, `SmartRestTemplates.Get`, `DataBroker.Get`, `DataHub.Jobs.Get`, `DataPreparation.Rules.Get`, `Devices.Registration.Get`, `UserRoles.Inventory.Get`, `Tenants.UsageStatisticsFiles.Get`, `Microservices.BootstrapUser.Get` and the matching `Delete` | `...Get(ctx, id, tenants.GetOptions{})`, `...Delete(ctx, id, ...DeleteOptions{})` (the options of the package) |
  | `Tenants.Update(ctx, id, body)`, `Applications.Update`, `Microservices.Update`, `LoginOptions.Update`, `UIPlugins.Update`, `Features.Update`, `RetentionRules.Update`, `DataBroker.Update`, `UserRoles.Inventory.Update` | `...Update(ctx, id, tenants.UpdateOptions{Body: body})` |
  | `UIPlugins.Create(ctx, plugin)` | `UIPlugins.Create(ctx, plugins.CreateOptions{Body: plugin})` |
  | `Users.Current.Get(ctx)`, `Applications.Current.Get(ctx)`, `Microservices.Current.Get(ctx)`, `Features.List(ctx)` | `...Get(ctx, currentuser.GetOptions{})`, `Features.List(ctx, features.ListOptions{})` |
  | `Users.Current.Update(ctx, body)`, `Applications.Current.Update(ctx, body)` | `...Update(ctx, currentuser.UpdateOptions{Body: body})` |
  | `Features.Tenants.List(ctx, key)`, `Features.Tenants.Delete(ctx, key)`, `Microservices.Loggers.List(ctx, name)`, `Microservices.Loggers.Get(ctx, name, logger)` | `...List(ctx, key, tenantoverrides.ListOptions{})`, `...Delete(ctx, key, tenantoverrides.DeleteOptions{})`, `Loggers.List(ctx, name, loggers.ListOptions{})`, `Loggers.Get(ctx, name, logger, loggers.GetOptions{})` |
  | `LoginOptions.AccessMappings.Get(ctx, typeOrID, id)`, `Delete`, `List(ctx, typeOrID)`, `Create(ctx, typeOrID, body)`, `Update(ctx, typeOrID, id, body)`, and `InventoryAccessMappings` | `...Get(ctx, typeOrID, id, accessmappings.GetOptions{})`, `Delete`, `List(ctx, typeOrID, accessmappings.ListOptions{})`, `Create(ctx, typeOrID, accessmappings.CreateOptions{Body: body})`, `Update(ctx, typeOrID, id, accessmappings.UpdateOptions{Body: body})` |
  | `Applications.Versions.Update(ctx, appID, version, tags)` | `Applications.Versions.Update(ctx, appID, version, versions.UpdateOptions{Tags: tags})` |
  | `UIApplicationPlugins.List(ctx, appID)`, `UIApplicationPlugins.Delete(ctx, appID, plugins...)` | `...List(ctx, appID, applicationplugins.ListOptions{})`, `...Delete(ctx, appID, applicationplugins.DeleteOptions{Plugins: plugins})` |
  | `Devices.Registration.CreateRaw(ctx, body)`, `UpdateRaw(ctx, id, body)`, `CreateCredentialsRaw(ctx, body)` | `Create(ctx, registration.CreateOptions{Body: body})`, `Update(ctx, id, registration.UpdateOptions{Body: body})`, `CreateCredentials(ctx, registration.CreateCredentialsOptions{Body: body})` |
  | `Notification2.CreateRaw(ctx, body)`, `Notification2.CreateTokenRaw(ctx, body)` | `Create(ctx, notification2.CreateOptions{Body: body})`, `CreateToken(ctx, notification2.TokenOptions{Body: body})` |
  | `Notification2.Delete(ctx, id)`, `Devices.Registration.Delete(ctx, id)` | `...Delete(ctx, id, notification2.DeleteOptions{})` |
  | `DataPreparation.Rules.Get(ctx, name)`, `Delete(ctx, name)`, `DataPreparation.Diagnostics.Download(ctx)` | `Rules.Get(ctx, name, dataprep.GetOptions{})`, `Delete(ctx, name, dataprep.DeleteOptions{})`, `Diagnostics.Download(ctx, dataprep.DownloadOptions{})` |
  | `microservices.CreateOptions` (of `Deploy`), `logintokens.CreateTokenOptions` | `microservices.DeployOptions`, `logintokens.CreateOptions` |
  | `Tenants.UsageStatisticsFiles.Create(ctx, usagestatisticsfiles.ListOptions{...})` | `...Create(ctx, usagestatisticsfiles.CreateOptions{...})` |
  | `TrustedCertificates.CertificateAuthority.GetOrCreate(ctx, certificateauthority.GetOptions{Tenant: t})` | `...GetOrCreate(ctx, certificateauthority.CreateOptions{Tenant: t})` |
  | `DigitalTwin.Assets.Create(ctx, body, dtm.WriteOptions{...})`, `Update(ctx, ref, body, dtm.WriteOptions{...})` | `Assets.Create(ctx, dtm.CreateOptions{Body: body, WriteOptions: ...})`, `Update(ctx, ref, dtm.UpdateOptions{Body: body, WriteOptions: ...})` |
  | `DigitalTwin.Assets.GetOrCreate(ctx, dtm.AssetCreateOptions{ExternalID: x, Body: b}, annotations...)`, `Upsert(ctx, dtm.AssetUpsertOptions{...}, annotations...)` | `Assets.GetOrCreate(ctx, x, dtm.CreateOptions{Body: b, Annotations: annotations})`, `Upsert(ctx, x, dtm.CreateOptions{Body: b, Annotations: annotations, SkipCompare: ...})` |
  | `DigitalTwin.Assets.SubAssets.Create(ctx, parent, body)`, `GetOrCreate(ctx, parent, dtm.AssetCreateOptions{...}, annotations...)` | `SubAssets.Create(ctx, parent, dtm.CreateOptions{Body: body})`, `GetOrCreate(ctx, parent, x, dtm.CreateOptions{...})` |
  | `DigitalTwin.Assets.LinkedSeries.Delete(ctx, asset, fragment, series)` | `...Delete(ctx, asset, fragment, series, dtm.DeleteOptions{})` |
  | `DigitalTwin.Definitions.<Kind>.Create(ctx, body)`, `GetOrCreate(ctx, body)`, `Upsert(ctx, body)`, `Update(ctx, identifier, body, dtm.UpdateDefinitionOptions{...})` | `...Create(ctx, dtm.CreateOptions{Body: body})`, `GetOrCreate(ctx, dtm.CreateOptions{Body: body})`, `Upsert(ctx, ...)`, `Update(ctx, identifier, dtm.UpdateDefinitionOptions{Body: body, Contexts: ...})` |
* The `Tenant` field is new in `users.CreateOptions` and `usergroups.CreateOptions` (as in the options of `Update` and `Delete`); it is empty by default, which sends the request as before. The new options of the requests with a body are `opt.Body`; the CHANGELOG entries of step 4a and 4b describe how the typed fields are applied over it.
* The request of `Devices.Registration.CreateRaw` resolved a group reference in `groupId`; `Create` does the same when `opt.Body` is set, and sends the typed fields as before (no lookup) when it is not.

#### Round 3, part a: request methods of alarms, applications, DataHub, Data Preparation, devices and the digital twin manager

First part of round 3 of the change `openspec/changes/archive/2026-12-04-one-crud-shape`: the request methods outside the core verbs of these services have the general shape `(ctx, <identity string>..., opt <Method>Options)`. The identity (and the name and the key of a hosted application, the external ID of a device) is a positional `string`, the options type is named `<Method>Options` and is the last parameter, and the body and the extra parameters (tags, items, series, the model) are fields of the options. A method without options takes an empty struct (`It has no fields yet.`). The requests are the same as before (method, path, query, headers, body; checked by `TestRound3a_RequestsUnchanged`), with one fix: `Applications.ListByName` no longer adds the query parameter `Name`, the name is only in the path of the request. go-c8y-cli v3 is updated in the same round.

* **Breaking**: methods without options take an empty `<Method>Options{}`:

  | Before | After |
  |---|---|
  | `Applications.DeleteBinary(ctx, id, binaryID)` | `Applications.DeleteBinary(ctx, id, binaryID, applications.DeleteBinaryOptions{})` |
  | `Applications.DownloadBinary(ctx, id, binaryID)` | `Applications.DownloadBinary(ctx, id, binaryID, applications.DownloadBinaryOptions{})` |
  | `Applications.ListBinaries(ctx, id)` | `Applications.ListBinaries(ctx, id, applications.ListBinariesOptions{})` |
  | `Applications.ResetAuthType(ctx, id)` | `Applications.ResetAuthType(ctx, id, applications.ResetAuthTypeOptions{})` |
  | `Applications.Unsubscribe(ctx, tenantID, id)` | `Applications.Unsubscribe(ctx, tenantID, id, applications.UnsubscribeOptions{})` |
  | `Applications.Current.ListSubscriptions(ctx)` | `Applications.Current.ListSubscriptions(ctx, currentapplication.ListSubscriptionsOptions{})` |
  | `Applications.Current.SetAuthType(ctx, authType)` | `Applications.Current.SetAuthType(ctx, authType, currentapplication.SetAuthTypeOptions{})` |
  | `Applications.Versions.DeleteByTag(ctx, id, tag)` | `Applications.Versions.DeleteByTag(ctx, id, tag, versions.DeleteByTagOptions{})` |
  | `Applications.Versions.DeleteByVersion(ctx, id, version)` | `Applications.Versions.DeleteByVersion(ctx, id, version, versions.DeleteByVersionOptions{})` |
  | `Applications.Versions.ListByTag(ctx, id, tag)` | `Applications.Versions.ListByTag(ctx, id, tag, versions.ListByTagOptions{})` |
  | `Applications.Versions.ListByVersion(ctx, id, version)` | `Applications.Versions.ListByVersion(ctx, id, version, versions.ListByVersionOptions{})` |
  | `DataHub.GetTenant(ctx)` | `DataHub.GetTenant(ctx, datahub.GetTenantOptions{})` |
  | `DataHub.ListUsers(ctx)` | `DataHub.ListUsers(ctx, datahub.ListUsersOptions{})` |
  | `DataHub.Jobs.Cancel(ctx, id)` | `DataHub.Jobs.Cancel(ctx, id, jobs.CancelOptions{})` |
  | `DataPreparation.Rules.GetDraft(ctx, name)` | `DataPreparation.Rules.GetDraft(ctx, name, dataprep.GetDraftOptions{})` |
  | `Devices.CreateAccessToken(ctx)` | `Devices.CreateAccessToken(ctx, devices.CreateAccessTokenOptions{})` |
  | `Devices.ListSupportedMeasurements(ctx, id)` | `Devices.ListSupportedMeasurements(ctx, id, devices.ListSupportedMeasurementsOptions{})` |
  | `Devices.ListSupportedSeries(ctx, id)` | `Devices.ListSupportedSeries(ctx, id, devices.ListSupportedSeriesOptions{})` |
  | `DigitalTwin.Assets.Devices.Assign(ctx, asset, device)`, `Unassign` | `... Assign(ctx, asset, device, dtm.AssignOptions{})`, `Unassign(..., dtm.UnassignOptions{})` |
  | `DigitalTwin.Assets.SubAssets.Assign(ctx, parent, child)`, `Unassign` | `... Assign(ctx, parent, child, dtm.AssignOptions{})`, `Unassign(..., dtm.UnassignOptions{})` |
  | `DigitalTwin.Assets.LinkedSeries.GetSource(ctx, asset, fragment, series)` | `... GetSource(ctx, asset, fragment, series, dtm.GetSourceOptions{})` |
  | `DigitalTwin.Assets.LinkedSeries.DeleteSource(ctx, asset, fragment, series)` | `... DeleteSource(ctx, asset, fragment, series, dtm.DeleteSourceOptions{})` |
  | `DigitalTwin.Assets.LinkedSeries.SetLabel(ctx, asset, fragment, series, label)` | `... SetLabel(ctx, asset, fragment, series, label, dtm.SetLabelOptions{})` |
* **Breaking**: options types are renamed to `<Method>Options` (the options of an upload are a type of their own with the fields of `core.UploadFileOptions`, as `binaries.CreateOptions`):

  | Before | After |
  |---|---|
  | `Applications.Upload(ctx, id, applications.UploadFileOptions{...})` | `Applications.Upload(ctx, id, applications.UploadOptions{...})` (`applications.UploadFileOptions` is removed; `microservices.UploadFileOptions` is `core.UploadFileOptions`) |
  | `Devices.Registration.CreateBulk(ctx, registration.UploadFileOptions{...})` | `Devices.Registration.CreateBulk(ctx, registration.CreateBulkOptions{...})` |
  | `DataHub.Jobs.GetResults(ctx, id, jobs.ResultsOptions{...})` | `DataHub.Jobs.GetResults(ctx, id, jobs.GetResultsOptions{...})` |
  | `DataPreparation.Rules.WaitDeployed(ctx, name, dataprep.WaitOptions{...})`, and the `Wait` field of `DeployOptions`, `ApplyOptions` and `TestAndDeployOptions` | `... dataprep.WaitDeployedOptions{...}` |
  | `DataPreparation.Tests.Run(ctx, dataprep.RunTestsOptions{...})` | `DataPreparation.Tests.Run(ctx, dataprep.RunOptions{...})` |
  | `DigitalTwin.Assets.GetByExternalID(ctx, externalID, dtm.GetOptions{...})` | `DigitalTwin.Assets.GetByExternalID(ctx, externalID, dtm.GetByExternalIDOptions{...})` (the same fields) |
* **Breaking**: the identity moves out of the options into positional parameters:

  | Before | After |
  |---|---|
  | `Applications.DeployHosted(ctx, applications.DeployHostedOptions{Name: n, Key: k, ...})` | `Applications.DeployHosted(ctx, k, n, applications.DeployHostedOptions{...})` (an empty key or name keeps the default from the manifest) |
  | `Applications.ListByName(ctx, applications.ListByNameOptions{Name: n})` | `Applications.ListByName(ctx, n, applications.ListByNameOptions{})` |
  | `Devices.Enroll(ctx, devices.EnrollOptions{ExternalID: id, ...})` | `Devices.Enroll(ctx, id, devices.EnrollOptions{...})` |
  | `Devices.Enrollment.Enroll(ctx, enrollment.EnrollOptions{ExternalID: id, ...})` | `Devices.Enrollment.Enroll(ctx, id, enrollment.EnrollOptions{...})` |
  | `Devices.Registration.CreateCredentials(ctx, registration.CreateCredentialsOptions{ID: id, ...})` | `Devices.Registration.CreateCredentials(ctx, id, registration.CreateCredentialsOptions{...})` |
  | `Devices.Registration.Register(ctx, registration.RegisterOptions{ExternalIDType: t, ExternalID: id, Name: n, ...})` | `Devices.Registration.Register(ctx, t, id, n, registration.RegisterOptions{...})` (an empty type or name keeps the default) |
* **Breaking**: the body and the extra parameters are fields of the options (the options parameter is last):

  | Before | After |
  |---|---|
  | `Alarms.UpdateList(ctx, alarms.BulkUpdateOptions{...}, body)` | `Alarms.UpdateList(ctx, alarms.UpdateListOptions{Body: body, ...})` |
  | `Applications.Versions.CreateFromFile(ctx, id, file, version, tags)` | `Applications.Versions.CreateFromFile(ctx, id, file, version, versions.CreateFromFileOptions{Tags: tags})` |
  | `DataHub.Query(ctx, version, body)` | `DataHub.Query(ctx, version, datahub.QueryOptions{Body: body})` |
  | `DigitalTwin.Definitions.Properties.Compose(ctx, items)` | `... Compose(ctx, dtm.ComposeOptions{Items: items})` |
  | `DigitalTwin.Assets.LinkedSeries.Set(ctx, asset, series, dtm.WriteOptions{...})` | `... Set(ctx, asset, dtm.SetOptions{Series: series, WriteOptions: dtm.WriteOptions{...}})` |
  | `DigitalTwin.Assets.LinkedSeries.SetSource(ctx, asset, fragment, series, source, dtm.WriteOptions{...})` | `... SetSource(ctx, asset, fragment, series, dtm.SetSourceOptions{Source: source, WriteOptions: dtm.WriteOptions{...}})` |
  | `DigitalTwin.Apply(ctx, model, dtm.ApplyOptions{...})` | `DigitalTwin.Apply(ctx, dtm.ApplyOptions{Body: model, ...})` |
  | `DigitalTwin.Plan(ctx, model, dtm.ApplyOptions{...})` | `DigitalTwin.Plan(ctx, dtm.PlanOptions{Body: model, ...})` (`PlanOptions` has the fields of `ApplyOptions`) |
* The `round 3` entries of these services are removed from the exception table of `TestServiceShape`. The open decisions stay as they were: `Alarms.Upsert(ctx, opt)` has no reference, and the three options of `dtm.DefinitionService` keep their names.

#### Round 3, part b: request methods of features, inventory, login options, measurements, microservices, Notification 2.0 and the repository

Second part of round 3 of the change `openspec/changes/archive/2026-12-04-one-crud-shape`: the request methods outside the core verbs of these services have the general shape `(ctx, <identity string>..., opt <Method>Options)` (see part a). No request changes: every changed call sends the same method, path, query, headers and body as before (`pkg/c8y/api/crud_shape_round3b_test.go` compares them with the requests recorded before the step). go-c8y-cli v3 is updated in the same round.

* **Breaking**: methods without options take an empty `<Method>Options{}`:

  | Before | After |
  |---|---|
  | `Features.Enable(ctx, key)`, `Disable(ctx, key)` | `Features.Enable(ctx, key, features.EnableOptions{})`, `Disable(ctx, key, features.DisableOptions{})` |
  | `Features.Tenants.Enable(ctx, key)`, `Disable(ctx, key)` | `Features.Tenants.Enable(ctx, key, tenantoverrides.EnableOptions{})`, `Disable(ctx, key, tenantoverrides.DisableOptions{})` |
  | `Features.Tenants.EnableForTenant(ctx, key, tenantID)`, `DisableForTenant`, `DeleteForTenant` | `... EnableForTenant(ctx, key, tenantID, tenantoverrides.EnableForTenantOptions{})`, `DisableForTenant(..., tenantoverrides.DisableForTenantOptions{})`, `DeleteForTenant(..., tenantoverrides.DeleteForTenantOptions{})` |
  | `ManagedObjects.GetAvailability(ctx, id)` | `ManagedObjects.GetAvailability(ctx, id, managedobjects.GetAvailabilityOptions{})` |
  | `ManagedObjects.GetUser(ctx, id)` | `ManagedObjects.GetUser(ctx, id, managedobjects.GetUserOptions{})` |
  | `ManagedObjects.ListSupportedMeasurements(ctx, id)` | `ManagedObjects.ListSupportedMeasurements(ctx, id, managedobjects.ListSupportedMeasurementsOptions{})` |
  | `ManagedObjects.ListSupportedSeries(ctx, id)` | `ManagedObjects.ListSupportedSeries(ctx, id, managedobjects.ListSupportedSeriesOptions{})` |
  | `ManagedObjects.ChildAdditions.Unassign(ctx, parentID, childID)`, `ChildAssets.Unassign`, `ChildDevices.Unassign` | `... Unassign(ctx, parentID, childID, childadditions.UnassignOptions{})` (`childassets.UnassignOptions`, `childdevices.UnassignOptions`; the three are `child.UnassignOptions`) |
  | `Microservices.GetStatus(ctx, id)` | `Microservices.GetStatus(ctx, id, microservices.GetStatusOptions{})` |
  | `Microservices.ListServiceUsers(ctx, id)` | `Microservices.ListServiceUsers(ctx, id, microservices.ListServiceUsersOptions{})` |
  | `Microservices.Unsubscribe(ctx, tenantID, id)` | `Microservices.Unsubscribe(ctx, tenantID, id, microservices.UnsubscribeOptions{})` |
  | `Microservices.Current.ListSettings(ctx)`, `ListUsers(ctx)` | `... ListSettings(ctx, currentmicroservice.ListSettingsOptions{})`, `ListUsers(ctx, currentmicroservice.ListUsersOptions{})` |
  | `Notification2.UnsubscribeSubscriber(ctx, token)` | `Notification2.UnsubscribeSubscriber(ctx, token, notification2.UnsubscribeSubscriberOptions{})` |
* **Breaking**: a parameter which is not an identity is a field of the options:

  | Before | After |
  |---|---|
  | `Features.Tenants.Set(ctx, key, active)` | `Features.Tenants.Set(ctx, key, tenantoverrides.SetOptions{Active: active})` |
  | `Features.Tenants.SetForTenant(ctx, key, tenantID, active)` | `Features.Tenants.SetForTenant(ctx, key, tenantID, tenantoverrides.SetForTenantOptions{Active: active})` |
  | `ManagedObjects.CreateBulk(ctx, items)` | `ManagedObjects.CreateBulk(ctx, managedobjects.CreateBulkOptions{Items: items})` |
  | `ManagedObjects.UpdateBulk(ctx, items)` | `ManagedObjects.UpdateBulk(ctx, managedobjects.UpdateBulkOptions{Items: items})` |
  | `ManagedObjects.CreateBulkStream(ctx, items, managedobjects.BulkStreamOptions{BatchSize: n, RecoverPartial: true})` | `ManagedObjects.CreateBulkStream(ctx, managedobjects.CreateBulkStreamOptions{Items: items, BatchSize: n, RecoverPartial: true})` |
  | `ManagedObjects.UpdateBulkStream(ctx, items, managedobjects.BulkStreamOptions{BatchSize: n})` | `ManagedObjects.UpdateBulkStream(ctx, managedobjects.UpdateBulkStreamOptions{Items: items, BatchSize: n})` (`RecoverPartial` was ignored by the update and is not a field of its options) |
  | `ManagedObjects.UpdateUser(ctx, id, body)` | `ManagedObjects.UpdateUser(ctx, id, managedobjects.UpdateUserOptions{Body: body})` |
  | `ManagedObjects.ChildAdditions.Assign(ctx, parentID, child)`, `ChildAssets.Assign`, `ChildDevices.Assign` | `... Assign(ctx, parentID, childadditions.AssignOptions{Body: child})` (the body is an ID, a list of IDs or a reference, as before; the three are `child.AssignOptions`) |
  | `ManagedObjects.ChildAdditions.UnassignMany(ctx, parentID, ids...)`, `ChildAssets.UnassignMany`, `ChildDevices.UnassignMany` | `... UnassignMany(ctx, parentID, childadditions.UnassignManyOptions{ChildIDs: ids})` |
  | `LoginOptions.UpdateAccess(ctx, loginoptions.UpdateAccessOptions{TypeOrId: id, TargetTenant: t}, loginoptions.LoginOptionTenantAccess{OnlyManagementTenantAccess: v})` | `LoginOptions.UpdateAccess(ctx, id, loginoptions.UpdateAccessOptions{TargetTenant: t, OnlyManagementTenantAccess: v})` (the type or ID of the login option is positional; `opt.Body` takes a body of your own, see the godoc) |
  | `Measurements.CreateList(ctx, body)` | `Measurements.CreateList(ctx, measurements.CreateListOptions{Body: body})` |
  | `Measurements.Export(ctx, measurements.ListOptions{...}, accept)` | `Measurements.Export(ctx, accept, measurements.ExportOptions{...})` (the same fields; `accept` stays a positional `string`, now before the options) |
  | `Microservices.Deploy(ctx, microservices.DeployOptions{Key: key, Name: name, ...})` | `Microservices.Deploy(ctx, key, name, microservices.DeployOptions{...})` (an empty key or name is the default as before) |
  | `Microservices.Enable(ctx, tenantID, body)` | `Microservices.Enable(ctx, tenantID, microservices.EnableOptions{Body: body})` |
  | `Microservices.Loggers.Set(ctx, name, loggerName, body)` | `Microservices.Loggers.Set(ctx, name, loggerName, loggers.SetOptions{Body: body})` |
* **Breaking**: options types are renamed to `<Method>Options`:

  | Before | After |
  |---|---|
  | `LoginOptions.ListNoAuth(ctx, loginoptions.ListOptions{...})` | `LoginOptions.ListNoAuth(ctx, loginoptions.ListNoAuthOptions{...})` (a type with the fields of `ListOptions`) |
  | `Microservices.Upload(ctx, id, microservices.UploadFileOptions{...})` | `Microservices.Upload(ctx, id, microservices.UploadOptions{...})` (a type with the fields of `core.UploadFileOptions`; `microservices.UploadFileOptions` is removed) |
  | `Notification2.CreateToken(ctx, notification2.TokenOptions{...})` and the `Options` field of `notification2.ClientOptions` | `... notification2.CreateTokenOptions{...}` (the same fields) |
  | `Repository.Firmware.Versions.DeleteAndCreate(ctx, versionID, firmwareversions.CreateVersionOptions{...})`, `Repository.Software.Versions.DeleteAndCreate(...)` | `... DeleteAndCreate(ctx, versionID, firmwareversions.DeleteAndCreateOptions{...})`, `softwareversions.DeleteAndCreateOptions{...}` (a type with the fields of `CreateVersionOptions`; convert with `softwareversions.CreateVersionOptions(opt)`) |
  | `managedobjects.BulkStreamOptions` | `managedobjects.CreateBulkStreamOptions`, `managedobjects.UpdateBulkStreamOptions` (each has `EffectiveBatchSize()`) |
* `CreateBulkStream` and `UpdateBulkStream` return an iterator without being a `ListAll` method; they are permanent entries of the shape test (the rule "only `ListAll` returns an iterator" has two exceptions).
* `pkg/microservice` calls the changed `Microservices.Current` methods; its own API does not change.

#### Round 3, part c: request methods of SmartREST templates, tenants, trusted certificates, the UI plugins, user groups, user roles and users

Last part of round 3 of the change `openspec/changes/archive/2026-12-04-one-crud-shape`: the request methods outside the core verbs of these services have the general shape `(ctx, <identity string>..., opt <Method>Options)` (see parts a and b). No request changes: every changed call sends the same method, path, query, headers and body as before (`pkg/c8y/api/crud_shape_round3c_test.go` compares them with the requests recorded before the step). go-c8y-cli v3 is updated in the same round. With this part the shape test covers every request method; `ResolveID`, `Subscribe*` and the entries with a permanent reason are the only ones which stay out.

* **Breaking**: methods without options take an empty `<Method>Options{}`:

  | Before | After |
  |---|---|
  | `SmartRestTemplates.BindExternalID(ctx, globalID, xID)` | `SmartRestTemplates.BindExternalID(ctx, globalID, xID, smartresttemplates.BindExternalIDOptions{})` |
  | `Tenants.GetTFA(ctx, tenantID)` | `Tenants.GetTFA(ctx, tenantID, tenants.GetTFAOptions{})` |
  | `Tenants.UnsubscribeApplication(ctx, tenantID, applicationID)` | `Tenants.UnsubscribeApplication(ctx, tenantID, applicationID, tenants.UnsubscribeApplicationOptions{})` |
  | `Tenants.Current.GetVersion(ctx)`, `ListApplications(ctx)` | `Tenants.Current.GetVersion(ctx, currenttenant.GetVersionOptions{})`, `ListApplications(ctx, currenttenant.ListApplicationsOptions{})` |
  | `TrustedCertificates.CertificateAuthority.Renew(ctx, certificateauthority.CreateOptions{})` | `... Renew(ctx, certificateauthority.RenewOptions{})` (the options were ignored) |
  | `UIApplicationPlugins.ListPlugins(ctx, applicationID)` | `UIApplicationPlugins.ListPlugins(ctx, applicationID, applicationplugins.ListPluginsOptions{})` |
  | `UIPlugins.Activate(ctx, appID, binaryID)` | `UIPlugins.Activate(ctx, appID, binaryID, plugins.ActivateOptions{})` |
  | `Users.Logout(ctx)` | `Users.Logout(ctx, users.LogoutOptions{})` |
  | `Users.LogoutAllUsers(ctx, tenantID)` | `Users.LogoutAllUsers(ctx, tenantID, users.LogoutAllUsersOptions{})` |
  | `Users.Current.SetRequiredAuthType(ctx, authType)` | `Users.Current.SetRequiredAuthType(ctx, authType, currentuser.SetRequiredAuthTypeOptions{})` |
  | `Users.Current.TOTP.GenerateSecret(ctx)`, `GetActivity(ctx)` | `... GenerateSecret(ctx, totp.GenerateSecretOptions{})`, `GetActivity(ctx, totp.GetActivityOptions{})` |
  | `Users.Current.TOTP.VerifyCode(ctx, code)` | `Users.Current.TOTP.VerifyCode(ctx, code, totp.VerifyCodeOptions{})` |
* **Breaking**: the identity is a positional `string`, in path order, and not a field of the options:

  | Before | After |
  |---|---|
  | `Tenants.Options.ListByCategory(ctx, tenantoptions.ListByCategoryOptions{Category: c, ...})` | `Tenants.Options.ListByCategory(ctx, c, tenantoptions.ListByCategoryOptions{...})` |
  | `Tenants.Options.UpdateByCategory(ctx, tenantoptions.UpdateByCategoryOptions{Category: c, Body: b})` | `Tenants.Options.UpdateByCategory(ctx, c, tenantoptions.UpdateByCategoryOptions{Body: b})` |
  | `Tenants.Options.UpdateEditableFlag(ctx, tenantoptions.UpdateEditableFlagOptions{Category: c, Key: k, ...})` | `Tenants.Options.UpdateEditableFlag(ctx, c, k, tenantoptions.UpdateEditableFlagOptions{...})` |
  | `TrustedCertificates.Confirm(ctx, trustedcertificates.ConfirmOptions{Fingerprint: f, ...})` | `TrustedCertificates.Confirm(ctx, f, trustedcertificates.ConfirmOptions{...})` |
  | `TrustedCertificates.CreateVerificationCode(ctx, trustedcertificates.CreateVerificationCodeOptions{Fingerprint: f, ...})` | `TrustedCertificates.CreateVerificationCode(ctx, f, trustedcertificates.CreateVerificationCodeOptions{...})` |
  | `TrustedCertificates.Proof(ctx, trustedcertificates.ProofOptions{Fingerprint: f, ...})` | `TrustedCertificates.Proof(ctx, f, trustedcertificates.ProofOptions{...})` |
  | `TrustedCertificates.ProofEndToEnd(ctx, trustedcertificates.ProofOptions{Fingerprint: f, ...})` | `TrustedCertificates.ProofEndToEnd(ctx, f, trustedcertificates.ProofEndToEndOptions{...})` (a type with the fields of `ProofOptions`) |
  | `Users.GetTFA(ctx, users.GetTFAOptions{ID: id, ...})` | `Users.GetTFA(ctx, id, users.GetTFAOptions{...})` |
  | `Users.RevokeTOTPSecret(ctx, users.RevokeTOTPSecretOptions{ID: id, ...})` | `Users.RevokeTOTPSecret(ctx, id, users.RevokeTOTPSecretOptions{...})` |
  | `Users.DevicePermissions.GetDevicePermissions(ctx, devicepermissions.GetDevicePermissionsOptions{ManagedObjectID: id})` | `Users.DevicePermissions.GetDevicePermissions(ctx, id, devicepermissions.GetDevicePermissionsOptions{})` |
  | `Users.DevicePermissions.GetInventoryRoleAssignment(ctx, devicepermissions.GetInventoryRoleAssignmentOptions{UserScopedOptions: u, ID: id})` | `... GetInventoryRoleAssignment(ctx, id, devicepermissions.GetInventoryRoleAssignmentOptions{UserScopedOptions: u})` |
  | `Users.DevicePermissions.DeleteInventoryRoleAssignment(ctx, devicepermissions.GetInventoryRoleAssignmentOptions{UserScopedOptions: u, ID: id})` | `... DeleteInventoryRoleAssignment(ctx, id, devicepermissions.DeleteInventoryRoleAssignmentOptions{UserScopedOptions: u})` |
  | `Tenants.RestrictedRoles.Add(ctx, restrictedroles.Options{Tenant: t}, role)`, `Remove(...)` | `... Add(ctx, role, restrictedroles.AddOptions{Tenant: t})`, `Remove(ctx, role, restrictedroles.RemoveOptions{Tenant: t})` |
* **Breaking**: the body and the other parameters are fields of the options:

  | Before | After |
  |---|---|
  | `Tenants.UpdateTFA(ctx, tenantID, body)` | `Tenants.UpdateTFA(ctx, tenantID, tenants.UpdateTFAOptions{Body: body})` |
  | `Tenants.RestrictedRoles.Replace(ctx, restrictedroles.Options{Tenant: t}, roles)` | `Tenants.RestrictedRoles.Replace(ctx, restrictedroles.ReplaceOptions{Tenant: t, Roles: roles})` |
  | `TrustedCertificates.CreateMultiple(ctx, trustedcertificates.CreateOptions{...}, body)` | `TrustedCertificates.CreateMultiple(ctx, trustedcertificates.CreateMultipleOptions{..., Body: body})` (a type with the fields of `CreateOptions`; the `Body` of `CreateOptions` was ignored, now `Body` is the body) |
  | `TrustedCertificates.CreateBulk(ctx, trustedcertificates.CreateOptions{Tenant: t}, body)` | `TrustedCertificates.CreateBulk(ctx, trustedcertificates.CreateBulkOptions{Tenant: t, Body: body})` (`AddToTrustStore` was ignored and is not a field) |
  | `TrustedCertificates.RevocationList.Add(ctx, body)` | `TrustedCertificates.RevocationList.Add(ctx, certificaterevocationlist.AddOptions{Body: body})` |
  | `UIApplicationPlugins.Install(ctx, applicationID, plugins...)` | `UIApplicationPlugins.Install(ctx, applicationID, applicationplugins.InstallOptions{Plugins: plugins})` |
  | `UIApplicationPlugins.Replace(ctx, applicationID, plugins...)` | `UIApplicationPlugins.Replace(ctx, applicationID, applicationplugins.ReplaceOptions{Plugins: plugins})` |
  | `UserGroups.Users.AssignUser(ctx, ugusers.AssignUserOptions{GroupID: g}, body)` | `UserGroups.Users.AssignUser(ctx, ugusers.AssignUserOptions{GroupID: g, Body: body})` |
  | `UserRoles.Groups.AssignRole(ctx, usergroups.AssignRoleOptions{GroupID: g}, body)` | `UserRoles.Groups.AssignRole(ctx, usergroups.AssignRoleOptions{GroupID: g, Body: body})` |
  | `UserRoles.Users.AssignRole(ctx, userroleusers.AssignRoleOptions{UserID: u}, body)` | `UserRoles.Users.AssignRole(ctx, userroleusers.AssignRoleOptions{UserID: u, Body: body})` |
  | `Users.Current.TOTP.SetActivity(ctx, isActive)` | `Users.Current.TOTP.SetActivity(ctx, totp.SetActivityOptions{Active: isActive})` |
  | `Users.DevicePermissions.UpdateDevicePermissions(ctx, devicepermissions.GetDevicePermissionsOptions{ManagedObjectID: id}, body)` | `Users.DevicePermissions.UpdateDevicePermissions(ctx, id, devicepermissions.UpdateDevicePermissionsOptions{Body: body})` |
  | `Users.DevicePermissions.AssignInventoryRole(ctx, devicepermissions.UserScopedOptions{...}, body)` | `Users.DevicePermissions.AssignInventoryRole(ctx, devicepermissions.AssignInventoryRoleOptions{UserScopedOptions: devicepermissions.UserScopedOptions{...}, Body: body})` |
  | `Users.DevicePermissions.UpdateInventoryRoleAssignment(ctx, devicepermissions.GetInventoryRoleAssignmentOptions{UserScopedOptions: u, ID: id}, body)` | `... UpdateInventoryRoleAssignment(ctx, id, devicepermissions.UpdateInventoryRoleAssignmentOptions{UserScopedOptions: u, Body: body})` |
* **Breaking**: options types are renamed to `<Method>Options`:

  | Before | After |
  |---|---|
  | `Tenants.DeviceStatistics.ListMonthly(ctx, devicestatistics.ListOptions{...})`, `ListAllMonthly` | `... ListMonthly(ctx, devicestatistics.ListMonthlyOptions{...})`, `ListAllMonthly(ctx, devicestatistics.ListMonthlyOptions{...})` |
  | `Tenants.DeviceStatistics.ListDaily(ctx, devicestatistics.ListOptions{...})`, `ListAllDaily` | `... ListDaily(ctx, devicestatistics.ListDailyOptions{...})`, `ListAllDaily(ctx, devicestatistics.ListDailyOptions{...})` (`ListDailyOptions` has the fields of `ListMonthlyOptions`) |
  | `Tenants.LoginTokens.CreateWithCertificate(ctx, logintokens.CertificateTokenOptions{...})` | `... CreateWithCertificate(ctx, logintokens.CreateWithCertificateOptions{...})` (the same fields) |
  | `Tenants.UsageStatistics.ListTenantSummaries(ctx, usagestatistics.ListSummaryAllTenantsOptions{...})` | `... ListTenantSummaries(ctx, usagestatistics.ListTenantSummariesOptions{...})` (the same fields) |
  | `TrustedCertificates.RevocationList.AddFile(ctx, certificaterevocationlist.AddFileFileOptions{...})` | `... AddFile(ctx, certificaterevocationlist.AddFileOptions{...})` (a type with the fields of `core.UploadFileOptions`; `AddFileFileOptions` was an alias of it and is removed) |
  | `Users.ListGroupsWithUser(ctx, users.ListGroupsOptions{...})`, `ListAllGroupsWithUser` | `... ListGroupsWithUser(ctx, users.ListGroupsWithUserOptions{...})`, `ListAllGroupsWithUser(ctx, users.ListGroupsWithUserOptions{...})` (the same fields) |
  | `Users.DevicePermissions.ListInventoryRoleAssignments(ctx, devicepermissions.ListInventoryRoleAssignmentOptions{...})`, `ListAllInventoryRoleAssignments` | `... devicepermissions.ListInventoryRoleAssignmentsOptions{...}` (the same fields) |
* **Not breaking**: the managed object of `Users.DevicePermissions.GetDevicePermissions` and `UpdateDevicePermissions` is resolved like the `Source` of the other services: an ID is used as it is, `name:`, `ext:` and `query:` references are looked up first. `users.Service` and `devicepermissions.Service` take the managed objects service for it (`servicefactory.Register1`; `Client.Users` is built with it).
* `Users.LogoutAllUsers` keeps its name: it is the operation of the Cumulocity API, and the rule on `All` in names was narrowed to list methods (see "Closing the change").
* The `round 3` entries are removed from the exception table of `TestServiceShape`: no entry has the reason `round 3` any more, and the test covers every request method.

#### Fixes found in round 2

Not breaking: these fix behavior which was wrong. No signature changes.

* `configuration.Upsert` and `firmwareitems.Upsert` linked the binary which they upload for a `File` to the item with `ChildAdditions.Create`, which creates a new managed object from the JSON string of the binary id (so the link was never made, and the error was only noted in the `_childAdditionError` fragment). They now assign the binary as a child addition of the item with `ChildAdditions.Assign`, as `repoitem.LinkBinary` does for the create. The software and firmware version services were not affected.
* `eventbinaries.Upsert` with a `Reader` sent an empty `PUT` after the `409` of the first `POST`, because the `POST` had consumed the reader. The reader is rewound when it is an `io.Seeker` which can seek and buffered in memory otherwise (a pipe such as `os.Stdin` cannot seek); a `FilePath` is opened again, as before.
* The fake server coverage test (`TestFakeServerCoverage`) failed because the deployment manager endpoints were in neither the fake server nor the allowlist. They are in the allowlist now, and `docs/maintainers/FAKESERVER_COVERAGE.md` is regenerated. `task test-ci` also runs `./internal/...` (about 5 seconds), so this test is part of the CI gate.

### Realtime streams (lifecycle)

Part 2a of the change `openspec/changes/realtime-streams`. No request changes: the realtime client sends the same Bayeux frames. Part 2b ("Realtime streams (one stream type)" below) changes the shape of the streams.

* **Breaking**: the SDK no longer registers a handler for Ctrl-C. `realtime.Client` called `signal.Notify(os.Interrupt)` on every connect and reconnect and never stopped it, so a program without a handler of its own did not end on Ctrl-C. Cancellation is the context you pass or `Stream.Close`; use `signal.NotifyContext` in your program (the examples do). `TestAPISurfaceRules` fails when a non-test file under `pkg/` imports `os/signal`.
* **Fixed**: `Stream.Close` blocked for ever when the consumer had stopped reading while messages arrived (the hub waited for the full channel and could not serve the unsubscribe), and held every other subscription of the connection. Close now releases the hub at once. The delivery policy is unchanged: no message is dropped, so a consumer that does not read slows the connection until it closes its stream.
* **Fixed**: closing one stream ended every stream on the same channel pattern, and the pattern was unsubscribed at the server at once. Each subscription has its own identity now; `/meta/unsubscribe` is sent when the last stream on a pattern is closed.
* **Fixed**: a stream ended without an error when the realtime client failed for good (for example the server rejected the handshake after a reconnect). `Items` now yields the client's error once (`errors.Is(err, realtime.ErrHandshakeFailed)`, `ErrServerNoReconnect`) and `Err` returns it. A cancelled context always yields the context's error once (it depended on the select of Go before). `Close` by the consumer ends `Items` without an error (`notification2` streams used to yield `context.Canceled`), and `Close` is idempotent and safe from any goroutine.
* **Fixed**: the reconnect of the realtime client could run twice at once, ignored `Close` while it waited between two tries, and closed a websocket without a guard. There is one reconnect loop, it stops when the client is closed, and it stops when the client fails for good. The websocket of an earlier attempt is no longer left open after a reconnect, and a write deadline set by a ping no longer makes a later write fail.
* **Fixed**: the forwarder goroutines of `realtime.Client.SubscribeStream` with several patterns stopped on the caller's context only; they stop when the stream is closed.
* **Fixed**: `WaitForMessages` blocked for ever when one of the messages failed; `WaitForMessage` leaked its goroutine when nobody read the result.
* **Breaking**: the realtime client starts no goroutine in `NewClient`: the first `Connect` starts the hub and the write handler, `Close` stops them and waits for them (and ends the streams of the SDK; a channel you gave to `Subscribe` stays open for you to close, as before), and a later `Connect` starts them again. `Subscribe` and `Unsubscribe` on a client that was never connected, or was closed, return `realtime.ErrClientClosed` through their channel instead of a timeout after ten seconds.
* **Breaking**: the hubs are unexported: `realtime.Hub`, `realtime.NewHub`, `(*realtime.Hub).Run`, `(*realtime.Hub).GetActiveChannels`, `notification2.Hub`, `notification2.NewHub` and `(*notification2.Hub).Run`. Nothing outside the SDK used them.
* Added `realtime.ErrClientClosed`, `realtime.NewPatternStream` (the building block of the typed `SubscribeStream` methods) and `notification2.StreamData.GetJSONDoc`. Messages that the server publishes while the realtime client reconnects are lost; the README, the package documentation and the `SubscribeStream` documentation say so.

| Before | After |
|---|---|
| Ctrl-C does not end a program after a realtime connect unless it has its own handler | the SDK handles no signal; use `signal.NotifyContext` or `Stream.Close` |
| `Items` ends without an error after a rejected handshake | `Items` yields the error once, `stream.Err()` returns it |
| `Close` of a `notification2` stream makes `Items` yield `context.Canceled` | `Items` ends without an error |
| closing one of two streams on a pattern ends both | only the closed one ends |
| `realtime.NewHub()`, `realtime.Hub`, `notification2.NewHub()`, `notification2.Hub` | unexported (no replacement) |
| `NewClient` starts two goroutines | the first `Connect` starts them; `Close` stops them |
| `Subscribe` before `Connect` times out after ten seconds | returns `realtime.ErrClientClosed` |

### Realtime streams (one stream type)

Part 2b of the change `openspec/changes/realtime-streams`, which closes it. No request changes. go-c8y-cli v3 follows the new signatures in the same round.

* **Breaking**: one stream type. The new package `pkg/c8y/stream` declares `Stream[T]` with the methods `Items`, `Err`, `Close` and `Documents`, and `Options` (`Actions`, `MaxMessages`). `realtime.Stream[T]` and the second implementation inside `notification2` are gone: the aliases `AlarmStream`, `EventStream`, `MeasurementStream`, `ManagedObjectStream` and `OperationStream` point at `stream.Stream[realtime.StreamData[...]]`, and `notification2.Stream[T]` embeds `*stream.Stream[T]` and adds `AcknowledgeMessage` (`MessageStream` keeps its name and methods).
* **Breaking**: `Seq`, `Next`, `Value` and `WithOptions` are removed from the streams, and so is `StreamOptions` with its `Timeout` (use `context.WithTimeout`). `Items` is the one way to read a stream. A pull form is `iter.Pull2(stream.Items())`. The error of `Seq` is no longer dropped, because there is no `Seq`.
* **Breaking**: the options are given when subscribing, as the last parameter, of the type `SubscribeStreamOptions` of the package (an alias of `stream.Options`; for `Notification2` a struct which embeds `ClientOptions` and `stream.Options`). `Items` and `Documents` both apply `Actions` and `MaxMessages`; before only `Documents` did, so `stream.WithOptions(opts).Items()` filtered nothing. A stream which reaches `MaxMessages` ends without an error and is closed. `realtime.Client.SubscribeStream` takes the patterns as a slice. `TestServiceShape` requires `SubscribeStreamOptions` as the last parameter of every `SubscribeStream`.
* **Breaking**: `realtime.NewStream` and `notification2.NewStream` take the options as their last parameter and return `*stream.Stream[T]` (`*notification2.Stream[T]`); `realtime.NewPatternStream` takes the options before the patterns.
* Added `notification2.StreamData.RealtimeAction`, so that `Actions` also filters Notification 2.0 streams. A message which `Actions` drops is not acknowledged, so the server delivers it again on the next connection; to acknowledge every message, filter in the loop instead (go-c8y-cli does). `examples/realtime-client-simple`, `examples/issue2-realtime` and `examples/notification2-client-cli` use the new signatures.

| Before | After |
|---|---|
| `client.Alarms.SubscribeStream(ctx, device)` (events, measurements, `ManagedObjects`, operations the same) | `client.Alarms.SubscribeStream(ctx, device, alarms.SubscribeStreamOptions{})` |
| `client.Realtime().SubscribeStream(ctx, p1, p2)` | `client.Realtime().SubscribeStream(ctx, []string{p1, p2}, realtime.SubscribeStreamOptions{})` |
| `client.Notification2.SubscribeStream(ctx, notification2.ClientOptions{...})` | `client.Notification2.SubscribeStream(ctx, notification2.SubscribeStreamOptions{ClientOptions: notification2.ClientOptions{...}})` |
| `realtime.Stream[T]`, `notification2` stream core | `stream.Stream[T]` (`pkg/c8y/stream`); `notification2.Stream[T]` embeds it |
| `for m := range stream.Seq()` | `for m, err := range stream.Items()` and handle `err` |
| `for stream.Next() { m := stream.Value() }` | `for m, err := range stream.Items()` |
| `stream.WithOptions(realtime.StreamOptions{Actions: a, MaxMessages: n})` | `SubscribeStreamOptions{Actions: a, MaxMessages: n}` given to `SubscribeStream` |
| `realtime.StreamOptions{Timeout: d}` | `ctx, cancel := context.WithTimeout(ctx, d)` |
| `realtime.NewStream(ctx, ch, ack, f, cleanup)` | `realtime.NewStream(ctx, ch, ack, f, cleanup, realtime.SubscribeStreamOptions{})` |
| `realtime.NewPatternStream(ctx, c, f, patterns...)` | `realtime.NewPatternStream(ctx, c, f, realtime.SubscribeStreamOptions{}, patterns...)` |

### Examples in CI and the last global slog calls

* The example modules under `examples/` (each has its own `go.mod` with a `replace` directive to this checkout) are built and checked in CI (`task check-examples`, job `examples`): `go build` and `go vet` read-only (no `GOFLAGS=-mod=mod`), and `go mod tidy -diff` must report no change. The `go.mod` and `go.sum` of `cli-demo`, `cli-login-preference` and `device-enrollment` are tidied.
* No global `slog` calls are left in `pkg/c8y`, `pkg/microservice` and `pkg/tools` (`pkg/mapbuilder` still logs the jsonnet snippet with `slog.Info` when `C8Y_JSONNET_DEBUG=true`). Added (not breaking): `microservice.Configuration.Logger` (used by `InitConfiguration`; `microservice.New` and `NewMicroservice` set it to the logger of their options), `microservice_builder.BuildOptions.Logger` and `BuildImageOptions.Logger`; a nil logger uses `slog.Default()`, as before. The health endpoints of a microservice log to the logger of its client. These log lines are dropped, as they only repeated what the caller already knows: `authentication.HostFromLookup`/`HostFromEnvironment` ("Setting host from issuer") and the unreadable series definition of `MeasurementSeriesGroup.UnmarshalJSON` (the definition is still kept as an empty one). The `forbidigo` rule of the linter also forbids `slog.Default().Info(...)` and the other levels in `pkg/c8y`, `pkg/microservice` and `pkg/tools`.

### Removed deprecated API and cleanups

go-c8y v2 is not tagged yet, so the deprecated aliases are removed instead of kept for the whole major version, and a few names and types are made consistent in place. The only known consumer is go-c8y-cli v3, which is updated in the same change.

* **Breaking**: removed deprecated aliases and helpers:

  | Before | After |
  |---|---|
  | `Client.ApplicationVersions` | `Client.Applications.Versions` |
  | `Client.DeviceStatistics` | `Client.Tenants.DeviceStatistics` |
  | `Client.LoginTokens` | `Client.Tenants.LoginTokens` |
  | `Client.DevicePermissions` | `Client.Users.DevicePermissions` |
  | `Client.InventoryRoles` | `Client.UserRoles.Inventory` |
  | `Users.CurrentUser` | `Users.Current` |
  | `Microservices.CurrentMicroservice` (a value field) | `Microservices.Current` (a pointer) |
  | `Devices.CreateDevice(ctx, name)` | `Devices.Create(ctx, jsonmodels.NewDevice(name))` |
  | `Agents.CreateAgent(ctx, name)` | `Agents.Create(ctx, jsonmodels.NewAgent(name))` |
  | `Microservice.SubscribeToNotifications`, `Microservice.SubscribeToOperations` (CometD) | `Microservice.SubscribeNotifications` (Notification 2.0) |
  | `device.PollToken(c, url, clientID, code)` | `device.Wait(ctx, c, url, device.WaitOptions{ClientID: clientID, DeviceCode: code})` |
* **Breaking**: the singular option types are renamed to the plural form used by every other option type:

  | Before | After |
  |---|---|
  | `systemoptions.GetOption`, `tenantoptions.GetOption`, `userroles.GetOption` | `...GetOptions` |
  | `tenantoptions.UpdateOption` | `tenantoptions.UpdateOptions` |
  | `tenantoptions.UpdateByCategoryOption` | `tenantoptions.UpdateByCategoryOptions` |
  | `tenantoptions.UpdateEditableFlagOption` | `tenantoptions.UpdateEditableFlagOptions` |
  | `enrollment.DeviceEnrollmentOption` | `enrollment.DeviceEnrollmentOptions` |
* **Breaking**: ids are strings everywhere:

  | Before | After |
  |---|---|
  | `UserRoles.Inventory.Get/Update/Delete(ctx, id int64, ...)` | `(ctx, id string, ...)` |
  | `devicepermissions.GetInventoryRoleAssignmentOptions.ID int64` | `ID string` |
  | `operations.ListOptions.BulkOperationID int` | `BulkOperationID string` |
  | `jsonmodels.Operation.BulkOperationID() int64` | `BulkOperationID() string` |
* **Breaking**: `Client.Request` is the only raw request API. `Client.SendRequest` and `api.RequestResult` are removed. `Client.Request` returns an `op.Result[jsondoc.JSONDoc]`, which now also carries what `RequestResult` had: the new `Result.Header` (response headers), `Result.Response` (the raw body, also for non-JSON bodies and for an HTTP error), `Result.HTTPStatus`, and `Result.Request` (also set in a dry run). `RequestOptions.DoNotParseResponse` is removed, as a result cannot hold a stream: use the typed download methods or `Client.Resty()` for streamed bodies.

  | Before | After |
  |---|---|
  | `res := client.SendRequest(ctx, opts)` | `res := client.Request(ctx, opts)` |
  | `res.Error`, `res.IsError()` | `res.Err`, `res.IsError()` |
  | `res.StatusCode()` | `res.HTTPStatus` |
  | `res.Body()`, `res.String()` | `res.Response`, `string(res.Response)` |
  | `res.JSON(path)` | `res.Data.Get(path)` |
  | `res.Header(key)` | `res.Header.Get(key)` |
  | `res.Unmarshal(&v)` | `json.Unmarshal(res.Response, &v)` |
  | `res.Response.Request` | `res.Request` |
* **Breaking**: "first of a list" has one shape, `(item, error)` with `op.ErrNotFound` when there is none, as `Result.First()` does:

  | Before | After |
  |---|---|
  | `op.First(seq)` (returned `(Result, bool)`) | `r.First()` |
  | `op.Collect(seq)` (alias of `op.ToSlice`) | `op.ToSlice(seq)` or `r.Collect()` |
  | `Microservices.FindFirst(ctx, opt)` returned `(Result, bool)` | returns `(jsonmodels.Microservice, error)` |
  | digital twin `DefinitionService.Find` returned `(Result, bool)` | returns `(jsonmodels.DigitalTwinDefinition, error)` |
  | `microservices.First` (a predicate which was always true) | removed |
* **Breaking**: the URL templates and property names of the service packages are no longer exported. The package variables `ApiXxx` (about 210, mutable), the path parameter names `ParamXxx` and the `ResultProperty` constants are now unexported (`apiXxx`, `paramXxx`, `resultProperty`) since they only describe how a service builds its requests. The path list for tooling is `pkg/c8y/api/spec`, which stays public. go-c8y-cli did not use them.
* **Breaking**: removed unused exported v1 leftovers: `model.NewNumber`, `model.NewTimestamp`, `model.NewSimpleMeasurementRepresentation`, `model.NewSoftwareBinary`, `model.NewTrustedCertificateFromFile` (use `model.NewTrustedCertificate` with `os.ReadFile`), `core.NewUploadFileOptions` and `jsondoc.MapIter`. The jsonmodels constructors `NewAlarmWithType`, `NewEventWithType`, `NewMeasurementWithType`, `NewOperationWithStatus`, `NewDeviceWithType`, `New{Configuration,Firmware,FirmwareVersion,Software,SoftwareVersion}WithOptions`, `NewMeasurementSeriesWithDevice`, `NewMicroserviceSetting`, `NewRemoteAccessCredentials` and `c8y.NewCachedClient` stay as public helpers, now documented and tested.

### Go version, results and JSON

* **Breaking**: go-c8y v2 requires Go 1.27. Generic helpers are now methods (Go 1.27 generic methods), and the free functions they replace are removed:

  | Before | After |
  |---|---|
  | `op.MapResult(r, fn)` / `op.FlatMap(r, fn)` | `r.Map(fn)` / `r.FlatMap(fn)` |
  | `op.Iter2(r)` | `r.Items()` |
  | `op.Iter(r)` (panicked on errors) | `r.Seq()` (stops at the first error) |
  | `op.ToSliceR(r)` / `op.CollectR(r)` | `r.Collect()` |
  | `op.IterAs[U](r)` / `op.IterAsErr[U](r)` | `r.IterAs[U]()` (yields errors) |
  | `jsondoc.Decode[T](d)` (returned `*T`) | `d.Decode[T]()` (returns `T`) |
  | `jsonmodels.GetAs[T](mo, key)` | `mo.GetAs[T](key)` |
  | `jsonmodels.GetFragment[T](mo)` | `mo.Fragment[T]()` |
* **Breaking**: building an `op.Result` is now done with package functions instead of methods. Each method of a generic type is compiled for every `Result` instantiation (about 100) in every package that imports the SDK. With 30 methods, importing `api` alone compiled 5,291 functions into each importing package; it is now 3,615 (a cold go-c8y-cli build uses about 20% less CPU). The rule is: read a result with a method, build one with a function. Package functions are only compiled where they are called:

  | Before | After |
  |---|---|
  | `r.WithMeta(k, v)`, `r.WithHTTPStatus(s)`, `r.WithRequest(req)`, `r.WithResponse(b)`, `r.WithRequestID(id)`, `r.WithAttempts(n)`, `r.WithDuration(d)`, `r.WithExecutor(fn)` | `op.WithMeta(r, k, v)`, `op.WithHTTPStatus(r, s)`, ... (same name, the result first) |
  | `r.ExecuteOrDefer(ctx)` | `op.ExecuteOrDefer(ctx, r)` |
  | `r.TotalElements()`, `r.TotalPages()`, `r.CurrentPage()`, `r.PageSize()`, `r.HasNextPage()` | `r.Meta.TotalElements()`, ... (`Result.Meta` is now the named type `op.Meta`, still a `map[string]any`) |

  Everything that reads a result stays a method: `IsError`, `IsSuccess`, `IsNotFound`, `IsRetryable`, `IsDeferred`, `IgnoreNotFound`, `IgnoreConflict`, `IgnoreStatusCodes`, `Unwrap`, `Items`, `Seq`, `First`, `Collect`, `Execute`, `Documents` and the generic methods. A test in `pkg/c8y/internal/compilecost` fails when the count grows past its budget.
* Added `r.Decode[U]()` on results, and `Map` and `As[U]()` on `pagination.Iterator`. `model.ErrFragmentNotFound` is now the same value as `jsondoc.ErrKeyNotFound`.
* **Behavior change**: `r.IsSuccess()` is now true for a successful delete (`StatusNoContent`, HTTP 204); it was false. The rule is: no error and a status of `StatusOK`, `StatusCreated`, `StatusUpdated`, `StatusNoContent` or `StatusSkipped` (a no-op, an ignored 404, a dry run). `StatusDuplicate`, `StatusNoMatch`, `StatusPartial` and `StatusFailed` are not success, and a result with `Err` set never is.
* **Behavior change**: under a pure dry run (`api.WithDryRun`, without mock responses) the result of a request is now `StatusSkipped` with `Meta["reason"]` "dry run: request not sent", no error and the request in `Request`, like the websocket dry run (`notification2.DryRunStream`). It was `StatusCreated` (POST) or `StatusOK` with an empty `Data`, and `HTTPStatus` was a synthetic 204; `HTTPStatus` is now 0. Code which only checks `Err == nil` or `IsSuccess()` keeps working; code which compares `Status` or `HTTPStatus` must handle `StatusSkipped`. Dry runs with mock responses are unchanged.
* Added `op.Result.RawBody()`, which returns the whole response body of a collection result as an `op.Body` (`Raw` bytes, `Kind` of `op.BodyNone`, `op.BodyEnvelope` or `op.BodyArray`, and `Empty`), where `Documents()` splits it into items. `op.RawBodySource` is the interface a consumer holding a result of unknown type uses, so it no longer needs reflection on the `Response` and `Data` fields. The compile-cost budget is raised to 4,100 for the method.

### Logging, websocket options, errors and result metadata

* **Breaking (behavior)**: the SDK no longer logs through the global `slog` logger when the client has one. Every client-scoped message goes to `ClientOptions.Logger` (`Client.Logger()`): the HTTP layer, the dry run line, the OAuth2 and token flows, the keyring, the realtime client (`realtime.ClientOptions.Logger`, set by `api.NewClient`), the notification2 client (new `notification2.Client.SetLogger`, set by `Notification2.CreateClient`), the services (`httpcore.Service.Log`) and `microservice.Options.Logger`. Without a logger the default logger is read when a message is logged, not when the package is initialized. A custom transport which can not take TLS settings is expected and no longer logged. The warning about credentials over plain HTTP is logged once per client, not once per request and retry. The realtime frames and protocol steps (`ws (send)`, `ws (recv)`, `Pending messages`, `Waiting for message`, ...) are logged at debug level instead of info; the debug leftovers of `model.MeasurementSeriesAggregateGroup` and `model.MeasurementRepresentation.MarshalJSON` (`Series`, `Current value`, `Full Value` and the marshalled JSON) and the pagination line "Stopping pagination as results array is empty" are removed; the notification2 token handling and the device request polling keep their info level. `notification2.ClientOptions.Logger` (`api/notification2`) sets the logger of one subscription (token handling and the client created from the options) without a change to the API client. The realtime dry-run line ("DRY RUN subscribe") goes to the logger of the realtime client, and `microservice.RealtimeClientCache.Logger` (set to `microservice.Options.Logger`) to the realtime clients of a microservice. `golangci-lint` (forbidigo) bans the global `slog.Debug/Info/Warn/Error` in `pkg/c8y` and `pkg/microservice`.
* Added websocket options: `ClientOptions.Websocket` (`api.WebsocketOptions`: `InsecureSkipVerify *bool`, `Proxy`, `HandshakeTimeout`, `IgnoreDryRun`), `Client.DialWebsocketWith`, `Client.WebsocketDialerWith`, `Client.WebsocketConnector(opts)` for one websocket client (for example `Realtime().SetConnector`) and `api.NoProxy`. Per-call and per-connector options win over `ClientOptions.Websocket`, which wins over the HTTP transport.
* **Breaking**: one name for the TLS setting: `notification2.ConnectionOptions.Insecure` is now `InsecureSkipVerify`.

  | Before | After |
  |---|---|
  | `notification2.ConnectionOptions{Insecure: true}` | `notification2.ConnectionOptions{InsecureSkipVerify: true}` |
  | `realtime.DryRunStream[T](ctx, err, channels...)` | `realtime.DryRunStream[T](ctx, client, err, channels...)` (the realtime client which logs the dry run; nil logs to `slog.Default()`) |
  | `realtime.DryRunSubscribe(ctx, err, out, channels...)` | `realtime.DryRunSubscribe(ctx, client, err, out, channels...)` |
  | a wrapper connector to connect in a dry run, with other TLS or proxy settings | `client.WebsocketConnector(api.WebsocketOptions{IgnoreDryRun: true, InsecureSkipVerify: &v, Proxy: api.NoProxy})` |
* **Breaking (behavior)**: error text and codes. An `*api.Error` prints as `GET /path: [404] type: message`, leaving out empty parts and the info link (new field `Error.Info`); before: `[404] type : message`. A failure without an HTTP response (connection refused, timeout) has `Code` 0; it had the invented code 2 (`[002]  : ...`), so the constants `core.ErrorFromString`, `ErrorFromError`, `ErrorFromStringer` and `ErrorUnsupported` are removed. An error response whose body is not JSON no longer has the type `NoContent`. `errors.Is` between two errors without a status no longer matches. `errors.As` now finds the error with a target of `api.Error` as well as `*api.Error`.
* Added `Error.Method()`, `Path()`, `Header(key)` and `RetryAfter()`, and `api.IsTimeout`, `IsRateLimited`, `IsServerError`, `IsTemporary` and `api.ErrTooManyRequests` (429). The comments of the `api.Err...` values are corrected and the README has a table of what to check for each case.

  | Before | After |
  |---|---|
  | `api.ErrInvalidData` (a 422, the same as `ErrUnprocessableEntity`) | `api.ErrUnprocessableEntity` |
  | `core.ErrorFromError` as `Code` of a transport error | `Code` 0; `errors.Unwrap` gives the cause |
* Result metadata is filled in: `Attempts` is the number of times the request was sent (3 after two retries, 0 in a dry run), `Idempotent` follows the HTTP method (GET, HEAD, OPTIONS, TRACE, PUT, DELETE), `Retryable` is set for a failed result when `api.IsTemporary` is true (never for a batch error), and `RequestID` is the `X-Request-ID` response header, also for error responses and for every service method (it was only set for collections and `Client.Request`). It is empty when the server sends none.

### HTTP client and middleware

* Added `ClientOptions.Logger` (`*slog.Logger`, default `slog.Default()`). The HTTP layer's messages go to it instead of always to stderr: the request and response logs of `Debug` and its warnings (e.g. "Using sensitive credentials in HTTP mode") at info level, its errors at error level. An application can hide those warnings with a warn-level logger.
* **Breaking (behavior)**: deleting a resource that does not exist now succeeds. The result has no error, `Status` is `op.StatusSkipped`, `HTTPStatus` is `404`, and `Meta["ignoredStatus"]` is `404`. Most deletes already called `IgnoreNotFound()` internally (44 calls in 38 packages), but a delete's own `404` was never stored in `HTTPStatus`, so the error was always returned. Other delete errors (`401`, `403`, `409`, `5xx`) are still returned. To treat a missing resource as an error, check `result.Status == op.StatusSkipped`. Deletes without an internal `IgnoreNotFound()` now report `HTTPStatus`, so `IsNotFound()` and `IgnoreNotFound()` work on them.
* **Breaking**: resty types are no longer part of the public API, so resty upgrades cannot break go-c8y users. Migration:

  | Before | After |
  |---|---|
  | `client.HTTPClient` | `client.Resty()` (escape hatch, not covered by the v2 compatibility guarantee) |
  | `client.HTTPClient.AddResponseMiddleware(api.MiddlewareCountByMethodAndPath(stats))` | `client.Use(api.CountByMethodAndPath(stats))` or `ClientOptions.Middleware` |
  | `api.MiddlewareCountRequests(&n)` | `api.CountRequests(&n)` |
  | Custom resty middleware | `api.Middleware` (`func(next http.RoundTripper) http.RoundTripper`), via `ClientOptions.Middleware` or `client.Use` |
  | `RequestOptions.PrepareRequest func(*resty.Request)` | `RequestOptions.PrepareRequest func(*http.Request) error` |
  | `RequestOptions.OnResponse func(*resty.Response) error` | `RequestOptions.OnResponse func(*http.Response) error` |
  | `RequestResult.Response *resty.Response` | `RequestResult.Response *http.Response` (its `Request` is an SDK-owned copy) |
  | `core.BinaryResponse.Response *resty.Response` | `*http.Response`; new `BinaryResponse.StatusCode()` |
  | `api.MiddlewareAddUserAgent`, `MiddlewareAddHost`, `MiddlewareRemoveEmptyTenantID`, `MiddlewareContextAuthorization`, `TokenSourceMiddleware`, `TokenRenewalRetry`, `SetAuth`, `NoAcceptHeader` | Internal; `NewClient` installs them. Set the user agent with `ClientOptions.Agent` |
  | `api.MiddlewareAddCookies`, `MiddlewareAuthorization`, `TokenRenewalRetryMiddleware`, `api.Service`, `api.ExecuteNoContent`, `api.ExecuteResponseOnly`, `api.UnmarshalJSON` | Removed (unused) |
  | `core.Service`, `core.TryRequest`, `core.NewTryRequest`, `core.Execute*`, `core.QueryParameters`, `core.NewMultiPartFile*`, `core.NewBinaryResponse`, `core.Result`, `core.Response` | Internal (`pkg/c8y/internal/httpcore`) |
  | `Client.AddMiddleware()` | Internal; it ran once from `NewClient` |
* **Breaking**: services no longer embed the HTTP client, so `client.Alarms.Client` and similar fields are gone.
* Added `api.Middleware`, `api.RoundTripperFunc`, `ClientOptions.Middleware`, `Client.Use`, and `task check-api-surface` (run in CI) to keep resty types out of the public API.
* **Breaking**: the root package `pkg/c8y` now holds only the HTTP response cache (`NewCachedTransport`, `NewCachedClient`, `CacheOptions`) and `IsID`, all supported v2 API. The unused v1 leftovers are removed: `Response`, `ProxyReader`, `NewProxyReader`, `NewStringReader`, `NewByteReader`, `Upload`, `RequestMiddleware`, and `DecodeJSONBytes` (use `api.DecodeJSONBytes`). `IsID("")` now returns `false`. `pkg/c8y/api/mock` and `pkg/jsonUtilities` are now internal. `pkg/zipUtilities` stays public as supported v2 API.
* `Client.Request` and `RequestOptions` are supported v2 API for endpoints without a typed service method (`SendRequest` and `RequestResult` are removed, see "Removed deprecated API and cleanups").
* `Request` handles a request like the typed service methods do:
  * **Breaking (behavior)**: a response with an HTTP error status sets the result's `Err` to a `*core.Error` with the status, the Cumulocity error type and message (or the body, when it is not a Cumulocity error). The body stays readable in `Response`. Before, the error was only set when the request could not be sent; `IsError()` is unchanged.
  * It applies the context's processing mode and custom headers and query parameters (`WithProcessingMode`, `WithExtraHeaders`, `WithExtraQueryParams`). The request's own options win.
  * A query parameter given several times (in the path or in `Query`) keeps every value. Before, only the last one was sent. `WithExtraQueryParams` now also keeps every value of a key for the typed service methods.
  * A `DELETE` request sends its `Body`. Before, the HTTP client dropped it.
  * With `Host`, the path's query parameters are sent once. Before, they were sent twice.
* Added `api.FormFile` and `api.FormField` to set how a `RequestOptions.FormData` value is sent: as a file part with a file name and content type, or as a plain form field. An `*os.File` is now sent as a file part named after the file, with a content type detected from the file name or the contents (before: named after the field, as `application/octet-stream`). Other readers are sent as before. The parts are sent in field name order.
* Added `Client.AuthorizationHeader(ctx)` returning the `Authorization` header value the client would send for a request with that context (context credentials, token source with renewal, then the client credentials as the HTTP client sends them: a token wins over Basic), for requests forwarded without going through the client. `MiddlewareAuthorization` no longer logs the bearer token
* Added `ClientOptions.SkipTenantLookup` to skip the `/tenant/currentTenant` call `NewClient` makes when no tenant is given (for clients built only to produce credentials or headers), and `Client.ResolveTenant(ctx)` to run that lookup later with the caller's context

### Client construction and errors

* **Breaking**: constructors return an error instead of panicking or hiding a bad configuration, and the `E` variants and deprecated no-error forms are gone, so the natural names are the final ones. A bad host used to be a nil pointer panic in `api.NewClient`, a silent "no Host in request URL" at the first request, or a client whose `Connect` failed later.

  | Before | After |
  |---|---|
  | `api.NewClient(opts) *Client` | `api.NewClient(opts) (*Client, error)`; an empty or invalid `BaseURL` is `api.ErrInvalidBaseURL` |
  | `api.NewClientFromEnvironment(opts) *Client` (overwrote `opts.BaseURL` and `opts.Auth`) | `api.NewClientFromEnvironment(opts) (*Client, error)`; the environment only fills an empty `BaseURL`, empty credentials, and an empty tenant |
  | `realtime.NewClient(dialer, opts) *Client` (deprecated), `realtime.NewClientE` | `realtime.NewClient(dialer, opts) (*Client, error)` |
  | `notification2.NewNotification2Client`, `NewNotification2ClientE`, type `Notification2Client` | `notification2.NewClient(...) (*Client, error)`, type `notification2.Client` |
  | `remoteaccess.NewRemoteAccessClient(client, opts) *RemoteAccessClient`, `RemoteAccessOptions` | `remoteaccess.NewClient(client, opts) (*Client, error)`, `remoteaccess.ClientOptions`; an error for a nil client or a base URL that is not http(s) |
  | `encrypt.EncryptE`, `DecryptE`, `EncryptStringE`, `DecryptStringE` and the deprecated forms that logged and returned `nil` or `""` | `encrypt.Encrypt`, `Decrypt`, `EncryptString`, `DecryptString`, all returning `(value, error)` |
  | `encrypt.EncryptFile(...)`, `DecryptFile(...)` (ignored errors) | `EncryptFile(...) error`, `DecryptFile(...) ([]byte, error)`; the file is written with mode 0600 |
  | `microservice.New(opts) *Microservice` | `microservice.New(opts) (*Microservice, error)` |
  | `microservice.NewMicroservice(host, ...)`, `NewBootstrapClient(opts)` | return `(..., error)` |
  | `microservice.NewDefaultMicroservice(opts)` (deprecated, logged errors) | removed: `New(opts)` then `Bootstrap(ctx)` |
  | `ms.SetMicroserviceHost(host)`, `ms.SetMicroserviceHostE(host)` | `ms.SetHost(host) error` |

  `realtime.NewClient`, `notification2.NewClient` and `api.NewClient` no longer start goroutines or return a half-built client when the host is invalid.
* **Breaking**: the state of `api.Client` that `SetBaseURL`, `SetAuth` and `SetToken` change is no longer a public field, because writing it directly raced with requests in flight. Read it with accessors, change it with the setters.

  | Before | After |
  |---|---|
  | `client.BaseURL` (`*url.URL` field) | `client.BaseURL()` (a copy; change it with `SetBaseURL`) |
  | `client.Auth` (field) | `client.Auth()` (a copy; change it with `SetAuth` or `SetToken`) |
  | `client.UserAgent` | `client.UserAgent()` |
  | `client.UseKeyRing` | set `ClientOptions.UseKeyRing` |
  | `client.Domain`, `client.Version`, `client.UseTenantInUsername`, `client.RealtimeClient` | Removed (never set or read). `client.Realtime()` returns the realtime client |
  | `ClientOptions.Realtime`, `api.DefaultRequestOptions` | Removed (never used) |
* **Breaking (behavior)**: the REST client sends `ClientOptions.Agent` (default `go-client-v2`) as the `User-Agent` header and the constant `go-client` as `X-Application`. They were swapped: `User-Agent` was always `go-client` and `X-Application` held the agent. The websocket requests already sent them this way. A caller who sets `Agent: "go-client"` sends the same two values as before.
* Added `RetryOptions.CircuitBreaker` (`api.CircuitBreakerOptions`: `Disabled`, `FailureThreshold`, `SuccessThreshold`, `ResetTimeout`). The client always had a circuit breaker (10 failures, 5 successes, 15s); the defaults are unchanged and are now documented. `ClientOptions.Timeout` 0 (the default) means no timeout.

### Request context

* Added `api.WithConflictAsError(ctx)`, the counterpart for 409: creates, assigns and subscribes that ignore a conflict by default (`Status == op.StatusDuplicate`) keep the 409 error, so a caller such as go-c8y-cli can report an existing resource as an error.
* Added `api.WithNotFoundAsError(ctx)`. Deletes, unassigns and unsubscribes ignore a 404 by default (`Status == op.StatusSkipped`); with this option the result keeps the 404 error, so `api.IsNotFound` and `errors.Is(err, api.ErrNotFound)` match. go-c8y-cli uses it to keep reporting a missing id as an error.
* **Breaking**: request-scoped options now have one public home, package `api`. `pkg/c8y/api/context` is removed and `pkg/c8y/api/contexthelpers` moved to `pkg/c8y/internal/contexthelpers`. New in `api`: `WithProcessingMode` (plus `Persistent`, `Transient`, `Quiescent`, `CEP` variants), `ProcessingMode`, `WithExtraHeaders`, `ExtraHeaders`, `WithExtraQueryParams`, `ExtraQueryParams`, `WithNoAccept`, `WithNoAuth`, `WithDryRunHandler`, and `TenantFromContext`. Migration:

  | Before | After |
  |---|---|
  | `c8yctx.WithProcessingMode…(ctx)` (`api/context`) | `api.WithProcessingMode…(ctx)` |
  | `contexthelpers.With…(ctx, …)` | `api.With…(ctx, …)` |
  | `contexthelpers.GetProcessingMode(ctx)` | `api.ProcessingMode(ctx)` |
  | `contexthelpers.GetExtraHeaders(ctx)` / `GetExtraQueryParams(ctx)` | `api.ExtraHeaders(ctx)` / `api.ExtraQueryParams(ctx)` |
* **Breaking**: the tenant path parameter is no longer read from the untyped context key `"tenant"`. Use `api.WithTenant(ctx, tenant)`.
* Added context-scoped credentials to the core API client: `api.WithAuth`, `api.WithServiceUser` and `api.WithTenant` allow any request made with a shared client to execute on behalf of a specific tenant (see `docs/MICROSERVICE_TENANT_CONTEXT.md`)

* Added a public request hook and transfer progress, so SDK users (and go-c8y-cli) can wrap request and response bodies without `SendRequest`:
  * `api.WithRequestHook(ctx, func(*http.Request) error)` runs on the final request of every call made with the context, typed or raw (also for dry runs), and may replace `req.Body`.
  * `api.WithResponseBodyWrapper(ctx, func(*http.Response) io.ReadCloser)` replaces the response body, for example for downloads.
  * `api.WithUploadProgress` and `api.WithDownloadProgress` report `(read, total)` through the new `core.ProgressFunc`; `core.NewProgressReader` and `core.ReaderSize` are the building blocks.
  * `core.UploadFileOptions.Progress` reports the uploaded file bytes of every typed upload (binaries, event binaries, applications and versions, microservices, firmware, software, configuration, certificate revocation lists, bulk device registration), with the file size as total.
* Added `Client.Request(ctx, RequestOptions) op.Result[jsondoc.JSONDoc]`, a typed escape hatch for endpoints without a service method. It shares middleware, authentication, dry run and error handling with the typed services.

### Authentication and certificates

* **Breaking (behavior)**: `NewClient` no longer requests a bearer token. With a username and password (or a device certificate) it used to call `POST /tenant/oauth/token` (or the certificate exchange) before returning, with the error only logged. The token is now requested on the first request, or by `Client.Login(ctx)`, and `Client.Auth.Token` stays empty until then. To keep the old behavior set `ClientOptions.EagerLogin: true`. `NewClient` still calls `/tenant/currentTenant` when no tenant is given; set `ClientOptions.SkipTenantLookup` for a constructor without network I/O. `Client.Login` and the explicit login methods now seed the token source, so the next request reuses their token.
* **Breaking (behavior)**: `Client.SetAuth` replaces the credentials instead of adding to them. A token, basic credentials or token source of the previous call that the new options do not contain are no longer sent: switching from a bearer token to Basic (or the other way) no longer keeps sending the old token, and a token exchanged from earlier credentials is dropped. `SetAuth` also sets the `{tenantId}` path parameter from `opt.Tenant`. A client no longer has to be rebuilt when its credentials change.
* **Breaking (behavior)**: `AuthOptions.AuthType` is applied to every request of the client, also after `SetAuth`. `AuthTypeBasic` sends Basic from the username and password even when a token is set and never exchanges a token, `AuthTypeNone` sends no `Authorization` header, and `AuthTypeBearer` or unset keep the previous behavior. The first entry which is not `AuthTypeUnset` applies. A request can still choose its own type (`AuthTypeBearer` on a Basic client exchanges a token), and `api.WithAuth(ctx, AuthOptions{AuthType: ...})` applies the type to the per-request credentials. `Client.AuthorizationHeader` (used for websocket headers) follows the same rule. The internal token source is now created whatever `AuthType` is (it does no I/O until used).
* **Breaking (behavior)**: `AuthorizeWithDeviceFlow` and `AuthorizeWithBrowserFlow` only change the token of the client: `Auth.Token` is set and the token source is dropped (it would override the token). Username, password, tenant, `AuthType` and the other `Auth` fields stay, where they used to be replaced by an `AuthOptions` holding only the token. Call `SetAuth` to switch back.
* Fixed concurrent requests which are refused for the same revoked token each requesting a new token: only the first one refreshes (`CachedTokenSource.InvalidateToken(rejected)`, used by the 401 retry). `Client.InvalidateToken` still clears the cache unconditionally.
* Fixed `Client.Login` and the certificate login starting a second token exchange through the token source for their own token request.
* Added certificate login over HTTPS (`POST /tenant/oauth/certificate`) for RSA keys, including JWE token decryption, TFA, and token refresh. `LoginMethodCertificate` now picks the transport from the key type through `AuthOptions.CertificateTransport` (`Auto`, `HTTPS`, `MTLS`): RSA keys use HTTPS, EC and Ed25519 keys keep using mTLS on port 8443, with no fallback between them. **Breaking (behavior)**: RSA client certificates now use the HTTPS exchange instead of mTLS by default; set `CertificateTransportMTLS` to keep the previous behavior.
* Added certificate opt-in helpers: `CurrentUser.SetRequiredAuthType`, `Applications.Current.SetAuthType`, `Applications.ResetAuthType`, `User.RequiredAuthType()`, and `Client.EnableCertificateAuth`, which checks the certificate before opting in.
* Added `TrustedCertificates.VerifyChain`, `LoginTokens.CreateWithCertificate`, and `ClientOptions.ContextCertificateSource` for certificate-based service users.
* Added `TrustedCertificates.CertificateAuthority.Update` and the `CreateOptions` settings `Status` and `AutoRegistrationEnabled`, which `Create` applies when they differ. On a 409 (already exists), `Create` now returns the existing certificate authority instead of an empty result.
* **Breaking (behavior)**: in a dry run, `CertificateAuthority.Delete` and `Update` send the lookup of the CA certificate and return the prepared request with the real fingerprint. Before, the lookup was also a dry run, found nothing, and `Delete` reported "nothing to delete".
* Fixed two errors returned as `core.Error` values instead of `*core.Error` (no certificate authority found, and a 502 HTML page from a proxy), which `core.ErrHasStatus` and `errors.As(err, &*core.Error)` did not recognize. The certificate authority one now has the message "no certificate authority found".
* Added optional per-tenant token exchange: `api.ClientOptions{ContextTokenExchange: true}` (or `client.SetContextTokenExchange(true)`) exchanges per-request basic credentials for cached OAI-Secure bearer tokens, with automatic refresh, 401 invalidation and a basic-auth fallback when the tenant does not support OAI-Secure
* Added `authentication.FromLookup`, `authentication.HostFromLookup`, `authentication.LookupFunc` and `authentication.LookupFromMap` to resolve the `C8Y_*` settings from any key/value source (e.g. a credentials file) with the same rules as `FromEnvironment`/`HostFromEnvironment`, which now delegate to them (behaviour unchanged)

### Bulk requests and batch outcomes

* Added batch outcomes for requests that carry several items: `core.BatchError` (`Index`, `Offset`, `Applied`, `Marker`), produced for any error with a `bulkRequest` body (managed object bulk create/update, `Measurements.CreateMany`), and the result status `op.StatusPartial` when part of a request was written. Batch failures are never marked retryable.
* Added `ManagedObjects.RecoverCreateBulk` (signature `pipeline.BatchRecoverer`) and `BulkStreamOptions.RecoverPartial` to complete a partially written bulk create without duplicates.
* Added `managedobjects.ExternalID` and `managedobjects.WithExternalIDs` to bind external IDs on create.
* `CreateBulk` and `UpdateBulk` reject empty requests, more than 50 items, and (create) an external ID used twice, before sending anything.
* `GetOrCreateByExternalID` now creates the managed object and its external ID in one request. A conflict returns the existing object without deleting anything. Older platforms fall back to the previous create-then-assign flow.

### Microservices

* **Breaking**: `Microservices.CreateOrUpdate(ctx, opt) (*model.Microservice, error)` is now `Microservices.Deploy(ctx, opt) op.Result[jsonmodels.Microservice]`, like `Applications.DeployHosted`. The file is checked before anything is created, the lookup is sent also in a dry run (the later steps are skipped), the result's `Status` is `StatusCreated` or `StatusUpdated`, and deferred execution is supported.
* `op.Result.Documents` yields one document per item when the result is a collection (its data is a JSON array), like a page of a pagination iterator. Before, the whole array was one document.
* Added `Microservices.ListServiceUsers`, which lists the service users of a microservice (one per subscribed tenant): it resolves the microservice, fetches its bootstrap user and reads the subscriptions with the bootstrap user's credentials. The fake server now serves `GET /application/applications/{id}/bootstrapUser`.
* **Security, breaking (behavior)**: `Microservice.TenantContext` with `UseServiceUser: true` now validates the caller's credentials with `GET /user/currentUser` before acting as the tenant's service user (cached per credential). Previously any request naming a subscribed tenant got service-user access. Set `TenantContextOptions{Validation: microservice.ValidateNone}` to trust the platform proxy instead. New: `ValidationTTL`, `Validator`, `CallerInfo`, `CallerFromContext`, `RequireRoles`.
* Added `Microservice.TenantContext()`, a framework-agnostic `net/http` middleware that binds the caller's tenant credentials to the request context (parity with the Java SDK's per-request security context), with optional service-user (tenant) scope via `TenantContextOptions{UseServiceUser: true}`
* Added `Microservice.ForEachTenant()` and `Microservice.WithServiceUser()` helpers for running code within a tenant's context (parity with the Java SDK's `runForEachTenant`/`runForTenant`)
* Added `microservice.New()` + `Microservice.Bootstrap(ctx)` for explicit, error-returning startup; `NewDefaultMicroservice` is removed (see "Client construction and errors")
* **Breaking**: `pkg/microservice` no longer depends on the echo web framework. The health endpoints are now plain `net/http` handlers; use `RegisterHealthEndpoints(mux)` or mount the handlers individually (echo users can wrap them with `echo.WrapHandler`)
* **Breaking**: `pkg/microservice` no longer depends on the cron library; the `Scheduler` type, `StartOperationPolling` and the `agent.operations.pollRate` property have been removed. The SDK runs no background timers of its own — call `CheckForNewConfiguration()` from your own `time.Ticker` (or a realtime subscription) to react to pending operations
* Added `Microservice.WatchSubscriptions` (tenant added, removed and credentials-changed callbacks), `Microservice.Settings` (per-tenant settings with a 10-minute cache, `SettingsTTL`), and `Microservice.SubscribeNotifications` (Notification 2.0 per tenant with acknowledgements, reconnect, and clean shutdown).
* `Microservice.ForEachTenant` accepts optional `pipeline.Options` to process tenants concurrently; without options it behaves as before.
* `PER_TENANT` isolation (`C8Y_MICROSERVICE_ISOLATION`) uses `C8Y_TENANT`/`C8Y_USER`/`C8Y_PASSWORD`; `APPLICATION_KEY` adds `X-Cumulocity-Application-Key`; a `401` on a service-user request refreshes the service users.
* Added the Notification 2.0 helper `Microservice.SubscribeNotifications`; the CometD helpers `SubscribeToNotifications` and `SubscribeToOperations` are removed.

### Notification 2.0

* Fixed `Notification2.SubscribeStream`, which never delivered messages (the registered channel was never read), and fixed `notification2.Client` goroutine leaks: `Close` now stops the hub, the writer, the worker and reconnect attempts.

### Websocket clients

The realtime, notification2 and remote access clients now connect like an HTTP call of the same `api.Client`.

* Added `Client.WebsocketDialer() *websocket.Dialer` (the TLS configuration of the client's transport, including `InsecureSkipVerify`, extra root CAs and client certificates, plus its proxy and dial function), `Client.WebsocketHeader(ctx)` (the `Authorization` header from `Client.AuthorizationHeader`, so token sources, token refresh, certificate tokens, `api.WithAuth` and the `api.WithTenant` override of Basic credentials apply; `User-Agent`; `api.WithExtraHeaders`; and what the request middleware changes) and `Client.DialWebsocket(ctx, url, header)`, which uses both and respects dry run. The upgrade request is passed through the request middleware (`ClientOptions.Middleware`, `Client.Use`) and only the headers it ends with are used. The response side of a middleware sees a synthetic `101` response, so middleware that needs the real response (retries, response logging) has no effect on a websocket. `wsdial.Connector` is the interface the websocket clients take; `*api.Client` implements it.
* **Fixed**: `Client.Realtime()` kept a snapshot of the credentials from the first call. It now reads the current authorization for every connect and reconnect, so a refreshed token is used, and it uses the client's TLS settings (it ignored `InsecureSkipVerify` and client certificates), proxy and middleware. The Bayeux handshake token comes from the same `Authorization` header as the upgrade request. `realtime.SetBearerToken` and `SetXSRFToken` still override it.
* **Fixed**: `notification2` `Service.CreateClient`/`SubscribeStream` and the remote access client used a default dialer (no client TLS settings, `websocket.DefaultDialer` for remote access) and, for remote access, `context.Background()`. They now use the client's dialer, headers and middleware. The notification2 connection does not send an `Authorization` header: the token in the URL authenticates it.
* **Fixed**: a websocket dialer copied from an HTTP transport which already made a request carried `h2` in its ALPN list, so the handshake with a server offering HTTP/2 failed. `WebsocketDialer` always negotiates HTTP/1.1.
* Added `realtime.Client.ConnectContext(ctx)` and `notification2.Client.ConnectContext(ctx)` (`Connect()` calls them with `context.Background()`). Cancelling `ctx` aborts connecting and, for realtime, the handshake wait (the client is closed and `ctx.Err()` is returned); automatic reconnects keep the context values but not its cancellation. Realtime also has `ClientOptions.Connector` and `SetConnector`; notification2 has `SetConnector`.
* Added remote access `Client.DialContext`, `ListenServeContext`, `ServeContext` and `OpenMultiplexedSessionContext`, which take the caller's context (`ListenServe`, `Serve` and `OpenMultiplexedSession` keep their signature). `ServeContext` stops, and returns `ctx.Err()`, when `ctx` is cancelled.
* **Dry run for websockets**: with `api.WithDryRun(ctx, true)` nothing is connected. The upgrade request (`GET`, `Upgrade: websocket`, `Connection: Upgrade`, `Sec-WebSocket-Version: 13`, the client's headers) goes to the dry-run handler (`api.WithDryRunHandler`) or to a `DRY RUN` slog line with `Authorization` redacted, like an HTTP request. A `token` query parameter (notification2) is redacted. Behavior change: `SubscribeStream` and `Subscribe` of alarms, events, operations, measurements and managed objects, `realtime.Client.SubscribeStream` and `Notification2.SubscribeStream` used to connect for real even in dry run; they now return a result with `Status` `Skipped`, no error, `Request` set to the upgrade request, `Meta["channels"]` (`Meta["consumer"]` and `Meta["url"]` for notification2) and a stream that ends immediately without an error. `ConnectContext` returns an error for which `errors.Is(err, wsdial.ErrDryRun)` is true and `wsdial.DryRunRequest(err)` is the request. The remote access client's `DialContext` does the same, `ListenServeContext` and `ServeContext` return `nil` under dry run, and `remoteaccess.Client.DryRunRequest()` returns the request.
* Realtime reads the authorization again when the server asks for a new handshake on a connection which is kept, so a token which expired since is not sent again. This is what keeps a long-lived subscription of a client with a token source working.
* Added `Client.InvalidateToken()`, which discards the cached token of the token source so the next request gets a new one. The realtime client calls it before it reconnects and before it renews a handshake, so a token which the server revoked or expired is not sent again.
* **Fixed**: realtime closing the channel of a subscriber twice (a panic) when the client stopped after a reconnect, and a data race on the client id.
* **Fixed**: `notification2.Service.RenewToken` panicked on a token which is not a JWT; it now creates a new token.
* **Fixed**: `notification2.Service.SubscribeStream` leaked the client's goroutines when connecting failed.

### API coverage

* Added `Client.DeploymentManager` for the Deployment Manager (the `deployment-admin-api` microservice, `/service/deployment-admin-api`; the API is in private preview and may still change). `DeploymentManager.Deployments` lists, gets, creates, updates (partial, or `Replace: true`, with `IfMatch` for the gate configuration revision) and deletes deployments by key, and reads and writes their gate configuration and reads their fleet statistics. `DeploymentManager.TargetStates` manages the versions of a deployment by version: list, get, `GetLatest`, `GetActive`, create (published, or a draft with `"draft": true` in the body), update a draft, delete, `Publish`, `Activate` (rollback) and `GetThreshold`. The statuses are `types.DeploymentStatus` and `types.TargetStateStatus`, the models `jsonmodels.Deployment`, `DeploymentTargetState`, `DeploymentGateConfiguration`, `DeploymentFleetStatistics` and `DeploymentAdmissionThreshold`. The endpoints the rollout services write (fleet statistics, priority distribution, admission threshold) are not covered.
* Service tree. Sub-resources are reachable from the service that owns them: `Applications.Versions`, `Tenants.DeviceStatistics`, `Tenants.LoginTokens`, `Users.DevicePermissions`, `UserRoles.Inventory`, `Users.Current` and `Microservices.Current` (the old flat `Client` fields and `CurrentUser`/`CurrentMicroservice` are removed, see "Removed deprecated API and cleanups").

  `Devices` and `Microservices` now share `Client.ManagedObjects` and `Client.Applications` instead of holding copies (`devices.NewServiceWithManagedObjects`, `microservices.NewServiceWithApplications`). `Devices.CreateDevice` and `Agents.CreateAgent` are removed in favor of `Create` with `jsonmodels.NewDevice` / `jsonmodels.NewAgent`. `docs/API_DESIGN.md` documents the `Raw` suffix.
* Added `ResolveID(ctx, identifier, meta)` to `Users` (by user name, `*` wildcards), `Tenants` (by id, domain or company) and `Binaries` (by id or name). They return a not found error for no match and an error for more than one match.
* **Breaking**: `UIApplicationPlugins` (`ui/applicationplugins`) now manages the plugins in the application's `config.remotes` (`"<contextPath>@<version>": [modules]`), the model the Cumulocity UI uses. It wrote `applicationBuilder.plugins` before, which the UI does not read. Plugins are given as `"<name or contextPath>[@<version or tag>]"` and looked up among the tenant's own and the shared plugins:

  | Before | After |
  |---|---|
  | `List(ctx, app, ListOptions{})`, `app.Plugins() []map[string]any` | `List(ctx, app)`, `app.Plugins() []InstalledPlugin`; `ListPlugins(ctx, app)` lists them with the plugin details |
  | `Install(ctx, app, pluginID)` | `Install(ctx, app, plugins...)` |
  | `Update(ctx, app, []PluginReference)` / `Replace(...)` | `Update(ctx, app, UpdateOptions{Install, Remove, RemoveAll, UpdateAll, RemoveInvalid, Body})`, `Replace(ctx, app, plugins...)` |
  | `Delete(ctx, app, pluginID)` returning `op.Result[core.NoContent]` | `Delete(ctx, app, plugins...)` returning the updated application |

  Other `config` fields and `config.remotes` entries that are not plugins are kept. The application and plugin lookups are sent also in a dry run, so the dry run shows the complete update.
* Vendored the latest core OpenAPI spec. Added `Tenants.RestrictedRoles`, `SmartRestTemplates.BindExternalID`, `TrustedCertificates.CreateBulk`, `UnassignMany` on `ChildDevices`/`ChildAssets`/`ChildAdditions`, `TOTP.GetActivity`, and `Applications.DownloadBinary`.
* Added `Applications.DeployHosted`, which creates or updates a hosted web application from a folder (zipped with `pkg/zipUtilities`) or a `.zip` file, uploads the binary, and activates it. The name, key, and context path default to the `cumulocity.json` manifest, then to the file or folder name. `Owner` limits the lookup to applications owned by one tenant, `SkipUpload` and `SkipActivation` skip those steps, and `KeepBinaries` deletes the oldest binaries beyond that number (never the active or newly uploaded one). Also added `applications.ReadHostedManifest`. The fake server now stores application binaries (list, download, and delete) and filters applications by `owner`.
* Fixed `zipUtilities.ZipDirectoryContents`, `ZipDirectory`, and `ZipFile`: zip entry names now always use forward slashes (previously backslashes on Windows) and never start with "/", and errors from reading the source are returned instead of being ignored.
* Fixed `Applications.ListByOwner`, which called `/application/applicationsByTenant/{tenantId}` instead of `/application/applicationsByOwner/{tenantId}`.
* Fixed `zipUtilities.UnzipFile`, which extracted every entry except the given `names`; it now extracts only the named entries (case-insensitive), and everything when `names` is empty.
* Added `UserRoles.ResolveID`, which resolves a role id, self link or role document to the role id without a request, and a name with `*` or `?` wildcards (e.g. `ROLE_ALARM_*`) by matching the tenant's roles, also in a dry run. Added `Repository.Firmware.Patches.ResolveID`, like the `ResolveID` of the software and firmware versions.
* Added `RemoteAccess.Configurations.Detect`, which selects a device's passthrough configuration for a connection from an id, a name or a wildcard pattern, or automatically when none is given (the only one, else the one on port 22, else the first with "ssh" in its name).
* Fixed the remote access client's websocket handshake with basic auth, which sent the credentials without the tenant. It now sends the same `Authorization` header as a request of the client (`Client.AuthorizationHeader`), including a renewed token from the token source.
* The remote access client and `pkg/proxy` log to the Cumulocity client's logger (`ClientOptions.Logger`, now returned by `Client.Logger`) instead of `slog.Default()`, or to `remoteaccess.ClientOptions.Logger`. Added `proxy.CopyWithLogger` and `proxy.CopyReadWriterWithLogger`.
* The fake server (`c8y-fakeserver`) serves the remote access websocket of a stored configuration, with an echo server as the device, so local proxies can be tested end to end.
* Added model accessors `Application.ContextPath`, `Application.OwnerTenantID`, `Tenant.Company`, `TrustedCertificate.Issuer` and `Notification2Subscription.SourceName`.
* The fake server matches `*` wildcards anywhere in an inventory query value (`name eq '*device*'`), not only at the end, and `GET /features` returns a plain JSON array like the platform (it returned a paged collection, which `Features.List` could not read).

* **Behavior change**: `agents.ListOptions.Query` is sent as the `q` parameter (the platform's device query, as go-c8y-cli uses), not as `query`, and an empty query sends no parameter. The platform adds `fragmentType=c8y_IsDevice` to a `q` query. Note: `devicegroups`, `deviceprofiles`, `smartgroups` and `configuration` list options still send `query`.
* `tenants/usagestatisticsfiles` is now reachable as `Client.Tenants.UsageStatisticsFiles` (generated usage statistics files, `/tenant/statistics/files`). Its Go package name is now `usagestatisticsfiles` (it was `usagestatistics`, the same as the sibling package); the package was not importable through the client before.
* `c8y.CacheOptions` has a `Logger` field. Pass `client.Logger()` and the response cache logs "Using cached response" through it; it used the global `slog` default (still the default when `Logger` is nil).
* The fake server is closer to the platform: `GET /user/{tenant}/users` honours `username` (case-insensitive prefix) and `usernameContains`; `GET /tenant/statistics/allTenantsSummary` returns a JSON array; an inventory `q` query only matches devices (`c8y_IsDevice`) while `query` matches all objects; microservice applications have `roles` and `requiredRoles` (from the manifest, otherwise empty); an unknown endpoint answers 404 with an HTML body, known resources keep the JSON error body.
* The fake server answers like the platform in more places: a missing managed object is `inventory/Not Found` with the message "Finding device data from database failed : No managedObject for id '<id>'!" (alarms, events, measurements and operations get the same form, e.g. `alarm/Not Found`; they were `<resource>/notFound` with "Not found"); the seeded microservices have a `manifest` and non-empty `roles` and `requiredRoles`; and bulk registration of a device whose external ID exists updates its credentials when the password is new (HTTP 200 when nothing is created, the device in `credentialUpdatedList`, counted in `numberOfSuccessful`), while a password the device used before fails the row with "Error during password validation." (it failed with "already exists"). So `registration.Register` of an existing external ID with a new password now returns the existing identity against the fake server too, as on the platform.

### Errors and robustness

* **Fixed**: binding an external id that already belongs to another managed object no longer leaves an orphan. In `managedobjects.GetOrCreateByExternalID` (the fallback for platforms without the `externalIds` field) the conflict was ignored, so the new managed object was returned and the existing one was never loaded; it now removes the new managed object and returns the existing one (`StatusDuplicate`). `smartresttemplates.Create` does the same and returns the existing collection, or the 409 error when the caller set `api.WithConflictAsError`.
* **Fixed**: `api.WithNotFoundAsError` and `api.WithConflictAsError` no longer leak into the internal steps of composite operations. They apply to the operation the caller asked for: `applications.DeployHosted` (activating an already active version, deleting old binaries), `microservices.Deploy` (subscribing an already subscribed microservice), `RotateBinaries`, `managedobjects.CreateWithBinary` and `GetOrCreateByExternalID` (linking and cleanup steps), `smartresttemplates.Create`, the old-binary cleanup of the software and firmware version and patch upserts, and the device enrollment request cleanup now succeed on a 404 or 409 in those steps even with the options set. Single requests such as `Delete`, `Subscribe` and identity `Create` still honor the options when called directly.
* **Fixed**: `ListAll` on events, alarms, measurements and operations could loop forever, or repeat items, when several items were created within the same few milliseconds. The time keyset cursor compared timestamps at finer than millisecond precision while the platform filters `dateFrom`/`dateTo` at millisecond resolution, so ties were never recognized and the same page was requested again. Timestamps are now compared at millisecond resolution, and any pagination strategy that asks for the same page request twice now stops with a "pagination made no progress" error instead of hanging. The fake server also stamps `creationTime` and `lastUpdated` at millisecond resolution, like the platform.
* **Fixed**: library code no longer exits or panics the host process on runtime failures. Each of these now returns an error:
  * `realtime`: an invalid host, a failed dial, a missing dialer, a rejected handshake (bad credentials) and a server advice of `none` used to call `os.Exit(1)` or `panic`. `Connect` now returns the error. A failure which happens later, in the background worker, stops the client, closes the channels of all subscribers and is returned from `Client.Err()` (new) and from pending acknowledgements. New errors: `realtime.ErrHandshakeFailed`, `ErrServerNoReconnect`, `ErrMissingDialer`.
  * `notification2`: an invalid host (`os.Exit`) and a missing dialer (`panic`). `Connect` returns the error. New `notification2.ErrMissingDialer`.
  * `authentication.DecodeBasicAuth` returns an error for a header without `user:password` instead of panicking.
  * `model.MeasurementSeriesGroup` and `MeasurementSeriesAggregateGroup` return an error from `UnmarshalJSON` for an invalid timestamp instead of panicking.
  * `microservice.WithServiceUserCredentials` ignores arguments after the first tenant instead of panicking.
* The error-returning forms of these functions are the only forms: `realtime.NewClient`, `notification2.NewClient`, `microservice.SetHost` and `encrypt.Encrypt`, `Decrypt`, `EncryptString`, `DecryptString` return an error (see "Client construction and errors"). `encrypt.Decrypt` returns `encrypt.ErrCiphertextTooShort` instead of panicking on truncated input.
* **Fixed**: an HTTP error response whose body is not JSON (an HTML page from a proxy, plain text, an empty body) keeps its HTTP status, so `errors.Is(err, api.ErrUnauthorized)` and the other status checks work. The message is the body text, or the status text when the body is empty or HTML.
* **Breaking (behavior, low impact)**: "not found" is now one concept. `op.ErrNotFound` is a 404 `*core.Error` and `api.ErrNotFound` is `api.Error{Code: 404}` (before: two unrelated `errors.New` values). `errors.Is(err, api.ErrNotFound)` is true for a real 404 response, for `Result.First()` on an empty collection and for `core.ErrNotFound(...)`. `errors.Is(err, op.ErrNotFound)` is now also true for a real 404, so `op.GetOrCreate` and `op.Upsert` treat a 404 from the lookup as "not found". Code which compared `err == op.ErrNotFound` by identity still works.
* Added typed errors for name resolution, so callers can detect a lookup failure with `errors.Is` and `errors.As` instead of matching the message (the messages do not change):
  * `api.ErrNameNotFound` (`core.ErrNameNotFound`) matches the error of a lookup by name which found nothing, for managed objects, applications, microservices, UI plugins, agents, device and smart groups, device profiles, configurations, firmware, software, user groups, user roles, users, tenants, binaries and trusted certificates. The error is a `*core.NameNotFoundError` (`api.NameNotFoundError`) with `Resource` and `Name`; `api.NameNotFound(err)` returns both. It is still a 404, so `api.IsNotFound` is true.
  * `*core.LookupError` (`api.LookupError`, `api.IsLookupError`) wraps every error which happens while a reference is resolved: all `ResolveID` methods, and with them the calls which resolve a name first (`Get` with `ByName`, ...). It carries the kind of resource and the reference. A caller can tell a failing lookup (for example a connection error while resolving a device name) from an error of the request it asked for.
  * `remoteaccess_configurations.ErrConfigurationNotFound` and `*ConfigurationNotFoundError` for `Configurations.ResolveID` with a name the device does not have (the message is still "remote access configuration not found: name=<name>"). They also match `api.ErrNameNotFound`.
* **Fixed**: the lookup by name of applications, microservices and UI plugins ignored a failed list request (a connection error, a 401, a 500) and reported "not found with name" instead. It now returns the error of the request. The same applies to the plugin catalog of `UIApplicationPlugins`.
* **Fixed**: the lookup by name of device and smart groups, device profiles, agents and configurations, and of user roles and trusted certificates, returned a plain error without a status. It is now a 404 `*core.NameNotFoundError` with the same message, so `api.IsNotFound` is true for it.
* Added `api.IsUnauthorized`, `api.IsForbidden`, `api.IsConflict` and `api.StatusCode(err) (int, bool)`. `api.IsNotFound` and `api.ErrHasStatus` now also work with the `api.Err*` sentinel values (they are `Error` values, not pointers).
* Docs: added an "Errors" section to the README and "Checking errors" to `docs/API_DESIGN.md`, and fixed examples there which used methods that do not exist (`Operations.Delete`, `ManagedObjects.GetOrCreate`).

### Shared lookup code and lint

The reference resolution of the services was copied between packages. It is now shared, so the services behave the same, and the repository lints for new copies. No exported identifier changes; the behavior changes are:

* The `ResolveID` of agents, device groups, smart groups and device profiles share one implementation (`pkg/c8y/internal/lookup`). The `ResolveID` and `RegisterResolver` of applications, microservices, UI plugins and managed objects share `source.Registry` (new, exported: `source.NewRegistry`, `Parse`, `Resolve`, `Register`). The client-side wildcard lookups of applications, microservices, UI plugins and user roles use the new `pagination.FindFirst` and `pagination.FindWildcard`.
* **Breaking (behavior)**: the messages of an empty and of an unknown reference are the same in every service:

  | Before | After |
  |---|---|
  | `empty application reference string` (also microservice, ui plugin) | `empty application reference` |
  | `empty source string` (managed objects) | `empty managed object reference` |
  | `unknown application resolver scheme: cockpit` (also microservice, ui plugin) | `unknown application resolver scheme: "cockpit"` |
  | `unknown resolver scheme: x` (managed objects) | `unknown managed object resolver scheme: "x"` |
* **Fixed**: a `query:` reference of agents, device groups, smart groups and device profiles which matches nothing now reports `core.IsNotFound(err)` as true (the message is unchanged: `agent not found: <query>`), like a `name:` reference. The metadata of the lookup has `source` "query" for a `query:` reference; it was "name".
* **Fixed**: a `contextPath:` reference of a microservice which matches nothing is a `*core.NameNotFoundError` (still a 404, same message), like the `name:` reference.
* `fmt.Errorf` calls which formatted the only error with `%v` or `%s` now use `%w`, so `errors.Is` and `errors.As` reach it (certutil, microservice registration, realtime patterns, measurement fragments). The messages are unchanged. Calls which deliberately only describe a second error (the last error of an enrollment timeout, a failed recovery or cleanup, the cause of an unavailable validation) keep `%v` and are marked `//nolint:errorlint`. `pipeline` finds an `*AbortError` with `errors.As`.
* Removed three copies of `isPlainID` (use `source.IsID`), the unused commented-out `Type` field of the alarm bulk-update options, and 10 comments about a refactoring which was finished.
* `AuthorizeWithDeviceFlow` passes its `ctx` to the token polling (it used `context.TODO()`), so cancelling the context stops the wait. `TrustedCertificates.Confirm` documents the roles the platform requires (a management tenant admin; it answers 403 otherwise). The retry of the token request on a 400 is documented.
* Lint: `.golangci.yml` enables `errorlint`, `nilerr`, `bodyclose`, `revive` (exported), `dupl` and `forbidigo` (no global `slog` in `pkg/c8y`). Only code added after commit `56caae4` is checked (`new-from-rev`), so the existing findings do not fail CI; the lint job fetches the full history for it. Generated files (`zz_generated*`, `pkg/c8y/jsonmodels`) are excluded from the linters and from the Sonar analysis (`.sonarcloud.properties`).
* `task test-ci` fails when the coverage of a package under `pkg/c8y/api` drops below its floor (`tools/coverfloor`, floors in `tools/coverfloor/floors.txt`, two points below the coverage of this change). The offline suite covers agents, device groups, smart groups and device profiles at 83% to 88% (they were 37% to 57%).
* Tests: `TestScopedServices` runs the verbs and the references of the four inventory-backed services against the fake server; `source.Registry` and `pagination.FindFirst`/`FindWildcard` have unit tests.

### Tooling and documentation

* `c8ygen lint` now compares operations (method + path) and requires a reason for every drift waiver; waivers can name a method (`POST /path`).
* The README describes v2 (install, quick start, Go 1.27, stability promise), and the docs use `/v2` import paths. `docs/API_DESIGN.md` explains the tenant default for tenant-scoped endpoints and how `Applications.List` differs from the `ListBy*` methods.
* CI checks the docs (`task check-docs`: no v1 import paths, every `package main` example builds) and runs `gorelease` against the latest v2 tag (`task check-api-compat`, blocking once `v2.0.0` exists).
* The fake server (`c8y-fakeserver`) behaves more like a Cumulocity tenant, so go-c8y-cli tests can run against it: a json `POST` or `PUT` without an `Accept` header to a REST resource (inventory, alarms, events, measurements, operations, identity, users) returns no body; the tenant offers the `OAUTH2_INTERNAL` login option (initRequest `/tenant/oauth?tenant_id=t12345`) besides `BASIC`; and the `/tenant/oauth` token has `iat`, `nbf`, and `exp` claims.
* The fake server (`c8y-fakeserver`) covers more of the platform, so more go-c8y-cli manual test suites run against it:
  * Inventory queries support `bygroupid(<id>)` (the objects below a group, through child devices, assets and additions) and `not(<expression>)`; `withParents=true` also works on the managed object list, and each parent is the managed object itself (name, type, fragments), like the platform.
  * Binary downloads (`/inventory/binaries/{id}` and `/event/events/{id}/binaries`) send a `Content-Disposition` header with the file name, and `PUT /event/events/{id}/binaries` replaces the attachment.
  * Application versions: an uploaded zip is stored as a binary, the version defaults to the one in the zip's `cumulocity.json`, a tag (such as `latest`) belongs to a single version, `PUT .../versions/{version}` updates the tags, and `?version=` or `?tag=` only select a single version with the `application/vnd.com.nsn.cumulocity.applicationversion+json` Accept header (otherwise the whole collection is returned). Applications can be listed with `availability` and `hasVersions` (which embeds the versions). The shared `Cumulocity community plugins` plugin and the microservice `advanced-software-mgmt` with a running instance are seeded.
  * The standard web applications (cockpit, devicemanagement, administration) are owned by the management tenant, user groups have numeric ids, the global roles of a tenant are seeded, and the self link of a user escapes `@` as `%40`.
  * A request with the wrong password of the seeded `admin` or of a user created with a password is answered with `401`. Users do not return their password. Other users are still accepted with any password.
  * `c8y-fakeserver --tls` (`fakeserver.NewTLSServer`) serves https with a self-signed certificate, so the self links start with `https://` like on a tenant. Clients must accept the certificate.
* The fake server coverage is measured and enforced. `TestFakeServerCoverage` (`internal/pkg/fakeserver/coverage_test.go`) reads every endpoint (method and path) the typed services of `pkg/c8y/api` call from their `SetMethod` and `SetURL` calls, sends each to the fake server, and writes the result to `docs/maintainers/FAKESERVER_COVERAGE.md`. The known gaps are an allowlist (`internal/pkg/fakeserver/testdata/fakeserver_coverage_gaps.txt`) that may only shrink: the test fails for a new SDK endpoint that is neither handled nor listed, and for a listed endpoint that is handled now. Regenerate both files with `UPDATE=1 go test ./internal/pkg/fakeserver -run TestFakeServerCoverage`. Before this change 235 of 306 endpoints were handled, now 250.
* The fake server (`c8y-fakeserver`) handles more endpoints used by go-c8y-cli:
  * Microservice log levels: `GET /service/{name}/loggers[/{logger}]` and `POST /service/{name}/loggers/{logger}` (`{"configuredLevel": null}` resets a logger; a logger inherits the level of its closest configured package, else `ROOT`). An unknown microservice answers `404`.
  * Data broker connectors: `/databroker/connectors` (create, list with paging, get, update, delete).
  * `POST /inventory/templates/globalId/{id}/externalId` (binds a SmartREST 1.0 X-Id to a managed object) and `POST /identity/search` (bulk external id lookup).
  * `POST /user/logout`, `POST /user/logout/{tenant}/allUsers` and `PUT /user/passwordReset` (rejects every token: the fake server issues none).
  * Inventory role assignments of a user keep their state: `GET/PUT/DELETE .../roles/inventory/{id}` work and `GET .../roles/inventory` lists the assignments of the user (`managedObject` filter). Before, the list was always empty and a `GET`, `PUT` or `DELETE` of one assignment answered like the list. `GET/PUT /user/devicePermissions/{id}` keep the owners of a managed object.
  * A request to an endpoint no handler implements still answers `404` (JSON for `/user`, `/tenant` and `/identity`, with the header `X-Fakeserver-Unrouted`).
* Fixed a flaky `Test_WatchSubscriptions_Lifecycle`: it counted the requests of the watcher around a lookup while the watcher polled every 20ms. The check is now its own test, `Test_WatchSubscriptions_NoRefreshOnMiss`, with a watcher that only polls once.

### Docs

* Added a package comment with a usage snippet to every package under `pkg/c8y/api` which had none (the `api` package and about 60 service packages), so the pkg.go.dev pages of the services are no longer empty.
* Added runnable `Example` functions which run offline against the in-process fake server: managed objects (create, get, `ListAll`, `ResolveID`), alarms, events, measurements, operations, software item and version, applications, users (`ResolveID` with a wildcard), pagination, error handling and dry run. The shared client setup is `internal/pkg/examplesetup`.
* README: added sections for pagination, dry run, request hooks and progress, and realtime, Notification 2.0 and remote access, a list of the examples, and a complete Features list. `docs/API_DESIGN.md`: fixed the client construction, the iterator example, documented the request hook, progress and `Client.Request`, the `IsSuccess` rule, the iterator aliases, and the implementation status.
* Removed `pkg/c8y/api/events/source_integration_example.go`. It only held commented-out code and exported nothing.

## Released

### v0.14.0

This release is a cleanup of the project which merges a long standing parallel branch. The parallel branch included a lot of changes which were used by the [go-c8y-cli](https://github.com/reubenmiller/go-c8y-cli) project. And like with any long lasting branches, it was hard to list all of the changes that were done since the last official release. Moving forward all releases will go through a more formal release process.

* Dry option improvements
    * Removed unnecessary indentation when displaying body in prettified json
    * Added dry output of form data information for PUT and POST requests
    * Dry run now displays `Body: (empty)` for PUT and POST requests when the input body is set to `nil`

* Added support for non-json type bodies

* Write log output `Body: (empty)` in the dry run if the request method is not PUT, PATCH or POST even if a body is provided

* Prevent nil panic by checking for an error when creating a new request

* Hide OAuth2 authorization cookie value and Xsrf Token when hide sensitive information is enabled
* Hide Host path when hide sensitive information is enabled
* Removed `EnforceStrength` in login options as it has changed from string to bool which was causing a parsing error.
* Added common request options (only supports DryRun for now)
* Added DryRunResponse option to return a fake response containing the Request that would have been sent
* Added `UnsilenceLogger` to re-enable logger output after using `SilenceLogger`
* Removed newline endings in log messages
* Fixed invalid options for `GetNewDeviceRequests`
* Added additional properties (owner, tenantId, creationTime) to `NewDeviceRequest`
* Added support for using bearer authorization
* Fixed bug when hiding tokens when it is empty

### v0.8.0

* Migrated to using github actions to run integration tests
* Added integration tests against a real tenant
* Fixed linting
* Fixed bug when uploading microservice binary where the `GET` method was being used instead of `POST`
* Added VS Code dev container to make it easier to contribute to project
