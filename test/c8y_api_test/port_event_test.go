package api_test

import (
	"context"
	"net/http"
	"path/filepath"
	"testing"
	"time"

	"github.com/reubenmiller/go-c8y/v2/internal/pkg/testingutils"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/events"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/events/eventbinaries"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/model"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/pagination"
	"github.com/reubenmiller/go-c8y/v2/test/c8y_api_test/testcore"
	"github.com/stretchr/testify/assert"
)

func TestPortEventService_CreateEvent(t *testing.T) {
	ctx := context.Background()
	client := testcore.CreateTestClient(t)

	deviceResult := testcore.CreateDevice(t, client)
	device := deviceResult.Data
	assert.NoError(t, deviceResult.Err)

	// Create event
	event := map[string]any{
		"type": "testEvent",
		"text": "Test Event",
		"time": time.Now(),
		"source": map[string]any{
			"id": device.ID(),
		},
	}

	result := client.Events.Create(ctx, events.CreateOptions{Body: event})
	assert.NoError(t, result.Err)
	assert.NotEmpty(t, result.Data.ID())
	assert.Equal(t, "testEvent", result.Data.Type())

	// Retrieve event
	result2 := client.Events.Get(ctx, result.Data.ID(), events.GetOptions{})
	assert.NoError(t, result2.Err)
	assert.Equal(t, result.Data.ID(), result2.Data.ID())
	assert.Equal(t, "testEvent", result2.Data.Type())
}

func TestPortEventService_GetEvents(t *testing.T) {
	ctx := context.Background()
	client := testcore.CreateTestClient(t)

	deviceResult := testcore.CreateDevice(t, client)
	device := deviceResult.Data
	assert.NoError(t, deviceResult.Err)

	// Create test events
	for i := 0; i < 3; i++ {
		testcore.CreateEvent(t, client, &device)
	}

	// List events
	result := client.Events.List(ctx, events.ListOptions{
		Source: device.ID(),
	})
	eventList, err := result.Collect()
	assert.NoError(t, err)
	assert.GreaterOrEqual(t, len(eventList), 3, "Should have at least 3 events")

	// Verify pagination
	result2 := client.Events.List(ctx, events.ListOptions{
		Source: device.ID(),
		PaginationOptions: pagination.PaginationOptions{
			PageSize: 2,
		},
	})
	page1, err := result2.Collect()
	assert.NoError(t, err)
	assert.Equal(t, 2, len(page1), "First page should have exactly 2 events")
}

func TestPortEventService_Update(t *testing.T) {
	ctx := context.Background()
	client := testcore.CreateTestClient(t)

	deviceResult := testcore.CreateDevice(t, client)
	device := deviceResult.Data
	assert.NoError(t, deviceResult.Err)

	// Create event
	eventResult := testcore.CreateEvent(t, client, &device)
	event1 := eventResult.Data
	assert.NoError(t, eventResult.Err)

	// Update event
	updateBody := map[string]any{
		"text": "My new text label",
	}

	result2 := client.Events.Update(ctx, event1.ID(), events.UpdateOptions{Body: updateBody})
	assert.NoError(t, result2.Err)
	assert.Equal(t, "My new text label", result2.Data.Get("text").String())
}

func TestPortEventService_Delete(t *testing.T) {
	ctx := context.Background()
	client := testcore.CreateTestClient(t)

	deviceResult := testcore.CreateDevice(t, client)
	device := deviceResult.Data
	assert.NoError(t, deviceResult.Err)

	// Create event
	eventResult := testcore.CreateEvent(t, client, &device)
	event1 := eventResult.Data
	assert.NoError(t, eventResult.Err)
	assert.NotEmpty(t, event1.ID())

	// Delete event
	deleteResult := client.Events.Delete(ctx, event1.ID(), events.DeleteOptions{})
	assert.NoError(t, deleteResult.Err)

	// Verify event is deleted
	getResult := client.Events.Get(ctx, event1.ID(), events.GetOptions{})
	assert.Error(t, getResult.Err, "Should throw an error when getting deleted event")
	assert.Equal(t, http.StatusNotFound, getResult.HTTPStatus)
}

func TestPortEventService_DeleteEvents(t *testing.T) {
	ctx := context.Background()
	client := testcore.CreateTestClient(t)

	deviceResult := testcore.CreateDevice(t, client)
	device := deviceResult.Data
	assert.NoError(t, deviceResult.Err)

	eventType1 := "testEvent1"
	eventType2 := "testEvent2"

	// Create test events
	createEvent := func(eventType string) {
		event := map[string]any{
			"type": eventType,
			"text": "Test Event",
			"time": time.Now(),
			"source": map[string]any{
				"id": device.ID(),
			},
		}
		result := client.Events.Create(ctx, events.CreateOptions{Body: event})
		assert.NoError(t, result.Err)
	}

	createEvent(eventType1)
	createEvent(eventType1)
	createEvent(eventType1)
	createEvent(eventType2)

	// Verify 4 events exist
	result := client.Events.List(ctx, events.ListOptions{
		Source: device.ID(),
	})
	allEvents, err := result.Collect()
	assert.NoError(t, err)
	assert.Equal(t, 4, len(allEvents))

	// Delete events of type1
	deleteResult := client.Events.DeleteList(ctx, events.DeleteListOptions{
		Type:   eventType1,
		Source: device.ID(),
	})
	assert.NoError(t, deleteResult.Err)

	// Verify only type2 event remains after deletion
	assert.Eventually(t, func() bool {
		result2 := client.Events.List(ctx, events.ListOptions{
			Source: device.ID(),
		})
		evts, err := result2.Collect()
		return err == nil && len(evts) == 1 && evts[0].Type() == eventType2
	}, 5*time.Second, 200*time.Millisecond, "Expected exactly 1 event of type %q to remain after deleting %q events", eventType2, eventType1)
}

func TestPortEventService_CreateBinary(t *testing.T) {
	ctx := context.Background()
	client := testcore.CreateTestClient(t)

	device := testcore.CreateDevice(t, client).Data

	// Create event
	value1 := map[string]any{
		"time":   time.Now(),
		"type":   "testEvent",
		"text":   "Test Event",
		"source": model.NewSource(device.ID()),
	}

	event1 := client.Events.Create(ctx, events.CreateOptions{Body: value1})
	assert.NoError(t, event1.Err)
	assert.Equal(t, http.StatusCreated, event1.HTTPStatus)
	assert.NotEmpty(t, event1.Data.ID(), "ID should not be empty")

	//
	// Upload file to event
	testfile1 := testcore.NewDummyFile(t, "testFile1.txt", "test contents 1")

	binaryResult := client.Events.Binaries.Create(
		ctx,
		event1.Data.ID(),
		eventbinaries.CreateOptions{
			FilePath: testfile1,
		},
	)
	assert.NoError(t, binaryResult.Err)
	assert.Equal(t, http.StatusCreated, binaryResult.HTTPStatus)
	assert.NotEmpty(t, binaryResult.Data.Self(), "Self link should be set")

	//
	// Download file
	downloadResult := client.Events.Binaries.Download(ctx, event1.Data.ID(), eventbinaries.DownloadOptions{})
	assert.NoError(t, downloadResult.Err)
	assert.Equal(t, http.StatusOK, downloadResult.HTTPStatus)

	// Save downloaded content to temp file for comparison
	downloadedFile := filepath.Join(t.TempDir(), "testFile1_downloaded.txt")
	testingutils.SaveBinaryToFile(t, downloadResult.Data.Reader(), downloadedFile)
	testingutils.FileEquals(t, testfile1, downloadedFile)

	//
	// Remove file
	deleteResult := client.Events.Binaries.Delete(ctx, event1.Data.ID(), eventbinaries.DeleteOptions{})
	assert.NoError(t, deleteResult.Err)
	assert.Equal(t, http.StatusNoContent, deleteResult.HTTPStatus)

	//
	// Check if binary has been deleted
	getAfterDelete := client.Events.Binaries.Download(ctx, event1.Data.ID(), eventbinaries.DownloadOptions{})
	assert.Error(t, getAfterDelete.Err, "An error should be thrown if the binary does not exist")
	assert.Equal(t, http.StatusNotFound, getAfterDelete.HTTPStatus)
}
