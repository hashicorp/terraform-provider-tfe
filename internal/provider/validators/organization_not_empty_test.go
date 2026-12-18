// Copyright IBM Corp. 2018, 2026
// SPDX-License-Identifier: MPL-2.0

package validators

import (
	"context"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestOrganizationNotEmpty(t *testing.T) {
	cases := map[string]struct {
		value     types.String
		wantError bool
	}{
		"null is allowed": {
			value: types.StringNull(),
		},
		"unknown is allowed": {
			value: types.StringUnknown(),
		},
		"a name is allowed": {
			value: types.StringValue("my-org"),
		},
		"an empty string is rejected": {
			value:     types.StringValue(""),
			wantError: true,
		},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			req := validator.StringRequest{Path: path.Root("organization"), ConfigValue: tc.value}
			resp := &validator.StringResponse{}

			OrganizationNotEmpty().ValidateString(context.Background(), req, resp)

			if hasError := resp.Diagnostics.HasError(); hasError != tc.wantError {
				t.Fatalf("expected error=%v, got %v: %v", tc.wantError, hasError, resp.Diagnostics)
			}
			if tc.wantError {
				detail := resp.Diagnostics.Errors()[0].Detail()
				if !strings.Contains(detail, "organization must not be an empty string") {
					t.Fatalf("unexpected error detail: %s", detail)
				}
			}
		})
	}
}
