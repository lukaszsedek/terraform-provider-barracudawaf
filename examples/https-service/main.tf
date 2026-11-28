# HTTPS virtual service with a self-signed certificate, one backend and a hardened TLS policy.
# Tested against firmware 12.3.0.012 (see internal/provider/acc_https_test.go).
terraform {
  required_providers {
    barracudawaf = { source = "lukaszsedek/barracudawaf" }
  }
}

provider "barracudawaf" {} # BARRACUDAWAF_HOST / _USERNAME / _PASSWORD / _INSECURE

variable "service_ip" { type = string } # a free IP on the WAF

resource "barracudawaf_self_signed_certificate" "site" {
  name         = "site-cert"
  common_name  = "site.example.com"
  country_code = "US"
}

resource "barracudawaf_service" "site" {
  name            = "site-https"
  ip_address      = var.service_ip
  port            = 8446
  type            = "HTTPS"
  address_version = "IPv4"
  certificate     = barracudawaf_self_signed_certificate.site.name
}

resource "barracudawaf_server" "backend" {
  service_name = barracudawaf_service.site.name
  name         = "backend"
  ip_address   = "192.0.2.10"
  port         = 80
}

resource "barracudawaf_service_ssl_security" "site" {
  service_name   = barracudawaf_service.site.name
  enable_ssl_3   = "No"
  enable_tls_1   = "No"
  enable_tls_1_1 = "No"
  enable_tls_1_2 = "Yes"
  enable_tls_1_3 = "Yes"
}
