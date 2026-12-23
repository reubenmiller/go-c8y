package fakeserver

import (
	"net/http"
	"strconv"
	"strings"
)

// handleMQTTControl answers the control requests of the MQTT broker:
//
//	GET  /_fake/mqtt/connections
//	POST /_fake/mqtt/keepOlder?count=n
//	POST /_fake/mqtt/drop?endpoint=core|service&clientId=&mode=close|reset
//	POST /_fake/mqtt/refuse?endpoint=core|service&code=&count=
func (fs *FakeServer) handleMQTTControl(w http.ResponseWriter, r *http.Request, action string) {
	method := http.MethodPost
	switch action {
	case "connections":
		method = http.MethodGet
	case "keepOlder", "drop", "refuse":
	default:
		writeError(w, http.StatusNotFound, "general/notFound", "Unknown control action: mqtt/"+action)
		return
	}
	if r.Method != method {
		writeError(w, http.StatusMethodNotAllowed, "general/methodNotAllowed", "Method not allowed")
		return
	}
	if action == "connections" {
		writeJSON(w, http.StatusOK, marshalJSON(map[string]any{"connections": fs.MQTT.Connections()}))
		return
	}
	q := r.URL.Query()
	bad := func(message string) { writeError(w, http.StatusBadRequest, "general/badRequest", message) }
	count := 1
	if v := q.Get("count"); v != "" {
		var err error
		if count, err = strconv.Atoi(v); err != nil {
			bad("count must be an integer")
			return
		}
	}
	endpoint := q.Get("endpoint")
	if action != "keepOlder" && endpoint != MQTTCore && endpoint != MQTTService {
		bad("endpoint must be core or service")
		return
	}
	switch action {
	case "keepOlder":
		fs.MQTT.KeepOlder(count)
	case "drop":
		mode := strings.ToLower(q.Get("mode"))
		if mode != "" && mode != "close" && mode != "reset" {
			bad("mode must be close or reset")
			return
		}
		fs.MQTT.Drop(endpoint, q.Get("clientId"), mode)
	case "refuse":
		code, err := strconv.ParseUint(q.Get("code"), 0, 8)
		if err != nil || code == 0 {
			bad("code must be a reason code from 1 to 255")
			return
		}
		fs.MQTT.Refuse(endpoint, byte(code), count)
	}
	writeNoContent(w)
}
