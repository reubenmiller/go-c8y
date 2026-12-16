package api_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/reubenmiller/go-c8y/v2/internal/pkg/examplesetup"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/authentication"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/inventory/managedobjects"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/notification2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func subscriptionOptions(source string) notification2.CreateOptions {
	return notification2.CreateOptions{
		Subscription:       "s1",
		Context:            "mo",
		Source:             source,
		SubscriptionFilter: notification2.SubscriptionFilter{APIs: []string{"alarms"}},
	}
}

func TestNotification2CreateSourceByName(t *testing.T) {
	client, stop := examplesetup.New()
	defer stop()
	ctx := context.Background()
	dev := client.Devices.Create(ctx, managedobjects.CreateOptions{Name: "dev01"})
	require.NoError(t, dev.Err)

	res := client.Notification2.Create(api.WithDryRun(ctx, true), subscriptionOptions("name:dev01"))
	require.NoError(t, res.Err)
	require.NotNil(t, res.Request)
	body, err := io.ReadAll(res.Request.Body)
	require.NoError(t, err)
	assert.JSONEq(t, `{"context":"mo","subscription":"s1","subscriptionFilter":{"apis":["alarms"]},"source":{"id":"`+dev.Data.ID()+`"}}`, string(body))
}

func TestNotification2CreateSourceByIDSendsNoLookup(t *testing.T) {
	var sent atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sent.Add(1)
		t.Errorf("unexpected request %s %s", r.Method, r.URL.String())
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()
	client, err := api.NewClient(api.ClientOptions{
		BaseURL: srv.URL,
		Auth: authentication.AuthOptions{
			Tenant:   "t100",
			Username: "user",
			Password: "pass",
			AuthType: []authentication.AuthType{authentication.AuthTypeBasic},
		},
	})
	require.NoError(t, err)

	res := client.Notification2.Create(api.WithDryRun(context.Background(), true), subscriptionOptions("12"))
	require.NoError(t, res.Err)
	assert.Zero(t, sent.Load(), "a dry run with an id source sends no request")
	require.NotNil(t, res.Request)
	body, err := io.ReadAll(res.Request.Body)
	require.NoError(t, err)
	assert.JSONEq(t, `{"context":"mo","subscription":"s1","subscriptionFilter":{"apis":["alarms"]},"source":{"id":"12"}}`, string(body))
}
