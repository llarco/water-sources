package geocode

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/llarco/water-sources/pkg/catalog"
)

// Result represents a geocoded street address or place in California.
type Result struct {
	Input          string  `json:"input"`
	MatchedAddress string  `json:"matchedAddress"`
	Lat            float64 `json:"lat"`
	Lon            float64 `json:"lon"`
	Source         string  `json:"source"`
}

// Suggestion represents an autocomplete candidate.
type Suggestion struct {
	Label      string  `json:"label"`
	Lat        float64 `json:"lat"`
	Lon        float64 `json:"lon"`
	MagicKey   string  `json:"magicKey,omitempty"`
	SystemName string  `json:"systemName,omitempty"`
}

type cachedCoord struct {
	lat float64
	lon float64
}

// Client performs free, keyless geocoding & autocomplete via ArcGIS World Geocoder
// with US Census Geocoder and OpenStreetMap Nominatim fallbacks.
type Client struct {
	http *http.Client

	coordMu    sync.RWMutex
	coordCache map[string]cachedCoord
}

// NewClient creates a geocoder client with HTTP/2 keep-alive connection pooling.
func NewClient() *Client {
	tr := &http.Transport{
		MaxIdleConns:        32,
		MaxIdleConnsPerHost: 16,
		IdleConnTimeout:     90 * time.Second,
		ForceAttemptHTTP2:   true,
	}
	return &Client{
		http: &http.Client{
			Timeout:   8 * time.Second,
			Transport: tr,
		},
		coordCache: make(map[string]cachedCoord, 256),
	}
}

func (c *Client) getCachedCoord(label string) (float64, float64, bool) {
	key := strings.ToLower(strings.TrimSpace(label))
	c.coordMu.RLock()
	cc, ok := c.coordCache[key]
	c.coordMu.RUnlock()
	return cc.lat, cc.lon, ok
}

func (c *Client) setCachedCoord(label string, lat, lon float64) {
	if lat == 0 && lon == 0 {
		return
	}
	key := strings.ToLower(strings.TrimSpace(label))
	c.coordMu.Lock()
	if len(c.coordCache) >= 4000 {
		// Simple bounded reset to avoid unbounded growth.
		c.coordCache = make(map[string]cachedCoord, 256)
	}
	c.coordCache[key] = cachedCoord{lat: lat, lon: lon}
	c.coordMu.Unlock()
}

// Geocode resolves a free-text address into WGS84 coordinates.
func (c *Client) Geocode(ctx context.Context, address string) (*Result, error) {
	return c.GeocodeWithMagicKey(ctx, address, "")
}

// GeocodeWithMagicKey resolves a free-text address (optionally pinned to an
// ArcGIS autocomplete magicKey) into WGS84 coordinates.
func (c *Client) GeocodeWithMagicKey(ctx context.Context, address, magicKey string) (*Result, error) {
	address = strings.TrimSpace(address)
	magicKey = strings.TrimSpace(magicKey)
	if address == "" {
		return nil, fmt.Errorf("address is required")
	}

	// Append ", CA" hint if user omitted state so Northern/Central CA queries match cleanly.
	queryAddr := address
	upper := strings.ToUpper(address)
	if magicKey == "" && !strings.Contains(upper, " CA") && !strings.Contains(upper, "CALIFORNIA") {
		queryAddr = address + ", CA"
	}

	if res, err := c.geocodeArcGIS(ctx, queryAddr, magicKey); err == nil && res != nil {
		res.Input = address
		return res, nil
	}
	if res, err := c.geocodeCensus(ctx, queryAddr); err == nil && res != nil {
		res.Input = address
		return res, nil
	}
	if res, err := c.geocodeNominatim(ctx, queryAddr); err == nil && res != nil {
		res.Input = address
		return res, nil
	}
	return nil, fmt.Errorf("could not geocode address %q — try including city and ZIP code (e.g. 1235 Ramsel Ct, San Francisco, CA 94129)", address)
}

func (c *Client) geocodeArcGIS(ctx context.Context, address, magicKey string) (*Result, error) {
	subCtx, cancel := context.WithTimeout(ctx, 3500*time.Millisecond)
	defer cancel()

	params := url.Values{}
	params.Set("SingleLine", address)
	if magicKey != "" {
		params.Set("magicKey", magicKey)
	} else {
		params.Set("searchExtent", catalog.CoveredBBoxEnvelope)
	}
	params.Set("countryCode", "USA")
	params.Set("maxLocations", "1")
	params.Set("outFields", "Match_addr,RegionAbbr")
	params.Set("f", "json")

	req, err := http.NewRequestWithContext(subCtx, http.MethodGet,
		"https://geocode.arcgis.com/arcgis/rest/services/World/GeocodeServer/findAddressCandidates?"+params.Encode(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "water-sources/1.0 (https://github.com/llarco/water-sources)")

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("arcgis geocode HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, err
	}

	var parsed struct {
		Candidates []struct {
			Address  string  `json:"address"`
			Score    float64 `json:"score"`
			Location struct {
				X float64 `json:"x"`
				Y float64 `json:"y"`
			} `json:"location"`
		} `json:"candidates"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, err
	}
	if len(parsed.Candidates) == 0 {
		return nil, fmt.Errorf("no arcgis matches")
	}
	cand := parsed.Candidates[0]
	if cand.Score < 70 {
		return nil, fmt.Errorf("low arcgis confidence %.1f", cand.Score)
	}
	lat, lon := cand.Location.Y, cand.Location.X
	if lat < 32.4 || lat > 42.1 || lon < -124.6 || lon > -114.0 {
		return nil, fmt.Errorf("arcgis match outside California")
	}
	return &Result{
		MatchedAddress: cleanArcGISLabel(cand.Address),
		Lat:            lat,
		Lon:            lon,
		Source:         "ArcGIS World Geocoder",
	}, nil
}

func (c *Client) geocodeCensus(ctx context.Context, address string) (*Result, error) {
	subCtx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()

	params := url.Values{}
	params.Set("address", address)
	params.Set("benchmark", "Public_AR_Current")
	params.Set("format", "json")

	req, err := http.NewRequestWithContext(subCtx, http.MethodGet,
		"https://geocoding.geo.census.gov/geocoder/locations/onelineaddress?"+params.Encode(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "water-sources/1.0 (https://github.com/llarco/water-sources)")

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("census HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, err
	}

	var parsed struct {
		Result struct {
			AddressMatches []struct {
				MatchedAddress string `json:"matchedAddress"`
				Coordinates    struct {
					X float64 `json:"x"`
					Y float64 `json:"y"`
				} `json:"coordinates"`
			} `json:"addressMatches"`
		} `json:"result"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, err
	}
	if len(parsed.Result.AddressMatches) == 0 {
		return nil, fmt.Errorf("no census matches")
	}
	m := parsed.Result.AddressMatches[0]
	return &Result{
		MatchedAddress: m.MatchedAddress,
		Lat:            m.Coordinates.Y,
		Lon:            m.Coordinates.X,
		Source:         "US Census Geocoder",
	}, nil
}

func (c *Client) geocodeNominatim(ctx context.Context, address string) (*Result, error) {
	subCtx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()

	params := url.Values{}
	params.Set("q", address)
	params.Set("format", "json")
	params.Set("limit", "1")
	params.Set("countrycodes", "us")
	// Viewbox roughly covering California (lon1, lat1, lon2, lat2)
	params.Set("viewbox", "-124.5,42.1,-114.0,32.5")

	req, err := http.NewRequestWithContext(subCtx, http.MethodGet,
		"https://nominatim.openstreetmap.org/search?"+params.Encode(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "water-sources/1.0 (https://github.com/llarco/water-sources)")

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("nominatim HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, err
	}

	var items []struct {
		DisplayName string `json:"display_name"`
		Lat         string `json:"lat"`
		Lon         string `json:"lon"`
	}
	if err := json.Unmarshal(body, &items); err != nil {
		return nil, err
	}
	if len(items) == 0 {
		return nil, fmt.Errorf("no nominatim matches")
	}
	lat, err1 := strconv.ParseFloat(items[0].Lat, 64)
	lon, err2 := strconv.ParseFloat(items[0].Lon, 64)
	if err1 != nil || err2 != nil {
		return nil, fmt.Errorf("invalid nominatim coords")
	}
	return &Result{
		MatchedAddress: items[0].DisplayName,
		Lat:            lat,
		Lon:            lon,
		Source:         "OpenStreetMap Nominatim",
	}, nil
}

// Suggest returns up to 5 Northern & Central California address/place suggestions
// using ArcGIS World Geocoder's fast prefix-friendly suggest API with a
// tight-timeout OpenStreetMap Nominatim fallback. The returned complete flag is
// false if any candidate coordinate lookup timed out (so callers avoid long-TTL
// caching of partial results).
func (c *Client) Suggest(ctx context.Context, query string) ([]Suggestion, bool, error) {
	query = strings.TrimSpace(query)
	if len(query) < 3 {
		return nil, true, nil
	}
	if out, complete, err := c.suggestArcGIS(ctx, query); err == nil && len(out) > 0 {
		return out, complete, nil
	}
	out, err := c.suggestNominatim(ctx, query)
	return out, err == nil, err
}

func cleanArcGISLabel(raw string) string {
	s := strings.TrimSpace(raw)
	s = strings.ReplaceAll(s, ", USA (", " (")
	s = strings.ReplaceAll(s, ", United States (", " (")
	s = strings.TrimSuffix(s, ", USA")
	s = strings.TrimSuffix(s, ", United States")
	return strings.TrimSpace(s)
}

// baseSuggestKey strips trailing parenthetical disambiguators like " (Sacramento County)"
// so near-duplicate ArcGIS locality suggestions collapse cleanly.
func baseSuggestKey(label string) string {
	s := strings.TrimSpace(label)
	if idx := strings.Index(s, " ("); idx > 0 && strings.HasSuffix(s, ")") {
		s = strings.TrimSpace(s[:idx])
	}
	return strings.ToLower(s)
}

func (c *Client) suggestArcGIS(ctx context.Context, query string) ([]Suggestion, bool, error) {
	subCtx, cancel := context.WithTimeout(ctx, 2500*time.Millisecond)
	defer cancel()

	params := url.Values{}
	params.Set("text", query)
	params.Set("searchExtent", catalog.CoveredBBoxEnvelope)
	params.Set("countryCode", "USA")
	params.Set("category", "Address,Postal,Populated Place")
	params.Set("maxSuggestions", "8")
	params.Set("f", "json")

	req, err := http.NewRequestWithContext(subCtx, http.MethodGet,
		"https://geocode.arcgis.com/arcgis/rest/services/World/GeocodeServer/suggest?"+params.Encode(), nil)
	if err != nil {
		return nil, false, err
	}
	req.Header.Set("User-Agent", "water-sources/1.0 (https://github.com/llarco/water-sources)")

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, false, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, false, fmt.Errorf("arcgis suggest HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, false, err
	}
	var parsed struct {
		Suggestions []struct {
			Text         string `json:"text"`
			MagicKey     string `json:"magicKey"`
			IsCollection bool   `json:"isCollection"`
		} `json:"suggestions"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, false, err
	}

	type rawCandidate struct {
		label    string
		rawText  string
		magicKey string
	}
	cands := make([]rawCandidate, 0, 6)
	seen := make(map[string]bool, 8)
	for _, s := range parsed.Suggestions {
		if s.IsCollection {
			continue
		}
		label := cleanArcGISLabel(s.Text)
		if label == "" {
			continue
		}
		key := baseSuggestKey(label)
		if seen[key] {
			continue
		}
		seen[key] = true
		cands = append(cands, rawCandidate{
			label:    label,
			rawText:  s.Text,
			magicKey: s.MagicKey,
		})
		if len(cands) >= 6 {
			break
		}
	}
	if len(cands) == 0 {
		return nil, true, nil
	}

	// Resolve real (lat, lon) coordinates in parallel (reusing in-memory coordCache
	// across consecutive keystrokes) so the server can spatially filter to covered
	// service boundaries and every suggestion carries exact coordinates.
	// Use a 2.2s budget so top candidates aren't dropped on occasional ArcGIS bursts.
	resolveCtx, resolveCancel := context.WithTimeout(ctx, 2200*time.Millisecond)
	defer resolveCancel()

	resolved := make([]Suggestion, len(cands))
	okFlags := make([]bool, len(cands))
	failedFlags := make([]bool, len(cands))
	var wg sync.WaitGroup
	for i, cand := range cands {
		if lat, lon, ok := c.getCachedCoord(cand.label); ok {
			resolved[i] = Suggestion{
				Label:    cand.label,
				Lat:      lat,
				Lon:      lon,
				MagicKey: cand.magicKey,
			}
			okFlags[i] = true
			continue
		}
		wg.Add(1)
		go func(idx int, rc rawCandidate) {
			defer wg.Done()
			res, err := c.geocodeArcGIS(resolveCtx, rc.rawText, rc.magicKey)
			if err != nil || res == nil || (res.Lat == 0 && res.Lon == 0) {
				failedFlags[idx] = true
				return
			}
			c.setCachedCoord(rc.label, res.Lat, res.Lon)
			resolved[idx] = Suggestion{
				Label:    rc.label,
				Lat:      res.Lat,
				Lon:      res.Lon,
				MagicKey: rc.magicKey,
			}
			okFlags[idx] = true
		}(i, cand)
	}
	wg.Wait()

	complete := true
	for _, f := range failedFlags {
		if f {
			complete = false
			break
		}
	}
	out := make([]Suggestion, 0, len(cands))
	for i, ok := range okFlags {
		if ok {
			out = append(out, resolved[i])
		}
	}
	return out, complete, nil
}

func (c *Client) suggestNominatim(ctx context.Context, query string) ([]Suggestion, error) {
	subCtx, cancel := context.WithTimeout(ctx, 2500*time.Millisecond)
	defer cancel()

	params := url.Values{}
	params.Set("q", query)
	params.Set("format", "json")
	params.Set("limit", "5")
	params.Set("countrycodes", "us")
	params.Set("viewbox", catalog.CoveredNominatimViewbox)
	params.Set("bounded", "1")

	req, err := http.NewRequestWithContext(subCtx, http.MethodGet,
		"https://nominatim.openstreetmap.org/search?"+params.Encode(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "water-sources/1.0 (https://github.com/llarco/water-sources)")

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, nil
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, err
	}
	var items []struct {
		DisplayName string `json:"display_name"`
		Lat         string `json:"lat"`
		Lon         string `json:"lon"`
	}
	if err := json.Unmarshal(body, &items); err != nil {
		return nil, nil
	}
	out := make([]Suggestion, 0, len(items))
	for _, it := range items {
		lat, err1 := strconv.ParseFloat(it.Lat, 64)
		lon, err2 := strconv.ParseFloat(it.Lon, 64)
		if err1 != nil || err2 != nil {
			continue
		}
		out = append(out, Suggestion{
			Label: it.DisplayName,
			Lat:   lat,
			Lon:   lon,
		})
	}
	return out, nil
}

// ReverseGeocode converts coordinates into a concise human-readable street/city label.
func (c *Client) ReverseGeocode(ctx context.Context, lat, lon float64) string {
	subCtx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()

	params := url.Values{}
	params.Set("lat", fmt.Sprintf("%.6f", lat))
	params.Set("lon", fmt.Sprintf("%.6f", lon))
	params.Set("format", "json")
	params.Set("zoom", "18")

	req, err := http.NewRequestWithContext(subCtx, http.MethodGet,
		"https://nominatim.openstreetmap.org/reverse?"+params.Encode(), nil)
	if err != nil {
		return ""
	}
	req.Header.Set("User-Agent", "water-sources/1.0 (https://github.com/llarco/water-sources)")

	resp, err := c.http.Do(req)
	if err != nil {
		return ""
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return ""
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return ""
	}
	var parsed struct {
		DisplayName string `json:"display_name"`
		Address     struct {
			HouseNumber string `json:"house_number"`
			Road        string `json:"road"`
			City        string `json:"city"`
			Town        string `json:"town"`
			Village     string `json:"village"`
			State       string `json:"state"`
			Postcode    string `json:"postcode"`
		} `json:"address"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return ""
	}
	a := parsed.Address
	parts := []string{}
	street := strings.TrimSpace(a.HouseNumber + " " + a.Road)
	if street != "" {
		parts = append(parts, street)
	}
	city := a.City
	if city == "" {
		city = a.Town
	}
	if city == "" {
		city = a.Village
	}
	if city != "" {
		parts = append(parts, city)
	}
	stateZip := strings.TrimSpace(a.State + " " + a.Postcode)
	if stateZip != "" {
		parts = append(parts, stateZip)
	}
	if len(parts) > 0 {
		return strings.Join(parts, ", ")
	}
	return parsed.DisplayName
}
