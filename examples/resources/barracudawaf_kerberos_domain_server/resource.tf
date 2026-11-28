resource "barracudawaf_kerberos_domain_server" "example" {
  realm_name = "example_realm_name"
  ip_address = "kerberos_domain_server_example"
  kdc_name = "example"
}
