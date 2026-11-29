package provider_test

import (
	crand "crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/pem"
	"fmt"
	"math/big"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"

	"github.com/lukaszsedek/terraform-provider-barracudawaf/internal/engine"
)

// TestAccHTTPSService creates a self-signed certificate, an HTTPS service that uses it,
// a server and a TLS policy; changes the TLS policy in place; imports; destroys.
// Run with scripts/testhttps.sh (needs a real lab WAF).
func TestAccHTTPSService(t *testing.T) {
	n := rand.Intn(1_000_000) //nolint:gosec // test naming only
	cert, svc := fmt.Sprintf("tfaccc%d", n), fmt.Sprintf("tfacch%d", n)
	cfg := func(tls11 string) string {
		return fmt.Sprintf(`
provider "barracudawaf" {}

resource "barracudawaf_self_signed_certificate" "t" {
  name         = %[1]q
  common_name  = "tfacc.example.com"
  country_code = "US"
}

resource "barracudawaf_service" "t" {
  name            = %[2]q
  ip_address      = %[3]q
  port            = 8446
  type            = "HTTPS"
  address_version = "IPv4"
  certificate     = barracudawaf_self_signed_certificate.t.name
}

resource "barracudawaf_server" "t" {
  service_name = barracudawaf_service.t.name
  name         = "backend"
  ip_address   = "192.0.2.10"
  port         = 80
}

resource "barracudawaf_service_ssl_security" "t" {
  service_name   = barracudawaf_service.t.name
  enable_ssl_3   = "No"
  enable_tls_1   = "No"
  enable_tls_1_1 = %[4]q
  enable_tls_1_2 = "Yes"
  enable_tls_1_3 = "Yes"
}

data "barracudawaf_service_list" "all" {
  depends_on = [barracudawaf_service.t]
}

data "barracudawaf_service_ssl_security" "t" {
  service_name = barracudawaf_service_ssl_security.t.service_name
}
`, cert, svc, os.Getenv("BARRACUDAWAF_ACC_IP"), tls11)
	}
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { accPreCheck(t) },
		ProtoV6ProviderFactories: factories,
		Steps: []resource.TestStep{
			{Config: cfg("No"), Check: resource.ComposeTestCheckFunc(
				resource.TestCheckResourceAttr("barracudawaf_service.t", "type", "HTTPS"),
				resource.TestCheckResourceAttr("barracudawaf_service.t", "certificate", cert),
				resource.TestCheckResourceAttr("barracudawaf_service_ssl_security.t", "enable_tls_1_1", "No"),
				resource.TestCheckResourceAttr("data.barracudawaf_service_ssl_security.t", "certificate", cert),
				resource.TestCheckResourceAttrWith("data.barracudawaf_service_list.all", "names.#", func(v string) error {
					if v == "0" {
						return fmt.Errorf("service list is empty")
					}
					return nil
				}),
			)},
			{Config: cfg("Yes"), Check: resource.TestCheckResourceAttr("barracudawaf_service_ssl_security.t", "enable_tls_1_1", "Yes")},
			{ResourceName: "barracudawaf_service.t", ImportState: true, ImportStateId: svc, ImportStateVerify: true,
				ImportStateVerifyIgnore: []string{"dps_enabled"}},
		},
	})
}

// TestAccCertificateUpload uploads a throwaway self-signed certificate (generated here with
// crypto/x509; PEM, Base64 encoded as the API documents) as signed and trusted-CA certificates.
func TestAccCertificateUpload(t *testing.T) {
	certPEM, keyPEM := throwawayCert(t)
	pfx := throwawayPFX(t, certPEM, keyPEM, "Tfacc-pfx-1")
	b64 := func(s string) string { return base64.StdEncoding.EncodeToString([]byte(s)) }
	n := rand.Intn(1_000_000) //nolint:gosec // test naming only
	cfg := fmt.Sprintf(`
provider "barracudawaf" {}

resource "barracudawaf_signed_certificate" "t" {
  name               = "tfaccs%[1]d"
  certificate_type   = "PEM Certificate"
  signed_certificate = %[2]q
  certificate_key    = %[3]q
  key_type           = "RSA"

  assign_associated_key    = "No"
  allow_private_key_export = "Yes"
}

# PKCS#12 bundle, the format Azure Key Vault hands out (Base64 PFX + password).
resource "barracudawaf_signed_certificate" "pfx" {
  name                     = "tfaccp%[1]d"
  certificate_type         = "PKCS12 Token"
  signed_certificate       = %[4]q
  certificate_password     = "Tfacc-pfx-1"
  key_type                 = "RSA"
  assign_associated_key    = "No"
  allow_private_key_export = "Yes"
}

# The same PFX through write-only arguments: sent to the WAF but never stored in state.
resource "barracudawaf_signed_certificate" "wo" {
  name                     = "tfaccw%[1]d"
  certificate_type         = "PKCS12 Token"
  signed_certificate_wo    = %[4]q
  certificate_password_wo  = "Tfacc-pfx-1"
  secrets_version          = "1"
  key_type                 = "RSA"
  assign_associated_key    = "No"
  allow_private_key_export = "Yes"
}

resource "barracudawaf_trusted_ca_certificate" "t" {
  name        = "tfaccca%[1]d"
  certificate = %[2]q
}

resource "barracudawaf_trusted_server_certificate" "t" {
  name        = "tfaccts%[1]d"
  certificate = %[2]q
}
`, n, b64(certPEM), b64(keyPEM), b64(string(pfx)))
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { accPreCheck(t) },
		ProtoV6ProviderFactories: factories,
		Steps: []resource.TestStep{
			{Config: cfg, Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckNoResourceAttr("barracudawaf_signed_certificate.wo", "certificate_password_wo"),
				resource.TestCheckNoResourceAttr("barracudawaf_signed_certificate.wo", "signed_certificate_wo"),
			)},
			{ResourceName: "barracudawaf_trusted_ca_certificate.t", ImportState: true,
				ImportStateId: fmt.Sprintf("tfaccca%d", n), ImportStateVerify: true, ImportStateVerifyIgnore: []string{"certificate"}},
		},
	})
}

func throwawayCert(t *testing.T) (certPEM, keyPEM string) {
	t.Helper()
	key, err := rsa.GenerateKey(crand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	tpl := &x509.Certificate{
		SerialNumber: big.NewInt(time.Now().UnixNano()), Subject: pkix.Name{CommonName: "tfacc-upload.example.com"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(24 * time.Hour),
		KeyUsage: x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign, BasicConstraintsValid: true, IsCA: true,
	}
	der, err := x509.CreateCertificate(crand.Reader, tpl, tpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})),
		string(pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)}))
}

// throwawayPFX builds a PKCS#12 bundle with the openssl CLI (skips the test when it is missing).
func throwawayPFX(t *testing.T, certPEM, keyPEM, password string) []byte {
	t.Helper()
	if _, err := exec.LookPath("openssl"); err != nil {
		t.Skip("openssl not available")
	}
	dir := t.TempDir()
	crt, key, out := filepath.Join(dir, "c.pem"), filepath.Join(dir, "k.pem"), filepath.Join(dir, "b.pfx")
	if err := os.WriteFile(crt, []byte(certPEM), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(key, []byte(keyPEM), 0o600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("openssl", "pkcs12", "-export", "-inkey", key, "-in", crt, "-out", out, "-passout", "pass:"+password) //nolint:gosec // fixed args, temp files
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("openssl: %v: %s", err, b)
	}
	b, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// TestAccDataSourcesReadOnly reads every device-wide settings group (no parent) through its
// data source on a real WAF. It only reads; nothing is written.
func TestAccDataSourcesReadOnly(t *testing.T) {
	e := newAccEnv(t)
	for _, s := range e.specs {
		if s.Kind == engine.KindCollection || len(s.Parents) != 0 {
			continue
		}
		s := s
		t.Run(s.TypeName, func(t *testing.T) {
			resource.Test(t, resource.TestCase{
				PreCheck:                 func() { accPreCheck(t) },
				ProtoV6ProviderFactories: factories,
				Steps: []resource.TestStep{{
					Config: fmt.Sprintf("provider \"barracudawaf\" {}\ndata %q \"x\" {}\n", s.TypeName),
					Check:  resource.TestCheckResourceAttr("data."+s.TypeName+".x", "id", "singleton"),
				}},
			})
		})
	}
}

// TestAccCertificateRotation renews a certificate that a service uses: a new, versioned certificate
// is created first, the service switches to it in place, and the old one is deleted last.
func TestAccCertificateRotation(t *testing.T) {
	n := rand.Intn(1_000_000) //nolint:gosec // test naming only
	svc := fmt.Sprintf("tfaccr%d", n)
	cfg := func(version string) string {
		c, k := throwawayCert(t)
		b64 := func(s string) string { return base64.StdEncoding.EncodeToString([]byte(s)) }
		return fmt.Sprintf(`
provider "barracudawaf" {}

resource "barracudawaf_signed_certificate" "site" {
  name                     = "tfaccrc%[1]d-%[2]s"
  certificate_type         = "PEM Certificate"
  signed_certificate       = %[3]q
  certificate_key          = %[4]q
  key_type                 = "RSA"
  assign_associated_key    = "No"
  allow_private_key_export = "Yes"

  lifecycle {
    create_before_destroy = true
  }
}

resource "barracudawaf_service" "site" {
  name            = %[5]q
  ip_address      = %[6]q
  port            = 8449
  type            = "HTTPS"
  address_version = "IPv4"
  certificate     = barracudawaf_signed_certificate.site.name
}
`, n, version, b64(c), b64(k), svc, os.Getenv("BARRACUDAWAF_ACC_IP"))
	}
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { accPreCheck(t) },
		ProtoV6ProviderFactories: factories,
		Steps: []resource.TestStep{
			{Config: cfg("v1"), Check: resource.TestCheckResourceAttr("barracudawaf_service.site", "certificate", fmt.Sprintf("tfaccrc%d-v1", n))},
			{Config: cfg("v2"), Check: resource.TestCheckResourceAttr("barracudawaf_service.site", "certificate", fmt.Sprintf("tfaccrc%d-v2", n))},
		},
	})
}

// TestAccLANService turns Multi-IP on and creates a service on the IP of the second (LAN) NIC.
// Needs BARRACUDAWAF_ACC_LAN_IP (an address configured on the WAF's LAN interface). Multi-IP stays
// enabled afterwards: destroying a settings group only removes it from state.
func TestAccLANService(t *testing.T) {
	lan := os.Getenv("BARRACUDAWAF_ACC_LAN_IP")
	if lan == "" {
		t.Skip("BARRACUDAWAF_ACC_LAN_IP not set")
	}
	svc := fmt.Sprintf("tfaccl%d", rand.Intn(1_000_000)) //nolint:gosec // test naming only
	cfg := fmt.Sprintf(`
provider "barracudawaf" {}

resource "barracudawaf_system_multi_ip" "this" {
  enable_multi_ip = "Yes"
}

resource "barracudawaf_service" "lan" {
  name            = %[1]q
  ip_address      = %[2]q
  port            = 8082
  type            = "HTTP"
  address_version = "IPv4"
  cloud_ip_select = "Enter IP Address"

  depends_on = [barracudawaf_system_multi_ip.this]
}
`, svc, lan)
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { accPreCheck(t) },
		ProtoV6ProviderFactories: factories,
		Steps: []resource.TestStep{
			{Config: cfg, Check: resource.ComposeTestCheckFunc(
				resource.TestCheckResourceAttr("barracudawaf_system_multi_ip.this", "enable_multi_ip", "Yes"),
				resource.TestCheckResourceAttr("barracudawaf_service.lan", "ip_address", lan),
			)},
			{ResourceName: "barracudawaf_service.lan", ImportState: true, ImportStateId: svc, ImportStateVerify: true,
				ImportStateVerifyIgnore: []string{"dps_enabled", "cloud_ip_select"}},
		},
	})
}
