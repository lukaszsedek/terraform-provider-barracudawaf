resource "barracudawaf_trusted_host" "example" {
  trusted_host_group_name = "example_trusted_host_group_name"
  name = "trusted_host_example"
}
