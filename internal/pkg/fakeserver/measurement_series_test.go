package fakeserver

import (
	"slices"
	"testing"
	"time"
)

func TestIntervalBucket(t *testing.T) {
	at := time.Date(2026, 12, 10, 15, 13, 20, 0, time.UTC) // a Thursday
	tests := []struct {
		interval string
		want     time.Time
		ok       bool
	}{
		{"60s", time.Date(2026, 12, 10, 15, 13, 0, 0, time.UTC), true},
		{"5m", time.Date(2026, 12, 10, 15, 10, 0, 0, time.UTC), true},
		{"1h", time.Date(2026, 12, 10, 15, 0, 0, 0, time.UTC), true},
		{"1d", time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC), true},
		{"1w", time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC), true},
		{"1M", time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC), true},
		{"1q", time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC), true},
		{"1y", time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), true},
		{"MINUTELY", time.Time{}, false},
		{"0m", time.Time{}, false},
		{"1000s", time.Time{}, false},
		{"05m", time.Time{}, false},
		{"", time.Time{}, false},
	}
	for _, tt := range tests {
		t.Run(tt.interval, func(t *testing.T) {
			bucket, ok := intervalBucket(tt.interval)
			if ok != tt.ok {
				t.Fatalf("ok = %v, want %v", ok, tt.ok)
			}
			if ok && !bucket(at).Equal(tt.want) {
				t.Errorf("bucket = %v, want %v", bucket(at), tt.want)
			}
		})
	}
}

func TestParseTypeFilter(t *testing.T) {
	tests := []struct {
		expr  string
		types []string
		ok    bool
	}{
		{"", nil, true},
		{"c8y_X", []string{"c8y_X"}, true},
		{"'c8y_X'", []string{"c8y_X"}, true},
		{"'a' or 'b'", []string{"a", "b"}, true},
		{"'a' OR 'b' or 'c'", []string{"a", "b", "c"}, true},
		{"type like 'a%'", nil, false},
		{"'a' and 'b'", nil, false},
		{"a b", nil, false},
	}
	for _, tt := range tests {
		types, ok := parseTypeFilter(tt.expr)
		if ok != tt.ok || !slices.Equal(types, tt.types) {
			t.Errorf("parseTypeFilter(%q) = %v, %v; want %v, %v", tt.expr, types, ok, tt.types, tt.ok)
		}
	}
}
