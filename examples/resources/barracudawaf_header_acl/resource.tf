resource "barracudawaf_header_acl" "example" {
  service_name = "example_service_name"
  name = "header_acl_example"
  header_name = "example"
}
