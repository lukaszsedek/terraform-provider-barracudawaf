resource "barracudawaf_self_signed_certificate" "example" {
  name = "self_signed_certificate_example"
  common_name = "example"
  country_code = "example"
}
