package repoitem

import "testing"

func TestBinaryID(t *testing.T) {
	for url, want := range map[string]string{
		"/inventory/binaries/123":                              "123",
		"https://t.example.com/inventory/binaries/456":         "456",
		"https://t.example.com/inventory/binaries/456?x=1&y=2": "456",
		"https://other.example.com/files/archive.zip":          "",
		"":                            "",
		"/inventory/managedObjects/1": "",
		"https://t.example.com/inventory/binaries/1/inventory/binaries/2": "",
	} {
		if got := BinaryID(url); got != want {
			t.Errorf("BinaryID(%q) = %q, want %q", url, got, want)
		}
	}
}
