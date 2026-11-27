resource "barracudawaf_content_rule_server_application_layer_health_checks" "example" {
  service_name = "example_service_name"
  rule_group_name = "example_rule_group_name"
  web_server_name = "example_web_server_name"
}
