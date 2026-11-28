resource "barracudawaf_source_nat" "example" {
  pre_source_address = "source_nat_example"
  outgoing_interface = "example"
  post_source_address = "example"
  pre_source_netmask = "example"
  protocol = "TCP/UDP"
  vsite = "default"
}
