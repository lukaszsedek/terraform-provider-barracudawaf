resource "barracudawaf_module_log_level" "example" {
  name = "module_log_level_example"
  log_level = "0-Emergency"
  module = "AAA"
}
