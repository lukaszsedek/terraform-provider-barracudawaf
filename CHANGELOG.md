# Changelog

## Unreleased
- Certificate upload: `signed_certificate` (PEM or PKCS#12), `trusted_ca_certificate`, `trusted_server_certificate` (Base64 JSON, verified on firmware 12.3.0.012).
- Fix: an HTTPS service now reads back its `certificate` (the WAF reports it in the nested "SSL Security" group).
- Engine: `write_only` attributes keep the configured value; generator `required_attrs` / `write_only_attrs` overrides.
- Initial implementation: token-authenticated client, generic spec-driven resources (174), import, docs, mock-WAF test suite.
