---
page_title: "Certificates and Azure Key Vault"
subcategory: "Guides"
description: |-
  Upload certificates, keys and CA certificates to the WAF from files or from Azure Key Vault.
---

# Certificates and Azure Key Vault

The provider can create or upload every kind of certificate that services use. Uploads are plain JSON with Base64 text, verified on firmware 12.3.0.012.

| Resource | Purpose | Input |
|----------|---------|-------|
| `barracudawaf_self_signed_certificate` | Generated on the WAF | Name, subject fields |
| `barracudawaf_signed_certificate` | Your certificate and private key | PEM (certificate and key) or a PKCS#12 bundle, Base64 |
| `barracudawaf_trusted_ca_certificate` | CA that the WAF trusts | Base64 PEM |
| `barracudawaf_trusted_server_certificate` | Certificate of a back-end server | Base64 PEM |

All of them are **create-only**: any change to the certificate content recreates the object.

## Azure Key Vault

A Key Vault certificate is exposed as a secret that holds a Base64 PKCS#12 (PFX) bundle. Pass it straight to the WAF:

```terraform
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

resource "barracudawaf_service" "site" {
  name            = "site"
  ip_address      = var.service_ip
  port            = 443
  type            = "HTTPS"
  address_version = "IPv4"
  certificate     = barracudawaf_signed_certificate.site.name
}
```

The WAF requires `key_type`, `assign_associated_key` and `allow_private_key_export` when you upload a signed certificate, although the API specification does not say so.

## Keeping secrets out of the state

Arguments such as `signed_certificate`, `certificate_key` and `certificate_password` are stored in Terraform state because the provider keeps what you configured. With Terraform 1.11 or later, use the write-only twins instead. They are sent to the WAF on create and are **never stored** in the plan or the state:

```terraform
resource "barracudawaf_signed_certificate" "site" {
  name                     = "site"
  certificate_type         = "PKCS12 Token"
  signed_certificate_wo    = data.azurerm_key_vault_secret.site.value
  certificate_password_wo  = var.pfx_password
  secrets_version          = "2024-12" # change to re-upload
  key_type                 = "RSA"
  assign_associated_key    = "No"
  allow_private_key_export = "No"
}
```

Set only one of an argument and its `_wo` twin. Because a write-only value is not stored, Terraform cannot detect that it changed. Change `secrets_version` to recreate the certificate with the new value.

## PEM files

```terraform
resource "barracudawaf_signed_certificate" "from_pem" {
  name                     = "site-pem"
  certificate_type         = "PEM Certificate"
  signed_certificate       = base64encode(file("site.pem"))
  certificate_key          = base64encode(file("site.key"))
  key_type                 = "RSA"
  assign_associated_key    = "No"
  allow_private_key_export = "No"
}
```

## Renewal

The WAF refuses to delete a certificate that a service uses (HTTP 406, "Certificate is bound to at least one of the Services"). Because uploaded certificates are create-only, renewing one under the same name therefore fails.

Verified on firmware 12.3.0.012: put a version in the certificate name and let Terraform create the new certificate first. The service switches to it in place and the old certificate is deleted last:

```terraform
variable "cert_version" {
  type = string # for example the Key Vault secret version, or "2025-01"
}

resource "barracudawaf_signed_certificate" "site" {
  name                     = "site-${var.cert_version}"
  certificate_type         = "PKCS12 Token"
  signed_certificate       = data.azurerm_key_vault_secret.site.value
  key_type                 = "RSA"
  assign_associated_key    = "No"
  allow_private_key_export = "No"

  lifecycle {
    create_before_destroy = true
  }
}

resource "barracudawaf_service" "site" {
  name            = "site"
  ip_address      = var.service_ip
  port            = 443
  type            = "HTTPS"
  address_version = "IPv4"
  certificate     = barracudawaf_signed_certificate.site.name
}
```

Services created with Terraform can change their `certificate` in place; the provider sends it through the service's SSL settings.
