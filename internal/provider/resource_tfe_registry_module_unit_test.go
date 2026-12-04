// Copyright IBM Corp. 2018, 2026
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func TestTFERegistryModuleLegacyImport(t *testing.T) {
	cases := map[string]struct {
		importID string
		want     map[string]string
		wantErr  string
	}{
		"legacy private module": {
			importID: "org/name/aws/mod-123",
			want: map[string]string{
				"organization":    "org",
				"name":            "name",
				"module_provider": "aws",
				"id":              "mod-123",
				"namespace":       "org",
				"registry_name":   "private",
			},
		},
		"six-part module with explicit namespace": {
			importID: "org/public/hashicorp/name/aws/mod-123",
			want: map[string]string{
				"organization":    "org",
				"name":            "name",
				"module_provider": "aws",
				"id":              "mod-123",
				"namespace":       "hashicorp",
				"registry_name":   "public",
			},
		},
		"invalid part count": {
			importID: "org/name/aws",
			wantErr:  "invalid registry module import format: org/name/aws (expected <ORGANIZATION>/<REGISTRY_NAME>/<NAMESPACE>/<REGISTRY MODULE NAME>/<REGISTRY MODULE PROVIDER>/<REGISTRY MODULE ID>)",
		},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			resource := resourceTFERegistryModule()
			d := schema.TestResourceDataRaw(t, resource.Schema, nil)
			d.SetId(tc.importID)
			// TestResourceDataRaw does not initialize the identity schema.
			d = resource.Data(d.State())

			got, err := resourceTFERegistryModuleImporter(context.Background(), d, nil)
			if tc.wantErr != "" {
				if err == nil || err.Error() != tc.wantErr {
					t.Fatalf("got error %v, want %q", err, tc.wantErr)
				}
				if got != nil {
					t.Errorf("got imported resources %v, want nil", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected import error: %v", err)
			}
			if len(got) != 1 || got[0] != d {
				t.Fatalf("got imported resources %v, want [%v]", got, d)
			}
			if d.Id() != tc.want["id"] {
				t.Errorf("got ID %q, want %q", d.Id(), tc.want["id"])
			}
			for attribute, want := range tc.want {
				if got := d.Get(attribute); got != want {
					t.Errorf("got %s %q, want %q", attribute, got, want)
				}
			}
		})
	}
}
