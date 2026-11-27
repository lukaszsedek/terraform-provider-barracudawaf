resource "barracudawaf_url_encryption_rule" "example" {
  service_name = "example_service_name"
  name = "url_encryption_rule_example"
  host = "example"
  url = "example"
}
