package fakeserver

import (
	"net/http"
	"slices"
	"strings"
)

// objectSubPaths names the paths below the objects of one collection which are
// served.
type objectSubPaths struct {
	collection string   // path of the collection, "*" is any segment
	resource   string   // name of the object in a 404
	known      []string // first segment below the object, with a method if only that one is served
}

// subPaths lists the collections whose handlers act on the object itself when
// they do not know a path below it. Every other path below an object is a 404,
// so that e.g. a DELETE of it does not delete the object.
var subPaths = []objectSubPaths{
	{"/alarm/alarms", "alarm", nil},
	{"/application/applications", "application", []string{"versions", "binaries", "clone", "bootstrapUser", "PUT authType"}},
	{"/devicecontrol/bulkoperations", "devicecontrol/bulkOperation", nil},
	{"/devicecontrol/newDeviceRequests", "newDeviceRequest", nil},
	{"/devicecontrol/operations", "devicecontrol/operation", nil},
	{"/event/events", "event", []string{"binaries"}},
	{"/features", "feature", []string{"GET by-tenant", "PUT by-tenant"}},
	{"/inventory/binaries", "inventory/binary", nil},
	{"/inventory/managedObjects", "inventory/managedObject", []string{
		"childDevices", "childAssets", "childAdditions", "supportedMeasurements", "supportedSeries", "availability", "user",
	}},
	{"/measurement/measurements", "measurement", nil},
	{"/notification2/subscriptions", "subscription", nil},
	{"/retention/retentions", "retentionRule", nil},
	{"/tenant/loginOptions", "loginOption", []string{"accessMappings", "inventoryAccessMappings", "restrict"}},
	// an option is addressed by category and key
	{"/tenant/options/*", "option", []string{"PUT editable"}},
	{"/tenant/tenants", "tenant", []string{"applications", "tfa", "trusted-certificates", "trusted-certificates-pop"}},
	{"/user/*/groups", "user/group", []string{"roles", "users"}},
	{"/user/*/users", "user", []string{"devicePermissions", "groups", "roles"}},
	{"/user/inventoryroles", "user/inventoryRole", nil},
}

// registerSubPathRoutes adds the paths below an object which have a handler of
// their own.
func (fs *FakeServer) registerSubPathRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /user/{tenant}/users/{id}/tfa", whenExists(fs.Users, "user", func(w http.ResponseWriter, _ *http.Request) {
		// the fake keeps no TFA settings, so TFA is off for every user
		writeJSON(w, http.StatusOK, marshalJSON(map[string]any{"tfaEnabled": false, "tfaEnforced": false}))
	}))
	noContent := func(w http.ResponseWriter, _ *http.Request) { writeNoContent(w) }
	mux.HandleFunc("DELETE /user/{tenant}/users/{id}/tfa", noContent)
	mux.HandleFunc("DELETE /user/{tenant}/users/{id}/totpSecret/revoke", whenExists(fs.Users, "user", noContent))

	// removing the value of a tenant keeps the feature
	mux.HandleFunc("DELETE /features/{id}/by-tenant", whenExists(fs.Features, "feature", noContent))
	mux.HandleFunc("DELETE /features/{id}/by-tenant/{tenant}", whenExists(fs.Features, "feature", noContent))
}

// whenExists answers 404 when the store has no object with the {id} of the path.
func whenExists(store *Store, resource string, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if _, ok := store.Get(r.PathValue("id")); !ok {
			writeNotFound(w, resource)
			return
		}
		next(w, r)
	}
}

// refuseUnknownSubPaths answers 404 to a path below an object which is not in
// subPaths.
func refuseUnknownSubPaths(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		segments := extractPathSegments(r.URL.Path, "/")
		for _, c := range subPaths {
			sub, ok := c.subPath(segments)
			if ok && !slices.Contains(c.known, sub) && !slices.Contains(c.known, r.Method+" "+sub) {
				writeUnrouted(w, c.resource)
				return
			}
		}
		next(w, r)
	}
}

// subPath returns the first segment below an object of the collection, and
// whether the path has one.
func (c objectSubPaths) subPath(segments []string) (string, bool) {
	collection := strings.Split(c.collection[1:], "/")
	if len(segments) < len(collection)+2 {
		return "", false
	}
	for i, name := range collection {
		if name != "*" && name != segments[i] {
			return "", false
		}
	}
	return segments[len(collection)+1], true
}
