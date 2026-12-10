resource "tfe_stack" "example" {
  name       = "example"
  project_id = "prj-xxxxxxxxxxxxxxxx"
}

resource "tfe_stack_notification_configuration" "example" {
  name             = "deployment-notifications"
  stack_id         = tfe_stack.example.id
  destination_type = "generic"
  enabled          = true
  url              = "https://example.com/webhook"
  triggers         = ["deployment_group:succeeded", "deployment_group:failed"]
}
