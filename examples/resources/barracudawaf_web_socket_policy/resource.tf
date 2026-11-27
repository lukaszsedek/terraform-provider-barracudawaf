resource "barracudawaf_web_socket_policy" "example" {
  service_name = "example_service_name"
  name = "web_socket_policy_example"
  host = "example"
  url = "example"
}
