# Exclude a stack from project deployment notifications.
# Stack notifications must be enabled for the organization.

resource "tfe_organization" "test" {
  name  = "my-org-name"
  email = "admin@example.com"
}

resource "tfe_project" "test" {
  name         = "my-project-name"
  organization = tfe_organization.test.name
}

resource "tfe_stack" "test" {
  name       = "my-stack"
  project_id = tfe_project.test.id
}

resource "tfe_project_notification_configuration" "test" {
  name               = "deployment-notifications"
  project_id         = tfe_project.test.id
  enabled            = true
  destination_type   = "generic"
  triggers           = ["deployment_group:succeeded", "deployment_group:failed"]
  url                = "https://example.com/webhook"
  excluded_stack_ids = [tfe_stack.test.id]
}
