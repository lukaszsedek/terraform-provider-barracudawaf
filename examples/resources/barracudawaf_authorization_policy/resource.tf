resource "barracudawaf_authorization_policy" "example" {
  service_name = "example_service_name"
  name = "authorization_policy_example"
  url = "example"
}
