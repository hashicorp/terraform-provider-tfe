# Basic usage

resource "tfe_registry_module" "example" {
  organization    = tfe_organization.example.name
  module_provider = "aws"
  name            = "web-service"
}

resource "tfe_no_code_module" "example" {
  organization    = tfe_organization.example.name
  registry_module = tfe_registry_module.example.id
}

resource "tfe_tdp_template" "example" {
  organization    = tfe_organization.example.name
  name            = "web-service"
  summary         = "Load-balanced web service on AWS"
  description     = "Deploys a web service behind an application load balancer."
  module_source   = "app.terraform.io/${tfe_registry_module.example.namespace}/${tfe_registry_module.example.name}/${tfe_registry_module.example.module_provider}"
  module_id       = tfe_no_code_module.example.id
  readme_template = "# Web service\n\nThis application was created from the web-service template."

  variable_options = [
    {
      variable_name = "instance_type"
      options       = ["t3.micro", "t3.small", "t3.medium"]
    },
    {
      variable_name = "environment"
      user_editable = true
    },
  ]
}
