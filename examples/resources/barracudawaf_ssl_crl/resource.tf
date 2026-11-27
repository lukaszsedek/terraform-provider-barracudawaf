resource "barracudawaf_ssl_crl" "example" {
  service_name = "example_service_name"
  name = "ssl_crl_example"
  url = "example"
}
