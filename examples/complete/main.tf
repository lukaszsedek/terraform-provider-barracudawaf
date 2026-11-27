# A load-balanced HTTPS virtual service. Adjust IPs/certificate names to your lab device.
terraform {
  required_providers {
    barracudawaf = { source = "lukaszsedek/barracudawaf" }
  }
}

provider "barracudawaf" {} # BARRACUDAWAF_HOST / _USERNAME / _PASSWORD / _INSECURE

resource "barracudawaf_service" "shop" {
  name            = "shop"
  ip_address      = "10.10.0.50"
  port            = 443
  type            = "HTTPS"
  address_version = "IPv4"
  certificate     = "shop_cert" # must already exist on the WAF
  comments        = "managed by Terraform"
}

resource "barracudawaf_server" "backend_a" {
  service_name = barracudawaf_service.shop.name
  name         = "backend-a"
  ip_address   = "192.168.10.11"
  port         = 8080
}

resource "barracudawaf_server" "backend_b" {
  service_name = barracudawaf_service.shop.name
  name         = "backend-b"
  ip_address   = "192.168.10.12"
  port         = 8080
}
