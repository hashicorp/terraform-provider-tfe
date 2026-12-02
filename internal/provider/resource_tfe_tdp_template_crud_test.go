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

func testTDPTemplateSchema(t *testing.T, r *resourceTFETDPTemplate) schema.Schema {
	t.Helper()
	var resp resource.SchemaResponse
	r.Schema(context.Background(), resource.SchemaRequest{}, &resp)
	require.False(t, resp.Diagnostics.HasError())
	return resp.Schema
}

func testTDPTemplateState(t *testing.T, s schema.Schema, model modelTFETDPTemplate) tfsdk.State {
	t.Helper()
	state := tfsdk.State{
		Schema: s,
		Raw:    tftypes.NewValue(s.Type().TerraformType(context.Background()), nil),
	}
	diags := state.Set(context.Background(), model)
	require.False(t, diags.HasError(), diags)
	return state
}

func testTDPTemplatePlan(t *testing.T, s schema.Schema, model modelTFETDPTemplate) tfsdk.Plan {
	t.Helper()
	plan := tfsdk.Plan{
		Schema: s,
		Raw:    tftypes.NewValue(s.Type().TerraformType(context.Background()), nil),
	}
	diags := plan.Set(context.Background(), model)
	require.False(t, diags.HasError(), diags)
	return plan
}

func testTDPTemplateConfig(t *testing.T, s schema.Schema, model modelTFETDPTemplate) tfsdk.Config {
	t.Helper()
	return tfsdk.Config{
		Schema: s,
		Raw:    testTDPTemplatePlan(t, s, model).Raw,
	}
}

func writeTDPTemplateJSONAPI(t *testing.T, w http.ResponseWriter, status int, payload map[string]any) {
	t.Helper()
	w.Header().Set("Content-Type", "application/vnd.api+json")
	w.WriteHeader(status)
	if payload != nil {
		require.NoError(t, json.NewEncoder(w).Encode(payload))
	}
}

func TestTDPTemplateCreateAndIncompleteReRead(t *testing.T) {
	ctx := context.Background()

	var postBody map[string]any
	getCount := 0
	clientV2 := testTfeClientV2(t, http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		switch {
		case req.Method == http.MethodPost && req.URL.Path == "/api/v2/dev-portal/organizations/default-org/templates":
			raw, err := io.ReadAll(req.Body)
			require.NoError(t, err)
			require.NoError(t, json.Unmarshal(raw, &postBody))
			// Return an incomplete response (missing attributes) to verify re-read.
			writeTDPTemplateJSONAPI(t, w, http.StatusCreated, map[string]any{
				"data": map[string]any{
					"id":   "tpl-123",
					"type": "tdp-templates",
				},
			})
		case req.Method == http.MethodGet && req.URL.Path == "/api/v2/dev-portal/organizations/default-org/templates/tpl-123":
			getCount++
			writeTDPTemplateJSONAPI(t, w, http.StatusOK, map[string]any{
				"data": map[string]any{
					"id":   "tpl-123",
					"type": "tdp-templates",
					"attributes": map[string]any{
						"name":            "Web Service",
						"summary":         "Standard web service",
						"description":     "Provisions a web service",
						"module-source":   "app.terraform.io/default-org/web-service/aws",
						"module-id":       "nocode-abc",
						"readme-template": "# Web Service",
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

	r := &resourceTFETDPTemplate{
		config: ConfiguredClient{
			ClientV2:     clientV2,
			Organization: "default-org",
		},
	}
	s := testTDPTemplateSchema(t, r)

	varOpts, diags := types.SetValueFrom(ctx, tdpVariableOptionObjectType, []modelTDPVariableOption{
		{
			VariableName: types.StringValue("size"),
			Options:      types.ListValueMust(types.StringType, []attr.Value{types.StringValue("small"), types.StringValue("large")}),
			UserEditable: types.BoolValue(true),
		},
	})
	require.False(t, diags.HasError())

	planModel := modelTFETDPTemplate{
		ID:              types.StringUnknown(),
		Organization:    types.StringNull(),
		Name:            types.StringValue("Web Service"),
		Summary:         types.StringValue("Standard web service"),
		Description:     types.StringValue("Provisions a web service"),
		ModuleSource:    types.StringValue("app.terraform.io/default-org/web-service/aws"),
		ModuleID:        types.StringValue("nocode-abc"),
		ReadmeTemplate:  types.StringValue("# Web Service"),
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
		Config: testTDPTemplateConfig(t, s, planModel),
		Plan:   testTDPTemplatePlan(t, s, planModel),
	}, &resp)

	require.False(t, resp.Diagnostics.HasError(), resp.Diagnostics)
	require.Equal(t, 1, getCount, "expected follow-up GET when POST response is incomplete")

	data := postBody["data"].(map[string]any)
	require.Equal(t, "tdp-templates", data["type"])
	attrs := data["attributes"].(map[string]any)
	require.Equal(t, "Web Service", attrs["name"])
	require.Equal(t, "Standard web service", attrs["summary"])
	require.Equal(t, "nocode-abc", attrs["module-id"])

	var got modelTFETDPTemplate
	require.False(t, resp.State.Get(ctx, &got).HasError())
	require.Equal(t, "tpl-123", got.ID.ValueString())
	require.Equal(t, "default-org", got.Organization.ValueString())
	require.Equal(t, "2026-12-01T10:00:00Z", got.CreatedAt.ValueString())
	require.Equal(t, "2026-12-01T10:05:00Z", got.UpdatedAt.ValueString())
	require.Equal(t, "nocode-abc", got.ModuleID.ValueString())
}

func TestTDPTemplateUpdateSendsOnlyChangedFieldsAndOmitsModuleSource(t *testing.T) {
	ctx := context.Background()

	var patchBody map[string]any
	clientV2 := testTfeClientV2(t, http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		require.Equal(t, http.MethodPatch, req.Method)
		require.Equal(t, "/api/v2/dev-portal/organizations/my-org/templates/tpl-123", req.URL.Path)

		raw, err := io.ReadAll(req.Body)
		require.NoError(t, err)
		require.NoError(t, json.Unmarshal(raw, &patchBody))

		writeTDPTemplateJSONAPI(t, w, http.StatusOK, map[string]any{
			"data": map[string]any{
				"id":   "tpl-123",
				"type": "tdp-templates",
				"attributes": map[string]any{
					"name":             "Web Service v2",
					"summary":          "Standard web service",
					"description":      "",
					"module-source":    "app.terraform.io/my-org/web-service/aws",
					"module-id":        "nocode-abc",
					"readme-template":  "# Existing",
					"variable-options": []any{},
					"created-at":       "2026-12-01T10:00:00Z",
					"updated-at":       "2026-12-01T11:00:00Z",
				},
			},
		})
	}))

	r := &resourceTFETDPTemplate{
		config: ConfiguredClient{ClientV2: clientV2},
	}
	s := testTDPTemplateSchema(t, r)

	priorModel := modelTFETDPTemplate{
		ID:              types.StringValue("tpl-123"),
		Organization:    types.StringValue("my-org"),
		Name:            types.StringValue("Web Service"),
		Summary:         types.StringValue("Standard web service"),
		Description:     types.StringValue("Old description"),
		ModuleSource:    types.StringValue("app.terraform.io/my-org/web-service/aws"),
		ModuleID:        types.StringValue("nocode-abc"),
		ReadmeTemplate:  types.StringValue("# Existing"),
		VariableOptions: types.SetNull(tdpVariableOptionObjectType),
		CreatedAt:       types.StringValue("2026-12-01T10:00:00Z"),
		UpdatedAt:       types.StringValue("2026-12-01T10:05:00Z"),
	}
	// Only change name and clear description; summary, readme_template, and variable_options are unchanged.
	planModel := modelTFETDPTemplate{
		ID:              types.StringValue("tpl-123"),
		Organization:    types.StringValue("my-org"),
		Name:            types.StringValue("Web Service v2"),
		Summary:         types.StringValue("Standard web service"),
		Description:     types.StringNull(),
		ModuleSource:    types.StringValue("app.terraform.io/my-org/web-service/aws"),
		ModuleID:        types.StringValue("nocode-abc"),
		ReadmeTemplate:  types.StringValue("# Existing"),
		VariableOptions: types.SetNull(tdpVariableOptionObjectType),
		CreatedAt:       types.StringValue("2026-12-01T10:00:00Z"),
		UpdatedAt:       types.StringUnknown(),
	}

	resp := resource.UpdateResponse{
		State: testTDPTemplateState(t, s, priorModel),
	}
	r.Update(ctx, resource.UpdateRequest{
		State: testTDPTemplateState(t, s, priorModel),
		Plan:  testTDPTemplatePlan(t, s, planModel),
	}, &resp)

	require.False(t, resp.Diagnostics.HasError(), resp.Diagnostics)

	attrs := patchBody["data"].(map[string]any)["attributes"].(map[string]any)

	// Changed attributes must be present (with empty string for cleared description).
	require.Equal(t, "Web Service v2", attrs["name"])
	desc, hasDesc := attrs["description"]
	require.True(t, hasDesc, "cleared description should be sent as empty string")
	require.Equal(t, "", desc)

	// Unchanged attributes and module fields must NOT be sent.
	_, hasSummary := attrs["summary"]
	require.False(t, hasSummary, "unchanged summary should be omitted")
	_, hasReadme := attrs["readme-template"]
	require.False(t, hasReadme, "unchanged readme-template should be omitted")
	_, hasVarOpts := attrs["variable-options"]
	require.False(t, hasVarOpts, "unchanged variable-options should be omitted")
	_, hasModuleSource := attrs["module-source"]
	require.False(t, hasModuleSource, "module-source must never be sent in template PATCH")
	_, hasModuleID := attrs["module-id"]
	require.False(t, hasModuleID, "module-id should not be sent in template PATCH")

	var got modelTFETDPTemplate
	require.False(t, resp.State.Get(ctx, &got).HasError())
	require.Equal(t, "Web Service v2", got.Name.ValueString())
	require.True(t, got.Description.IsNull())
	require.Equal(t, "# Existing", got.ReadmeTemplate.ValueString())
	require.Equal(t, "2026-12-01T11:00:00Z", got.UpdatedAt.ValueString())
}

func TestTDPTemplateReadAndDelete404Handling(t *testing.T) {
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
				case req.URL.Path == "/api/v2/dev-portal/organizations/my-org/templates/tpl-123":
					writeTDPTemplateJSONAPI(t, w, http.StatusNotFound, map[string]any{
						"errors": []map[string]any{{"status": "404", "title": "not found"}},
					})
				case req.Method == http.MethodGet && req.URL.Path == "/api/v2/dev-portal/organizations/my-org/templates":
					if tc.listStatus == http.StatusOK {
						writeTDPTemplateJSONAPI(t, w, http.StatusOK, map[string]any{"data": []any{}})
					} else {
						writeTDPTemplateJSONAPI(t, w, http.StatusNotFound, map[string]any{
							"errors": []map[string]any{{"status": "404", "title": "not found"}},
						})
					}
				default:
					t.Fatalf("unexpected request: %s %s", req.Method, req.URL.Path)
				}
			}))

			r := &resourceTFETDPTemplate{
				config: ConfiguredClient{ClientV2: clientV2},
			}
			s := testTDPTemplateSchema(t, r)
			initialModel := modelTFETDPTemplate{
				ID:              types.StringValue("tpl-123"),
				Organization:    types.StringValue("my-org"),
				Name:            types.StringValue("Web Service"),
				Summary:         types.StringValue("Standard web service"),
				Description:     types.StringNull(),
				ModuleSource:    types.StringValue("app.terraform.io/my-org/web-service/aws"),
				ModuleID:        types.StringValue("nocode-abc"),
				ReadmeTemplate:  types.StringNull(),
				VariableOptions: types.SetNull(tdpVariableOptionObjectType),
				CreatedAt:       types.StringValue("2026-12-01T10:00:00Z"),
				UpdatedAt:       types.StringValue("2026-12-01T10:05:00Z"),
			}

			// Verify Read
			readResp := resource.ReadResponse{
				State: testTDPTemplateState(t, s, initialModel),
			}
			r.Read(ctx, resource.ReadRequest{
				State: testTDPTemplateState(t, s, initialModel),
			}, &readResp)
			require.Equal(t, tc.expectError, readResp.Diagnostics.HasError())
			require.Equal(t, tc.expectRemove, readResp.State.Raw.IsNull())

			// Verify Delete
			deleteResp := resource.DeleteResponse{
				State: testTDPTemplateState(t, s, initialModel),
			}
			r.Delete(ctx, resource.DeleteRequest{
				State: testTDPTemplateState(t, s, initialModel),
			}, &deleteResp)
			require.Equal(t, tc.expectError, deleteResp.Diagnostics.HasError())
		})
	}
}
