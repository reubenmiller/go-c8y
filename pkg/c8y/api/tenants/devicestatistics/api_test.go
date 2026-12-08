package devicestatistics

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/pagination"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/httpcore"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsonmodels"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
	"resty.dev/v3"
)

func testService(handler http.HandlerFunc) (*Service, func()) {
	ts := httptest.NewServer(handler)
	return newService(&httpcore.Service{Client: resty.New().SetBaseURL(ts.URL)}), ts.Close
}

// TestListDaily verifies the daily endpoint path (with the tenant and date path
// parameters), the deviceId query filter, and that the collection is read from
// the "statistics" property.
func TestListDaily(t *testing.T) {
	var path, deviceID string
	svc, closeFn := testService(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		deviceID = r.URL.Query().Get("deviceId")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"statistics":[{"deviceId":"10","count":3},{"deviceId":"11","count":5}]}`))
	})
	defer closeFn()

	res := svc.ListDaily(context.Background(), ListDailyOptions{Tenant: "t123", Date: time.Date(2024, 1, 15, 0, 0, 0, 0, time.UTC), DeviceID: "500"})
	if res.Err != nil {
		t.Fatalf("ListDaily: %v", res.Err)
	}
	if path != "/tenant/statistics/device/t123/daily/2024-01-15" {
		t.Errorf("daily path = %q", path)
	}
	if deviceID != "500" {
		t.Errorf("deviceId query = %q, want 500", deviceID)
	}
	var ids []string
	for item := range op.Seq(res) {
		ids = append(ids, item.DeviceID())
	}
	if strings.Join(ids, ",") != "10,11" {
		t.Errorf("plucked deviceIds = %v, want [10 11]", ids)
	}
}

// TestListMonthly verifies the monthly endpoint path and that the deviceId
// filter is omitted when empty.
func TestListMonthly(t *testing.T) {
	var path, rawQuery string
	svc, closeFn := testService(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		rawQuery = r.URL.RawQuery
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"statistics":[{"deviceId":"20","count":7}]}`))
	})
	defer closeFn()

	res := svc.ListMonthly(context.Background(), ListMonthlyOptions{Tenant: "t123", Date: time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)})
	if res.Err != nil {
		t.Fatalf("ListMonthly: %v", res.Err)
	}
	if path != "/tenant/statistics/device/t123/monthly/2024-01-01" {
		t.Errorf("monthly path = %q", path)
	}
	if strings.Contains(rawQuery, "deviceId") {
		t.Errorf("monthly query = %q, want no deviceId filter", rawQuery)
	}
	count := 0
	for range op.Seq(res) {
		count++
	}
	if count != 1 {
		t.Errorf("items = %d, want 1", count)
	}
}

// TestListAll verifies that the iterators read the daily and monthly endpoints
// with the tenant, the date and the device filter, and return every item.
func TestListAll(t *testing.T) {
	var paths []string
	svc, closeFn := testService(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.Path+"?deviceId="+r.URL.Query().Get("deviceId"))
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"statistics":[{"deviceId":"10","count":3},{"deviceId":"11","count":5}]}`))
	})
	defer closeFn()

	paging := pagination.PaginationOptions{PageSize: 2, MaxItems: 2}
	count := func(it *pagination.Iterator[jsonmodels.DeviceStatistics]) int {
		n := 0
		for _, err := range it.Items() {
			if err != nil {
				t.Fatalf("iterator: %v", err)
			}
			n++
		}
		return n
	}
	if n := count(svc.ListAllDaily(context.Background(), ListDailyOptions{Tenant: "t123", Date: time.Date(2024, 1, 15, 0, 0, 0, 0, time.UTC), DeviceID: "500", PaginationOptions: paging})); n != 2 {
		t.Errorf("daily items = %d, want 2", n)
	}
	if n := count(svc.ListAllMonthly(context.Background(), ListMonthlyOptions{Tenant: "t123", Date: time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC), PaginationOptions: paging})); n != 2 {
		t.Errorf("monthly items = %d, want 2", n)
	}
	want := []string{
		"/tenant/statistics/device/t123/daily/2024-01-15?deviceId=500",
		"/tenant/statistics/device/t123/monthly/2024-01-01?deviceId=",
	}
	if strings.Join(paths, "|") != strings.Join(want, "|") {
		t.Errorf("requests = %v, want %v", paths, want)
	}
}
