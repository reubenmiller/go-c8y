package fakeserver

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/smartrest"
	"github.com/tidwall/gjson"
)

// SmartREST over the fake MQTT broker: rows go to the REST handlers of the
// fake, and operations go to s/ds.

const (
	serialType        = "c8y_Serial"
	collectionOfMOs   = "/inventory/managedObjects"
	openQuoteError    = "50,,Error of type: SuperCsvException with message: unexpected end of file while reading quoted column beginning on line 1 and ending on line 1"
	unknownOperation  = "50,%s,Error of type: DeviceControlServiceException with message: Finding device data from database failed"
	unsupportedRow    = "50,%s,The fake server does not support this template"
	unsupportedJSON   = "50,,The fake server does not support JSON via MQTT"
	deviceTypeDefault = "c8y_MQTTDevice"
	childTypeDefault  = "c8y_MQTTChildDevice"
)

// rowContext is the device of a row and where its answers go.
type rowContext struct {
	b    *MQTTBroker
	c    *mqttClient
	id   string // template ID
	f    []string
	ext  string // external ID of the device or child
	mode string // processing mode
	mo   string // managed object of ext
}

// field returns the value at position i, or "".
func (r *rowContext) field(i int) string {
	if i < len(r.f) {
		return r.f[i]
	}
	return ""
}

func (r *rowContext) reply(topic, row string) { r.c.deliver(topic, row) }

func (r *rowContext) ignored(reason string) {
	slog.Info("fake MQTT: ignored like the platform", "template", r.id, "device", r.ext, "reason", reason)
}

// process handles a published message of an allowed topic.
func (b *MQTTBroker) process(c *mqttClient, topic string, payload []byte) {
	levels := strings.Split(topic, "/")
	if len(levels) < 2 || levels[1] != "us" || !slices.Contains(smartrestTopicLevels, levels[0]) {
		if c.endpoint == MQTTCore && !slices.Contains(smartrestTopicLevels, levels[0]) {
			slog.Info("fake MQTT: JSON via MQTT is not supported", "topic", topic)
			c.deliver("s/e", unsupportedJSON)
		}
		return
	}
	mode := map[string]string{"t": "TRANSIENT", "q": "QUIESCENT", "c": "CEP"}[levels[0]]
	records, err := smartrest.Parse(payload)
	if len(records) == 0 && err == nil {
		slog.Info("fake MQTT: ignored like the platform", "reason", "empty message")
		return
	}
	for _, record := range records {
		r := &rowContext{b: b, c: c, id: record.ID, f: record.Fields, mode: mode,
			ext: strings.Join(append([]string{c.device}, levels[2:]...), ":")}
		if problem := b.row(r); problem != "" {
			r.reply("s/e", problem)
		} else if c.endpoint == MQTTCore && r.mo != "" {
			b.rest200(http.MethodPut, collectionOfMOs+"/"+r.mo, map[string]any{"c8y_Connection": map[string]any{"status": "CONNECTED"}}, "")
		}
	}
	if errors.Is(err, smartrest.ErrUnclosedQuote) {
		c.deliver("s/e", openQuoteError)
	}
}

// checkRow returns the row of s/e for a row which the platform rejects.
func checkRow(t smartrest.Template, r *rowContext) string {
	var required []string
	missing := false
	for i, field := range t.Fields {
		if field.Required {
			required = append(required, field.Name)
			missing = missing || r.field(i) == ""
		}
	}
	if missing {
		noun := "value"
		if len(required) > 1 {
			noun = "values"
		}
		return fmt.Sprintf("41,%s,requires '%d' %s: %s", r.id, len(required), noun, strings.Join(required, ", "))
	}
	for i, field := range t.Fields {
		isNumber := field.Type == smartrest.TypeNumber || field.Type == smartrest.TypeInteger
		if isNumber && r.field(i) != "" {
			if n, err := strconv.ParseFloat(r.field(i), 64); err != nil || math.IsNaN(n) || math.IsInf(n, 0) {
				return fmt.Sprintf("41,%s,value is not a number", r.id)
			}
		}
	}
	return ""
}

// row handles one row and returns the row for s/e, or "".
func (b *MQTTBroker) row(r *rowContext) string {
	t, ok := smartrest.LookupTemplate(r.id)
	if !ok || t.ID != r.id || t.Direction != smartrest.Upstream {
		return fmt.Sprintf("40,%s,No static template for this message id", r.id)
	}
	if problem := checkRow(t, r); problem != "" {
		return problem
	}
	handler, ok := smartrestHandlers[r.id]
	if !ok && r.id != "100" {
		return fmt.Sprintf(unsupportedRow, r.id)
	}
	mo, created, err := b.ensureDevice(r)
	if err != nil {
		return fmt.Sprintf("50,%s,%s", r.id, err)
	}
	r.mo = mo
	if r.id == "100" {
		if !created {
			return "41,100,Device already existing"
		}
		return ""
	}
	return handler(r)
}

func (fs *FakeServer) mqttDevice(ext string) (string, bool) {
	doc, ok := fs.ExternalIDs.Get(serialType + ":" + ext)
	if !ok {
		return "", false
	}
	id := getJSONPath(doc, "managedObject.id")
	_, exists := fs.ManagedObjects.Get(id)
	return id, exists
}

// ensureDevice returns the managed object of the row, creating the device and
// a child of the first level.
func (b *MQTTBroker) ensureDevice(r *rowContext) (string, bool, error) {
	b.devices.Lock()
	defer b.devices.Unlock()
	if id, ok := b.fs.mqttDevice(r.ext); ok {
		return id, false, nil
	}
	root, child, isChild := strings.Cut(r.ext, ":")
	parent, ok := b.fs.mqttDevice(root)
	if !ok {
		name, deviceType := "MQTT Device "+root, deviceTypeDefault
		if r.id == "100" && !isChild {
			if v := r.field(0); v != "" {
				name = v
			}
			if v := r.field(1); v != "" {
				deviceType = v
			}
		}
		var err error
		if parent, err = b.createMO(root, name, deviceType); err != nil {
			return "", false, err
		}
		if !isChild {
			return parent, true, nil
		}
	}
	if strings.Contains(child, ":") {
		return "", false, fmt.Errorf("the child %q does not exist", child)
	}
	id, err := b.createChild(parent, r.ext, "MQTT Device "+child, childTypeDefault)
	return id, true, err
}

func (b *MQTTBroker) createMO(ext, name, deviceType string) (string, error) {
	doc, err := b.rest(http.MethodPost, collectionOfMOs, map[string]any{
		"name": name, "type": deviceType, "c8y_IsDevice": map[string]any{}, "com_cumulocity_model_Agent": map[string]any{},
	}, "")
	if err != nil {
		return "", err
	}
	id := doc.Get("id").String()
	b.fs.storeExternalID(id, serialType, ext)
	return id, nil
}

func (b *MQTTBroker) createChild(parent, ext, name, deviceType string) (string, error) {
	id, err := b.createMO(ext, name, deviceType)
	if err != nil {
		return "", err
	}
	_, err = b.rest(http.MethodPost, collectionOfMOs+"/"+parent+"/childDevices", map[string]any{"managedObject": map[string]any{"id": id}}, "")
	return id, err
}

// rest calls a REST handler of the fake in process, as the admin user.
func (b *MQTTBroker) rest(method, path string, body any, mode string) (gjson.Result, error) {
	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(marshalJSON(body))
	}
	req := httptest.NewRequest(method, path, reader)
	b.fs.passwordsMu.RLock()
	password := b.fs.passwords["admin"]
	b.fs.passwordsMu.RUnlock()
	req.SetBasicAuth("admin", password)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	if mode != "" {
		req.Header.Set("X-Cumulocity-Processing-Mode", mode)
	}
	b.mu.Lock()
	if b.handler == nil {
		b.handler = b.fs.handler()
	}
	handler := b.handler
	b.mu.Unlock()
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)
	doc := gjson.ParseBytes(w.Body.Bytes())
	if w.Code >= 300 {
		return doc, fmt.Errorf("%s", doc.Get("message").String())
	}
	return doc, nil
}

// rest200 is rest where a failure is only logged.
func (b *MQTTBroker) rest200(method, path string, body any, mode string) {
	if _, err := b.rest(method, path, body, mode); err != nil {
		slog.Info("fake MQTT: request failed", "method", method, "path", path, "err", err)
	}
}

// send calls a REST handler for a row and returns the row for s/e, or "".
func (r *rowContext) send(method, path string, body any) string {
	if _, err := r.b.rest(method, path, body, r.mode); err != nil {
		return fmt.Sprintf("50,%s,%s", r.id, err)
	}
	return ""
}

// update changes the managed object of the device.
func (r *rowContext) update(fragments map[string]any) string {
	return r.send(http.MethodPut, collectionOfMOs+"/"+r.mo, fragments)
}

// time is the time of the value at position i; a missing or bad one is now.
func (r *rowContext) time(i int) string {
	v := r.field(i)
	if v != "" {
		if _, err := time.Parse(time.RFC3339, v); err == nil {
			return v
		}
		r.ignored("bad time " + v)
	}
	return time.Now().UTC().Format("2006-01-02T15:04:05.000Z07:00")
}

func (r *rowContext) number(i int) float64 {
	n, _ := strconv.ParseFloat(r.field(i), 64)
	return n
}

// values returns the fields at the positions of names which are set.
func (r *rowContext) values(names ...string) map[string]any {
	m := map[string]any{}
	for i, name := range names {
		if v := r.field(i); v != "" && name != "" {
			m[name] = v
		}
	}
	return m
}

// groups splits the fields from start into objects with the names.
func (r *rowContext) groups(start int, names ...string) []any {
	out := []any{}
	for i := start; i < len(r.f); i += len(names) {
		m := map[string]any{}
		for j, name := range names {
			m[name] = r.field(i + j)
		}
		out = append(out, m)
	}
	return out
}

// list is every field of the row.
func (r *rowContext) list() []string { return append([]string{}, r.f...) }

func (r *rowContext) measurement(kind, when string, fragments map[string]any) string {
	body := map[string]any{"source": map[string]any{"id": r.mo}, "type": kind, "time": when}
	for k, v := range fragments {
		body[k] = v
	}
	return r.send(http.MethodPost, "/measurement/measurements", body)
}

func series(value float64, unit string) map[string]any {
	m := map[string]any{"value": value}
	if unit != "" {
		m["unit"] = unit
	}
	return m
}

// singleSeries is the handler of a template with one value and a time.
func singleSeries(kind, name, unit string) func(*rowContext) string {
	return func(r *rowContext) string {
		return r.measurement(kind, r.time(1), map[string]any{kind: map[string]any{name: series(r.number(0), unit)}})
	}
}

// property is the handler of a template which sets one fragment from its fields.
func property(fragment string, names ...string) func(*rowContext) string {
	return func(r *rowContext) string {
		return r.update(map[string]any{fragment: r.values(names...)})
	}
}

// listProperty is the handler of a template whose values are one list.
func listProperty(fragment string) func(*rowContext) string {
	return func(r *rowContext) string { return r.update(map[string]any{fragment: r.list()}) }
}

func alarm(severity string) func(*rowContext) string {
	return func(r *rowContext) string {
		text := r.field(1)
		if text == "" {
			text = r.field(0)
		}
		doc, err := r.b.rest(http.MethodPost, "/alarm/alarms/upsert", map[string]any{
			"source": map[string]any{"id": r.mo}, "type": r.field(0), "text": text, "severity": severity, "status": "ACTIVE", "time": r.time(2),
		}, r.mode)
		if err != nil {
			return fmt.Sprintf("50,%s,%s", r.id, err)
		}
		if previous := doc.Get("previousState"); previous.IsObject() {
			count := max(previous.Get("count").Int(), 1) + 1
			return r.send(http.MethodPut, "/alarm/alarms/"+doc.Get("alarm.id").String(), map[string]any{"count": count})
		}
		return ""
	}
}

// openAlarms changes the alarms of the device and type which are not cleared.
func (r *rowContext) openAlarms(change map[string]any) string {
	found := false
	for _, a := range r.b.fs.Alarms.List() {
		doc := gjson.ParseBytes(a)
		if doc.Get("source.id").String() != r.mo || doc.Get("type").String() != r.field(0) || doc.Get("status").String() == "CLEARED" {
			continue
		}
		found = true
		if problem := r.send(http.MethodPut, "/alarm/alarms/"+doc.Get("id").String(), change); problem != "" {
			return problem
		}
	}
	if !found {
		r.ignored("no open alarm " + r.field(0))
	}
	return ""
}

func removed(names []string) map[string]any {
	m := map[string]any{}
	for _, n := range names {
		m[n] = nil
	}
	return m
}

func event(kind string, fragments map[string]any, r *rowContext, text, when string) string {
	body := map[string]any{"source": map[string]any{"id": r.mo}, "type": kind, "text": text, "time": when}
	for k, v := range fragments {
		body[k] = v
	}
	return r.send(http.MethodPost, "/event/events", body)
}

func locationEvent(moveDevice bool) func(*rowContext) string {
	return func(r *rowContext) string {
		position := map[string]any{"lat": r.number(0), "lng": r.number(1), "alt": r.number(2), "accuracy": r.number(3)}
		if moveDevice {
			if problem := r.update(map[string]any{"c8y_Position": position}); problem != "" {
				return problem
			}
		}
		return event("c8y_LocationUpdate", map[string]any{"c8y_Position": position}, r, "Location updated", r.time(4))
	}
}

var smartrestHandlers map[string]func(*rowContext) string

// The map is filled here because the handlers reach it again through rest.
func init() {
	smartrestHandlers = map[string]func(*rowContext) string{
		"101": func(r *rowContext) string {
			ext := r.ext + ":" + r.field(0)
			if _, ok := r.b.fs.mqttDevice(ext); ok {
				return ""
			}
			name, childType := r.field(1), r.field(2)
			if name == "" {
				name = "MQTT Device " + r.field(0)
			}
			if childType == "" {
				childType = childTypeDefault
			}
			if _, err := r.b.createChild(r.mo, ext, name, childType); err != nil {
				return fmt.Sprintf("50,%s,%s", r.id, err)
			}
			return ""
		},
		"102": func(r *rowContext) string {
			ext := r.ext + ":" + r.field(0)
			status := map[string]any{"type": "c8y_Service", "serviceType": r.field(1), "name": r.field(2), "status": r.field(3)}
			if id, ok := r.b.fs.mqttDevice(ext); ok {
				return r.send(http.MethodPut, collectionOfMOs+"/"+id, status)
			}
			doc, err := r.b.rest(http.MethodPost, collectionOfMOs+"/"+r.mo+"/childAdditions", status, r.mode)
			if err != nil {
				return fmt.Sprintf("50,%s,%s", r.id, err)
			}
			r.b.fs.storeExternalID(doc.Get("id").String(), serialType, ext)
			return ""
		},
		"104": func(r *rowContext) string { return r.update(map[string]any{"status": r.field(0)}) },
		"105": func(r *rowContext) string {
			row := []string{"106"}
			for _, child := range r.b.children(r.ext) {
				row = append(row, child.name)
			}
			r.reply("s/ds", strings.Join(row, ","))
			return ""
		},
		"107": func(r *rowContext) string { return r.update(removed(r.f)) },
		"110": property("c8y_Hardware", "serialNumber", "model", "revision"),
		"111": property("c8y_Mobile", "imei", "iccid", "imsi", "mcc", "mnc", "lac", "cellId"),
		"112": func(r *rowContext) string {
			return r.update(map[string]any{"c8y_Position": map[string]any{"lat": r.number(0), "lng": r.number(1), "alt": r.number(2), "accuracy": r.number(3)}})
		},
		"113": property("c8y_Configuration", "config"),
		"114": listProperty("c8y_SupportedOperations"),
		"115": property("c8y_Firmware", "name", "version", "url"),
		"116": func(r *rowContext) string {
			return r.update(map[string]any{"c8y_SoftwareList": r.groups(0, "name", "version", "url")})
		},
		"117": func(r *rowContext) string {
			if doc, ok := r.b.fs.ManagedObjects.Get(r.mo); ok && gjson.GetBytes(doc, "c8y_RequiredAvailability").Exists() {
				return ""
			}
			return r.update(map[string]any{"c8y_RequiredAvailability": map[string]any{"responseInterval": r.number(0)}})
		},
		"118": listProperty("c8y_SupportedLogs"),
		"119": listProperty("c8y_SupportedConfigurations"),
		"120": func(r *rowContext) string {
			config := map[string]any{"url": r.field(1), "name": r.field(2), "time": r.time(3)}
			return r.update(map[string]any{"c8y_Configuration_" + r.field(0): config})
		},
		"121": property("c8y_Profile", "profileExecuted", "profileId"),
		"122": property("c8y_Agent", "name", "version", "url", "maintainer"),
		"123": func(r *rowContext) string { r.reply("s/ds", "124,"+r.mo); return "" },
		"125": func(*rowContext) string { return "" },
		"140": func(r *rowContext) string {
			return r.update(map[string]any{"c8y_SoftwareList": r.groups(0, "name", "version", "softwareType", "url")})
		},
		"141": func(r *rowContext) string {
			return r.software(r.groups(0, "name", "version", "softwareType", "url"), nil)
		},
		"142": func(r *rowContext) string { return r.software(nil, r.groups(0, "name", "version")) },
		"143": listProperty("c8y_SupportedSoftwareTypes"),
		"150": listProperty("c8y_SupportedRemoteAccess"),
		"200": func(r *rowContext) string {
			return r.measurement(r.field(0), r.time(4), map[string]any{r.field(0): map[string]any{r.field(1): series(r.number(2), r.field(3))}})
		},
		"201": func(r *rowContext) string {
			fragments := map[string]any{}
			for i := 2; i < len(r.f); i += 4 {
				value, err := strconv.ParseFloat(r.field(i+2), 64)
				if r.field(i) == "" || r.field(i+1) == "" || err != nil {
					return fmt.Sprintf("41,%s,value is not a number", r.id)
				}
				fragment, ok := fragments[r.field(i)].(map[string]any)
				if !ok {
					fragment = map[string]any{}
					fragments[r.field(i)] = fragment
				}
				fragment[r.field(i+1)] = series(value, r.field(i+3))
			}
			return r.measurement(r.field(0), r.time(1), fragments)
		},
		"210": func(r *rowContext) string {
			signal := map[string]any{}
			if r.field(0) != "" {
				signal["rssi"] = series(r.number(0), "dBm")
			}
			if r.field(1) != "" {
				signal["ber"] = series(r.number(1), "%")
			}
			return r.measurement("c8y_SignalStrength", r.time(2), map[string]any{"c8y_SignalStrength": signal})
		},
		"211": singleSeries("c8y_TemperatureMeasurement", "T", "C"),
		"212": singleSeries("c8y_Battery", "level", "%"),
		"301": alarm("CRITICAL"),
		"302": alarm("MAJOR"),
		"303": alarm("MINOR"),
		"304": alarm("WARNING"),
		"305": func(r *rowContext) string {
			if !slices.Contains([]string{"CRITICAL", "MAJOR", "MINOR", "WARNING"}, r.field(1)) {
				r.ignored("bad severity " + r.field(1))
				return ""
			}
			return r.openAlarms(map[string]any{"severity": r.field(1)})
		},
		"306": func(r *rowContext) string { return r.openAlarms(map[string]any{"status": "CLEARED"}) },
		"307": func(r *rowContext) string { return r.openAlarms(removed(r.f[1:])) },
		"400": func(r *rowContext) string { return event(r.field(0), nil, r, r.field(1), r.time(2)) },
		"401": locationEvent(false),
		"402": locationEvent(true),
		"407": func(r *rowContext) string {
			for _, e := range r.b.fs.Events.List() {
				doc := gjson.ParseBytes(e)
				if doc.Get("source.id").String() == r.mo && doc.Get("type").String() == r.field(0) {
					if problem := r.send(http.MethodPut, "/event/events/"+doc.Get("id").String(), removed(r.f[1:])); problem != "" {
						return problem
					}
				}
			}
			return ""
		},
		"500": func(r *rowContext) string {
			var rows []string
			for _, op := range r.b.operations(r.c.device) {
				if op.doc.Get("status").String() != "PENDING" {
					continue
				}
				if row, ok := operationRow(op.doc, op.device); ok {
					rows = append(rows, row)
				}
			}
			if len(rows) > 0 {
				r.reply("s/ds", strings.Join(rows, "\n"))
			}
			return ""
		},
		"501": func(r *rowContext) string {
			return r.byFragment("PENDING", map[string]any{"status": "EXECUTING"})
		},
		"502": func(r *rowContext) string {
			return r.byFragment("EXECUTING", map[string]any{"status": "FAILED", "failureReason": r.field(1)})
		},
		"503": func(r *rowContext) string {
			return r.byFragment("EXECUTING", map[string]any{"status": "SUCCESSFUL"})
		},
		"504": func(r *rowContext) string { return r.byID(map[string]any{"status": "EXECUTING"}) },
		"505": func(r *rowContext) string {
			return r.byID(map[string]any{"status": "FAILED", "failureReason": r.field(1)})
		},
		"506": func(r *rowContext) string { return r.byID(map[string]any{"status": "SUCCESSFUL"}) },
		"507": func(r *rowContext) string {
			for _, op := range r.b.operations(r.ext) {
				if op.device != r.ext || op.doc.Get("status").String() != "EXECUTING" || (r.field(0) != "" && !op.doc.Get(r.field(0)).Exists()) {
					continue
				}
				change := map[string]any{"status": "FAILED", "failureReason": r.field(1)}
				if problem := r.send(http.MethodPut, "/devicecontrol/operations/"+op.doc.Get("id").String(), change); problem != "" {
					return problem
				}
			}
			return ""
		},
		"600": func(r *rowContext) string {
			version := ""
			if doc, ok := r.b.fs.SystemOptions.Get("system/version"); ok {
				version = getJSONString(doc, "value")
			}
			r.reply("s/ds", "601,"+version)
			return ""
		},
		"602": func(r *rowContext) string {
			row := []string{"603"}
			for _, t := range smartrest.Templates() {
				if _, ok := smartrestHandlers[t.ID]; ok || t.ID == "100" || (t.Direction == smartrest.Downstream && t.ID >= "500" && t.ID != "601") {
					row = append(row, t.ID)
				}
			}
			r.reply("s/ds", strings.Join(row, ","))
			return ""
		},
	}
}

// software appends to and removes from the software list of the device.
func (r *rowContext) software(add, remove []any) string {
	list := []any{}
	doc, _ := r.b.fs.ManagedObjects.Get(r.mo)
	same := func(a, b gjson.Result) bool {
		return a.Get("name").String() == b.Get("name").String() && a.Get("version").String() == b.Get("version").String()
	}
	for _, entry := range gjson.GetBytes(doc, "c8y_SoftwareList").Array() {
		keep := !slices.ContainsFunc(append(append([]any{}, add...), remove...), func(other any) bool {
			return same(entry, gjson.ParseBytes(marshalJSON(other)))
		})
		if keep {
			list = append(list, json.RawMessage(entry.Raw))
		}
	}
	return r.update(map[string]any{"c8y_SoftwareList": append(list, add...)})
}

// byFragment changes the oldest operation of the device with the fragment of
// the row and the status.
func (r *rowContext) byFragment(status string, change map[string]any) string {
	for _, op := range r.b.operations(r.ext) {
		if op.device != r.ext || op.doc.Get("status").String() != status || !op.doc.Get(gjson.Escape(r.field(0))).Exists() {
			continue
		}
		return r.finish(op.doc, change)
	}
	r.ignored("no " + status + " operation " + r.field(0))
	return ""
}

func (r *rowContext) byID(change map[string]any) string {
	doc, ok := r.b.fs.Operations.Get(r.field(0))
	if !ok {
		return fmt.Sprintf(unknownOperation, r.id)
	}
	return r.finish(gjson.ParseBytes(doc), change)
}

// finish updates an operation; the first parameter of a successful command is
// its result.
func (r *rowContext) finish(op gjson.Result, change map[string]any) string {
	successful := change["status"] == "SUCCESSFUL"
	if command := op.Get("c8y_Command"); successful && command.Exists() && len(r.f) > 1 {
		m, _ := command.Value().(map[string]any)
		if m == nil {
			m = map[string]any{}
		}
		m["result"] = r.f[1]
		change["c8y_Command"] = m
	}
	return r.send(http.MethodPut, "/devicecontrol/operations/"+op.Get("id").String(), change)
}

type mqttChild struct{ name, id string }

// children returns the direct children of a device which have an external ID
// below it.
func (b *MQTTBroker) children(ext string) []mqttChild {
	var out []mqttChild
	for _, doc := range b.fs.ExternalIDs.List() {
		name, ok := strings.CutPrefix(getJSONString(doc, "externalId"), ext+":")
		if ok && getJSONString(doc, "type") == serialType && !strings.Contains(name, ":") {
			out = append(out, mqttChild{name: name, id: getJSONPath(doc, "managedObject.id")})
		}
	}
	return out
}

type mqttOperation struct {
	doc    gjson.Result
	device string // external ID
}

// operations returns the operations of a device and its children, oldest first.
func (b *MQTTBroker) operations(root string) []mqttOperation {
	devices := map[string]string{} // managed object -> external ID
	for _, doc := range b.fs.ExternalIDs.List() {
		ext := getJSONString(doc, "externalId")
		if getJSONString(doc, "type") == serialType && (ext == root || strings.HasPrefix(ext, root+":")) {
			devices[getJSONPath(doc, "managedObject.id")] = ext
		}
	}
	var out []mqttOperation
	for _, raw := range b.fs.Operations.List() {
		doc := gjson.ParseBytes(raw)
		if device, ok := devices[doc.Get("deviceId").String()]; ok {
			out = append(out, mqttOperation{doc: doc, device: device})
		}
	}
	return out
}

// sendOperation sends a pending operation once.
func (b *MQTTBroker) sendOperation(c *mqttClient, op mqttOperation) {
	row, ok := operationRow(op.doc, op.device)
	if !ok {
		slog.Info("fake MQTT: ignored like the platform", "reason", "no template for the operation", "id", op.doc.Get("id").String())
		return
	}
	id := op.doc.Get("id").String()
	b.mu.Lock()
	sent := b.delivered[id]
	b.delivered[id] = true
	b.mu.Unlock()
	if !sent && !c.deliver("s/ds", row) {
		b.mu.Lock()
		delete(b.delivered, id)
		b.mu.Unlock()
	}
}

func (b *MQTTBroker) sendPending(c *mqttClient) {
	for _, op := range b.operations(c.device) {
		if op.doc.Get("status").String() == "PENDING" {
			b.sendOperation(c, op)
		}
	}
}

// operationCreated sends a new operation to the newest connection of its
// device which subscribes s/ds.
func (b *MQTTBroker) operationCreated(raw json.RawMessage) {
	b.mu.Lock()
	clients := slices.Clone(b.clients)
	b.mu.Unlock()
	id := gjson.GetBytes(raw, "id").String()
	for _, c := range slices.Backward(clients) {
		if _, ok := c.subscribedQoS("s/ds"); !ok {
			continue
		}
		for _, op := range b.operations(c.device) {
			if op.doc.Get("id").String() == id {
				b.sendOperation(c, op)
				return
			}
		}
	}
}

// setDisconnected is the connection status after the last Core MQTT connection
// of a device ended. The platform does this after about a minute.
func (b *MQTTBroker) setDisconnected(ext string) {
	id, ok := b.fs.mqttDevice(ext)
	if !ok {
		return
	}
	if doc, _ := b.fs.ManagedObjects.Get(id); gjson.GetBytes(doc, "c8y_Connection.status").String() == "CONNECTED" {
		b.rest200(http.MethodPut, collectionOfMOs+"/"+id, map[string]any{"c8y_Connection": map[string]any{"status": "DISCONNECTED"}}, "")
	}
}

// operationRow is the row of an operation on s/ds. The platform does not send
// an operation without a template.
func operationRow(op gjson.Result, device string) (string, bool) {
	record := func(id string, values ...any) (string, bool) {
		return smartrest.Row(id, append([]any{device}, values...)...).String(), true
	}
	entries := func(list []gjson.Result, names ...string) []any {
		var out []any
		for _, e := range list {
			for _, name := range names {
				out = append(out, e.Get(name).String())
			}
		}
		return out
	}
	s := func(path string) string { return op.Get(path).String() }
	switch {
	case op.Get("c8y_Restart").Exists():
		return record("510")
	case op.Get("c8y_Command").Exists():
		return record("511", s("c8y_Command.text"))
	case op.Get("c8y_Configuration").Exists():
		return record("513", s("c8y_Configuration.config"))
	case op.Get("c8y_Firmware").Exists():
		values := []any{s("c8y_Firmware.name"), s("c8y_Firmware.version"), s("c8y_Firmware.url")}
		if dependency := s("c8y_Firmware.patchDependency"); dependency != "" {
			return record("525", append(values, dependency)...)
		}
		if dependency := s("c8y_Firmware.dependency"); dependency != "" {
			return record("525", append(values, dependency)...)
		}
		return record("515", values...)
	case op.Get("c8y_SoftwareList").Exists():
		return record("516", entries(op.Get("c8y_SoftwareList").Array(), "name", "version", "url")...)
	case op.Get("c8y_MeasurementRequestOperation").Exists():
		return record("517", s("c8y_MeasurementRequestOperation.requestName"))
	case op.Get("c8y_Relay").Exists():
		return record("518", s("c8y_Relay.relayState"))
	case op.Get("c8y_RelayArray").Exists():
		var states []any
		for _, state := range op.Get("c8y_RelayArray").Array() {
			states = append(states, state.String())
		}
		return record("519", states...)
	case op.Get("c8y_UploadConfigFile").Exists():
		if kind := s("c8y_UploadConfigFile.type"); kind != "" {
			return record("526", kind)
		}
		return record("520")
	case op.Get("c8y_DownloadConfigFile").Exists():
		if kind := s("c8y_DownloadConfigFile.type"); kind != "" {
			return record("524", s("c8y_DownloadConfigFile.url"), kind)
		}
		return record("521", s("c8y_DownloadConfigFile.url"))
	case op.Get("c8y_LogfileRequest").Exists():
		l := "c8y_LogfileRequest."
		return record("522", s(l+"logFile"), s(l+"dateFrom"), s(l+"dateTo"), s(l+"searchText"), s(l+"maximumLines"))
	case op.Get("c8y_CommunicationMode").Exists():
		return record("523", s("c8y_CommunicationMode.mode"))
	case op.Get("c8y_SoftwareUpdate").Exists():
		list := op.Get("c8y_SoftwareUpdate").Array()
		if slices.ContainsFunc(list, func(e gjson.Result) bool { return e.Get("softwareType").String() != "" }) {
			return record("529", entries(list, "name", "version", "softwareType", "url", "action")...)
		}
		return record("528", entries(list, "name", "version", "url", "action")...)
	case op.Get("c8y_RemoteAccessConnect").Exists():
		r := "c8y_RemoteAccessConnect."
		return record("530", s(r+"hostname"), s(r+"port"), s(r+"connectionKey"))
	case op.Get("c8y_DeviceProfile").Exists():
		return record("527", s("profileName"))
	}
	return "", false
}
