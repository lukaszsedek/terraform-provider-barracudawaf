resource "barracudawaf_parameter_profile" "example" {
  service_name = "example_service_name"
  url_profile_name = "example_url_profile_name"
  name = "parameter_profile_example"
  parameter = "example"
  parameter_class = "example"
}
