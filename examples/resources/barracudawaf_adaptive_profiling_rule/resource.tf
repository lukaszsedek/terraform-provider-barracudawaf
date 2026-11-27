resource "barracudawaf_adaptive_profiling_rule" "example" {
  service_name = "example_service_name"
  name = "adaptive_profiling_rule_example"
  host = "example"
  url = "example"
}
