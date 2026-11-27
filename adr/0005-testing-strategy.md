# 0005. Testing strategy

Status: Accepted

1. Unit tests: client (login, token refresh, errors, retry, serialization), engine helpers (flatten, conversion, reconcile), generator (classification on fixtures).
2. Provider tests with `terraform-plugin-testing` against an in-process mock WAF (`internal/mockwaf`) that implements the documented token + CRUD conventions. Runs real `terraform` (plan/apply/import/destroy). Required in CI.
3. Acceptance tests against a real WAF 12.3, gated by `TF_ACC=1` and `BARRACUDAWAF_HOST/USERNAME/PASSWORD`; run manually by the maintainer.
4. Static: `gofmt`, `go vet`, `golangci-lint`, generated docs/examples must be up to date (`make check`).
The mock encodes assumptions from public material; only acceptance tests prove 12.3 behaviour.
