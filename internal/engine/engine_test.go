package engine

import (
	"context"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/resource"
)

func TestFlattenGroupedResponse(t *testing.T) {
	body := map[string]any{"data": map[string]any{"app1": map[string]any{
		"object": "Service", "token": "x",
		"SSL Security": map[string]any{"certificate": "c1", "enable-sni": "No", "domain": []any{"a.com", "b.com"}},
		"Basic":        map[string]any{"mode": "Passive"},
		"direct-leaf":  "top",
	}}}
	got := Flatten(body)
	want := map[string]any{"certificate": "c1", "enable-sni": "No", "domain": []any{"a.com", "b.com"}, "mode": "Passive", "direct-leaf": "top"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %#v", got)
	}
	if len(Flatten(nil)) != 0 {
		t.Fatal("nil body must flatten to empty map")
	}
	// Unwrapped bodies (no "data") are accepted too.
	if Flatten(map[string]any{"a": "1"})["a"] != "1" {
		t.Fatal("unwrapped body")
	}
}

func TestFlattenIsDeterministicAndShallowWins(t *testing.T) {
	body := map[string]any{"data": map[string]any{"o": map[string]any{
		"status": "In Service",
		"A":      map[string]any{"status": "Off", "only-a": "1", "dup": "from-A"},
		"B":      map[string]any{"status": "On", "only-b": "2", "dup": "from-B"},
	}}}
	for i := 0; i < 50; i++ { // map iteration order is random; the result must not be
		got := Flatten(body)
		if got["status"] != "In Service" || got["dup"] != "from-A" || got["only-a"] != "1" || got["only-b"] != "2" {
			t.Fatalf("run %d: %#v", i, got)
		}
	}
}

func TestFlattenSingletonPrefersGroupOverParentKeys(t *testing.T) {
	// GET /services/x/compression returns the parent service's own keys next to the group.
	body := map[string]any{"data": map[string]any{"svc": map[string]any{
		"status": "On", "port": "80",
		"Compression": map[string]any{"status": "Off", "min-size": "8192"},
	}}}
	got := FlattenSingleton(body)
	if got["status"] != "Off" || got["min-size"] != "8192" || got["port"] != "80" {
		t.Fatalf("%#v", got)
	}
	if Flatten(body)["status"] != "On" {
		t.Fatal("collections keep the object's own (shallow) attributes")
	}
}

func TestConversions(t *testing.T) {
	if n, ok := asInt("80"); !ok || n != 80 {
		t.Fatal("string int")
	}
	if n, ok := asInt(float64(443)); !ok || n != 443 {
		t.Fatal("float int")
	}
	if _, ok := asInt("abc"); ok {
		t.Fatal("non-numeric must fail")
	}
	if _, ok := asInt(nil); ok {
		t.Fatal("nil must fail")
	}
	if s, _ := asString(float64(8.5)); s != "8.5" {
		t.Fatalf("got %q", s)
	}
	if l, ok := asList("single"); !ok || !reflect.DeepEqual(l, []string{"single"}) {
		t.Fatal("scalar to list")
	}
	if l, ok := asList(""); !ok || len(l) != 0 {
		t.Fatal("empty string to empty list")
	}
	if !equalNorm(" Yes", "yes ") || equalNorm("Yes", "No") {
		t.Fatal("equalNorm")
	}
}

func TestPathExpansion(t *testing.T) {
	got := Path("/services/{service_name}/servers/{name}", map[string]string{"service_name": "a", "name": "b"})
	if got != "/services/a/servers/b" {
		t.Fatal(got)
	}
}

var tfName = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

// Every embedded definition must produce a schema the framework accepts.
func TestAllEmbeddedSpecsAreValid(t *testing.T) {
	specs, err := LoadSpecs()
	if err != nil {
		t.Fatal(err)
	}
	if len(specs) < 100 {
		t.Fatalf("suspiciously few resources: %d", len(specs))
	}
	seen := map[string]bool{}
	for _, s := range specs {
		if seen[s.TypeName] {
			t.Errorf("duplicate type %s", s.TypeName)
		}
		seen[s.TypeName] = true
		if !strings.HasPrefix(s.TypeName, "barracudawaf_") {
			t.Errorf("%s: bad prefix", s.TypeName)
		}
		names := map[string]bool{"id": true}
		for _, p := range s.Parents {
			if !tfName.MatchString(p.TF) || names[p.TF] {
				t.Errorf("%s: bad/duplicate parent attr %q", s.TypeName, p.TF)
			}
			names[p.TF] = true
			if !strings.Contains(s.ItemPath, "{"+p.TF+"}") {
				t.Errorf("%s: item path lacks {%s}", s.TypeName, p.TF)
			}
		}
		hasName := false
		for _, a := range s.Attrs {
			if !tfName.MatchString(a.TF) {
				t.Errorf("%s: invalid attribute name %q", s.TypeName, a.TF)
			}
			if names[a.TF] {
				t.Errorf("%s: attribute %q collides with a parent/id/another attribute", s.TypeName, a.TF)
			}
			names[a.TF] = true
			hasName = hasName || a.TF == s.NameAttr
			if !a.Create && !a.Update {
				t.Errorf("%s.%s is neither creatable nor updatable", s.TypeName, a.TF)
			}
		}
		switch s.Kind {
		case KindCollection:
			if !hasName || !strings.HasSuffix(s.ItemPath, "/{name}") {
				t.Errorf("%s: collection without name attribute/path", s.TypeName)
			}
		case KindSingleton:
			if strings.Contains(s.ItemPath, "{name}") {
				t.Errorf("%s: singleton path has {name}", s.TypeName)
			}
		default:
			t.Errorf("%s: unknown kind %q", s.TypeName, s.Kind)
		}
		res := NewResource(s)()
		var resp resource.SchemaResponse
		res.Schema(context.Background(), resource.SchemaRequest{}, &resp)
		if d := resp.Schema.ValidateImplementation(context.Background()); d.HasError() {
			t.Errorf("%s: invalid schema: %v", s.TypeName, d)
		}
	}
	for _, must := range []string{"barracudawaf_service", "barracudawaf_server", "barracudawaf_service_ssl_security", "barracudawaf_security_policy", "barracudawaf_content_rule", "barracudawaf_content_rule_server"} {
		if !seen[must] {
			t.Errorf("expected resource %s", must)
		}
	}
}

func TestFlattenCollectionPrefersNonEmptyOverEmptyParent(t *testing.T) {
	body := map[string]any{"data": map[string]any{"svc": map[string]any{
		"certificate": "", "status": "On",
		"SSL Security": map[string]any{"certificate": "mycert", "status": "Off"},
	}}}
	got := Flatten(body)
	if got["certificate"] != "mycert" {
		t.Errorf("certificate = %v, want mycert", got["certificate"])
	}
	if got["status"] != "On" {
		t.Errorf("status = %v, want the parent's On", got["status"])
	}
}
