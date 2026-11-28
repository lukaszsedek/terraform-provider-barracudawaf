# Generates a self-signed certificate on the WAF. Any change recreates it.
resource "barracudawaf_self_signed_certificate" "site" {
  name         = "site-cert"
  common_name  = "site.example.com"
  country_code = "US"
  key_size     = "2048"
}
