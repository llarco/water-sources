package ingest

import (
	"strings"
	"testing"
)

func TestParseCounties(t *testing.T) {
	def := ParseCounties("")
	if len(def) != 9 {
		t.Fatalf("expected 9 default Bay Area counties, got %d", len(def))
	}
	all := ParseCounties("ALL")
	if all != nil {
		t.Fatalf("expected nil for ALL counties, got %v", all)
	}
	custom := ParseCounties("san francisco, marin")
	if len(custom) != 2 || custom[0] != "SAN FRANCISCO" || custom[1] != "MARIN" {
		t.Fatalf("unexpected custom counties: %v", custom)
	}
}

func TestBuildSABLWhereClause(t *testing.T) {
	if got := buildSABLWhereClause(nil); got != "1=1" {
		t.Fatalf("expected 1=1, got %s", got)
	}
	got := buildSABLWhereClause([]string{"SAN FRANCISCO", "MARIN"})
	if !strings.Contains(got, "'SAN FRANCISCO'") || !strings.Contains(got, "'MARIN'") {
		t.Fatalf("unexpected where clause: %s", got)
	}
}

func TestFacilityTypeName(t *testing.T) {
	if got := FacilityTypeName("TP"); got != "Treatment Plant" {
		t.Fatalf("expected Treatment Plant, got %s", got)
	}
	if got := FacilityTypeName("CC"); !strings.Contains(got, "Purchased Water") {
		t.Fatalf("unexpected CC name: %s", got)
	}
}
