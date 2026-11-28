resource "barracudawaf_radius_server" "example" {
  realm_name = "example_realm_name"
  ip_address = "radius_server_example"
}
