package api_test

import (
	"context"
	"math"
	"net/http"
	"sync/atomic"
	"testing"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/measurements"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/model"
	"github.com/reubenmiller/go-c8y/v2/test/c8y_api_test/testcore"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A measurement fragment holding NaN fails before a request is sent, and the
// failure is not retryable.
func Test_Measurements_Create_NaNFailsBeforeTheRequest(t *testing.T) {
	client := testcore.CreateTestClient(t)
	var sent atomic.Int64
	client.Use(func(next http.RoundTripper) http.RoundTripper {
		return api.RoundTripperFunc(func(r *http.Request) (*http.Response, error) {
			sent.Add(1)
			return next.RoundTrip(r)
		})
	})

	result := client.Measurements.Create(context.Background(), measurements.CreateOptions{
		Source:    "12345",
		Type:      "c8y_Test",
		Fragments: []model.Fragment{model.MeasurementValue("c8y_Temperature", "T", math.NaN(), "C")},
	})
	require.Error(t, result.Err)
	assert.False(t, result.Retryable)
	assert.EqualValues(t, 0, sent.Load(), "no request was sent")
}

// A series builder fragment is accepted by Create.
func Test_Measurements_Create_FragmentBuilderDryRun(t *testing.T) {
	client := testcore.CreateTestClient(t)
	ctx := api.WithDryRun(context.Background(), true)

	result := client.Measurements.Create(ctx, measurements.CreateOptions{
		Source:    "12345",
		Type:      "c8y_Test",
		Fragments: []model.Fragment{model.Series("c8y_Power").Value("L1", 1.5, "kW").Value("L2", 2, "kW")},
	})
	require.NoError(t, result.Err)
	require.NotNil(t, result.Request)
	assert.True(t, result.DryRun)
}
