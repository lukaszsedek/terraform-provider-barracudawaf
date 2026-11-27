resource "barracudawaf_url_policy" "example" {
  service_name = "example_service_name"
  name = "url_policy_example"
  url = "example"
}
