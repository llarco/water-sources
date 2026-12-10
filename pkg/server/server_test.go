package server

import (
	"compress/gzip"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestBBoxAccum(t *testing.T) {
	b := newBBox()
	if b.bounds() != nil {
		t.Fatalf("expected nil bounds for empty bbox")
	}
	b.add(-122.47, 37.80)
	b.add(-119.78, 37.94)
	got := b.bounds()
	if got == nil {
		t.Fatalf("expected non-nil bounds")
	}
	if got[0] != -122.47 || got[1] != 37.80 || got[2] != -119.78 || got[3] != 37.94 {
		t.Fatalf("unexpected bounds: %v", *got)
	}
}

func TestCachedPayloadGzipAndETag(t *testing.T) {
	payload, err := buildCachedPayload(map[string]string{"hello": strings.Repeat("water", 100)}, time.Minute)
	if err != nil {
		t.Fatalf("buildCachedPayload failed: %v", err)
	}
	if len(payload.gzipped) >= len(payload.raw) {
		t.Fatalf("expected gzipped (%d) < raw (%d)", len(payload.gzipped), len(payload.raw))
	}

	// 1. Gzip request gets pre-compressed bytes
	req := httptest.NewRequest(http.MethodGet, "/api/overview", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	rec := httptest.NewRecorder()
	serveCachedJSON(rec, req, payload, "public, max-age=120")

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	if rec.Header().Get("Content-Encoding") != "gzip" {
		t.Fatalf("expected gzip content-encoding, got %q", rec.Header().Get("Content-Encoding"))
	}
	gr, err := gzip.NewReader(rec.Body)
	if err != nil {
		t.Fatalf("gzip reader failed: %v", err)
	}
	decoded, err := io.ReadAll(gr)
	_ = gr.Close()
	if err != nil || string(decoded) != string(payload.raw) {
		t.Fatalf("decoded mismatch: err=%v", err)
	}

	// 2. Conditional ETag returns 304 Not Modified with empty body
	req304 := httptest.NewRequest(http.MethodGet, "/api/overview", nil)
	req304.Header.Set("If-None-Match", payload.etag)
	rec304 := httptest.NewRecorder()
	serveCachedJSON(rec304, req304, payload, "public, max-age=120")
	if rec304.Code != http.StatusNotModified {
		t.Fatalf("expected 304, got %d", rec304.Code)
	}
	if rec304.Body.Len() != 0 {
		t.Fatalf("expected empty 304 body, got %d bytes", rec304.Body.Len())
	}
}

func TestGzipMiddlewareCompressesAndDoesNotDoubleCompress(t *testing.T) {
	payload, err := buildCachedPayload(map[string]string{"k": strings.Repeat("abc", 80)}, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	handler := gzipMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/cached" {
			serveCachedJSON(w, r, payload, "public, max-age=60")
			return
		}
		w.Header().Set("Content-Type", "application/javascript")
		_, _ = w.Write([]byte(strings.Repeat("console.log('hi');", 100)))
	}))

	for _, path := range []string{"/cached", "/assets/app.js"} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.Header.Set("Accept-Encoding", "gzip")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)

		if rec.Header().Get("Content-Encoding") != "gzip" {
			t.Fatalf("%s: expected gzip encoding", path)
		}
		gr, err := gzip.NewReader(rec.Body)
		if err != nil {
			t.Fatalf("%s: invalid gzip stream (possible double-compress): %v", path, err)
		}
		out, err := io.ReadAll(gr)
		_ = gr.Close()
		if err != nil || len(out) == 0 {
			t.Fatalf("%s: failed to decompress body: %v", path, err)
		}
	}
}

func TestIPRateLimiter(t *testing.T) {
	lim := newIPRateLimiter(60, 2)
	if !lim.allow("203.0.113.10") || !lim.allow("203.0.113.10") {
		t.Fatalf("expected first 2 burst requests to pass")
	}
	if lim.allow("203.0.113.10") {
		t.Fatalf("expected 3rd immediate request to be rate-limited")
	}
	if !lim.allow("203.0.113.11") {
		t.Fatalf("expected separate IP bucket to pass")
	}
}

func TestIngestAuthDefaultPrivateOnlyAndBearerToken(t *testing.T) {
	s := &Server{}
	t.Setenv("INGEST_ADMIN_TOKEN", "")

	localReq := httptest.NewRequest(http.MethodPost, "/api/ingest", nil)
	localReq.RemoteAddr = "127.0.0.1:45678"
	if !s.isIngestAuthorized(localReq) {
		t.Fatalf("expected loopback request to be allowed when no admin token set")
	}

	pubReq := httptest.NewRequest(http.MethodPost, "/api/ingest", nil)
	pubReq.RemoteAddr = "10.0.0.5:1234"
	pubReq.Header.Set("X-Forwarded-For", "198.51.100.42")
	if s.isIngestAuthorized(pubReq) {
		t.Fatalf("expected public X-Forwarded-For IP to be rejected")
	}

	t.Setenv("INGEST_ADMIN_TOKEN", "super-secret-token")
	if s.isIngestAuthorized(localReq) {
		t.Fatalf("expected missing Bearer token to be rejected when INGEST_ADMIN_TOKEN is set")
	}
	authed := httptest.NewRequest(http.MethodPost, "/api/ingest", nil)
	authed.Header.Set("Authorization", "Bearer super-secret-token")
	if !s.isIngestAuthorized(authed) {
		t.Fatalf("expected valid Bearer token to be authorized")
	}
}

func TestAccessGateSigningAndMiddleware(t *testing.T) {
	key := []byte("0123456789abcdef0123456789abcdef")
	now := time.Now()
	tok := signAccessSession(key, 42, now.Add(time.Hour))
	if id, ok := verifyAccessSessionToken(key, tok, now); !ok || id != 42 {
		t.Fatalf("expected valid token id=42, got id=%d ok=%v", id, ok)
	}
	if _, ok := verifyAccessSessionToken(key, tok+"x", now); ok {
		t.Fatalf("expected tampered token to fail")
	}
	if _, ok := verifyAccessSessionToken(key, tok, now.Add(2*time.Hour)); ok {
		t.Fatalf("expected expired token to fail")
	}

	s := &Server{
		accessGateHosts:      parseHostSet("public.example.com"),
		internalAllowedHosts: parseHostSet("internal.local,admin.example.com"),
		accessSigningKey:     key,
	}
	okHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	wrapped := s.accessGateMiddleware(okHandler)

	// 1. Public host without session cookie: /api/overview -> 401, /api/admin -> 403, /api/ingest -> 403, / -> 200
	for _, tc := range []struct {
		path string
		want int
	}{
		{"/api/overview", http.StatusUnauthorized},
		{"/api/admin/access-codes", http.StatusForbidden},
		{"/api/ingest", http.StatusForbidden},
		{"/metrics", http.StatusForbidden},
		{"/api/auth/status", http.StatusOK},
		{"/", http.StatusOK},
	} {
		req := httptest.NewRequest(http.MethodGet, tc.path, nil)
		req.Host = "public.example.com"
		rec := httptest.NewRecorder()
		wrapped.ServeHTTP(rec, req)
		if rec.Code != tc.want {
			t.Fatalf("public unauth %s: want %d got %d", tc.path, tc.want, rec.Code)
		}
	}

	// 1b. Unknown host fails CLOSED when internalAllowedHosts is set
	reqUnknown := httptest.NewRequest(http.MethodGet, "/api/overview", nil)
	reqUnknown.Host = "unknown-cname.example.com"
	recUnknown := httptest.NewRecorder()
	wrapped.ServeHTTP(recUnknown, reqUnknown)
	if recUnknown.Code != http.StatusUnauthorized {
		t.Fatalf("unknown host should fail closed (401), got %d", recUnknown.Code)
	}

	// 2. Fail-closed when pool is nil (even with signed cookie, revocation cannot be verified)
	reqAuthed := httptest.NewRequest(http.MethodGet, "/api/overview", nil)
	reqAuthed.Host = "public.example.com"
	reqAuthed.AddCookie(&http.Cookie{Name: accessCookieName, Value: tok})
	recAuthed := httptest.NewRecorder()
	wrapped.ServeHTTP(recAuthed, reqAuthed)
	if recAuthed.Code != http.StatusUnauthorized {
		t.Fatalf("expected fail-closed 401 when pool is nil, got %d", recAuthed.Code)
	}

	reqPubAdmin := httptest.NewRequest(http.MethodGet, "/api/admin/access-codes", nil)
	reqPubAdmin.Host = "public.example.com"
	reqPubAdmin.AddCookie(&http.Cookie{Name: accessCookieName, Value: tok})
	recPubAdmin := httptest.NewRecorder()
	wrapped.ServeHTTP(recPubAdmin, reqPubAdmin)
	if recPubAdmin.Code != http.StatusForbidden {
		t.Fatalf("public authed /api/admin: want 403 got %d", recPubAdmin.Code)
	}

	// 3. Internal allowlisted host without cookie: bypasses gate cleanly
	reqInt := httptest.NewRequest(http.MethodGet, "/api/overview", nil)
	reqInt.Host = "internal.local"
	recInt := httptest.NewRecorder()
	wrapped.ServeHTTP(recInt, reqInt)
	if recInt.Code != http.StatusOK {
		t.Fatalf("internal /api/overview: want 200 got %d", recInt.Code)
	}

	// 4. Cloudflare Access cryptographic JWT verification (raw email header is NEVER trusted)
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	s.cfVerifier = &cfAccessVerifier{
		teamDomain: "https://team.cloudflareaccess.com",
		aud:        "test-aud-1234",
		keys:       map[string]*rsa.PublicKey{"kid-1": &priv.PublicKey},
		fetchedAt:  time.Now(),
	}
	s.adminAllowedEmails = parseAllowedEmails("owner@example.com")

	signCFJWT := func(email, aud string, exp int64) string {
		h, _ := json.Marshal(cfJWTHeader{Alg: "RS256", Kid: "kid-1"})
		c, _ := json.Marshal(cfJWTClaims{
			Aud:   []string{aud},
			Email: email,
			Iss:   "https://team.cloudflareaccess.com",
			Exp:   exp,
		})
		inp := base64.RawURLEncoding.EncodeToString(h) + "." + base64.RawURLEncoding.EncodeToString(c)
		d := sha256.Sum256([]byte(inp))
		sig, _ := rsa.SignPKCS1v15(rand.Reader, priv, crypto.SHA256, d[:])
		return inp + "." + base64.RawURLEncoding.EncodeToString(sig)
	}

	// 4a. Spoofed Cf-Access-Authenticated-User-Email without valid JWT MUST be rejected
	spoofReq := httptest.NewRequest(http.MethodGet, "/api/admin/access-codes", nil)
	spoofReq.Host = "admin.example.com"
	spoofReq.RemoteAddr = "10.42.0.5:1234"
	spoofReq.Header.Set("CF-Ray", "abc-SJC")
	spoofReq.Header.Set("Cf-Access-Authenticated-User-Email", "owner@example.com")
	if s.isAdminAllowed(spoofReq) {
		t.Fatalf("expected raw Cf-Access-Authenticated-User-Email without valid JWT to be rejected")
	}

	// 4b. Valid RS256 Cloudflare Access JWT with allowlisted email is authorized
	validJWT := signCFJWT("owner@example.com", "test-aud-1234", time.Now().Add(time.Hour).Unix())
	ssoReq := httptest.NewRequest(http.MethodGet, "/api/admin/access-codes", nil)
	ssoReq.Host = "admin.example.com"
	ssoReq.RemoteAddr = "10.42.0.5:1234"
	ssoReq.Header.Set("CF-Ray", "abc-SJC")
	ssoReq.Header.Set("Cf-Access-Jwt-Assertion", validJWT)
	if !s.isAdminAllowed(ssoReq) {
		t.Fatalf("expected cryptographically verified CF Access JWT with allowlisted email to be authorized")
	}

	// 4c. Valid JWT with wrong email or wrong AUD or expired MUST be rejected
	for name, tok := range map[string]string{
		"wrong-email": signCFJWT("stranger@example.com", "test-aud-1234", time.Now().Add(time.Hour).Unix()),
		"wrong-aud":   signCFJWT("owner@example.com", "other-aud", time.Now().Add(time.Hour).Unix()),
		"expired":     signCFJWT("owner@example.com", "test-aud-1234", time.Now().Add(-time.Hour).Unix()),
		"tampered":    validJWT + "x",
	} {
		r := httptest.NewRequest(http.MethodGet, "/api/admin/access-codes", nil)
		r.Host = "admin.example.com"
		r.RemoteAddr = "10.42.0.5:1234"
		r.Header.Set("CF-Ray", "abc-SJC")
		r.Header.Set("Cf-Access-Jwt-Assertion", tok)
		if s.isAdminAllowed(r) {
			t.Fatalf("expected %s JWT to be rejected", name)
		}
	}

	// 4d. Public gated host NEVER allows admin even with valid JWT
	ssoOnPublic := httptest.NewRequest(http.MethodGet, "/api/admin/access-codes", nil)
	ssoOnPublic.Host = "public.example.com"
	ssoOnPublic.RemoteAddr = "10.42.0.5:1234"
	ssoOnPublic.Header.Set("CF-Ray", "abc-SJC")
	ssoOnPublic.Header.Set("Cf-Access-Jwt-Assertion", validJWT)
	if s.isAdminAllowed(ssoOnPublic) {
		t.Fatalf("expected public gated host to never allow admin")
	}
}

func TestSecurityHeadersCSRFAndCacheControl(t *testing.T) {
	s := &Server{
		accessGateHosts:      parseHostSet("public.example.com"),
		internalAllowedHosts: parseHostSet("internal.local"),
	}
	okHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	// 1. Security headers emitted on every response
	secH := securityHeadersMiddleware(okHandler)
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = "10.42.0.5:1234"
	req.Header.Set("X-Forwarded-Proto", "https")
	rec := httptest.NewRecorder()
	secH.ServeHTTP(rec, req)
	for _, hdr := range []string{"Content-Security-Policy", "X-Frame-Options", "X-Content-Type-Options", "Referrer-Policy", "Strict-Transport-Security"} {
		if rec.Header().Get(hdr) == "" {
			t.Fatalf("missing security header %s", hdr)
		}
	}

	// 2. CSRF protection blocks cross-site POST and text/plain POST to admin endpoints
	csrfH := s.csrfProtectionMiddleware(okHandler)
	badCrossSite := httptest.NewRequest(http.MethodPost, "/api/admin/access-codes", strings.NewReader(`{"code":"ATTACKER123"}`))
	badCrossSite.Host = "internal.local"
	badCrossSite.Header.Set("Origin", "https://evil.example")
	badCrossSite.Header.Set("Content-Type", "application/json")
	badCrossSite.Header.Set("X-Requested-With", "fetch")
	recCS := httptest.NewRecorder()
	csrfH.ServeHTTP(recCS, badCrossSite)
	if recCS.Code != http.StatusForbidden {
		t.Fatalf("expected cross-origin POST to be blocked with 403, got %d", recCS.Code)
	}

	badPlain := httptest.NewRequest(http.MethodPost, "/api/admin/access-codes", strings.NewReader(`{"code":"ATTACKER123"}`))
	badPlain.Host = "internal.local"
	badPlain.Header.Set("Content-Type", "text/plain")
	badPlain.Header.Set("X-Requested-With", "fetch")
	recPlain := httptest.NewRecorder()
	csrfH.ServeHTTP(recPlain, badPlain)
	if recPlain.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("expected text/plain POST to be rejected with 415, got %d", recPlain.Code)
	}

	// 3. Cache-Control is ALWAYS private on public gated host
	pubReq := httptest.NewRequest(http.MethodGet, "/api/overview", nil)
	pubReq.Host = "public.example.com"
	if cc := s.cacheControl(pubReq, 86400, 0); !strings.HasPrefix(cc, "private,") {
		t.Fatalf("expected private Cache-Control on public gated host, got %q", cc)
	}
}

func TestLoginBruteForceGuard(t *testing.T) {
	g := newLoginBruteForceGuard()
	ip := "203.0.113.55"
	for i := 1; i <= 4; i++ {
		locked, _, _ := g.recordFailure(ip)
		if locked {
			t.Fatalf("expected no lockout on attempt %d", i)
		}
		if ok, _, _ := g.check(ip); !ok {
			t.Fatalf("expected allowed before 5th failure")
		}
	}
	locked, dur, n := g.recordFailure(ip)
	if !locked || dur != 5*time.Minute || n != 5 {
		t.Fatalf("expected 5m lockout on 5th failure, got locked=%v dur=%v n=%d", locked, dur, n)
	}
	if ok, retry, _ := g.check(ip); ok || retry <= 0 {
		t.Fatalf("expected IP locked out with positive retryAfter, got ok=%v retry=%d", ok, retry)
	}
	if lockedIPs, _ := g.stats(); lockedIPs != 1 {
		t.Fatalf("expected 1 locked IP, got %d", lockedIPs)
	}
	g.recordSuccess(ip)
	if ok, _, _ := g.check(ip); !ok {
		t.Fatalf("expected lockout cleared on successful login")
	}
}
