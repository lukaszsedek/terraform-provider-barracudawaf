# List all services, then read each one.
data "barracudawaf_service_list" "all" {}

data "barracudawaf_service" "each" {
  for_each = toset(data.barracudawaf_service_list.all.names)
  name     = each.value
}

output "service_ports" {
  value = { for n, s in data.barracudawaf_service.each : n => s.port }
}
