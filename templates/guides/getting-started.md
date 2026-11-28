---
page_title: "Getting started"
subcategory: "Guides"
description: |-
  Install the provider, connect to a WAF and create a first HTTPS service.
---

# Getting started

This guide creates a self-signed certificate, an HTTPS service and a back-end server on a Barracuda WAF.

## Prerequisites

- Terraform 1.0 or later (1.11 or later for write-only secret arguments).
- A Barracuda WAF with the REST API reachable on the management port (default 8443). The provider is verified on firmware 12.3.0.012.
- An administrator account for Terraform. Prefer a dedicated role-based administrator.
- A free service IP. Without the **Multi IP** feature the WAF accepts only its own system IP address for a service.

## 1. Configure the provider

```terraform
terraform {
  required_providers {
    barracudawaf = {
      source  = "lukaszsedek/barracudawaf"
      version = "~> 0.2"
    }
  }
}

provider "barracudawaf" {}
```

Pass the connection details through the environment, so the password never lands in a file:

```shell
export BARRACUDAWAF_HOST=waf.example.com
export BARRACUDAWAF_USERNAME=terraform
export BARRACUDAWAF_PASSWORD='...'
export BARRACUDAWAF_INSECURE=true   # lab only; use ca_cert in production
```

## 2. Describe the service

```terraform
variable "service_ip" {
  type = string
}

resource "barracudawaf_self_signed_certificate" "site" {
  name         = "site-cert"
  common_name  = "site.example.com"
  country_code = "US"
}

resource "barracudawaf_service" "site" {
  name            = "site"
  ip_address      = var.service_ip
  port            = 443
  type            = "HTTPS"
  address_version = "IPv4"
  certificate     = barracudawaf_self_signed_certificate.site.name
}

resource "barracudawaf_server" "backend" {
  service_name = barracudawaf_service.site.name
  name         = "backend-1"
  ip_address   = "192.168.10.11"
  port         = 8080
}

resource "barracudawaf_service_ssl_security" "tls" {
  service_name   = barracudawaf_service.site.name
  enable_ssl_3   = "No"
  enable_tls_1   = "No"
  enable_tls_1_1 = "No"
  enable_tls_1_2 = "Yes"
  enable_tls_1_3 = "Yes"
}
```

## 3. Apply

```shell
terraform init
terraform plan -var service_ip=10.0.0.10
terraform apply -var service_ip=10.0.0.10
```

Objects created by Terraform appear in the WAF web interface like any other. Changing one attribute in the configuration updates the object in place, unless the argument description says that it recreates the resource.

## Importing existing configuration

Objects are imported with their identifier: the parent names and the object name joined by `/`.

```shell
terraform import barracudawaf_service.site site
terraform import barracudawaf_server.backend site/backend-1
terraform import barracudawaf_service_ssl_security.tls site
```

Terraform 1.5 and later can also use `import` blocks. Values the WAF never returns (passwords, certificate material) cannot be imported; they stay unset until you configure them.

## Settings groups

Settings groups (for example `barracudawaf_service_ssl_security`) always exist on the device. `terraform apply` adopts them and `terraform destroy` only removes them from state; the device keeps its current values.

## Next steps

- [Certificates and Azure Key Vault](certificates-and-key-vault)
- [Data sources](data-sources)
- [Compatibility and limitations](compatibility-and-limitations)
