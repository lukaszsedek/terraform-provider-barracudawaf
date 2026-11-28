# A CA certificate (Base64 encoded PEM) that the WAF should trust.
resource "barracudawaf_trusted_ca_certificate" "corp_ca" {
  name        = "corp-ca"
  certificate = base64encode(file("corp-ca.pem"))
}
