---
page_title: "Data sources"
subcategory: "Guides"
description: |-
  Read existing objects and settings from the WAF, and list the objects of a type.
---

# Data sources

Every resource has a data source with the same name. It reads an existing object from the device without managing it.

```terraform
data "barracudawaf_service" "existing" {
  name = "legacy-service"
}

output "port" {
  value = data.barracudawaf_service.existing.port
}
```

Objects below a parent take the parent's name:

```terraform
data "barracudawaf_server" "backend" {
  service_name = "legacy-service"
  name         = "backend-1"
}
```

Settings groups are read by their parent's name, or with no arguments when they are device-wide:

```terraform
data "barracudawaf_service_ssl_security" "tls" {
  service_name = "legacy-service"
}

data "barracudawaf_system_dns" "dns" {}
```

## Listing objects

Each object type also has a `<name>_list` data source. It returns the sorted names of all existing objects, which you can feed to `for_each`:

```terraform
data "barracudawaf_service_list" "all" {}

data "barracudawaf_service" "each" {
  for_each = toset(data.barracudawaf_service_list.all.names)
  name     = each.value
}

output "ports" {
  value = { for name, s in data.barracudawaf_service.each : name => s.port }
}
```

Child objects need their parent: `data "barracudawaf_server_list" "of_site" { service_name = "site" }`.

## Notes

- Values that the WAF never returns, such as passwords and private keys, are null in data sources.
- Many values are returned as strings, even when they look like numbers; list-valued settings are lists of strings.
- Reading a missing object fails with the WAF's "does not exist" message.
