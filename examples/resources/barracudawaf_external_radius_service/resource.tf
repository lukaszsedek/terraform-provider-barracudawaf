resource "barracudawaf_external_radius_service" "example" {
  name = "external_radius_service_example"
  default_role = "example"
  server_ip = "example"
}
