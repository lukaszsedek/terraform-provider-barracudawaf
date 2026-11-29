// Package mockwaf is an in-memory fake of the Barracuda WAF REST API used by
// tests. It implements the conventions documented by Barracuda: token login,
// HTTP Basic auth with the token, {"data": {name: {Group: {attr: value}}}} reads,
// and {"error": ...} failures. It does NOT validate bodies against the spec.
package mockwaf

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
)

// Server is a fake WAF.
type Server struct {
	*httptest.Server
	Username, Password string

	mu      sync.Mutex
	objects map[string]map[string]any // item path -> attributes
	tokens  map[string]bool
	seq     int
	// Logins counts successful /login calls.
	Logins int
	// Requests records "METHOD path" for every authenticated API call.
	Requests []string
	// FailNext makes the next n authenticated requests return the given status.
	failStatus, failCount int
	// OnCreate, when set, may add server-assigned values to a newly created object.
	OnCreate func(obj map[string]any)
	// OnPut, when set, may drop or alter fields of an incoming PUT body (count is the PUT number for that path).
	OnPut func(path string, count int, body map[string]any)
	puts  map[string]int
}

// New starts a fake WAF speaking plain HTTP.
func New(username, password string) *Server {
	s := &Server{Username: username, Password: password, objects: map[string]map[string]any{}, tokens: map[string]bool{}}
	s.Server = httptest.NewServer(http.HandlerFunc(s.handle))
	return s
}

// NewTLS starts a fake WAF with a self-signed certificate.
func NewTLS(username, password string) *Server {
	s := &Server{Username: username, Password: password, objects: map[string]map[string]any{}, tokens: map[string]bool{}}
	s.Server = httptest.NewTLSServer(http.HandlerFunc(s.handle))
	return s
}

// ExpireTokens invalidates every issued token.
func (s *Server) ExpireTokens() {
	s.mu.Lock()
	s.tokens = map[string]bool{}
	s.mu.Unlock()
}

// FailNext makes the next n authenticated requests fail with status.
func (s *Server) FailNext(status, n int) {
	s.mu.Lock()
	s.failStatus, s.failCount = status, n
	s.mu.Unlock()
}

// Object returns a copy of the stored attributes at an item path such as "/services/app1".
func (s *Server) Object(p string) (map[string]any, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	o, ok := s.objects[p]
	if !ok {
		return nil, false
	}
	c := map[string]any{}
	for k, v := range o {
		c[k] = v
	}
	return c, true
}

// Remove deletes an object behind the provider's back (to simulate drift).
func (s *Server) Remove(p string) {
	s.mu.Lock()
	delete(s.objects, p)
	s.mu.Unlock()
}

// Seed stores an object directly (for import tests).
func (s *Server) Seed(p string, attrs map[string]any) {
	s.mu.Lock()
	s.objects[p] = attrs
	s.mu.Unlock()
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func (s *Server) handle(w http.ResponseWriter, r *http.Request) {
	const prefix = "/restapi/v3.2"
	if !strings.HasPrefix(r.URL.Path, prefix) {
		writeJSON(w, 404, map[string]any{"error": "unknown API version"})
		return
	}
	p := strings.TrimRight(strings.TrimPrefix(r.URL.Path, prefix), "/")

	s.mu.Lock()
	defer s.mu.Unlock()

	if p == "/login" && r.Method == http.MethodPost {
		var b map[string]string
		_ = json.NewDecoder(r.Body).Decode(&b)
		if b["username"] != s.Username || b["password"] != s.Password {
			writeJSON(w, 401, map[string]any{"error": "Invalid credentials"})
			return
		}
		s.seq++
		s.Logins++
		tok := fmt.Sprintf("token-%d", s.seq)
		s.tokens[tok] = true
		writeJSON(w, 200, map[string]any{"token": tok + "\n"})
		return
	}

	user, _, ok := r.BasicAuth()
	if !ok || !s.tokens[user] {
		writeJSON(w, 401, map[string]any{"error": "Invalid token"})
		return
	}
	s.Requests = append(s.Requests, r.Method+" "+p)
	if s.failCount > 0 {
		s.failCount--
		writeJSON(w, s.failStatus, map[string]any{"error": "injected failure"})
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodDelete && r.Header.Get("Content-Type") != "application/json" {
		writeJSON(w, 415, map[string]any{"error": "Content-Type must be application/json"})
		return
	}

	var body map[string]any
	if r.Method == http.MethodPost || r.Method == http.MethodPut {
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSON(w, 400, map[string]any{"error": "invalid JSON"})
			return
		}
	}

	switch r.Method {
	case http.MethodPost:
		name, _ := body["name"].(string)
		if name == "" {
			writeJSON(w, 400, map[string]any{"error": "name is required"})
			return
		}
		item := p + "/" + name
		if _, dup := s.objects[item]; dup {
			writeJSON(w, 400, map[string]any{"error": "Duplicate value not allowed"})
			return
		}
		if s.OnCreate != nil {
			s.OnCreate(body)
		}
		s.objects[item] = body
		writeJSON(w, 201, map[string]any{"id": name, "token": "t", "msg": "Successfully created."})
	case http.MethodPut:
		if s.OnPut != nil {
			if s.puts == nil {
				s.puts = map[string]int{}
			}
			s.puts[p]++
			s.OnPut(p, s.puts[p], body)
		}
		cur, exists := s.objects[p]
		if !exists {
			cur = map[string]any{} // singleton settings always exist on a real device
		}
		for k, v := range body {
			cur[k] = v
		}
		s.objects[p] = cur
		writeJSON(w, 200, map[string]any{"msg": "Successfully updated."})
	case http.MethodDelete:
		if _, exists := s.objects[p]; !exists {
			writeJSON(w, 404, map[string]any{"error": "Resource not found"})
			return
		}
		delete(s.objects, p)
		writeJSON(w, 200, map[string]any{"msg": "Successfully deleted."})
	case http.MethodGet:
		cur, exists := s.objects[p]
		if !exists {
			// collection listing: {"data": {"<name>": {...}}}
			children := map[string]any{}
			for k, v := range s.objects {
				if strings.HasPrefix(k, p+"/") && !strings.Contains(strings.TrimPrefix(k, p+"/"), "/") {
					children[strings.TrimPrefix(k, p+"/")] = v
				}
			}
			if len(children) > 0 {
				writeJSON(w, 200, map[string]any{"data": children})
				return
			}
			writeJSON(w, 404, map[string]any{"error": "Resource not found"})
			return
		}
		// Reproduce the grouped shape observed on real devices: data.<name>.<Group>.<attr>
		name := p[strings.LastIndex(p, "/")+1:]
		grouped := map[string]any{}
		for k, v := range cur {
			grouped[k] = v
		}
		writeJSON(w, 200, map[string]any{"data": map[string]any{name: map[string]any{"object": "Service", "token": "t", "Settings": grouped}}})
	default:
		writeJSON(w, 405, map[string]any{"error": "method not allowed"})
	}
}
