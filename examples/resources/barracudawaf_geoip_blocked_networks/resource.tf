resource "barracudawaf_geoip_blocked_networks" "example" {
  service_name = "example_service_name"
  block_ip = "geoip_blocked_networks_example"
  block_netmask = "example"
}
