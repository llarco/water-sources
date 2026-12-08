package server

import "testing"

func TestBBoxAccum(t *testing.T) {
	b := newBBox()
	if b.bounds() != nil {
		t.Fatalf("expected nil bounds for empty bbox")
	}
	b.add(-122.47, 37.80)
	b.add(-119.78, 37.94)
	got := b.bounds()
	if got == nil {
		t.Fatalf("expected non-nil bounds")
	}
	if got[0] != -122.47 || got[1] != 37.80 || got[2] != -119.78 || got[3] != 37.94 {
		t.Fatalf("unexpected bounds: %v", *got)
	}
}
