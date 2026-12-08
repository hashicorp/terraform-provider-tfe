// Copyright IBM Corp. 2018, 2026
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/rand"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	tfe "github.com/hashicorp/go-tfe"
	tfev2 "github.com/hashicorp/go-tfe/v2"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	fwresource "github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/stretchr/testify/require"
)

// TDP must already be enabled on the organization, and the no-code module must
// have a published version, so these fixtures can't be created by the test.
// The module must be terraform-null-waypoint-vault-dweller with the no-code
// options in testAccTFETDPTemplateConfig.
var (
	envTDPOrganization   = os.Getenv("TFE_TDP_ORGANIZATION")
	envTDPNoCodeModuleID = os.Getenv("TFE_TDP_NO_CODE_MODULE_ID")
	envTDPModuleSource   = os.Getenv("TFE_TDP_MODULE_SOURCE")
)

func testAccTDPPreCheck(t *testing.T) {
	testAccPreCheck(t)
	for name, value := range map[string]string{
		"TFE_TDP_ORGANIZATION":      envTDPOrganization,
		"TFE_TDP_NO_CODE_MODULE_ID": envTDPNoCodeModuleID,
		"TFE_TDP_MODULE_SOURCE":     envTDPModuleSource,
	} {
		if value == "" {
			t.Skipf("Please set %s to run this test", name)
		}
	}
}

func testTDPTemplateSchema(t *testing.T, r *resourceTFETDPTemplate) schema.Schema {
	t.Helper()
	var resp fwresource.SchemaResponse
	r.Schema(context.Background(), fwresource.SchemaRequest{}, &resp)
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

func TestTDPTemplateCreate(t *testing.T) {
	ctx := context.Background()

	var postBody map[string]any
	clientV2 := testTfeClientV2(t, http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		require.Equal(t, http.MethodPost, req.Method)
		require.Equal(t, "/api/v2/dev-portal/organizations/default-org/templates", req.URL.Path)

		raw, err := io.ReadAll(req.Body)
		require.NoError(t, err)
		require.NoError(t, json.Unmarshal(raw, &postBody))

		writeTDPTemplateJSONAPI(t, w, http.StatusCreated, map[string]any{
			"data": map[string]any{
				"id":   "tpl-123",
				"type": "tdp-templates",
				"attributes": map[string]any{
					"name":            "web_service",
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
		Name:            types.StringValue("web_service"),
		Summary:         types.StringValue("Standard web service"),
		Description:     types.StringValue("Provisions a web service"),
		ModuleSource:    types.StringValue("app.terraform.io/default-org/web-service/aws"),
		ModuleID:        types.StringValue("nocode-abc"),
		ReadmeTemplate:  types.StringValue("# Web Service"),
		VariableOptions: varOpts,
		CreatedAt:       types.StringUnknown(),
		UpdatedAt:       types.StringUnknown(),
	}

	resp := fwresource.CreateResponse{
		State: tfsdk.State{
			Schema: s,
			Raw:    tftypes.NewValue(s.Type().TerraformType(ctx), nil),
		},
	}
	r.Create(ctx, fwresource.CreateRequest{
		Config: testTDPTemplateConfig(t, s, planModel),
		Plan:   testTDPTemplatePlan(t, s, planModel),
	}, &resp)

	require.False(t, resp.Diagnostics.HasError(), resp.Diagnostics)

	data := postBody["data"].(map[string]any)
	require.Equal(t, "tdp-templates", data["type"])
	attrs := data["attributes"].(map[string]any)
	require.Equal(t, "web_service", attrs["name"])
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
					"name":             "web_service_v2",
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
		Name:            types.StringValue("web_service"),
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
		Name:            types.StringValue("web_service_v2"),
		Summary:         types.StringValue("Standard web service"),
		Description:     types.StringValue(""),
		ModuleSource:    types.StringValue("app.terraform.io/my-org/web-service/aws"),
		ModuleID:        types.StringValue("nocode-abc"),
		ReadmeTemplate:  types.StringValue("# Existing"),
		VariableOptions: types.SetNull(tdpVariableOptionObjectType),
		CreatedAt:       types.StringValue("2026-12-01T10:00:00Z"),
		UpdatedAt:       types.StringUnknown(),
	}

	resp := fwresource.UpdateResponse{
		State: testTDPTemplateState(t, s, priorModel),
	}
	r.Update(ctx, fwresource.UpdateRequest{
		State: testTDPTemplateState(t, s, priorModel),
		Plan:  testTDPTemplatePlan(t, s, planModel),
	}, &resp)

	require.False(t, resp.Diagnostics.HasError(), resp.Diagnostics)

	attrs := patchBody["data"].(map[string]any)["attributes"].(map[string]any)

	// Changed attributes must be present (with empty string for cleared description).
	require.Equal(t, "web_service_v2", attrs["name"])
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
	require.Equal(t, "web_service_v2", got.Name.ValueString())
	require.Equal(t, types.StringValue(""), got.Description)
	require.Equal(t, "# Existing", got.ReadmeTemplate.ValueString())
	require.Equal(t, "2026-12-01T11:00:00Z", got.UpdatedAt.ValueString())
}

func TestTDPTemplateReadAndDelete404Handling(t *testing.T) {
	ctx := context.Background()

	tests := []struct {
		name         string
		listStatus   int
		orgStatus    int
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
			orgStatus:    http.StatusOK,
			expectError:  true,
			expectRemove: false,
		},
		{
			name:         "deleted organization removes state on read and succeeds on delete",
			listStatus:   http.StatusNotFound,
			orgStatus:    http.StatusNotFound,
			expectError:  false,
			expectRemove: true,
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
			client := testTDPGoTFEClient(t, http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				require.Equal(t, "/api/v2/organizations/my-org", req.URL.Path)
				if tc.orgStatus == http.StatusOK {
					writeTDPTemplateJSONAPI(t, w, http.StatusOK, map[string]any{
						"data": map[string]any{"id": "my-org", "type": "organizations", "attributes": map[string]any{"name": "my-org"}},
					})
				} else {
					writeTDPTemplateJSONAPI(t, w, http.StatusNotFound, map[string]any{
						"errors": []map[string]any{{"status": "404", "title": "not found"}},
					})
				}
			}))

			r := &resourceTFETDPTemplate{
				config: ConfiguredClient{Client: client, ClientV2: clientV2},
			}
			s := testTDPTemplateSchema(t, r)
			initialModel := modelTFETDPTemplate{
				ID:              types.StringValue("tpl-123"),
				Organization:    types.StringValue("my-org"),
				Name:            types.StringValue("web_service"),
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
			readResp := fwresource.ReadResponse{
				State: testTDPTemplateState(t, s, initialModel),
			}
			r.Read(ctx, fwresource.ReadRequest{
				State: testTDPTemplateState(t, s, initialModel),
			}, &readResp)
			require.Equal(t, tc.expectError, readResp.Diagnostics.HasError())
			require.Equal(t, tc.expectRemove, readResp.State.Raw.IsNull())

			// Verify Delete
			deleteResp := fwresource.DeleteResponse{
				State: testTDPTemplateState(t, s, initialModel),
			}
			r.Delete(ctx, fwresource.DeleteRequest{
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
		require.Equal(t, "/api/v2/dev-portal/organizations/my-org/templates/web_service-1", req.URL.EscapedPath())
		writeTDPTemplateJSONAPI(t, w, http.StatusOK, map[string]any{
			"data": map[string]any{
				"id":   "tpl-uuid-123",
				"type": "tdp-templates",
				"attributes": map[string]any{
					"name":          "web_service-1",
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
		importResp := fwresource.ImportStateResponse{
			State: tfsdk.State{
				Schema: s,
				Raw:    tftypes.NewValue(s.Type().TerraformType(ctx), nil),
			},
		}
		r.ImportState(ctx, fwresource.ImportStateRequest{ID: "my-org/web_service-1"}, &importResp)
		require.False(t, importResp.Diagnostics.HasError(), importResp.Diagnostics)

		var imported modelTFETDPTemplate
		require.False(t, importResp.State.Get(ctx, &imported).HasError())
		require.Equal(t, "my-org", imported.Organization.ValueString())
		require.Equal(t, "web_service-1", imported.Name.ValueString())
		require.True(t, imported.ID.IsNull())

		readResp := fwresource.ReadResponse{State: importResp.State}
		r.Read(ctx, fwresource.ReadRequest{State: importResp.State}, &readResp)
		require.False(t, readResp.Diagnostics.HasError(), readResp.Diagnostics)

		var refreshed modelTFETDPTemplate
		require.False(t, readResp.State.Get(ctx, &refreshed).HasError())
		require.Equal(t, "tpl-uuid-123", refreshed.ID.ValueString())
		require.Equal(t, "my-org", refreshed.Organization.ValueString())
		require.Equal(t, "web_service-1", refreshed.Name.ValueString())
	})

	invalidIDs := []string{
		"my-org",
		"my-org/",
		"my-org/a/b",
		"my-org/invalid name",
		"my-org/" + strings.Repeat("a", 65),
	}
	for _, id := range invalidIDs {
		t.Run("rejects invalid identifier "+id, func(t *testing.T) {
			importResp := fwresource.ImportStateResponse{
				State: tfsdk.State{
					Schema: s,
					Raw:    tftypes.NewValue(s.Type().TerraformType(ctx), nil),
				},
			}
			r.ImportState(ctx, fwresource.ImportStateRequest{ID: id}, &importResp)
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
			Name:            types.StringValue("web_service"),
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
		resp := fwresource.ModifyPlanResponse{Plan: plan}
		r.ModifyPlan(ctx, fwresource.ModifyPlanRequest{
			Config: testTDPTemplateConfig(t, s, m),
			Plan:   plan,
			State:  tfsdk.State{Schema: s, Raw: tftypes.NewValue(s.Type().TerraformType(ctx), nil)},
		}, &resp)

		require.False(t, resp.Diagnostics.HasError(), resp.Diagnostics)
		require.False(t, called)
	})

	t.Run("update only looks up the module when module fields change", func(t *testing.T) {
		for _, tc := range []struct {
			name         string
			modify       func(*modelTFETDPTemplate)
			expectLookup bool
		}{
			{name: "summary change", modify: func(m *modelTFETDPTemplate) { m.Summary = types.StringValue("New summary") }},
			{name: "module_id change", modify: func(m *modelTFETDPTemplate) { m.ModuleID = types.StringValue("nocode-456") }, expectLookup: true},
			{name: "module_source change", modify: func(m *modelTFETDPTemplate) {
				m.ModuleSource = types.StringValue("app.terraform.io/my-org/other/aws")
			}, expectLookup: true},
		} {
			t.Run(tc.name, func(t *testing.T) {
				called := false
				client := testTDPGoTFEClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					called = true
					w.WriteHeader(http.StatusInternalServerError)
				}))
				r := &resourceTFETDPTemplate{config: ConfiguredClient{Client: client, Hostname: "app.terraform.io", Organization: "my-org"}}
				s := testTDPTemplateSchema(t, r)

				prior := baseModel()
				prior.Organization = types.StringValue("my-org")
				m := prior
				tc.modify(&m)
				plan := testTDPTemplatePlan(t, s, m)
				resp := fwresource.ModifyPlanResponse{Plan: plan}
				r.ModifyPlan(ctx, fwresource.ModifyPlanRequest{
					Config: testTDPTemplateConfig(t, s, m),
					Plan:   plan,
					State:  testTDPTemplateState(t, s, prior),
				}, &resp)

				require.Equal(t, tc.expectLookup, called)
			})
		}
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
		resp := fwresource.ModifyPlanResponse{Plan: plan}
		r.ModifyPlan(ctx, fwresource.ModifyPlanRequest{
			Config: testTDPTemplateConfig(t, s, m),
			State:  tfsdk.State{Schema: s, Raw: tftypes.NewValue(s.Type().TerraformType(ctx), nil)},
			Plan:   plan,
		}, &resp)

		require.True(t, resp.Diagnostics.HasError())
		require.Contains(t, resp.Diagnostics[0].Detail(), "web_service")
		require.Contains(t, resp.Diagnostics[0].Detail(), "nocode-missing")
	})

	t.Run("module_source must match the no-code module's registry address", func(t *testing.T) {
		for _, tc := range []struct {
			name         string
			registryName string
			moduleSource string
			expectError  bool
		}{
			{name: "private full address", registryName: "private", moduleSource: "app.terraform.io/my-org/web/aws"},
			{name: "private registry-name address", registryName: "private", moduleSource: "private/my-org/web/aws"},
			{name: "private bare address", registryName: "private", moduleSource: "my-org/web/aws", expectError: true},
			{name: "public bare address", registryName: "public", moduleSource: "my-org/web/aws"},
			{name: "wrong module", registryName: "private", moduleSource: "app.terraform.io/my-org/other/aws", expectError: true},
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
				m.ModuleSource = types.StringValue(tc.moduleSource)
				plan := testTDPTemplatePlan(t, s, m)
				resp := fwresource.ModifyPlanResponse{Plan: plan}
				r.ModifyPlan(ctx, fwresource.ModifyPlanRequest{
					Config: testTDPTemplateConfig(t, s, m),
					State:  tfsdk.State{Schema: s, Raw: tftypes.NewValue(s.Type().TerraformType(ctx), nil)},
					Plan:   plan,
				}, &resp)

				require.Equal(t, tc.expectError, resp.Diagnostics.HasError(), resp.Diagnostics)
				if tc.expectError {
					require.Contains(t, resp.Diagnostics[0].Detail(), "app.terraform.io/my-org/web/aws")
				}
			})
		}
	})
}

func TestAccTFETDPTemplate_basic(t *testing.T) {
	skipUnlessBeta(t)

	resourceName := "tfe_tdp_template.test"
	name := fmt.Sprintf("tst-tdp-template-%d", rand.New(rand.NewSource(time.Now().UnixNano())).Int())
	renamed := name + "-renamed"
	optionals := `
  description     = "Created by an acceptance test"
  readme_template = "# Acceptance test"`
	source := envTDPModuleSource

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccTDPPreCheck(t) },
		ProtoV6ProviderFactories: testAccMuxedProviders,
		CheckDestroy:             testAccCheckTFETDPTemplateDestroy,
		Steps: []resource.TestStep{
			{
				Config:      testAccTFETDPTemplateConfig(name, source+"-mismatch", "lucy", ""),
				ExpectError: regexp.MustCompile("Module references do not match"),
			},
			{
				Config: testAccTFETDPTemplateConfig(name, source, "lucy", optionals),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet(resourceName, "id"),
					resource.TestCheckResourceAttr(resourceName, "organization", envTDPOrganization),
					resource.TestCheckResourceAttr(resourceName, "name", name),
					resource.TestCheckResourceAttr(resourceName, "summary", "Acceptance test template"),
					resource.TestCheckResourceAttr(resourceName, "description", "Created by an acceptance test"),
					resource.TestCheckResourceAttr(resourceName, "module_source", envTDPModuleSource),
					resource.TestCheckResourceAttr(resourceName, "module_id", envTDPNoCodeModuleID),
					resource.TestCheckResourceAttr(resourceName, "readme_template", "# Acceptance test"),
					resource.TestCheckResourceAttr(resourceName, "variable_options.#", "3"),
					resource.TestCheckResourceAttrSet(resourceName, "created_at"),
					resource.TestCheckResourceAttrSet(resourceName, "updated_at"),
				),
			},
			{
				ResourceName:      resourceName,
				ImportState:       true,
				ImportStateId:     envTDPOrganization + "/" + name,
				ImportStateVerify: true,
			},
			{
				Config: testAccTFETDPTemplateConfig(renamed, source, "lucy", optionals),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(resourceName, plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.TestCheckResourceAttr(resourceName, "name", renamed),
			},
			{
				Config: testAccTFETDPTemplateConfig(renamed, source, "lucy", ""),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(resourceName, plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "description", ""),
					resource.TestCheckResourceAttr(resourceName, "readme_template", ""),
				),
			},
			{
				Config: testAccTFETDPTemplateConfig(renamed, source, "courier", ""),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(resourceName, plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.TestCheckTypeSetElemNestedAttrs(resourceName, "variable_options.*", map[string]string{
					"variable_name": "vault_dweller_name",
					"options.#":     "1",
					"options.0":     "courier",
					"user_editable": "false",
				}),
			},
		},
	})
}

func testAccCheckTFETDPTemplateDestroy(s *terraform.State) error {
	for _, rs := range s.RootModule().Resources {
		if rs.Type != "tfe_tdp_template" {
			continue
		}
		_, err := testAccConfiguredClient.ClientV2.API.DevPortal().Organizations().
			ByOrganization_name(rs.Primary.Attributes["organization"]).Templates().
			ByTemplate_id(rs.Primary.ID).Get(context.Background(), nil)
		if err == nil {
			return fmt.Errorf("TDP template %s still exists", rs.Primary.ID)
		}
		if !errors.Is(err, tfev2.ErrNotFound) {
			return fmt.Errorf("failed to read TDP template %s: %w", rs.Primary.ID, err)
		}
	}
	return nil
}

func testAccTFETDPTemplateConfig(name, moduleSource, dwellerName, optionals string) string {
	return fmt.Sprintf(`
resource "tfe_tdp_template" "test" {
  organization  = %q
  name          = %q
  summary       = "Acceptance test template"
  module_source = %q
  module_id     = %q
%s

  variable_options = [
    {
      variable_name = "vault_dweller_name"
      options       = [%q]
    },
    {
      variable_name = "faction"
      options       = ["ncr", "brotherhood-of-steel", "caesars-legion", "raiders", "institute"]
      user_editable = true
    },
    {
      variable_name = "vault_dweller_shelter"
      user_editable = true
    },
  ]
}`, envTDPOrganization, name, moduleSource, envTDPNoCodeModuleID, optionals, dwellerName)
}
