package ingest

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"log"
	"strconv"
	"strings"
	"time"
)

const swrcbEDTSDWIS5ZipURL = "https://www.waterboards.ca.gov/drinking_water/certlic/drinkingwater/documents/edtlibrary/SDWIS5.zip"

type edtAnalyteSpec struct {
	Code       string
	Name       string
	TargetUnit string   // ppb | ppm | pCi/L
	MCL        *float64 // CA MCL / Secondary MCL / MRDL in TargetUnit
	PHG        *float64 // CA OEHHA PHG in TargetUnit
}

func fp(v float64) *float64 { return &v }

// matchEDTAnalyte maps SWRCB EDT analyte codes/names to normalized consumer-relevant
// drinking water quality parameters with official California MCL & OEHHA PHG benchmarks.
func matchEDTAnalyte(code, name string) (edtAnalyteSpec, bool) {
	u := strings.ToUpper(strings.TrimSpace(name))
	switch code {
	case "1005":
		return edtAnalyteSpec{"ARSENIC", "Arsenic", "ppb", fp(10), fp(0.004)}, true
	case "1040", "1038":
		return edtAnalyteSpec{"NITRATE", "Nitrate (as N)", "ppm", fp(10), fp(10)}, true
	case "1020":
		if strings.Contains(u, "HEX") || strings.Contains(u, "VI") {
			return edtAnalyteSpec{"CR6", "Hexavalent Chromium (Cr-6)", "ppb", fp(10), fp(0.02)}, true
		}
	case "2950":
		return edtAnalyteSpec{"TTHM", "Total Trihalomethanes (TTHMs)", "ppb", fp(80), fp(0.8)}, true
	case "2456":
		return edtAnalyteSpec{"HAA5", "Haloacetic Acids (HAA5)", "ppb", fp(60), nil}, true
	case "1025":
		return edtAnalyteSpec{"FLUORIDE", "Fluoride", "ppm", fp(2.0), fp(1.0)}, true
	case "1915":
		return edtAnalyteSpec{"HARDNESS", "Total Hardness (CaCO3)", "ppm", nil, nil}, true
	case "4006":
		return edtAnalyteSpec{"URANIUM", "Uranium", "pCi/L", fp(20), fp(0.43)}, true
	case "1032":
		return edtAnalyteSpec{"MANGANESE", "Manganese", "ppb", fp(50), nil}, true
	case "1028":
		return edtAnalyteSpec{"IRON", "Iron", "ppb", fp(300), nil}, true
	case "1039":
		return edtAnalyteSpec{"PERCHLORATE", "Perchlorate", "ppb", fp(6), fp(1)}, true
	case "1930":
		return edtAnalyteSpec{"TDS", "Total Dissolved Solids (TDS)", "ppm", fp(500), nil}, true
	}

	// Fallback by analyte name for codes that vary across SWRCB EDT exports
	switch {
	case u == "ARSENIC":
		return edtAnalyteSpec{"ARSENIC", "Arsenic", "ppb", fp(10), fp(0.004)}, true
	case u == "CHROMIUM, HEXAVALENT" || u == "HEXAVALENT CHROMIUM":
		return edtAnalyteSpec{"CR6", "Hexavalent Chromium (Cr-6)", "ppb", fp(10), fp(0.02)}, true
	case strings.Contains(u, "1,2,3-TRICHLOROPROPANE"):
		return edtAnalyteSpec{"TCP123", "1,2,3-Trichloropropane (1,2,3-TCP)", "ppb", fp(0.005), fp(0.0007)}, true
	case u == "TOTAL TRIHALOMETHANES" || u == "TTHM":
		return edtAnalyteSpec{"TTHM", "Total Trihalomethanes (TTHMs)", "ppb", fp(80), fp(0.8)}, true
	case strings.Contains(u, "HALOACETIC ACIDS") && strings.Contains(u, "FIVE"):
		return edtAnalyteSpec{"HAA5", "Haloacetic Acids (HAA5)", "ppb", fp(60), nil}, true
	case u == "NITRATE" || u == "NITRATE AS N":
		return edtAnalyteSpec{"NITRATE", "Nitrate (as N)", "ppm", fp(10), fp(10)}, true
	case u == "FLUORIDE":
		return edtAnalyteSpec{"FLUORIDE", "Fluoride", "ppm", fp(2.0), fp(1.0)}, true
	case u == "HARDNESS (TOTAL) AS CACO3" || u == "TOTAL HARDNESS":
		return edtAnalyteSpec{"HARDNESS", "Total Hardness (CaCO3)", "ppm", nil, nil}, true
	case u == "PERCHLORATE":
		return edtAnalyteSpec{"PERCHLORATE", "Perchlorate", "ppb", fp(6), fp(1)}, true
	case u == "URANIUM":
		return edtAnalyteSpec{"URANIUM", "Uranium", "pCi/L", fp(20), fp(0.43)}, true
	case u == "TOTAL DISSOLVED SOLIDS (TDS)" || u == "TOTAL DISSOLVED SOLIDS":
		return edtAnalyteSpec{"TDS", "Total Dissolved Solids (TDS)", "ppm", fp(500), nil}, true
	case u == "MANGANESE":
		return edtAnalyteSpec{"MANGANESE", "Manganese", "ppb", fp(50), nil}, true
	case u == "IRON":
		return edtAnalyteSpec{"IRON", "Iron", "ppb", fp(300), nil}, true
	case strings.Contains(u, "CHLORAMINE") && !strings.Contains(u, "BYPRODUCT"):
		return edtAnalyteSpec{"DISINFECTANT", "Disinfectant Residual (Chloramines)", "ppm", fp(4.0), nil}, true
	case u == "CHLORINE" || u == "CHLORINE, FREE" || u == "CHLORINE, TOTAL":
		return edtAnalyteSpec{"DISINFECTANT", "Disinfectant Residual (Chlorine)", "ppm", fp(4.0), nil}, true
	}
	return edtAnalyteSpec{}, false
}

func convertEDTUnit(val float64, rawUnit, targetUnit string) float64 {
	ru := strings.ToUpper(strings.TrimSpace(rawUnit))
	switch targetUnit {
	case "ppb":
		// Target is ug/L (ppb)
		if ru == "MG/L" || ru == "PPM" {
			return val * 1000.0
		}
		if ru == "NG/L" || ru == "PPT" {
			return val / 1000.0
		}
	case "ppm":
		// Target is mg/L (ppm)
		if ru == "UG/L" || ru == "PPB" {
			return val / 1000.0
		}
	}
	return val
}

func parseEDTDate(s string) time.Time {
	s = strings.TrimSpace(s)
	for _, layout := range []string{"01-02-2006", "01/02/2006", "2006-01-02"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t
		}
	}
	return time.Time{}
}

// IngestSWRCBEDTLabs streams California SWRCB's live EDT Electronic Laboratory Water Quality
// Results archive (SDWIS5.zip -> SDWIS5.tab, ~117MB compressed) via HTTP Range + deflate and
// computes real detected averages/maxima vs. CA MCL & OEHHA PHG for ALL covered water systems.
func (r *Runner) IngestSWRCBEDTLabs(ctx context.Context) (int, error) {
	rows, err := r.pool.Query(ctx, `SELECT pwsid FROM water_systems`)
	if err != nil {
		return 0, err
	}
	known := map[string]bool{}
	for rows.Next() {
		var id string
		if rows.Scan(&id) == nil {
			known[id] = true
		}
	}
	rows.Close()
	if len(known) == 0 {
		return 0, nil
	}

	entries, err := r.findZipEntries(ctx, swrcbEDTSDWIS5ZipURL, map[string]bool{"SDWIS5.tab": true})
	if err != nil {
		return 0, fmt.Errorf("locate SDWIS5.tab in EDT zip: %w", err)
	}
	meta, ok := entries["SDWIS5.tab"]
	if !ok {
		return 0, fmt.Errorf("SDWIS5.tab entry not found in %s", swrcbEDTSDWIS5ZipURL)
	}

	rc, err := r.openRemoteZipEntry(ctx, swrcbEDTSDWIS5ZipURL, meta)
	if err != nil {
		return 0, fmt.Errorf("open SDWIS5.tab stream: %w", err)
	}
	defer rc.Close()

	// Use a generous buffered line reader (tab-delimited, fast & low GC).
	br := bufio.NewReaderSize(rc, 256*1024)
	hdrLine, err := br.ReadString('\n')
	if err != nil {
		return 0, err
	}
	headers := strings.Split(strings.TrimRight(hdrLine, "\r\n"), "\t")
	idx := map[string]int{}
	for i, h := range headers {
		idx[strings.ToUpper(cleanHeader(h))] = i
	}
	col := func(name string) int {
		if i, ok := idx[name]; ok {
			return i
		}
		return -1
	}
	cPWS := col("WATER SYSTEM NUMBER")
	cFacType := col("FACILITY TYPE")
	cDate := col("SAMPLE DATE")
	cACode := col("ANALYTE CODE")
	cAName := col("ANALYTE NAME")
	cResult := col("RESULT")
	cUnit := col("UNITS OF MEASURE")
	cLT := col("LESS THAN REPORTING LEVEL")
	if cPWS < 0 || cAName < 0 || cResult < 0 {
		return 0, fmt.Errorf("unexpected SDWIS5.tab header layout")
	}

	type aggKey struct {
		pwsid   string
		analyte string
	}
	type aggStat struct {
		spec       edtAnalyteSpec
		treatedSum float64
		treatedCnt int
		treatedMax float64
		rawSum     float64
		rawCnt     int
		rawMax     float64
		latestDate string
		latestTime time.Time
	}
	stats := map[aggKey]*aggStat{}

	field := func(parts []string, i int) string {
		if i >= 0 && i < len(parts) {
			return strings.TrimSpace(parts[i])
		}
		return ""
	}

	for {
		line, err := br.ReadString('\n')
		if err != nil && err != io.EOF {
			break
		}
		if len(line) > 0 {
			parts := strings.Split(strings.TrimRight(line, "\r\n"), "\t")
			pwsid := field(parts, cPWS)
			if known[pwsid] {
				lt := strings.ToUpper(field(parts, cLT))
				resStr := field(parts, cResult)
				if lt != "Y" && resStr != "" {
					if val, perr := strconv.ParseFloat(resStr, 64); perr == nil && val > 0 {
						spec, matched := matchEDTAnalyte(field(parts, cACode), field(parts, cAName))
						if matched {
							conv := convertEDTUnit(val, field(parts, cUnit), spec.TargetUnit)
							// Sanity guard against unit outliers
							if conv > 0 && conv < 100000 {
								k := aggKey{pwsid: pwsid, analyte: spec.Code}
								st, exists := stats[k]
								if !exists {
									st = &aggStat{spec: spec}
									stats[k] = st
								}
								ft := strings.ToUpper(field(parts, cFacType))
								isTreated := ft == "TP" || ft == "DS" || ft == "CC" || ft == "CH" || ft == "ST"
								if isTreated {
									st.treatedSum += conv
									st.treatedCnt++
									if conv > st.treatedMax {
										st.treatedMax = conv
									}
								} else {
									st.rawSum += conv
									st.rawCnt++
									if conv > st.rawMax {
										st.rawMax = conv
									}
								}
								dtStr := field(parts, cDate)
								if t := parseEDTDate(dtStr); t.After(st.latestTime) {
									st.latestTime = t
									st.latestDate = dtStr
								}
							}
						}
					}
				}
			}
		}
		if err == io.EOF {
			break
		}
	}

	stored := 0
	for k, st := range stats {
		var avgVal float64
		var sampleCount int
		sourceNote := "CA SWRCB EDT Lab Data"
		if st.treatedCnt > 0 {
			avgVal = st.treatedSum / float64(st.treatedCnt)
			sampleCount = st.treatedCnt
			sourceNote = fmt.Sprintf("CA SWRCB EDT Lab (%d treated samples)", sampleCount)
		} else if st.rawCnt > 0 {
			avgVal = st.rawSum / float64(st.rawCnt)
			sampleCount = st.rawCnt
			sourceNote = fmt.Sprintf("CA SWRCB EDT Lab (%d source samples)", sampleCount)
		} else {
			continue
		}

		exMCL := st.spec.MCL != nil && avgVal > *st.spec.MCL
		exPHG := st.spec.PHG != nil && avgVal > *st.spec.PHG
		sampleKey := fmt.Sprintf("edt:%s:%s", k.pwsid, k.analyte)

		_, err := r.pool.Exec(ctx, `
			INSERT INTO water_quality_samples (
				sample_key, pwsid, analyte_code, analyte_name,
				result_value, result_text, unit, mcl_value, phg_value,
				exceeds_mcl, exceeds_phg, sample_date, source
			) VALUES ($1,$2,$3,$4,$5,'',$6,$7,$8,$9,$10,$11,$12)
			ON CONFLICT (sample_key) DO UPDATE SET
				analyte_name = EXCLUDED.analyte_name,
				result_value = EXCLUDED.result_value,
				unit = EXCLUDED.unit,
				mcl_value = EXCLUDED.mcl_value,
				phg_value = EXCLUDED.phg_value,
				exceeds_mcl = EXCLUDED.exceeds_mcl,
				exceeds_phg = EXCLUDED.exceeds_phg,
				sample_date = EXCLUDED.sample_date,
				source = EXCLUDED.source
		`, sampleKey, k.pwsid, k.analyte, st.spec.Name,
			avgVal, st.spec.TargetUnit, st.spec.MCL, st.spec.PHG,
			exMCL, exPHG, st.latestDate, sourceNote,
		)
		if err == nil {
			stored++
		}
	}

	log.Printf("[ingest/swrcb-edt] stored %d real SWRCB EDT lab analyte averages across covered water systems", stored)
	return stored, nil
}
