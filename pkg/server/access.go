package server

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math/big"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

const (
	accessCookieName = "water_access_session"
	accessSessionTTL = 7 * 24 * time.Hour
)

// AccessCodeRecord is the non-secret representation returned by the internal admin API.
type AccessCodeRecord struct {
	ID          int     `json:"id"`
	Label       string  `json:"label"`
	CodePreview string  `json:"codePreview"`
	Enabled     bool    `json:"enabled"`
	ExpiresAt   *string `json:"expiresAt,omitempty"`
	UseCount    int     `json:"useCount"`
	LastUsedAt  *string `json:"lastUsedAt,omitempty"`
	CreatedAt   string  `json:"createdAt"`
}

// AuthStatusResponse reports whether the current request host requires a guest access code.
type AuthStatusResponse struct {
	Gated         bool   `json:"gated"`
	Authenticated bool   `json:"authenticated"`
	PublicMode    bool   `json:"publicMode"`
	AdminAllowed  bool   `json:"adminAllowed"`
	Label         string `json:"label,omitempty"`
}

func parseAccessGateHosts(raw string) map[string]bool {
	out := make(map[string]bool)
	for _, part := range strings.Split(raw, ",") {
		h := normalizeHost(part)
		if h != "" {
			out[h] = true
		}
	}
	return out
}

func normalizeHost(raw string) string {
	h := strings.TrimSpace(strings.ToLower(raw))
	if h == "" {
		return ""
	}
	if idx := strings.Index(h, ","); idx >= 0 {
		h = strings.TrimSpace(h[:idx])
	}
	if hostOnly, _, err := net.SplitHostPort(h); err == nil {
		h = hostOnly
	}
	return strings.TrimSuffix(h, ".")
}

func (s *Server) isPublicGatedRequest(r *http.Request) bool {
	if len(s.accessGateHosts) == 0 {
		return false
	}
	if xfh := normalizeHost(r.Header.Get("X-Forwarded-Host")); xfh != "" && s.accessGateHosts[xfh] {
		return true
	}
	if h := normalizeHost(r.Host); h != "" && s.accessGateHosts[h] {
		return true
	}
	return false
}

func parseAllowedEmails(raw string) map[string]bool {
	out := make(map[string]bool)
	for _, part := range strings.Split(raw, ",") {
		e := strings.ToLower(strings.TrimSpace(part))
		if e != "" {
			out[e] = true
		}
	}
	return out
}

func (s *Server) isAdminAllowed(r *http.Request) bool {
	if s.isPublicGatedRequest(r) {
		return false
	}
	if s.isIngestAuthorized(r) {
		return true
	}
	// Support SSO-authenticated remote admin hosts (e.g. behind Cloudflare Access) when explicitly configured.
	if len(s.adminAllowedEmails) > 0 {
		cfEmail := strings.ToLower(strings.TrimSpace(r.Header.Get("Cf-Access-Authenticated-User-Email")))
		if cfEmail != "" && s.adminAllowedEmails[cfEmail] {
			return true
		}
	}
	return false
}

func (s *Server) getSessionSigningKey(ctx context.Context) []byte {
	s.accessKeyMu.Lock()
	defer s.accessKeyMu.Unlock()
	if len(s.accessSigningKey) > 0 {
		return s.accessSigningKey
	}
	if envSecret := strings.TrimSpace(os.Getenv("ACCESS_SESSION_SECRET")); envSecret != "" {
		sum := sha256.Sum256([]byte(envSecret))
		s.accessSigningKey = sum[:]
		return s.accessSigningKey
	}
	if s.pool != nil {
		var hexVal string
		err := s.pool.QueryRow(ctx, `SELECT value FROM app_settings WHERE key = 'access_session_key'`).Scan(&hexVal)
		if err == nil && len(hexVal) >= 64 {
			if decoded, derr := hex.DecodeString(hexVal); derr == nil && len(decoded) >= 32 {
				s.accessSigningKey = decoded
				return s.accessSigningKey
			}
		}
		buf := make([]byte, 32)
		_, _ = rand.Read(buf)
		hexVal = hex.EncodeToString(buf)
		_, _ = s.pool.Exec(ctx, `
			INSERT INTO app_settings (key, value, updated_at)
			VALUES ('access_session_key', $1, NOW())
			ON CONFLICT (key) DO NOTHING
		`, hexVal)
		// Re-read in case another replica won the race
		if err := s.pool.QueryRow(ctx, `SELECT value FROM app_settings WHERE key = 'access_session_key'`).Scan(&hexVal); err == nil {
			if decoded, derr := hex.DecodeString(hexVal); derr == nil && len(decoded) >= 32 {
				s.accessSigningKey = decoded
				return s.accessSigningKey
			}
		}
		s.accessSigningKey = buf
		return s.accessSigningKey
	}
	buf := make([]byte, 32)
	_, _ = rand.Read(buf)
	s.accessSigningKey = buf
	return s.accessSigningKey
}

func normalizeAccessCode(raw string) string {
	// Trim spaces and uppercase so users can type codes easily on mobile keyboards.
	return strings.ToUpper(strings.TrimSpace(raw))
}

func hashAccessCode(code string) string {
	sum := sha256.Sum256([]byte("water-sources-access-v1:" + normalizeAccessCode(code)))
	return hex.EncodeToString(sum[:])
}

func previewAccessCode(code string) string {
	norm := normalizeAccessCode(code)
	if len(norm) <= 4 {
		return "••••"
	}
	if len(norm) <= 8 {
		return norm[:2] + "•••" + norm[len(norm)-2:]
	}
	return norm[:4] + "••••" + norm[len(norm)-4:]
}

func generateReadableCode() string {
	// Exclude ambiguous characters (0/O, 1/I/L) for easy typing on phones.
	const alphabet = "23456789ABCDEFGHJKMNPQRSTUVWXYZ"
	part := func(n int) string {
		b := make([]byte, n)
		max := big.NewInt(int64(len(alphabet)))
		for i := 0; i < n; i++ {
			v, err := rand.Int(rand.Reader, max)
			if err != nil {
				b[i] = alphabet[i%len(alphabet)]
			} else {
				b[i] = alphabet[v.Int64()]
			}
		}
		return string(b)
	}
	return fmt.Sprintf("WTR-%s-%s", part(4), part(4))
}

func signAccessSession(key []byte, codeID int, exp time.Time) string {
	payload := fmt.Sprintf("%d.%d", codeID, exp.Unix())
	mac := hmac.New(sha256.New, key)
	_, _ = mac.Write([]byte(payload))
	sig := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	return payload + "." + sig
}

func verifyAccessSessionToken(key []byte, token string, now time.Time) (int, bool) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return 0, false
	}
	codeID, err1 := strconv.Atoi(parts[0])
	expUnix, err2 := strconv.ParseInt(parts[1], 10, 64)
	if err1 != nil || err2 != nil || codeID <= 0 {
		return 0, false
	}
	if now.Unix() > expUnix {
		return 0, false
	}
	payload := parts[0] + "." + parts[1]
	mac := hmac.New(sha256.New, key)
	_, _ = mac.Write([]byte(payload))
	expected := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	if !hmac.Equal([]byte(parts[2]), []byte(expected)) {
		return 0, false
	}
	return codeID, true
}

func (s *Server) validateSessionCookie(ctx context.Context, r *http.Request) (bool, string) {
	c, err := r.Cookie(accessCookieName)
	if err != nil || strings.TrimSpace(c.Value) == "" {
		return false, ""
	}
	key := s.getSessionSigningKey(ctx)
	codeID, ok := verifyAccessSessionToken(key, c.Value, time.Now())
	if !ok {
		return false, ""
	}
	if s.pool == nil {
		return true, ""
	}
	var label string
	var enabled bool
	var expiresAt *time.Time
	err = s.pool.QueryRow(ctx, `
		SELECT label, enabled, expires_at
		FROM access_codes
		WHERE id = $1
	`, codeID).Scan(&label, &enabled, &expiresAt)
	if err != nil || !enabled {
		return false, ""
	}
	if expiresAt != nil && time.Now().After(*expiresAt) {
		return false, ""
	}
	return true, label
}

// accessGateMiddleware enforces the guest access-code gate on configured public hosts
// while strictly blocking /api/ingest, /api/admin/*, and /metrics on public hosts.
func (s *Server) accessGateMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !s.isPublicGatedRequest(r) {
			next.ServeHTTP(w, r)
			return
		}
		p := r.URL.Path
		// Never expose internal admin, ingestion, or metrics endpoints on public hosts.
		if p == "/metrics" || p == "/api/ingest" || strings.HasPrefix(p, "/api/admin") {
			s.recordAuditFromRequest(r, "forbidden_block", "alert", "Public Caller", "", "Blocked public probe to internal endpoint (403)")
			writeError(w, http.StatusForbidden, "endpoint disabled on public host")
			return
		}
		// Allow health probe, auth endpoints, and SPA static assets (React renders the gate).
		if p == "/healthz" || strings.HasPrefix(p, "/api/auth/") || !strings.HasPrefix(p, "/api/") {
			next.ServeHTTP(w, r)
			return
		}
		if ok, _ := s.validateSessionCookie(r.Context(), r); !ok {
			if s.shouldLogDeduped("401:"+clientIP(r), 60*time.Second) {
				s.recordAuditFromRequest(r, "unauthorized_block", "warn", "Unauthenticated", "", "Blocked unauthenticated API request (401)")
			}
			w.Header().Set("Cache-Control", "no-store")
			writeError(w, http.StatusUnauthorized, "access code required")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) handleAuthStatus(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	publicMode := s.isPublicGatedRequest(r)
	if !publicMode {
		writeJSON(w, http.StatusOK, AuthStatusResponse{
			Gated:         false,
			Authenticated: true,
			PublicMode:    false,
			AdminAllowed:  s.isAdminAllowed(r),
		})
		return
	}
	ok, label := s.validateSessionCookie(r.Context(), r)
	writeJSON(w, http.StatusOK, AuthStatusResponse{
		Gated:         true,
		Authenticated: ok,
		PublicMode:    true,
		AdminAllowed:  false,
		Label:         label,
	})
}

func (s *Server) handleAuthLogin(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if !s.loginLimiter.allow(clientIP(r)) {
		s.recordAuditFromRequest(r, "login_rate_limited", "alert", "Guest", "", "Rate-limited after repeated access code attempts (429)")
		writeError(w, http.StatusTooManyRequests, "too many attempts — please wait a few minutes and try again")
		return
	}
	var req struct {
		Code string `json:"code"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	norm := normalizeAccessCode(req.Code)
	if norm == "" {
		writeError(w, http.StatusBadRequest, "please enter an access code")
		return
	}
	hash := hashAccessCode(norm)

	ctx := r.Context()
	var id int
	var label, preview string
	var enabled bool
	var expiresAt *time.Time
	err := s.pool.QueryRow(ctx, `
		SELECT id, label, code_preview, enabled, expires_at
		FROM access_codes
		WHERE code_hash = $1
	`, hash).Scan(&id, &label, &preview, &enabled, &expiresAt)
	if err != nil || !enabled {
		reason := "Invalid access code"
		if err == nil && !enabled {
			reason = "Attempted revoked access code (" + label + ")"
		}
		s.recordAuditFromRequest(r, "login_failed", "warn", label, preview, reason)
		writeError(w, http.StatusUnauthorized, "invalid or revoked access code")
		return
	}
	if expiresAt != nil && time.Now().After(*expiresAt) {
		s.recordAuditFromRequest(r, "login_failed", "warn", label, preview, "Attempted expired access code")
		writeError(w, http.StatusUnauthorized, "this access code has expired")
		return
	}

	_, _ = s.pool.Exec(ctx, `
		UPDATE access_codes
		SET use_count = use_count + 1, last_used_at = NOW()
		WHERE id = $1
	`, id)
	s.recordAuditFromRequest(r, "login_success", "info", label, preview, "Unlocked public site via access code")

	exp := time.Now().Add(accessSessionTTL)
	if expiresAt != nil && expiresAt.Before(exp) {
		exp = *expiresAt
	}
	token := signAccessSession(s.getSessionSigningKey(ctx), id, exp)
	isHTTPS := r.TLS != nil ||
		strings.EqualFold(strings.TrimSpace(r.Header.Get("X-Forwarded-Proto")), "https") ||
		strings.Contains(strings.ToLower(r.Header.Get("CF-Visitor")), `"https"`)

	http.SetCookie(w, &http.Cookie{
		Name:     accessCookieName,
		Value:    token,
		Path:     "/",
		Expires:  exp,
		MaxAge:   int(time.Until(exp).Seconds()),
		HttpOnly: true,
		Secure:   isHTTPS,
		SameSite: http.SameSiteLaxMode,
	})
	writeJSON(w, http.StatusOK, AuthStatusResponse{
		Gated:         s.isPublicGatedRequest(r),
		Authenticated: true,
		PublicMode:    s.isPublicGatedRequest(r),
		AdminAllowed:  s.isAdminAllowed(r),
		Label:         label,
	})
}

func (s *Server) handleAuthLogout(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if ok, lbl := s.validateSessionCookie(r.Context(), r); ok {
		s.recordAuditFromRequest(r, "logout", "info", lbl, "", "Guest signed out")
	}
	http.SetCookie(w, &http.Cookie{
		Name:     accessCookieName,
		Value:    "",
		Path:     "/",
		Expires:  time.Unix(0, 0),
		MaxAge:   -1,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleAdminListAccessCodes(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if !s.isAdminAllowed(r) {
		writeError(w, http.StatusForbidden, "admin access is only allowed from the internal network")
		return
	}
	rows, err := s.pool.Query(r.Context(), `
		SELECT id, label, code_preview, enabled, expires_at, use_count, last_used_at, created_at
		FROM access_codes
		ORDER BY created_at DESC, id DESC
	`)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load access codes")
		return
	}
	defer rows.Close()

	codes := make([]AccessCodeRecord, 0, 16)
	for rows.Next() {
		var rec AccessCodeRecord
		var expAt, lastUsed *time.Time
		var createdAt time.Time
		if rows.Scan(&rec.ID, &rec.Label, &rec.CodePreview, &rec.Enabled, &expAt, &rec.UseCount, &lastUsed, &createdAt) == nil {
			rec.CreatedAt = createdAt.UTC().Format(time.RFC3339)
			if expAt != nil {
				sVal := expAt.UTC().Format(time.RFC3339)
				rec.ExpiresAt = &sVal
			}
			if lastUsed != nil {
				sVal := lastUsed.UTC().Format(time.RFC3339)
				rec.LastUsedAt = &sVal
			}
			codes = append(codes, rec)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"codes":       codes,
		"gatedHosts":  sortedKeys(s.accessGateHosts),
	})
}

func (s *Server) handleAdminCreateAccessCode(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if !s.isAdminAllowed(r) {
		writeError(w, http.StatusForbidden, "admin access is only allowed from the internal network")
		return
	}
	var req struct {
		Label        string `json:"label"`
		Code         string `json:"code"`
		ExpiresHours int    `json:"expiresHours"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}
	code := normalizeAccessCode(req.Code)
	if code == "" {
		code = generateReadableCode()
	}
	if len(code) < 4 || len(code) > 64 {
		writeError(w, http.StatusBadRequest, "access code must be 4–64 characters")
		return
	}
	label := strings.TrimSpace(req.Label)
	if len(label) > 80 {
		label = label[:80]
	}
	var expAt *time.Time
	if req.ExpiresHours > 0 {
		t := time.Now().Add(time.Duration(req.ExpiresHours) * time.Hour)
		expAt = &t
	}
	hash := hashAccessCode(code)
	preview := previewAccessCode(code)

	var rec AccessCodeRecord
	var dbExp *time.Time
	var createdAt time.Time
	err := s.pool.QueryRow(r.Context(), `
		INSERT INTO access_codes (label, code_hash, code_preview, enabled, expires_at)
		VALUES ($1, $2, $3, TRUE, $4)
		RETURNING id, label, code_preview, enabled, expires_at, use_count, created_at
	`, label, hash, preview, expAt).Scan(
		&rec.ID, &rec.Label, &rec.CodePreview, &rec.Enabled, &dbExp, &rec.UseCount, &createdAt,
	)
	if err != nil {
		writeError(w, http.StatusConflict, "that access code already exists")
		return
	}
	rec.CreatedAt = createdAt.UTC().Format(time.RFC3339)
	if dbExp != nil {
		sVal := dbExp.UTC().Format(time.RFC3339)
		rec.ExpiresAt = &sVal
	}
	s.recordAuditFromRequest(r, "code_created", "info", adminActorFromRequest(r), rec.CodePreview, "Created access code for "+rec.Label)
	writeJSON(w, http.StatusCreated, map[string]any{
		"code":   code,
		"record": rec,
	})
}

func (s *Server) handleAdminUpdateAccessCode(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if !s.isAdminAllowed(r) {
		writeError(w, http.StatusForbidden, "admin access is only allowed from the internal network")
		return
	}
	id, err := strconv.Atoi(strings.TrimSpace(r.PathValue("id")))
	if err != nil || id <= 0 {
		writeError(w, http.StatusBadRequest, "invalid access code id")
		return
	}
	var req struct {
		Enabled *bool   `json:"enabled"`
		Label   *string `json:"label"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}
	if req.Enabled != nil {
		var lbl, prev string
		_ = s.pool.QueryRow(r.Context(), `SELECT label, code_preview FROM access_codes WHERE id = $1`, id).Scan(&lbl, &prev)
		if _, err := s.pool.Exec(r.Context(), `UPDATE access_codes SET enabled = $2 WHERE id = $1`, id, *req.Enabled); err != nil {
			writeError(w, http.StatusInternalServerError, "update failed")
			return
		}
		if *req.Enabled {
			s.recordAuditFromRequest(r, "code_enabled", "info", adminActorFromRequest(r), prev, "Re-enabled access code "+lbl)
		} else {
			s.recordAuditFromRequest(r, "code_revoked", "warn", adminActorFromRequest(r), prev, "Revoked access code "+lbl)
		}
	}
	if req.Label != nil {
		lbl := strings.TrimSpace(*req.Label)
		if len(lbl) > 80 {
			lbl = lbl[:80]
		}
		if _, err := s.pool.Exec(r.Context(), `UPDATE access_codes SET label = $2 WHERE id = $1`, id, lbl); err != nil {
			writeError(w, http.StatusInternalServerError, "update failed")
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleAdminDeleteAccessCode(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if !s.isAdminAllowed(r) {
		writeError(w, http.StatusForbidden, "admin access is only allowed from the internal network")
		return
	}
	id, err := strconv.Atoi(strings.TrimSpace(r.PathValue("id")))
	if err != nil || id <= 0 {
		writeError(w, http.StatusBadRequest, "invalid access code id")
		return
	}
	var delLbl, delPrev string
	_ = s.pool.QueryRow(r.Context(), `SELECT label, code_preview FROM access_codes WHERE id = $1`, id).Scan(&delLbl, &delPrev)
	tag, err := s.pool.Exec(r.Context(), `DELETE FROM access_codes WHERE id = $1`, id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "delete failed")
		return
	}
	if tag.RowsAffected() == 0 {
		writeError(w, http.StatusNotFound, "access code not found")
		return
	}
	s.recordAuditFromRequest(r, "code_deleted", "warn", adminActorFromRequest(r), delPrev, "Deleted access code "+delLbl)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func sortedKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}
