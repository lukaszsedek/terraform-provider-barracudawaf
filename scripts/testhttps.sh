#!/usr/bin/env bash
# Runs TestAccHTTPSService against a lab WAF. Password is typed here once and not stored.
# Usage: scripts/testhttps.sh <waf-host> <waf-interface-ip> [port] [username]
set -euo pipefail
host=${1:?usage: $0 <waf-host> <waf-ip> [port] [username]}
ip=${2:?usage: $0 <waf-host> <waf-ip> [port] [username]}
read -r -s -p "WAF password: " pw; echo
export BARRACUDAWAF_HOST=$host BARRACUDAWAF_PORT=${3:-8443} BARRACUDAWAF_USERNAME=${4:-admin} \
       BARRACUDAWAF_PASSWORD=$pw BARRACUDAWAF_INSECURE=true BARRACUDAWAF_ACC_IP=$ip TF_ACC=1
unset pw
go test ./internal/provider -run '^TestAccCertificateUpload$' -v -count=1 -timeout 30m
