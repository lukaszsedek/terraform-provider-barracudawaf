#!/usr/bin/env bash
# Creates the release-signing GPG key in an isolated keyring (~/.barracudawaf-gpg).
# The passphrase is typed here (twice) and never leaves this process. No e-mail is put in the key.
# Output: ~/barracudawaf-release-public.asc  (the PUBLIC key to paste into registry.terraform.io)
set -euo pipefail
home="$HOME/.barracudawaf-gpg"
[ -e "$home" ] && { echo "$home already exists; refusing to overwrite."; exit 1; }
read -r -s -p "New passphrase for the signing key: " p1; echo
read -r -s -p "Repeat passphrase: " p2; echo
[ "$p1" = "$p2" ] && [ -n "$p1" ] || { echo "passphrases differ or empty"; exit 1; }
mkdir -m 700 "$home"; export GNUPGHOME="$home"
gpg --batch --pinentry-mode loopback --passphrase-fd 3 --quick-generate-key \
  "terraform-provider-barracudawaf release signing" rsa4096 sign 3y 3<<<"$p1"
fpr=$(gpg --list-secret-keys --with-colons | awk -F: '/^fpr/{print $10; exit}')
gpg --armor --export "$fpr" > "$HOME/barracudawaf-release-public.asc"
echo "Fingerprint: $fpr"
echo "Public key:  $HOME/barracudawaf-release-public.asc"
echo "Done. Tell Claude 'key created'."
