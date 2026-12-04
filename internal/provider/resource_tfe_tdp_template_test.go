// Copyright IBM Corp. 2018, 2026
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	tfe "github.com/hashicorp/go-tfe"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/defaults"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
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

func testTDPGoTFEClient(t *testing.T, handler http.Handler) *tfe.Client {
	t.Helper()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v2/ping" {
			w.Header().Set("TFP-API-Version", "2.5")
			w.WriteHeader(http.StatusNoContent)
			return
		}
		handler.ServeHTTP(w, r)
	}))
	t.Cleanup(server.Close)

	client, err := tfe.NewClient(&tfe.Config{
		Address: server.URL,
		Token:   "not-a-token",
	})
	require.NoError(t, err)
	return client
}

func TestTDPTemplateSchema(t *testing.T) {
	ctx := context.Background()
	var template resource.Resource
	for _, constructor := range (&frameworkProvider{}).Resources(ctx) {
		candidate := constructor()
		var metadata resource.MetadataResponse
		candidate.Metadata(ctx, resource.MetadataRequest{ProviderTypeName: "tfe"}, &metadata)
		if metadata.TypeName == "tfe_tdp_template" {
			require.Nil(t, template, "duplicate template registration")
			template = candidate
		}
	}
	require.NotNil(t, template)
	var response resource.SchemaResponse
	template.Schema(ctx, resource.SchemaRequest{}, &response)
	require.False(t, response.Diagnostics.HasError())
	require.Empty(t, response.Schema.ValidateImplementation(ctx))
	attributes := response.Schema.Attributes
	for _, name := range []string{"name", "summary", "module_source", "module_id"} {
		require.True(t, attributes[name].IsRequired(), name)
	}
	for _, name := range []string{"description", "organization", "readme_template", "variable_options"} {
		require.True(t, attributes[name].IsOptional(), name)
	}
	for _, name := range []string{"id", "organization", "description", "readme_template", "created_at", "updated_at"} {
		require.True(t, attributes[name].IsComputed(), name)
	}
	for _, name := range []string{"description", "readme_template"} {
		var defaultStr defaults.StringResponse
		attributes[name].(schema.StringAttribute).Default.DefaultString(ctx, defaults.StringRequest{}, &defaultStr)
		require.Equal(t, types.StringValue(""), defaultStr.PlanValue, name)
	}

	varOptsAttr := attributes["variable_options"].(schema.SetNestedAttribute)
	var emptySetResult validator.SetResponse
	for _, check := range varOptsAttr.Validators {
		check.ValidateSet(ctx, validator.SetRequest{ConfigValue: types.SetValueMust(tdpVariableOptionObjectType, []attr.Value{})}, &emptySetResult)
	}
	require.True(t, emptySetResult.Diagnostics.HasError(), "empty variable_options should be rejected")

	variables := varOptsAttr.NestedObject.Attributes
	optionsAttr := variables["options"].(schema.ListAttribute)
	require.Equal(t, types.StringType, optionsAttr.ElementType)
	var emptyListResult validator.ListResponse
	for _, check := range optionsAttr.Validators {
		check.ValidateList(ctx, validator.ListRequest{ConfigValue: types.ListValueMust(types.StringType, []attr.Value{})}, &emptyListResult)
	}
	require.True(t, emptyListResult.Diagnostics.HasError(), "empty options should be rejected")

	var defaultValue defaults.BoolResponse
	variables["user_editable"].(schema.BoolAttribute).Default.DefaultBool(ctx, defaults.BoolRequest{}, &defaultValue)
	require.Equal(t, types.BoolValue(false), defaultValue.PlanValue)

	checkValue := func(attribute schema.StringAttribute, value string, valid bool) {
		t.Helper()
		var result validator.StringResponse
		for _, check := range attribute.Validators {
			check.ValidateString(ctx, validator.StringRequest{ConfigValue: types.StringValue(value)}, &result)
		}
		require.Equal(t, valid, !result.Diagnostics.HasError(), "value %q", value)
	}
	for name, limit := range map[string]int{"name": 64, "summary": 64, "description": 512, "module_source": 256} {
		value := strings.Repeat("a", limit)
		if name == "module_source" {
			value = "a/b/" + value[4:]
		}
		checkValue(attributes[name].(schema.StringAttribute), value, true)
		checkValue(attributes[name].(schema.StringAttribute), value+"a", false)
	}
	checkValue(attributes["name"].(schema.StringAttribute), "", false)
	checkValue(attributes["module_source"].(schema.StringAttribute), "namespace/name", false)
	variableName := variables["variable_name"].(schema.StringAttribute)
	checkValue(variableName, "instance_type", true)
	for _, prefix := range []string{"developer_portal_", "waypoint_"} {
		for _, suffix := range []string{"application", "add_on_definition", "add_on"} {
			checkValue(variableName, prefix+suffix, false)
		}
	}
}

func TestTDPTemplateSchemaConfigure(t *testing.T) {
	template := NewTDPTemplateResource().(*resourceTFETDPTemplate)
	var response resource.ConfigureResponse
	configure := func(data any) {
		template.Configure(context.Background(), resource.ConfigureRequest{ProviderData: data}, &response)
	}
	configure(nil)
	require.Empty(t, response.Diagnostics)
	client := ConfiguredClient{Hostname: "example.test"}
	configure(client)
	require.Empty(t, response.Diagnostics)
	require.Equal(t, client, template.config)
	configure("invalid")
	require.True(t, response.Diagnostics.HasError())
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
		Description:     types.StringValue(""),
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
	require.Equal(t, types.StringValue(""), got.Description)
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

func TestTDPTemplateImportState(t *testing.T) {
	ctx := context.Background()

	clientV2 := testTfeClientV2(t, http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		require.Equal(t, http.MethodGet, req.Method)
		require.Equal(t, "/api/v2/dev-portal/organizations/my-org/templates/Web%20Service", req.URL.EscapedPath())
		writeTDPTemplateJSONAPI(t, w, http.StatusOK, map[string]any{
			"data": map[string]any{
				"id":   "tpl-uuid-123",
				"type": "tdp-templates",
				"attributes": map[string]any{
					"name":          "Web Service",
					"summary":       "Standard web service",
					"module-source": "app.terraform.io/my-org/web/aws",
					"module-id":     "nocode-123",
					"created-at":    "2026-12-01T10:00:00Z",
					"updated-at":    "2026-12-01T10:05:00Z",
				},
			},
		})
	}))

	r := &resourceTFETDPTemplate{
		config: ConfiguredClient{ClientV2: clientV2},
	}
	s := testTDPTemplateSchema(t, r)

	t.Run("valid import identifier populates org and name and Read resolves remote ID", func(t *testing.T) {
		importResp := resource.ImportStateResponse{
			State: tfsdk.State{
				Schema: s,
				Raw:    tftypes.NewValue(s.Type().TerraformType(ctx), nil),
			},
		}
		r.ImportState(ctx, resource.ImportStateRequest{ID: "my-org/Web Service"}, &importResp)
		require.False(t, importResp.Diagnostics.HasError(), importResp.Diagnostics)

		var imported modelTFETDPTemplate
		require.False(t, importResp.State.Get(ctx, &imported).HasError())
		require.Equal(t, "my-org", imported.Organization.ValueString())
		require.Equal(t, "Web Service", imported.Name.ValueString())
		require.True(t, imported.ID.IsNull())

		readResp := resource.ReadResponse{State: importResp.State}
		r.Read(ctx, resource.ReadRequest{State: importResp.State}, &readResp)
		require.False(t, readResp.Diagnostics.HasError(), readResp.Diagnostics)

		var refreshed modelTFETDPTemplate
		require.False(t, readResp.State.Get(ctx, &refreshed).HasError())
		require.Equal(t, "tpl-uuid-123", refreshed.ID.ValueString())
		require.Equal(t, "my-org", refreshed.Organization.ValueString())
		require.Equal(t, "Web Service", refreshed.Name.ValueString())
	})

	invalidIDs := []string{
		"",
		"my-org",
		"/Web Service",
		"my-org/",
		"my-org/a/b",
		"my-org/" + strings.Repeat("a", 65),
	}
	for _, id := range invalidIDs {
		t.Run("rejects invalid identifier "+id, func(t *testing.T) {
			importResp := resource.ImportStateResponse{
				State: tfsdk.State{
					Schema: s,
					Raw:    tftypes.NewValue(s.Type().TerraformType(ctx), nil),
				},
			}
			r.ImportState(ctx, resource.ImportStateRequest{ID: id}, &importResp)
			require.True(t, importResp.Diagnostics.HasError())
			require.True(t, importResp.State.Raw.IsNull())
		})
	}
}

func TestTDPTemplateModifyPlan(t *testing.T) {
	ctx := context.Background()

	baseModel := func() modelTFETDPTemplate {
		return modelTFETDPTemplate{
			ID:              types.StringValue("tpl-123"),
			Organization:    types.StringNull(),
			Name:            types.StringValue("Web Service"),
			Summary:         types.StringValue("Standard web service"),
			Description:     types.StringValue(""),
			ModuleSource:    types.StringValue("app.terraform.io/my-org/web/aws"),
			ModuleID:        types.StringValue("nocode-123"),
			ReadmeTemplate:  types.StringValue(""),
			VariableOptions: types.SetNull(tdpVariableOptionObjectType),
			CreatedAt:       types.StringValue("2026-12-01T10:00:00Z"),
			UpdatedAt:       types.StringValue("2026-12-01T10:05:00Z"),
		}
	}

	t.Run("destroy plan returns immediately without API calls", func(t *testing.T) {
		called := false
		client := testTDPGoTFEClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			called = true
			w.WriteHeader(http.StatusInternalServerError)
		}))
		r := &resourceTFETDPTemplate{config: ConfiguredClient{Client: client, Hostname: "app.terraform.io", Organization: "my-org"}}
		s := testTDPTemplateSchema(t, r)

		nullPlan := tfsdk.Plan{Schema: s, Raw: tftypes.NewValue(s.Type().TerraformType(ctx), nil)}
		resp := resource.ModifyPlanResponse{Plan: nullPlan}
		r.ModifyPlan(ctx, resource.ModifyPlanRequest{
			Plan:  nullPlan,
			State: testTDPTemplateState(t, s, baseModel()),
		}, &resp)

		require.False(t, resp.Diagnostics.HasError())
		require.False(t, called)
	})

	t.Run("unknown module_id skips module lookup", func(t *testing.T) {
		called := false
		client := testTDPGoTFEClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			called = true
			w.WriteHeader(http.StatusInternalServerError)
		}))
		r := &resourceTFETDPTemplate{config: ConfiguredClient{Client: client, Hostname: "app.terraform.io", Organization: "my-org"}}
		s := testTDPTemplateSchema(t, r)

		m := baseModel()
		m.ModuleID = types.StringUnknown()
		plan := testTDPTemplatePlan(t, s, m)
		resp := resource.ModifyPlanResponse{Plan: plan}
		r.ModifyPlan(ctx, resource.ModifyPlanRequest{
			Config: testTDPTemplateConfig(t, s, m),
			Plan:   plan,
			State:  tfsdk.State{Schema: s, Raw: tftypes.NewValue(s.Type().TerraformType(ctx), nil)},
		}, &resp)

		require.False(t, resp.Diagnostics.HasError(), resp.Diagnostics)
		require.False(t, called)
	})

	t.Run("changed inherited provider default organization triggers replacement", func(t *testing.T) {
		client := testTDPGoTFEClient(t, http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			switch req.URL.Path {
			case "/api/v2/no-code-modules/nocode-123":
				writeTDPTemplateJSONAPI(t, w, http.StatusOK, map[string]any{
					"data": map[string]any{
						"id":   "nocode-123",
						"type": "no-code-modules",
						"relationships": map[string]any{
							"registry-module": map[string]any{
								"data": map[string]any{"id": "mod-123", "type": "registry-modules"},
							},
						},
					},
				})
			case "/api/v2/registry-modules/mod-123":
				writeTDPTemplateJSONAPI(t, w, http.StatusOK, map[string]any{
					"data": map[string]any{
						"id":   "mod-123",
						"type": "registry-modules",
						"attributes": map[string]any{
							"namespace":     "my-org",
							"name":          "web",
							"provider":      "aws",
							"registry-name": "private",
						},
					},
				})
			default:
				t.Fatalf("unexpected request: %s %s", req.Method, req.URL.Path)
			}
		}))

		r := &resourceTFETDPTemplate{
			config: ConfiguredClient{
				Client:       client,
				Hostname:     "app.terraform.io",
				Organization: "new-org",
			},
		}
		s := testTDPTemplateSchema(t, r)

		stateModel := baseModel()
		stateModel.Organization = types.StringValue("old-org")

		planModel := baseModel()
		planModel.Organization = types.StringValue("old-org")

		configModel := baseModel()
		configModel.Organization = types.StringNull()

		plan := testTDPTemplatePlan(t, s, planModel)
		resp := resource.ModifyPlanResponse{Plan: plan}
		r.ModifyPlan(ctx, resource.ModifyPlanRequest{
			Config: testTDPTemplateConfig(t, s, configModel),
			State:  testTDPTemplateState(t, s, stateModel),
			Plan:   plan,
		}, &resp)

		require.False(t, resp.Diagnostics.HasError(), resp.Diagnostics)
		require.Contains(t, resp.RequiresReplace, path.Root("organization"))

		var plannedOrg types.String
		require.False(t, resp.Plan.GetAttribute(ctx, path.Root("organization"), &plannedOrg).HasError())
		require.Equal(t, "new-org", plannedOrg.ValueString())
	})

	t.Run("missing no-code module reports error on module_id", func(t *testing.T) {
		client := testTDPGoTFEClient(t, http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			require.Equal(t, "/api/v2/no-code-modules/nocode-missing", req.URL.Path)
			writeTDPTemplateJSONAPI(t, w, http.StatusNotFound, map[string]any{
				"errors": []map[string]any{{"status": "404", "title": "not found"}},
			})
		}))

		r := &resourceTFETDPTemplate{
			config: ConfiguredClient{
				Client:       client,
				Hostname:     "app.terraform.io",
				Organization: "my-org",
			},
		}
		s := testTDPTemplateSchema(t, r)

		m := baseModel()
		m.ModuleID = types.StringValue("nocode-missing")
		plan := testTDPTemplatePlan(t, s, m)
		resp := resource.ModifyPlanResponse{Plan: plan}
		r.ModifyPlan(ctx, resource.ModifyPlanRequest{
			Config: testTDPTemplateConfig(t, s, m),
			State:  tfsdk.State{Schema: s, Raw: tftypes.NewValue(s.Type().TerraformType(ctx), nil)},
			Plan:   plan,
		}, &resp)

		require.True(t, resp.Diagnostics.HasError())
		require.Contains(t, resp.Diagnostics[0].Detail(), "Web Service")
		require.Contains(t, resp.Diagnostics[0].Detail(), "nocode-missing")
	})

	t.Run("mismatched module_source reports error on module_source", func(t *testing.T) {
		client := testTDPGoTFEClient(t, http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			switch req.URL.Path {
			case "/api/v2/no-code-modules/nocode-123":
				writeTDPTemplateJSONAPI(t, w, http.StatusOK, map[string]any{
					"data": map[string]any{
						"id":   "nocode-123",
						"type": "no-code-modules",
						"relationships": map[string]any{
							"registry-module": map[string]any{
								"data": map[string]any{"id": "mod-123", "type": "registry-modules"},
							},
						},
					},
				})
			case "/api/v2/registry-modules/mod-123":
				writeTDPTemplateJSONAPI(t, w, http.StatusOK, map[string]any{
					"data": map[string]any{
						"id":   "mod-123",
						"type": "registry-modules",
						"attributes": map[string]any{
							"namespace":     "my-org",
							"name":          "other-module",
							"provider":      "aws",
							"registry-name": "private",
						},
					},
				})
			default:
				t.Fatalf("unexpected request: %s %s", req.Method, req.URL.Path)
			}
		}))

		r := &resourceTFETDPTemplate{
			config: ConfiguredClient{
				Client:       client,
				Hostname:     "app.terraform.io",
				Organization: "my-org",
			},
		}
		s := testTDPTemplateSchema(t, r)

		m := baseModel()
		plan := testTDPTemplatePlan(t, s, m)
		resp := resource.ModifyPlanResponse{Plan: plan}
		r.ModifyPlan(ctx, resource.ModifyPlanRequest{
			Config: testTDPTemplateConfig(t, s, m),
			State:  tfsdk.State{Schema: s, Raw: tftypes.NewValue(s.Type().TerraformType(ctx), nil)},
			Plan:   plan,
		}, &resp)

		require.True(t, resp.Diagnostics.HasError())
		require.Contains(t, resp.Diagnostics[0].Detail(), "app.terraform.io/my-org/other-module/aws")
	})

	t.Run("bare module_source rejected for private module and accepted for public module", func(t *testing.T) {
		for _, tc := range []struct {
			name         string
			registryName string
			expectError  bool
		}{
			{name: "private rejects bare source", registryName: "private", expectError: true},
			{name: "public accepts bare source", registryName: "public", expectError: false},
		} {
			t.Run(tc.name, func(t *testing.T) {
				client := testTDPGoTFEClient(t, http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
					switch req.URL.Path {
					case "/api/v2/no-code-modules/nocode-123":
						writeTDPTemplateJSONAPI(t, w, http.StatusOK, map[string]any{
							"data": map[string]any{
								"id":   "nocode-123",
								"type": "no-code-modules",
								"relationships": map[string]any{
									"registry-module": map[string]any{
										"data": map[string]any{"id": "mod-123", "type": "registry-modules"},
									},
								},
							},
						})
					case "/api/v2/registry-modules/mod-123":
						writeTDPTemplateJSONAPI(t, w, http.StatusOK, map[string]any{
							"data": map[string]any{
								"id":   "mod-123",
								"type": "registry-modules",
								"attributes": map[string]any{
									"namespace":     "my-org",
									"name":          "web",
									"provider":      "aws",
									"registry-name": tc.registryName,
								},
							},
						})
					default:
						t.Fatalf("unexpected request: %s %s", req.Method, req.URL.Path)
					}
				}))

				r := &resourceTFETDPTemplate{
					config: ConfiguredClient{
						Client:       client,
						Hostname:     "app.terraform.io",
						Organization: "my-org",
					},
				}
				s := testTDPTemplateSchema(t, r)

				m := baseModel()
				m.ModuleSource = types.StringValue("my-org/web/aws")
				plan := testTDPTemplatePlan(t, s, m)
				resp := resource.ModifyPlanResponse{Plan: plan}
				r.ModifyPlan(ctx, resource.ModifyPlanRequest{
					Config: testTDPTemplateConfig(t, s, m),
					State:  tfsdk.State{Schema: s, Raw: tftypes.NewValue(s.Type().TerraformType(ctx), nil)},
					Plan:   plan,
				}, &resp)

				require.Equal(t, tc.expectError, resp.Diagnostics.HasError(), resp.Diagnostics)
			})
		}
	})
}
