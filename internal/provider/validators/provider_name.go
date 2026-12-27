// Copyright IBM Corp. 2018, 2026
// SPDX-License-Identifier: MPL-2.0

package validators

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	tfaddr "github.com/hashicorp/terraform-registry-address"
)

type providerNameValidator struct{}

func (v providerNameValidator) Description(_ context.Context) string {
	return "value must be a provider name that Terraform accepts in required_providers"
}

func (v providerNameValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v providerNameValidator) ValidateString(_ context.Context, request validator.StringRequest, response *validator.StringResponse) {
	if request.ConfigValue.IsNull() || request.ConfigValue.IsUnknown() {
		return
	}

	name := request.ConfigValue.ValueString()
	if _, err := tfaddr.ParseProviderPart(name); err != nil {
		response.Diagnostics.AddAttributeError(
			request.Path,
			"Invalid Provider Name",
			fmt.Sprintf("Terraform can't install a provider named %q: %s.", name, err),
		)
	}
}

// ProviderName returns a validator that accepts only names Terraform can use as
// the type in a provider source address. It calls the same parser Terraform
// uses for required_providers.
func ProviderName() validator.String {
	return providerNameValidator{}
}
