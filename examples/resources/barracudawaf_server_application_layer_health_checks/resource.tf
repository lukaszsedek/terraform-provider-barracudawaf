resource "barracudawaf_server_application_layer_health_checks" "example" {
  service_name = "example_service_name"
  web_server_name = "example_web_server_name"
}
