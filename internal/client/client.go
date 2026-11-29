// Package client is a small HTTP client for the Barracuda Web Application
// Firewall REST API v3.x (token login, Basic auth with the token, JSON bodies).
package client

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// Config configures a Client.
type Config struct {
	Scheme     string // "https" (default) or "http"
	Host       string
	Port       int // default 8443 for https, 8000 for http
	Username   string
	Password   string
	APIVersion string // default "v3.2"
	Insecure   bool   // skip TLS verification
	CACertPEM  string // optional extra CA bundle
	Timeout    time.Duration
	// RetryWait is the base backoff between retries (default 500ms).
	RetryWait time.Duration
}

// Client talks to one WAF. It is safe for concurrent use; write requests are
// serialized because the WAF is not designed for parallel configuration changes.
type Client struct {
	cfg  Config
	base string
	http *http.Client

	tokenMu sync.Mutex
	token   string

	writeMu sync.Mutex
}

// APIError is returned for non-2xx responses.
type APIError struct {
	Method  string
	Path    string
	Status  int
	Message string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("barracuda waf: %s %s: HTTP %d: %s", e.Method, e.Path, e.Status, e.Message)
}

// IsNotFound reports whether err is an HTTP 404 from the WAF.
func IsNotFound(err error) bool {
	var ae *APIError
	return errors.As(err, &ae) && ae.Status == http.StatusNotFound
}

// New validates cfg and builds a Client. It does not contact the WAF.
func New(cfg Config) (*Client, error) {
	if cfg.Host == "" {
		return nil, errors.New("host is required")
	}
	if cfg.Username == "" || cfg.Password == "" {
		return nil, errors.New("username and password are required")
	}
	if cfg.Scheme == "" {
		cfg.Scheme = "https"
	}
	if cfg.Scheme != "http" && cfg.Scheme != "https" {
		return nil, fmt.Errorf("unsupported scheme %q", cfg.Scheme)
	}
	if cfg.Port == 0 {
		if cfg.Scheme == "https" {
			cfg.Port = 8443
		} else {
			cfg.Port = 8000
		}
	}
	if cfg.APIVersion == "" {
		cfg.APIVersion = "v3.2"
	}
	if cfg.Timeout == 0 {
		cfg.Timeout = 180 * time.Second
	}
	if cfg.RetryWait == 0 {
		cfg.RetryWait = 500 * time.Millisecond
	}
	tlsCfg := &tls.Config{InsecureSkipVerify: cfg.Insecure, MinVersion: tls.VersionTLS12} //nolint:gosec // opt-in, documented
	if cfg.CACertPEM != "" {
		pool, err := x509.SystemCertPool()
		if err != nil || pool == nil {
			pool = x509.NewCertPool()
		}
		if !pool.AppendCertsFromPEM([]byte(cfg.CACertPEM)) {
			return nil, errors.New("ca_cert contains no valid PEM certificate")
		}
		tlsCfg.RootCAs = pool
	}
	return &Client{
		cfg:  cfg,
		base: fmt.Sprintf("%s://%s/restapi/%s", cfg.Scheme, net.JoinHostPort(cfg.Host, fmt.Sprint(cfg.Port)), cfg.APIVersion),
		http: &http.Client{Timeout: cfg.Timeout, Transport: &http.Transport{TLSClientConfig: tlsCfg, Proxy: http.ProxyFromEnvironment}},
	}, nil
}

// EscapePath escapes each segment of a "/a/b c/d" style path.
func EscapePath(p string) string {
	parts := strings.Split(p, "/")
	for i, s := range parts {
		parts[i] = url.PathEscape(s)
	}
	return strings.Join(parts, "/")
}

// Do performs a request against an API path such as "/services/app1" and decodes
// a JSON object response (nil for empty bodies). body may be nil.
func (c *Client) Do(ctx context.Context, method, path string, body map[string]any) (map[string]any, error) {
	if method != http.MethodGet {
		c.writeMu.Lock()
		defer c.writeMu.Unlock()
	}
	var payload []byte
	if body != nil {
		var err error
		if payload, err = json.Marshal(body); err != nil {
			return nil, fmt.Errorf("encoding request: %w", err)
		}
	}
	attempts := 1
	if method == http.MethodGet {
		attempts = 3
	}
	var lastErr error
	reloggedIn := false
	for i := 0; i < attempts; i++ {
		if i > 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(c.cfg.RetryWait * time.Duration(1<<(i-1))):
			}
		}
		out, status, err := c.once(ctx, method, path, payload)
		if status == http.StatusUnauthorized && !reloggedIn {
			reloggedIn = true
			c.invalidate()
			i-- // re-login does not consume a retry
			continue
		}
		if err == nil {
			return out, nil
		}
		lastErr = err
		var ae *APIError
		retryable := !errors.As(err, &ae) || ae.Status == http.StatusBadGateway || ae.Status == http.StatusServiceUnavailable
		if !retryable || ctx.Err() != nil {
			return nil, err
		}
	}
	return nil, lastErr
}

func (c *Client) once(ctx context.Context, method, path string, payload []byte) (map[string]any, int, error) {
	tok, err := c.getToken(ctx)
	if err != nil {
		return nil, 0, err
	}
	var rd io.Reader
	if payload != nil {
		rd = bytes.NewReader(payload)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base+EscapePath(path), rd)
	if err != nil {
		return nil, 0, err
	}
	req.SetBasicAuth(tok, "")
	req.Header.Set("Accept", "application/json")
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	return c.finish(req, method, path)
}

func (c *Client) finish(req *http.Request, method, path string) (map[string]any, int, error) {
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, 0, fmt.Errorf("barracuda waf: %s %s: %w", method, path, err)
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
	if err != nil {
		return nil, resp.StatusCode, fmt.Errorf("barracuda waf: reading response: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return nil, resp.StatusCode, &APIError{Method: method, Path: path, Status: resp.StatusCode, Message: errorMessage(raw)}
	}
	if len(bytes.TrimSpace(raw)) == 0 {
		return nil, resp.StatusCode, nil
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, resp.StatusCode, fmt.Errorf("barracuda waf: %s %s: invalid JSON response: %w", method, path, err)
	}
	return out, resp.StatusCode, nil
}

// errorMessage extracts a human readable message from an error body. The API
// uses {"error": ...} (string or object) and sometimes {"msg": ...}; falls
// back to the raw text. It never includes request data.
func errorMessage(raw []byte) string {
	var m map[string]any
	if json.Unmarshal(raw, &m) == nil {
		for _, k := range []string{"error", "msg", "message"} {
			if v, ok := m[k]; ok {
				if s, ok := v.(string); ok {
					return s
				}
				b, _ := json.Marshal(v)
				return string(b)
			}
		}
	}
	s := strings.TrimSpace(string(raw))
	if len(s) > 500 {
		s = s[:500] + "..."
	}
	if s == "" {
		return "(empty response body)"
	}
	return s
}

func (c *Client) invalidate() {
	c.tokenMu.Lock()
	c.token = ""
	c.tokenMu.Unlock()
}

func (c *Client) getToken(ctx context.Context) (string, error) {
	c.tokenMu.Lock()
	defer c.tokenMu.Unlock()
	if c.token != "" {
		return c.token, nil
	}
	b, _ := json.Marshal(map[string]string{"username": c.cfg.Username, "password": c.cfg.Password})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+"/login", bytes.NewReader(b))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	out, _, err := c.finish(req, http.MethodPost, "/login")
	if err != nil {
		return "", fmt.Errorf("login failed: %w", err)
	}
	tok, _ := out["token"].(string)
	// The token is documented with a trailing newline escape; Basic auth needs the raw token.
	tok = strings.TrimSpace(tok)
	if tok == "" {
		return "", errors.New("login failed: response contained no token")
	}
	c.token = tok
	return tok, nil
}
