resource "barracudawaf_network_vlan" "example" {
  name = "network_vlan_example"
  interface = "example"
  vlan_id = 1
  vsite = "System"
}
