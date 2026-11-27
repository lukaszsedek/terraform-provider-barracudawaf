# 0003. Token authentication, retry and write serialization

Status: Accepted

## Context
`POST /restapi/v3.2/login` returns a token, used as the HTTP Basic user with an empty password. Tokens
expire. The WAF applies configuration changes on its own and is not designed for heavy parallel writes.

## Decision
- Log in lazily on first call; on HTTP 401 log in once more and retry the request.
- Serialize all non-GET requests with a mutex (Terraform's default parallelism of 10 would otherwise race on the device).
- Retry idempotent requests (GET) up to 3 times on network errors and 502/503 with backoff.
- Credentials via provider arguments or `BARRACUDAWAF_*` environment variables; password is `Sensitive`; never logged.
- TLS verification on by default; `insecure` and `ca_cert` options for the default self-signed management certificate.
- Tokens are not persisted. Logout is not called (providers have no shutdown hook); tokens expire server-side.

## Consequences
Slower large applies but deterministic. Credentials never touch state.
