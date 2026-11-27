package provider_test

import (
	"fmt"
	"net"
	"net/url"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/lukaszsedek/terraform-provider-barracudawaf/internal/mockwaf"
	"github.com/lukaszsedek/terraform-provider-barracudawaf/internal/provider"
)

var factories = map[string]func() (tfprotov6.ProviderServer, error){
	"barracudawaf": providerserver.NewProtocol6WithError(provider.New("test")()),
}

func providerHCL(s *mockwaf.Server) string {
	u, _ := url.Parse(s.URL)
	host, port, _ := net.SplitHostPort(u.Host)
	return fmt.Sprintf(`
provider "barracudawaf" {
  scheme   = "http"
  host     = %q
  port     = %s
  username = %q
  password = %q
}
`, host, port, s.Username, s.Password)
}

func TestServiceLifecycleAndImport(t *testing.T) {
	waf := mockwaf.New("admin", "s3cret")
	defer waf.Close()
	cfg := func(port, comment string) string {
		return providerHCL(waf) + fmt.Sprintf(`
resource "barracudawaf_service" "web" {
  name            = "app1"
  ip_address      = "10.0.0.10"
  port            = %s
  type            = "HTTP"
  address_version = "IPv4"
  comments        = %q
}
`, port, comment)
	}
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: factories,
		Steps: []resource.TestStep{
			{
				Config: cfg("80", "first"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("barracudawaf_service.web", "id", "app1"),
					resource.TestCheckResourceAttr("barracudawaf_service.web", "port", "80"),
					resource.TestCheckResourceAttr("barracudawaf_service.web", "comments", "first"),
					func(*terraform.State) error {
						o, ok := waf.Object("/services/app1")
						if !ok || o["port"] != "80" || o["ip-address"] != "10.0.0.10" {
							return fmt.Errorf("unexpected remote object: %v (%v)", o, ok)
						}
						return nil
					},
				),
			},
			{ // in-place update through PUT
				Config: cfg("80", "second"),
				Check:  resource.TestCheckResourceAttr("barracudawaf_service.web", "comments", "second"),
			},
			{ // import by name
				ResourceName:                         "barracudawaf_service.web",
				ImportState:                          true,
				ImportStateId:                        "app1",
				ImportStateVerify:                    true,
				ImportStateVerifyIdentifierAttribute: "id",
			},
			{ // drift: object deleted on the device is planned for re-creation
				PreConfig: func() { waf.Remove("/services/app1") },
				Config:    cfg("80", "second"),
				Check: func(*terraform.State) error {
					if _, ok := waf.Object("/services/app1"); !ok {
						return fmt.Errorf("service deleted out-of-band must be re-created")
					}
					return nil
				},
			},
		},
		CheckDestroy: func(*terraform.State) error {
			if _, ok := waf.Object("/services/app1"); ok {
				return fmt.Errorf("service still exists on the WAF after destroy")
			}
			return nil
		},
	})
}

func TestNestedServerAndReplaceOnParentChange(t *testing.T) {
	waf := mockwaf.New("admin", "s3cret")
	defer waf.Close()
	cfg := func(svc string) string {
		return providerHCL(waf) + fmt.Sprintf(`
resource "barracudawaf_service" "web" {
  name            = %q
  ip_address      = "10.0.0.10"
  port            = 80
  type            = "HTTP"
  address_version = "IPv4"
}

resource "barracudawaf_server" "backend" {
  service_name = barracudawaf_service.web.name
  name         = "srv1"
  ip_address   = "192.168.1.5"
  port         = 8080
}
`, svc)
	}
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: factories,
		Steps: []resource.TestStep{
			{
				Config: cfg("app1"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("barracudawaf_server.backend", "id", "app1/srv1"),
					resource.TestCheckResourceAttr("barracudawaf_server.backend", "port", "8080"),
					func(*terraform.State) error {
						if _, ok := waf.Object("/services/app1/servers/srv1"); !ok {
							return fmt.Errorf("server not created under the service")
						}
						return nil
					},
				),
			},
			{
				Config: cfg("app2"), // renaming the service replaces both objects
				Check: func(*terraform.State) error {
					if _, ok := waf.Object("/services/app1/servers/srv1"); ok {
						return fmt.Errorf("old server must be deleted")
					}
					if _, ok := waf.Object("/services/app2/servers/srv1"); !ok {
						return fmt.Errorf("new server must exist")
					}
					return nil
				},
			},
			{
				ResourceName:      "barracudawaf_server.backend",
				ImportState:       true,
				ImportStateId:     "app2/srv1",
				ImportStateVerify: true,
			},
		},
	})
}

func TestSingletonAdoptUpdateAndDestroyKeepsSettings(t *testing.T) {
	waf := mockwaf.New("admin", "s3cret")
	defer waf.Close()
	cfg := func(domains string) string {
		return providerHCL(waf) + fmt.Sprintf(`
resource "barracudawaf_service_ssl_security" "tls" {
  service_name = "app1"
  certificate  = "cert1"
  enable_sni   = "Yes"
  domain       = %s
}
`, domains)
	}
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: factories,
		Steps: []resource.TestStep{
			{
				Config: cfg(`["a.example.com"]`),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("barracudawaf_service_ssl_security.tls", "id", "app1"),
					resource.TestCheckResourceAttr("barracudawaf_service_ssl_security.tls", "domain.#", "1"),
				),
			},
			{
				Config: cfg(`["a.example.com", "b.example.com"]`),
				Check:  resource.TestCheckResourceAttr("barracudawaf_service_ssl_security.tls", "domain.#", "2"),
			},
			{
				ResourceName:      "barracudawaf_service_ssl_security.tls",
				ImportState:       true,
				ImportStateId:     "app1",
				ImportStateVerify: true,
			},
		},
		CheckDestroy: func(*terraform.State) error {
			if _, ok := waf.Object("/services/app1/ssl-security"); !ok {
				return fmt.Errorf("singleton settings must stay on the device after destroy")
			}
			return nil
		},
	})
}

func TestDuplicateCreateSurfacesAPIError(t *testing.T) {
	waf := mockwaf.New("admin", "s3cret")
	defer waf.Close()
	waf.Seed("/services/app1", map[string]any{"name": "app1"})
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: factories,
		Steps: []resource.TestStep{{
			Config: providerHCL(waf) + `
resource "barracudawaf_service" "web" {
  name = "app1"
}
`,
			ExpectError: regexp.MustCompile(`Duplicate value not allowed`),
		}},
	})
}

func TestBadCredentialsAndMissingConfig(t *testing.T) {
	waf := mockwaf.New("admin", "s3cret")
	defer waf.Close()
	u, _ := url.Parse(waf.URL)
	host, port, _ := net.SplitHostPort(u.Host)
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: factories,
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(`
provider "barracudawaf" {
  scheme   = "http"
  host     = %q
  port     = %s
  username = "admin"
  password = "wrong"
}
resource "barracudawaf_service" "web" { name = "x" }
`, host, port),
				ExpectError: regexp.MustCompile(`login failed`),
			},
			{
				Config: `
provider "barracudawaf" {}
resource "barracudawaf_service" "web" { name = "x" }
`,
				ExpectError: regexp.MustCompile(`Invalid provider configuration`),
			},
		},
	})
}

func TestInvalidImportID(t *testing.T) {
	waf := mockwaf.New("admin", "s3cret")
	defer waf.Close()
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: factories,
		Steps: []resource.TestStep{
			{Config: providerHCL(waf) + `resource "barracudawaf_server" "s" {
  service_name = "a"
  name         = "b"
}`},
			{
				ResourceName:  "barracudawaf_server.s",
				ImportState:   true,
				ImportStateId: "only-one-part",
				ExpectError:   regexp.MustCompile(`Invalid import ID`),
			},
		},
	})
}
