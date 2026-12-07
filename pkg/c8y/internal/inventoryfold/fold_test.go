package inventoryfold

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestFold(t *testing.T) {
	assert.Equal(t, "$filter=(a)", Fold("$filter=(a)", Filters{}))
	assert.Equal(t, "$filter=(type eq 't') and has(f) and (owner eq 'o')", Fold("", Filters{Type: "t", FragmentType: "f", Owner: "o"}))
	assert.Equal(t, "$filter=((a)) and (type eq 't') $orderby=name", Fold("$filter=(a) $orderby=name", Filters{Type: "t"}))
}

func TestReject(t *testing.T) {
	assert.NoError(t, Reject("Query", Unsupported{Field: "IDs"}))
	err := Reject("Query", Unsupported{Field: "IDs", Set: true}, Unsupported{Field: "ChildDeviceID", Set: true})
	assert.EqualError(t, err, "IDs and ChildDeviceID cannot be combined with Query: the platform ignores it when a query is sent")
}
