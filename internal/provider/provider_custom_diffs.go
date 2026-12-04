// Copyright IBM Corp. 2018, 2025
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func customizeDiffIfProviderDefaultOrganizationChanged(c context.Context, diff *schema.ResourceDiff, meta interface{}) error {
	config := meta.(ConfiguredClient)

	configOrg := diff.GetRawConfig().GetAttr("organization")
	plannedOrg := diff.Get("organization").(string)

	if configOrg.IsNull() && !strings.EqualFold(config.Organization, plannedOrg) {
		// There is no organization configured on the resource, yet the provider org is different from
		// the planned organization. We must conclude that the provider default organization changed.
		if err := diff.SetNew("organization", config.Organization); err != nil {
			return err
		}
	}
	return nil
}

func modifyPlanForDefaultOrganizationChange(ctx context.Context, providerDefaultOrg string, state tfsdk.State, configAttributes, planAttributes AttrGettable, resp *resource.ModifyPlanResponse) {
	if state.Raw.IsNull() {
		return
	}

	orgPath := path.Root("organization")

	var configOrg, plannedOrg types.String
	resp.Diagnostics.Append(configAttributes.GetAttribute(ctx, orgPath, &configOrg)...)
	resp.Diagnostics.Append(planAttributes.GetAttribute(ctx, orgPath, &plannedOrg)...)

	if configOrg.IsNull() && !plannedOrg.IsNull() && !strings.EqualFold(providerDefaultOrg, plannedOrg.ValueString()) {
		// There is no organization configured on the resource, yet the provider org is different from
		// the planned organization value. We must conclude that the provider default organization changed.
		resp.Plan.SetAttribute(ctx, orgPath, types.StringValue(providerDefaultOrg))
		resp.RequiresReplace.Append(orgPath)
	}
}

const caseInsensitiveOrganizationDescription = "Name of the organization. If omitted, organization must be defined in the provider config. " +
	"Organization names are case-insensitive, and the value is kept in state as configured. Changing only its case forces a replacement. " +
	"Import records the organization's name in lowercase, so after an import, configure the name in lowercase to avoid a replacement."

// preserveOrganizationCase returns the organization name to store in state
// given the name returned by the API.
func preserveOrganizationCase(prior types.String, apiOrg string) types.String {
	if !prior.IsNull() && !prior.IsUnknown() && strings.EqualFold(prior.ValueString(), apiOrg) {
		return prior
	}
	return types.StringValue(apiOrg)
}
