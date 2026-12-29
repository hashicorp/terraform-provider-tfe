---
layout: "tfe"
page_title: "Terraform Enterprise: Resource tfe_policy_set"
description: |-
  Manages policy sets.
  Policies are rules enforced on Terraform runs. Three policy-as-code frameworks are integrated with HCP Terraform and Terraform Enterprise: Sentinel, Open Policy Agent (OPA), and Terraform policy (tfpolicy). On Terraform Enterprise, Terraform policy requires v2.1.0 or later.
  Policy sets are groups of policies that are applied together to related workspaces. By using policy sets, you can group your policies by attributes such as environment or region. Individual policies that are members of policy sets will only be checked for workspaces that the policy set is attached to.
  -> Note: When neither vcs_repo nor policy_ids is specified, the default behavior is to create an empty non-VCS policy set.
  -> Note: To choose what the policy set applies to, see inclusion_type.
  -> Note: Setting inclusion_type = "explicit" together with tfe_tag_policy_set returns a 422 error.
  -> Note: If the policy set stores stacks or tags, or workspaces on a tfpolicy policy set, removing inclusion_type keeps that type and adding workspace_ids fails. Set inclusion_type = "explicit" instead.
---

# Resource: tfe_policy_set

Manages policy sets.

Policies are rules enforced on Terraform runs. Three policy-as-code frameworks are integrated with HCP Terraform and Terraform Enterprise: Sentinel, Open Policy Agent (OPA), and Terraform policy (`tfpolicy`). On Terraform Enterprise, Terraform policy requires v2.1.0 or later.

Policy sets are groups of policies that are applied together to related workspaces. By using policy sets, you can group your policies by attributes such as environment or region. Individual policies that are members of policy sets will only be checked for workspaces that the policy set is attached to.

-> **Note:** When neither `vcs_repo` nor `policy_ids` is specified, the default behavior is to create an empty non-VCS policy set.

-> **Note:** To choose what the policy set applies to, see `inclusion_type`.

-> **Note:** Setting `inclusion_type = "explicit"` together with `tfe_tag_policy_set` returns a 422 error.

-> **Note:** If the policy set stores `stacks` or `tags`, or `workspaces` on a `tfpolicy` policy set, removing `inclusion_type` keeps that type and adding `workspace_ids` fails. Set `inclusion_type = "explicit"` instead.

## Example Usage

```terraform
# Basic usage (VCS-based policy set)

resource "tfe_organization" "test-organization" {
  name  = "my-org-name"
  email = "admin@example.com"
}

resource "tfe_workspace" "test" {
  name         = "my-workspace-name"
  organization = tfe_organization.test-organization.name
}

resource "tfe_oauth_client" "test" {
  organization     = tfe_organization.test-organization.name
  api_url          = "https://api.github.com"
  http_url         = "https://github.com"
  oauth_token      = "oauth_token_id"
  service_provider = "github"
}

resource "tfe_policy_set" "test" {
  name                = "my-policy-set"
  description         = "A brand new policy set"
  organization        = "my-org-name"
  kind                = "sentinel"
  agent_enabled       = "true"
  policy_tool_version = "0.24.1"
  # Top-level policy set argument that applies when vcs_repo is configured.
  policy_update_patterns = ["**/*.sentinel", "policies/**/*.hcl"]
  policies_path          = "policies/my-policy-set"
  workspace_ids          = [tfe_workspace.test.id]

  vcs_repo {
    identifier         = "my-org-name/my-policy-set-repository"
    branch             = "main"
    ingress_submodules = false
    oauth_token_id     = tfe_oauth_client.test.oauth_token_id
  }
}
```

```terraform
# Manually uploaded policy set, in lieu of VCS

resource "tfe_organization" "test-organization" {
  name  = "my-org-name"
  email = "admin@example.com"
}

resource "tfe_workspace" "test" {
  name         = "my-workspace-name"
  organization = tfe_organization.test-organization.name
}

data "tfe_slug" "test" {
  // point to the local directory where the policies are located.
  source_path = "policies/my-policy-set"
}

resource "tfe_policy_set" "test" {
  name          = "my-policy-set"
  description   = "A brand new policy set"
  organization  = "my-org-name"
  workspace_ids = [tfe_workspace.test.id]

  // reference the tfe_slug data source.
  slug = data.tfe_slug.test
}
```

```terraform
# Using manually-specified policies

resource "tfe_policy" "test" {
  name         = "passing-policy"
  description  = "This policy always passes"
  organization = "my-org-name"
  kind         = "sentinel"
  policy       = "main = rule { true }"
  enforce_mode = "hard-mandatory"
}

resource "tfe_policy_set" "test" {
  name                = "manual-policy-set"
  description         = "A brand new policy set"
  organization        = "my-org-name"
  kind                = "sentinel"
  agent_enabled       = "true"
  policy_tool_version = "0.24.1"
  policy_ids          = [tfe_policy.test.id]
  workspace_ids       = [tfe_workspace.example.id]
}
```

<!-- schema generated by tfplugindocs -->
## Schema

### Required

- `name` (String) Name of the policy set.

### Optional

- `agent_enabled` (Boolean) Whether the policy set is executed in the HCP Terraform agent. `true` by default for `opa` policy sets. Must be omitted when `kind` is `tfpolicy`.
- `description` (String) A description of the policy set's purpose.
- `global` (Boolean) Whether or not policies in this set will apply to all workspaces. If omitted, the provider keeps the policy set's current scope: removing `global = true` from the configuration does not make the policy set non-global. Setting `workspace_ids` without `global` or `inclusion_type` makes the policy set non-global. Conflicts with `workspace_ids` and `inclusion_type`. When `inclusion_type` is set, `global` is computed to match it. `global` is not deprecated. On `tfpolicy` policy sets, `inclusion_type = "workspaces"` gives `global = false`.
- `inclusion_type` (String) How the policy set chooses what it applies to. Valid values are `global` (all workspaces and Stacks, `tfpolicy` only), `workspaces` (all workspaces), `stacks` (all Stacks, `tfpolicy` only), `explicit` (the workspaces, projects and Stacks attached to the policy set) and `tags` (workspaces that match the policy set's tags, see `tag_match_logic`). If omitted, the provider keeps the stored value. Conflicts with `global`. `workspace_ids` must be empty unless this is `explicit`. Set `inclusion_type` when you manage the policy set's scope with `tfe_workspace_policy_set`, `tfe_project_policy_set`, `tfe_stack_policy_set` or `tfe_tag_policy_set`, so that a scope change made outside Terraform is reverted on the next apply. Requires HCP Terraform or Terraform Enterprise 2.2 or later. `global` and `stacks` require `kind` to be `tfpolicy` and Stacks to be enabled for the organization. `stacks` and `explicit` reject `tag_match_logic`. `tags` requires `tag_match_logic` unless a value is already stored.
- `kind` (String) The policy-as-code framework associated with the policy. Defaults to `sentinel` if not provided. Valid values are `sentinel`, `opa`, and `tfpolicy`. On Terraform Enterprise, `tfpolicy` requires v2.1.0 or later. A policy set can only have policies that have the same underlying kind.
- `organization` (String) Name of the organization. If omitted, organization must be defined in the provider config.
- `overridable` (Boolean) Whether or not users can override this policy when it fails during a run. Defaults to `false`. Only valid for `opa` policies. Must be omitted when `kind` is `tfpolicy`.
- `policies_path` (String) The sub-path within the attached VCS repository to ingress when using vcs_repo. All files and directories outside of this sub-path will be ignored. This option can only be supplied when `vcs_repo` is present. Forces a new resource if changed.
- `policy_ids` (Set of String) A list of Sentinel policy IDs. This value **must not** be provided if `vcs_repo` is provided.
- `policy_tool_version` (String) The policy tool version to run the policy evaluation against. For both `sentinel` and `opa` leaving this argument unspecified results in selecting the latest available version at time of creation. For `opa` policy sets, `latest` will not be a valid input. For `tfpolicy` policy sets, defaults to `latest`. Set `managed` on versioned `tfpolicy` policy sets, such as those sourced from a VCS repository, to use the version defined in the policy set configuration.
- `policy_update_patterns` (List of String) A list of glob patterns specifying which file changes trigger policy set updates. Patterns are relative to the repository root, and you can specify a maximum of 100 patterns. This argument is only valid when you specify a VCS repository for the policy set.
- `slug` (Map of String) A reference to the `tfe_slug` data source that contains the `source_path` to where the local policies are located. This is used when policies are located locally, and can only be used when there is no VCS repo or explicit policy IDs. Specifically requires the `tfe_slug` data source.
- `tag_match_logic` (String) Controls how this policy set matches workspaces by tags. `any` matches workspaces that have at least one of the tags. `all` matches workspaces that have every tag. It applies to tag inclusions and tag exclusions. It is required when `inclusion_type = "tags"`. On update you can leave it out if a value is already stored, and the stored value is kept. Omitting it also keeps the stored value when `inclusion_type` is `tags` in the configuration or the stored inclusion type is `tags`. It must not be set when `inclusion_type` is `stacks` or `explicit`. In other cases, removing it clears the stored value. A policy set that stores the `tags` inclusion type cannot have it cleared.
- `vcs_repo` (Block List, Max: 1) Settings for the policy sets VCS repository. Forces a new resource if changed. This value must not be provided if `policy_ids` are provided. (see [below for nested schema](#nestedblock--vcs_repo))
- `workspace_ids` (Set of String) A list of workspace IDs. This value must not be provided if `global` is provided. Must be empty unless `inclusion_type` is `explicit`.

### Read-Only

- `id` (String) The ID of the policy set.

<a id="nestedblock--vcs_repo"></a>
### Nested Schema for `vcs_repo`

Required:

- `identifier` (String) A reference to your VCS repository in the format `<vcs organization>/<repository>` where `<vcs organization>` and `<repository>` refer to the organization and repository in your VCS provider.

Optional:

- `branch` (String) The repository branch that Terraform will execute from. This defaults to the repository's default branch (e.g. main).
- `github_app_installation_id` (String) The installation id of the GitHub App. Conflicts with `oauth_token_id` and can only be used if `oauth_token_id` is not used.
- `ingress_submodules` (Boolean) Whether submodules should be fetched when cloning the VCS repository. Defaults to `false`.
- `oauth_token_id` (String) Token ID of the VCS Connection (OAuth Connection Token) to use. Conflicts with `github_app_installation_id` and can only be used if `github_app_installation_id` is not used.




## Import

tfe_policy_set can be imported using an identity. For example:

```terraform
import {
  to = tfe_policy_set.test
  identity = {
    id       = "polset-12345678"
    hostname = "app.terraform.io"
  }
}
```

<!-- schema generated by tfplugindocs -->
### Identity Schema

#### Required

- `id` (String)

#### Optional

- `hostname` (String)


Resource tfe_policy_set can be imported in the following format: 

```shell
# via <POLICY SET ID>
terraform import tfe_policy_set.test polset-wAs3zYmWAhYK7peR
```
