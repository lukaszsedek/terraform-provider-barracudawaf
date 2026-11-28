# Upload certificates from Azure Key Vault (or any Base64 source) and use one on an HTTPS service.
# Verified against firmware 12.3.0.012. Secrets end up in Terraform state: use an encrypted backend.
terraform {
  required_providers {
    barracudawaf = { source = "lukaszsedek/barracudawaf" }
    azurerm      = { source = "hashicorp/azurerm" }
  }
}

provider "barracudawaf" {}
provider "azurerm" {
  features {}
}

variable "key_vault_id" { type = string }
variable "service_ip" { type = string }

# Key Vault certificates are exposed as a Base64 PKCS#12 secret with an empty password.
data "azurerm_key_vault_secret" "site" {
  name         = "site-cert"
  key_vault_id = var.key_vault_id
}

resource "barracudawaf_signed_certificate" "site" {
  name                     = "site"
  certificate_type         = "PKCS12 Token"
  signed_certificate       = data.azurerm_key_vault_secret.site.value
  certificate_password     = "" # set if the PFX is password protected
  key_type                 = "RSA"
  assign_associated_key    = "No"
  allow_private_key_export = "No"
}

# PEM variant:
#   certificate_type   = "PEM Certificate"
#   signed_certificate = base64encode(file("site.pem"))
#   certificate_key    = base64encode(file("site.key"))

resource "barracudawaf_trusted_ca_certificate" "corp_ca" {
  name        = "corp-ca"
  certificate = base64encode(file("corp-ca.pem"))
}

resource "barracudawaf_service" "site" {
  name            = "site-https"
  ip_address      = var.service_ip
  port            = 443
  type            = "HTTPS"
  address_version = "IPv4"
  certificate     = barracudawaf_signed_certificate.site.name
}
