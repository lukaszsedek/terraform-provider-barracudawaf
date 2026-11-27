resource "barracudawaf_http_request_rewrite" "example" {
  service_name = "example_service_name"
  name = "http_request_rewrite_example"
  sequence_number = 1
}
