package provider_test

import (
	"fmt"
	"math/rand"
	"os"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

// Acceptance tests run against a REAL Barracuda WAF and create/destroy objects on it.
// Use a lab device. Run with:
//
//	TF_ACC=1 BARRACUDAWAF_HOST=... BARRACUDAWAF_USERNAME=... BARRACUDAWAF_PASSWORD=... \
//	  BARRACUDAWAF_INSECURE=true BARRACUDAWAF_ACC_IP=<free IP on the WAF> go test ./internal/provider -run TestAcc -v
func accPreCheck(t *testing.T) {
	t.Helper()
	for _, v := range []string{"BARRACUDAWAF_HOST", "BARRACUDAWAF_USERNAME", "BARRACUDAWAF_PASSWORD", "BARRACUDAWAF_ACC_IP"} {
		if os.Getenv(v) == "" {
			t.Fatalf("%s must be set for acceptance tests", v)
		}
	}
}

func TestAccServiceAndServer(t *testing.T) {
	name := fmt.Sprintf("tfacc%d", rand.Intn(1_000_000)) //nolint:gosec // test naming only
	cfg := fmt.Sprintf(`
provider "barracudawaf" {}

resource "barracudawaf_service" "t" {
  name            = %[1]q
  ip_address      = %[2]q
  port            = 8099
  type            = "HTTP"
  address_version = "IPv4"
  comments        = "terraform acceptance test"
}

resource "barracudawaf_server" "t" {
  service_name = barracudawaf_service.t.name
  name         = "backend"
  ip_address   = "192.0.2.10"
  port         = 80
}
`, name, os.Getenv("BARRACUDAWAF_ACC_IP"))
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { accPreCheck(t) },
		ProtoV6ProviderFactories: factories,
		Steps: []resource.TestStep{
			{Config: cfg, Check: resource.TestCheckResourceAttr("barracudawaf_service.t", "port", "8099")},
			{ResourceName: "barracudawaf_service.t", ImportState: true, ImportStateId: name, ImportStateVerify: true},
			{ResourceName: "barracudawaf_server.t", ImportState: true, ImportStateId: name + "/backend", ImportStateVerify: true},
		},
	})
}
