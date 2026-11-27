# 0002. Generate resource definitions from the official OpenAPI spec

Status: Accepted

## Context
Barracuda publishes Swagger 2.0 files for REST API v3.2 (MIT, `barracudanetworks/waf-automation`).
They describe ~100 collection objects and ~100 singleton settings (723 operations). Hand-writing a
Go resource for each is error-prone and would drift from the API again, which is exactly what killed
the previous provider.

## Decision
- Vendor the spec in `spec/v3.2/`.
- `tools/specgen` classifies endpoints into *collection* resources (POST on `/x`, PUT/DELETE on `/x/{name}`)
  and *singleton* resources (PUT on a path without a trailing id) and writes `internal/engine/resources.json`
  (embedded in the binary) plus an example `.tf` per resource.
- One generic engine (`internal/engine`) builds the Terraform schema and CRUD from each definition.
- A small hand-maintained `tools/specgen/overrides.json` fixes spec gaps (list-typed attributes, sensitive attributes,
  excluded endpoints).

## Consequences
+ New firmware = re-run generator. All resources get uniform behaviour, import and docs.
- The spec does not document response bodies; reads use a tolerant flattening of
  `data.<name>.<group>.<attr>` (observed in Barracuda's own scripts). This must be verified against a 12.3 device
  (see `docs/COMPATIBILITY.md`).
- Attribute types are string/integer/list only; cross-attribute validation is left to the WAF.

## Alternatives
Hand-written resources (rejected: scale); `terraform-plugin-codegen-openapi` (rejected: tech preview, expects OpenAPI 3 and REST-conventional responses).
