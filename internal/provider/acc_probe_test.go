package provider_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"testing"
)

// TestAccProbe is a diagnostic: what does the WAF do when a certificate used by a service is
// deleted or re-created? It cleans up after itself.
func TestAccProbe(t *testing.T) {
	e := newAccEnv(t)
	ctx := context.Background()
	b64 := base64.StdEncoding.EncodeToString
	do := func(label, method, path string, body map[string]any) {
		out, err := e.c.Do(ctx, method, path, body)
		b, _ := json.Marshal(out)
		t.Logf("PROBE %s: err=%v out=%.700s", label, err, b)
	}
	up := func(name string) {
		c, k := throwawayCert(t)
		do("upload "+name, http.MethodPost, "/certificates/signed-certificate", map[string]any{
			"name": name, "certificate-type": "PEM Certificate", "signed-certificate": b64([]byte(c)), "certificate-key": b64([]byte(k)),
			"key-type": "RSA", "assign-associated-key": "No", "allow-private-key-export": "Yes"})
	}
	do("list services", http.MethodGet, "/services", nil)
	do("list services (names only)", http.MethodGet, "/services?parameters=name", nil)
	do("list signed certs", http.MethodGet, "/certificates/signed-certificate", nil)
	do("list servers of nonexistent service", http.MethodGet, "/services/nope-nope/servers", nil)
	up("tfprobea")
	do("service", http.MethodPost, "/services", map[string]any{"name": "tfprobesvc", "ip-address": e.ip, "port": "8448", "type": "HTTPS", "address-version": "IPv4", "certificate": "tfprobea"})
	do("delete cert in use", http.MethodDelete, "/certificates/signed-certificate/tfprobea", nil)
	up("tfprobeb")
	do("switch service to b (PUT ssl-security)", http.MethodPut, "/services/tfprobesvc/ssl-security", map[string]any{"certificate": "tfprobeb"})
	do("get ssl-security", http.MethodGet, "/services/tfprobesvc/ssl-security", nil)
	do("delete cert a (now unused)", http.MethodDelete, "/certificates/signed-certificate/tfprobea", nil)
	do("delete service", http.MethodDelete, "/services/tfprobesvc", nil)
	do("delete cert a again", http.MethodDelete, "/certificates/signed-certificate/tfprobea", nil)
	do("delete cert b", http.MethodDelete, "/certificates/signed-certificate/tfprobeb", nil)
}
