resource "barracudawaf_destination_nat" "example" {
  pre_destination_address = "destination_nat_example"
  incoming_interface = "example"
  post_destination_address = "example"
  pre_destination_netmask = "example"
  protocol = "TCP/UDP"
  vsite = "default"
}
