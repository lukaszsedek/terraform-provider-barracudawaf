# Upload a PKCS#12 (PFX) bundle, for example the Base64 secret that Azure Key Vault
# creates for a certificate. The WAF requires key_type, assign_associated_key and
# allow_private_key_export.
data "azurerm_key_vault_secret" "site" {
  name         = "site-cert"
  key_vault_id = var.key_vault_id
}

resource "barracudawaf_signed_certificate" "site" {
  name                     = "site"
  certificate_type         = "PKCS12 Token"
  signed_certificate_wo    = data.azurerm_key_vault_secret.site.value # write-only: never stored in state
  certificate_password_wo  = var.pfx_password                          # write-only (Terraform 1.11+)
  secrets_version          = "1"                                       # change it to re-upload
  key_type                 = "RSA"
  assign_associated_key    = "No"
  allow_private_key_export = "No"
}

# PEM variant: both values are Base64 text.
resource "barracudawaf_signed_certificate" "from_pem" {
  name                     = "site-pem"
  certificate_type         = "PEM Certificate"
  signed_certificate       = base64encode(file("site.pem"))
  certificate_key          = base64encode(file("site.key"))
  key_type                 = "RSA"
  assign_associated_key    = "No"
  allow_private_key_export = "No"
}
