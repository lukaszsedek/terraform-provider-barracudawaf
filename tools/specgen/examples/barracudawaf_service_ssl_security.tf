# TLS settings of a service. Settings groups always exist on the device: creating the resource
# adopts and updates them, and destroying it only removes it from Terraform state.
resource "barracudawaf_service_ssl_security" "tls" {
  service_name   = barracudawaf_service.secure.name
  certificate    = barracudawaf_self_signed_certificate.site.name
  enable_ssl_3   = "No"
  enable_tls_1   = "No"
  enable_tls_1_1 = "No"
  enable_tls_1_2 = "Yes"
  enable_tls_1_3 = "Yes"
}
