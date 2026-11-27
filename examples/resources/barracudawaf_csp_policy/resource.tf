resource "barracudawaf_csp_policy" "example" {
  service_name = "example_service_name"
  rule_name = "example_rule_name"
  csp_policy_name = "csp_policy_example"
}
