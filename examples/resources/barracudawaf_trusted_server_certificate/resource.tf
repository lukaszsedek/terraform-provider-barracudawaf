# The certificate of a back-end server that the WAF should trust (Base64 encoded PEM).
resource "barracudawaf_trusted_server_certificate" "backend" {
  name        = "backend-cert"
  certificate = base64encode(file("backend.pem"))
}
