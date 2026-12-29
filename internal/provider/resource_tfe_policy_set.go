// Copyright IBM Corp. 2018, 2026
// SPDX-License-Identifier: MPL-2.0

// NOTE: This is a legacy resource and should be migrated to the Plugin
// Framework if substantial modifications are planned. See
// docs/new-resources.md if planning to use this code as boilerplate for
// a new resource.

package provider

import (
	"context"
	"fmt"
	"log"
	"regexp"

	"github.com/hashicorp/go-cty/cty"
	tfe "github.com/hashicorp/go-tfe"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
	"github.com/hashicorp/terraform-provider-tfe/internal/provider/helpers"
)

const (
	policySetAgentEnabledKey = "agent_enabled"
	policySetOverridableKey  = "overridable"

	minTFEVersionPolicySetInclusionType = "2.2.0"
)

func resourceTFEPolicySet() *schema.Resource {
	return &schema.Resource{
		Description: "Manages policy sets." +
			"\n\nPolicies are rules enforced on Terraform runs. Three policy-as-code frameworks are integrated with HCP Terraform and Terraform Enterprise: Sentinel, Open Policy Agent (OPA), and Terraform policy (`tfpolicy`). On Terraform Enterprise, Terraform policy requires v2.1.0 or later." +
			"\n\nPolicy sets are groups of policies that are applied together to related workspaces. By using policy sets, you can group your policies by attributes such as environment or region. Individual policies that are members of policy sets will only be checked for workspaces that the policy set is attached to." +
			"\n\n-> **Note:** When neither `vcs_repo` nor `policy_ids` is specified, the default behavior is to create an empty non-VCS policy set." +
			"\n\n-> **Note:** To choose what the policy set applies to, see `inclusion_type`." +
			"\n\n-> **Note:** Setting `inclusion_type = \"explicit\"` together with `tfe_tag_policy_set` returns a 422 error." +
			"\n\n-> **Note:** If the policy set stores `stacks` or `tags`, or `workspaces` on a `tfpolicy` policy set, removing `inclusion_type` keeps that type and adding `workspace_ids` fails. Set `inclusion_type = \"explicit\"` instead.",

		Create: resourceTFEPolicySetCreate,
		Read:   resourceTFEPolicySetRead,
		Update: resourceTFEPolicySetUpdate,
		Delete: resourceTFEPolicySetDelete,
		Importer: &schema.ResourceImporter{
			StateContext: schema.ImportStatePassthroughWithIdentity("id"),
		},

		CustomizeDiff: func(ctx context.Context, diff *schema.ResourceDiff, meta interface{}) error {
			if diff.NewValueKnown("kind") {
				kind := tfe.PolicyKind(diff.Get("kind").(string))
				if err := validateTFPolicySetAttributes(diff.GetRawConfig(), kind); err != nil {
					return err
				}
			}
			if err := validatePolicySetInclusionTypeWorkspaceIDs(diff.GetRawConfig()); err != nil {
				return err
			}
			if err := validatePolicySetInclusionTypeConfig(diff.GetRawConfig(), tfe.PolicyKind(diff.Get("kind").(string)), diff.NewValueKnown("kind"), storedTagMatchLogic(diff)); err != nil {
				return err
			}
			if err := customizeDiffPolicySetInclusionType(diff); err != nil {
				return err
			}
			return customizeDiffIfProviderDefaultOrganizationChanged(ctx, diff, meta)
		},

		Identity: &schema.ResourceIdentity{
			SchemaFunc: func() map[string]*schema.Schema {
				return map[string]*schema.Schema{
					"id": {
						Type:              schema.TypeString,
						RequiredForImport: true,
					},
					"hostname": {
						Type:              schema.TypeString,
						OptionalForImport: true,
					},
				}
			},
		},

		Schema: map[string]*schema.Schema{
			"id": {
				Description: "The ID of the policy set.",
				Type:        schema.TypeString,
				Computed:    true,
			},

			"name": {
				Description:  "Name of the policy set.",
				Type:         schema.TypeString,
				Required:     true,
				ValidateFunc: validation.StringMatch(regexp.MustCompile(`\A[\w\_\-]+\z`), "can only include letters, numbers, -, and _."),
			},

			"description": {
				Description: "A description of the policy set's purpose.",
				Type:        schema.TypeString,
				Optional:    true,
				Computed:    true,
			},

			"organization": {
				Description: "Name of the organization. If omitted, organization must be defined in the provider config.",
				Type:        schema.TypeString,
				Optional:    true,
				Computed:    true,
				ForceNew:    true,
			},

			"global": {
				Description:   "Whether or not policies in this set will apply to all workspaces. If omitted, the provider keeps the policy set's current scope: removing `global = true` from the configuration does not make the policy set non-global. Setting `workspace_ids` without `global` or `inclusion_type` makes the policy set non-global. Conflicts with `workspace_ids` and `inclusion_type`. When `inclusion_type` is set, `global` is computed to match it. `global` is not deprecated. On `tfpolicy` policy sets, `inclusion_type = \"workspaces\"` gives `global = false`.",
				Type:          schema.TypeBool,
				Optional:      true,
				Computed:      true,
				ConflictsWith: []string{"workspace_ids", "inclusion_type"},
			},

			"inclusion_type": {
				Description:   "How the policy set chooses what it applies to. Valid values are `global` (all workspaces and Stacks, `tfpolicy` only), `workspaces` (all workspaces), `stacks` (all Stacks, `tfpolicy` only), `explicit` (the workspaces, projects and Stacks attached to the policy set) and `tags` (workspaces that match the policy set's tags, see `tag_match_logic`). If omitted, the provider keeps the stored value. Conflicts with `global`. `workspace_ids` must be empty unless this is `explicit`. Set `inclusion_type` when you manage the policy set's scope with `tfe_workspace_policy_set`, `tfe_project_policy_set`, `tfe_stack_policy_set` or `tfe_tag_policy_set`, so that a scope change made outside Terraform is reverted on the next apply. Requires HCP Terraform or Terraform Enterprise 2.2 or later. `global` and `stacks` require `kind` to be `tfpolicy` and Stacks to be enabled for the organization. `stacks` and `explicit` reject `tag_match_logic`. `tags` requires `tag_match_logic` unless a value is already stored.",
				Type:          schema.TypeString,
				Optional:      true,
				Computed:      true,
				ConflictsWith: []string{"global"},
				ValidateFunc: validation.StringInSlice(
					[]string{"global", "workspaces", "stacks", "explicit", "tags"}, false),
			},

			"kind": {
				Description: "The policy-as-code framework associated with the policy. Defaults to `sentinel` if not provided. Valid values are `sentinel`, `opa`, and `tfpolicy`. On Terraform Enterprise, `tfpolicy` requires v2.1.0 or later. A policy set can only have policies that have the same underlying kind.",
				Type:        schema.TypeString,
				Optional:    true,
				Default:     string(tfe.Sentinel),
				ForceNew:    true,
				ValidateFunc: validation.StringInSlice(
					[]string{
						string(tfe.OPA),
						string(tfe.Sentinel),
						string(tfe.TFPolicy),
					}, false),
			},

			"overridable": {
				Description: "Whether or not users can override this policy when it fails during a run. Defaults to `false`. Only valid for `opa` policies. Must be omitted when `kind` is `tfpolicy`.",
				Type:        schema.TypeBool,
				Optional:    true,
				Default:     false,
			},

			"agent_enabled": {
				Description: "Whether the policy set is executed in the HCP Terraform agent. `true` by default for `opa` policy sets. Must be omitted when `kind` is `tfpolicy`.",
				Type:        schema.TypeBool,
				Optional:    true,
				Computed:    true,
			},

			"policy_tool_version": {
				Description: "The policy tool version to run the policy evaluation against. For both `sentinel` and `opa` leaving this argument unspecified results in selecting the latest available version at time of creation. For `opa` policy sets, `latest` will not be a valid input. For `tfpolicy` policy sets, defaults to `latest`. Set `managed` on versioned `tfpolicy` policy sets, such as those sourced from a VCS repository, to use the version defined in the policy set configuration.",
				Type:        schema.TypeString,
				Optional:    true,
				Computed:    true,
			},

			"policy_update_patterns": {
				Description: "A list of glob patterns specifying which file changes trigger policy set updates. Patterns are relative to the repository root, and you can specify a maximum of 100 patterns. This argument is only valid when you specify a VCS repository for the policy set.",
				Type:        schema.TypeList,
				Elem:        &schema.Schema{Type: schema.TypeString},
				Optional:    true,
				Computed:    true,
			},

			"policies_path": {
				Description:   "The sub-path within the attached VCS repository to ingress when using vcs_repo. All files and directories outside of this sub-path will be ignored. This option can only be supplied when `vcs_repo` is present. Forces a new resource if changed.",
				Type:          schema.TypeString,
				Optional:      true,
				ForceNew:      true,
				ConflictsWith: []string{"policy_ids"},
			},

			"slug": {
				Description:   "A reference to the `tfe_slug` data source that contains the `source_path` to where the local policies are located. This is used when policies are located locally, and can only be used when there is no VCS repo or explicit policy IDs. Specifically requires the `tfe_slug` data source.",
				Type:          schema.TypeMap,
				Optional:      true,
				ConflictsWith: []string{"policy_ids", "vcs_repo"},
			},

			"policy_ids": {
				Description:   "A list of Sentinel policy IDs. This value **must not** be provided if `vcs_repo` is provided.",
				Type:          schema.TypeSet,
				Optional:      true,
				Elem:          &schema.Schema{Type: schema.TypeString},
				ConflictsWith: []string{"vcs_repo", "policies_path"},
			},

			"vcs_repo": {
				Description:   "Settings for the policy sets VCS repository. Forces a new resource if changed. This value must not be provided if `policy_ids` are provided.",
				Type:          schema.TypeList,
				Optional:      true,
				ForceNew:      true,
				ConflictsWith: []string{"policy_ids"},
				MinItems:      1,
				MaxItems:      1,
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						"identifier": {
							Description: "A reference to your VCS repository in the format `<vcs organization>/<repository>` where `<vcs organization>` and `<repository>` refer to the organization and repository in your VCS provider.",
							Type:        schema.TypeString,
							Required:    true,
						},

						"branch": {
							Description: "The repository branch that Terraform will execute from. This defaults to the repository's default branch (e.g. main).",
							Type:        schema.TypeString,
							Optional:    true,
						},

						"ingress_submodules": {
							Description: "Whether submodules should be fetched when cloning the VCS repository. Defaults to `false`.",
							Type:        schema.TypeBool,
							Optional:    true,
							Default:     false,
						},

						"oauth_token_id": {
							Description:   "Token ID of the VCS Connection (OAuth Connection Token) to use. Conflicts with `github_app_installation_id` and can only be used if `github_app_installation_id` is not used.",
							Type:          schema.TypeString,
							Optional:      true,
							ConflictsWith: []string{"vcs_repo.0.github_app_installation_id"},
						},

						"github_app_installation_id": {
							Description:   "The installation id of the GitHub App. Conflicts with `oauth_token_id` and can only be used if `oauth_token_id` is not used.",
							Type:          schema.TypeString,
							Optional:      true,
							ConflictsWith: []string{"vcs_repo.0.oauth_token_id"},
							AtLeastOneOf:  []string{"vcs_repo.0.oauth_token_id", "vcs_repo.0.github_app_installation_id"},
						},
					},
				},
			},

			"workspace_ids": {
				Description:   "A list of workspace IDs. This value must not be provided if `global` is provided. Must be empty unless `inclusion_type` is `explicit`.",
				Type:          schema.TypeSet,
				Optional:      true,
				Computed:      true,
				Elem:          &schema.Schema{Type: schema.TypeString},
				ConflictsWith: []string{"global"},
			},

			"tag_match_logic": {
				Description:  "Controls how this policy set matches workspaces by tags. `any` matches workspaces that have at least one of the tags. `all` matches workspaces that have every tag. It applies to tag inclusions and tag exclusions. It is required when `inclusion_type = \"tags\"`. On update you can leave it out if a value is already stored, and the stored value is kept. Omitting it also keeps the stored value when `inclusion_type` is `tags` in the configuration or the stored inclusion type is `tags`. It must not be set when `inclusion_type` is `stacks` or `explicit`. In other cases, removing it clears the stored value. A policy set that stores the `tags` inclusion type cannot have it cleared.",
				Type:         schema.TypeString,
				Optional:     true,
				ValidateFunc: validation.StringInSlice([]string{"any", "all"}, false),
				// Omitting tag_match_logic with inclusion_type "tags" keeps the stored value instead of
				// planning a reset to "".
				// shortcut: if inclusion_type is unknown at plan and becomes "tags" at apply with
				// tag_match_logic omitted, Terraform reports an inconsistent final plan; set
				// inclusion_type to a known value.
				DiffSuppressFunc: func(_, old, new string, d *schema.ResourceData) bool {
					cfg := d.GetRawConfig()
					if new != "" || old == "" || cfg.IsNull() || !cfg.IsKnown() {
						return false
					}
					it := cfg.GetAttr("inclusion_type")
					if !cfg.GetAttr("tag_match_logic").IsNull() || !it.IsKnown() {
						return false
					}
					if it.IsNull() {
						return d.Get("inclusion_type").(string) == "tags"
					}
					return it.AsString() == "tags"
				},
			},
		},
	}
}

func storedTagMatchLogic(diff *schema.ResourceDiff) string {
	old, _ := diff.GetChange("tag_match_logic")
	s, _ := old.(string)
	return s
}

func checkPolicySetInclusionTypeSupported(isCloud bool, remoteVersion string) error {
	meets, err := meetsMinTFEVersion(isCloud, remoteVersion, minTFEVersionPolicySetInclusionType)
	if err == nil && meets {
		return nil
	}
	detail := ""
	if err != nil {
		detail = fmt.Sprintf(" (version check error: %v)", err)
	}
	return fmt.Errorf("inclusion_type requires HCP Terraform or Terraform Enterprise 2.2 or later, but this instance reports version %q%s. Use `global` instead on older Terraform Enterprise releases", remoteVersion, detail)
}

func validatePolicySetInclusionTypeConfig(config cty.Value, kind tfe.PolicyKind, kindKnown bool, storedTagMatchLogic string) error {
	if !config.IsKnown() || config.IsNull() {
		return nil
	}
	it := config.GetAttr("inclusion_type")
	if !it.IsKnown() || it.IsNull() {
		return nil
	}
	t := it.AsString()
	tml := config.GetAttr("tag_match_logic")
	if (t == "global" || t == "stacks") && kindKnown && kind != tfe.TFPolicy {
		return fmt.Errorf("inclusion_type %q requires kind \"tfpolicy\"", t)
	}
	if !tml.IsKnown() {
		return nil
	}
	switch t {
	case "stacks", "explicit":
		if !tml.IsNull() {
			return fmt.Errorf("tag_match_logic must be omitted when inclusion_type is %q", t)
		}
	case "tags":
		if tml.IsNull() && storedTagMatchLogic != "any" && storedTagMatchLogic != "all" {
			return fmt.Errorf("tag_match_logic must be \"any\" or \"all\" when inclusion_type is \"tags\"")
		}
	}
	return nil
}

func resourceTFEPolicySetCreate(d *schema.ResourceData, meta interface{}) error {
	config := meta.(ConfiguredClient)

	name := d.Get("name").(string)
	organization, err := config.schemaOrDefaultOrganization(d)
	if err != nil {
		return err
	}

	// Create a new options struct.
	options := tfe.PolicySetCreateOptions{
		Name: tfe.String(name),
	}

	rawConfig := d.GetRawConfig()
	if !rawConfig.GetAttr("global").IsNull() {
		options.Global = tfe.Bool(d.Get("global").(bool))
	}
	if !rawConfig.GetAttr("inclusion_type").IsNull() {
		if err := checkPolicySetInclusionTypeSupported(config.Client.IsCloud(), config.RemoteTFEVersion()); err != nil {
			return err
		}
		options.InclusionType = tfe.NullableString(d.Get("inclusion_type").(string))
	}

	// Process all configured options.
	if vKind, ok := d.GetOk("kind"); ok {
		options.Kind = tfe.PolicyKind(vKind.(string))
	}
	if err := validateTFPolicySetAttributes(d.GetRawConfig(), options.Kind); err != nil {
		return err
	}
	if options.Kind != tfe.TFPolicy {
		if vOverridable, ok := d.GetOk("overridable"); ok {
			options.Overridable = tfe.Bool(vOverridable.(bool))
		}

		if vAgentEnabled, ok := d.GetOk("agent_enabled"); ok {
			options.AgentEnabled = tfe.Bool(vAgentEnabled.(bool))
		}
	}

	if vPolicyToolVersion, ok := d.GetOk("policy_tool_version"); ok {
		options.PolicyToolVersion = tfe.String(vPolicyToolVersion.(string))
	}

	if vPolicyUpdatePatterns, ok := d.GetOk("policy_update_patterns"); ok {
		for _, pattern := range vPolicyUpdatePatterns.([]interface{}) {
			options.PolicyUpdatePatterns = append(options.PolicyUpdatePatterns, pattern.(string))
		}
	} else {
		options.PolicyUpdatePatterns = []string{}
	}

	if d.GetRawConfig().GetAttr("policy_update_patterns").IsNull() {
		options.PolicyUpdatePatterns = nil
	}

	if desc, ok := d.GetOk("description"); ok {
		options.Description = tfe.String(desc.(string))
	}

	if policiesPath, ok := d.GetOk("policies_path"); ok {
		options.PoliciesPath = tfe.String(policiesPath.(string))
	}

	for _, policyID := range d.Get("policy_ids").(*schema.Set).List() {
		options.Policies = append(options.Policies, &tfe.Policy{ID: policyID.(string)})
	}

	// Get and assert the VCS repo configuration block.
	if v, ok := d.GetOk("vcs_repo"); ok {
		vcsRepo := v.([]interface{})[0].(map[string]interface{})

		options.VCSRepo = &tfe.VCSRepoOptions{
			Identifier:        tfe.String(vcsRepo["identifier"].(string)),
			IngressSubmodules: tfe.Bool(vcsRepo["ingress_submodules"].(bool)),
			OAuthTokenID:      tfe.String(vcsRepo["oauth_token_id"].(string)),
			GHAInstallationID: tfe.String(vcsRepo["github_app_installation_id"].(string)),
		}

		// Only set the branch if one is configured.
		if branch, ok := vcsRepo["branch"].(string); ok && branch != "" {
			options.VCSRepo.Branch = tfe.String(branch)
		}
	}

	for _, workspaceID := range d.Get("workspace_ids").(*schema.Set).List() {
		options.Workspaces = append(options.Workspaces, &tfe.Workspace{ID: workspaceID.(string)})
	}

	if v, ok := d.GetOk("tag_match_logic"); ok {
		options.TagSelectorMatchingLogic = tfe.NullableString(v.(string))
	}

	log.Printf("[DEBUG] Create policy set %s for organization: %s", name, organization)
	policySet, err := config.Client.PolicySets.Create(ctx, organization, options)
	if err != nil {
		return fmt.Errorf(
			"Error creating policy set %s for organization %s: %w", name, organization, err)
	}
	_, hasVCSRepo := d.GetOk("vcs_repo")
	_, hasSlug := d.GetOk("slug")
	if hasSlug && !hasVCSRepo {
		err := resourceTFEPolicySetUploadVersion(config.Client, d, policySet.ID)
		if err != nil {
			return err
		}
	}

	d.SetId(policySet.ID)

	err = helpers.WriteTFEIdentity(d, policySet.ID, config.Hostname)
	if err != nil {
		return err
	}

	return resourceTFEPolicySetRead(d, meta)
}

func resourceTFEPolicySetRead(d *schema.ResourceData, meta interface{}) error {
	config := meta.(ConfiguredClient)

	log.Printf("[DEBUG] Read policy set: %s", d.Id())
	policySet, err := config.Client.PolicySets.Read(ctx, d.Id())
	if err != nil {
		if err == tfe.ErrResourceNotFound {
			log.Printf("[DEBUG] Policy set %s no longer exists", d.Id())
			d.SetId("")
			return nil
		}
		return fmt.Errorf("Error reading policy set %s: %w", d.Id(), err)
	}

	// Update the config.
	d.Set("name", policySet.Name)
	d.Set("description", policySet.Description)
	d.Set("global", policySet.Global)
	if policySet.InclusionType != nil {
		d.Set("inclusion_type", *policySet.InclusionType)
	} else {
		d.Set("inclusion_type", "")
	}
	d.Set("policies_path", policySet.PoliciesPath)
	d.Set("policy_update_patterns", policySet.PolicyUpdatePatterns)
	d.Set("agent_enabled", policySet.AgentEnabled)

	d.Set("tag_match_logic", policySet.TagSelectorMatchingLogic)

	if policySet.Organization != nil {
		d.Set("organization", policySet.Organization.Name)
	}

	// Note: Old API endpoints return an empty string, so use the default in the schema
	if policySet.Kind != "" {
		d.Set("kind", policySet.Kind)
	}

	if policySet.Kind == tfe.TFPolicy {
		d.Set(policySetOverridableKey, false)
	} else if policySet.Overridable != nil {
		d.Set(policySetOverridableKey, policySet.Overridable)
	}

	if policySet.PolicyToolVersion != "" {
		d.Set("policy_tool_version", policySet.PolicyToolVersion)
	}

	// Set VCS policy set options.
	var vcsRepo []interface{}
	if policySet.VCSRepo != nil {
		vcsConfig := map[string]interface{}{
			"identifier":                 policySet.VCSRepo.Identifier,
			"ingress_submodules":         policySet.VCSRepo.IngressSubmodules,
			"oauth_token_id":             policySet.VCSRepo.OAuthTokenID,
			"github_app_installation_id": policySet.VCSRepo.GHAInstallationID,
		}

		// Get and assert the VCS repo configuration block.
		if v, ok := d.GetOk("vcs_repo"); ok {
			if vcsRepo, ok := v.([]interface{})[0].(map[string]interface{}); ok {
				// Only set the branch if one is configured.
				if branch, ok := vcsRepo["branch"].(string); ok && branch != "" {
					vcsConfig["branch"] = policySet.VCSRepo.Branch
				}
			}
		}

		vcsRepo = append(vcsRepo, vcsConfig)
	}

	d.Set("vcs_repo", vcsRepo)

	// Update the policies.
	var policyIDs []interface{}
	for _, policy := range policySet.Policies {
		policyIDs = append(policyIDs, policy.ID)
	}
	d.Set("policy_ids", policyIDs)

	// Update the workspaces.
	var workspaceIDs []interface{}
	if !policySet.Global {
		for _, workspace := range policySet.Workspaces {
			workspaceIDs = append(workspaceIDs, workspace.ID)
		}
	}
	d.Set("workspace_ids", workspaceIDs)

	err = helpers.WriteTFEIdentity(d, policySet.ID, config.Hostname)
	if err != nil {
		return err
	}

	return nil
}

func resourceTFEPolicySetUpdate(d *schema.ResourceData, meta interface{}) error {
	config := meta.(ConfiguredClient)

	if !d.GetRawConfig().GetAttr("inclusion_type").IsNull() && d.HasChange("inclusion_type") {
		if err := checkPolicySetInclusionTypeSupported(config.Client.IsCloud(), config.RemoteTFEVersion()); err != nil {
			return err
		}
	}

	kind := tfe.PolicyKind(d.Get("kind").(string))
	if err := validateTFPolicySetAttributes(d.GetRawConfig(), kind); err != nil {
		return err
	}

	name := d.Get("name").(string)
	global := d.Get("global").(bool)
	rawConfig := d.GetRawConfig()
	inclusionTypeConfigured := !rawConfig.GetAttr("inclusion_type").IsNull()
	allScope := inclusionTypeConfigured && isAllScopePolicySetInclusionType(d.Get("inclusion_type").(string))

	// If a user is setting the policy set to "global", make sure the workspaces
	// that _had_ been set are explicitly removed. This helps keep the policy
	// set's state in check
	if (global && d.HasChange("global")) || (allScope && d.HasChange("inclusion_type")) {
		// The new set of workspaces will be an empty set, so we don't need it
		oldWorkspaceIDs, _ := d.GetChange("workspace_ids")

		if oldWorkspaceIDs.(*schema.Set).Len() > 0 {
			options := tfe.PolicySetRemoveWorkspacesOptions{}

			for _, workspaceID := range oldWorkspaceIDs.(*schema.Set).List() {
				options.Workspaces = append(options.Workspaces, &tfe.Workspace{ID: workspaceID.(string)})
			}

			log.Printf("[DEBUG] Removing previous workspaces from now-global policy set: %s", d.Id())
			err := config.Client.PolicySets.RemoveWorkspaces(ctx, d.Id(), options)
			if err != nil {
				return fmt.Errorf("Error detaching policy set %s from workspaces: %w", d.Id(), err)
			}
		}
	}

	// Don't bother updating the policy set's attributes if they haven't changed
	fields := []string{
		"name", "description", "global", "inclusion_type", "vcs_repo",
		"overridable", "agent_enabled", "policy_tool_version",
		"policy_update_patterns", "tag_match_logic",
	}

	hasAnyChange := false
	for _, field := range fields {
		if d.HasChange(field) {
			hasAnyChange = true
			break
		}
	}

	if hasAnyChange {
		// Create a new options struct.
		options := tfe.PolicySetUpdateOptions{
			Name: tfe.String(name),
		}

		// Never send global together with inclusion_type; the API derives it.
		if inclusionTypeConfigured {
			if d.HasChange("inclusion_type") {
				options.InclusionType = tfe.NullableString(d.Get("inclusion_type").(string))
			}
		} else if d.HasChange("global") && (!rawConfig.GetAttr("global").IsNull() || !rawConfig.GetAttr("workspace_ids").IsNull()) {
			options.Global = tfe.Bool(global)
		}

		if desc, ok := d.GetOk("description"); ok {
			options.Description = tfe.String(desc.(string))
		}

		if kind != tfe.TFPolicy {
			if d.HasChange(policySetOverridableKey) {
				o := d.Get(policySetOverridableKey).(bool)
				options.Overridable = tfe.Bool(o)
			}

			if d.HasChange(policySetAgentEnabledKey) {
				o := d.Get(policySetAgentEnabledKey).(bool)
				options.AgentEnabled = tfe.Bool(o)
			}
		}

		if d.HasChange("tag_match_logic") {
			if v, ok := d.GetOk("tag_match_logic"); ok {
				options.TagSelectorMatchingLogic = tfe.NullableString(v.(string))
			} else {
				options.TagSelectorMatchingLogic = tfe.NullString()
			}
		}

		if policyToolVersion, ok := d.GetOk("policy_tool_version"); ok {
			options.PolicyToolVersion = tfe.String(policyToolVersion.(string))
		}

		if d.HasChange("policy_update_patterns") {
			if vPolicyUpdatePatterns, ok := d.GetOk("policy_update_patterns"); ok {
				for _, pattern := range vPolicyUpdatePatterns.([]interface{}) {
					options.PolicyUpdatePatterns = append(options.PolicyUpdatePatterns, pattern.(string))
				}
			} else {
				options.PolicyUpdatePatterns = []string{}
			}

			if d.GetRawConfig().GetAttr("policy_update_patterns").IsNull() {
				options.PolicyUpdatePatterns = nil
			}
		}

		if v, ok := d.GetOk("vcs_repo"); ok {
			vcsRepo := v.([]interface{})[0].(map[string]interface{})

			options.VCSRepo = &tfe.VCSRepoOptions{
				Identifier:        tfe.String(vcsRepo["identifier"].(string)),
				Branch:            tfe.String(vcsRepo["branch"].(string)),
				IngressSubmodules: tfe.Bool(vcsRepo["ingress_submodules"].(bool)),
				OAuthTokenID:      tfe.String(vcsRepo["oauth_token_id"].(string)),
				GHAInstallationID: tfe.String(vcsRepo["github_app_installation_id"].(string)),
			}
		}

		log.Printf("[DEBUG] Update configuration for policy set: %s", d.Id())
		_, err := config.Client.PolicySets.Update(ctx, d.Id(), options)
		if err != nil {
			return fmt.Errorf(
				"Error updating configuration for policy set %s: %w", d.Id(), err)
		}
	}

	if d.HasChange("policy_ids") {
		oldSet, newSet := d.GetChange("policy_ids")
		oldPolicyIDs := oldSet.(*schema.Set).Difference(newSet.(*schema.Set))
		newPolicyIDs := newSet.(*schema.Set).Difference(oldSet.(*schema.Set))

		// First add the new policies.
		if newPolicyIDs.Len() > 0 {
			options := tfe.PolicySetAddPoliciesOptions{}

			for _, policyID := range newPolicyIDs.List() {
				options.Policies = append(options.Policies, &tfe.Policy{ID: policyID.(string)})
			}

			log.Printf("[DEBUG] Add policies to policy set: %s", d.Id())
			err := config.Client.PolicySets.AddPolicies(ctx, d.Id(), options)
			if err != nil {
				return fmt.Errorf("Error adding policies to policy set %s: %w", d.Id(), err)
			}
		}

		// Then remove all the old policies.
		if oldPolicyIDs.Len() > 0 {
			options := tfe.PolicySetRemovePoliciesOptions{}

			for _, policyID := range oldPolicyIDs.List() {
				options.Policies = append(options.Policies, &tfe.Policy{ID: policyID.(string)})
			}

			log.Printf("[DEBUG] Remove policies from policy set: %s", d.Id())
			err := config.Client.PolicySets.RemovePolicies(ctx, d.Id(), options)
			if err != nil {
				return fmt.Errorf("Error removing policies from policy set %s: %w", d.Id(), err)
			}
		}
	}

	_, hasVCSRepo := d.GetOk("vcs_repo")
	if d.HasChange("slug") && !hasVCSRepo {
		err := resourceTFEPolicySetUploadVersion(config.Client, d, d.Id())
		if err != nil {
			return err
		}
	}

	if !global && !allScope && d.HasChange("workspace_ids") {
		oldWorkspaceIDValues, newWorkspaceIDValues := d.GetChange("workspace_ids")
		newWorkspaceIDsSet := newWorkspaceIDValues.(*schema.Set)
		oldWorkspaceIDsSet := oldWorkspaceIDValues.(*schema.Set)

		newWorkspaceIDs := newWorkspaceIDsSet.Difference(oldWorkspaceIDsSet)
		oldWorkspaceIDs := oldWorkspaceIDsSet.Difference(newWorkspaceIDsSet)

		// First add the new workspaces.
		if newWorkspaceIDs.Len() > 0 {
			options := tfe.PolicySetAddWorkspacesOptions{}

			for _, workspaceID := range newWorkspaceIDs.List() {
				options.Workspaces = append(options.Workspaces, &tfe.Workspace{ID: workspaceID.(string)})
			}

			log.Printf("[DEBUG] Attach policy set to workspaces: %s", d.Id())
			err := config.Client.PolicySets.AddWorkspaces(ctx, d.Id(), options)
			if err != nil {
				return fmt.Errorf("Error attaching policy set %s to workspaces: %w", d.Id(), err)
			}
		}

		// Then remove all the old workspaces.
		if oldWorkspaceIDs.Len() > 0 {
			options := tfe.PolicySetRemoveWorkspacesOptions{}

			for _, workspaceID := range oldWorkspaceIDs.List() {
				options.Workspaces = append(options.Workspaces, &tfe.Workspace{ID: workspaceID.(string)})
			}

			log.Printf("[DEBUG] Detach policy set from workspaces: %s", d.Id())
			err := config.Client.PolicySets.RemoveWorkspaces(ctx, d.Id(), options)
			if err != nil {
				return fmt.Errorf("Error detaching policy set %s from workspaces: %w", d.Id(), err)
			}
		}
	}

	return resourceTFEPolicySetRead(d, meta)
}

func resourceTFEPolicySetDelete(d *schema.ResourceData, meta interface{}) error {
	config := meta.(ConfiguredClient)

	log.Printf("[DEBUG] Delete policy set: %s", d.Id())
	err := config.Client.PolicySets.Delete(ctx, d.Id())
	if err != nil {
		if err == tfe.ErrResourceNotFound {
			return nil
		}
		return fmt.Errorf("Error deleting policy set %s: %w", d.Id(), err)
	}

	return nil
}

func resourceTFEPolicySetUploadVersion(client *tfe.Client, d *schema.ResourceData, policySetID string) error {
	log.Printf("[DEBUG] Create policy set version for policy set %s.", policySetID)
	psv, err := client.PolicySetVersions.Create(ctx, policySetID)
	if err != nil {
		return fmt.Errorf("Error creating policy set version for policy set %s: %w", policySetID, err)
	}

	slug := d.Get("slug").(map[string]interface{})
	path := slug["source_path"].(string)

	log.Printf("[DEBUG] Upload policy set version %s.", psv.ID)
	err = client.PolicySetVersions.Upload(ctx, *psv, path)
	if err != nil {
		return fmt.Errorf("Error uploading policies for policy set version %s: %w", psv.ID, err)
	}

	return nil
}

func validateTFPolicySetAttributes(config cty.Value, kind tfe.PolicyKind) error {
	if kind != tfe.TFPolicy {
		return nil
	}
	if !config.IsKnown() || config.IsNull() {
		return nil
	}
	for _, attribute := range []string{policySetAgentEnabledKey, policySetOverridableKey} {
		value := config.GetAttr(attribute)
		if !value.IsKnown() || value.IsNull() {
			continue
		}
		return fmt.Errorf("%s is not supported when kind is \"tfpolicy\"", attribute)
	}
	return nil
}

func policySetGlobalForInclusionType(inclusionType string, kind tfe.PolicyKind) bool {
	switch inclusionType {
	case "global":
		return true
	case "workspaces":
		return kind != tfe.TFPolicy
	}
	return false
}

func isAllScopePolicySetInclusionType(inclusionType string) bool {
	switch inclusionType {
	case "global", "workspaces", "stacks":
		return true
	}
	return false
}

func validatePolicySetInclusionTypeWorkspaceIDs(config cty.Value) error {
	if !config.IsKnown() || config.IsNull() {
		return nil
	}
	it := config.GetAttr("inclusion_type")
	if !it.IsKnown() || it.IsNull() || it.AsString() == "explicit" {
		return nil
	}
	ids := config.GetAttr("workspace_ids")
	if ids.IsNull() || !ids.IsWhollyKnown() || ids.LengthInt() == 0 {
		return nil
	}
	return fmt.Errorf("workspace_ids must be empty when inclusion_type is %q", it.AsString())
}

func customizeDiffPolicySetInclusionType(diff *schema.ResourceDiff) error {
	config := diff.GetRawConfig()
	if !config.IsKnown() || config.IsNull() {
		return nil
	}
	it := config.GetAttr("inclusion_type")
	g := config.GetAttr("global")
	if !it.IsNull() && (!it.IsKnown() || diff.HasChange("inclusion_type")) {
		if diff.NewValueKnown("inclusion_type") && diff.NewValueKnown("kind") {
			kind := tfe.PolicyKind(diff.Get("kind").(string))
			return diff.SetNew("global", policySetGlobalForInclusionType(diff.Get("inclusion_type").(string), kind))
		}
		return diff.SetNewComputed("global")
	}
	if !g.IsNull() && (!g.IsKnown() || diff.HasChange("global")) {
		return diff.SetNewComputed("inclusion_type")
	}
	// workspace_ids without global or inclusion_type means "selected workspaces",
	// so a global policy set must become non-global.
	ws := config.GetAttr("workspace_ids")
	if g.IsNull() && it.IsNull() && !ws.IsNull() && diff.Get("global").(bool) {
		if !ws.IsKnown() {
			// It may resolve to null at apply, so don't plan a known global.
			if err := diff.SetNewComputed("global"); err != nil {
				return err
			}
			return diff.SetNewComputed("inclusion_type")
		}
		if err := diff.SetNew("global", false); err != nil {
			return err
		}
		return diff.SetNewComputed("inclusion_type")
	}
	return nil
}
