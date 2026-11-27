resource "barracudawaf_jwt_url_profile" "example" {
  service_name = "example_service_name"
  name = "jwt_url_profile_example"
  extended_match = "example"
  host_match = "example"
  url = "example"
  validator_policy = "example"
}
