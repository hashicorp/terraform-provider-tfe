// Copyright IBM Corp. 2018, 2026
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/stretchr/testify/require"
)

func testTDPAddonDefinitionSchema(t *testing.T, r *resourceTFETDPAddonDefinition) schema.Schema {
	t.Helper()
	var resp resource.SchemaResponse
	r.Schema(context.Background(), resource.SchemaRequest{}, &resp)
	require.False(t, resp.Diagnostics.HasError())
	return resp.Schema
}

func testTDPAddonDefinitionState(t *testing.T, s schema.Schema, model modelTFETDPAddonDefinition) tfsdk.State {
	t.Helper()
	state := tfsdk.State{
		Schema: s,
		Raw:    tftypes.NewValue(s.Type().TerraformType(context.Background()), nil),
	}
	diags := state.Set(context.Background(), model)
	require.False(t, diags.HasError(), diags)
	return state
}

func testTDPAddonDefinitionPlan(t *testing.T, s schema.Schema, model modelTFETDPAddonDefinition) tfsdk.Plan {
	t.Helper()
	plan := tfsdk.Plan{
		Schema: s,
		Raw:    tftypes.NewValue(s.Type().TerraformType(context.Background()), nil),
	}
	diags := plan.Set(context.Background(), model)
	require.False(t, diags.HasError(), diags)
	return plan
}

func testTDPAddonDefinitionConfig(t *testing.T, s schema.Schema, model modelTFETDPAddonDefinition) tfsdk.Config {
	t.Helper()
	return tfsdk.Config{
		Schema: s,
		Raw:    testTDPAddonDefinitionPlan(t, s, model).Raw,
	}
}

func writeJSONAPI(t *testing.T, w http.ResponseWriter, status int, payload map[string]any) {
	t.Helper()
	w.Header().Set("Content-Type", "application/vnd.api+json")
	w.WriteHeader(status)
	if payload != nil {
		require.NoError(t, json.NewEncoder(w).Encode(payload))
	}
}

func TestTDPAddonDefinitionCreateAndIncompleteReRead(t *testing.T) {
	ctx := context.Background()

	var postBody map[string]any
	getCount := 0
	clientV2 := testTfeClientV2(t, http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		switch {
		case req.Method == http.MethodPost && req.URL.Path == "/api/v2/dev-portal/organizations/default-org/addon-definitions":
			raw, err := io.ReadAll(req.Body)
			require.NoError(t, err)
			require.NoError(t, json.Unmarshal(raw, &postBody))
			// Return an incomplete response (missing attributes) to verify re-read.
			writeJSONAPI(t, w, http.StatusCreated, map[string]any{
				"data": map[string]any{
					"id":   "aod-123",
					"type": "tdp-addon-definitions",
				},
			})
		case req.Method == http.MethodGet && req.URL.Path == "/api/v2/dev-portal/organizations/default-org/addon-definitions/aod-123":
			getCount++
			writeJSONAPI(t, w, http.StatusOK, map[string]any{
				"data": map[string]any{
					"id":   "aod-123",
					"type": "tdp-addon-definitions",
					"attributes": map[string]any{
						"name":            "postgres_addon",
						"summary":         "Managed Postgres",
						"description":     "Provisions a Postgres instance",
						"module-source":   "app.terraform.io/default-org/postgres/aws",
						"module-id":       "nocode-abc",
						"readme-template": "# Postgres",
						"created-at":      "2026-12-01T10:00:00Z",
						"updated-at":      "2026-12-01T10:05:00Z",
						"variable-options": []map[string]any{
							{
								"variable-name": "size",
								"options":       []string{"small", "large"},
								"user-editable": true,
							},
						},
					},
				},
			})
		default:
			t.Fatalf("unexpected request: %s %s", req.Method, req.URL.Path)
		}
	}))

	r := &resourceTFETDPAddonDefinition{
		config: ConfiguredClient{
			ClientV2:     clientV2,
			Organization: "default-org",
		},
	}
	s := testTDPAddonDefinitionSchema(t, r)

	varOpts, diags := types.SetValueFrom(ctx, tdpAddonDefinitionVariableOptionObjectType, []modelTDPAddonDefinitionVariableOption{
		{
			VariableName: types.StringValue("size"),
			Options:      types.ListValueMust(types.StringType, []attr.Value{types.StringValue("small"), types.StringValue("large")}),
			UserEditable: types.BoolValue(true),
		},
	})
	require.False(t, diags.HasError())

	planModel := modelTFETDPAddonDefinition{
		ID:              types.StringUnknown(),
		Organization:    types.StringNull(),
		Name:            types.StringValue("postgres_addon"),
		Summary:         types.StringValue("Managed Postgres"),
		Description:     types.StringValue("Provisions a Postgres instance"),
		ModuleSource:    types.StringValue("app.terraform.io/default-org/postgres/aws"),
		ModuleID:        types.StringValue("nocode-abc"),
		ReadmeTemplate:  types.StringValue("# Postgres"),
		VariableOptions: varOpts,
		CreatedAt:       types.StringUnknown(),
		UpdatedAt:       types.StringUnknown(),
	}

	resp := resource.CreateResponse{
		State: tfsdk.State{
			Schema: s,
			Raw:    tftypes.NewValue(s.Type().TerraformType(ctx), nil),
		},
	}
	r.Create(ctx, resource.CreateRequest{
		Config: testTDPAddonDefinitionConfig(t, s, planModel),
		Plan:   testTDPAddonDefinitionPlan(t, s, planModel),
	}, &resp)

	require.False(t, resp.Diagnostics.HasError(), resp.Diagnostics)
	require.Equal(t, 1, getCount, "expected follow-up GET when POST response is incomplete")

	data := postBody["data"].(map[string]any)
	require.Equal(t, "tdp-addon-definitions", data["type"])
	attrs := data["attributes"].(map[string]any)
	require.Equal(t, "postgres_addon", attrs["name"])
	require.Equal(t, "Managed Postgres", attrs["summary"])
	require.Equal(t, "nocode-abc", attrs["module-id"])

	var got modelTFETDPAddonDefinition
	require.False(t, resp.State.Get(ctx, &got).HasError())
	require.Equal(t, "aod-123", got.ID.ValueString())
	require.Equal(t, "default-org", got.Organization.ValueString())
	require.Equal(t, "2026-12-01T10:00:00Z", got.CreatedAt.ValueString())
	require.Equal(t, "2026-12-01T10:05:00Z", got.UpdatedAt.ValueString())
	require.Equal(t, "nocode-abc", got.ModuleID.ValueString())
}

func TestTDPAddonDefinitionUpdateSendsFullPayloadAndClearsOptionals(t *testing.T) {
	ctx := context.Background()

	var patchBody map[string]any
	clientV2 := testTfeClientV2(t, http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		require.Equal(t, http.MethodPatch, req.Method)
		require.Equal(t, "/api/v2/dev-portal/organizations/my-org/addon-definitions/aod-123", req.URL.Path)

		raw, err := io.ReadAll(req.Body)
		require.NoError(t, err)
		require.NoError(t, json.Unmarshal(raw, &patchBody))

		writeJSONAPI(t, w, http.StatusOK, map[string]any{
			"data": map[string]any{
				"id":   "aod-123",
				"type": "tdp-addon-definitions",
				"attributes": map[string]any{
					"name":             "postgres_addon_v2",
					"summary":          "Updated summary",
					"description":      "",
					"module-source":    "app.terraform.io/my-org/postgres/aws",
					"module-id":        "nocode-abc",
					"readme-template":  "",
					"variable-options": []any{},
					"created-at":       "2026-12-01T10:00:00Z",
					"updated-at":       "2026-12-01T11:00:00Z",
				},
			},
		})
	}))

	r := &resourceTFETDPAddonDefinition{
		config: ConfiguredClient{ClientV2: clientV2},
	}
	s := testTDPAddonDefinitionSchema(t, r)

	priorModel := modelTFETDPAddonDefinition{
		ID:              types.StringValue("aod-123"),
		Organization:    types.StringValue("my-org"),
		Name:            types.StringValue("postgres_addon"),
		Summary:         types.StringValue("Old summary"),
		Description:     types.StringValue("Old description"),
		ModuleSource:    types.StringValue("app.terraform.io/my-org/postgres/aws"),
		ModuleID:        types.StringValue("nocode-abc"),
		ReadmeTemplate:  types.StringValue("# Old"),
		VariableOptions: types.SetNull(tdpAddonDefinitionVariableOptionObjectType),
		CreatedAt:       types.StringValue("2026-12-01T10:00:00Z"),
		UpdatedAt:       types.StringValue("2026-12-01T10:05:00Z"),
	}
	planModel := modelTFETDPAddonDefinition{
		ID:              types.StringValue("aod-123"),
		Organization:    types.StringValue("my-org"),
		Name:            types.StringValue("postgres_addon_v2"),
		Summary:         types.StringValue("Updated summary"),
		Description:     types.StringNull(),
		ModuleSource:    types.StringValue("app.terraform.io/my-org/postgres/aws"),
		ModuleID:        types.StringValue("nocode-abc"),
		ReadmeTemplate:  types.StringNull(),
		VariableOptions: types.SetNull(tdpAddonDefinitionVariableOptionObjectType),
		CreatedAt:       types.StringValue("2026-12-01T10:00:00Z"),
		UpdatedAt:       types.StringUnknown(),
	}

	resp := resource.UpdateResponse{
		State: testTDPAddonDefinitionState(t, s, priorModel),
	}
	r.Update(ctx, resource.UpdateRequest{
		State: testTDPAddonDefinitionState(t, s, priorModel),
		Plan:  testTDPAddonDefinitionPlan(t, s, planModel),
	}, &resp)

	require.False(t, resp.Diagnostics.HasError(), resp.Diagnostics)

	attrs := patchBody["data"].(map[string]any)["attributes"].(map[string]any)
	require.Equal(t, "postgres_addon_v2", attrs["name"])
	require.Equal(t, "Updated summary", attrs["summary"])
	require.Equal(t, "app.terraform.io/my-org/postgres/aws", attrs["module-source"])
	require.Equal(t, "nocode-abc", attrs["module-id"])

	// Cleared optional fields must be explicitly present as empty values.
	desc, hasDesc := attrs["description"]
	require.True(t, hasDesc, "description should be present in full PATCH payload")
	require.Equal(t, "", desc)

	readme, hasReadme := attrs["readme-template"]
	require.True(t, hasReadme, "readme-template should be present in full PATCH payload")
	require.Equal(t, "", readme)

	varOpts, hasVarOpts := attrs["variable-options"]
	require.True(t, hasVarOpts, "variable-options should be present in full PATCH payload")
	require.Empty(t, varOpts)

	var got modelTFETDPAddonDefinition
	require.False(t, resp.State.Get(ctx, &got).HasError())
	require.Equal(t, "postgres_addon_v2", got.Name.ValueString())
	require.True(t, got.Description.IsNull())
	require.True(t, got.ReadmeTemplate.IsNull())
	require.True(t, got.VariableOptions.IsNull())
	require.Equal(t, "2026-12-01T11:00:00Z", got.UpdatedAt.ValueString())
}

func TestTDPAddonDefinitionReadAndDelete404Handling(t *testing.T) {
	ctx := context.Background()

	tests := []struct {
		name         string
		listStatus   int
		expectError  bool
		expectRemove bool
	}{
		{
			name:         "tdp available removes state on read and succeeds on delete",
			listStatus:   http.StatusOK,
			expectError:  false,
			expectRemove: true,
		},
		{
			name:         "tdp unavailable returns error on both read and delete",
			listStatus:   http.StatusNotFound,
			expectError:  true,
			expectRemove: false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			clientV2 := testTfeClientV2(t, http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				switch {
				case req.URL.Path == "/api/v2/dev-portal/organizations/my-org/addon-definitions/aod-123":
					writeJSONAPI(t, w, http.StatusNotFound, map[string]any{
						"errors": []map[string]any{{"status": "404", "title": "not found"}},
					})
				case req.Method == http.MethodGet && req.URL.Path == "/api/v2/dev-portal/organizations/my-org/addon-definitions":
					if tc.listStatus == http.StatusOK {
						writeJSONAPI(t, w, http.StatusOK, map[string]any{"data": []any{}})
					} else {
						writeJSONAPI(t, w, http.StatusNotFound, map[string]any{
							"errors": []map[string]any{{"status": "404", "title": "not found"}},
						})
					}
				default:
					t.Fatalf("unexpected request: %s %s", req.Method, req.URL.Path)
				}
			}))

			r := &resourceTFETDPAddonDefinition{
				config: ConfiguredClient{ClientV2: clientV2},
			}
			s := testTDPAddonDefinitionSchema(t, r)
			initialModel := modelTFETDPAddonDefinition{
				ID:              types.StringValue("aod-123"),
				Organization:    types.StringValue("my-org"),
				Name:            types.StringValue("postgres_addon"),
				Summary:         types.StringValue("Managed Postgres"),
				Description:     types.StringNull(),
				ModuleSource:    types.StringValue("app.terraform.io/my-org/postgres/aws"),
				ModuleID:        types.StringValue("nocode-abc"),
				ReadmeTemplate:  types.StringNull(),
				VariableOptions: types.SetNull(tdpAddonDefinitionVariableOptionObjectType),
				CreatedAt:       types.StringValue("2026-12-01T10:00:00Z"),
				UpdatedAt:       types.StringValue("2026-12-01T10:05:00Z"),
			}

			// Verify Read
			readResp := resource.ReadResponse{
				State: testTDPAddonDefinitionState(t, s, initialModel),
			}
			r.Read(ctx, resource.ReadRequest{
				State: testTDPAddonDefinitionState(t, s, initialModel),
			}, &readResp)
			require.Equal(t, tc.expectError, readResp.Diagnostics.HasError())
			require.Equal(t, tc.expectRemove, readResp.State.Raw.IsNull())

			// Verify Delete
			deleteResp := resource.DeleteResponse{
				State: testTDPAddonDefinitionState(t, s, initialModel),
			}
			r.Delete(ctx, resource.DeleteRequest{
				State: testTDPAddonDefinitionState(t, s, initialModel),
			}, &deleteResp)
			require.Equal(t, tc.expectError, deleteResp.Diagnostics.HasError())
		})
	}
}
