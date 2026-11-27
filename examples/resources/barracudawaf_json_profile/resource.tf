resource "barracudawaf_json_profile" "example" {
  service_name = "example_service_name"
  name = "json_profile_example"
  host_match = "example"
  method = ["example"]
  url_match = "example"
}
