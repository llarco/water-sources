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

func TestExtractPipeDetails(t *testing.T) {
	d, mat, feeder := extractPipeDetails("WD 2742 16-inch Ductile Iron Water Main Installation on 7th St")
	if d != 16 || !strings.Contains(mat, "Ductile Iron") || !feeder {
		t.Fatalf("unexpected details: d=%d mat=%q feeder=%v", d, mat, feeder)
	}
	d2, mat2, feeder2 := extractPipeDetails("8-Inch ERDIP Water Main Replacement")
	if d2 != 8 || !strings.Contains(mat2, "ERDIP") || feeder2 {
		t.Fatalf("unexpected details: d=%d mat=%q feeder=%v", d2, mat2, feeder2)
	}
}

func TestDecodeEnviroStorMediaAndNPL(t *testing.T) {
	got := decodeEnviroStorMedia("SOIL, AQUI, SOIL, SURFW, NMA, SV")
	if !strings.Contains(got, "Aquifer / Groundwater") || !strings.Contains(got, "Surface Water") || !strings.Contains(got, "Soil Vapor") {
		t.Fatalf("unexpected decoded media: %q", got)
	}
	if strings.Count(got, "Soil") != 2 { // "Soil" and "Soil Vapor"
		t.Fatalf("expected deduplicated Soil entries, got %q", got)
	}
	st, active := decodeNPLStatus("F")
	if !active || !strings.Contains(st, "Final NPL") {
		t.Fatalf("unexpected NPL F decode: %q active=%v", st, active)
	}
	_, activeD := decodeNPLStatus("D")
	if activeD {
		t.Fatalf("expected Deleted NPL to be inactive")
	}
}
