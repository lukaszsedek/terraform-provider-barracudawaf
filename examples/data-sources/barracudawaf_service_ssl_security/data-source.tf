# Settings groups are read by their parent's name.
data "barracudawaf_service_ssl_security" "tls" {
  service_name = "my-service"
}

output "certificate" {
  value = data.barracudawaf_service_ssl_security.tls.certificate
}
