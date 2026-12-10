package ingest

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/jpeg"
	"io"
	"math"
	"net/http"
	"net/url"
	"sort"
	"time"
)

const naipExportImageURL = "https://imagery.nationalmap.gov/arcgis/rest/services/USGSNAIPImagery/ImageServer/exportImage"

// NAIPTankCandidate represents a circular bright storage-tank/pad candidate detected in 0.3 m NAIP imagery.
type NAIPTankCandidate struct {
	XPct        float64 `json:"x_pct"`
	YPct        float64 `json:"y_pct"`
	DiamM       float64 `json:"diam_m"`
	Circularity float64 `json:"circularity"`
}

// NAIPCVMetrics holds interpretable visual infrastructure metrics extracted from a 0.3 m USGS NAIP RGB chip.
type NAIPCVMetrics struct {
	CVScore        int                 `json:"cv_score"`
	TankCandidates []NAIPTankCandidate `json:"tank_candidates"`
	TankCount      int                 `json:"tank_count"`
	RoofCount      int                 `json:"roof_count"`
	ImperviousPct  float64             `json:"impervious_pct"`
	GreenPct       float64             `json:"green_pct"`
	CVSignals      []string            `json:"cv_signals"`
	WindowM        int                 `json:"window_m"`
	MPerPx         float64             `json:"m_per_px"`
}

// FetchAndAnalyzeNAIP downloads a 0.3 m RGB aerial chip centered on (lat, lon) from USGS NAIP ImageServer
// (with 3-attempt exponential backoff on transient 5xx/429), runs the interpretable tank/roof/ExG CV analyzer,
// and returns the CV metrics plus the compact JPEG bytes for UI display.
func FetchAndAnalyzeNAIP(ctx context.Context, client *http.Client, lat, lon, halfWidthM float64) (*NAIPCVMetrics, []byte, error) {
	if halfWidthM <= 0 {
		halfWidthM = 110.0
	}
	const sizePx = 320
	mPerDegLat := 110996.0
	mPerDegLon := 111320.0 * math.Cos(lat*math.Pi/180.0)
	if mPerDegLon < 10000 {
		mPerDegLon = 87780.0
	}
	dLat := halfWidthM / mPerDegLat
	dLon := halfWidthM / mPerDegLon

	params := url.Values{}
	params.Set("bbox", fmt.Sprintf("%.6f,%.6f,%.6f,%.6f", lon-dLon, lat-dLat, lon+dLon, lat+dLat))
	params.Set("bboxSR", "4326")
	params.Set("imageSR", "4326")
	params.Set("size", fmt.Sprintf("%d,%d", sizePx, sizePx))
	params.Set("format", "jpg")
	params.Set("f", "image")
	fullURL := naipExportImageURL + "?" + params.Encode()

	var rawBytes []byte
	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		if attempt > 0 {
			backoff := time.Duration(attempt) * 800 * time.Millisecond
			select {
			case <-ctx.Done():
				return nil, nil, ctx.Err()
			case <-time.After(backoff):
			}
		}
		reqCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
		req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, fullURL, nil)
		if err != nil {
			cancel()
			return nil, nil, err
		}
		req.Header.Set("User-Agent", "water-sources/1.0 (https://github.com/llarco/water-sources)")
		resp, err := client.Do(req)
		if err != nil {
			cancel()
			lastErr = err
			continue
		}
		body, readErr := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
		_ = resp.Body.Close()
		cancel()
		if readErr != nil {
			lastErr = readErr
			continue
		}
		if resp.StatusCode == http.StatusOK && len(body) > 512 {
			rawBytes = body
			break
		}
		lastErr = fmt.Errorf("USGS NAIP HTTP %d (%d bytes)", resp.StatusCode, len(body))
		if resp.StatusCode >= 400 && resp.StatusCode < 500 && resp.StatusCode != http.StatusTooManyRequests {
			break
		}
	}
	if len(rawBytes) == 0 {
		return nil, nil, lastErr
	}

	img, err := jpeg.Decode(bytes.NewReader(rawBytes))
	if err != nil {
		return nil, nil, fmt.Errorf("decode NAIP jpeg: %w", err)
	}
	metrics := AnalyzeNAIPImage(img, halfWidthM)

	// Re-encode compact JPEG thumbnail (~10-16 KB) for lightweight storage/serving.
	var thumbBuf bytes.Buffer
	if err := jpeg.Encode(&thumbBuf, img, &jpeg.Options{Quality: 74}); err == nil && thumbBuf.Len() < len(rawBytes) {
		rawBytes = thumbBuf.Bytes()
	}
	return metrics, rawBytes, nil
}

// AnalyzeNAIPImage extracts circular bright tank/pad candidates, roof footprints,
// impervious surface %, and Excess Green (ExG) irrigated canopy % from an RGB image.
func AnalyzeNAIPImage(img image.Image, halfWidthM float64) *NAIPCVMetrics {
	b := img.Bounds()
	w := b.Dx()
	h := b.Dy()
	if w <= 0 || h <= 0 {
		return &NAIPCVMetrics{
			TankCandidates: []NAIPTankCandidate{},
			CVSignals:      []string{"Empty imagery chip"},
			WindowM:        int(math.Round(halfWidthM * 2)),
		}
	}
	mPerPx := (2.0 * halfWidthM) / float64(w)
	totalPx := w * h

	brightNeutral := make([]bool, totalPx)
	greenCount := 0
	impervCount := 0

	for y := 0; y < h; y++ {
		rowOff := y * w
		for x := 0; x < w; x++ {
			rr, gg, bb, _ := img.At(b.Min.X+x, b.Min.Y+y).RGBA()
			rf := float64(rr >> 8)
			gf := float64(gg >> 8)
			bf := float64(bb >> 8)

			lum := 0.299*rf + 0.587*gf + 0.114*bf
			cmax := math.Max(rf, math.Max(gf, bf))
			cmin := math.Min(rf, math.Min(gf, bf))
			sat := 0.0
			if cmax > 1.0 {
				sat = (cmax - cmin) / cmax
			}
			exg := (2.0*gf - rf - bf) / 255.0
			if exg > 0.09 {
				greenCount++
			}
			if lum > 135.0 && sat < 0.22 {
				impervCount++
			}
			if lum > 168.0 && sat < 0.24 {
				brightNeutral[rowOff+x] = true
			}
		}
	}

	greenFrac := float64(greenCount) / float64(totalPx)
	impervFrac := float64(impervCount) / float64(totalPx)

	// 4-connected BFS connected components on brightNeutral mask.
	visited := make([]bool, totalPx)
	tanks := make([]NAIPTankCandidate, 0, 8)
	roofCount := 0
	queue := make([]int, 0, 256)

	for idx := 0; idx < totalPx; idx++ {
		if !brightNeutral[idx] || visited[idx] {
			continue
		}
		visited[idx] = true
		queue = queue[:0]
		queue = append(queue, idx)
		head := 0

		startY := idx / w
		startX := idx % w
		minY, maxY := startY, startY
		minX, maxX := startX, startX
		areaPx := 0
		borderPx := 0

		for head < len(queue) {
			cur := queue[head]
			head++
			areaPx++

			cy := cur / w
			cx := cur % w
			if cy < minY {
				minY = cy
			}
			if cy > maxY {
				maxY = cy
			}
			if cx < minX {
				minX = cx
			}
			if cx > maxX {
				maxX = cx
			}

			isBorder := false
			// Up
			if cy > 0 {
				ni := cur - w
				if brightNeutral[ni] {
					if !visited[ni] {
						visited[ni] = true
						queue = append(queue, ni)
					}
				} else {
					isBorder = true
				}
			} else {
				isBorder = true
			}
			// Down
			if cy+1 < h {
				ni := cur + w
				if brightNeutral[ni] {
					if !visited[ni] {
						visited[ni] = true
						queue = append(queue, ni)
					}
				} else {
					isBorder = true
				}
			} else {
				isBorder = true
			}
			// Left
			if cx > 0 {
				ni := cur - 1
				if brightNeutral[ni] {
					if !visited[ni] {
						visited[ni] = true
						queue = append(queue, ni)
					}
				} else {
					isBorder = true
				}
			} else {
				isBorder = true
			}
			// Right
			if cx+1 < w {
				ni := cur + 1
				if brightNeutral[ni] {
					if !visited[ni] {
						visited[ni] = true
						queue = append(queue, ni)
					}
				} else {
					isBorder = true
				}
			} else {
				isBorder = true
			}
			if isBorder {
				borderPx++
			}
		}

		if areaPx < 12 || areaPx > 4500 {
			continue
		}
		bh := maxY - minY + 1
		bw := maxX - minX + 1
		maxSide := math.Max(float64(bh), float64(bw))
		minSide := math.Max(1.0, math.Min(float64(bh), float64(bw)))
		aspect := maxSide / minSide
		fillRatio := float64(areaPx) / math.Max(float64(bh*bw), 1.0)
		perim := math.Max(float64(borderPx)*1.12, 1.0)
		circularity := (4.0 * math.Pi * float64(areaPx)) / (perim * perim)
		areaSqm := float64(areaPx) * mPerPx * mPerPx
		eqDiamM := 2.0 * math.Sqrt(areaSqm/math.Pi)
		cxPx := float64(minX+maxX) / 2.0
		cyPx := float64(minY+maxY) / 2.0

		if eqDiamM >= 2.5 && eqDiamM <= 22.0 && aspect <= 1.38 && circularity >= 0.52 && fillRatio >= 0.58 && fillRatio <= 0.92 {
			tanks = append(tanks, NAIPTankCandidate{
				XPct:        math.Round((cxPx/float64(w)*100.0)*10.0) / 10.0,
				YPct:        math.Round((cyPx/float64(h)*100.0)*10.0) / 10.0,
				DiamM:       math.Round(eqDiamM*10.0) / 10.0,
				Circularity: math.Round(circularity*100.0) / 100.0,
			})
		} else if areaSqm >= 35.0 && fillRatio >= 0.42 {
			roofCount++
		}
	}

	sort.Slice(tanks, func(i, j int) bool {
		return tanks[i].Circularity > tanks[j].Circularity
	})
	if len(tanks) > 5 {
		tanks = tanks[:5]
	}

	cvScore := 0
	signals := make([]string, 0, 4)
	if len(tanks) >= 2 {
		cvScore += 9
		signals = append(signals, fmt.Sprintf("%d circular bright tank/pad candidates (diam %.1f m)", len(tanks), tanks[0].DiamM))
	} else if len(tanks) == 1 {
		cvScore += 5
		signals = append(signals, fmt.Sprintf("1 circular tank/enclosure candidate (diam %.1f m)", tanks[0].DiamM))
	}

	if roofCount >= 8 {
		cvScore += 8
		signals = append(signals, fmt.Sprintf("Dense roof cluster (%d bright structure footprints detected)", roofCount))
	} else if roofCount >= 3 {
		cvScore += 5
		signals = append(signals, fmt.Sprintf("%d structure roofs detected in %d m NAIP window", roofCount, int(math.Round(halfWidthM*2))))
	} else if roofCount >= 1 {
		cvScore += 2
		signals = append(signals, fmt.Sprintf("%d primary structure footprint detected", roofCount))
	}

	if impervFrac >= 0.18 {
		cvScore += 3
		signals = append(signals, fmt.Sprintf("High impervious/built-up surface (%.0f%%)", impervFrac*100.0))
	}
	if greenFrac >= 0.15 && roofCount >= 2 {
		signals = append(signals, fmt.Sprintf("Active irrigated canopy/landscaping (%.0f%% ExG)", greenFrac*100.0))
	}
	if len(signals) == 0 {
		signals = append(signals, "Low visible above-ground infrastructure (pipes/wellheads may be buried or tree-covered)")
	}
	if cvScore > 20 {
		cvScore = 20
	}

	return &NAIPCVMetrics{
		CVScore:        cvScore,
		TankCandidates: tanks,
		TankCount:      len(tanks),
		RoofCount:      roofCount,
		ImperviousPct:  math.Round(impervFrac*1000.0) / 10.0,
		GreenPct:       math.Round(greenFrac*1000.0) / 10.0,
		CVSignals:      signals,
		WindowM:        int(math.Round(halfWidthM * 2)),
		MPerPx:         math.Round(mPerPx*100.0) / 100.0,
	}
}

// ComputeCompositeScore fuses Vector Statutory Score (0-98) + NAIP CV Score (0-20) -> 0-100 + Priority Tier.
func ComputeCompositeScore(vectorScore, cvScore int, hasCV bool) (int, string) {
	raw := float64(vectorScore) * 0.85
	if hasCV {
		raw += float64(cvScore) * 0.95
	}
	score := int(math.Round(math.Min(100.0, raw)))
	if score < 0 {
		score = 0
	}
	tier := "Low"
	if score >= 68 {
		tier = "High"
	} else if score >= 48 {
		tier = "Medium"
	}
	return score, tier
}
