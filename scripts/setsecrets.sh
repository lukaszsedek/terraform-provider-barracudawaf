#!/usr/bin/env bash
# Sets GPG_PRIVATE_KEY and GPG_PASSPHRASE as secrets of the GitHub repo. Passphrase is typed here.
set -euo pipefail
repo=lukaszsedek/terraform-provider-barracudawaf
export GNUPGHOME="$HOME/.barracudawaf-gpg"
fpr=BAF1EDCC3A9E9F3F2C1958141AA0931D9F935426
read -r -s -p "Signing key passphrase: " pw; echo
gpg --batch --pinentry-mode loopback --passphrase-fd 3 --armor --export-secret-keys "$fpr" 3<<<"$pw" \
  | gh secret set GPG_PRIVATE_KEY --repo "$repo"
printf '%s' "$pw" | gh secret set GPG_PASSPHRASE --repo "$repo"
gh secret list --repo "$repo"
