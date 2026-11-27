# Vendored Barracuda WAF REST API v3.2 specification

Source: https://github.com/barracudanetworks/waf-automation (`waf-api/openapi-spec/v11.0.0/v3.2`),
MIT licensed, Copyright (c) 2020 Barracuda Networks (see `LICENSE-waf-automation`).

These Swagger 2.0 files are the input of `tools/specgen`, which produces
`internal/engine/resources.json`. They describe firmware 11.0; differences in 12.3 are tracked in
`docs/COMPATIBILITY.md`. To refresh, replace the files with an export from your device's
*API Documentation* page and run `make generate`.
