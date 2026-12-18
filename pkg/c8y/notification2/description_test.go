package notification2

import "testing"

func TestDescriptionSource(t *testing.T) {
	tests := []struct {
		in, api, id string
		ok          bool
	}{
		{"/t12345/alarms/12345", "alarms", "12345", true},
		{"/t12345/managedobjects/391020227", "managedobjects", "391020227", true},
		{"/t12345/eventsWithChildren/7", "eventsWithChildren", "7", true},
		{"/t12345/alarms/12345\n", "alarms", "12345", true},
		{"", "", "", false},
		{"not a path", "", "", false},
		{"/t12345/alarms", "", "", false},
		{"/t12345/alarms/", "", "", false},
		{"//alarms/1", "", "", false},
		{"/t12345/alarms/1/2", "", "", false},
		{"t12345/alarms/1", "", "", false},
	}
	for _, tt := range tests {
		api, id, ok := DescriptionSource(tt.in)
		if api != tt.api || id != tt.id || ok != tt.ok {
			t.Errorf("DescriptionSource(%q) = %q, %q, %v; want %q, %q, %v", tt.in, api, id, ok, tt.api, tt.id, tt.ok)
		}
	}
}
