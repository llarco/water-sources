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
