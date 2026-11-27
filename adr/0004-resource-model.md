# 0004. Resource naming, identity, singletons and import

Status: Accepted

## Decision
- Type name: `barracudawaf_<spec file in snake_case>` (e.g. `barracudawaf_service`, `barracudawaf_server`, `barracudawaf_service_ssl_security`).
- API attribute names map hyphen -> underscore (`ip-address` -> `ip_address`). Path parameters of parents become required attributes
  (`Web Application Name` -> `service_name`, other `Foo Name` -> `foo_name`), all `RequiresReplace`.
- Collection resource `id` = `parent/.../name`. Import with that id.
- Singleton resources (settings that always exist, e.g. `service_ssl_security`) are *adopted* on create (PUT), Read via GET,
  and on destroy only removed from state (the device keeps its settings). Documented per resource.
- All non-required attributes are `Optional` + `Computed` (the WAF fills defaults) with `UseStateForUnknown`; attributes only present in the POST body are `RequiresReplace`.
- Sensitive attributes (password, secret, private key, ...) are `Sensitive`; write-only values the API does not return are preserved from prior state.
- Integer attributes are Terraform numbers sent as strings (matches Barracuda's examples). Values are reconciled case-insensitively with config to avoid
  "inconsistent result" errors when the WAF normalizes (`yes` vs `Yes`).
