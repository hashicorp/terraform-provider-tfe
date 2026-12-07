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
	"github.com/hashicorp/terraform-plugin-framework/path"
	fwresource "github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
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
var (
	envTDPAddonDefinitionOrganization   = os.Getenv("TFE_TDP_ORGANIZATION")
	envTDPAddonDefinitionNoCodeModuleID = os.Getenv("TFE_TDP_NO_CODE_MODULE_ID")
	envTDPAddonDefinitionModuleSource   = os.Getenv("TFE_TDP_MODULE_SOURCE")
	envTDPAddonDefinitionModuleVariable = os.Getenv("TFE_TDP_MODULE_VARIABLE")
)

func testAccTDPAddonDefinitionPreCheck(t *testing.T) {
	testAccPreCheck(t)
	for name, value := range map[string]string{
		"TFE_TDP_ORGANIZATION":      envTDPAddonDefinitionOrganization,
		"TFE_TDP_NO_CODE_MODULE_ID": envTDPAddonDefinitionNoCodeModuleID,
		"TFE_TDP_MODULE_SOURCE":     envTDPAddonDefinitionModuleSource,
		"TFE_TDP_MODULE_VARIABLE":   envTDPAddonDefinitionModuleVariable,
	} {
		if value == "" {
			t.Skipf("Please set %s to run this test", name)
		}
	}
}

func testTDPAddonDefinitionSchema(t *testing.T, r *resourceTFETDPAddonDefinition) schema.Schema {
	t.Helper()
	var resp fwresource.SchemaResponse
	r.Schema(context.Background(), fwresource.SchemaRequest{}, &resp)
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

func TestTDPAddonDefinitionCreate(t *testing.T) {
	ctx := context.Background()

	var postBody map[string]any
	clientV2 := testTfeClientV2(t, http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		require.Equal(t, http.MethodPost, req.Method)
		require.Equal(t, "/api/v2/dev-portal/organizations/default-org/addon-definitions", req.URL.Path)

		raw, err := io.ReadAll(req.Body)
		require.NoError(t, err)
		require.NoError(t, json.Unmarshal(raw, &postBody))

		writeTDPAddonDefinitionJSONAPI(t, w, http.StatusCreated, map[string]any{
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

	resp := fwresource.CreateResponse{
		State: tfsdk.State{
			Schema: s,
			Raw:    tftypes.NewValue(s.Type().TerraformType(ctx), nil),
		},
	}
	r.Create(ctx, fwresource.CreateRequest{
		Config: testTDPAddonDefinitionConfig(t, s, planModel),
		Plan:   testTDPAddonDefinitionPlan(t, s, planModel),
	}, &resp)

	require.False(t, resp.Diagnostics.HasError(), resp.Diagnostics)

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

	resp := fwresource.UpdateResponse{
		State: testTDPAddonDefinitionState(t, s, priorModel),
	}
	r.Update(ctx, fwresource.UpdateRequest{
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
			readResp := fwresource.ReadResponse{
				State: testTDPAddonDefinitionState(t, s, initialModel),
			}
			r.Read(ctx, fwresource.ReadRequest{
				State: testTDPAddonDefinitionState(t, s, initialModel),
			}, &readResp)
			require.Equal(t, tc.expectError, readResp.Diagnostics.HasError())
			require.Equal(t, tc.expectRemove, readResp.State.Raw.IsNull())

			// Verify Delete
			deleteResp := fwresource.DeleteResponse{
				State: testTDPAddonDefinitionState(t, s, initialModel),
			}
			r.Delete(ctx, fwresource.DeleteRequest{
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
		importResp := fwresource.ImportStateResponse{
			State: tfsdk.State{
				Schema: s,
				Raw:    tftypes.NewValue(s.Type().TerraformType(ctx), nil),
			},
		}
		r.ImportState(ctx, fwresource.ImportStateRequest{ID: "my-org/postgres_addon-1"}, &importResp)
		require.False(t, importResp.Diagnostics.HasError(), importResp.Diagnostics)

		var imported modelTFETDPAddonDefinition
		require.False(t, importResp.State.Get(ctx, &imported).HasError())
		require.Equal(t, "my-org", imported.Organization.ValueString())
		require.Equal(t, "postgres_addon-1", imported.Name.ValueString())
		require.True(t, imported.ID.IsNull())

		readResp := fwresource.ReadResponse{State: importResp.State}
		r.Read(ctx, fwresource.ReadRequest{State: importResp.State}, &readResp)
		require.False(t, readResp.Diagnostics.HasError(), readResp.Diagnostics)

		var refreshed modelTFETDPAddonDefinition
		require.False(t, readResp.State.Get(ctx, &refreshed).HasError())
		require.Equal(t, "aod-uuid-123", refreshed.ID.ValueString())
		require.Equal(t, "my-org", refreshed.Organization.ValueString())
		require.Equal(t, "postgres_addon-1", refreshed.Name.ValueString())
	})

	invalidIDs := []string{
		"my-org",
		"my-org/",
		"my-org/a/b",
		"my-org/invalid name",
		"my-org/" + strings.Repeat("a", 51),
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
		resp := fwresource.ModifyPlanResponse{Plan: plan}
		r.ModifyPlan(ctx, fwresource.ModifyPlanRequest{
			Config: testTDPAddonDefinitionConfig(t, s, m),
			Plan:   plan,
			State:  tfsdk.State{Schema: s, Raw: tftypes.NewValue(s.Type().TerraformType(ctx), nil)},
		}, &resp)

		require.False(t, resp.Diagnostics.HasError(), resp.Diagnostics)
		require.False(t, called)
	})

	t.Run("update only looks up the module when module fields change", func(t *testing.T) {
		for _, tc := range []struct {
			name         string
			modify       func(*modelTFETDPAddonDefinition)
			expectLookup bool
		}{
			{name: "summary change", modify: func(m *modelTFETDPAddonDefinition) { m.Summary = types.StringValue("New summary") }},
			{name: "module_id change", modify: func(m *modelTFETDPAddonDefinition) { m.ModuleID = types.StringValue("nocode-456") }, expectLookup: true},
			{name: "module_source change", modify: func(m *modelTFETDPAddonDefinition) {
				m.ModuleSource = types.StringValue("app.terraform.io/my-org/other/aws")
			}, expectLookup: true},
		} {
			t.Run(tc.name, func(t *testing.T) {
				called := false
				client := testTDPAddonDefinitionGoTFEClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					called = true
					w.WriteHeader(http.StatusInternalServerError)
				}))
				r := &resourceTFETDPAddonDefinition{config: ConfiguredClient{Client: client, Hostname: "app.terraform.io", Organization: "my-org"}}
				s := testTDPAddonDefinitionSchema(t, r)

				prior := baseModel()
				prior.Organization = types.StringValue("my-org")
				m := prior
				tc.modify(&m)
				plan := testTDPAddonDefinitionPlan(t, s, m)
				resp := fwresource.ModifyPlanResponse{Plan: plan}
				r.ModifyPlan(ctx, fwresource.ModifyPlanRequest{
					Config: testTDPAddonDefinitionConfig(t, s, m),
					Plan:   plan,
					State:  testTDPAddonDefinitionState(t, s, prior),
				}, &resp)

				require.Equal(t, tc.expectLookup, called)
			})
		}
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
		resp := fwresource.ModifyPlanResponse{Plan: plan}
		r.ModifyPlan(ctx, fwresource.ModifyPlanRequest{
			Config: testTDPAddonDefinitionConfig(t, s, m),
			State:  tfsdk.State{Schema: s, Raw: tftypes.NewValue(s.Type().TerraformType(ctx), nil)},
			Plan:   plan,
		}, &resp)

		require.True(t, resp.Diagnostics.HasError())
		require.Contains(t, resp.Diagnostics[0].Detail(), "postgres_addon")
		require.Contains(t, resp.Diagnostics[0].Detail(), "nocode-missing")
	})

	t.Run("module_source must match the no-code module's registry address", func(t *testing.T) {
		for _, tc := range []struct {
			name         string
			registryName string
			moduleSource string
			expectError  bool
		}{
			{name: "private full address", registryName: "private", moduleSource: "app.terraform.io/my-org/postgres/aws"},
			{name: "private bare address", registryName: "private", moduleSource: "my-org/postgres/aws", expectError: true},
			{name: "public bare address", registryName: "public", moduleSource: "my-org/postgres/aws"},
			{name: "wrong module", registryName: "private", moduleSource: "app.terraform.io/my-org/other/aws", expectError: true},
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
				m.ModuleSource = types.StringValue(tc.moduleSource)
				plan := testTDPAddonDefinitionPlan(t, s, m)
				resp := fwresource.ModifyPlanResponse{Plan: plan}
				r.ModifyPlan(ctx, fwresource.ModifyPlanRequest{
					Config: testTDPAddonDefinitionConfig(t, s, m),
					State:  tfsdk.State{Schema: s, Raw: tftypes.NewValue(s.Type().TerraformType(ctx), nil)},
					Plan:   plan,
				}, &resp)

				require.Equal(t, tc.expectError, resp.Diagnostics.HasError(), resp.Diagnostics)
				if tc.expectError {
					require.Contains(t, resp.Diagnostics[0].Detail(), "app.terraform.io/my-org/postgres/aws")
				}
			})
		}
	})
}

func TestTDPAddonDefinitionVariableOptionsClearRequiresReplace(t *testing.T) {
	ctx := context.Background()

	s := testTDPAddonDefinitionSchema(t, &resourceTFETDPAddonDefinition{})
	modifiers := s.Attributes["variable_options"].(schema.SetNestedAttribute).PlanModifiers
	require.Len(t, modifiers, 1)

	null := types.SetNull(tdpAddonDefinitionVariableOptionObjectType)
	set := func(name string) types.Set {
		v, diags := types.SetValueFrom(ctx, tdpAddonDefinitionVariableOptionObjectType, []modelTDPAddonDefinitionVariableOption{{
			VariableName: types.StringValue(name),
			Options:      types.ListNull(types.StringType),
			UserEditable: types.BoolValue(false),
		}})
		require.False(t, diags.HasError(), diags)
		return v
	}

	for _, tc := range []struct {
		name          string
		state, plan   types.Set
		expectReplace bool
	}{
		{name: "clearing options replaces", state: set("size"), plan: null, expectReplace: true},
		{name: "changing options updates in place", state: set("size"), plan: set("region")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stateModel := modelTFETDPAddonDefinition{
				ID:              types.StringValue("aod-123"),
				Organization:    types.StringValue("my-org"),
				Name:            types.StringValue("postgres_addon"),
				Summary:         types.StringValue("Managed Postgres"),
				Description:     types.StringValue(""),
				ModuleSource:    types.StringValue("app.terraform.io/my-org/postgres/aws"),
				ModuleID:        types.StringValue("nocode-abc"),
				ReadmeTemplate:  types.StringValue(""),
				VariableOptions: tc.state,
				CreatedAt:       types.StringValue("2026-12-01T10:00:00Z"),
				UpdatedAt:       types.StringValue("2026-12-01T10:05:00Z"),
			}
			planModel := stateModel
			planModel.VariableOptions = tc.plan

			req := planmodifier.SetRequest{
				Path:       path.Root("variable_options"),
				State:      testTDPAddonDefinitionState(t, s, stateModel),
				Plan:       testTDPAddonDefinitionPlan(t, s, planModel),
				Config:     testTDPAddonDefinitionConfig(t, s, planModel),
				StateValue: tc.state,
				PlanValue:  tc.plan,
			}
			resp := &planmodifier.SetResponse{PlanValue: tc.plan}
			modifiers[0].PlanModifySet(ctx, req, resp)

			require.False(t, resp.Diagnostics.HasError(), resp.Diagnostics)
			require.Equal(t, tc.expectReplace, resp.RequiresReplace)
		})
	}
}

func TestAccTFETDPAddonDefinition_basic(t *testing.T) {
	skipUnlessBeta(t)

	resourceName := "tfe_tdp_addon_definition.test"
	name := fmt.Sprintf("tst-tdp-addon-%d", rand.New(rand.NewSource(time.Now().UnixNano())).Int())
	renamed := name + "-renamed"
	optionals := `
  description     = "Created by an acceptance test"
  readme_template = "# Acceptance test"`
	variableOptions := fmt.Sprintf(`
  variable_options = [
    {
      variable_name = %q
      user_editable = true
    },
  ]`, envTDPAddonDefinitionModuleVariable)
	source := envTDPAddonDefinitionModuleSource

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccTDPAddonDefinitionPreCheck(t) },
		ProtoV6ProviderFactories: testAccMuxedProviders,
		CheckDestroy:             testAccCheckTFETDPAddonDefinitionDestroy,
		Steps: []resource.TestStep{
			{
				Config:      testAccTFETDPAddonDefinitionConfig(name, source+"-mismatch", ""),
				ExpectError: regexp.MustCompile("Module references do not match"),
			},
			{
				Config: testAccTFETDPAddonDefinitionConfig(name, source, optionals),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet(resourceName, "id"),
					resource.TestCheckResourceAttr(resourceName, "organization", envTDPAddonDefinitionOrganization),
					resource.TestCheckResourceAttr(resourceName, "name", name),
					resource.TestCheckResourceAttr(resourceName, "summary", "Acceptance test add-on definition"),
					resource.TestCheckResourceAttr(resourceName, "description", "Created by an acceptance test"),
					resource.TestCheckResourceAttr(resourceName, "module_source", envTDPAddonDefinitionModuleSource),
					resource.TestCheckResourceAttr(resourceName, "module_id", envTDPAddonDefinitionNoCodeModuleID),
					resource.TestCheckResourceAttr(resourceName, "readme_template", "# Acceptance test"),
					resource.TestCheckResourceAttrSet(resourceName, "created_at"),
					resource.TestCheckResourceAttrSet(resourceName, "updated_at"),
				),
			},
			{
				ResourceName:      resourceName,
				ImportState:       true,
				ImportStateId:     envTDPAddonDefinitionOrganization + "/" + name,
				ImportStateVerify: true,
			},
			{
				Config: testAccTFETDPAddonDefinitionConfig(renamed, source, optionals),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(resourceName, plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.TestCheckResourceAttr(resourceName, "name", renamed),
			},
			{
				Config: testAccTFETDPAddonDefinitionConfig(renamed, source, ""),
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
				Config: testAccTFETDPAddonDefinitionConfig(renamed, source, variableOptions),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(resourceName, plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.TestCheckTypeSetElemNestedAttrs(resourceName, "variable_options.*", map[string]string{
					"variable_name": envTDPAddonDefinitionModuleVariable,
					"user_editable": "true",
				}),
			},
			{
				Config: testAccTFETDPAddonDefinitionConfig(renamed, source, ""),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(resourceName, plancheck.ResourceActionReplace),
					},
				},
				Check: resource.TestCheckNoResourceAttr(resourceName, "variable_options.#"),
			},
		},
	})
}

func testAccCheckTFETDPAddonDefinitionDestroy(s *terraform.State) error {
	for _, rs := range s.RootModule().Resources {
		if rs.Type != "tfe_tdp_addon_definition" {
			continue
		}
		_, err := testAccConfiguredClient.ClientV2.API.DevPortal().Organizations().
			ByOrganization_name(rs.Primary.Attributes["organization"]).AddonDefinitions().
			ByAdd_on_definition_id(rs.Primary.ID).Get(context.Background(), nil)
		if err == nil {
			return fmt.Errorf("TDP add-on definition %s still exists", rs.Primary.ID)
		}
		if !errors.Is(err, tfev2.ErrNotFound) {
			return fmt.Errorf("failed to read TDP add-on definition %s: %w", rs.Primary.ID, err)
		}
	}
	return nil
}

func testAccTFETDPAddonDefinitionConfig(name, moduleSource, optionals string) string {
	return fmt.Sprintf(`
resource "tfe_tdp_addon_definition" "test" {
  organization  = %q
  name          = %q
  summary       = "Acceptance test add-on definition"
  module_source = %q
  module_id     = %q
%s
}`, envTDPAddonDefinitionOrganization, name, moduleSource, envTDPAddonDefinitionNoCodeModuleID, optionals)
}
