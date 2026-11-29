# Changelog

## 0.2.3
- New resource `barracudawaf_system_multi_ip` and service attribute `cloud_ip_select` (the WAF's Multi-IP feature, needed for a service on an IP other than the system IP). Verified against a real WAF (firmware 12.3.0.012): enabling Multi-IP works once the Azure configuration (`barracudawaf_system_azure_configuration`) holds credentials. Creating a service on an extra IP was refused by the WAF in our Azure lab ("Could not allocate IP"), so treat that part as unverified.
- Guide "Extra service IPs and the LAN NIC (Azure)": service IPs belong to the WAN subnet, the LAN NIC carries traffic to backends. A reverse-proxy request from the internet through the WAN side to a backend in the LAN subnet was verified.
- `barracudawaf_static_route` in the default vsite is refused for a LAN gateway ("Gateway is not reachable from this Vsite"); use a vsite on the LAN interface. Documented in COMPATIBILITY.md.
- Secrets now marked sensitive: `storage_account_key` (Azure configuration), `cloud_syslog_token`, `oms_key`, `policy_sas_key` (syslog server) and `cookie_encryption_key`.

## 0.2.2
- New provider argument `timeout` (seconds, env `BARRACUDAWAF_TIMEOUT`) and a longer default (180 s, was 60 s). Network changes such as setting the LAN IP can take over a minute to be applied; the WAF applied the change but the provider had already given up.
- Fix: when the WAF drops a setting from a PUT (seen with `enable_hsts` right after the SSL/TLS preset changed), the provider now sends the values the WAF did not keep once more before reading the object back, instead of failing with "inconsistent result after apply".

## 0.2.1
- Fix: replacing a resource (or re-creating a tainted one) no longer reuses old server-assigned values for attributes that force replacement. This caused "inconsistent result after apply ... san_certificate: new element 1 has appeared" on `barracudawaf_self_signed_certificate`, because the WAF adds the common name to the SAN list itself.

## 0.2.0
- Data sources for every resource (187) and `<name>_list` data sources for every object type (names, sorted).
- 15 IP/key-addressed resources (geoip networks, trap receiver, local host, JWT public keys, static/interface routes, NAT, domain servers, ...).
- Write-only twins (`signed_certificate_wo`, `certificate_key_wo`, `certificate_password_wo`) and `secrets_version` for certificate upload (Terraform 1.11+).
- A service's `certificate`/`ecdsa_certificate` can be changed in place (sent through the SSL settings; the WAF rejects them on PUT of the service).
- Registry documentation: provider overview, five guides, subcategories, real examples.
- Certificate upload: `signed_certificate` (PEM or PKCS#12), `trusted_ca_certificate`, `trusted_server_certificate` (Base64 JSON, verified on firmware 12.3.0.012).
- Fix: an HTTPS service now reads back its `certificate` (the WAF reports it in the nested "SSL Security" group).
- Engine: `write_only` attributes keep the configured value; generator `required_attrs` / `write_only_attrs` overrides.

## 0.1.0
- Initial implementation: token-authenticated client, generic spec-driven resources (174), import, docs, mock-WAF test suite.
