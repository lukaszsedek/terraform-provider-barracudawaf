resource "barracudawaf_geoip_allowed_networks" "example" {
  service_name = "example_service_name"
  allow_ip = "geoip_allowed_networks_example"
  allow_netmask = "example"
}
