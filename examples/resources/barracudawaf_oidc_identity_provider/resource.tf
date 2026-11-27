resource "barracudawaf_oidc_identity_provider" "example" {
  realm_name = "example_realm_name"
  name = "oidc_identity_provider_example"
  auth_endpoint = "example"
  client_id = "example"
  client_secret = "example"
  jwks_url = "example"
  openidc_issuer = "example"
  token_endpoint = "example"
}
