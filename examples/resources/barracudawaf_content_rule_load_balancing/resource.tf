resource "barracudawaf_content_rule_load_balancing" "example" {
  service_name = "example_service_name"
  rule_group_name = "example_rule_group_name"
}
