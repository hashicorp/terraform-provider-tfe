// Copyright IBM Corp. 2018, 2026
// SPDX-License-Identifier: MPL-2.0

package validators

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestProviderName(t *testing.T) {
	cases := map[string]struct {
		value     types.String
		wantError bool
	}{
		"null is allowed":                 {value: types.StringNull()},
		"unknown is allowed":              {value: types.StringUnknown()},
		"letters":                         {value: types.StringValue("aws")},
		"digits and dashes":               {value: types.StringValue("my-provider-2")},
		"upper case":                      {value: types.StringValue("AWS")},
		"underscore is rejected":          {value: types.StringValue("bigip_fork"), wantError: true},
		"dot is rejected":                 {value: types.StringValue("big.ip"), wantError: true},
		"slash is rejected":               {value: types.StringValue("f5/bigip"), wantError: true},
		"leading dash is rejected":        {value: types.StringValue("-bigip"), wantError: true},
		"trailing dash is rejected":       {value: types.StringValue("bigip-"), wantError: true},
		"consecutive dashes are rejected": {value: types.StringValue("big--ip"), wantError: true},
		"empty string is rejected":        {value: types.StringValue(""), wantError: true},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			resp := &validator.StringResponse{}
			ProviderName().ValidateString(context.Background(), validator.StringRequest{ConfigValue: tc.value}, resp)

			if got := resp.Diagnostics.HasError(); got != tc.wantError {
				t.Errorf("got error %t, want %t: %v", got, tc.wantError, resp.Diagnostics)
			}
		})
	}
}
