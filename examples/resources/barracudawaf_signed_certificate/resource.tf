resource "barracudawaf_signed_certificate" "example" {
  name = "signed_certificate_example"
  allow_private_key_export = "Yes"
  assign_associated_key = "Yes"
  key_type = "RSA"
}
