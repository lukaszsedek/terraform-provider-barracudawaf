# A back-end server of a service. The service is the parent object.
resource "barracudawaf_server" "backend" {
  service_name = barracudawaf_service.web.name
  name         = "backend-1"
  ip_address   = "192.168.10.11"
  port         = 8080
}
