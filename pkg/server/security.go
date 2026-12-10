package server

import (
	"context"
	"crypto/subtle"
	"fmt"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/llarco/water-sources/pkg/geocode"
)

// ipRateLimiter implements a lightweight per-IP token-bucket rate limiter.
type ipRateLimiter struct {
	mu          sync.Mutex
	ratePerSec  float64
	burst       float64
	buckets     map[string]*tokenBucket
	lastCleanup time.Time
}

type tokenBucket struct {
	tokens   float64
	lastSeen time.Time
}

func newIPRateLimiter(reqPerMinute float64, burst int) *ipRateLimiter {
	return &ipRateLimiter{
		ratePerSec:  reqPerMinute / 60.0,
		burst:       float64(burst),
		buckets:     make(map[string]*tokenBucket, 256),
		lastCleanup: time.Now(),
	}
}

func (l *ipRateLimiter) allow(ip string) bool {
	if l == nil {
		return true
	}
	now := time.Now()
	l.mu.Lock()
	defer l.mu.Unlock()

	if now.Sub(l.lastCleanup) > 5*time.Minute && len(l.buckets) > 512 {
		for k, b := range l.buckets {
			if now.Sub(b.lastSeen) > 10*time.Minute {
				delete(l.buckets, k)
			}
		}
		l.lastCleanup = now
	}

	b, ok := l.buckets[ip]
	if !ok {
		l.buckets[ip] = &tokenBucket{
			tokens:   l.burst - 1.0,
			lastSeen: now,
		}
		return true
	}
	elapsed := now.Sub(b.lastSeen).Seconds()
	if elapsed > 0 {
		b.tokens += elapsed * l.ratePerSec
		if b.tokens > l.burst {
			b.tokens = l.burst
		}
	}
	b.lastSeen = now
	if b.tokens < 1.0 {
		return false
	}
	b.tokens -= 1.0
	return true
}

func clientIP(r *http.Request) string {
	// Respect CF-Connecting-IP (Cloudflare Tunnel / CDN) and X-Forwarded-For left-most client IP.
	if cfip := strings.TrimSpace(r.Header.Get("CF-Connecting-IP")); cfip != "" {
		return cfip
	}
	if xff := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); xff != "" {
		first := strings.TrimSpace(strings.Split(xff, ",")[0])
		if first != "" {
			return first
		}
	}
	if xri := strings.TrimSpace(r.Header.Get("X-Real-IP")); xri != "" {
		return xri
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err == nil && host != "" {
		return host
	}
	return r.RemoteAddr
}

func isPrivateOrLoopbackIP(raw string) bool {
	ip := net.ParseIP(strings.TrimSpace(raw))
	if ip == nil {
		return false
	}
	return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast()
}

// isIngestAuthorized enforces admin auth on POST /api/ingest so public internet
// traffic cannot trigger background ingestion:
//   - When INGEST_ADMIN_TOKEN is configured, requires `Authorization: Bearer <token>`.
//   - Otherwise, allows only private/loopback cluster-internal requests.
func (s *Server) isIngestAuthorized(r *http.Request) bool {
	token := strings.TrimSpace(os.Getenv("INGEST_ADMIN_TOKEN"))
	if token != "" {
		auth := strings.TrimSpace(r.Header.Get("Authorization"))
		const prefix = "Bearer "
		if !strings.HasPrefix(auth, prefix) {
			return false
		}
		got := strings.TrimSpace(strings.TrimPrefix(auth, prefix))
		return subtle.ConstantTimeCompare([]byte(got), []byte(token)) == 1
	}
	// No explicit token configured: restrict to loopback/RFC1918 internal network callers.
	ip := clientIP(r)
	return isPrivateOrLoopbackIP(ip)
}

// geocodeCached checks the persistent Postgres geocode_cache before calling external
// geocoder APIs, and stores fresh results for 30 days.
func (s *Server) geocodeCached(ctx context.Context, address, magicKey string) (*geocode.Result, error) {
	normKey := "addr:" + strings.ToLower(strings.TrimSpace(address))
	var matched, src string
	var lat, lon float64
	err := s.pool.QueryRow(ctx, `
		SELECT matched_address, lat, lon, source
		FROM geocode_cache
		WHERE cache_key = $1 AND updated_at > NOW() - INTERVAL '30 days'
	`, normKey).Scan(&matched, &lat, &lon, &src)
	if err == nil && matched != "" {
		return &geocode.Result{
			Input:          address,
			MatchedAddress: matched,
			Lat:            lat,
			Lon:            lon,
			Source:         src + " (cached)",
		}, nil
	}

	res, err := s.geocoder.GeocodeWithMagicKey(ctx, address, magicKey)
	if err != nil {
		return nil, err
	}
	_, _ = s.pool.Exec(ctx, `
		INSERT INTO geocode_cache (cache_key, matched_address, lat, lon, source, updated_at)
		VALUES ($1, $2, $3, $4, $5, NOW())
		ON CONFLICT (cache_key) DO UPDATE SET
			matched_address = EXCLUDED.matched_address,
			lat = EXCLUDED.lat,
			lon = EXCLUDED.lon,
			source = EXCLUDED.source,
			updated_at = NOW()
	`, normKey, res.MatchedAddress, res.Lat, res.Lon, res.Source)
	return res, nil
}

// reverseGeocodeCached checks Postgres geocode_cache for ~10m rounded coordinates.
func (s *Server) reverseGeocodeCached(ctx context.Context, lat, lon float64) string {
	normKey := fmt.Sprintf("rev:%.4f,%.4f", lat, lon)
	var matched string
	err := s.pool.QueryRow(ctx, `
		SELECT matched_address
		FROM geocode_cache
		WHERE cache_key = $1 AND updated_at > NOW() - INTERVAL '30 days'
	`, normKey).Scan(&matched)
	if err == nil && matched != "" {
		return matched
	}
	rev := s.geocoder.ReverseGeocode(ctx, lat, lon)
	if rev != "" {
		_, _ = s.pool.Exec(ctx, `
			INSERT INTO geocode_cache (cache_key, matched_address, lat, lon, source, updated_at)
			VALUES ($1, $2, $3, $4, 'reverse_geocode', NOW())
			ON CONFLICT (cache_key) DO UPDATE SET
				matched_address = EXCLUDED.matched_address,
				updated_at = NOW()
		`, normKey, rev, lat, lon)
	}
	return rev
}
