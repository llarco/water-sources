package ingest

import (
	"image"
	"image/color"
	"strings"
	"testing"
)

func TestParseCounties(t *testing.T) {
	def := ParseCounties("")
	if len(def) != 43 {
		t.Fatalf("expected 43 default SWRCB Regions 2/3/5 counties, got %d", len(def))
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

func TestDSODReservoirFiltering(t *testing.T) {
	kv := parseDSODPopup("Dam_Name: Piedmont<br>County: Alameda<br>Owner_Name: East Bay Municipal Utility District<br>Capacity_acre_feet: 60.00")
	if kv["Dam_Name"] != "Piedmont" || kv["County"] != "Alameda" {
		t.Fatalf("unexpected DSOD popup parse: %v", kv)
	}
	if !isPublicWaterReservoir(kv["Owner_Name"], "", kv["Dam_Name"]) {
		t.Fatalf("expected EBMUD reservoir to pass filter")
	}
	if isPublicWaterReservoir("E & J Gallo Winery", "Private", "Pond 1") {
		t.Fatalf("expected private winery pond to be filtered out")
	}
	if isPublicWaterReservoir("Central Contra Costa Sanitary District", "District", "Clearwell Phase 2") {
		t.Fatalf("expected sanitary district pond to be filtered out")
	}
}

func TestAnalyzeNAIPImageAndCompositeScore(t *testing.T) {
	// Synthetic 320x320 aerial chip with a bright white circular tank (~10 m diameter) on dark ground.
	img := image.NewRGBA(image.Rect(0, 0, 320, 320))
	for y := 0; y < 320; y++ {
		for x := 0; x < 320; x++ {
			img.SetRGBA(x, y, color.RGBA{R: 50, G: 65, B: 45, A: 255})
		}
	}
	cx, cy, rad := 160, 160, 8 // ~11 m diameter at 0.69 m/px (220 m window)
	for y := cy - rad; y <= cy+rad; y++ {
		for x := cx - rad; x <= cx+rad; x++ {
			if (x-cx)*(x-cx)+(y-cy)*(y-cy) <= rad*rad {
				img.SetRGBA(x, y, color.RGBA{R: 235, G: 235, B: 232, A: 255})
			}
		}
	}
	m := AnalyzeNAIPImage(img, 110.0)
	if m.TankCount != 1 {
		t.Fatalf("expected 1 detected circular tank candidate, got %d (%+v)", m.TankCount, m)
	}
	if m.CVScore < 5 {
		t.Fatalf("expected CVScore >= 5, got %d", m.CVScore)
	}
	score, tier := ComputeCompositeScore(70, 17, true)
	if score < 70 || tier != "High" {
		t.Fatalf("expected High composite score >= 70, got score=%d tier=%s", score, tier)
	}
	scoreLow, tierLow := ComputeCompositeScore(40, 0, false)
	if tierLow != "Low" || scoreLow != 34 {
		t.Fatalf("expected Low score=34, got score=%d tier=%s", scoreLow, tierLow)
	}
}
