package fakeserver

import (
	"encoding/json"
	"math"
	"net/http"
	"slices"
	"sort"
	"strconv"
	"strings"
)

// handleManagedObjects routes /inventory/managedObjects requests.
func (fs *FakeServer) handleManagedObjects(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Path

	// Extract segments after /inventory/managedObjects/
	segments := extractPathSegments(path, "/inventory/managedObjects")

	// /inventory/managedObjects (collection)
	if r.Method == http.MethodGet && refuseOpenQuote(w, r) {
		return
	}

	if len(segments) == 0 {
		fs.handleManagedObjectCollection(w, r)
		return
	}

	// /inventory/managedObjects/count
	if len(segments) == 1 && segments[0] == "count" {
		fs.handleManagedObjectCount(w, r)
		return
	}

	moID := segments[0]

	// /inventory/managedObjects/{id}/childDevices
	if len(segments) >= 2 {
		switch segments[1] {
		case "childDevices":
			fs.handleChildRelationship(w, r, moID, "childDevices", fs.ChildDevices)
			return
		case "childAssets":
			fs.handleChildRelationship(w, r, moID, "childAssets", fs.ChildAssets)
			return
		case "childAdditions":
			fs.handleChildRelationship(w, r, moID, "childAdditions", fs.ChildAdditions)
			return
		case "supportedMeasurements":
			fs.handleSupportedMeasurements(w, r, moID)
			return
		case "supportedSeries":
			fs.handleSupportedSeries(w, r, moID)
			return
		case "availability":
			fs.handleAvailability(w, r, moID)
			return
		case "user":
			fs.handleMOUser(w, r, moID)
			return
		}
	}

	// /inventory/managedObjects/{id}
	fs.handleManagedObjectSingle(w, r, moID)
}

// handleManagedObjectCount answers GET /inventory/managedObjects/count with the
// number of managed objects matching the request filters, as a bare integer body
// (matching real Cumulocity).
func (fs *FakeServer) handleManagedObjectCount(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "general/methodNotAllowed", "Method not allowed")
		return
	}
	items := fs.filterManagedObjects(r)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(strconv.Itoa(len(items))))
}

func (fs *FakeServer) handleManagedObjectCollection(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		items := fs.filterManagedObjects(r)
		page := Paginate(r, items)
		if r.URL.Query().Get("withParents") == "true" {
			// Add the parents to each object of the page (not to the stored objects)
			withParents := make([]json.RawMessage, len(page.Items))
			for i, item := range page.Items {
				withParents[i] = fs.withParents(getJSONString(item, "id"), item)
			}
			page.Items = withParents
		}
		writeJSON(w, http.StatusOK, BuildCollectionResponse(r, fs.URL(), "managedObjects", page))

	case http.MethodPost:
		ct := r.Header.Get("Content-Type")
		if strings.Contains(ct, "vnd.com.nsn.cumulocity.managedobjectcollection") {
			// Bulk create: body is {"managedObjects": [...]}
			fs.handleBulkCreateManagedObjects(w, r)
			return
		}
		body, err := readBody(r)
		if err != nil {
			writeError(w, http.StatusBadRequest, "general/badRequest", err.Error())
			return
		}
		doc, ok := fs.createManagedObject(w, body)
		if !ok {
			return
		}
		writeJSON(w, http.StatusCreated, doc)

	case http.MethodPut:
		// Bulk update: Content-Type application/vnd.com.nsn.cumulocity.managedobjectcollection+json
		fs.handleBulkUpdateManagedObjects(w, r)

	default:
		writeError(w, http.StatusMethodNotAllowed, "general/methodNotAllowed", "Method not allowed")
	}
}

// handleBulkCreateManagedObjects processes a bulk POST of managed objects.
func (fs *FakeServer) handleBulkCreateManagedObjects(w http.ResponseWriter, r *http.Request) {
	body, err := readBody(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "general/badRequest", err.Error())
		return
	}
	var envelope struct {
		ManagedObjects []json.RawMessage `json:"managedObjects"`
	}
	if err := json.Unmarshal(body, &envelope); err != nil {
		writeError(w, http.StatusBadRequest, "general/badRequest", err.Error())
		return
	}
	if !fs.validateBulkCreate(w, envelope.ManagedObjects) {
		return
	}
	var created []json.RawMessage
	for _, item := range envelope.ManagedObjects {
		doc, ok := fs.createManagedObject(w, item)
		if !ok {
			return
		}
		created = append(created, doc)
	}
	if created == nil {
		created = []json.RawMessage{}
	}
	page := Paginate(r, created)
	writeJSON(w, http.StatusOK, BuildCollectionResponse(r, fs.URL(), "managedObjects", page))
}

// handleBulkUpdateManagedObjects processes a bulk PUT of managed objects.
func (fs *FakeServer) handleBulkUpdateManagedObjects(w http.ResponseWriter, r *http.Request) {
	body, err := readBody(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "general/badRequest", err.Error())
		return
	}
	var envelope struct {
		ManagedObjects []json.RawMessage `json:"managedObjects"`
	}
	if err := json.Unmarshal(body, &envelope); err != nil {
		writeError(w, http.StatusBadRequest, "general/badRequest", err.Error())
		return
	}
	if !fs.validateBulkUpdate(w, envelope.ManagedObjects) {
		return
	}
	var updated []json.RawMessage
	for _, item := range envelope.ManagedObjects {
		id := getJSONString(item, "id")
		if id == "" {
			continue
		}
		doc, ok := fs.ManagedObjects.Update(id, item)
		if ok {
			updated = append(updated, doc)
		}
	}
	if updated == nil {
		updated = []json.RawMessage{}
	}
	page := Paginate(r, updated)
	writeJSON(w, http.StatusOK, BuildCollectionResponse(r, fs.URL(), "managedObjects", page))
}

func (fs *FakeServer) handleManagedObjectSingle(w http.ResponseWriter, r *http.Request, id string) {
	switch r.Method {
	case http.MethodGet:
		doc, ok := fs.ManagedObjects.Get(id)
		if !ok {
			writeNotFound(w, "inventory/managedObject", id)
			return
		}
		if r.URL.Query().Get("withParents") == "true" {
			doc = fs.withParents(id, doc)
		}
		writeJSON(w, http.StatusOK, doc)

	case http.MethodPut:
		body, err := readBody(r)
		if err != nil {
			writeError(w, http.StatusBadRequest, "general/badRequest", err.Error())
			return
		}
		doc, ok := fs.ManagedObjects.Update(id, body)
		if !ok {
			writeNotFound(w, "inventory/managedObject", id)
			return
		}
		writeJSON(w, http.StatusOK, doc)

	case http.MethodDelete:
		// Handle cascade delete
		cascade := r.URL.Query().Get("cascade") == "true" || r.URL.Query().Get("forceCascade") == "true"
		if cascade {
			fs.cascadeDelete(id)
		}
		if !fs.ManagedObjects.Delete(id) {
			writeNotFound(w, "inventory/managedObject", id)
			return
		}
		writeNoContent(w)

	default:
		writeError(w, http.StatusMethodNotAllowed, "general/methodNotAllowed", "Method not allowed")
	}
}

// cascadeDelete removes child devices, assets, and additions recursively.
func (fs *FakeServer) cascadeDelete(id string) {
	fs.ManagedObjects.mu.Lock()
	childDevices := fs.ChildDevices[id]
	childAssets := fs.ChildAssets[id]
	childAdditions := fs.ChildAdditions[id]
	delete(fs.ChildDevices, id)
	delete(fs.ChildAssets, id)
	delete(fs.ChildAdditions, id)
	fs.ManagedObjects.mu.Unlock()

	for _, childID := range childDevices {
		fs.cascadeDelete(childID)
		fs.ManagedObjects.Delete(childID)
	}
	for _, childID := range childAssets {
		fs.cascadeDelete(childID)
		fs.ManagedObjects.Delete(childID)
	}
	for _, childID := range childAdditions {
		fs.cascadeDelete(childID)
		fs.ManagedObjects.Delete(childID)
		// a linked binary is kept in its own store
		fs.Binaries.Delete(childID)
	}
}

// childReferenceObject is the managedObject of a child reference in a list:
// the id and self link, and the name when the child has one, as the platform
// returns it. The reference is not the full object (no other fragment).
func (fs *FakeServer) childReferenceObject(childID string) map[string]any {
	ref := map[string]any{
		"id":   childID,
		"self": fs.URL() + "/inventory/managedObjects/" + childID,
	}
	if doc, ok := fs.ManagedObjects.Get(childID); ok {
		if name := getJSONString(doc, "name"); name != "" {
			ref["name"] = name
		}
	}
	return ref
}

// handleChildRelationship handles child device/asset/addition endpoints.
func (fs *FakeServer) handleChildRelationship(w http.ResponseWriter, r *http.Request, parentID, relType string, relMap map[string][]string) {
	if _, ok := fs.ManagedObjects.Get(parentID); !ok {
		writeNotFound(w, "inventory/managedObject", parentID)
		return
	}

	// A third path segment (…/{relType}/{child}) targets a single reference.
	segments := extractPathSegments(r.URL.Path, "/inventory/managedObjects")
	reqChildID := ""
	if len(segments) >= 3 {
		reqChildID = segments[2]
	}

	switch r.Method {
	case http.MethodGet:
		fs.ManagedObjects.mu.RLock()
		childIDs := relMap[parentID]
		fs.ManagedObjects.mu.RUnlock()

		// GET …/{relType}/{child}: return the single managedObjectReference.
		if reqChildID != "" {
			found := false
			for _, id := range childIDs {
				if id == reqChildID {
					found = true
					break
				}
			}
			if !found {
				writeNotFound(w, "inventory/managedObjectReference")
				return
			}
			writeJSON(w, http.StatusOK, marshalJSON(map[string]any{
				"managedObject": map[string]any{
					"id":   reqChildID,
					"self": fs.URL() + "/inventory/managedObjects/" + reqChildID,
				},
				"self": fs.URL() + "/inventory/managedObjects/" + parentID + "/" + relType + "/" + reqChildID,
			}))
			return
		}

		var refs []json.RawMessage
		for _, childID := range childIDs {
			// If a query/filter is specified, look up the actual MO and filter on it
			if q := r.URL.Query().Get("query"); q != "" {
				doc, ok := fs.ManagedObjects.Get(childID)
				if !ok {
					continue
				}
				filtered := fs.applyCQLFilter([]json.RawMessage{doc}, q)
				if len(filtered) == 0 {
					continue
				}
			}

			ref := marshalJSON(map[string]any{
				"managedObject": fs.childReferenceObject(childID),
				"self":          fs.URL() + "/inventory/managedObjects/" + parentID + "/" + relType + "/" + childID,
			})
			refs = append(refs, ref)
		}
		if refs == nil {
			refs = []json.RawMessage{}
		}

		page := Paginate(r, refs)
		writeJSON(w, http.StatusOK, BuildCollectionResponse(r, fs.URL(), "references", page))

	case http.MethodPost:
		body, err := readBody(r)
		if err != nil {
			writeError(w, http.StatusBadRequest, "general/badRequest", err.Error())
			return
		}

		// Body can be {"managedObject": {"id": "123"}} or just {"id": "123"}
		childID := getNestedID(body)

		// If no ID found, this is a create-and-add request (e.g., Content-Type: application/vnd.com.nsn.cumulocity.managedobject+json)
		if childID == "" {
			// Check if this looks like a create request (has fields other than id/managedObject)
			ct := r.Header.Get("Content-Type")
			if strings.Contains(ct, "managedObject") || getJSONString(body, "name") != "" || getJSONString(body, "type") != "" {
				// Create a new managed object and add it as a child
				newID, newDoc := fs.ManagedObjects.Create(body, fs.URL()+"/inventory/managedObjects")
				childID = newID

				fs.ManagedObjects.mu.Lock()
				relMap[parentID] = append(relMap[parentID], childID)
				fs.ManagedObjects.mu.Unlock()

				writeJSON(w, http.StatusCreated, newDoc)
				return
			}
			writeError(w, http.StatusBadRequest, "general/badRequest", "Missing managedObject.id or id")
			return
		}

		fs.ManagedObjects.mu.Lock()
		relMap[parentID] = append(relMap[parentID], childID)
		fs.ManagedObjects.mu.Unlock()

		ref := marshalJSON(map[string]any{
			"managedObject": map[string]any{
				"id":   childID,
				"self": fs.URL() + "/inventory/managedObjects/" + childID,
			},
			"self": fs.URL() + "/inventory/managedObjects/" + parentID + "/" + relType + "/" + childID,
		})
		writeJSON(w, http.StatusCreated, ref)

	case http.MethodDelete:
		toRemove := map[string]struct{}{}
		if reqChildID != "" {
			// Path-based unassign: DELETE …/{relType}/{child}.
			toRemove[reqChildID] = struct{}{}
		} else {
			// Collection unassign: body is a managedObjectReferenceCollection
			// containing references with managedObject.id values to remove.
			body, _ := readBody(r)
			var envelope struct {
				References []struct {
					ManagedObject struct {
						ID string `json:"id"`
					} `json:"managedObject"`
				} `json:"references"`
			}
			_ = json.Unmarshal(body, &envelope)
			for _, ref := range envelope.References {
				if ref.ManagedObject.ID != "" {
					toRemove[ref.ManagedObject.ID] = struct{}{}
				}
			}
		}
		fs.ManagedObjects.mu.Lock()
		filtered := relMap[parentID][:0]
		for _, id := range relMap[parentID] {
			if _, drop := toRemove[id]; drop {
				continue
			}
			filtered = append(filtered, id)
		}
		relMap[parentID] = filtered
		fs.ManagedObjects.mu.Unlock()
		writeNoContent(w)

	default:
		writeError(w, http.StatusMethodNotAllowed, "general/methodNotAllowed", "Method not allowed")
	}
}

// supportedSeries returns the series of the stored measurements of an object.
func (fs *FakeServer) supportedSeries(moID string) []seriesID {
	var items []json.RawMessage
	for _, item := range fs.Measurements.List() {
		if getJSONPath(item, "source.id") == moID {
			items = append(items, item)
		}
	}
	return seriesOrder(collectSeriesSamples(items), nil)
}

func (fs *FakeServer) handleSupportedMeasurements(w http.ResponseWriter, _ *http.Request, moID string) {
	types := []string{}
	for _, s := range fs.supportedSeries(moID) {
		if !slices.Contains(types, s.Type) {
			types = append(types, s.Type)
		}
	}
	resp := marshalJSON(map[string]any{
		"c8y_SupportedMeasurements": types,
	})
	writeJSON(w, http.StatusOK, resp)
}

func (fs *FakeServer) handleSupportedSeries(w http.ResponseWriter, _ *http.Request, moID string) {
	series := []string{}
	for _, s := range fs.supportedSeries(moID) {
		series = append(series, s.Type+"."+s.Name)
	}
	resp := marshalJSON(map[string]any{
		"c8y_SupportedSeries": series,
	})
	writeJSON(w, http.StatusOK, resp)
}

func (fs *FakeServer) handleAvailability(w http.ResponseWriter, r *http.Request, moID string) {
	resp := marshalJSON(map[string]any{
		"id":     moID,
		"status": "AVAILABLE",
		"self":   fs.URL() + "/inventory/managedObjects/" + moID + "/availability",
	})
	writeJSON(w, http.StatusOK, resp)
}

func (fs *FakeServer) handleMOUser(w http.ResponseWriter, r *http.Request, moID string) {
	switch r.Method {
	case http.MethodGet:
		resp := marshalJSON(map[string]any{
			"id":       moID,
			"userName": "device_" + moID,
			"self":     fs.URL() + "/inventory/managedObjects/" + moID + "/user",
			"enabled":  true,
		})
		writeJSON(w, http.StatusOK, resp)
	case http.MethodPut:
		body, _ := readBody(r)
		writeJSON(w, http.StatusOK, body)
	default:
		writeError(w, http.StatusMethodNotAllowed, "general/methodNotAllowed", "Method not allowed")
	}
}

// filterManagedObjects applies inventory-specific query parameter filtering.
func (fs *FakeServer) filterManagedObjects(r *http.Request) []json.RawMessage {
	items := fs.ManagedObjects.List()
	q := r.URL.Query()

	// Like the platform, a query (query or q) replaces the plain filter
	// parameters (type, fragmentType, ids, ...): they are ignored when present.
	//
	// `q` is the device query: the platform adds the criterion
	// fragmentType=c8y_IsDevice to it, `query` does not.
	queryStr := q.Get("query")
	deviceQuery := false
	if queryStr == "" {
		queryStr = q.Get("q")
		deviceQuery = queryStr != ""
	}
	if queryStr != "" {
		if deviceQuery {
			isDevice := hasField("c8y_IsDevice")
			var devices []json.RawMessage
			for _, item := range items {
				if isDevice(item) {
					devices = append(devices, item)
				}
			}
			items = devices
		}
		items = fs.applyCQLFilter(items, queryStr)
		return applyCQLOrderBy(items, queryStr)
	}

	// Standard filters
	items = FilterItems(r, items)

	if ids := q.Get("ids"); ids != "" {
		idSet := make(map[string]struct{})
		for _, id := range strings.Split(ids, ",") {
			idSet[strings.TrimSpace(id)] = struct{}{}
		}
		var filtered []json.RawMessage
		for _, item := range items {
			if _, ok := idSet[getJSONString(item, "id")]; ok {
				filtered = append(filtered, item)
			}
		}
		items = filtered
	}

	return items
}

// applyCQLFilter applies a very simplified CQL (Cumulocity Query Language) filter.
// Supports: has(fragment), type eq 'value', name eq 'value', and AND/OR combinations.
// Strips "order by ...", "$orderby=..." clauses before filtering.
// Handles $filter=(...) format used by inventory queries.
func applyCQLFilter(items []json.RawMessage, query string) []json.RawMessage {
	return filterCQL(nil, items, query)
}

// applyCQLFilter is the free function applyCQLFilter with the relationship based functions, such
// as bygroupid(<id>), resolved against the fake server's hierarchy.
func (fs *FakeServer) applyCQLFilter(items []json.RawMessage, query string) []json.RawMessage {
	return filterCQL(fs.groupMembers, items, query)
}

// groupMembers returns the ids of the direct children of the managed object id
// in the hierarchy: its child devices, child assets and child additions, and
// not their children. The platform's bygroupid(<id>) lists one level.
func (fs *FakeServer) groupMembers(id string) map[string]bool {
	fs.ManagedObjects.mu.RLock()
	defer fs.ManagedObjects.mu.RUnlock()
	members := map[string]bool{}
	for _, relMap := range []map[string][]string{fs.ChildDevices, fs.ChildAssets, fs.ChildAdditions} {
		for _, child := range relMap[id] {
			members[child] = true
		}
	}
	return members
}

// filterCQL implements applyCQLFilter. members resolves bygroupid(<id>) and may
// be nil, in which case the function matches nothing.
func filterCQL(members func(id string) map[string]bool, items []json.RawMessage, query string) []json.RawMessage {
	query = strings.TrimSpace(query)
	if query == "" {
		return items
	}

	// Handle "$filter=(...) $orderby=..." format
	if strings.HasPrefix(query, "$filter=") {
		query = strings.TrimPrefix(query, "$filter=")
		// Strip $orderby
		if idx := strings.Index(maskQuoted(query), " $orderby="); idx >= 0 {
			query = strings.TrimSpace(query[:idx])
		}
		return filterCQL(members, items, stripWrappingParens(strings.TrimSpace(query)))
	}

	// Strip "order by ..." suffix (case-insensitive)
	if idx := strings.Index(strings.ToLower(maskQuoted(query)), " order by "); idx >= 0 {
		query = strings.TrimSpace(query[:idx])
	}
	if query == "" {
		return items
	}

	// Handle "expr1 and expr2" (simple AND). Split only at parenthesis depth 0 —
	// "(type eq 'a') and (name eq 'b')" must split between the groups, not
	// inside one (the shape the go-c8y name resolvers emit).
	if idx := topLevelIndex(query, " and "); idx >= 0 {
		left := strings.TrimSpace(query[:idx])
		right := strings.TrimSpace(query[idx+5:])
		items = filterCQL(members, items, left)
		return filterCQL(members, items, right)
	}

	// Handle "not(expr)": the items which do not match expr
	if len(query) > 4 && strings.EqualFold(query[:4], "not(") && parensCloseAtEnd(query[3:]) {
		matching := map[string]bool{}
		for _, item := range filterCQL(members, items, query[4:len(query)-1]) {
			matching[string(item)] = true
		}
		var filtered []json.RawMessage
		for _, item := range items {
			if !matching[string(item)] {
				filtered = append(filtered, item)
			}
		}
		return filtered
	}

	// Handle "bygroupid(id)": the direct children of the object
	if len(query) > 11 && strings.EqualFold(query[:10], "bygroupid(") && parensCloseAtEnd(query[9:]) {
		var below map[string]bool
		if members != nil {
			below = members(strings.Trim(strings.TrimSpace(query[10:len(query)-1]), "'\""))
		}
		var filtered []json.RawMessage
		for _, item := range items {
			if below[getJSONString(item, "id")] {
				filtered = append(filtered, item)
			}
		}
		return filtered
	}

	// Handle "has(fragment)"
	if strings.HasPrefix(query, "has(") && strings.HasSuffix(query, ")") {
		fragment := strings.TrimPrefix(query, "has(")
		fragment = strings.TrimSuffix(fragment, ")")
		var filtered []json.RawMessage
		for _, item := range items {
			if hasField(fragment)(item) {
				filtered = append(filtered, item)
			}
		}
		return filtered
	}

	// Strip wrapping parentheses (e.g., "(name eq 'foo')")
	if stripped := stripWrappingParens(query); stripped != query {
		return filterCQL(members, items, stripped)
	}

	// Handle "field eq 'value'" – supports "*" wildcards anywhere in the value
	// (e.g. name eq 'foo*', name eq '*foo*'), like the platform
	if name, text, ok := strings.Cut(query, " eq "); ok {
		field := strings.TrimSpace(name)
		value := queryValue(text)
		var filtered []json.RawMessage
		for _, item := range items {
			if matchesEquals(item, field, value) {
				filtered = append(filtered, item)
			}
		}
		return filtered
	}

	// Handle comparison operators: "field gt 'value'" (also lt/ge/le/ne). This is
	// what the inventory _id keyset cursor relies on ("_id gt '123'"). The
	// pseudo-field _id maps to the document id and compares numerically; other
	// fields compare numerically when both sides parse as numbers, lexically
	// otherwise (so creationTime.date comparisons work on RFC3339 values).
	for _, op := range []string{" ge ", " le ", " gt ", " lt ", " ne "} {
		idx := strings.Index(maskQuoted(query), op)
		if idx < 0 {
			continue
		}
		field := strings.TrimSpace(query[:idx])
		value := queryValue(query[idx+len(op):])
		path := field
		if field == "_id" {
			path = "id"
		}
		opName := strings.TrimSpace(op)
		var filtered []json.RawMessage
		for _, item := range items {
			if matchesFieldComparison(item, path, opName, value) {
				filtered = append(filtered, item)
			}
		}
		return filtered
	}

	// Fallback: no filtering
	return items
}

// maskQuoted returns s with every byte inside single quotes replaced, so that
// an operator or a parenthesis of a value is not taken for one of the query. The
// result has the length of s. A quote which is written twice closes the value
// and opens it again, so it needs no extra care.
func maskQuoted(s string) string {
	masked := []byte(s)
	quoted := false
	for i, b := range masked {
		if b == '\'' {
			quoted = !quoted
		} else if quoted {
			masked[i] = 'x'
		}
	}
	return string(masked)
}

// queryValue returns the value of a comparison: a quote inside single quotes is
// written twice (test TestNamesWithQuotes).
func queryValue(text string) string {
	text = strings.TrimSpace(text)
	if len(text) > 1 && text[0] == '\'' && text[len(text)-1] == '\'' {
		return strings.ReplaceAll(text[1:len(text)-1], "''", "'")
	}
	return strings.Trim(text, "'\"")
}

// refuseOpenQuote answers 422 to a query with a quote which is not closed, as
// the platform does, and reports whether it did.
func refuseOpenQuote(w http.ResponseWriter, r *http.Request) bool {
	params := r.URL.Query()
	for _, name := range []string{"query", "q"} {
		if strings.Count(params.Get(name), "'")%2 != 0 {
			writeError(w, http.StatusUnprocessableEntity, "inventory/Invalid Data", "The query cannot be parsed: a quote is not closed")
			return true
		}
	}
	return false
}

// matchesEquals evaluates "field eq 'value'". A number field equals every way
// of writing the number (1.50 is 1.5), any other field is matched as text.
func matchesEquals(doc json.RawMessage, path, value string) bool {
	if n, ok := getJSONValue(doc, path).(json.Number); ok {
		if f, err := strconv.ParseFloat(value, 64); err == nil && !math.IsNaN(f) {
			return compareValues(numberText(n), value) == 0
		}
	}
	return matchWildcard(value, getJSONPath(doc, path))
}

// matchesFieldComparison evaluates "field gt value" and the like. A missing
// field is not greater or less than anything.
func matchesFieldComparison(doc json.RawMessage, path, op, value string) bool {
	if op != "ne" && getJSONValue(doc, path) == nil {
		return false
	}
	return matchesComparison(getJSONPath(doc, path), op, value)
}

// matchWildcard reports whether actual matches pattern, where each "*" in the
// pattern matches any (possibly empty) run of characters. A pattern without
// "*" must match exactly.
func matchWildcard(pattern, actual string) bool {
	if !strings.Contains(pattern, "*") {
		return pattern == actual
	}
	parts := strings.Split(pattern, "*")
	first, last := parts[0], parts[len(parts)-1]
	if !strings.HasPrefix(actual, first) {
		return false
	}
	rest := actual[len(first):]
	for _, part := range parts[1 : len(parts)-1] {
		idx := strings.Index(rest, part)
		if idx < 0 {
			return false
		}
		rest = rest[idx+len(part):]
	}
	return strings.HasSuffix(rest, last)
}

// stripWrappingParens removes outer parentheses only when the leading "(" is
// closed by the final ")" — "(a) and (b)" is left alone (stripping would
// corrupt it into "a) and (b"), while "((a) and (b))" loses one layer.
func stripWrappingParens(q string) string {
	for strings.HasPrefix(q, "(") && strings.HasSuffix(q, ")") && parensCloseAtEnd(q) {
		q = strings.TrimSpace(q[1 : len(q)-1])
	}
	return q
}

// parensCloseAtEnd reports whether the first "(" of q is matched by q's final
// character.
func parensCloseAtEnd(q string) bool {
	depth := 0
	for i, r := range []byte(maskQuoted(q)) {
		switch r {
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				return i == len(q)-1
			}
		}
	}
	return false
}

// topLevelIndex finds the first occurrence of substr in s (case-insensitive)
// at parenthesis depth 0, or -1.
func topLevelIndex(s, substr string) int {
	lower := strings.ToLower(maskQuoted(s))
	sub := strings.ToLower(substr)
	depth := 0
	for i := 0; i+len(sub) <= len(lower); i++ {
		switch lower[i] {
		case '(':
			depth++
		case ')':
			depth--
		}
		if depth == 0 && strings.HasPrefix(lower[i:], sub) {
			return i
		}
	}
	return -1
}

// matchesComparison evaluates "actual <op> value" using compareValues.
func matchesComparison(actual, op, value string) bool {
	c := compareValues(actual, value)
	switch op {
	case "gt":
		return c > 0
	case "lt":
		return c < 0
	case "ge":
		return c >= 0
	case "le":
		return c <= 0
	case "ne":
		return c != 0
	default:
		return false
	}
}

// applyCQLOrderBy parses a "$orderby=<field> [asc|desc]" clause from an inventory
// query string and sorts items accordingly. _id sorts numerically by the
// document id; other fields use compareValues. Only the first sort key is
// honoured. No-op when the query carries no $orderby clause.
func applyCQLOrderBy(items []json.RawMessage, query string) []json.RawMessage {
	idx := strings.Index(query, "$orderby=")
	if idx < 0 {
		return items
	}
	clause := strings.TrimSpace(query[idx+len("$orderby="):])
	if c := strings.Index(clause, ","); c >= 0 {
		clause = strings.TrimSpace(clause[:c])
	}
	fields := strings.Fields(clause)
	if len(fields) == 0 {
		return items
	}
	path := fields[0]
	if path == "_id" {
		path = "id"
	}
	desc := len(fields) > 1 && strings.EqualFold(fields[1], "desc")
	sort.SliceStable(items, func(i, j int) bool {
		c := compareValues(getJSONPath(items[i], path), getJSONPath(items[j], path))
		if desc {
			return c > 0
		}
		return c < 0
	})
	return items
}

// getNestedID extracts an ID from {"managedObject": {"id": "X"}} or {"id": "X"}.
func getNestedID(doc json.RawMessage) string {
	var m map[string]json.RawMessage
	if err := json.Unmarshal(doc, &m); err != nil {
		return ""
	}
	// Try {"managedObject": {"id": "X"}}
	if moRaw, ok := m["managedObject"]; ok {
		var mo map[string]json.RawMessage
		if err := json.Unmarshal(moRaw, &mo); err == nil {
			if idRaw, ok := mo["id"]; ok {
				return strings.Trim(string(idRaw), `"`)
			}
		}
	}
	// Try {"id": "X"}
	if idRaw, ok := m["id"]; ok {
		return strings.Trim(string(idRaw), `"`)
	}
	return ""
}

// withParents adds assetParents, additionParents and deviceParents to doc:
// the flat list of all parents and grandparents of the managed object for
// each kind of relationship, the direct parents first, as Cumulocity does
// for withParents=true.
func (fs *FakeServer) withParents(id string, doc json.RawMessage) json.RawMessage {
	fs.ManagedObjects.mu.RLock()
	parents := map[string][]string{
		"assetParents":    ancestors(id, fs.ChildAssets),
		"additionParents": ancestors(id, fs.ChildAdditions),
		"deviceParents":   ancestors(id, fs.ChildDevices),
	}
	fs.ManagedObjects.mu.RUnlock()

	fields := map[string]any{}
	for name, ids := range parents {
		refs := []map[string]any{}
		for _, parentID := range ids {
			ref := map[string]any{"id": parentID, "self": fs.URL() + "/inventory/managedObjects/" + parentID}
			if parent, ok := fs.ManagedObjects.Get(parentID); ok {
				// Cumulocity returns the parent managed object itself (name, type,
				// owner, fragments, ...), not only its id: clients such as the
				// software version lookups read the parent's type and name.
				var full map[string]any
				if json.Unmarshal(parent, &full) == nil {
					for k, v := range full {
						ref[k] = v
					}
				}
			}
			refs = append(refs, map[string]any{"managedObject": ref})
		}
		fields[name] = map[string]any{
			"references": refs,
			"self":       fs.URL() + "/inventory/managedObjects/" + id + "/" + strings.TrimSuffix(name, "Parents") + "Parents",
		}
	}
	return mergeFields(doc, fields)
}

// ancestors lists the parents of id in relMap (parent -> children), then
// their parents, breadth first, without duplicates.
func ancestors(id string, relMap map[string][]string) []string {
	var out []string
	seen := map[string]bool{id: true}
	level := []string{id}
	for len(level) > 0 {
		var next []string
		for _, child := range level {
			for parent, children := range relMap {
				if !seen[parent] && slices.Contains(children, child) {
					seen[parent] = true
					next = append(next, parent)
				}
			}
		}
		slices.Sort(next)
		out = append(out, next...)
		level = next
	}
	return out
}
