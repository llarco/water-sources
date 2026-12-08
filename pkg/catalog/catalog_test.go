package catalog

import "testing"

func TestCatalogIntegrity(t *testing.T) {
	if len(DefaultBayAreaCounties) != 9 {
		t.Fatalf("expected 9 Bay Area counties, got %d", len(DefaultBayAreaCounties))
	}
	seenAq := map[string]bool{}
	for _, aq := range Aqueducts {
		if aq.Slug == "" || len(aq.Lines) == 0 {
			t.Fatalf("invalid aqueduct %+v", aq)
		}
		if seenAq[aq.Slug] {
			t.Fatalf("duplicate aqueduct slug: %s", aq.Slug)
		}
		seenAq[aq.Slug] = true
		for _, line := range aq.Lines {
			if len(line) < 2 {
				t.Fatalf("aqueduct %s has line with <2 points", aq.Slug)
			}
			for _, pt := range line {
				if pt[0] > -114 || pt[0] < -125 || pt[1] < 32 || pt[1] > 43 {
					t.Fatalf("aqueduct %s has out-of-California coord %v", aq.Slug, pt)
				}
			}
		}
	}
	seenFeat := map[string]bool{}
	for _, f := range WaterFeatures {
		if f.Slug == "" || f.Name == "" || f.FeatureType == "" {
			t.Fatalf("invalid water feature %+v", f)
		}
		if seenFeat[f.Slug] {
			t.Fatalf("duplicate water feature slug: %s", f.Slug)
		}
		seenFeat[f.Slug] = true
		if f.Lon > -114 || f.Lon < -125 || f.Lat < 32 || f.Lat > 43 {
			t.Fatalf("feature %s has out-of-California coord (%v, %v)", f.Slug, f.Lat, f.Lon)
		}
	}
}
