resource "barracudawaf_server_load_balancing" "example" {
  service_name = "example_service_name"
  web_server_name = "example_web_server_name"
}
