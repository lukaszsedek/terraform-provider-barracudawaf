resource "barracudawaf_secure_browsing_policy" "example" {
  service_name = "example_service_name"
  name = "secure_browsing_policy_example"
  credential_server = "example"
  url = "example"
}
