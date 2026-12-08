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
