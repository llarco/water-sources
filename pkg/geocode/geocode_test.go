package geocode

import (
	"context"
	"testing"
)

func TestGeocodeRejectsEmpty(t *testing.T) {
	c := NewClient()
	if _, err := c.Geocode(context.Background(), "   "); err == nil {
		t.Fatalf("expected error on empty address")
	}
}

func TestCleanArcGISLabelAndDedupKey(t *testing.T) {
	cases := []struct {
		in   string
		want string
		key  string
	}{
		{"Rio Vista, CA, USA", "Rio Vista, CA", "rio vista, ca"},
		{"Sacramento, CA, USA (Sacramento County)", "Sacramento, CA (Sacramento County)", "sacramento, ca"},
		{"1235 Ramsel Ct, San Francisco, CA, 94129, USA", "1235 Ramsel Ct, San Francisco, CA, 94129", "1235 ramsel ct, san francisco, ca, 94129"},
	}
	for _, tc := range cases {
		got := cleanArcGISLabel(tc.in)
		if got != tc.want {
			t.Errorf("cleanArcGISLabel(%q) = %q, want %q", tc.in, got, tc.want)
		}
		if k := baseSuggestKey(got); k != tc.key {
			t.Errorf("baseSuggestKey(%q) = %q, want %q", got, k, tc.key)
		}
	}
}
