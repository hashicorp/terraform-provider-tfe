// Copyright IBM Corp. 2018, 2026
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestPreserveOrganizationCase(t *testing.T) {
	cases := map[string]struct {
		prior    types.String
		apiOrg   string
		expected types.String
	}{
		"null prior":           {types.StringNull(), "myorg", types.StringValue("myorg")},
		"unknown prior":        {types.StringUnknown(), "myorg", types.StringValue("myorg")},
		"same":                 {types.StringValue("myorg"), "myorg", types.StringValue("myorg")},
		"differs only by case": {types.StringValue("MyOrg"), "myorg", types.StringValue("MyOrg")},
		"different org":        {types.StringValue("otherorg"), "myorg", types.StringValue("myorg")},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			got := preserveOrganizationCase(tc.prior, tc.apiOrg)
			if !got.Equal(tc.expected) {
				t.Errorf("expected %s, got %s", tc.expected, got)
			}
		})
	}
}
