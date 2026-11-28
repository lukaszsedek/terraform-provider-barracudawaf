package provider_test

import (
	"context"
	"encoding/json"
	"fmt"
	"hash/fnv"
	"math/rand"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/lukaszsedek/terraform-provider-barracudawaf/internal/client"
	"github.com/lukaszsedek/terraform-provider-barracudawaf/internal/engine"
)

// accEnv holds everything the "test every resource" acceptance run needs: a client
// for fixtures/sweeping, the generated specs and the per-resource test values.
// Objects it creates are always named with the prefix "tfacc".
type accEnv struct {
	c      *client.Client
	specs  []engine.Spec
	byNorm map[string]engine.Spec // collection specs by normalized item path
	vals   map[string]map[string]any
	ip     string
	run    string // random run id, part of every created name

	fixtures map[string]string // spec type -> fixture object name
	failed   map[string]error  // spec type -> fixture creation error
	created  []fixture
}

type fixture struct {
	spec engine.Spec
	vals map[string]string
}

var placeholder = regexp.MustCompile(`\{[^}]+\}`)

func norm(p string) string { return placeholder.ReplaceAllString(p, "{}") }

func newAccEnv(t *testing.T) *accEnv {
	t.Helper()
	if os.Getenv("TF_ACC") == "" {
		t.Skip("Acceptance tests skipped unless env 'TF_ACC' set")
	}
	accPreCheck(t)
	port, _ := strconv.Atoi(os.Getenv("BARRACUDAWAF_PORT"))
	c, err := client.New(client.Config{Host: os.Getenv("BARRACUDAWAF_HOST"), Port: port, Username: os.Getenv("BARRACUDAWAF_USERNAME"),
		Password: os.Getenv("BARRACUDAWAF_PASSWORD"), Insecure: os.Getenv("BARRACUDAWAF_INSECURE") == "true"})
	if err != nil {
		t.Fatal(err)
	}
	specs, err := engine.LoadSpecs()
	if err != nil {
		t.Fatal(err)
	}
	e := &accEnv{c: c, specs: specs, byNorm: map[string]engine.Spec{}, ip: os.Getenv("BARRACUDAWAF_ACC_IP"),
		run: fmt.Sprintf("%05d", rand.Intn(100000)), fixtures: map[string]string{}, failed: map[string]error{}} //nolint:gosec // naming only
	for _, s := range specs {
		if s.Kind == engine.KindCollection {
			e.byNorm[norm(s.ItemPath)] = s
		}
	}
	raw, err := os.ReadFile("testdata/acc_values.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &e.vals); err != nil {
		t.Fatal(err)
	}
	return e
}

func (e *accEnv) override(typ, tf string) (string, bool) {
	keys := []string{typ, "*"}
	if base, ok := strings.CutSuffix(typ, "#test"); ok {
		keys = []string{typ, base, "*"} // "#test" entries apply only to the resource under test, not to fixtures
	}
	for _, k := range keys {
		if v, ok := e.vals[k][tf]; ok {
			switch t := v.(type) {
			case string:
				return strings.ReplaceAll(t, "$ACC_IP", e.ip), true
			case float64:
				return strconv.Itoa(int(t)), true
			}
		}
	}
	return "", false
}

func (e *accEnv) included(typ, tf string) bool {
	typ = strings.TrimSuffix(typ, "#test")
	for _, k := range []string{typ, "*"} {
		if l, ok := e.vals[k]["_include"].([]any); ok {
			for _, x := range l {
				if x == tf {
					return true
				}
			}
		}
	}
	return false
}

// valueFor picks a plausible value for an attribute. alt selects a second, different
// enum value so that update steps really change something.
func (e *accEnv) valueFor(typ string, a engine.Attr, alt bool) string {
	if v, ok := e.override(typ, a.TF); ok {
		return v
	}
	if len(a.Enum) > 0 {
		if alt {
			return a.Enum[len(a.Enum)-1]
		}
		return a.Enum[0]
	}
	switch {
	case a.Kind == engine.KindInt && strings.Contains(a.TF, "port"):
		return "8081"
	case a.Kind == engine.KindInt && alt:
		return "2"
	case a.Kind == engine.KindInt:
		return "1"
	case strings.Contains(a.TF, "password") || strings.Contains(a.TF, "secret"):
		return "Tfacc#Pass12345"
	case strings.Contains(a.TF, "netmask") || strings.HasSuffix(a.TF, "mask"):
		return "255.255.255.0"
	case strings.Contains(a.TF, "ip_address") || a.TF == "ip" || strings.HasSuffix(a.TF, "_ip") || strings.HasSuffix(a.TF, "_address"):
		return "192.0.2.10"
	case strings.Contains(a.TF, "email"):
		return "tfacc@example.com"
	case strings.Contains(a.TF, "url"):
		return "/tfacc"
	case strings.Contains(a.TF, "host") || strings.Contains(a.TF, "domain"):
		return "tfacc.example.com"
	}
	if alt {
		return "tfacc" + e.run + "b"
	}
	return "tfacc" + e.run
}

// attrsToSet returns the attributes a config must set: the name and required ones,
// plus any listed under _include.
func (e *accEnv) attrsToSet(s engine.Spec) []engine.Attr {
	var out []engine.Attr
	for _, a := range s.Attrs {
		if a.Required || a.TF == s.NameAttr || (s.Kind == engine.KindCollection && a.Create || s.Kind == engine.KindSingleton) && e.included(s.TypeName, a.TF) {
			out = append(out, a)
		}
	}
	return out
}

// parentValues returns the names of the (fixture) parent objects of s, keyed by TF param name.
func (e *accEnv) parentValues(s engine.Spec) (map[string]string, error) {
	vals := map[string]string{}
	for _, p := range s.Parents {
		marker := "{" + p.TF + "}"
		prefix := s.ItemPath[:strings.Index(s.ItemPath, marker)+len(marker)]
		parent, ok := e.byNorm[norm(prefix)]
		if !ok {
			return nil, fmt.Errorf("no generated resource owns the parent path %s (parameter %q)", prefix, p.API)
		}
		name, err := e.fixture(parent)
		if err != nil {
			return nil, fmt.Errorf("parent %s: %w", parent.TypeName, err)
		}
		vals[p.TF] = name
	}
	return vals, nil
}

// fixture creates (once) a parent object through the API and returns its name.
func (e *accEnv) fixture(s engine.Spec) (string, error) {
	if n, ok := e.fixtures[s.TypeName]; ok {
		return n, nil
	}
	if err, ok := e.failed[s.TypeName]; ok {
		return "", err
	}
	fail := func(err error) (string, error) { e.failed[s.TypeName] = err; return "", err }
	parents, err := e.parentValues(s)
	if err != nil {
		return fail(err)
	}
	h := fnv.New32a()
	_, _ = h.Write([]byte(s.TypeName))
	name := fmt.Sprintf("tfaccfx%s%04x", e.run, h.Sum32()&0xffff)
	body := map[string]any{}
	for _, a := range e.attrsToSet(s) {
		if a.Create {
			body[a.API] = e.valueFor(s.TypeName, a, false)
		}
	}
	for _, a := range s.Attrs {
		if a.TF == s.NameAttr {
			body[a.API] = name
		}
	}
	vals := map[string]string{"name": name}
	for k, v := range parents {
		vals[k] = v
	}
	if _, err := e.c.Do(context.Background(), http.MethodPost, engine.Path(s.CollectionPath, vals), body); err != nil {
		return fail(fmt.Errorf("creating fixture %s: %w", s.TypeName, err))
	}
	e.fixtures[s.TypeName] = name
	e.created = append(e.created, fixture{spec: s, vals: vals})
	return name, nil
}

// cleanup deletes fixtures (children first).
func (e *accEnv) cleanup(t *testing.T) {
	for i := len(e.created) - 1; i >= 0; i-- {
		f := e.created[i]
		if _, err := e.c.Do(context.Background(), http.MethodDelete, engine.Path(f.spec.ItemPath, f.vals), nil); err != nil && !client.IsNotFound(err) {
			t.Logf("cleanup: could not delete fixture %s: %v", f.spec.TypeName, err)
		}
	}
}

// sweep deletes leftover top-level objects whose name starts with "tfacc".
func (e *accEnv) sweep(t *testing.T) {
	for _, s := range e.specs {
		if s.Kind != engine.KindCollection || len(s.Parents) != 0 {
			continue
		}
		out, err := e.c.Do(context.Background(), http.MethodGet, s.CollectionPath+"?parameters=name", nil)
		if err != nil {
			continue
		}
		data, _ := out["data"].(map[string]any)
		for name := range data {
			if !strings.HasPrefix(name, "tfacc") {
				continue
			}
			if _, err := e.c.Do(context.Background(), http.MethodDelete, engine.Path(s.ItemPath, map[string]string{"name": name}), nil); err != nil {
				t.Logf("sweep: could not delete %s %s: %v", s.TypeName, name, err)
			} else {
				t.Logf("sweep: deleted leftover %s %s", s.TypeName, name)
			}
		}
	}
}

func hcl(a engine.Attr, v string) string {
	switch a.Kind {
	case engine.KindInt:
		return v
	case engine.KindList:
		return fmt.Sprintf("[%q]", v)
	}
	return strconv.Quote(v)
}

// noFlip reports attributes that must not be changed by the generic update step
// because changing them needs other attributes too (listed under "_noflip").
func (e *accEnv) noFlip(typ, tf string) bool {
	if l, ok := e.vals[typ]["_noflip"].([]any); ok {
		for _, x := range l {
			if x == tf {
				return true
			}
		}
	}
	return false
}

// skipReason returns the reason a resource is not exercised ("_skip" in acc_values.json).
func (e *accEnv) skipReason(typ string) string {
	s, _ := e.vals[typ]["_skip"].(string)
	return s
}

// importIgnore lists attributes ImportStateVerify must ignore ("_import_ignore").
func (e *accEnv) importIgnore(typ string) []string {
	var out []string
	if l, ok := e.vals[typ]["_import_ignore"].([]any); ok {
		for _, x := range l {
			if str, ok := x.(string); ok {
				out = append(out, str)
			}
		}
	}
	return out
}
