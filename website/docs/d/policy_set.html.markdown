---
layout: "tfe"
page_title: "Terraform Enterprise: tfe_policy_set"
description: |-
  Get information on organization policy sets.
---

# Data Source: tfe_policy_set

This data source is used to retrieve a policy set defined in a specified organization.

## Example Usage

For workspace policies:

```hcl
data "tfe_policy_set" "test" {
  name         = "my-policy-set-name"
  organization = "my-org-name"
}
```

## Argument Reference

The following arguments are supported:

* `name` - (Required) Name of the policy set.
* `organization` - (Required) Name of the organization.

## Attributes Reference

* `id` - The ID of the policy set.
* `organization` - Name of the organization.
* `name` - Name of the policy set.
* `description` - Description of the policy set.
* `global` - Whether or not the policy set applies to all workspaces in the organization.
* `inclusion_type` - How the policy set chooses what it applies to: `global`, `workspaces`, `stacks`, `explicit` or `tags`. Empty when no inclusion type is stored.
* `kind` - The policy-as-code framework for the policy. Valid values are "sentinel", "opa", and "tfpolicy".
* `agent_enabled` - Whether or not the policy set is run as a policy evaluation within the agent. True by default for all "opa" policy sets.
* `policy_tool_version` - The policy tool version to run the evaluation against. For "opa" policy sets, 'latest' will not be a valid input. For "tfpolicy" policy sets, this is 'latest' when no version was specified, or 'managed' when the version is resolved from the configuration of a versioned policy set, such as one sourced from a VCS repository.
* `overridable` - Whether users can override this policy when it fails during a run. Only valid for OPA policies.
* `tag_match_logic` - Controls how this policy set matches workspaces by tags. `"any"` — applies to workspaces that have at least one of the configured tags. `"all"` — applies only to workspaces that have every configured tag. Applies to both tag inclusions (`tfe_tag_policy_set`) and tag exclusions (`tfe_tag_policy_set_exclusion`).
* `workspace_ids` - IDs of the workspaces that use the policy set.
* `excluded_workspace_ids` - IDs of the workspaces that do not use the policy set.
* `project_ids` - IDs of the projects that use the policy set.
* `policy_ids` - IDs of the policies attached to the policy set.
* `policies_path` - The sub-path within the attached VCS repository when using `vcs_repo`.
* `policy_update_patterns` - Glob patterns specifying which file changes trigger
  policy set updates. Patterns are relative to the repository root, and a
  maximum of 100 patterns can be returned. This attribute is only valid when
  the policy set specifies a VCS repository.
* `vcs_repo` - Settings for the workspace's VCS repository.

The `vcs_repo` block contains:

* `identifier` - A reference to your VCS repository in the format `<vcs organization>/<repository>`
  where `<vcs organization>` and `<repository>` refer to the organization and repository in your VCS
  provider.
* `branch` - The repository branch that Terraform will execute from.
* `ingress_submodules` - Indicates whether submodules should be fetched when
  cloning the VCS repository.
* `oauth_token_id` - OAuth token ID of the configured VCS connection.

