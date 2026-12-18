// Copyright IBM Corp. 2018, 2026
// SPDX-License-Identifier: MPL-2.0

package validators

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
)

// organizationNotEmptyValidator rejects an empty organization string. SDKv2
// treated `organization = ""` as unset and fell back to the provider's default
// organization; the plugin framework keeps the configured value, so an empty
// string is rejected instead of being given a meaning.
type organizationNotEmptyValidator struct{}

func (organizationNotEmptyValidator) Description(_ context.Context) string {
	return "organization must not be an empty string"
}

func (v organizationNotEmptyValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (organizationNotEmptyValidator) ValidateString(_ context.Context, request validator.StringRequest, response *validator.StringResponse) {
	if request.ConfigValue.IsNull() || request.ConfigValue.IsUnknown() {
		return
	}

	if request.ConfigValue.ValueString() != "" {
		return
	}

	response.Diagnostics.AddAttributeError(
		request.Path,
		"Invalid Attribute Value",
		"organization must not be an empty string. Omit it, or set it to null, to use the provider's default organization.",
	)
}

// OrganizationNotEmpty returns a validator that rejects an empty string for an
// `organization` attribute. Omit the attribute, or set it to null, to use the
// provider's default organization.
func OrganizationNotEmpty() validator.String {
	return organizationNotEmptyValidator{}
}
