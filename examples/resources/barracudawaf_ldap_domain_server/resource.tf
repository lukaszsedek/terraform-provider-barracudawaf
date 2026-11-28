resource "barracudawaf_ldap_domain_server" "example" {
  realm_name = "example_realm_name"
  ip_address = "ldap_domain_server_example"
  base_dn = "example"
  bind_dn = "example"
}
