resource "barracudawaf_preferred_client" "example" {
  rate_control_pool_name = "example_rate_control_pool_name"
  name = "preferred_client_example"
  ip_range = "example"
  weight = 1
}
