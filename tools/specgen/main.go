// Command specgen converts the vendored Barracuda WAF Swagger 2.0 files into
// internal/engine/resources.json and example Terraform configurations.
//
// Usage: go run ./tools/specgen -spec spec/v3.2 -out internal/engine/resources.json -examples examples/resources
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/lukaszsedek/terraform-provider-barracudawaf/internal/engine"
)

type swagger struct {
	Paths       map[string]map[string]operation `json:"paths"`
	Definitions map[string]definition           `json:"definitions"`
}

type operation struct {
	Summary string `json:"summary"`
}

type definition struct {
	Properties map[string]property `json:"properties"`
	Required   []string            `json:"required"`
}

type property struct {
	Type        string   `json:"type"`
	Description string   `json:"description"`
	Enum        []string `json:"enum"`
}

type overrides struct {
	// Exclude lists spec file stems that must not become resources.
	Exclude []string `json:"exclude"`
	// ListAttrs lists "<TF type>.<api attr>" entries whose values are arrays.
	ListAttrs []string `json:"list_attrs"`
	// SensitiveAttrs lists "<TF type>.<api attr>" or "*.<api attr>" entries.
	SensitiveAttrs []string `json:"sensitive_attrs"`
	// CreateOnly lists "<TF type>.*" entries whose objects cannot be updated in place on the
	// device even though the spec has a PUT body: every change recreates the object.
	CreateOnly []string `json:"create_only"`
	// RequiredAttrs lists "<TF type>.<api attr>" entries the device needs although the spec
	// does not mark them required (found against a real device).
	RequiredAttrs []string `json:"required_attrs"`
	// WriteOnlyAttrs lists "<TF type>.<api attr>" entries the device accepts but reports back
	// differently (the configured value is kept in state).
	WriteOnlyAttrs []string `json:"write_only_attrs"`
	// NameAttrs maps a TF type to the POST attribute that carries the object key, for collections
	// whose path parameter (an IP address, say) cannot be matched to an attribute automatically.
	NameAttrs map[string]string `json:"name_attrs"`
	// WriteOnlyTwins lists "<TF type>.<api attr>" create-only secrets that also get a write-only
	// "<name>_wo" twin attribute so the value never reaches the state.
	WriteOnlyTwins []string `json:"wo_twins"`
	// UpdateVia maps "<TF type>.<api attr>" to a sub-path that receives the PUT for that attribute.
	UpdateVia map[string]string `json:"update_via"`
	// ExtraAttrs adds attributes the swagger files omit (keyed by TF type), for example the
	// "cloud-ip-select" field that only appears in the Multi-IP spec.
	ExtraAttrs map[string][]engine.Attr `json:"extra_attrs"`
	// ExtraResources adds whole resources the swagger files cannot express cleanly (for example a
	// setting that lives on the shared /system endpoint).
	ExtraResources []engine.Spec `json:"extra_resources"`
	// RenamePrefix maps a snake_case spec-file prefix to a friendlier resource prefix.
	RenamePrefix map[string]string `json:"rename_prefix"`
}

var (
	paramRe = regexp.MustCompile(`\{([^}]+)\}`)
	nonWord = regexp.MustCompile(`[^a-z0-9]+`)
	sensRe  = regexp.MustCompile(`(?i)(password|passphrase|secret|private-key|shared-key|community)`)
)

func snake(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	return strings.Trim(nonWord.ReplaceAllString(s, "_"), "_")
}

func paramName(p string) string {
	if p == "Web Application Name" {
		return "service_name"
	}
	return snake(p)
}

func main() {
	specDir := flag.String("spec", "spec/v3.2", "directory with swagger files")
	out := flag.String("out", "internal/engine/resources.json", "output JSON")
	ex := flag.String("examples", "examples/resources", "examples output dir ('' to skip)")
	ovPath := flag.String("overrides", "tools/specgen/overrides.json", "overrides file")
	flag.Parse()

	var ov overrides
	if b, err := os.ReadFile(*ovPath); err == nil {
		if err := json.Unmarshal(b, &ov); err != nil {
			fatal(err)
		}
	}

	files, _ := filepath.Glob(filepath.Join(*specDir, "*.json"))
	sort.Strings(files)
	seen := map[string]string{} // signature -> tf type (dedupe typo'd duplicate spec files)
	var specs []engine.Spec
	var skipped []string
	for _, f := range files {
		stem := strings.TrimSuffix(filepath.Base(f), ".json")
		if contains(ov.Exclude, stem) {
			skipped = append(skipped, stem+" (excluded)")
			continue
		}
		raw, err := os.ReadFile(f)
		if err != nil {
			fatal(err)
		}
		var sw swagger
		if err := json.Unmarshal(raw, &sw); err != nil {
			fatal(fmt.Errorf("%s: %w", f, err))
		}
		name := snake(stem)
		for from, to := range ov.RenamePrefix {
			if name == from || strings.HasPrefix(name, from+"_") {
				name = to + strings.TrimPrefix(name, from)
			}
		}
		tf := "barracudawaf_" + name
		got, reason := classify(tf, &sw, &ov)
		if got == nil {
			skipped = append(skipped, stem+" ("+reason+")")
			continue
		}
		sig := got.ItemPath
		if prev, ok := seen[sig]; ok {
			skipped = append(skipped, stem+" (duplicate of "+prev+")")
			continue
		}
		seen[sig] = tf
		for _, x := range ov.ExtraAttrs[got.TypeName] {
			dup := false
			for _, a := range got.Attrs {
				dup = dup || a.API == x.API
			}
			if !dup {
				got.Attrs = append(got.Attrs, x)
			}
		}
		specs = append(specs, *got)
	}
	specs = append(specs, ov.ExtraResources...)
	sort.Slice(specs, func(i, j int) bool { return specs[i].TypeName < specs[j].TypeName })

	b, _ := json.MarshalIndent(specs, "", " ")
	if err := os.WriteFile(*out, append(b, '\n'), 0o644); err != nil {
		fatal(err)
	}
	if *ex != "" {
		for _, s := range specs {
			writeExample(*ex, s)
		}
	}
	if *ex != "" {
		writeTemplates("templates", specs)
	}
	fmt.Printf("generated %d resources, skipped %d\n", len(specs), len(skipped))
	for _, s := range skipped {
		fmt.Println("  skipped:", s)
	}
}

type endpoint struct {
	path    string
	methods map[string]bool
}

func classify(tf string, sw *swagger, ov *overrides) (*engine.Spec, string) {
	eps := map[string]*endpoint{}
	for p, ops := range sw.Paths {
		np := strings.TrimSpace(p)
		e := eps[np]
		if e == nil {
			e = &endpoint{path: np, methods: map[string]bool{}}
			eps[np] = e
		}
		for m := range ops {
			e.methods[strings.ToLower(m)] = true
		}
	}
	var post, put map[string]property
	var postReq []string
	for n, d := range sw.Definitions {
		switch {
		case strings.HasSuffix(n, " POST body") || strings.HasSuffix(n, "_POST_body"):
			if post == nil {
				post, postReq = d.Properties, d.Required
			}
		case strings.HasSuffix(n, " PUT body") || strings.HasSuffix(n, "_PUT_body"):
			if put == nil {
				put = d.Properties
			}
		}
	}

	// Collection: P has POST, P/{x} has PUT and DELETE.
	var paths []string
	for p := range eps {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	for _, p := range paths {
		e := eps[p]
		if !e.methods["post"] || strings.HasSuffix(p, "}") {
			continue
		}
		var item *endpoint
		for _, q := range paths {
			if strings.HasPrefix(q, p+"/{") && strings.Count(q, "{") == strings.Count(p, "{")+1 && strings.HasSuffix(q, "}") {
				item = eps[q]
			}
		}
		if item == nil || !item.methods["delete"] {
			continue
		}
		if post == nil {
			return nil, "collection without POST body"
		}
		lastParam := paramRe.FindAllStringSubmatch(item.path, -1)
		raw := lastParam[len(lastParam)-1][1]
		nameAPI := ""
		if _, ok := post["name"]; ok {
			nameAPI = "name"
		} else {
			for k := range post {
				if snake(k) == snake(raw) {
					nameAPI = k
				}
			}
		}
		if want, ok := ov.NameAttrs[tf]; ok {
			if _, in := post[want]; in {
				nameAPI = want
			}
		}
		if nameAPI == "" {
			return nil, "cannot tell which POST attribute carries the object name (path param " + raw + ")"
		}
		if !item.methods["put"] {
			put = nil // no update endpoint: every attribute forces replacement
		}
		s := &engine.Spec{TypeName: tf, Kind: engine.KindCollection, NameAttr: strings.ReplaceAll(snake(nameAPI), "-", "_")}
		itemPath, parents := buildPath(item.path, true)
		s.ItemPath, s.CollectionPath, s.Parents = itemPath, strings.TrimSuffix(itemPath, "/{name}"), parents
		s.Attrs = attrs(tf, post, put, postReq, nameAPI, ov)
		if contains(ov.CreateOnly, tf+".*") {
			kept := s.Attrs[:0]
			for _, a := range s.Attrs {
				if !a.Create {
					continue // PUT-only attribute: unreachable when updates are disabled
				}
				a.Update = false
				kept = append(kept, a)
			}
			s.Attrs = kept
		}
		return s, ""
	}

	// Singleton: PUT on a path that does not end in a parameter.
	for _, p := range paths {
		e := eps[p]
		if !e.methods["put"] || strings.HasSuffix(p, "}") {
			continue
		}
		if put == nil {
			return nil, "singleton without PUT body"
		}
		s := &engine.Spec{TypeName: tf, Kind: engine.KindSingleton}
		s.ItemPath, s.Parents = buildPath(p, false)
		s.CollectionPath = s.ItemPath
		s.Attrs = attrs(tf, nil, put, nil, "", ov)
		return s, ""
	}
	return nil, "no create/update endpoints (read-only or action)"
}

// buildPath rewrites "{Some Param}" placeholders to TF attribute names. For
// collections the final placeholder becomes "{name}".
func buildPath(p string, collection bool) (string, []engine.Param) {
	var parents []engine.Param
	ms := paramRe.FindAllStringSubmatchIndex(p, -1)
	for i := len(ms) - 1; i >= 0; i-- {
		m := ms[i]
		raw := p[m[2]:m[3]]
		repl := paramName(raw)
		if collection && i == len(ms)-1 {
			repl = "name"
		} else {
			parents = append([]engine.Param{{API: raw, TF: repl}}, parents...)
		}
		p = p[:m[0]] + "{" + repl + "}" + p[m[1]:]
	}
	return p, parents
}

func attrs(tf string, post, put map[string]property, req []string, nameAPI string, ov *overrides) []engine.Attr {
	names := map[string]bool{}
	for k := range post {
		names[k] = true
	}
	for k := range put {
		names[k] = true
	}
	var keys []string
	for k := range names {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var out []engine.Attr
	for _, k := range keys {
		pp, inPost := post[k]
		pu, inPut := put[k]
		p := pp
		if !inPost {
			p = pu
		}
		a := engine.Attr{API: k, TF: strings.ReplaceAll(snake(k), "-", "_"), Create: inPost, Update: inPut}
		a.Kind = engine.KindString
		switch {
		case p.Type == "integer":
			a.Kind = engine.KindInt
		case contains(ov.ListAttrs, tf+"."+k):
			a.Kind = engine.KindList
		}
		a.Required = contains(req, k) || contains(ov.RequiredAttrs, tf+"."+k)
		a.WriteOnly = contains(ov.WriteOnlyAttrs, tf+"."+k)
		a.Twin = contains(ov.WriteOnlyTwins, tf+"."+k)
		a.UpdateVia = ov.UpdateVia[tf+"."+k]
		a.Sensitive = sensRe.MatchString(k) || contains(ov.SensitiveAttrs, tf+"."+k) || contains(ov.SensitiveAttrs, "*."+k)
		a.Description = strings.TrimSpace(p.Description)
		if a.Description == "" || lidRe.MatchString(a.Description) {
			a.Description = humanize(k)
		}
		if !strings.HasSuffix(a.Description, ".") {
			a.Description += "."
		}
		for _, e := range p.Enum {
			if e != "" {
				a.Enum = append(a.Enum, e)
			}
		}
		if len(a.Enum) > 0 {
			a.Description += " Allowed values: `" + strings.Join(a.Enum, "`, `") + "`."
			a.Example = a.Enum[0]
		}
		if post != nil && k == nameAPI {
			a.Required = true
		}
		out = append(out, a)
	}
	return out
}

var lidRe = regexp.MustCompile(`^lid_\d+$`)

// humanize turns an API attribute name such as "enable-hsts" into "Enable hsts".
func humanize(k string) string {
	t := strings.ReplaceAll(strings.ReplaceAll(k, "-", " "), "_", " ")
	if t == "" {
		return t
	}
	return strings.ToUpper(t[:1]) + t[1:]
}

func writeExample(root string, s engine.Spec) {
	dir := filepath.Join(root, s.TypeName)
	_ = os.MkdirAll(dir, 0o755)
	if hand, err := os.ReadFile(filepath.Join("tools", "specgen", "examples", s.TypeName+".tf")); err == nil {
		_ = os.WriteFile(filepath.Join(dir, "resource.tf"), hand, 0o644)
		writeImport(dir, s)
		return
	}
	var b strings.Builder
	label := strings.TrimPrefix(s.TypeName, "barracudawaf_")
	fmt.Fprintf(&b, "resource %q %q {\n", s.TypeName, "example")
	for _, p := range s.Parents {
		fmt.Fprintf(&b, "  %s = %q\n", p.TF, "example_"+p.TF)
	}
	if s.Kind == engine.KindCollection {
		fmt.Fprintf(&b, "  %s = %q\n", s.NameAttr, label+"_example")
	}
	for _, a := range s.Attrs {
		if !a.Required || a.TF == s.NameAttr {
			continue
		}
		v := a.Example
		if v == "" {
			v = "example"
		}
		switch a.Kind {
		case engine.KindInt:
			fmt.Fprintf(&b, "  %s = 1\n", a.TF)
		case engine.KindList:
			fmt.Fprintf(&b, "  %s = [%q]\n", a.TF, v)
		default:
			fmt.Fprintf(&b, "  %s = %q\n", a.TF, v)
		}
	}
	b.WriteString("}\n")
	_ = os.WriteFile(filepath.Join(dir, "resource.tf"), []byte(b.String()), 0o644)
	writeImport(dir, s)
}

func writeImport(dir string, s engine.Spec) {
	label := strings.TrimPrefix(s.TypeName, "barracudawaf_")
	if s.Kind == engine.KindCollection {
		parts := []string{}
		for _, p := range s.Parents {
			parts = append(parts, "example_"+p.TF)
		}
		parts = append(parts, label+"_example")
		imp := fmt.Sprintf("terraform import %s.example %s\n", s.TypeName, strings.Join(parts, "/"))
		_ = os.WriteFile(filepath.Join(dir, "import.sh"), []byte(imp), 0o644)
	}
}

func contains(l []string, s string) bool {
	for _, x := range l {
		if x == s {
			return true
		}
	}
	return false
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "specgen:", err)
	os.Exit(1)
}

var categories = []struct{ name, re string }{
	{"Certificates", `certificate|ssl_crl`},
	{"SSL and TLS", `ssl|tls|sni|ocsp|instant`},
	{"Authentication and Access", `authentication|ldap|radius|kerberos|rsa_|saml|oidc|identity|access_rule|jwt|credential|local_group|local_user|^barracudawaf_user|authorization|secure_browsing`},
	{"Network and System", `^barracudawaf_system|ntp|syslog|dns|trap|admin_|cluster|bond|network|vlan|interface|route|_nat|_acl|local_host|email|location|smtp|snmp|virtual`},
	{"Services and Servers", `^barracudawaf_(service|server|vsite|content_rule|rule_group|trusted_host|geo|url_|http_|response_page|preferred)`},
}

func category(tf string) string {
	for _, c := range categories {
		if regexp.MustCompile(c.re).MatchString(tf) {
			return c.name
		}
	}
	return "Web Application Security"
}

// writeTemplates writes tfplugindocs templates so every page carries a subcategory, the example
// and (for collections) the import command.
func writeTemplates(root string, specs []engine.Spec) {
	for _, kind := range []string{"resources", "data-sources"} {
		_ = os.RemoveAll(filepath.Join(root, kind))
		_ = os.MkdirAll(filepath.Join(root, kind), 0o755)
	}
	page := func(kind, name, sub string, imp bool) string {
		tmpl := "---\npage_title: \"{{.Name}} {{.Type}} - {{.ProviderName}}\"\nsubcategory: \"" + sub + "\"\ndescription: |-\n  {{.Description | plainmarkdown | trimspace | prefixlines \"  \"}}\n---\n\n" +
			"# {{.Name}} ({{.Type}})\n\n{{.Description | trimspace}}\n\n" +
			"{{ if .HasExample }}## Example Usage\n\n{{tffile .ExampleFile}}\n\n{{ end }}" +
			"{{.SchemaMarkdown | trimspace}}\n"
		if imp {
			tmpl += "{{ if .HasImport }}\n## Import\n\nImport an existing object using its identifier (parent names and object name joined by `/`).\n\n{{codefile \"shell\" .ImportFile}}\n{{ end }}"
		}
		return tmpl
	}
	for _, s := range specs {
		name := strings.TrimPrefix(s.TypeName, "barracudawaf_")
		sub := category(s.TypeName)
		_ = os.WriteFile(filepath.Join(root, "resources", name+".md.tmpl"), []byte(page("resources", name, sub, true)), 0o644)
		_ = os.WriteFile(filepath.Join(root, "data-sources", name+".md.tmpl"), []byte(page("data-sources", name, sub, false)), 0o644)
		if s.Kind == engine.KindCollection {
			_ = os.WriteFile(filepath.Join(root, "data-sources", name+"_list.md.tmpl"), []byte(page("data-sources", name+"_list", sub, false)), 0o644)
		}
	}
}
