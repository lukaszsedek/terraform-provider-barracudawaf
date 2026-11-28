resource "barracudawaf_trap_receiver" "example" {
  ip_address = "trap_receiver_example"
  community_string = "example"
  port = 1
}
