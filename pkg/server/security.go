package server

import (
	"context"
	"crypto/subtle"
	"fmt"
	"mime"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/llarco/water-sources/pkg/geocode"
)

const maxRateLimiterBuckets = 4096

// ipRateLimiter implements a bounded per-IP token-bucket rate limiter.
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

	if (now.Sub(l.lastCleanup) > 5*time.Minute && len(l.buckets) > 512) || len(l.buckets) >= maxRateLimiterBuckets {
		for k, b := range l.buckets {
			if now.Sub(b.lastSeen) > 10*time.Minute {
				delete(l.buckets, k)
			}
		}
		// Hard cap eviction if still full under high-cardinality traffic.
		if len(l.buckets) >= maxRateLimiterBuckets {
			evictTarget := len(l.buckets) - maxRateLimiterBuckets/2
			for k := range l.buckets {
				delete(l.buckets, k)
				evictTarget--
				if evictTarget <= 0 {
					break
				}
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

type loginLockoutEntry struct {
	failures    int
	lastFailure time.Time
	lockedUntil time.Time
}

// loginBruteForceGuard enforces progressive exponential per-IP lockouts and a global
// distributed failed-login circuit breaker to prevent access-code exhaustion attacks.
type loginBruteForceGuard struct {
	mu             sync.Mutex
	byIP           map[string]*loginLockoutEntry
	globalFailures []time.Time
	globalLockedTo time.Time
}

func newLoginBruteForceGuard() *loginBruteForceGuard {
	return &loginBruteForceGuard{
		byIP: make(map[string]*loginLockoutEntry, 128),
	}
}

// check returns (allowed, retryAfterSeconds, reason).
func (g *loginBruteForceGuard) check(ip string) (bool, int, string) {
	if g == nil {
		return true, 0, ""
	}
	now := time.Now()
	g.mu.Lock()
	defer g.mu.Unlock()

	if now.Before(g.globalLockedTo) {
		secs := int(time.Until(g.globalLockedTo).Seconds()) + 1
		return false, secs, "global brute-force cooldown active"
	}
	if ent, ok := g.byIP[ip]; ok && now.Before(ent.lockedUntil) {
		secs := int(time.Until(ent.lockedUntil).Seconds()) + 1
		return false, secs, fmt.Sprintf("IP locked after %d failed attempts", ent.failures)
	}
	return true, 0, ""
}

// recordFailure increments IP and global failure counters and returns (newlyLocked, lockoutDuration, totalIPFailures).
func (g *loginBruteForceGuard) recordFailure(ip string) (bool, time.Duration, int) {
	if g == nil {
		return false, 0, 0
	}
	now := time.Now()
	g.mu.Lock()
	defer g.mu.Unlock()

	// Evict stale entries if map grows large.
	if len(g.byIP) >= maxRateLimiterBuckets {
		for k, v := range g.byIP {
			if now.Sub(v.lastFailure) > 24*time.Hour && now.After(v.lockedUntil) {
				delete(g.byIP, k)
			}
		}
		if len(g.byIP) >= maxRateLimiterBuckets {
			for k := range g.byIP {
				delete(g.byIP, k)
				if len(g.byIP) < maxRateLimiterBuckets/2 {
					break
				}
			}
		}
	}

	ent, ok := g.byIP[ip]
	if !ok || now.Sub(ent.lastFailure) > 24*time.Hour {
		ent = &loginLockoutEntry{}
		g.byIP[ip] = ent
	}
	ent.failures++
	ent.lastFailure = now

	var lockDur time.Duration
	switch {
	case ent.failures >= 15:
		lockDur = 24 * time.Hour
	case ent.failures >= 10:
		lockDur = 30 * time.Minute
	case ent.failures >= 5:
		lockDur = 5 * time.Minute
	}
	newlyLocked := false
	if lockDur > 0 {
		ent.lockedUntil = now.Add(lockDur)
		newlyLocked = true
	}

	// Track global failed logins across all IPs within a 5-minute window (distributed botnet protection).
	cutoff := now.Add(-5 * time.Minute)
	kept := g.globalFailures[:0]
	for _, ts := range g.globalFailures {
		if ts.After(cutoff) {
			kept = append(kept, ts)
		}
	}
	g.globalFailures = append(kept, now)
	if len(g.globalFailures) >= 40 {
		g.globalLockedTo = now.Add(5 * time.Minute)
	}

	return newlyLocked, lockDur, ent.failures
}

func (g *loginBruteForceGuard) recordSuccess(ip string) {
	if g == nil {
		return
	}
	g.mu.Lock()
	delete(g.byIP, ip)
	g.mu.Unlock()
}

func (g *loginBruteForceGuard) stats() (lockedIPs int, globalCooldown bool) {
	if g == nil {
		return 0, false
	}
	now := time.Now()
	g.mu.Lock()
	defer g.mu.Unlock()
	for _, ent := range g.byIP {
		if now.Before(ent.lockedUntil) {
			lockedIPs++
		}
	}
	return lockedIPs, now.Before(g.globalLockedTo)
}

func (g *loginBruteForceGuard) clearAll() int {
	if g == nil {
		return 0
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	n := len(g.byIP)
	g.byIP = make(map[string]*loginLockoutEntry, 64)
	g.globalFailures = nil
	g.globalLockedTo = time.Time{}
	return n
}

func remoteAddrIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(strings.TrimSpace(r.RemoteAddr))
	if err == nil && host != "" {
		return host
	}
	return strings.TrimSpace(r.RemoteAddr)
}

// isTrustedProxy reports whether the direct TCP peer is an in-cluster or loopback reverse proxy
// (e.g., Traefik or cloudflared pod) whose forwarded headers may be inspected.
func isTrustedProxy(r *http.Request) bool {
	return isPrivateOrLoopbackIP(remoteAddrIP(r))
}

// isRequestFromCloudflare reports whether the request arrived via a Cloudflare Tunnel / CDN proxy.
func isRequestFromCloudflare(r *http.Request) bool {
	if !isTrustedProxy(r) {
		return false
	}
	return strings.TrimSpace(r.Header.Get("CF-Ray")) != "" ||
		strings.TrimSpace(r.Header.Get("CF-Connecting-IP")) != ""
}

func isHTTPSRequest(r *http.Request) bool {
	if r.TLS != nil {
		return true
	}
	if !isTrustedProxy(r) {
		return false
	}
	return strings.EqualFold(strings.TrimSpace(r.Header.Get("X-Forwarded-Proto")), "https") ||
		strings.Contains(strings.ToLower(r.Header.Get("CF-Visitor")), `"https"`)
}

// clientIP extracts the caller IP safely: forwarded headers are ONLY consulted when the
// direct TCP peer is a trusted private/loopback proxy, and X-Forwarded-For is parsed from
// the right-most non-private hop so client-injected left-most headers cannot spoof identity.
func clientIP(r *http.Request) string {
	peer := remoteAddrIP(r)
	if !isPrivateOrLoopbackIP(peer) {
		return peer
	}
	if cfip := strings.TrimSpace(r.Header.Get("CF-Connecting-IP")); cfip != "" {
		if net.ParseIP(cfip) != nil {
			return cfip
		}
	}
	if xff := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); xff != "" {
		parts := strings.Split(xff, ",")
		// Scan right-to-left: pick the first non-private IP appended by our trusted edge proxy.
		for i := len(parts) - 1; i >= 0; i-- {
			cand := strings.TrimSpace(parts[i])
			if net.ParseIP(cand) != nil && !isPrivateOrLoopbackIP(cand) {
				return cand
			}
		}
		// All hops are private (LAN client -> Traefik): pick the right-most valid private IP.
		for i := len(parts) - 1; i >= 0; i-- {
			cand := strings.TrimSpace(parts[i])
			if net.ParseIP(cand) != nil {
				return cand
			}
		}
	}
	if xri := strings.TrimSpace(r.Header.Get("X-Real-IP")); xri != "" {
		if net.ParseIP(xri) != nil {
			return xri
		}
	}
	return peer
}

func isPrivateOrLoopbackIP(raw string) bool {
	ip := net.ParseIP(strings.TrimSpace(raw))
	if ip == nil {
		return false
	}
	return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast()
}

func hasBearerToken(r *http.Request, expectedEnvVar string) bool {
	token := strings.TrimSpace(os.Getenv(expectedEnvVar))
	if token == "" {
		return false
	}
	auth := strings.TrimSpace(r.Header.Get("Authorization"))
	const prefix = "Bearer "
	if !strings.HasPrefix(auth, prefix) {
		return false
	}
	got := strings.TrimSpace(strings.TrimPrefix(auth, prefix))
	return subtle.ConstantTimeCompare([]byte(got), []byte(token)) == 1
}

// isIngestAuthorized enforces admin auth on POST /api/ingest:
//   - When INGEST_ADMIN_TOKEN is configured, strictly requires `Authorization: Bearer <token>`.
//   - Otherwise, allows only direct non-Cloudflare private/loopback cluster-internal requests.
func (s *Server) isIngestAuthorized(r *http.Request) bool {
	if strings.TrimSpace(os.Getenv("INGEST_ADMIN_TOKEN")) != "" {
		return hasBearerToken(r, "INGEST_ADMIN_TOKEN")
	}
	if s.isPublicGatedRequest(r) || isRequestFromCloudflare(r) {
		return false
	}
	return isPrivateOrLoopbackIP(clientIP(r))
}

func (s *Server) hasInternalServiceToken(r *http.Request) bool {
	return hasBearerToken(r, "INTERNAL_ADMIN_TOKEN")
}

// securityHeadersMiddleware applies defensive HTTP security headers (CSP, HSTS, anti-clickjacking,
// MIME sniffing protection, referrer & permissions policies) to every response.
func securityHeadersMiddleware(next http.Handler) http.Handler {
	const csp = "default-src 'self'; " +
		"script-src 'self'; " +
		"worker-src 'self' blob:; " +
		"child-src 'self' blob:; " +
		"style-src 'self' 'unsafe-inline'; " +
		"img-src 'self' data: blob: https://*.tile.openstreetmap.org https://tiles.openfreemap.org https://*.basemaps.cartocdn.com https://server.arcgisonline.com https://basemap.nationalmap.gov https://imagery.nationalmap.gov; " +
		"connect-src 'self' https://tiles.openfreemap.org https://*.basemaps.cartocdn.com https://server.arcgisonline.com https://basemap.nationalmap.gov https://imagery.nationalmap.gov; " +
		"font-src 'self' data: https://tiles.openfreemap.org; " +
		"object-src 'none'; " +
		"base-uri 'self'; " +
		"frame-ancestors 'none'; " +
		"form-action 'self'"

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "strict-origin-when-cross-origin")
		h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=(self)")
		h.Set("Content-Security-Policy", csp)
		if isHTTPSRequest(r) {
			h.Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
		}
		next.ServeHTTP(w, r)
	})
}

// csrfProtectionMiddleware defends all state-changing endpoints against cross-site request forgery.
func (s *Server) csrfProtectionMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet, http.MethodHead, http.MethodOptions:
			next.ServeHTTP(w, r)
			return
		}

		// Explicit Bearer-token service/automation callers are immune to ambient browser CSRF.
		if s.hasInternalServiceToken(r) || (strings.TrimSpace(os.Getenv("INGEST_ADMIN_TOKEN")) != "" && hasBearerToken(r, "INGEST_ADMIN_TOKEN")) {
			next.ServeHTTP(w, r)
			return
		}

		// 1. Reject cross-site Fetch Metadata headers.
		if sfs := strings.ToLower(strings.TrimSpace(r.Header.Get("Sec-Fetch-Site"))); sfs != "" {
			if sfs != "same-origin" && sfs != "none" {
				writeError(w, http.StatusForbidden, "cross-site request blocked")
				return
			}
		}

		// 2. If Origin header is present, require exact host match with the request host.
		if origin := strings.TrimSpace(r.Header.Get("Origin")); origin != "" {
			u, err := url.Parse(origin)
			if err != nil || normalizeHost(u.Host) == "" || normalizeHost(u.Host) != requestHost(r) {
				writeError(w, http.StatusForbidden, "cross-origin request blocked")
				return
			}
		}

		// 3. Require application/json Content-Type on JSON mutation endpoints (blocks text/plain & HTML form CSRF).
		p := r.URL.Path
		if (p == "/api/auth/login" || strings.HasPrefix(p, "/api/admin/")) &&
			(r.Method == http.MethodPost || r.Method == http.MethodPatch || r.Method == http.MethodPut) {
			mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
			if err != nil || !strings.EqualFold(mt, "application/json") {
				writeError(w, http.StatusUnsupportedMediaType, "Content-Type must be application/json")
				return
			}
		}

		// 4. Require a custom header on admin & ingest mutations to force CORS preflight in browsers.
		if strings.HasPrefix(p, "/api/admin/") || p == "/api/ingest" {
			if strings.TrimSpace(r.Header.Get("X-Requested-With")) == "" {
				writeError(w, http.StatusForbidden, "missing required X-Requested-With header")
				return
			}
		}

		next.ServeHTTP(w, r)
	})
}

// cacheControl returns a safe Cache-Control header: on public access-gated hosts it ALWAYS uses
// `private` so Cloudflare CDN or shared proxies never cache gated JSON, vector tiles, or NAIP JPEGs.
func (s *Server) cacheControl(r *http.Request, maxAgeSec, swrSec int) string {
	scope := "public"
	if s.isPublicGatedRequest(r) {
		scope = "private"
	}
	if swrSec > 0 {
		return fmt.Sprintf("%s, max-age=%d, stale-while-revalidate=%d", scope, maxAgeSec, swrSec)
	}
	return fmt.Sprintf("%s, max-age=%d", scope, maxAgeSec)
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
