# Terraform Provider for Barracuda Web Application Firewall

Manage Barracuda WAF configuration (virtual services, servers, content rules, security policies, certificates, system
settings, ...) with Terraform through the official **REST API v3.2**. Built with
[terraform-plugin-framework](https://github.com/hashicorp/terraform-plugin-framework); resources are generated from
Barracuda's published OpenAPI specification, so coverage tracks the API instead of drifting from it.

> **Status: v0.x, pre-release.** Unit and mock-server tests pass. It has **not yet been run against a real WAF 12.3**:
> see [COMPATIBILITY.md](COMPATIBILITY.md) before using it on anything but a lab device.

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

174 resources generated from `spec/v3.2`: 82 *collection* objects (create/read/update/delete/import, e.g. `barracudawaf_service`,
`barracudawaf_server`, `barracudawaf_content_rule`, `barracudawaf_security_policy`, `barracudawaf_trusted_server_certificate`) and
92 *singleton* settings (e.g. `barracudawaf_service_ssl_security`, `barracudawaf_system_dns`).
Singletons always exist on the device: creating one adopts and updates it, destroying it only removes it from state.
Not covered yet: 16 collections keyed by IP/network address, certificate file upload, logs/statistics, backups and import/export actions.
See [COMPATIBILITY.md](COMPATIBILITY.md).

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
