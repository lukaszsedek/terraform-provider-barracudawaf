resource "barracudawaf_session_identifiers" "example" {
  name = "session_identifiers_example"
  token_name = "example"
  token_type = "Parameter"
}
