# Project status (supervisor log)

| Task | Owner | State |
|------|-------|-------|
| ADRs 0001-0005 | architect | done |
| ADR 0006 release/registry | architect + github | proposed, needs user decisions |
| Client, engine, provider, generator (187 resources, 284 data sources) | terraform-sdk | done |
| Unit + mock provider tests, docs generation, lint | tester | done, passing |
| Real-device acceptance run, every resource | tester | done: 158 pass / 0 fail / 29 skipped (see COMPATIBILITY.md) |
| Known issues: csp_policy in-place update, url_optimizer start_token | terraform-sdk | open |
| Remote repo, signing key, registry registration, v0.1.0 tag | github | blocked: needs user approval |
