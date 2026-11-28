---
page_title: "Compatibility and limitations"
subcategory: "Guides"
description: |-
  What was verified on a real device, what was not, and the known limitations of this provider.
---

# Compatibility and limitations

## What is verified

The provider is generated from the official Barracuda REST API v3 specification (firmware 11.0) and every generated resource is exercised against a real WAF running firmware **12.3.0.012 (2025-09-17)**, REST API v3.2:

- objects with a name: create, update in place, import, destroy;
- settings groups below a service or policy: set, change, import;
- device-wide settings: read-only import and data source reads (they are never written by the tests);
- HTTPS services with a certificate and TLS settings, and certificate upload (PEM and PKCS#12).

Other firmware versions are not tested. Please open an issue with the error message if something differs on your version.

## Resources that are not exercised

| Resource | Why |
|----------|-----|
| `network_acl`, `network_vlan`, `bond`, `cluster`, `cluster_nodes`, `global_acl`, `admin_ip_range`, `interface_route`, `static_route`, `source_nat`, `destination_nat`, `virtual_interface` | A wrong value can cut off management access or change routing or clustering. Never written by the tests: use with care. |
| `kerberos_domain_server`, `ldap_domain_server`, `radius_server`, `rsa_server`, `oidc_identity_provider` | The WAF refuses to delete the primary server or provider until its realm or service is deleted. Destroy the parent as well. |
| `access_rule`, `saml_identity_provider`, `jwt_url_profile`, `secure_browsing_policy` | Need pre-existing referenced objects or a reachable identity provider. |
| `server_ssl_policy`, `content_rule_server_ssl_policy`, `service_ssl_client_authentication`, `service_ssl_ocsp` | Need an HTTPS service with a certificate and SSL enabled. |
| `supply_chain_sub_resource_integrity` | The paths in the specification do not line up. |

Known issues: `csp_policy` is not found after an in-place update (use `-replace`), and the format of the `url_optimizer` `start_token` is undocumented.

## Not provided

- Certificate upload for OCSP stapling and the system management certificate.
- Logs, statistics, backups, import/export and firmware update actions: they are actions or live data, not configuration.

## Behaviour to know

- **Only configured arguments are sent on update.** Values the WAF computes are never echoed back. Removing an argument from the configuration does not reset it on the device.
- **Settings groups** always exist on the device. Destroying one removes it from state only.
- **Create-only objects** (certificates, `self_signed_certificate`) are recreated on any change.
- **Writes are serialized**, because the WAF is not designed for parallel configuration changes.
- **Multi IP**: a service can only use the WAF's system IP address unless Multi IP is enabled.
- **List order** of multi-valued settings is whatever the WAF returns.
- **Enum values** are documented but validated by the WAF at apply time.
- **Secrets** the API never returns are kept in state as configured. Use the `*_wo` write-only arguments (Terraform 1.11 or later) where available.
