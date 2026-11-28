resource "barracudawaf_interface_route" "example" {
  ip_address = "interface_route_example"
  interface = "example"
  netmask = "example"
  vsite = "System"
}
