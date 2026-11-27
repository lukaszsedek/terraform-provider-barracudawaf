resource "barracudawaf_url_profile" "example" {
  service_name = "example_service_name"
  name = "url_profile_example"
  url = "example"
}
