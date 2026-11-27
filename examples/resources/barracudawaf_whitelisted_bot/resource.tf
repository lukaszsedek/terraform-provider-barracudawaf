resource "barracudawaf_whitelisted_bot" "example" {
  name = "whitelisted_bot_example"
  user_agent = ["example"]
}
