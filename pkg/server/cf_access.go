package server

import (
	"context"
	"crypto"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

// cfAccessVerifier cryptographically verifies Cloudflare Access RS256 JWTs
// (Cf-Access-Jwt-Assertion header or CF_Authorization cookie) against the team's
// public JWKS endpoint so raw identity headers are never blindly trusted.
type cfAccessVerifier struct {
	teamDomain string // e.g. https://yellow-bread-d165.cloudflareaccess.com
	aud        string
	httpClient *http.Client

	mu           sync.RWMutex
	keys         map[string]*rsa.PublicKey
	fetchedAt    time.Time
	lastRefresh  time.Time
}

func newCFAccessVerifierFromEnv() *cfAccessVerifier {
	domain := strings.TrimRight(strings.TrimSpace(os.Getenv("CF_ACCESS_TEAM_DOMAIN")), "/")
	aud := strings.TrimSpace(os.Getenv("CF_ACCESS_AUD"))
	if domain == "" || aud == "" {
		return nil
	}
	if !strings.HasPrefix(domain, "https://") {
		domain = "https://" + domain
	}
	return &cfAccessVerifier{
		teamDomain: domain,
		aud:        aud,
		httpClient: &http.Client{Timeout: 8 * time.Second},
		keys:       make(map[string]*rsa.PublicKey),
	}
}

func (v *cfAccessVerifier) enabled() bool {
	return v != nil && v.teamDomain != "" && v.aud != ""
}

func extractCFAccessJWT(r *http.Request) string {
	if h := strings.TrimSpace(r.Header.Get("Cf-Access-Jwt-Assertion")); h != "" {
		return h
	}
	if c, err := r.Cookie("CF_Authorization"); err == nil && strings.TrimSpace(c.Value) != "" {
		return strings.TrimSpace(c.Value)
	}
	return ""
}

type cfJWTHeader struct {
	Alg string `json:"alg"`
	Kid string `json:"kid"`
}

type cfJWTClaims struct {
	Aud   []string `json:"aud"`
	Email string   `json:"email"`
	Iss   string   `json:"iss"`
	Exp   int64    `json:"exp"`
	Nbf   int64    `json:"nbf"`
}

// VerifyRequest validates the Cloudflare Access JWT on r and returns the
// cryptographically verified lowercase email address.
func (v *cfAccessVerifier) VerifyRequest(r *http.Request) (string, bool) {
	if !v.enabled() {
		return "", false
	}
	raw := extractCFAccessJWT(r)
	if raw == "" {
		return "", false
	}
	email, err := v.VerifyToken(r.Context(), raw)
	if err != nil || email == "" {
		return "", false
	}
	return strings.ToLower(strings.TrimSpace(email)), true
}

func (v *cfAccessVerifier) VerifyToken(ctx context.Context, raw string) (string, error) {
	parts := strings.Split(raw, ".")
	if len(parts) != 3 {
		return "", errors.New("malformed jwt")
	}
	hdrBytes, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return "", fmt.Errorf("decode header: %w", err)
	}
	var hdr cfJWTHeader
	if err := json.Unmarshal(hdrBytes, &hdr); err != nil {
		return "", fmt.Errorf("parse header: %w", err)
	}
	if hdr.Alg != "RS256" || hdr.Kid == "" {
		return "", errors.New("unsupported jwt alg or missing kid")
	}

	pub, err := v.getPublicKey(ctx, hdr.Kid)
	if err != nil {
		return "", err
	}

	sigBytes, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return "", fmt.Errorf("decode signature: %w", err)
	}
	signingInput := parts[0] + "." + parts[1]
	digest := sha256.Sum256([]byte(signingInput))
	if err := rsa.VerifyPKCS1v15(pub, crypto.SHA256, digest[:], sigBytes); err != nil {
		return "", errors.New("invalid jwt signature")
	}

	claimsBytes, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return "", fmt.Errorf("decode claims: %w", err)
	}
	var claims cfJWTClaims
	if err := json.Unmarshal(claimsBytes, &claims); err != nil {
		return "", fmt.Errorf("parse claims: %w", err)
	}

	now := time.Now().Unix()
	const skew = 60
	if claims.Exp == 0 || now > claims.Exp+skew {
		return "", errors.New("jwt expired")
	}
	if claims.Nbf != 0 && now+skew < claims.Nbf {
		return "", errors.New("jwt not yet valid")
	}
	if strings.TrimRight(strings.TrimSpace(claims.Iss), "/") != v.teamDomain {
		return "", errors.New("jwt issuer mismatch")
	}
	audOK := false
	for _, a := range claims.Aud {
		if a == v.aud {
			audOK = true
			break
		}
	}
	if !audOK {
		return "", errors.New("jwt aud mismatch")
	}
	email := strings.ToLower(strings.TrimSpace(claims.Email))
	if email == "" {
		return "", errors.New("jwt missing email claim")
	}
	return email, nil
}

func (v *cfAccessVerifier) getPublicKey(ctx context.Context, kid string) (*rsa.PublicKey, error) {
	v.mu.RLock()
	pub := v.keys[kid]
	stale := time.Since(v.fetchedAt) > time.Hour
	v.mu.RUnlock()
	if pub != nil && !stale {
		return pub, nil
	}

	if err := v.refreshKeys(ctx, pub == nil); err != nil && pub == nil {
		return nil, err
	}
	v.mu.RLock()
	pub = v.keys[kid]
	v.mu.RUnlock()
	if pub == nil {
		return nil, errors.New("unknown jwt kid")
	}
	return pub, nil
}

func (v *cfAccessVerifier) refreshKeys(ctx context.Context, force bool) error {
	v.mu.Lock()
	if !force && time.Since(v.fetchedAt) < time.Hour {
		v.mu.Unlock()
		return nil
	}
	if time.Since(v.lastRefresh) < 15*time.Second {
		v.mu.Unlock()
		return errors.New("jwks refresh cooldown")
	}
	v.lastRefresh = time.Now()
	v.mu.Unlock()

	certsURL := v.teamDomain + "/cdn-cgi/access/certs"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, certsURL, nil)
	if err != nil {
		return err
	}
	resp, err := v.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("jwks http %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 512<<10))
	if err != nil {
		return err
	}
	var jwks struct {
		Keys []struct {
			Kid string `json:"kid"`
			Kty string `json:"kty"`
			N   string `json:"n"`
			E   string `json:"e"`
		} `json:"keys"`
	}
	if err := json.Unmarshal(body, &jwks); err != nil {
		return err
	}
	parsed := make(map[string]*rsa.PublicKey, len(jwks.Keys))
	for _, k := range jwks.Keys {
		if k.Kty != "RSA" || k.Kid == "" || k.N == "" || k.E == "" {
			continue
		}
		nBytes, err1 := base64.RawURLEncoding.DecodeString(k.N)
		eBytes, err2 := base64.RawURLEncoding.DecodeString(k.E)
		if err1 != nil || err2 != nil || len(nBytes) == 0 || len(eBytes) == 0 {
			continue
		}
		eVal := 0
		for _, b := range eBytes {
			eVal = (eVal << 8) | int(b)
		}
		if eVal <= 1 {
			continue
		}
		parsed[k.Kid] = &rsa.PublicKey{
			N: new(big.Int).SetBytes(nBytes),
			E: eVal,
		}
	}
	if len(parsed) == 0 {
		return errors.New("no valid rsa keys in jwks")
	}
	v.mu.Lock()
	v.keys = parsed
	v.fetchedAt = time.Now()
	v.mu.Unlock()
	return nil
}
