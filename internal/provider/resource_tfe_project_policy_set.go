// Copyright IBM Corp. 2018, 2025
// SPDX-License-Identifier: MPL-2.0

// NOTE: This is a legacy resource and should be migrated to the Plugin
// Framework if substantial modifications are planned. See
// docs/new-resources.md if planning to use this code as boilerplate for
// a new resource.

package provider

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strings"

	tfe "github.com/hashicorp/go-tfe"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func resourceTFEProjectPolicySet() *schema.Resource {
	return &schema.Resource{
		Description: "Adds and removes policy sets from a project." +
			"\n\nPolicies are rules enforced on Terraform runs. Three policy-as-code frameworks are integrated with HCP Terraform and Terraform Enterprise: Sentinel, Open Policy Agent (OPA), and Terraform policy (`tfpolicy`). On Terraform Enterprise, Terraform policy requires v2.1.0 or later." +
			"\n\nPolicy sets are groups of policies that are applied together to related workspaces. By using policy sets, you can group your policies by attributes such as environment or region. Individual policies that are members of policy sets will only be checked for workspaces that the policy set is attached to." +
			"\n\n~> **Note:** Tag-based scoping and explicit workspace/project associations are mutually exclusive on a policy set. To switch between them, first remove the existing association (`terraform apply`), then add the new one (`terraform apply`)." +
			"\n\n-> **Note:** Do not mix this resource with scope changes made outside Terraform. Set `inclusion_type` on `tfe_policy_set` so that scope changes made in the UI are reverted on the next apply.",

		Create: resourceTFEProjectPolicySetCreate,
		Read:   resourceTFEProjectPolicySetRead,
		Delete: resourceTFEProjectPolicySetDelete,
		Importer: &schema.ResourceImporter{
			StateContext: resourceTFEProjectPolicySetImporter,
		},

		Schema: map[string]*schema.Schema{
			"id": {
				Description: "The ID of the policy set attachment. ID format: `<project-id>_<policy-set-id>`.",
				Type:        schema.TypeString,
				Computed:    true,
			},

			"policy_set_id": {
				Description: "ID of the policy set.",
				Type:        schema.TypeString,
				Required:    true,
				ForceNew:    true,
			},

			"project_id": {
				Description: "Project ID to add the policy set to.",
				Type:        schema.TypeString,
				Required:    true,
				ForceNew:    true,
			},
		},
	}
}

func resourceTFEProjectPolicySetCreate(d *schema.ResourceData, meta interface{}) error {
	config := meta.(ConfiguredClient)

	policySetID := d.Get("policy_set_id").(string)
	projectID := d.Get("project_id").(string)

	policySetAddProjectsOptions := tfe.PolicySetAddProjectsOptions{}
	policySetAddProjectsOptions.Projects = append(policySetAddProjectsOptions.Projects, &tfe.Project{ID: projectID})

	err := config.Client.PolicySets.AddProjects(ctx, policySetID, policySetAddProjectsOptions)
	err = withPolicySetInclusionTypeHint(ctx, config.Client, policySetID, err)
	if err != nil {
		return fmt.Errorf(
			"error attaching policy set id %s to project %s: %w", policySetID, projectID, err)
	}

	d.SetId(fmt.Sprintf("%s_%s", projectID, policySetID))

	return resourceTFEProjectPolicySetRead(d, meta)
}

func resourceTFEProjectPolicySetRead(d *schema.ResourceData, meta interface{}) error {
	config := meta.(ConfiguredClient)

	policySetID := d.Get("policy_set_id").(string)
	projectID := d.Get("project_id").(string)

	log.Printf("[DEBUG] Read configuration of project policy set: %s", policySetID)
	policySet, err := config.Client.PolicySets.ReadWithOptions(ctx, policySetID, &tfe.PolicySetReadOptions{
		Include: []tfe.PolicySetIncludeOpt{tfe.PolicySetProjects},
	})
	if err != nil {
		if errors.Is(err, tfe.ErrResourceNotFound) {
			log.Printf("[DEBUG] Policy set %s no longer exists", policySetID)
			d.SetId("")
			return nil
		}
		return fmt.Errorf("error reading configuration of policy set %s: %w", policySetID, err)
	}

	isProjectAttached := false
	for _, project := range policySet.Projects {
		if project.ID == projectID {
			isProjectAttached = true
			d.Set("project_id", projectID)
			break
		}
	}

	if !isProjectAttached {
		log.Printf("[DEBUG] Project %s not attached to policy set %s. Removing from state.", projectID, policySetID)
		d.SetId("")
		return nil
	}

	d.Set("policy_set_id", policySetID)
	return nil
}

func resourceTFEProjectPolicySetDelete(d *schema.ResourceData, meta interface{}) error {
	config := meta.(ConfiguredClient)

	policySetID := d.Get("policy_set_id").(string)
	projectID := d.Get("project_id").(string)

	log.Printf("[DEBUG] Detaching project (%s) from policy set (%s)", projectID, policySetID)
	policySetRemoveProjectsOptions := tfe.PolicySetRemoveProjectsOptions{}
	policySetRemoveProjectsOptions.Projects = append(policySetRemoveProjectsOptions.Projects, &tfe.Project{ID: projectID})

	err := config.Client.PolicySets.RemoveProjects(ctx, policySetID, policySetRemoveProjectsOptions)
	if err != nil {
		return fmt.Errorf(
			"error detaching project %s from policy set %s: %w", projectID, policySetID, err)
	}

	return nil
}

func resourceTFEProjectPolicySetImporter(ctx context.Context, d *schema.ResourceData, meta interface{}) ([]*schema.ResourceData, error) {
	// The format of the import ID is <ORGANIZATION/PROJECT ID/POLICYSET NAME>
	splitID := strings.SplitN(d.Id(), "/", 3)
	if len(splitID) != 3 {
		return nil, fmt.Errorf(
			"invalid project policy set input format: %s (expected <ORGANIZATION>/<PROJECT ID>/<POLICYSET NAME>)",
			splitID,
		)
	}

	organization, projectID, policySetName := splitID[0], splitID[1], splitID[2]

	config := meta.(ConfiguredClient)

	// Ensure the named project exists before fetching all the policy sets in the org
	_, err := config.Client.Projects.Read(ctx, projectID)
	if err != nil {
		return nil, fmt.Errorf("error reading configuration of project %s in organization %s: %w", projectID, organization, err)
	}

	options := &tfe.PolicySetListOptions{Include: []tfe.PolicySetIncludeOpt{tfe.PolicySetProjects}}
	for {
		list, err := config.Client.PolicySets.List(ctx, organization, options)
		if err != nil {
			return nil, fmt.Errorf("error retrieving organization's list of policy sets: %w", err)
		}
		for _, policySet := range list.Items {
			if policySet.Name != policySetName {
				continue
			}

			for _, project := range policySet.Projects {
				if project.ID != projectID {
					continue
				}

				d.Set("project_id", project.ID)
				d.Set("policy_set_id", policySet.ID)
				d.SetId(fmt.Sprintf("%s_%s", project.ID, policySet.ID))

				return []*schema.ResourceData{d}, nil
			}
		}

		// Exit the loop when we've seen all pages.
		if list.CurrentPage >= list.TotalPages {
			break
		}

		// Update the page number to get the next page.
		options.PageNumber = list.NextPage
	}

	return nil, fmt.Errorf("project %s has not been assigned to policy set %s", projectID, policySetName)
}
