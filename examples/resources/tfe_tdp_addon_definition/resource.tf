# Basic usage

resource "tfe_registry_module" "example" {
  organization    = tfe_organization.example.name
  module_provider = "aws"
  name            = "postgres"
}

resource "tfe_no_code_module" "example" {
  organization    = tfe_organization.example.name
  registry_module = tfe_registry_module.example.id
}

resource "tfe_tdp_addon_definition" "example" {
  organization    = tfe_organization.example.name
  name            = "postgres"
  summary         = "Managed PostgreSQL database"
  description     = "Provisions a PostgreSQL database for an application."
  module_source   = "app.terraform.io/${tfe_registry_module.example.namespace}/${tfe_registry_module.example.name}/${tfe_registry_module.example.module_provider}"
  module_id       = tfe_no_code_module.example.id
  readme_template = "# PostgreSQL\n\nThis add-on was created from the postgres add-on definition."

  variable_options = [
    {
      variable_name = "instance_class"
      options       = ["db.t3.micro", "db.t3.small"]
    },
    {
      variable_name = "database_name"
      user_editable = true
    },
  ]
}
