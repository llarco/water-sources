package server

import (
	"compress/gzip"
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
		accessGateHosts:  parseAccessGateHosts("public.example.com"),
		accessSigningKey: key,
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

	// 2. Public host WITH valid cookie: /api/overview -> 200, /api/admin still -> 403
	reqAuthed := httptest.NewRequest(http.MethodGet, "/api/overview", nil)
	reqAuthed.Host = "public.example.com"
	reqAuthed.AddCookie(&http.Cookie{Name: accessCookieName, Value: tok})
	recAuthed := httptest.NewRecorder()
	wrapped.ServeHTTP(recAuthed, reqAuthed)
	if recAuthed.Code != http.StatusOK {
		t.Fatalf("public authed /api/overview: want 200 got %d", recAuthed.Code)
	}

	reqPubAdmin := httptest.NewRequest(http.MethodGet, "/api/admin/access-codes", nil)
	reqPubAdmin.Host = "public.example.com"
	reqPubAdmin.AddCookie(&http.Cookie{Name: accessCookieName, Value: tok})
	recPubAdmin := httptest.NewRecorder()
	wrapped.ServeHTTP(recPubAdmin, reqPubAdmin)
	if recPubAdmin.Code != http.StatusForbidden {
		t.Fatalf("public authed /api/admin: want 403 got %d", recPubAdmin.Code)
	}

	// 3. Internal host without cookie: bypasses gate cleanly
	reqInt := httptest.NewRequest(http.MethodGet, "/api/overview", nil)
	reqInt.Host = "internal.local"
	recInt := httptest.NewRecorder()
	wrapped.ServeHTTP(recInt, reqInt)
	if recInt.Code != http.StatusOK {
		t.Fatalf("internal /api/overview: want 200 got %d", recInt.Code)
	}

	// 4. SSO-protected admin host allows configured email, rejects other emails, and never allows public host
	s.adminAllowedEmails = parseAllowedEmails("owner@example.com")
	ssoReq := httptest.NewRequest(http.MethodGet, "/api/admin/access-codes", nil)
	ssoReq.Host = "admin.example.com"
	ssoReq.RemoteAddr = "198.51.100.10:1234"
	ssoReq.Header.Set("Cf-Access-Authenticated-User-Email", "owner@example.com")
	if !s.isAdminAllowed(ssoReq) {
		t.Fatalf("expected configured SSO email on non-gated host to be adminAllowed")
	}
	ssoOther := httptest.NewRequest(http.MethodGet, "/api/admin/access-codes", nil)
	ssoOther.Host = "admin.example.com"
	ssoOther.RemoteAddr = "198.51.100.10:1234"
	ssoOther.Header.Set("Cf-Access-Authenticated-User-Email", "stranger@example.com")
	if s.isAdminAllowed(ssoOther) {
		t.Fatalf("expected non-allowlisted SSO email to be rejected")
	}
	ssoOnPublic := httptest.NewRequest(http.MethodGet, "/api/admin/access-codes", nil)
	ssoOnPublic.Host = "public.example.com"
	ssoOnPublic.Header.Set("Cf-Access-Authenticated-User-Email", "owner@example.com")
	if s.isAdminAllowed(ssoOnPublic) {
		t.Fatalf("expected public gated host to never allow admin even with email header")
	}
}
