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
	"time"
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
	Label string  `json:"label"`
	Lat   float64 `json:"lat"`
	Lon   float64 `json:"lon"`
}

// Client performs free, keyless geocoding via US Census Geocoder with OpenStreetMap Nominatim fallback.
type Client struct {
	http *http.Client
}

// NewClient creates a geocoder client.
func NewClient() *Client {
	return &Client{
		http: &http.Client{Timeout: 12 * time.Second},
	}
}

// Geocode resolves a free-text address into WGS84 coordinates.
func (c *Client) Geocode(ctx context.Context, address string) (*Result, error) {
	address = strings.TrimSpace(address)
	if address == "" {
		return nil, fmt.Errorf("address is required")
	}

	// Append ", CA" hint if user omitted state so Bay Area queries match cleanly.
	queryAddr := address
	upper := strings.ToUpper(address)
	if !strings.Contains(upper, " CA") && !strings.Contains(upper, "CALIFORNIA") {
		queryAddr = address + ", CA"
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

func (c *Client) geocodeCensus(ctx context.Context, address string) (*Result, error) {
	params := url.Values{}
	params.Set("address", address)
	params.Set("benchmark", "Public_AR_Current")
	params.Set("format", "json")

	req, err := http.NewRequestWithContext(ctx, http.MethodGet,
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
	body, err := io.ReadAll(resp.Body)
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
	params := url.Values{}
	params.Set("q", address)
	params.Set("format", "json")
	params.Set("limit", "1")
	params.Set("countrycodes", "us")
	// Viewbox roughly covering California (lon1, lat1, lon2, lat2)
	params.Set("viewbox", "-124.5,42.1,-114.0,32.5")

	req, err := http.NewRequestWithContext(ctx, http.MethodGet,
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
	body, err := io.ReadAll(resp.Body)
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

// Suggest returns up to 5 Bay Area / California address suggestions using Photon
// (fast prefix-friendly OSM autocomplete) with Nominatim fallback.
func (c *Client) Suggest(ctx context.Context, query string) ([]Suggestion, error) {
	query = strings.TrimSpace(query)
	if len(query) < 3 {
		return nil, nil
	}
	if out, err := c.suggestPhoton(ctx, query); err == nil && len(out) > 0 {
		return out, nil
	}
	return c.suggestNominatim(ctx, query)
}

func (c *Client) suggestPhoton(ctx context.Context, query string) ([]Suggestion, error) {
	params := url.Values{}
	params.Set("q", query)
	params.Set("limit", "5")
	params.Set("lat", "37.85")
	params.Set("lon", "-121.85")
	params.Set("bbox", "-123.6,35.75,-119.4,39.4")

	req, err := http.NewRequestWithContext(ctx, http.MethodGet,
		"https://photon.komoot.io/api/?"+params.Encode(), nil)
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
		return nil, fmt.Errorf("photon HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	var fc struct {
		Features []struct {
			Geometry struct {
				Coordinates [2]float64 `json:"coordinates"`
			} `json:"geometry"`
			Properties struct {
				HouseNumber string `json:"housenumber"`
				Street      string `json:"street"`
				Name        string `json:"name"`
				City        string `json:"city"`
				State       string `json:"state"`
				Postcode    string `json:"postcode"`
			} `json:"properties"`
		} `json:"features"`
	}
	if err := json.Unmarshal(body, &fc); err != nil {
		return nil, err
	}
	out := make([]Suggestion, 0, len(fc.Features))
	for _, f := range fc.Features {
		p := f.Properties
		parts := []string{}
		streetLine := strings.TrimSpace(p.HouseNumber + " " + p.Street)
		if streetLine != "" {
			parts = append(parts, streetLine)
		} else if p.Name != "" {
			parts = append(parts, p.Name)
		}
		if p.City != "" {
			parts = append(parts, p.City)
		}
		stateZip := strings.TrimSpace(p.State + " " + p.Postcode)
		if stateZip != "" {
			parts = append(parts, stateZip)
		}
		label := strings.Join(parts, ", ")
		if label == "" {
			continue
		}
		out = append(out, Suggestion{
			Label: label,
			Lat:   f.Geometry.Coordinates[1],
			Lon:   f.Geometry.Coordinates[0],
		})
	}
	return out, nil
}

func (c *Client) suggestNominatim(ctx context.Context, query string) ([]Suggestion, error) {
	params := url.Values{}
	params.Set("q", query)
	params.Set("format", "json")
	params.Set("limit", "5")
	params.Set("countrycodes", "us")
	params.Set("viewbox", "-123.6,38.9,-121.2,36.8")
	params.Set("bounded", "1")

	req, err := http.NewRequestWithContext(ctx, http.MethodGet,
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
	body, err := io.ReadAll(resp.Body)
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
	body, err := io.ReadAll(resp.Body)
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
