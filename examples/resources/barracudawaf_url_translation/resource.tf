resource "barracudawaf_url_translation" "example" {
  service_name = "example_service_name"
  name = "url_translation_example"
  inside_domain = "example"
  inside_prefix = "example"
  outside_domain = "example"
  outside_prefix = "example"
}
