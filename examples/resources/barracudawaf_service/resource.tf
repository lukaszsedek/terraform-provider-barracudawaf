# An HTTP virtual service on a free IP address of the WAF.
# Without the Multi IP feature the WAF accepts only its own system IP address.
resource "barracudawaf_service" "web" {
  name            = "web"
  ip_address      = "10.0.0.10"
  port            = 80
  type            = "HTTP"
  address_version = "IPv4"
  comments        = "managed by Terraform"
}

# An HTTPS service that uses a certificate that exists on the WAF.
resource "barracudawaf_service" "secure" {
  name            = "secure"
  ip_address      = "10.0.0.10"
  port            = 443
  type            = "HTTPS"
  address_version = "IPv4"
  certificate     = barracudawaf_self_signed_certificate.site.name
}
