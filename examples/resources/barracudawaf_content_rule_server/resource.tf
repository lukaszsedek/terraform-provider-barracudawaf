resource "barracudawaf_content_rule_server" "example" {
  service_name = "example_service_name"
  rule_group_name = "example_rule_group_name"
  name = "content_rule_server_example"
}
