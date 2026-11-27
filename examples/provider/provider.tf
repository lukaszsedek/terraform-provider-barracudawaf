terraform {
  required_providers {
    barracudawaf = {
      source = "lukaszsedek/barracudawaf"
    }
  }
}

# Credentials can come from BARRACUDAWAF_HOST / _USERNAME / _PASSWORD instead.
provider "barracudawaf" {
  host     = "waf.example.com"
  username = "admin"
  password = var.waf_password
  # The default management certificate is self-signed: prefer ca_cert, or:
  insecure = true
}

variable "waf_password" {
  type      = string
  sensitive = true
}
