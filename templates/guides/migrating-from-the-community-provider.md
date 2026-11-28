---
page_title: "Migrating from the community provider"
subcategory: "Guides"
description: |-
  Move configuration from the older community barracudawaf provider to this provider.
---

# Migrating from the community provider

This provider is a new implementation built from the official Barracuda REST API v3 specification. It is **not** a drop-in replacement for the older community provider: resource and argument names follow the API specification, and some differ.

## Recommended approach

1. Keep the old configuration and state as they are.
2. Write the new configuration with this provider, using the resource documentation for the argument names.
3. Remove the old resources from state **without destroying** them:

   ```shell
   terraform state rm barracudawaf_service.old_name
   ```

   Terraform 1.7 and later can do the same with a `removed` block that sets `lifecycle { destroy = false }`.
4. Import the existing objects into the new resources, then run `terraform plan` until it shows no changes:

   ```terraform
   import {
     to = barracudawaf_service.site
     id = "site"
   }
   ```

5. Change the `required_providers` entry to `source = "lukaszsedek/barracudawaf"`.

## Differences to expect

- **Argument names** come from the API specification: hyphens become underscores, for example `enable-hsts` becomes `enable_hsts`. Parents appear as arguments such as `service_name`.
- **Integers are numbers** in the configuration, although the API sends them as strings.
- **Settings groups** (TLS settings, compression, caching, and so on) are separate resources that adopt the existing settings.
- **Identifiers** are the parent names and the object name joined by `/`, for example `site/backend-1`.
- **Firmware**: this provider is verified on 12.3.0.012 with API v3.2. Set `api_version` if your device uses another version.

## Values that cannot be imported

Values the WAF never returns (passwords, shared secrets, private keys, certificate content) cannot be recovered by an import. After importing, set them in the configuration if you want Terraform to own them.
