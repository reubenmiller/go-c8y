package fakeserver

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
)

// handleMeasurements routes /measurement/measurements requests.
func (fs *FakeServer) handleMeasurements(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Path

	// /measurement/measurements/series
	if strings.HasSuffix(path, "/series") || strings.Contains(path, "/series?") {
		fs.handleMeasurementSeries(w, r)
		return
	}

	if writeUnroutedSubPath(w, path, "/measurement/measurements", "measurement") {
		return
	}
	// /measurement/measurements/{id}
	id := extractID(path, "/measurement/measurements")
	if id != "" {
		switch r.Method {
		case http.MethodGet:
			doc, ok := fs.Measurements.Get(id)
			if !ok {
				writeNotFound(w, "measurement", id)
				return
			}
			writeJSON(w, http.StatusOK, doc)

		case http.MethodDelete:
			if !fs.Measurements.Delete(id) {
				writeNotFound(w, "measurement", id)
				return
			}
			writeNoContent(w)

		default:
			writeError(w, http.StatusMethodNotAllowed, "general/methodNotAllowed", "Method not allowed")
		}
		return
	}

	// /measurement/measurements (collection)
	switch r.Method {
	case http.MethodGet:
		items := OrderTimeItems(r, FilterItems(r, fs.Measurements.List()), OrderMeasurement)
		page := Paginate(r, items)
		writeJSON(w, http.StatusOK, BuildCollectionResponse(r, fs.URL(), "measurements", page))

	case http.MethodPost:
		body, err := readBody(r)
		if err != nil {
			writeError(w, http.StatusBadRequest, "general/badRequest", err.Error())
			return
		}
		var collection struct {
			Measurements []json.RawMessage `json:"measurements"`
		}
		if json.Unmarshal(body, &collection) == nil && collection.Measurements != nil {
			// A measurement collection (bulk create): the platform checks every
			// item first and writes nothing when one is invalid.
			if index, problem := invalidMeasurement(collection.Measurements); index >= 0 {
				writeJSON(w, http.StatusUnprocessableEntity, marshalJSON(map[string]any{
					"error":       "undefined/validationError",
					"message":     problem,
					"info":        "https://cumulocity.com/api/",
					"bulkRequest": map[string]any{"failedIndex": index},
				}))
				return
			}
			// Each measurement is created, and the created measurements are returned
			created := make([]json.RawMessage, 0, len(collection.Measurements))
			for _, item := range collection.Measurements {
				_, doc := fs.Measurements.Create(enrichSource(item, fs.URL()), fs.URL()+"/measurement/measurements")
				created = append(created, doc)
			}
			resp, _ := json.Marshal(map[string]any{"measurements": created})
			writeJSON(w, http.StatusCreated, resp)
			return
		}
		body = enrichSource(body, fs.URL())
		_, doc := fs.Measurements.Create(body, fs.URL()+"/measurement/measurements")
		writeJSON(w, http.StatusCreated, doc)

	case http.MethodDelete:
		// Bulk delete measurements by filter
		items := FilterItems(r, fs.Measurements.List())
		for _, item := range items {
			id := getJSONString(item, "id")
			if id != "" {
				fs.Measurements.Delete(id)
			}
		}
		writeNoContent(w)

	default:
		writeError(w, http.StatusMethodNotAllowed, "general/methodNotAllowed", "Method not allowed")
	}
}

// invalidMeasurement returns the position of the first item of a measurement
// collection that lacks source.id, type or time, and what is missing. The
// position is -1 when every item is valid.
func invalidMeasurement(items []json.RawMessage) (int, string) {
	for i, item := range items {
		var m map[string]json.RawMessage
		if err := json.Unmarshal(item, &m); err != nil {
			return i, "Measurement " + strconv.Itoa(i) + " is not a JSON object"
		}
		switch {
		case getJSONString(getJSONRaw(item, "source"), "id") == "":
			return i, "Measurement " + strconv.Itoa(i) + ": source.id must not be empty"
		case getJSONString(item, "type") == "":
			return i, "Measurement " + strconv.Itoa(i) + ": type must not be empty"
		case getJSONString(item, "time") == "":
			return i, "Measurement " + strconv.Itoa(i) + ": time must not be empty"
		}
	}
	return -1, ""
}
