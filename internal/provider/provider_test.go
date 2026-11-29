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
	"github.com/hashicorp/terraform-plugin-testing/tfversion"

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

func TestDataSources(t *testing.T) {
	waf := mockwaf.New("admin", "s3cret")
	defer waf.Close()
	waf.Seed("/services/app1", map[string]any{"name": "app1", "ip-address": "10.0.0.10", "port": "443", "type": "HTTPS", "address-version": "IPv4"})
	waf.Seed("/services/app1/ssl-security", map[string]any{"certificate": "cert1", "enable-sni": "Yes", "domain": []any{"a.example.com", "b.example.com"}})
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: factories,
		Steps: []resource.TestStep{{
			Config: providerHCL(waf) + `
data "barracudawaf_service" "existing" {
  name = "app1"
}

data "barracudawaf_service_ssl_security" "tls" {
  service_name = data.barracudawaf_service.existing.name
}

data "barracudawaf_service" "missing" {
  count = 0
  name  = "nope"
}
`,
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr("data.barracudawaf_service.existing", "id", "app1"),
				resource.TestCheckResourceAttr("data.barracudawaf_service.existing", "port", "443"),
				resource.TestCheckResourceAttr("data.barracudawaf_service.existing", "type", "HTTPS"),
				resource.TestCheckResourceAttr("data.barracudawaf_service_ssl_security.tls", "certificate", "cert1"),
				resource.TestCheckResourceAttr("data.barracudawaf_service_ssl_security.tls", "domain.#", "2"),
			),
		}, {
			Config: providerHCL(waf) + `
data "barracudawaf_service" "missing" {
  name = "nope"
}
`,
			ExpectError: regexp.MustCompile(`(?s)Error reading barracudawaf_service.*HTTP 404`),
		}},
	})
}

func TestWriteOnlySecretsAreSentButNeverStored(t *testing.T) {
	waf := mockwaf.New("admin", "s3cret")
	defer waf.Close()
	cfg := func(extra string) string {
		return providerHCL(waf) + fmt.Sprintf(`
resource "barracudawaf_signed_certificate" "c" {
  name                     = "site"
  certificate_type         = "PKCS12 Token"
  key_type                 = "RSA"
  assign_associated_key    = "No"
  allow_private_key_export = "No"
  signed_certificate_wo    = "UEZYLWJ5dGVz"
  certificate_password_wo  = "pfx-secret"
  %s
}
`, extra)
	}
	resource.UnitTest(t, resource.TestCase{
		TerraformVersionChecks:   []tfversion.TerraformVersionCheck{tfversion.SkipBelow(tfversion.Version1_11_0)}, // write-only arguments
		ProtoV6ProviderFactories: factories,
		Steps: []resource.TestStep{
			{
				Config: cfg(""),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckNoResourceAttr("barracudawaf_signed_certificate.c", "certificate_password_wo"),
					resource.TestCheckNoResourceAttr("barracudawaf_signed_certificate.c", "signed_certificate_wo"),
					func(*terraform.State) error {
						o, ok := waf.Object("/certificates/signed-certificate/site")
						if !ok {
							return fmt.Errorf("certificate was not created")
						}
						if o["certificate-password"] != "pfx-secret" || o["signed-certificate"] != "UEZYLWJ5dGVz" {
							return fmt.Errorf("device did not receive the write-only values: %v", o)
						}
						return nil
					},
				),
			},
			{Config: cfg(`secrets_version = "2"`), Check: resource.TestCheckResourceAttr("barracudawaf_signed_certificate.c", "secrets_version", "2")},
			{
				Config:      cfg(`signed_certificate = "x"`),
				ExpectError: regexp.MustCompile(`Set only one of`),
			},
		},
	})
}

func TestListDataSource(t *testing.T) {
	waf := mockwaf.New("admin", "s3cret")
	defer waf.Close()
	waf.Seed("/services/b", map[string]any{"name": "b"})
	waf.Seed("/services/a", map[string]any{"name": "a"})
	waf.Seed("/services/a/servers/s1", map[string]any{"name": "s1"})
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: factories,
		Steps: []resource.TestStep{{
			Config: providerHCL(waf) + `
data "barracudawaf_service_list" "all" {}

data "barracudawaf_server_list" "of_a" {
  service_name = "a"
}
`,
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr("data.barracudawaf_service_list.all", "names.#", "2"),
				resource.TestCheckResourceAttr("data.barracudawaf_service_list.all", "names.0", "a"),
				resource.TestCheckResourceAttr("data.barracudawaf_service_list.all", "names.1", "b"),
				resource.TestCheckResourceAttr("data.barracudawaf_server_list.of_a", "names.#", "1"),
				resource.TestCheckResourceAttr("data.barracudawaf_server_list.of_a", "names.0", "s1"),
			),
		}},
	})
}

// A replacement creates a new object whose server-assigned values differ from the old one's.
// The plan must not carry the old values over (regression: self-signed certificate SANs).
func TestReplacementDoesNotReuseServerAssignedValues(t *testing.T) {
	waf := mockwaf.New("admin", "s3cret")
	defer waf.Close()
	n := 0
	waf.OnCreate = func(obj map[string]any) {
		n++
		obj["comments"] = fmt.Sprintf("assigned-%d", n)
	}
	cfg := func(name string) string {
		return providerHCL(waf) + fmt.Sprintf(`
resource "barracudawaf_service" "web" {
  name            = %q
  ip_address      = "10.0.0.10"
  port            = 80
  type            = "HTTP"
  address_version = "IPv4"
}
`, name)
	}
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: factories,
		Steps: []resource.TestStep{
			{Config: cfg("a"), Check: resource.TestCheckResourceAttr("barracudawaf_service.web", "comments", "assigned-1")},
			{Config: cfg("b"), Check: resource.TestCheckResourceAttr("barracudawaf_service.web", "comments", "assigned-2")},
		},
	})
}

// The WAF can drop a field on the first PUT (enable-hsts after a preset change); it sticks when sent again.
func TestSettingDroppedByWAFIsResent(t *testing.T) {
	waf := mockwaf.New("admin", "s3cret")
	defer waf.Close()
	waf.OnPut = func(_ string, count int, body map[string]any) {
		if count == 1 {
			body["enable-hsts"] = "No"
		}
	}
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: factories,
		Steps: []resource.TestStep{{
			Config: providerHCL(waf) + `
resource "barracudawaf_service_ssl_security" "s" {
  service_name = "web"
  enable_hsts  = "Yes"
  hsts_max_age = 31536000
}
`,
			Check: resource.TestCheckResourceAttr("barracudawaf_service_ssl_security.s", "enable_hsts", "Yes"),
		}},
	})
}

// Multi-IP is a singleton on /system and a service on another IP sends cloud-ip-select.
func TestMultiIPAndServiceOnOtherIP(t *testing.T) {
	waf := mockwaf.New("admin", "s3cret")
	defer waf.Close()
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: factories,
		Steps: []resource.TestStep{{
			Config: providerHCL(waf) + `
resource "barracudawaf_system_multi_ip" "this" {
  enable_multi_ip = "Yes"
}

resource "barracudawaf_service" "lan" {
  name            = "lan"
  ip_address      = "172.16.1.4"
  port            = 80
  type            = "HTTP"
  address_version = "IPv4"
  cloud_ip_select = "Enter IP Address"
  depends_on      = [barracudawaf_system_multi_ip.this]
}
`,
			Check: resource.ComposeTestCheckFunc(
				resource.TestCheckResourceAttr("barracudawaf_system_multi_ip.this", "enable_multi_ip", "Yes"),
				resource.TestCheckResourceAttr("barracudawaf_service.lan", "cloud_ip_select", "Enter IP Address"),
				func(*terraform.State) error {
					if o, ok := waf.Object("/system"); !ok || o["enable-multi-ip"] != "Yes" {
						return fmt.Errorf("multi-ip not sent to /system: %v", o)
					}
					if o, ok := waf.Object("/services/lan"); !ok || o["cloud-ip-select"] != "Enter IP Address" {
						return fmt.Errorf("cloud-ip-select not sent: %v", o)
					}
					return nil
				},
			),
		}},
	})
}
