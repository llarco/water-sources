package server

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

// cachedPayload holds pre-serialized JSON alongside its pre-gzipped bytes and ETag
// so hot endpoints serve directly from RAM with zero per-request JSON or gzip CPU.
type cachedPayload struct {
	raw       []byte
	gzipped   []byte
	etag      string
	builtAt   time.Time
	expiresAt time.Time
}

func buildCachedPayload(v any, ttl time.Duration) (*cachedPayload, error) {
	raw, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	var gzBuf bytes.Buffer
	gw, err := gzip.NewWriterLevel(&gzBuf, gzip.DefaultCompression)
	if err != nil {
		return nil, err
	}
	if _, err := gw.Write(raw); err != nil {
		_ = gw.Close()
		return nil, err
	}
	if err := gw.Close(); err != nil {
		return nil, err
	}
	sum := sha256.Sum256(raw)
	now := time.Now()
	return &cachedPayload{
		raw:       raw,
		gzipped:   gzBuf.Bytes(),
		etag:      `W/"` + hex.EncodeToString(sum[:8]) + `"`,
		builtAt:   now,
		expiresAt: now.Add(ttl),
	}, nil
}

func acceptsGzip(r *http.Request) bool {
	return strings.Contains(strings.ToLower(r.Header.Get("Accept-Encoding")), "gzip")
}

func serveCachedJSON(w http.ResponseWriter, r *http.Request, p *cachedPayload, cacheControl string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Vary", "Accept-Encoding")
	if p.etag != "" {
		w.Header().Set("ETag", p.etag)
	}
	if cacheControl != "" {
		w.Header().Set("Cache-Control", cacheControl)
	}
	if p.etag != "" && matchIfNoneMatch(r.Header.Get("If-None-Match"), p.etag) {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	if acceptsGzip(r) && len(p.gzipped) > 0 {
		w.Header().Set("Content-Encoding", "gzip")
		w.Header().Set("Content-Length", strconv.Itoa(len(p.gzipped)))
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(p.gzipped)
		return
	}
	w.Header().Set("Content-Length", strconv.Itoa(len(p.raw)))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(p.raw)
}

func matchIfNoneMatch(headerVal, etag string) bool {
	if headerVal == "" || etag == "" {
		return false
	}
	if strings.TrimSpace(headerVal) == "*" {
		return true
	}
	norm := strings.TrimPrefix(strings.TrimSpace(etag), "W/")
	for _, part := range strings.Split(headerVal, ",") {
		cand := strings.TrimPrefix(strings.TrimSpace(part), "W/")
		if cand == norm {
			return true
		}
	}
	return false
}

// ttlPayloadCache is a small concurrency-safe bounded TTL cache of pre-compressed responses.
type ttlPayloadCache struct {
	mu      sync.RWMutex
	maxSize int
	items   map[string]*cachedPayload
}

func newTTLPayloadCache(maxSize int) *ttlPayloadCache {
	return &ttlPayloadCache{
		maxSize: maxSize,
		items:   make(map[string]*cachedPayload, maxSize),
	}
}

func (c *ttlPayloadCache) get(key string) *cachedPayload {
	c.mu.RLock()
	p, ok := c.items[key]
	c.mu.RUnlock()
	if !ok || p == nil || time.Now().After(p.expiresAt) {
		return nil
	}
	return p
}

func (c *ttlPayloadCache) set(key string, p *cachedPayload) {
	if p == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	now := time.Now()
	if len(c.items) >= c.maxSize {
		// Evict expired items first, then oldest entry if still full.
		var oldestKey string
		var oldestTime time.Time
		for k, v := range c.items {
			if now.After(v.expiresAt) {
				delete(c.items, k)
				continue
			}
			if oldestKey == "" || v.builtAt.Before(oldestTime) {
				oldestKey = k
				oldestTime = v.builtAt
			}
		}
		if len(c.items) >= c.maxSize && oldestKey != "" {
			delete(c.items, oldestKey)
		}
	}
	c.items[key] = p
}

func (c *ttlPayloadCache) clear() {
	c.mu.Lock()
	c.items = make(map[string]*cachedPayload, c.maxSize)
	c.mu.Unlock()
}

// --- Streaming Gzip Middleware for uncached JSON, JS, CSS, HTML, SVG ---

var gzipWriterPool = sync.Pool{
	New: func() any {
		gw, _ := gzip.NewWriterLevel(io.Discard, gzip.DefaultCompression)
		return gw
	},
}

type gzipResponseWriter struct {
	http.ResponseWriter
	gw          *gzip.Writer
	wroteHeader bool
	useGzip     bool
}

func isCompressibleContentType(ct string) bool {
	ct = strings.ToLower(ct)
	return strings.HasPrefix(ct, "application/json") ||
		strings.HasPrefix(ct, "application/javascript") ||
		strings.HasPrefix(ct, "text/") ||
		strings.HasPrefix(ct, "image/svg+xml")
}

func (g *gzipResponseWriter) decideCompression() {
	if g.wroteHeader {
		return
	}
	g.wroteHeader = true
	// If handler already compressed (e.g. serveCachedJSON), pass through untouched.
	if g.Header().Get("Content-Encoding") != "" {
		g.useGzip = false
		return
	}
	ct := g.Header().Get("Content-Type")
	if ct != "" && !isCompressibleContentType(ct) {
		g.useGzip = false
		return
	}
	g.useGzip = true
	g.Header().Del("Content-Length")
	g.Header().Set("Content-Encoding", "gzip")
	g.Header().Add("Vary", "Accept-Encoding")
	gw := gzipWriterPool.Get().(*gzip.Writer)
	gw.Reset(g.ResponseWriter)
	g.gw = gw
}

func (g *gzipResponseWriter) WriteHeader(statusCode int) {
	if statusCode == http.StatusNotModified || statusCode == http.StatusNoContent {
		g.wroteHeader = true
		g.useGzip = false
		g.ResponseWriter.WriteHeader(statusCode)
		return
	}
	g.decideCompression()
	g.ResponseWriter.WriteHeader(statusCode)
}

func (g *gzipResponseWriter) Write(b []byte) (int, error) {
	if !g.wroteHeader {
		if g.Header().Get("Content-Type") == "" {
			g.Header().Set("Content-Type", http.DetectContentType(b))
		}
		g.decideCompression()
	}
	if g.useGzip && g.gw != nil {
		return g.gw.Write(b)
	}
	return g.ResponseWriter.Write(b)
}

func (g *gzipResponseWriter) close() {
	if g.gw != nil {
		_ = g.gw.Close()
		g.gw.Reset(io.Discard)
		gzipWriterPool.Put(g.gw)
		g.gw = nil
	}
}

func gzipMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !acceptsGzip(r) || r.Method == http.MethodHead {
			next.ServeHTTP(w, r)
			return
		}
		grw := &gzipResponseWriter{ResponseWriter: w}
		defer grw.close()
		next.ServeHTTP(grw, r)
	})
}
