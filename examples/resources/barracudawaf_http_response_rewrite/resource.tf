resource "barracudawaf_http_response_rewrite" "example" {
  service_name = "example_service_name"
  name = "http_response_rewrite_example"
  action = "Insert Header"
  sequence_number = 1
}
