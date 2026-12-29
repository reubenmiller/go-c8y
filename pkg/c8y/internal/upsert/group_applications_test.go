package upsert_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/usergroups"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
)

// The platform removes the applications of a group which an update does not send.
func TestUserGroupUpsertApplications(t *testing.T) {
	const object = `{"id":5,"name":"ops","description":"a","applications":[
		{"id":"5","name":"devicemanagement","type":"HOSTED","manifest":{"a":1}},
		{"id":"41","name":"svc","type":"MICROSERVICE"}]}`
	reference := func(id any, kind string) any { return map[string]any{"id": id, "type": kind} }

	for name, test := range map[string]struct {
		body map[string]any
		sent []string
	}{
		"kept when they are not given": {
			map[string]any{"description": "b"},
			[]string{`PUT /user/t1/groups/5 {"applications":[{"id":"5","type":"HOSTED"},{"id":"41","type":"MICROSERVICE"}],"description":"b","name":"ops"}`},
		},
		"the same ones in another order": {
			map[string]any{"applications": []any{reference(41, "MICROSERVICE"), reference("5", "HOSTED"), reference("5", "HOSTED")}}, nil,
		},
		"others": {
			map[string]any{"applications": []any{reference("5", "HOSTED")}},
			[]string{`PUT /user/t1/groups/5 {"applications":[{"id":"5","type":"HOSTED"}],"name":"ops"}`},
		},
		"none": {
			map[string]any{"applications": []any{}},
			[]string{`PUT /user/t1/groups/5 {"applications":[],"name":"ops"}`},
		},
		"without an id": {
			map[string]any{"applications": []any{map[string]any{"name": "svc"}}},
			[]string{`PUT /user/t1/groups/5 {"applications":[{"name":"svc"}],"name":"ops"}`},
		},
	} {
		t.Run(name, func(t *testing.T) {
			p := &platform{found: []string{object}}
			res := newClient(t, p).UserGroups.Upsert(t.Context(), usergroups.ByName("ops"), usergroups.UpsertOptions{Body: test.body})
			require.NoError(t, res.Err)
			assert.Equal(t, test.sent, p.sent)
			if test.sent == nil {
				assert.Equal(t, op.StatusSkipped, res.Status)
				assert.Equal(t, "devicemanagement", res.Data.Get("applications.0.name").String(), "the group is returned as it is")
			}
		})
	}
}
