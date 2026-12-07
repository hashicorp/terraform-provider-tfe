# Basic usage

# The registry module must have a published version and no-code provisioning enabled.
resource "tfe_tdp_template" "example" {
  organization    = "my-org-name"
  name            = "web-service"
  summary         = "Load-balanced web service on AWS"
  description     = "Deploys a web service behind an application load balancer."
  module_source   = "app.terraform.io/my-org-name/web-service/aws"
  module_id       = "nocode-abc123"
  readme_template = "# Web service\n\nThis application was created from the web-service template."

  # Every input variable of the module must be listed.
  variable_options = [
    {
      # Fixed to a single value.
      variable_name = "region"
      options       = ["us-east-1"]
    },
    {
      # Chosen from the no-code options configured on the module.
      variable_name = "instance_type"
      options       = ["t3.micro", "t3.small", "t3.medium"]
      user_editable = true
    },
    {
      # Entered by the application developer.
      variable_name = "app_name"
      user_editable = true
    },
  ]
}
