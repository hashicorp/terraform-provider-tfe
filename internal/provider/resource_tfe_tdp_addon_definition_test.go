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

func writeTDPAddonDefinitionJSONAPI(t *testing.T, w http.ResponseWriter, status int, payload map[string]any) {
	t.Helper()
	w.Header().Set("Content-Type", "application/vnd.api+json")
	w.WriteHeader(status)
	if payload != nil {
		require.NoError(t, json.NewEncoder(w).Encode(payload))
	}
}

func testTDPAddonDefinitionGoTFEClient(t *testing.T, handler http.Handler) *tfe.Client {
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

func TestTDPAddonDefinitionSchema(t *testing.T) {
	ctx := context.Background()
	var addonDef resource.Resource
	for _, constructor := range (&frameworkProvider{}).Resources(ctx) {
		candidate := constructor()
		var metadata resource.MetadataResponse
		candidate.Metadata(ctx, resource.MetadataRequest{ProviderTypeName: "tfe"}, &metadata)
		if metadata.TypeName == "tfe_tdp_addon_definition" {
			require.Nil(t, addonDef, "duplicate add-on definition registration")
			addonDef = candidate
		}
	}
	require.NotNil(t, addonDef)

	var response resource.SchemaResponse
	addonDef.Schema(ctx, resource.SchemaRequest{}, &response)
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
		check.ValidateSet(ctx, validator.SetRequest{ConfigValue: types.SetValueMust(tdpAddonDefinitionVariableOptionObjectType, []attr.Value{})}, &emptySetResult)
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

	for name, limit := range map[string]int{"name": 50, "summary": 64, "description": 512, "module_source": 256} {
		value := strings.Repeat("a", limit)
		checkValue(attributes[name].(schema.StringAttribute), value, true)
		checkValue(attributes[name].(schema.StringAttribute), value+"a", false)
	}
	checkValue(attributes["name"].(schema.StringAttribute), "", false)
	checkValue(attributes["name"].(schema.StringAttribute), "valid_name-1", true)
	checkValue(attributes["name"].(schema.StringAttribute), "invalid name", false)

	variableName := variables["variable_name"].(schema.StringAttribute)
	checkValue(variableName, "instance_type", true)
	for _, prefix := range []string{"developer_portal_", "waypoint_"} {
		for _, suffix := range []string{"application", "add_on_definition", "add_on"} {
			checkValue(variableName, prefix+suffix, false)
		}
	}
}

func TestTDPAddonDefinitionSchemaConfigure(t *testing.T) {
	addonDef := NewTDPAddonDefinitionResource().(*resourceTFETDPAddonDefinition)
	var response resource.ConfigureResponse
	configure := func(data any) {
		addonDef.Configure(context.Background(), resource.ConfigureRequest{ProviderData: data}, &response)
	}
	configure(nil)
	require.Empty(t, response.Diagnostics)

	client := ConfiguredClient{Hostname: "example.test"}
	configure(client)
	require.Empty(t, response.Diagnostics)
	require.Equal(t, client, addonDef.config)

	configure("invalid")
	require.True(t, response.Diagnostics.HasError())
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
			writeTDPAddonDefinitionJSONAPI(t, w, http.StatusCreated, map[string]any{
				"data": map[string]any{
					"id":   "aod-123",
					"type": "tdp-addon-definitions",
				},
			})
		case req.Method == http.MethodGet && req.URL.Path == "/api/v2/dev-portal/organizations/default-org/addon-definitions/aod-123":
			getCount++
			writeTDPAddonDefinitionJSONAPI(t, w, http.StatusOK, map[string]any{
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

		writeTDPAddonDefinitionJSONAPI(t, w, http.StatusOK, map[string]any{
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
		Description:     types.StringValue(""),
		ModuleSource:    types.StringValue("app.terraform.io/my-org/postgres/aws"),
		ModuleID:        types.StringValue("nocode-abc"),
		ReadmeTemplate:  types.StringValue(""),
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
	require.Equal(t, "", got.Description.ValueString())
	require.Equal(t, "", got.ReadmeTemplate.ValueString())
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
					writeTDPAddonDefinitionJSONAPI(t, w, http.StatusNotFound, map[string]any{
						"errors": []map[string]any{{"status": "404", "title": "not found"}},
					})
				case req.Method == http.MethodGet && req.URL.Path == "/api/v2/dev-portal/organizations/my-org/addon-definitions":
					if tc.listStatus == http.StatusOK {
						writeTDPAddonDefinitionJSONAPI(t, w, http.StatusOK, map[string]any{"data": []any{}})
					} else {
						writeTDPAddonDefinitionJSONAPI(t, w, http.StatusNotFound, map[string]any{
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

func TestTDPAddonDefinitionImportState(t *testing.T) {
	ctx := context.Background()

	clientV2 := testTfeClientV2(t, http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		require.Equal(t, http.MethodGet, req.Method)
		require.Equal(t, "/api/v2/dev-portal/organizations/my-org/addon-definitions/postgres_addon-1", req.URL.EscapedPath())
		writeTDPAddonDefinitionJSONAPI(t, w, http.StatusOK, map[string]any{
			"data": map[string]any{
				"id":   "aod-uuid-123",
				"type": "tdp-addon-definitions",
				"attributes": map[string]any{
					"name":          "postgres_addon-1",
					"summary":       "Managed Postgres",
					"module-source": "app.terraform.io/my-org/postgres/aws",
					"module-id":     "nocode-123",
					"created-at":    "2026-12-01T10:00:00Z",
					"updated-at":    "2026-12-01T10:05:00Z",
				},
			},
		})
	}))

	r := &resourceTFETDPAddonDefinition{
		config: ConfiguredClient{ClientV2: clientV2},
	}
	s := testTDPAddonDefinitionSchema(t, r)

	t.Run("valid import identifier populates org and name and Read resolves remote ID", func(t *testing.T) {
		importResp := resource.ImportStateResponse{
			State: tfsdk.State{
				Schema: s,
				Raw:    tftypes.NewValue(s.Type().TerraformType(ctx), nil),
			},
		}
		r.ImportState(ctx, resource.ImportStateRequest{ID: "my-org/postgres_addon-1"}, &importResp)
		require.False(t, importResp.Diagnostics.HasError(), importResp.Diagnostics)

		var imported modelTFETDPAddonDefinition
		require.False(t, importResp.State.Get(ctx, &imported).HasError())
		require.Equal(t, "my-org", imported.Organization.ValueString())
		require.Equal(t, "postgres_addon-1", imported.Name.ValueString())
		require.True(t, imported.ID.IsNull())

		readResp := resource.ReadResponse{State: importResp.State}
		r.Read(ctx, resource.ReadRequest{State: importResp.State}, &readResp)
		require.False(t, readResp.Diagnostics.HasError(), readResp.Diagnostics)

		var refreshed modelTFETDPAddonDefinition
		require.False(t, readResp.State.Get(ctx, &refreshed).HasError())
		require.Equal(t, "aod-uuid-123", refreshed.ID.ValueString())
		require.Equal(t, "my-org", refreshed.Organization.ValueString())
		require.Equal(t, "postgres_addon-1", refreshed.Name.ValueString())
	})

	invalidIDs := []string{
		"",
		"my-org",
		"/postgres_addon",
		"my-org/",
		"my-org/a/b",
		"my-org/invalid name",
		"my-org/" + strings.Repeat("a", 51),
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

func TestTDPAddonDefinitionModifyPlan(t *testing.T) {
	ctx := context.Background()

	baseModel := func() modelTFETDPAddonDefinition {
		return modelTFETDPAddonDefinition{
			ID:              types.StringValue("aod-123"),
			Organization:    types.StringNull(),
			Name:            types.StringValue("postgres_addon"),
			Summary:         types.StringValue("Managed Postgres"),
			Description:     types.StringNull(),
			ModuleSource:    types.StringValue("app.terraform.io/my-org/postgres/aws"),
			ModuleID:        types.StringValue("nocode-123"),
			ReadmeTemplate:  types.StringNull(),
			VariableOptions: types.SetNull(tdpAddonDefinitionVariableOptionObjectType),
			CreatedAt:       types.StringValue("2026-12-01T10:00:00Z"),
			UpdatedAt:       types.StringValue("2026-12-01T10:05:00Z"),
		}
	}

	t.Run("destroy plan returns immediately without API calls", func(t *testing.T) {
		called := false
		client := testTDPAddonDefinitionGoTFEClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			called = true
			w.WriteHeader(http.StatusInternalServerError)
		}))
		r := &resourceTFETDPAddonDefinition{config: ConfiguredClient{Client: client, Hostname: "app.terraform.io", Organization: "my-org"}}
		s := testTDPAddonDefinitionSchema(t, r)

		nullPlan := tfsdk.Plan{Schema: s, Raw: tftypes.NewValue(s.Type().TerraformType(ctx), nil)}
		resp := resource.ModifyPlanResponse{Plan: nullPlan}
		r.ModifyPlan(ctx, resource.ModifyPlanRequest{
			Plan:  nullPlan,
			State: testTDPAddonDefinitionState(t, s, baseModel()),
		}, &resp)

		require.False(t, resp.Diagnostics.HasError())
		require.False(t, called)
	})

	t.Run("unknown module_id skips module lookup", func(t *testing.T) {
		called := false
		client := testTDPAddonDefinitionGoTFEClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			called = true
			w.WriteHeader(http.StatusInternalServerError)
		}))
		r := &resourceTFETDPAddonDefinition{config: ConfiguredClient{Client: client, Hostname: "app.terraform.io", Organization: "my-org"}}
		s := testTDPAddonDefinitionSchema(t, r)

		m := baseModel()
		m.ModuleID = types.StringUnknown()
		plan := testTDPAddonDefinitionPlan(t, s, m)
		resp := resource.ModifyPlanResponse{Plan: plan}
		r.ModifyPlan(ctx, resource.ModifyPlanRequest{
			Config: testTDPAddonDefinitionConfig(t, s, m),
			Plan:   plan,
			State:  tfsdk.State{Schema: s, Raw: tftypes.NewValue(s.Type().TerraformType(ctx), nil)},
		}, &resp)

		require.False(t, resp.Diagnostics.HasError(), resp.Diagnostics)
		require.False(t, called)
	})

	t.Run("changed inherited provider default organization triggers replacement", func(t *testing.T) {
		client := testTDPAddonDefinitionGoTFEClient(t, http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			switch req.URL.Path {
			case "/api/v2/no-code-modules/nocode-123":
				writeTDPAddonDefinitionJSONAPI(t, w, http.StatusOK, map[string]any{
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
				writeTDPAddonDefinitionJSONAPI(t, w, http.StatusOK, map[string]any{
					"data": map[string]any{
						"id":   "mod-123",
						"type": "registry-modules",
						"attributes": map[string]any{
							"namespace":     "my-org",
							"name":          "postgres",
							"provider":      "aws",
							"registry-name": "private",
						},
					},
				})
			default:
				t.Fatalf("unexpected request: %s %s", req.Method, req.URL.Path)
			}
		}))

		r := &resourceTFETDPAddonDefinition{
			config: ConfiguredClient{
				Client:       client,
				Hostname:     "app.terraform.io",
				Organization: "new-org",
			},
		}
		s := testTDPAddonDefinitionSchema(t, r)

		stateModel := baseModel()
		stateModel.Organization = types.StringValue("old-org")

		planModel := baseModel()
		planModel.Organization = types.StringValue("old-org")

		configModel := baseModel()
		configModel.Organization = types.StringNull()

		plan := testTDPAddonDefinitionPlan(t, s, planModel)
		resp := resource.ModifyPlanResponse{Plan: plan}
		r.ModifyPlan(ctx, resource.ModifyPlanRequest{
			Config: testTDPAddonDefinitionConfig(t, s, configModel),
			State:  testTDPAddonDefinitionState(t, s, stateModel),
			Plan:   plan,
		}, &resp)

		require.False(t, resp.Diagnostics.HasError(), resp.Diagnostics)
		require.Contains(t, resp.RequiresReplace, path.Root("organization"))

		var plannedOrg types.String
		require.False(t, resp.Plan.GetAttribute(ctx, path.Root("organization"), &plannedOrg).HasError())
		require.Equal(t, "new-org", plannedOrg.ValueString())
	})

	t.Run("missing no-code module reports error on module_id", func(t *testing.T) {
		client := testTDPAddonDefinitionGoTFEClient(t, http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			require.Equal(t, "/api/v2/no-code-modules/nocode-missing", req.URL.Path)
			writeTDPAddonDefinitionJSONAPI(t, w, http.StatusNotFound, map[string]any{
				"errors": []map[string]any{{"status": "404", "title": "not found"}},
			})
		}))

		r := &resourceTFETDPAddonDefinition{
			config: ConfiguredClient{
				Client:       client,
				Hostname:     "app.terraform.io",
				Organization: "my-org",
			},
		}
		s := testTDPAddonDefinitionSchema(t, r)

		m := baseModel()
		m.ModuleID = types.StringValue("nocode-missing")
		plan := testTDPAddonDefinitionPlan(t, s, m)
		resp := resource.ModifyPlanResponse{Plan: plan}
		r.ModifyPlan(ctx, resource.ModifyPlanRequest{
			Config: testTDPAddonDefinitionConfig(t, s, m),
			State:  tfsdk.State{Schema: s, Raw: tftypes.NewValue(s.Type().TerraformType(ctx), nil)},
			Plan:   plan,
		}, &resp)

		require.True(t, resp.Diagnostics.HasError())
		require.Contains(t, resp.Diagnostics[0].Detail(), "postgres_addon")
		require.Contains(t, resp.Diagnostics[0].Detail(), "nocode-missing")
	})

	t.Run("mismatched module_source reports error on module_source", func(t *testing.T) {
		client := testTDPAddonDefinitionGoTFEClient(t, http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			switch req.URL.Path {
			case "/api/v2/no-code-modules/nocode-123":
				writeTDPAddonDefinitionJSONAPI(t, w, http.StatusOK, map[string]any{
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
				writeTDPAddonDefinitionJSONAPI(t, w, http.StatusOK, map[string]any{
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

		r := &resourceTFETDPAddonDefinition{
			config: ConfiguredClient{
				Client:       client,
				Hostname:     "app.terraform.io",
				Organization: "my-org",
			},
		}
		s := testTDPAddonDefinitionSchema(t, r)

		m := baseModel()
		plan := testTDPAddonDefinitionPlan(t, s, m)
		resp := resource.ModifyPlanResponse{Plan: plan}
		r.ModifyPlan(ctx, resource.ModifyPlanRequest{
			Config: testTDPAddonDefinitionConfig(t, s, m),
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
				client := testTDPAddonDefinitionGoTFEClient(t, http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
					switch req.URL.Path {
					case "/api/v2/no-code-modules/nocode-123":
						writeTDPAddonDefinitionJSONAPI(t, w, http.StatusOK, map[string]any{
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
						writeTDPAddonDefinitionJSONAPI(t, w, http.StatusOK, map[string]any{
							"data": map[string]any{
								"id":   "mod-123",
								"type": "registry-modules",
								"attributes": map[string]any{
									"namespace":     "my-org",
									"name":          "postgres",
									"provider":      "aws",
									"registry-name": tc.registryName,
								},
							},
						})
					default:
						t.Fatalf("unexpected request: %s %s", req.Method, req.URL.Path)
					}
				}))

				r := &resourceTFETDPAddonDefinition{
					config: ConfiguredClient{
						Client:       client,
						Hostname:     "app.terraform.io",
						Organization: "my-org",
					},
				}
				s := testTDPAddonDefinitionSchema(t, r)

				m := baseModel()
				m.ModuleSource = types.StringValue("my-org/postgres/aws")
				plan := testTDPAddonDefinitionPlan(t, s, m)
				resp := resource.ModifyPlanResponse{Plan: plan}
				r.ModifyPlan(ctx, resource.ModifyPlanRequest{
					Config: testTDPAddonDefinitionConfig(t, s, m),
					State:  tfsdk.State{Schema: s, Raw: tftypes.NewValue(s.Type().TerraformType(ctx), nil)},
					Plan:   plan,
				}, &resp)

				require.Equal(t, tc.expectError, resp.Diagnostics.HasError(), resp.Diagnostics)
			})
		}
	})
}
