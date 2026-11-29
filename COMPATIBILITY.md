# Compatibility and known gaps

## What was verified, and against what

Every generated resource is exercised against a **real Barracuda WAF** (a lab VM, REST API v3.2) by
`internal/provider/acc_all_test.go` (`scripts/runner.sh` + `make testacc`):

- **Collections** (objects with a name): create -> update in place -> import -> destroy, with plan-is-empty and
  import-equals-state checks, under a `tfacc` name prefix. Parent objects are created automatically.
- **Settings below a service/policy/server**: set on a fixture object (one attribute is changed in place), then imported.
- **Device-wide settings** (no parent, e.g. DNS, management access): **read-only import only**. They are never written by the tests.
- The lab VM runs firmware **12.3.0.012 (2025-09-17)**, as reported by the owner (the tests themselves did not record it);
  the vendored spec is firmware 11.0. Other firmware versions are untested. Differences in
  your version show up as acceptance-test failures: please report them.

HTTPS services with a certificate and a TLS policy, and certificate upload, are covered by `TestAccHTTPSService` and
`TestAccCertificateUpload` (passing).

Result of the last full run: see the "Test status" section of the README (numbers are written by the maintainer after each run).

## Resources that are not exercised (skipped) and why

| Resource | Reason |
|----------|--------|
| `network_acl`, `network_vlan`, `bond`, `cluster`, `cluster_nodes`, `global_acl` | A wrong value can cut off management access or change clustering; never written on a shared device. Untested, use with care. |
| `admin_ip_range`, `interface_route`, `static_route`, `source_nat`, `destination_nat`, `virtual_interface` | Can cut off management access or change routing; never written on a shared device. Untested, use with care. |
| `kerberos_domain_server`, `ldap_domain_server`, `radius_server`, `rsa_server` | The WAF refuses to delete the primary server unless its realm is deleted; the generic create/destroy cycle cannot complete. |
| `access_rule` | Needs a service that uses a SAML authentication service. |
| `jwt_url_profile`, `secure_browsing_policy` | Need pre-existing referenced objects (JWT validator policy / credential server). |
| `saml_identity_provider` | Needs a reachable identity-provider metadata URL. |
| `oidc_identity_provider` | The WAF refuses to delete a primary identity provider until its service is deleted; `terraform destroy` of the provider alone fails until the service is removed. |
| `server_ssl_policy`, `content_rule_server_ssl_policy`, `service_ssl_client_authentication`, `service_ssl_ocsp` | Need an HTTPS service with a certificate and SSL enabled. |
| `supply_chain_sub_resource_integrity` | The spec places it under `/supply-chain-rules/{rule}` but the parent is created under `/client-side-protection`; the paths do not line up. |
| `csp_policy` | **Known issue**: the object is not found after an in-place update (PUT). Create/read/import/destroy work; avoid changing attributes in place until investigated (use `-replace`). |
| `url_optimizer` | **Known gap**: the accepted format of `start_token` is undocumented; no tried value was accepted by the WAF. |

## Not provided

- OCSP-stapling certificate upload (`signed_certificate_ocsp_stapling`) and `system_trusted_management_certificate`: not generated, untested.
  Certificate upload for `signed_certificate`, `trusted_ca_certificate` and `trusted_server_certificate` **is** provided and verified
  (PEM and PKCS#12/PFX with password, Base64 encoded; the WAF requires `key_type`, `assign_associated_key` and `allow_private_key_export`
  for signed certificates and does not report `assign_associated_key` faithfully, so the configured value is kept).
  Uploaded objects are create-only (a change recreates them). `self_signed_certificate` is create-only too.
- Logs, statistics, backups, import/export, firmware/Energize updates.

## Behaviour you should know

- **Only attributes you configure are sent on update.** Values the WAF computes are never echoed back (the WAF rejects e.g. an empty hostname).
  Removing an attribute from the configuration does not reset it on the device.
- **Settings groups are singletons**: `terraform destroy` removes them from state only; the device keeps its settings.
- `service` does not read back `dps_enabled` (not returned by the API); it is ignored in import verification.
- 89 attributes the WAF returns as JSON arrays are modelled as lists (derived from real responses); other multi-valued
  fields, if any, appear as comma-joined strings. List order is whatever the WAF returns.
- Writes are serialized (one at a time) because the WAF is not designed for parallel configuration changes.
- Enum values are documented in descriptions but not validated client-side; the WAF is the validator and its message is shown.
- Cross-field rules are enforced by the WAF only at apply time (e.g. an action that requires another attribute).
- `service_ssl_security`: to set protocols (`enable_tls_1_2`, ...) or ciphers yourself, also set
  `ssl_tls_presets = "Use Configured Values"`. With a preset such as "Mozilla Intermediate Compatibility" the WAF rejects
  those attributes (HTTP 406 "Please set the SSL/TLS Quick Settings to 'Use Configured Values'").
- `static_route`: the WAF refuses a gateway that its vsite cannot reach. In the `default` vsite (WAN) a LAN gateway is rejected with
  "Gateway is not reachable from this Vsite"; routes towards LAN networks need a vsite on the LAN interface (not verified).
- Multi-IP on Azure: `system_multi_ip` needs `system_azure_configuration` credentials first (service principal or managed identity
  with the identity's client ID). A service on an extra IP failed in our lab with "Could not allocate IP"; see the guide.
