# 0001. Use terraform-plugin-framework

Status: Accepted

## Context
HashiCorp ships two provider SDKs: the legacy `terraform-plugin-sdk/v2` and the current
`terraform-plugin-framework` (protocol 6). The abandoned community provider uses the legacy SDK.

## Decision
Use `terraform-plugin-framework`, with `terraform-plugin-testing` for tests and `tfplugindocs` for docs.

## Consequences
- Recommended by HashiCorp for all new providers; better null/unknown handling and plan modifiers.
- Requires Terraform >= 1.0 (protocol 6).
- Fewer community snippets than SDKv2, but the registry requirements are identical.

## Alternatives
`terraform-plugin-sdk/v2`: rejected, maintenance mode.
