package fakeserver

import (
	"encoding/json"
	"net/http"
)

// FilterSourceItems is FilterItems for the alarm and event collections: when
// source is set and withSourceAssets=true, the items of the child assets of the
// source match too, and with withSourceDevices=true the items of its child
// devices, through all levels of the hierarchy. Without source the two flags are
// ignored, as the platform documents.
func (fs *FakeServer) FilterSourceItems(r *http.Request, items []json.RawMessage) []json.RawMessage {
	q := r.URL.Query()
	source := q.Get("source")
	assets := q.Get("withSourceAssets") == "true"
	devices := q.Get("withSourceDevices") == "true"
	if source == "" || (!assets && !devices) {
		return FilterItems(r, items)
	}

	var relations []map[string][]string
	if assets {
		relations = append(relations, fs.ChildAssets)
	}
	if devices {
		relations = append(relations, fs.ChildDevices)
	}
	sources := fs.descendants(source, relations)

	// Filter by the source set first, then by the other parameters.
	inSet := make([]json.RawMessage, 0, len(items))
	for _, item := range items {
		if sources[getJSONPath(item, "source.id")] {
			inSet = append(inSet, item)
		}
	}
	return FilterItems(withoutQueryParam(r, "source"), inSet)
}

// descendants returns the id and the ids of all objects below it in the given
// relations (for example the child assets), through all levels.
func (fs *FakeServer) descendants(id string, relations []map[string][]string) map[string]bool {
	fs.ManagedObjects.mu.RLock()
	defer fs.ManagedObjects.mu.RUnlock()
	members := map[string]bool{id: true}
	queue := []string{id}
	for len(queue) > 0 {
		parent := queue[0]
		queue = queue[1:]
		for _, rel := range relations {
			for _, child := range rel[parent] {
				if !members[child] {
					members[child] = true
					queue = append(queue, child)
				}
			}
		}
	}
	return members
}

// withoutQueryParam returns a shallow copy of r without the query parameter.
func withoutQueryParam(r *http.Request, name string) *http.Request {
	r2 := r.Clone(r.Context())
	u := *r.URL
	q := u.Query()
	q.Del(name)
	u.RawQuery = q.Encode()
	r2.URL = &u
	return r2
}
