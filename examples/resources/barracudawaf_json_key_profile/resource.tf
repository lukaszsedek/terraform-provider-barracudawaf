resource "barracudawaf_json_key_profile" "example" {
  service_name = "example_service_name"
  json_profile_name = "example_json_profile_name"
  name = "json_key_profile_example"
  key = "example"
  value_class = "CommentSpam"
}
