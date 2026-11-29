package provider_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/lukaszsedek/terraform-provider-barracudawaf/internal/client"
	"github.com/lukaszsedek/terraform-provider-barracudawaf/internal/engine"
)

// skipWrites lists resources that are never written on a shared lab device because a
// wrong value can cut off management access or alter networking/clustering.
var skipWrites = map[string]string{
	"barracudawaf_system_multi_ip":   "device-wide Multi-IP switch; covered by TestAccLANService",
	"barracudawaf_network_acl":       "network firewall rules can block management access",
	"barracudawaf_network_vlan":      "network reconfiguration",
	"barracudawaf_bond":              "network reconfiguration",
	"barracudawaf_cluster":           "cluster membership",
	"barracudawaf_cluster_nodes":     "cluster membership",
	"barracudawaf_global_acl":        "can deny all traffic",
	"barracudawaf_admin_ip_range":    "restricts management access",
	"barracudawaf_interface_route":   "network reconfiguration",
	"barracudawaf_static_route":      "network reconfiguration",
	"barracudawaf_source_nat":        "network reconfiguration",
	"barracudawaf_destination_nat":   "network reconfiguration",
	"barracudawaf_virtual_interface": "network reconfiguration",
}

// TestAccAllResources exercises every generated resource against a real WAF:
//   - collections: create -> update -> import -> destroy under a "tfacc" name
//   - singletons below a service/policy: set on a fixture object -> import
//   - device-wide singletons (no parent): import only (read-only, nothing is written)
//
// Select with -run 'TestAccAllResources/(barracudawaf_server$|barracudawaf_service$)'.
func TestAccAllResources(t *testing.T) {
	e := newAccEnv(t)
	e.sweep(t)
	defer func() { e.cleanup(t); e.sweep(t) }()
	for _, spec := range e.specs {
		spec := spec
		t.Run(spec.TypeName, func(t *testing.T) { e.runSpec(t, spec) })
	}
}

// TestAccSweep only removes leftover "tfacc*" top-level objects.
func TestAccSweep(t *testing.T) {
	e := newAccEnv(t)
	e.sweep(t)
}

const providerBlock = `provider "barracudawaf" {}` + "\n"

func (e *accEnv) runSpec(t *testing.T, s engine.Spec) {
	addr := s.TypeName + ".t"

	if s.Kind == engine.KindSingleton && len(s.Parents) == 0 {
		e.readOnlyImport(t, s, addr)
		return
	}
	if why, skip := skipWrites[s.TypeName]; skip {
		t.Skipf("not written on a shared device: %s", why)
	}
	if why := e.skipReason(s.TypeName); why != "" {
		t.Skipf("not exercised: %s", why)
	}
	parents, err := e.parentValues(s)
	if err != nil {
		t.Fatalf("fixture setup failed: %v", err)
	}

	name := "tfacc" + e.run
	if v, ok := e.override(s.TypeName, s.NameAttr); ok { // keys that must be IP addresses
		name = v
	}
	render := func(alt bool, extra *engine.Attr) string {
		var b strings.Builder
		b.WriteString(providerBlock)
		fmt.Fprintf(&b, "resource %q \"t\" {\n", s.TypeName)
		for _, p := range s.Parents {
			fmt.Fprintf(&b, "  %s = %q\n", p.TF, parents[p.TF])
		}
		set := map[string]bool{}
		if s.Kind == engine.KindCollection {
			fmt.Fprintf(&b, "  %s = %q\n", s.NameAttr, name)
			set[s.NameAttr] = true
		}
		for _, a := range e.attrsToSet(s) {
			if !set[a.TF] {
				fmt.Fprintf(&b, "  %s = %s\n", a.TF, hcl(a, e.valueFor(s.TypeName+"#test", a, false)))
				set[a.TF] = true
			}
		}
		if extra != nil && !set[extra.TF] {
			fmt.Fprintf(&b, "  %s = %s\n", extra.TF, hcl(*extra, e.valueFor(s.TypeName+"#test", *extra, alt)))
		}
		b.WriteString("}\n")
		return b.String()
	}

	// An attribute we can change in place (enum with >= 2 values) makes the update step meaningful.
	var upd *engine.Attr
	for i := range s.Attrs {
		a := s.Attrs[i]
		if a.Update && !a.Required && a.TF != s.NameAttr && len(a.Enum) >= 2 && !a.Sensitive && !e.noFlip(s.TypeName, a.TF) {
			upd = &a
			break
		}
	}

	if upd == nil { // no enum to flip: change the first plain updatable attribute instead
		for i := range s.Attrs {
			a := s.Attrs[i]
			if a.Update && !a.Required && a.TF != s.NameAttr && !a.Sensitive && !e.noFlip(s.TypeName, a.TF) {
				upd = &a
				break
			}
		}
	}

	ids := []string{}
	for _, p := range s.Parents {
		ids = append(ids, parents[p.TF])
	}
	if s.Kind == engine.KindCollection {
		ids = append(ids, name)
	}
	importID := strings.Join(ids, "/")

	var sensitive []string
	for _, a := range s.Attrs {
		if a.Sensitive {
			sensitive = append(sensitive, a.TF)
		}
	}
	sensitive = append(sensitive, e.importIgnore(s.TypeName)...)

	first := render(false, nil)
	if s.Kind == engine.KindSingleton && upd != nil {
		first = render(false, upd) // an empty PUT body is rejected by the WAF
	}
	vals := map[string]string{"name": name}
	for k, v := range parents {
		vals[k] = v
	}
	dump := func(*terraform.State) error {
		raw, err := e.c.Do(context.Background(), http.MethodGet, engine.Path(s.ItemPath, vals), nil)
		b, _ := json.Marshal(raw)
		if len(b) > 200000 {
			b = append(b[:200000], "..."...)
		}
		t.Logf("RAW GET %s (err=%v): %s", importID, err, b)
		return nil
	}
	steps := []resource.TestStep{{Config: first, Check: resource.ComposeAggregateTestCheckFunc(
		resource.TestCheckResourceAttr(addr, "id", importID), dump)}}
	if upd != nil {
		steps = append(steps, resource.TestStep{Config: render(true, upd)})
	}
	steps = append(steps, resource.TestStep{
		ResourceName: addr, ImportState: true, ImportStateId: importID,
		ImportStateVerify: true, ImportStateVerifyIgnore: sensitive,
	})

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: factories,
		Steps:                    steps,
		CheckDestroy: func(*terraform.State) error {
			if s.Kind != engine.KindCollection {
				return nil // singleton settings stay on the device by design
			}
			_, err := e.c.Do(context.Background(), http.MethodGet, engine.Path(s.ItemPath, vals), nil)
			if client.IsNotFound(err) {
				return nil
			}
			return fmt.Errorf("object %s still exists after destroy", importID)
		},
	})
}

// readOnlyImport imports a device-wide settings object and reports how many attributes
// were populated from the real response. It never writes to the device.
func (e *accEnv) readOnlyImport(t *testing.T, s engine.Spec, addr string) {
	cfg := providerBlock + fmt.Sprintf("resource %q \"t\" {}\n", s.TypeName)
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: factories,
		Steps: []resource.TestStep{{
			Config: cfg, ResourceName: addr, ImportState: true, ImportStateId: "singleton",
			ImportStateCheck: func(is []*terraform.InstanceState) error {
				if len(is) != 1 {
					return fmt.Errorf("expected one imported instance, got %d", len(is))
				}
				populated := 0
				for k := range is[0].Attributes {
					if k != "id" && !strings.HasSuffix(k, ".#") {
						populated++
					}
				}
				t.Logf("READONLY %s: %d of %d attributes populated from the device", s.TypeName, populated, len(s.Attrs))
				if populated == 0 {
					return fmt.Errorf("no attribute could be read from the device response (shape mismatch?)")
				}
				return nil
			},
		}},
	})
}
