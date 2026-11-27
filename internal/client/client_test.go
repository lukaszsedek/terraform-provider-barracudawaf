package client_test

import (
	"context"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/lukaszsedek/terraform-provider-barracudawaf/internal/client"
	"github.com/lukaszsedek/terraform-provider-barracudawaf/internal/mockwaf"
)

func newClient(t *testing.T, s *mockwaf.Server, mod func(*client.Config)) *client.Client {
	t.Helper()
	u, _ := url.Parse(s.URL)
	host, port, _ := net.SplitHostPort(u.Host)
	p, _ := strconv.Atoi(port)
	cfg := client.Config{Scheme: u.Scheme, Host: host, Port: p, Username: "admin", Password: "pw", RetryWait: time.Millisecond}
	if mod != nil {
		mod(&cfg)
	}
	c, err := client.New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestLoginAndCRUD(t *testing.T) {
	s := mockwaf.New("admin", "pw")
	defer s.Close()
	c := newClient(t, s, nil)
	ctx := context.Background()

	if _, err := c.Do(ctx, http.MethodPost, "/services", map[string]any{"name": "app1", "port": "80"}); err != nil {
		t.Fatal(err)
	}
	out, err := c.Do(ctx, http.MethodGet, "/services/app1", nil)
	if err != nil {
		t.Fatal(err)
	}
	if out["data"] == nil {
		t.Fatalf("missing data: %v", out)
	}
	if s.Logins != 1 {
		t.Fatalf("expected a single login, got %d", s.Logins)
	}
	if _, err := c.Do(ctx, http.MethodDelete, "/services/app1", nil); err != nil {
		t.Fatal(err)
	}
	_, err = c.Do(ctx, http.MethodGet, "/services/app1", nil)
	if !client.IsNotFound(err) {
		t.Fatalf("expected not found, got %v", err)
	}
}

func TestBadCredentials(t *testing.T) {
	s := mockwaf.New("admin", "pw")
	defer s.Close()
	c := newClient(t, s, func(c *client.Config) { c.Password = "wrong" })
	_, err := c.Do(context.Background(), http.MethodGet, "/services", nil)
	if err == nil || !contains(err.Error(), "login failed") || !contains(err.Error(), "Invalid credentials") {
		t.Fatalf("unexpected error: %v", err)
	}
	if contains(err.Error(), "wrong") {
		t.Fatal("error must not leak the password")
	}
}

func TestTokenRefreshOn401(t *testing.T) {
	s := mockwaf.New("admin", "pw")
	defer s.Close()
	c := newClient(t, s, nil)
	ctx := context.Background()
	if _, err := c.Do(ctx, http.MethodGet, "/services/x", nil); !client.IsNotFound(err) {
		t.Fatal(err)
	}
	s.ExpireTokens()
	if _, err := c.Do(ctx, http.MethodPost, "/services", map[string]any{"name": "x"}); err != nil {
		t.Fatalf("request should succeed after transparent re-login: %v", err)
	}
	if s.Logins != 2 {
		t.Fatalf("expected 2 logins, got %d", s.Logins)
	}
}

func TestGetRetriesOn503ButPostDoesNot(t *testing.T) {
	s := mockwaf.New("admin", "pw")
	defer s.Close()
	c := newClient(t, s, nil)
	ctx := context.Background()
	s.Seed("/services/a", map[string]any{"name": "a"})

	s.FailNext(503, 2)
	if _, err := c.Do(ctx, http.MethodGet, "/services/a", nil); err != nil {
		t.Fatalf("GET should retry through 503: %v", err)
	}
	s.FailNext(503, 1)
	_, err := c.Do(ctx, http.MethodPost, "/services", map[string]any{"name": "b"})
	if err == nil {
		t.Fatal("POST must not be retried")
	}
	if _, ok := s.Object("/services/b"); ok {
		t.Fatal("object must not exist after failed POST")
	}
}

func TestErrorMessageFromBody(t *testing.T) {
	s := mockwaf.New("admin", "pw")
	defer s.Close()
	c := newClient(t, s, nil)
	ctx := context.Background()
	_, _ = c.Do(ctx, http.MethodPost, "/services", map[string]any{"name": "dup"})
	_, err := c.Do(ctx, http.MethodPost, "/services", map[string]any{"name": "dup"})
	if err == nil || !contains(err.Error(), "HTTP 400") || !contains(err.Error(), "Duplicate value not allowed") {
		t.Fatalf("unexpected: %v", err)
	}
}

func TestPathEscaping(t *testing.T) {
	if got := client.EscapePath("/services/my app/servers/a%b"); got != "/services/my%20app/servers/a%25b" {
		t.Fatalf("got %q", got)
	}
}

func TestWritesAreSerialized(t *testing.T) {
	s := mockwaf.New("admin", "pw")
	defer s.Close()
	c := newClient(t, s, nil)
	var wg sync.WaitGroup
	var errs atomic.Int32
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			if _, err := c.Do(context.Background(), http.MethodPost, "/services", map[string]any{"name": "s" + strconv.Itoa(i)}); err != nil {
				errs.Add(1)
			}
		}(i)
	}
	wg.Wait()
	if errs.Load() != 0 {
		t.Fatalf("%d concurrent writes failed", errs.Load())
	}
	if s.Logins != 1 {
		t.Fatalf("concurrent requests must share one login, got %d", s.Logins)
	}
}

func TestTLSVerification(t *testing.T) {
	s := mockwaf.NewTLS("admin", "pw")
	defer s.Close()
	strict := newClient(t, s, nil)
	if _, err := strict.Do(context.Background(), http.MethodGet, "/services/x", nil); err == nil || client.IsNotFound(err) {
		t.Fatalf("self-signed certificate must be rejected by default, got %v", err)
	}
	loose := newClient(t, s, func(c *client.Config) { c.Insecure = true })
	if _, err := loose.Do(context.Background(), http.MethodGet, "/services/x", nil); !client.IsNotFound(err) {
		t.Fatalf("insecure=true should connect, got %v", err)
	}
}

func TestConfigValidation(t *testing.T) {
	for name, cfg := range map[string]client.Config{
		"no host":    {Username: "a", Password: "b"},
		"no user":    {Host: "h", Password: "b"},
		"bad scheme": {Host: "h", Username: "a", Password: "b", Scheme: "ftp"},
		"bad ca":     {Host: "h", Username: "a", Password: "b", CACertPEM: "nope"},
	} {
		if _, err := client.New(cfg); err == nil {
			t.Errorf("%s: expected error", name)
		}
	}
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}
