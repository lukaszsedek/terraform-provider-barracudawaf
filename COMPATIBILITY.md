# Compatibility and known gaps

## Verified vs. assumed

| Area | Evidence | Verified on a real WAF 12.3? |
|------|----------|------------------------------|
| Login, token as Basic user, token refresh | Barracuda docs (REST API v3) + Barracuda's own Python scripts | No |
| Endpoints, methods, request fields | Official Swagger files for firmware **11.0**, API v3.2 | No (12.3 may add/rename fields) |
| Read shape `{"data":{name:{Group:{attr:v}}}}` | Barracuda's `waf-automation` scripts (services, ssl-security, servers) | No; flattened tolerantly |
| Error body `{"error": ...}` | Barracuda's Python client | No; falls back to raw text |
| Integers sent as strings (`"port":"80"`) | Barracuda's examples | No |
| Behaviour of everything above | In-process mock WAF + real `terraform` | Mock only |

**Before production use** run `make testacc` against a lab 12.3 device and report differences (open an issue with the
failing request/response, with secrets removed).

## Known gaps / limitations

- Not generated (16 collections whose key is an IP/network, not a `name`): admin_ip_range, destination_nat, geoip allowed/blocked networks,
  interface_route, jwt_public_keys, kerberos/ldap/radius/rsa domain servers, local_host, source_nat, static_route, trap_receiver, virtual_interface.
  The spec does not say which body field carries the key; needs a device check.
- Excluded on purpose: login/logout, logs, statistics, backups, import/export, firmware/Energize updates, certificate *file upload*
  (multipart, not in the Swagger files).
- Collection endpoints without a PUT in the spec (e.g. `local_users`, `network_acl`) force replacement on any change.
- Attribute values are strings/integers as in the spec; list-valued fields are only modelled where listed in
  `tools/specgen/overrides.json` (`service_ssl_security.domain`, `.sni_certificate`). Other multi-valued fields appear as comma-joined strings.
- Required-ness comes from the spec; WAF-side cross-field validation errors are surfaced as API errors at apply time.
- Singleton destroy does not reset the device to defaults.
- Writes are serialized; large applies are slower than `-parallelism` suggests, by design (ADR 0003).
- Changes made on the WAF GUI are picked up by `terraform plan` only for attributes present in the spec.
