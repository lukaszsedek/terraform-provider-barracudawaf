resource "barracudawaf_static_route" "example" {
  ip_address = "static_route_example"
  gateway = "example"
  netmask = "example"
  vsite = "System"
}
