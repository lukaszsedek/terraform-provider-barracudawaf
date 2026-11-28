# Look up a service that was not created by this configuration.
data "barracudawaf_service" "existing" {
  name = "my-service"
}

output "service_port" {
  value = data.barracudawaf_service.existing.port
}
