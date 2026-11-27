resource "barracudawaf_external_ldap_service" "example" {
  name = "external_ldap_service_example"
  bind_dn = "example"
  default_role = "None"
  encryption = "None"
  group_member_uid_attribute = "example"
  ip_address = "example"
}
