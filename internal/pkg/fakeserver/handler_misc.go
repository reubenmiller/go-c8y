package fakeserver

import (
	"bytes"
	"crypto/sha256"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/tidwall/gjson"
)

// newToken returns a token signed with the key of the server (HS256), whose
// claims hold the subscriber, the subscription and the expiry derived from the
// inbound request body, as the SDK's token-renewal path expects. A lifetime
// above 0 (SetTokenLifetime) wins; otherwise expiresInMinutes of the body
// decides, 1440 minutes when it has none. It also creates
// the queue of the subscriber, so messages are kept while it is not connected.
func (s *notification2State) newToken(tenant string, body json.RawMessage, lifetime time.Duration) string {
	var req struct {
		Subscriber   string `json:"subscriber"`
		Subscription string `json:"subscription"`
		Shared       bool   `json:"shared"`
		// ExpiresInMinutes is the lifetime of the token, 1440 (OAS default)
		// without it.
		ExpiresInMinutes int64 `json:"expiresInMinutes"`
	}
	_ = json.Unmarshal(body, &req)
	if lifetime <= 0 {
		minutes := req.ExpiresInMinutes
		if minutes <= 0 {
			minutes = 1440
		}
		lifetime = time.Duration(minutes) * time.Minute
	}
	if req.Subscriber == "" {
		req.Subscriber = "goc8y"
	}
	if req.Subscription == "" {
		req.Subscription = "fake"
	}
	sharedStr := "false"
	if req.Shared {
		sharedStr = "true"
	}
	s.delivery.queue(req.Subscription, req.Subscriber)
	now := time.Now().Unix()
	return s.signToken(jwt.MapClaims{
		"sub":    req.Subscriber,
		"topic":  tenant + "/" + req.Subscription,
		"shared": sharedStr,
		"iat":    now,
		"exp":    now + int64(lifetime.Seconds()),
	})
}

// handleAuditRecords routes /audit/auditRecords requests.
func (fs *FakeServer) handleAuditRecords(w http.ResponseWriter, r *http.Request) {
	id := extractID(r.URL.Path, "/audit/auditRecords")

	if id != "" {
		switch r.Method {
		case http.MethodGet:
			doc, ok := fs.AuditRecords.Get(id)
			if !ok {
				writeNotFound(w, "auditRecord")
				return
			}
			writeJSON(w, http.StatusOK, doc)
		default:
			writeError(w, http.StatusMethodNotAllowed, "general/methodNotAllowed", "Method not allowed")
		}
		return
	}

	switch r.Method {
	case http.MethodGet:
		items := OrderTimeItems(r, FilterItems(r, fs.AuditRecords.List()), OrderEvent)
		page := Paginate(r, items)
		writeJSON(w, http.StatusOK, BuildCollectionResponse(r, fs.URL(), "auditRecords", page))

	case http.MethodPost:
		body, err := readBody(r)
		if err != nil {
			writeError(w, http.StatusBadRequest, "general/badRequest", err.Error())
			return
		}
		_, doc := fs.AuditRecords.Create(body, fs.URL()+"/audit/auditRecords")
		writeJSON(w, http.StatusCreated, doc)

	default:
		writeError(w, http.StatusMethodNotAllowed, "general/methodNotAllowed", "Method not allowed")
	}
}

// handleRetentionRules routes /retention/retentions requests.
func (fs *FakeServer) handleRetentionRules(w http.ResponseWriter, r *http.Request) {
	if writeUnroutedSubPath(w, r.URL.Path, "/retention/retentions", "retentionRule") {
		return
	}
	id := extractID(r.URL.Path, "/retention/retentions")

	if id != "" {
		switch r.Method {
		case http.MethodGet:
			doc, ok := fs.RetentionRules.Get(id)
			if !ok {
				writeNotFound(w, "retentionRule")
				return
			}
			writeJSON(w, http.StatusOK, doc)

		case http.MethodPut:
			body, err := readBody(r)
			if err != nil {
				writeError(w, http.StatusBadRequest, "general/badRequest", err.Error())
				return
			}
			doc, ok := fs.RetentionRules.Update(id, body)
			if !ok {
				writeNotFound(w, "retentionRule")
				return
			}
			writeJSON(w, http.StatusOK, doc)

		case http.MethodDelete:
			if !fs.RetentionRules.Delete(id) {
				writeNotFound(w, "retentionRule")
				return
			}
			writeNoContent(w)

		default:
			writeError(w, http.StatusMethodNotAllowed, "general/methodNotAllowed", "Method not allowed")
		}
		return
	}

	switch r.Method {
	case http.MethodGet:
		items := fs.RetentionRules.List()
		page := Paginate(r, items)
		writeJSON(w, http.StatusOK, BuildCollectionResponse(r, fs.URL(), "retentionRules", page))

	case http.MethodPost:
		body, err := readBody(r)
		if err != nil {
			writeError(w, http.StatusBadRequest, "general/badRequest", err.Error())
			return
		}
		_, doc := fs.RetentionRules.Create(body, fs.URL()+"/retention/retentions")
		writeJSON(w, http.StatusCreated, doc)

	default:
		writeError(w, http.StatusMethodNotAllowed, "general/methodNotAllowed", "Method not allowed")
	}
}

// handleFeatures routes /features requests.
func (fs *FakeServer) handleFeatures(w http.ResponseWriter, r *http.Request) {
	id := extractID(r.URL.Path, "/features")

	// /features/{key}/by-tenant and /features/{key}/by-tenant/{tenantId}
	if segments := extractPathSegments(r.URL.Path, "/features"); len(segments) >= 2 {
		if segments[1] != "by-tenant" || len(segments) > 3 {
			writeUnrouted(w, "feature")
			return
		}
		// removing the value of a tenant keeps the feature
		if r.Method == http.MethodDelete {
			if _, ok := fs.Features.Get(id); !ok {
				writeNotFound(w, "feature")
				return
			}
			writeNoContent(w)
			return
		}
	}

	if id != "" {
		switch r.Method {
		case http.MethodGet:
			doc, ok := fs.Features.Get(id)
			if !ok {
				writeNotFound(w, "feature")
				return
			}
			writeJSON(w, http.StatusOK, doc)

		case http.MethodPut:
			body, err := readBody(r)
			if err != nil {
				writeError(w, http.StatusBadRequest, "general/badRequest", err.Error())
				return
			}
			doc, ok := fs.Features.Update(id, body)
			if !ok {
				writeNotFound(w, "feature")
				return
			}
			writeJSON(w, http.StatusOK, doc)

		case http.MethodDelete:
			if !fs.Features.Delete(id) {
				writeNotFound(w, "feature")
				return
			}
			writeNoContent(w)

		default:
			writeError(w, http.StatusMethodNotAllowed, "general/methodNotAllowed", "Method not allowed")
		}
		return
	}

	switch r.Method {
	case http.MethodGet:
		// Like the platform (and Features.List), the features are a plain
		// JSON array, not a paged collection.
		items := fs.Features.List()
		if items == nil {
			items = []json.RawMessage{}
		}
		body, err := json.Marshal(items)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "general/internalError", err.Error())
			return
		}
		writeJSON(w, http.StatusOK, body)

	case http.MethodPost:
		body, err := readBody(r)
		if err != nil {
			writeError(w, http.StatusBadRequest, "general/badRequest", err.Error())
			return
		}
		_, doc := fs.Features.Create(body, fs.URL()+"/features")
		writeJSON(w, http.StatusCreated, doc)

	default:
		writeError(w, http.StatusMethodNotAllowed, "general/methodNotAllowed", "Method not allowed")
	}
}

// handleNotification2 routes /notification2/ requests.
func (fs *FakeServer) handleNotification2(w http.ResponseWriter, r *http.Request) {
	id := extractID(r.URL.Path, "/notification2/subscriptions")

	// /notification2/token
	if strings.HasPrefix(r.URL.Path, "/notification2/token") {
		switch r.Method {
		case http.MethodPost:
			if status := fs.Notification2.nextTokenFault(); status != 0 {
				writeError(w, status, "notification2/subscriptionNotFound", "injected token failure")
				return
			}
			body, _ := readBody(r)
			resp := marshalJSON(map[string]any{
				"token": fs.Notification2.newToken(fs.tenantID(), body, fs.Notification2.lifetime()),
			})
			writeJSON(w, http.StatusOK, resp)
		default:
			writeError(w, http.StatusMethodNotAllowed, "general/methodNotAllowed", "Method not allowed")
		}
		return
	}

	// /notification2/unsubscribe
	if r.URL.Path == "/notification2/unsubscribe" {
		if r.Method == http.MethodPost {
			writeJSON(w, http.StatusOK, marshalJSON(map[string]any{
				"result": "DELETED",
			}))
			return
		}
	}

	if writeUnroutedSubPath(w, r.URL.Path, "/notification2/subscriptions", "subscription") {
		return
	}
	// /notification2/subscriptions
	if id != "" {
		switch r.Method {
		case http.MethodGet:
			doc, ok := fs.Notification2Subscriptions.Get(id)
			if !ok {
				writeNotFound(w, "subscription")
				return
			}
			writeJSON(w, http.StatusOK, doc)

		case http.MethodDelete:
			if !fs.Notification2Subscriptions.Delete(id) {
				writeNotFound(w, "subscription")
				return
			}
			writeNoContent(w)

		default:
			writeError(w, http.StatusMethodNotAllowed, "general/methodNotAllowed", "Method not allowed")
		}
		return
	}

	switch r.Method {
	case http.MethodGet:
		items := FilterItems(r, fs.Notification2Subscriptions.List())
		for _, field := range []string{"context", "subscription"} {
			if want := r.URL.Query().Get(field); want != "" {
				items = slices.DeleteFunc(items, func(item json.RawMessage) bool {
					return getJSONString(item, field) != want
				})
			}
		}
		page := Paginate(r, items)
		writeJSON(w, http.StatusOK, BuildCollectionResponse(r, fs.URL(), "subscriptions", page))

	case http.MethodPost:
		body, err := readBody(r)
		if err != nil {
			writeError(w, http.StatusBadRequest, "general/badRequest", err.Error())
			return
		}
		if typeFilter := getJSONPath(body, "subscriptionFilter.typeFilter"); !validTypeFilter(typeFilter) {
			errorType, message := typeFilterRefusal(typeFilter)
			writeError(w, http.StatusUnprocessableEntity, errorType, message)
			return
		}
		if fs.notification2SubscriptionExists(body) {
			writeError(w, http.StatusConflict, "notification2/conflict", "A subscription with the same name, context and source exists")
			return
		}
		_, doc := fs.Notification2Subscriptions.Create(body, fs.URL()+"/notification2/subscriptions")
		writeJSON(w, http.StatusCreated, doc)

	case http.MethodDelete:
		// DeleteBySource: source/context query params filter what gets removed.
		src := r.URL.Query().Get("source")
		ctxFilter := r.URL.Query().Get("context")
		for _, doc := range fs.Notification2Subscriptions.List() {
			docID := getJSONString(doc, "id")
			docCtx := getJSONString(doc, "context")
			if src != "" && getJSONString(doc, "source") != src {
				// "source" may be a nested object; fall back to source.id.
				if getNestedString(doc, "source", "id") != src {
					continue
				}
			}
			if ctxFilter != "" && docCtx != ctxFilter {
				continue
			}
			fs.Notification2Subscriptions.Delete(docID)
		}
		writeNoContent(w)

	default:
		writeError(w, http.StatusMethodNotAllowed, "general/methodNotAllowed", "Method not allowed")
	}
}

// getNestedString extracts a nested string field like body[outer][inner].
func getNestedString(doc json.RawMessage, outer, inner string) string {
	var m map[string]json.RawMessage
	if err := json.Unmarshal(doc, &m); err != nil {
		return ""
	}
	raw, ok := m[outer]
	if !ok {
		return ""
	}
	return getJSONString(raw, inner)
}

// handleDeviceRequests routes /devicecontrol/newDeviceRequests.
func (fs *FakeServer) handleDeviceRequests(w http.ResponseWriter, r *http.Request) {
	if writeUnroutedSubPath(w, r.URL.Path, "/devicecontrol/newDeviceRequests", "newDeviceRequest") {
		return
	}
	id := extractID(r.URL.Path, "/devicecontrol/newDeviceRequests")

	if id != "" {
		switch r.Method {
		case http.MethodGet:
			doc, ok := fs.DeviceRequests.Get(id)
			if !ok {
				writeNotFound(w, "newDeviceRequest")
				return
			}
			writeJSON(w, http.StatusOK, doc)

		case http.MethodPut:
			body, err := readBody(r)
			if err != nil {
				writeError(w, http.StatusBadRequest, "general/badRequest", err.Error())
				return
			}
			doc, ok := fs.DeviceRequests.Update(id, body)
			if !ok {
				writeNotFound(w, "newDeviceRequest")
				return
			}
			writeJSON(w, http.StatusOK, doc)

		case http.MethodDelete:
			if !fs.DeviceRequests.Delete(id) {
				writeNotFound(w, "newDeviceRequest")
				return
			}
			writeNoContent(w)

		default:
			writeError(w, http.StatusMethodNotAllowed, "general/methodNotAllowed", "Method not allowed")
		}
		return
	}

	switch r.Method {
	case http.MethodGet:
		items := fs.DeviceRequests.List()
		page := Paginate(r, items)
		writeJSON(w, http.StatusOK, BuildCollectionResponse(r, fs.URL(), "newDeviceRequests", page))

	case http.MethodPost:
		body, err := readBody(r)
		if err != nil {
			writeError(w, http.StatusBadRequest, "general/badRequest", err.Error())
			return
		}
		reqID := getJSONString(body, "id")
		if reqID == "" {
			reqID = NextID()
		}
		body = mergeFields(body, map[string]any{
			"id":     reqID,
			"self":   fs.URL() + "/devicecontrol/newDeviceRequests/" + reqID,
			"status": "WAITING_FOR_CONNECTION",
		})
		fs.DeviceRequests.CreateWithID(reqID, body)
		writeJSON(w, http.StatusCreated, body)

	default:
		writeError(w, http.StatusMethodNotAllowed, "general/methodNotAllowed", "Method not allowed")
	}
}

// handleDeviceCredentials handles /devicecontrol/deviceCredentials.
func (fs *FakeServer) handleDeviceCredentials(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodPost:
		body, _ := readBody(r)
		deviceID := getJSONString(body, "id")
		resp := marshalJSON(map[string]any{
			"id":       deviceID,
			"tenantId": fs.tenantID(),
			"username": "device_" + deviceID,
			"password": "***",
			"self":     fs.URL() + "/devicecontrol/deviceCredentials",
		})
		writeJSON(w, http.StatusCreated, resp)

	default:
		writeError(w, http.StatusMethodNotAllowed, "general/methodNotAllowed", "Method not allowed")
	}
}

// marshalJSON is defined in server.go — the following is for json.RawMessage convenience.
// This file uses the package-level marshalJSON from server.go.
var _ json.RawMessage // ensure import is used

// handleBulkNewDeviceRequests handles POST /devicecontrol/bulkNewDeviceRequests (file upload).
func (fs *FakeServer) handleBulkNewDeviceRequests(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "general/methodNotAllowed", "Method not allowed")
		return
	}
	if err := r.ParseMultipartForm(32 << 20); err != nil {
		writeError(w, http.StatusBadRequest, "general/badRequest", err.Error())
		return
	}
	// The file part may come without a file name (a plain form field).
	var content []byte
	if f, _, ferr := r.FormFile("file"); ferr == nil {
		var err error
		content, err = io.ReadAll(f)
		f.Close()
		if err != nil {
			writeError(w, http.StatusBadRequest, "general/badRequest", err.Error())
			return
		}
	} else if values := r.MultipartForm.Value["file"]; len(values) > 0 {
		content = []byte(values[0])
	} else {
		writeError(w, http.StatusBadRequest, "general/badRequest", "missing file part")
		return
	}
	rows, err := parseBulkCSV(content)
	if err != nil {
		writeError(w, http.StatusBadRequest, "general/badRequest", err.Error())
		return
	}

	// Each row creates a device with its external ID, as Cumulocity does. A row
	// whose external ID already exists is not an error: the platform updates
	// the credentials of the device and lists it in credentialUpdatedList,
	// unless the device used the password before ("Error during password
	// validation.", e.g. when the same file is registered twice).
	created := 0
	failed := []map[string]any{}
	updated := []map[string]any{}
	for _, row := range rows {
		id := row["ID"]
		idType := row["IDTYPE"]
		if idType == "" {
			idType = "c8y_Serial"
		}
		if id == "" {
			failed = append(failed, map[string]any{"deviceId": id, "failureReason": "missing ID"})
			continue
		}
		storeKey := idType + ":" + id
		credentials := row["CREDENTIALS"]
		if _, exists := fs.ExternalIDs.Get(storeKey); exists {
			if !fs.addDeviceCredentials(storeKey, credentials) {
				failed = append(failed, map[string]any{"deviceId": id, "bulkNewDeviceStatus": "FAILED", "failureReason": "Error during password validation."})
				continue
			}
			updated = append(updated, map[string]any{"deviceId": id, "bulkNewDeviceStatus": "CREDENTIAL_UPDATED"})
			continue
		}
		fs.addDeviceCredentials(storeKey, credentials)
		mo := map[string]any{"name": id, "c8y_IsDevice": map[string]any{}}
		if v := row["NAME"]; v != "" {
			mo["name"] = v
		}
		if v := row["TYPE"]; v != "" {
			mo["type"] = v
		}
		if row["com_cumulocity_model_Agent.active"] == "true" {
			mo["com_cumulocity_model_Agent"] = map[string]any{}
		}
		moID, _ := fs.ManagedObjects.Create(marshalJSON(mo), fs.URL()+"/inventory/managedObjects")
		if otp := row["ENROLLMENT_OTP"]; otp != "" {
			fs.Enrollments.CreateWithID(id, marshalJSON(map[string]any{"otp": otp}))
		}
		fs.ExternalIDs.CreateWithID(storeKey, marshalJSON(map[string]any{
			"type":       idType,
			"externalId": id,
			"managedObject": map[string]any{
				"id":   moID,
				"self": fs.URL() + "/inventory/managedObjects/" + moID,
			},
			"self": fs.URL() + "/identity/externalIds/" + idType + "/" + id,
		}))
		created++
	}

	status := "CREATED"
	if len(failed) > 0 {
		status = "PARTIAL"
		if created == 0 {
			status = "FAILED"
		}
	}
	// Like the platform, answer 200 when no device was created (only the
	// credentials of existing devices were updated).
	httpStatus := http.StatusCreated
	if created == 0 && len(updated) > 0 && len(failed) == 0 {
		httpStatus = http.StatusOK
	}
	resp := map[string]any{
		"numberOfAll":        len(rows),
		"numberOfCreated":    created,
		"numberOfFailed":     len(failed),
		"numberOfSuccessful": created + len(updated),
		"failedCreationList": failed,
		"status":             status,
	}
	if len(updated) > 0 {
		resp["credentialUpdatedList"] = updated
	}
	writeJSON(w, httpStatus, marshalJSON(resp))
}

// addDeviceCredentials records the credentials a bulk registered device is
// given. It returns false, and records nothing, when the device used them
// before. Empty credentials (e.g. certificate authentication) are not kept.
func (fs *FakeServer) addDeviceCredentials(storeKey, credentials string) bool {
	if credentials == "" {
		return true
	}
	fs.passwordsMu.Lock()
	defer fs.passwordsMu.Unlock()
	if slices.Contains(fs.deviceCredentials[storeKey], credentials) {
		return false
	}
	fs.deviceCredentials[storeKey] = append(fs.deviceCredentials[storeKey], credentials)
	return true
}

// parseBulkCSV reads a bulk registration file: a header row and one row per
// device, separated by a tab, comma or semicolon (detected from the header).
func parseBulkCSV(content []byte) ([]map[string]string, error) {
	header, _, _ := strings.Cut(string(content), "\n")
	reader := csv.NewReader(bytes.NewReader(content))
	reader.FieldsPerRecord = -1
	reader.Comma = ','
	for _, sep := range []rune{'\t', ';'} {
		if strings.ContainsRune(header, sep) {
			reader.Comma = sep
			break
		}
	}
	records, err := reader.ReadAll()
	if err != nil {
		return nil, err
	}
	if len(records) == 0 {
		return nil, fmt.Errorf("empty file")
	}
	rows := make([]map[string]string, 0, len(records)-1)
	for _, record := range records[1:] {
		row := map[string]string{}
		for i, key := range records[0] {
			if i < len(record) {
				row[strings.TrimSpace(key)] = strings.TrimSpace(record[i])
			}
		}
		rows = append(rows, row)
	}
	return rows, nil
}

// handleRemoteAccess routes /service/remoteaccess/ requests.
func (fs *FakeServer) handleRemoteAccess(w http.ResponseWriter, r *http.Request) {
	if strings.HasPrefix(r.URL.Path, "/service/remoteaccess/client/") {
		fs.handleRemoteAccessClient(w, r)
		return
	}
	// /service/remoteaccess/devices/{moId}/configurations[/{id}]
	segments := extractPathSegments(r.URL.Path, "/service/remoteaccess/devices")
	if len(segments) < 2 {
		writeNotFound(w, "remoteaccess")
		return
	}
	// segments: [moId, "configurations", ...rest]

	if len(segments) == 2 {
		// /service/remoteaccess/devices/{moId}/configurations
		switch r.Method {
		case http.MethodGet:
			items := []json.RawMessage{}
			for _, doc := range fs.RemoteAccessConfigs.List() {
				if device, _ := fs.remoteAccessDevices.Load(gjson.GetBytes(doc, "id").String()); device == segments[0] {
					items = append(items, doc)
				}
			}
			writeJSON(w, http.StatusOK, marshalJSON(items))
		case http.MethodPost:
			body, err := readBody(r)
			if err != nil {
				writeError(w, http.StatusBadRequest, "general/badRequest", err.Error())
				return
			}
			if body, err = remoteAccessDocument(body); err != nil {
				writeError(w, http.StatusUnprocessableEntity, "CloudRemoteAccess/Error", err.Error())
				return
			}
			id, doc := fs.RemoteAccessConfigs.Create(body, fs.URL()+r.URL.Path)
			fs.remoteAccessDevices.Store(id, segments[0])
			writeJSON(w, http.StatusCreated, doc)
		default:
			writeError(w, http.StatusMethodNotAllowed, "general/methodNotAllowed", "Method not allowed")
		}
		return
	}

	// /service/remoteaccess/devices/{moId}/configurations/{id}
	configID := segments[2]
	switch r.Method {
	case http.MethodGet:
		doc, ok := fs.RemoteAccessConfigs.Get(configID)
		if !ok {
			writeNotFound(w, "remoteaccess/configuration")
			return
		}
		writeJSON(w, http.StatusOK, doc)
	case http.MethodPut:
		body, err := readBody(r)
		if err != nil {
			writeError(w, http.StatusBadRequest, "general/badRequest", err.Error())
			return
		}
		if body, err = remoteAccessDocument(body); err != nil {
			writeError(w, http.StatusUnprocessableEntity, "CloudRemoteAccess/Error", err.Error())
			return
		}
		doc, ok := fs.RemoteAccessConfigs.Update(configID, body)
		if !ok {
			writeNotFound(w, "remoteaccess/configuration")
			return
		}
		writeJSON(w, http.StatusOK, doc)
	case http.MethodDelete:
		if !fs.RemoteAccessConfigs.Delete(configID) {
			writeNotFound(w, "remoteaccess/configuration")
			return
		}
		writeNoContent(w)
	default:
		writeError(w, http.StatusMethodNotAllowed, "general/methodNotAllowed", "Method not allowed")
	}
}

// remoteAccessDocument returns the configuration of a request as the platform
// stores it: the credentials are nested, and their secrets are encrypted.
func remoteAccessDocument(body json.RawMessage) (json.RawMessage, error) {
	var doc map[string]any
	if err := json.Unmarshal(body, &doc); err != nil {
		return nil, err
	}
	credentials, ok := doc["credentials"].(map[string]any)
	if !ok {
		credentials = map[string]any{}
	}
	for key, nested := range map[string]string{
		"credentialsType": "type", "username": "username", "password": "password",
		"publicKey": "publicKey", "privateKey": "privateKey", "hostKey": "hostKey",
	} {
		if value, ok := doc[key]; ok {
			credentials[nested] = value
			delete(doc, key)
		}
	}
	if password, _ := credentials["password"].(string); credentials["type"] == "USER_PASS" && password == "" {
		return nil, errors.New("password must be provided in USER_PASS credentials")
	}
	for _, key := range []string{"password", "privateKey"} {
		if value, _ := credentials[key].(string); value != "" {
			credentials[key] = fmt.Sprintf("{cipher}%x", sha256.Sum256([]byte(value)))
		}
	}
	if len(credentials) > 0 {
		doc["credentials"] = credentials
	}
	return json.Marshal(doc)
}

// handleRemoteAccessClient serves the remote access websocket
// (/service/remoteaccess/client/{moId}/configurations/{id}) of a stored
// configuration. The device side is an echo server: every message is sent
// back unchanged, so a local proxy can be tested end to end.
func (fs *FakeServer) handleRemoteAccessClient(w http.ResponseWriter, r *http.Request) {
	segments := extractPathSegments(r.URL.Path, "/service/remoteaccess/client")
	if len(segments) != 3 || segments[1] != "configurations" {
		writeNotFound(w, "remoteaccess")
		return
	}
	if _, ok := fs.RemoteAccessConfigs.Get(segments[2]); !ok {
		writeNotFound(w, "remoteaccess/configuration")
		return
	}
	conn, err := wsUpgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer conn.Close()
	for {
		messageType, data, err := conn.ReadMessage()
		if err != nil {
			return
		}
		if err := conn.WriteMessage(messageType, data); err != nil {
			return
		}
	}
}

// notification2SubscriptionExists reports whether a subscription with the name,
// the context and the source of the body exists (the platform answers 409 to a
// second one).
func (fs *FakeServer) notification2SubscriptionExists(body json.RawMessage) bool {
	name := getJSONString(body, "subscription")
	ctx := getJSONString(body, "context")
	source := getNestedString(body, "source", "id")
	for _, doc := range fs.Notification2Subscriptions.List() {
		if getJSONString(doc, "subscription") == name &&
			getJSONString(doc, "context") == ctx &&
			getNestedString(doc, "source", "id") == source {
			return true
		}
	}
	return false
}
