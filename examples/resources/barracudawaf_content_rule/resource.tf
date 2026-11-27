resource "barracudawaf_content_rule" "example" {
  service_name = "example_service_name"
  name = "content_rule_example"
  host_match = "example"
  url_match = "example"
}
