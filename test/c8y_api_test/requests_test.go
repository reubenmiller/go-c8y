package api_test

import (
	"context"
	"errors"
	"testing"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/events"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/inventory/managedobjects"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/model"
	"github.com/reubenmiller/go-c8y/v2/test/c8y_api_test/testcore"
	"github.com/stretchr/testify/assert"
)

func Test_ErrorHandlingGet(t *testing.T) {
	client := testcore.CreateTestClient(t)
	client.SetDebug(true)
	mo := client.ManagedObjects.Get(context.Background(), "0", managedobjects.GetOptions{})
	assert.Error(t, mo.Err)
	assert.Equal(t, 0, mo.Data.Length())
}

func Test_ErrorHandlingCreateEvent(t *testing.T) {
	client := testcore.CreateTestClient(t)
	client.SetDebug(true)

	evt := client.Events.Create(context.Background(), events.CreateOptions{Body: map[string]any{
		"source": model.NewSource("0"),
	}})
	err := evt.Err
	assert.Error(t, err)
	assert.Equal(t, 0, evt.Data.Length())

	assert.True(t, api.ErrHasStatus(err, 422))
	assert.True(t, errors.Is(err, api.Error{Code: 422}))
	assert.True(t, errors.Is(err, api.ErrUnprocessableEntity))
	var sdkError *api.Error
	assert.True(t, errors.As(err, &sdkError))
	assert.NotEmpty(t, sdkError.MessageRaw)

}

func Test_SimpleDefaultRequest(t *testing.T) {
	client := testcore.CreateTestClient(t)
	client.SetDebug(true)

	body := map[string]any{
		"name": "custom",
	}

	mo := client.ManagedObjects.Create(context.Background(), managedobjects.CreateOptions{Body: body})
	assert.NoError(t, mo.Err)
	assert.Greater(t, mo.Data.Length(), 0)

	assert.NotEmpty(t, mo.Data.ID())
	assert.Equal(t, mo.Data.Name(), "custom")
}

// func Test_CreateRequestWithCustomHeaders(t *testing.T) {
// 	client := testcore.CreateTestClient(t)
// 	client.SetDebug(true)

// 	body := map[string]any{
// 		"name": "custom",
// 	}

// 	out := map[string]any{}
// 	resp, err := client.ManagedObjects.CreateB(body).
// 		SetProcessingMode("QUIESCENT").
// 		SetContext(context.Background()).
// 		SetResult(&out).
// 		Send()

// 	assert.NoError(t, err)
// 	assert.NotNil(t, resp)
// 	assert.Contains(t, out, "id")
// 	assert.Equal(t, out["name"].(string), "custom")
// }

// func Test_CreateRequestDecodeHelper(t *testing.T) {
// 	client := testcore.CreateTestClient(t)
// 	client.SetDebug(true)

// 	body := map[string]any{
// 		"name": "custom",
// 	}

// 	resp, err := client.ManagedObjects.CreateB(body).
// 		SetContext(context.Background()).
// 		Send()

// 	assert.NoError(t, err)
// 	assert.NotNil(t, resp)

// 	out := make(map[string]any)
// 	err = json.Unmarshal([]byte(resp.String()), &out)

// 	// err = api.UnmarshalJSON(resp, &out)
// 	assert.NoError(t, err)
// 	assert.Contains(t, out, "id")
// 	assert.Equal(t, out["name"].(string), "custom")
// }
