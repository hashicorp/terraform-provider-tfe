# Basic usage

# The registry module must have a published version and no-code provisioning enabled.
resource "tfe_tdp_addon_definition" "example" {
  organization    = "my-org-name"
  name            = "postgres"
  summary         = "Managed PostgreSQL database"
  description     = "Provisions a PostgreSQL database for an application."
  module_source   = "app.terraform.io/my-org-name/postgres/aws"
  module_id       = "nocode-xyz789"
  readme_template = "# PostgreSQL\n\nThis add-on was created from the postgres add-on definition."

  # Every input variable of the module must be listed.
  variable_options = [
    {
      # Fixed to a single value.
      variable_name = "engine_version"
      options       = ["16"]
    },
    {
      # Chosen from the no-code options configured on the module.
      variable_name = "instance_class"
      options       = ["db.t3.micro", "db.t3.small"]
      user_editable = true
    },
    {
      # Entered by the application developer.
      variable_name = "database_name"
      user_editable = true
    },
  ]
}
