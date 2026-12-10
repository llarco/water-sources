package server

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// AuditEventRecord represents one row from access_audit_events.
type AuditEventRecord struct {
	ID          int64  `json:"id"`
	CreatedAt   string `json:"createdAt"`
	EventType   string `json:"eventType"`
	Severity    string `json:"severity"`
	Host        string `json:"host"`
	Actor       string `json:"actor"`
	CodePreview string `json:"codePreview,omitempty"`
	ClientIP    string `json:"clientIp"`
	Country     string `json:"country,omitempty"`
	UserAgent   string `json:"userAgent,omitempty"`
	Path        string `json:"path,omitempty"`
	Detail      string `json:"detail,omitempty"`
}

// AuditSummary summarizes 24h & 7d security and usage metrics.
type AuditSummary struct {
	Logins24h      int `json:"logins24h"`
	Failed24h      int `json:"failed24h"`
	Blocked24h     int `json:"blocked24h"`
	Lookups24h     int `json:"lookups24h"`
	SSOVisits24h   int `json:"ssoVisits24h"`
	UniqueIPs24h   int `json:"uniqueIps24h"`
	Events7d       int `json:"events7d"`
	ActiveCodes    int `json:"activeCodes"`
	TotalCodes     int `json:"totalCodes"`
}

// AuditLogResponse is returned by GET /api/admin/audit.
type AuditLogResponse struct {
	Summary AuditSummary       `json:"summary"`
	Codes   []AccessCodeRecord `json:"codes"`
	Events  []AuditEventRecord `json:"events"`
}

func requestHost(r *http.Request) string {
	if xfh := normalizeHost(r.Header.Get("X-Forwarded-Host")); xfh != "" {
		return xfh
	}
	return normalizeHost(r.Host)
}

func summarizeUserAgent(ua string) string {
	u := strings.TrimSpace(ua)
	if u == "" {
		return ""
	}
	lower := strings.ToLower(u)
	browser := "Other"
	switch {
	case strings.Contains(lower, "edg/"):
		browser = "Edge"
	case strings.Contains(lower, "chrome/") && !strings.Contains(lower, "chromium"):
		browser = "Chrome"
	case strings.Contains(lower, "safari/") && !strings.Contains(lower, "chrome"):
		browser = "Safari"
	case strings.Contains(lower, "firefox/"):
		browser = "Firefox"
	case strings.Contains(lower, "curl/"):
		browser = "curl"
	case strings.Contains(lower, "bot") || strings.Contains(lower, "spider") || strings.Contains(lower, "crawler"):
		browser = "Bot"
	}
	osName := ""
	switch {
	case strings.Contains(lower, "iphone"):
		osName = "iPhone"
	case strings.Contains(lower, "ipad"):
		osName = "iPad"
	case strings.Contains(lower, "android"):
		osName = "Android"
	case strings.Contains(lower, "mac os x") || strings.Contains(lower, "macintosh"):
		osName = "macOS"
	case strings.Contains(lower, "windows"):
		osName = "Windows"
	case strings.Contains(lower, "linux"):
		osName = "Linux"
	}
	if osName != "" {
		return browser + " · " + osName
	}
	if len(u) > 48 {
		return browser
	}
	return u
}

func adminActorFromRequest(r *http.Request) string {
	if e := strings.TrimSpace(r.Header.Get("Cf-Access-Authenticated-User-Email")); e != "" {
		return e
	}
	return "LAN Admin"
}

func (s *Server) shouldLogDeduped(key string, window time.Duration) bool {
	s.auditDedupMu.Lock()
	defer s.auditDedupMu.Unlock()
	now := time.Now()
	if s.auditDedup == nil {
		s.auditDedup = make(map[string]time.Time, 128)
	}
	if len(s.auditDedup) > 512 {
		for k, ts := range s.auditDedup {
			if now.Sub(ts) > 15*time.Minute {
				delete(s.auditDedup, k)
			}
		}
	}
	if prev, ok := s.auditDedup[key]; ok && now.Sub(prev) < window {
		return false
	}
	s.auditDedup[key] = now
	return true
}

// recordAuditEvent persists an access/security audit record asynchronously so it never adds request latency.
func (s *Server) recordAuditEvent(eventType, severity, host, actor, codePreview, ip, country, ua, path, detail string) {
	if s.pool == nil {
		return
	}
	if len(detail) > 280 {
		detail = detail[:280]
	}
	if len(path) > 160 {
		path = path[:160]
	}
	if len(actor) > 100 {
		actor = actor[:100]
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_, _ = s.pool.Exec(ctx, `
			INSERT INTO access_audit_events (
				event_type, severity, host, actor, code_preview, client_ip, country, user_agent, path, detail
			) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
		`, eventType, severity, host, actor, codePreview, ip, country, ua, path, detail)
	}()
}

func (s *Server) recordAuditFromRequest(r *http.Request, eventType, severity, actor, codePreview, detail string) {
	s.recordAuditEvent(
		eventType,
		severity,
		requestHost(r),
		actor,
		codePreview,
		clientIP(r),
		strings.ToUpper(strings.TrimSpace(r.Header.Get("CF-IPCountry"))),
		summarizeUserAgent(r.UserAgent()),
		r.URL.Path,
		detail,
	)
}

func (s *Server) handleAdminListAudit(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if !s.isAdminAllowed(r) {
		writeError(w, http.StatusForbidden, "admin access is only allowed from the internal network")
		return
	}
	limit := 150
	if raw := strings.TrimSpace(r.URL.Query().Get("limit")); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 && n <= 500 {
			limit = n
		}
	}
	ctx := r.Context()
	resp := AuditLogResponse{
		Codes:  []AccessCodeRecord{},
		Events: []AuditEventRecord{},
	}

	_ = s.pool.QueryRow(ctx, `
		SELECT
			COUNT(*) FILTER (WHERE created_at > NOW() - INTERVAL '24 hours' AND event_type = 'login_success'),
			COUNT(*) FILTER (WHERE created_at > NOW() - INTERVAL '24 hours' AND event_type IN ('login_failed', 'login_rate_limited')),
			COUNT(*) FILTER (WHERE created_at > NOW() - INTERVAL '24 hours' AND event_type IN ('unauthorized_block', 'forbidden_block')),
			COUNT(*) FILTER (WHERE created_at > NOW() - INTERVAL '24 hours' AND event_type = 'water_lookup'),
			COUNT(*) FILTER (WHERE created_at > NOW() - INTERVAL '24 hours' AND event_type = 'sso_access'),
			COUNT(DISTINCT client_ip) FILTER (WHERE created_at > NOW() - INTERVAL '24 hours' AND client_ip <> '' AND event_type NOT IN ('code_created','code_revoked','code_enabled','code_deleted')),
			COUNT(*) FILTER (WHERE created_at > NOW() - INTERVAL '7 days')
		FROM access_audit_events
	`).Scan(
		&resp.Summary.Logins24h,
		&resp.Summary.Failed24h,
		&resp.Summary.Blocked24h,
		&resp.Summary.Lookups24h,
		&resp.Summary.SSOVisits24h,
		&resp.Summary.UniqueIPs24h,
		&resp.Summary.Events7d,
	)

	if rows, err := s.pool.Query(ctx, `
		SELECT id, label, code_preview, enabled, expires_at, use_count, last_used_at, created_at
		FROM access_codes
		ORDER BY created_at DESC, id DESC
	`); err == nil {
		now := time.Now()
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
				resp.Summary.TotalCodes++
				if rec.Enabled && (expAt == nil || expAt.After(now)) {
					resp.Summary.ActiveCodes++
				}
				resp.Codes = append(resp.Codes, rec)
			}
		}
		rows.Close()
	}

	if rows, err := s.pool.Query(ctx, `
		SELECT id, created_at, event_type, severity, host, actor, code_preview,
			client_ip, country, user_agent, path, detail
		FROM access_audit_events
		ORDER BY id DESC
		LIMIT $1
	`, limit); err == nil {
		for rows.Next() {
			var ev AuditEventRecord
			var createdAt time.Time
			if rows.Scan(&ev.ID, &createdAt, &ev.EventType, &ev.Severity, &ev.Host, &ev.Actor,
				&ev.CodePreview, &ev.ClientIP, &ev.Country, &ev.UserAgent, &ev.Path, &ev.Detail) == nil {
				ev.CreatedAt = createdAt.UTC().Format(time.RFC3339)
				resp.Events = append(resp.Events, ev)
			}
		}
		rows.Close()
	}

	writeJSON(w, http.StatusOK, resp)
}

// handleAdminIngestAudit accepts internal audit events from companion services on the cluster
// (e.g. SSO login / portal access events) so all security events live in one persistent table.
func (s *Server) handleAdminIngestAudit(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if !s.isAdminAllowed(r) {
		writeError(w, http.StatusForbidden, "admin access is only allowed from the internal network")
		return
	}
	var req struct {
		EventType   string `json:"eventType"`
		Severity    string `json:"severity"`
		Host        string `json:"host"`
		Actor       string `json:"actor"`
		CodePreview string `json:"codePreview"`
		ClientIP    string `json:"clientIp"`
		Country     string `json:"country"`
		UserAgent   string `json:"userAgent"`
		Path        string `json:"path"`
		Detail      string `json:"detail"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}
	if strings.TrimSpace(req.EventType) == "" {
		writeError(w, http.StatusBadRequest, "eventType required")
		return
	}
	sev := strings.TrimSpace(req.Severity)
	if sev == "" {
		sev = "info"
	}
	s.recordAuditEvent(
		strings.TrimSpace(req.EventType),
		sev,
		strings.TrimSpace(req.Host),
		strings.TrimSpace(req.Actor),
		strings.TrimSpace(req.CodePreview),
		strings.TrimSpace(req.ClientIP),
		strings.ToUpper(strings.TrimSpace(req.Country)),
		summarizeUserAgent(req.UserAgent),
		strings.TrimSpace(req.Path),
		strings.TrimSpace(req.Detail),
	)
	writeJSON(w, http.StatusAccepted, map[string]bool{"ok": true})
}
