# Terraform Provider for Barracuda Web Application Firewall

Manage Barracuda WAF configuration (virtual services, servers, content rules, security policies, certificates, system
settings, ...) with Terraform through the official **REST API v3.2**. Built with
[terraform-plugin-framework](https://github.com/hashicorp/terraform-plugin-framework); resources are generated from
Barracuda's published OpenAPI specification, so coverage tracks the API instead of drifting from it.

> **Status: v0.x, pre-release.** Tested against a real Barracuda WAF (see [Test status](#test-status)); 16 of the 172
> resources are not exercised and a few have known gaps, all listed in [COMPATIBILITY.md](COMPATIBILITY.md).
> Try it on a lab device before production.

## Quick start

```hcl
terraform {
  required_providers {
    barracudawaf = { source = "lukaszsedek/barracudawaf" }
  }
}

provider "barracudawaf" {
  host     = "waf.example.com"   # or BARRACUDAWAF_HOST
  username = "admin"             # or BARRACUDAWAF_USERNAME
  password = var.waf_password    # or BARRACUDAWAF_PASSWORD
  insecure = true                # default management cert is self-signed; prefer ca_cert
}

resource "barracudawaf_service" "web" {
  name            = "web"
  ip_address      = "10.0.0.10"
  port            = 80
  type            = "HTTP"
  address_version = "IPv4"
}

resource "barracudawaf_server" "backend" {
  service_name = barracudawaf_service.web.name
  name         = "backend1"
  ip_address   = "192.168.1.5"
  port         = 8080
}
```

Full reference: [docs/](docs/index.md). A larger example is in [examples/complete](examples/complete/main.tf).

## What is covered

172 resources generated from `spec/v3.2`: 82 *collection* objects (create/read/update/delete/import, e.g. `barracudawaf_service`,
`barracudawaf_server`, `barracudawaf_content_rule`, `barracudawaf_security_policy`, `barracudawaf_trusted_server_certificate`) and
90 *singleton* settings (e.g. `barracudawaf_service_ssl_security`, `barracudawaf_system_dns`).
Singletons always exist on the device: creating one adopts and updates it, destroying it only removes it from state.
Certificates (`signed_certificate` as PEM or PKCS#12/PFX, `trusted_ca_certificate`, `trusted_server_certificate`) are uploaded as Base64 text, so values can come straight from Azure Key Vault; see [examples/certificates](examples/certificates).
Not covered yet: 16 collections keyed by IP/network address, OCSP-stapling and management-certificate upload, logs/statistics, backups and import/export actions.
See [COMPATIBILITY.md](COMPATIBILITY.md).

## Test status

| Suite | What it proves | Result |
|-------|----------------|--------|
| Unit + mock-WAF tests (`make test`, runs real Terraform) | client, engine, generator, lifecycle against an in-process fake | passing, `-race` |
| Real-device acceptance run, every resource (`make testacc` / `scripts/runner.sh`) | create/update/import/destroy (collections), set+import (settings groups), read-only import (device-wide settings) | **153 passed, 0 failed, 16 skipped** of 172 (the 3 certificate-upload resources are skipped in the generic run and covered, passing, by `TestAccCertificateUpload` together with `TestAccHTTPSService`) |

The 16 skipped resources need extra infrastructure (certificates, SAML, referenced objects) or could cut off management
access, or have documented issues; the list and reasons are in [COMPATIBILITY.md](COMPATIBILITY.md). The device was a single
lab VM; it runs firmware 12.3.0.012 (2025-09-17), as reported by the maintainer (the test run itself did not record it).

## Import

Collection objects: `terraform import barracudawaf_server.backend <service_name>/<name>` (parent names, then the object name).
Singletons: the parent names joined by `/` (for example the service name).

## Development

Requires Go and Terraform.

```sh
make test       # unit + mock-WAF provider tests (runs real terraform)
make generate   # regenerate resources.json, examples and docs from spec/v3.2
make lint
make testacc    # acceptance tests against a real lab WAF (see internal/provider/acc_test.go)
```

Layout: `internal/client` (HTTP/auth), `internal/engine` (generic resource), `internal/provider` (provider config),
`internal/mockwaf` (test double), `tools/specgen` (spec -> resource definitions), `adr/` (architecture decisions).
Contributions: see [CONTRIBUTING.md](CONTRIBUTING.md). Security: never put credentials in state-visible attributes; the provider password is marked sensitive.

## License
MIT. The vendored API specification in `spec/` is MIT, Copyright (c) 2020 Barracuda Networks. This project is unofficial and not affiliated with Barracuda Networks.
