# Contributing

1. `make test` and `make lint` must pass; `make generate` must leave no diff.
2. Never hand-edit `internal/engine/resources.json`, `docs/resources/*` or `examples/resources/*`; change `spec/`, `tools/specgen` or `overrides.json` and regenerate.
3. Behaviour changes need a test (client: `internal/client`, engine: `internal/engine`, end-to-end: `internal/provider` with the mock WAF).
4. Architectural changes need an ADR in `adr/`.
5. Never commit real hostnames, credentials or tokens in tests, fixtures or issues.
