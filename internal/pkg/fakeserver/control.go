package fakeserver

import (
	"net/http"
	"strconv"
	"strings"
)

// controlPrefix is the reserved path of the control endpoint. It is not a
// Cumulocity path, so it cannot hide a platform route.
const controlPrefix = "/_fake/"

// handleControl answers the POST requests under /_fake/, which let a test in
// another process drop and refuse websockets and fail token requests:
//
//	POST /_fake/realtime/drop
//	POST /_fake/realtime/rejectUpgrades?status=&count=&message=
//	POST /_fake/notification2/drop[?subscription=]
//	POST /_fake/notification2/rejectUpgrades?status=&count=&message=&format=html|json
//	POST /_fake/notification2/failTokens?status=&count=
//
// It answers 204, or 400 with a JSON error for a bad parameter. A count below 0
// applies to every later request and 0 clears the fault; the default count is 1.
// The endpoint needs no credentials, so do not expose the server.
func (fs *FakeServer) handleControl(w http.ResponseWriter, r *http.Request) {
	action := strings.TrimPrefix(r.URL.Path, controlPrefix)
	if mqttAction, ok := strings.CutPrefix(action, "mqtt/"); ok {
		fs.handleMQTTControl(w, r, mqttAction)
		return
	}
	known := map[string]bool{
		"realtime/drop": true, "realtime/rejectUpgrades": true,
		"notification2/drop": true, "notification2/rejectUpgrades": true, "notification2/failTokens": true,
	}
	if !known[action] {
		writeError(w, http.StatusNotFound, "general/notFound", "Unknown control action: "+action)
		return
	}
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "general/methodNotAllowed", "Method not allowed")
		return
	}
	q := r.URL.Query()
	switch action {
	case "realtime/drop":
		fs.Realtime.DropConnections()
	case "notification2/drop":
		fs.Notification2.DropConnections(q.Get("subscription"))
	default:
		status, err := strconv.Atoi(q.Get("status"))
		if err != nil || status < 100 || status > 599 {
			writeError(w, http.StatusBadRequest, "general/badRequest", "status must be an HTTP status code from 100 to 599")
			return
		}
		count := 1
		if v := q.Get("count"); v != "" {
			if count, err = strconv.Atoi(v); err != nil {
				writeError(w, http.StatusBadRequest, "general/badRequest", "count must be an integer")
				return
			}
		}
		format := UpgradeFormat(q.Get("format"))
		if format == "" {
			format = UpgradeFormatHTML
		}
		if format != UpgradeFormatHTML && format != UpgradeFormatJSON {
			writeError(w, http.StatusBadRequest, "general/badRequest", "format must be html or json")
			return
		}
		switch action {
		case "realtime/rejectUpgrades":
			fs.Realtime.FailUpgradesWithMessage(status, count, q.Get("message"))
		case "notification2/rejectUpgrades":
			fs.Notification2.FailUpgradesWithMessage(status, count, q.Get("message"), format)
		case "notification2/failTokens":
			fs.Notification2.FailTokens(status, count)
		}
	}
	writeNoContent(w)
}
