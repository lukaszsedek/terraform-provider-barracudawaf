# 0006. Release, signing and registry publishing

Status: Proposed — requires user decisions (GitHub owner/repo creation, GPG key, registry registration)

- Repo `terraform-provider-barracudawaf`, public, semver tags `vX.Y.Z`, GoReleaser builds multi-OS zips, signed `SHA256SUMS`,
  `terraform-registry-manifest.json` (protocol 6). Start at `v0.1.0` (pre-1.0: resource schemas may change).
- Nothing is pushed, tagged or registered without explicit user approval.
