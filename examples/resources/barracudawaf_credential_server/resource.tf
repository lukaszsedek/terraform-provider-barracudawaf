resource "barracudawaf_credential_server" "example" {
  name = "credential_server_example"
  armored_browser_type = "Quarri - Protect on Q"
  ip_address = "example"
  policy_name = "example"
}
