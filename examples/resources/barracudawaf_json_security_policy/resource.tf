resource "barracudawaf_json_security_policy" "example" {
  name = "json_security_policy_example"
  max_key_length = 1
  max_keys = 1
  max_value_length = 1
}
