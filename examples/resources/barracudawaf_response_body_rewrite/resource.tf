resource "barracudawaf_response_body_rewrite" "example" {
  service_name = "example_service_name"
  name = "response_body_rewrite_example"
  host = "example"
  search_string = "example"
  sequence_number = 1
  url = "example"
}
