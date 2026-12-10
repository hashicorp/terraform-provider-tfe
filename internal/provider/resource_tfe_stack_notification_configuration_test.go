// Copyright IBM Corp. 2018, 2026
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"testing"

	"github.com/hashicorp/go-tfe/v2/api/models"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	testresource "github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestStackNotificationConfigurationLifecycle(t *testing.T) {
	ctx := context.Background()
	name := "initial"
	trigger := "deployment_group:succeeded"
	triggers := []string{trigger}
	deleted := false
	client := testTfeClientV2(t, http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		w.Header().Set("Content-Type", "application/vnd.api+json")
		switch {
		case req.Method == http.MethodPost && req.URL.Path == "/api/v2/stacks/stack-123/notification-configurations",
			req.Method == http.MethodPatch && req.URL.Path == "/api/v2/notification-configurations/nc-123":
			var body struct {
				Data struct {
					Attributes struct {
						Name     string   `json:"name"`
						Triggers []string `json:"triggers"`
					} `json:"attributes"`
					Relationships struct {
						Subscribable struct {
							Data struct {
								ID   string `json:"id"`
								Type string `json:"type"`
							} `json:"data"`
						} `json:"subscribable"`
					} `json:"relationships"`
				} `json:"data"`
			}
			if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
				t.Error(err)
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			if req.Method == http.MethodPost && (body.Data.Relationships.Subscribable.Data.ID != "stack-123" || body.Data.Relationships.Subscribable.Data.Type != "stacks") {
				t.Errorf("incorrect stack relationship: %+v", body.Data.Relationships.Subscribable.Data)
			}
			name = body.Data.Attributes.Name
			if body.Data.Attributes.Triggers == nil {
				t.Errorf("unexpected triggers: %v", body.Data.Attributes.Triggers)
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			triggers = body.Data.Attributes.Triggers
		case req.Method == http.MethodGet && req.URL.Path == "/api/v2/notification-configurations/nc-123":
		case req.Method == http.MethodDelete && req.URL.Path == "/api/v2/notification-configurations/nc-123":
			deleted = true
			w.WriteHeader(http.StatusNoContent)
			return
		default:
			t.Errorf("unexpected request: %s %s", req.Method, req.URL.Path)
			w.WriteHeader(http.StatusNotFound)
			return
		}
		triggersJSON, err := json.Marshal(triggers)
		if err != nil {
			t.Error(err)
			return
		}
		fmt.Fprintf(w, `{"data":{"type":"notification-configurations","id":"nc-123","attributes":{"name":%q,"enabled":true,"destination-type":"generic","url":"https://example.com","triggers":%s},"relationships":{"subscribable":{"data":{"type":"stacks","id":"stack-123"}},"users":{"data":[]}}}}`, name, triggersJSON)
	}))

	r := &resourceTFEStackNotificationConfiguration{config: ConfiguredClient{ClientV2: client}}
	var schemaResp resource.SchemaResponse
	r.Schema(ctx, resource.SchemaRequest{}, &schemaResp)
	if schemaResp.Diagnostics.HasError() {
		t.Fatal(schemaResp.Diagnostics)
	}
	s := schemaResp.Schema
	model := modelTFEStackNotificationConfiguration{
		StackID: types.StringValue("stack-123"),
		ID:      types.StringUnknown(), Name: types.StringValue(name), DestinationType: types.StringValue("generic"),
		Enabled: types.BoolValue(true), Token: types.StringValue("secret"), TokenWO: types.StringNull(),
		TokenWOVersion: types.Int64Null(), Triggers: types.SetValueMust(types.StringType, []attr.Value{types.StringValue(trigger)}),
		URL: types.StringValue("https://example.com"), URLWO: types.StringNull(), URLWOVersion: types.Int64Null(),
	}
	plan := tfsdk.Plan{Schema: s, Raw: tftypes.NewValue(s.Type().TerraformType(ctx), nil)}
	if diags := plan.Set(ctx, &model); diags.HasError() {
		t.Fatal(diags)
	}
	configModel := model
	// Explicit versions avoid requiring framework-managed private data in this unit test.
	configModel.TokenWOVersion, configModel.URLWOVersion = types.Int64Value(1), types.Int64Value(1)
	configPlan := tfsdk.Plan{Schema: s, Raw: tftypes.NewValue(s.Type().TerraformType(ctx), nil)}
	if diags := configPlan.Set(ctx, &configModel); diags.HasError() {
		t.Fatal(diags)
	}
	config := tfsdk.Config{Schema: s, Raw: configPlan.Raw}
	create := &resource.CreateResponse{State: tfsdk.State{Schema: s}}
	r.Create(ctx, resource.CreateRequest{Plan: plan, Config: config}, create)
	if create.Diagnostics.HasError() {
		t.Fatal(create.Diagnostics)
	}
	var got modelTFEStackNotificationConfiguration
	if diags := create.State.Get(ctx, &got); diags.HasError() {
		t.Fatal(diags)
	}
	if got.ID.ValueString() != "nc-123" || got.StackID.ValueString() != "stack-123" || got.Token.ValueString() != "secret" {
		t.Fatalf("unexpected created state: %+v", got)
	}
	model = got
	model.Name = types.StringValue("updated")
	model.Triggers = types.SetValueMust(types.StringType, []attr.Value{types.StringValue("deployment_group:failed")})
	if diags := plan.Set(ctx, &model); diags.HasError() {
		t.Fatal(diags)
	}
	update := &resource.UpdateResponse{State: tfsdk.State{Schema: s}}
	r.Update(ctx, resource.UpdateRequest{Plan: plan, State: create.State, Config: config}, update)
	if update.Diagnostics.HasError() {
		t.Fatal(update.Diagnostics)
	}
	read := &resource.ReadResponse{State: update.State}
	r.Read(ctx, resource.ReadRequest{State: update.State}, read)
	if read.Diagnostics.HasError() {
		t.Fatal(read.Diagnostics)
	}
	if diags := read.State.Get(ctx, &got); diags.HasError() {
		t.Fatal(diags)
	}
	if got.Name.ValueString() != "updated" || got.Token.ValueString() != "secret" || !got.Triggers.Equal(model.Triggers) {
		t.Fatalf("unexpected refreshed state: %+v", got)
	}
	model.Triggers = types.SetValueMust(types.StringType, []attr.Value{})
	if diags := plan.Set(ctx, &model); diags.HasError() {
		t.Fatal(diags)
	}
	clear := &resource.UpdateResponse{State: tfsdk.State{Schema: s}}
	r.Update(ctx, resource.UpdateRequest{Plan: plan, State: read.State, Config: config}, clear)
	if clear.Diagnostics.HasError() {
		t.Fatal(clear.Diagnostics)
	}
	if diags := clear.State.Get(ctx, &got); diags.HasError() || !got.Triggers.Equal(model.Triggers) {
		t.Fatalf("triggers were not cleared: %+v, %v", got.Triggers, diags)
	}
	imported := &resource.ImportStateResponse{State: tfsdk.State{Schema: s, Raw: tftypes.NewValue(s.Type().TerraformType(ctx), nil)}}
	r.ImportState(ctx, resource.ImportStateRequest{ID: "nc-123"}, imported)
	if imported.Diagnostics.HasError() {
		t.Fatal(imported.Diagnostics)
	}
	importRead := &resource.ReadResponse{State: imported.State}
	r.Read(ctx, resource.ReadRequest{State: imported.State}, importRead)
	if importRead.Diagnostics.HasError() {
		t.Fatal(importRead.Diagnostics)
	}
	if diags := importRead.State.Get(ctx, &got); diags.HasError() || got.StackID.ValueString() != "stack-123" {
		t.Fatalf("import did not restore stack ID: %+v, %v", got, diags)
	}
	remove := &resource.DeleteResponse{}
	r.Delete(ctx, resource.DeleteRequest{State: clear.State}, remove)
	if remove.Diagnostics.HasError() || !deleted {
		t.Fatalf("delete: %v, deleted=%t", remove.Diagnostics, deleted)
	}
}

func TestStackNotificationConfigurationValidation(t *testing.T) {
	ctx := context.Background()
	server, err := providerserver.NewProtocol6WithError(NewFrameworkProvider())()
	if err != nil {
		t.Fatal(err)
	}

	var response resource.SchemaResponse
	NewStackNotificationConfigurationResource().Schema(ctx, resource.SchemaRequest{}, &response)
	objectType := response.Schema.Type().TerraformType(ctx).(tftypes.Object)

	for _, tc := range []struct {
		name        string
		destination string
		triggers    []string
		url         bool
		urlWO       bool
		wantError   bool
	}{
		{"all stack triggers", "generic", []string{"deployment_group:pre_deploying", "deployment_group:deploying", "deployment_group:succeeded", "deployment_group:failed", "deployment_group:abandoned"}, true, false, false},
		{"write-only url", "generic", []string{"deployment_group:failed"}, false, true, false},
		{"workspace trigger", "generic", []string{"run:created"}, true, false, true},
		{"unsupported destination", "email", nil, false, false, true},
		{"missing url", "generic", nil, false, false, true},
		{"conflicting urls", "generic", nil, true, true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			attrs := make(map[string]tftypes.Value, len(objectType.AttributeTypes))
			for name, typ := range objectType.AttributeTypes {
				attrs[name] = tftypes.NewValue(typ, nil)
			}
			attrs["name"] = tftypes.NewValue(tftypes.String, "example")
			attrs["stack_id"] = tftypes.NewValue(tftypes.String, "stack-123")
			attrs["destination_type"] = tftypes.NewValue(tftypes.String, tc.destination)
			if tc.triggers != nil {
				triggers := make([]tftypes.Value, 0, len(tc.triggers))
				for _, trigger := range tc.triggers {
					triggers = append(triggers, tftypes.NewValue(tftypes.String, trigger))
				}
				attrs["triggers"] = tftypes.NewValue(objectType.AttributeTypes["triggers"], triggers)
			}
			if tc.url {
				attrs["url"] = tftypes.NewValue(tftypes.String, "https://example.com")
			}
			if tc.urlWO {
				attrs["url_wo"] = tftypes.NewValue(tftypes.String, "https://example.com")
			}
			config, err := tfprotov6.NewDynamicValue(objectType, tftypes.NewValue(objectType, attrs))
			if err != nil {
				t.Fatal(err)
			}
			resp, err := server.ValidateResourceConfig(ctx, &tfprotov6.ValidateResourceConfigRequest{
				TypeName:           "tfe_stack_notification_configuration",
				Config:             &config,
				ClientCapabilities: &tfprotov6.ValidateResourceConfigClientCapabilities{WriteOnlyAttributesAllowed: true},
			})
			if err != nil {
				t.Fatal(err)
			}
			hasError := false
			for _, d := range resp.Diagnostics {
				if d.Severity == tfprotov6.DiagnosticSeverityError {
					hasError = true
				}
			}
			if hasError != tc.wantError {
				t.Fatalf("want error %t, diagnostics: %+v", tc.wantError, resp.Diagnostics)
			}
		})
	}
}

func TestStackNotificationConfigurationCreateError(t *testing.T) {
	client := testTfeClientV2(t, http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		w.Header().Set("Content-Type", "application/vnd.api+json")
		w.WriteHeader(http.StatusUnprocessableEntity)
		fmt.Fprint(w, `{"errors":[{"status":"422","title":"Invalid notification","detail":"invalid trigger"}]}`)
	}))
	r := &resourceTFEStackNotificationConfiguration{config: ConfiguredClient{ClientV2: client}}
	envelope, err := newNotificationConfigurationCreateEnvelope("stack-123", models.STACKS_SUBSCRIBABLEIDENTIFIER_TYPE, "test", true, "generic", nil, nil, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.createNotificationConfiguration(context.Background(), "stack-123", envelope); err == nil {
		t.Fatal("expected API error")
	}
}

func TestStackNotificationConfigurationWriteOnlyLifecycle(t *testing.T) {
	ctx := context.Background()
	requests := 0
	client := testTfeClientV2(t, http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		var body struct {
			Data struct {
				Attributes struct {
					Token string `json:"token"`
					URL   string `json:"url"`
				} `json:"attributes"`
			} `json:"data"`
		}
		if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		switch requests {
		case 0:
			if req.Method != http.MethodPost || body.Data.Attributes.Token != "secret" || body.Data.Attributes.URL != "https://example.com" {
				t.Errorf("incorrect create values: %+v", body.Data.Attributes)
			}
		case 1:
			if req.Method != http.MethodPatch || body.Data.Attributes.Token != "" || body.Data.Attributes.URL != "" {
				t.Errorf("unchanged write-only values were sent: %+v", body.Data.Attributes)
			}
		case 2:
			if req.Method != http.MethodPatch || body.Data.Attributes.Token != "new-secret" || body.Data.Attributes.URL != "https://example.org" {
				t.Errorf("updated write-only values not sent: %+v", body.Data.Attributes)
			}
		default:
			t.Errorf("unexpected request %d", requests)
		}
		requests++
		w.Header().Set("Content-Type", "application/vnd.api+json")
		fmt.Fprint(w, `{"data":{"type":"notification-configurations","id":"nc-123","attributes":{"name":"test","enabled":false,"destination-type":"generic","url":"https://example.com"},"relationships":{"subscribable":{"data":{"type":"stacks","id":"stack-123"}}}}}`)
	}))
	r := &resourceTFEStackNotificationConfiguration{config: ConfiguredClient{ClientV2: client}}
	var schemaResp resource.SchemaResponse
	r.Schema(ctx, resource.SchemaRequest{}, &schemaResp)
	s := schemaResp.Schema
	model := modelTFEStackNotificationConfiguration{
		StackID: types.StringValue("stack-123"),
		ID:      types.StringUnknown(), Name: types.StringValue("test"), DestinationType: types.StringValue("generic"), Enabled: types.BoolValue(false),
		Token: types.StringNull(), TokenWO: types.StringNull(), TokenWOVersion: types.Int64Value(1),
		Triggers: types.SetNull(types.StringType), URL: types.StringNull(), URLWO: types.StringNull(), URLWOVersion: types.Int64Value(1),
	}
	plan := tfsdk.Plan{Schema: s, Raw: tftypes.NewValue(s.Type().TerraformType(ctx), nil)}
	if diags := plan.Set(ctx, &model); diags.HasError() {
		t.Fatal(diags)
	}
	model.TokenWO, model.URLWO = types.StringValue("secret"), types.StringValue("https://example.com")
	configPlan := tfsdk.Plan{Schema: s, Raw: tftypes.NewValue(s.Type().TerraformType(ctx), nil)}
	if diags := configPlan.Set(ctx, &model); diags.HasError() {
		t.Fatal(diags)
	}
	resp := &resource.CreateResponse{State: tfsdk.State{Schema: s}}
	r.Create(ctx, resource.CreateRequest{Plan: plan, Config: tfsdk.Config{Schema: s, Raw: configPlan.Raw}}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatal(resp.Diagnostics)
	}
	var got modelTFEStackNotificationConfiguration
	if diags := resp.State.Get(ctx, &got); diags.HasError() {
		t.Fatal(diags)
	}
	if !got.Token.IsNull() || !got.TokenWO.IsNull() || !got.URL.IsNull() || !got.URLWO.IsNull() {
		t.Fatal("write-only values were stored in state")
	}
	planModel := got
	planModel.Name = types.StringValue("updated")
	if diags := plan.Set(ctx, &planModel); diags.HasError() {
		t.Fatal(diags)
	}
	update := &resource.UpdateResponse{State: tfsdk.State{Schema: s}}
	r.Update(ctx, resource.UpdateRequest{Plan: plan, State: resp.State, Config: tfsdk.Config{Schema: s, Raw: configPlan.Raw}}, update)
	if update.Diagnostics.HasError() {
		t.Fatal(update.Diagnostics)
	}
	planModel.TokenWOVersion, planModel.URLWOVersion = types.Int64Value(2), types.Int64Value(2)
	if diags := plan.Set(ctx, &planModel); diags.HasError() {
		t.Fatal(diags)
	}
	model.TokenWO, model.URLWO = types.StringValue("new-secret"), types.StringValue("https://example.org")
	model.TokenWOVersion, model.URLWOVersion = types.Int64Value(2), types.Int64Value(2)
	if diags := configPlan.Set(ctx, &model); diags.HasError() {
		t.Fatal(diags)
	}
	rotated := &resource.UpdateResponse{State: tfsdk.State{Schema: s}}
	r.Update(ctx, resource.UpdateRequest{Plan: plan, State: update.State, Config: tfsdk.Config{Schema: s, Raw: configPlan.Raw}}, rotated)
	if rotated.Diagnostics.HasError() {
		t.Fatal(rotated.Diagnostics)
	}
	if diags := rotated.State.Get(ctx, &got); diags.HasError() || !got.Token.IsNull() || !got.URL.IsNull() {
		t.Fatalf("write-only update state: %+v, %v", got, diags)
	}
	if requests != 3 {
		t.Fatalf("got %d requests, want 3", requests)
	}
}

func TestAccTFEStackNotificationConfiguration(t *testing.T) {
	skipUnlessBeta(t)
	skipIfEnterprise(t)
	stackID := os.Getenv("TFE_STACK_ID")
	if stackID == "" {
		t.Skip("Set TFE_STACK_ID to a stack in an organization with stack notifications enabled.")
	}
	config := func(name, trigger string) string {
		return fmt.Sprintf(`
resource "tfe_stack_notification_configuration" "test" {
  stack_id         = %q
  name             = %q
  destination_type = "generic"
  url              = "https://example.com/webhook"
  triggers         = [%q]
}
`, stackID, name, trigger)
	}
	testresource.Test(t, testresource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccMuxedProviders,
		Steps: []testresource.TestStep{
			{
				Config: config("stack-notification-test", "deployment_group:succeeded"),
				Check: testresource.ComposeTestCheckFunc(
					testresource.TestCheckResourceAttr("tfe_stack_notification_configuration.test", "stack_id", stackID),
					testresource.TestCheckResourceAttr("tfe_stack_notification_configuration.test", "triggers.#", "1"),
				),
			},
			{
				Config: config("stack-notification-updated", "deployment_group:failed"),
				Check:  testresource.TestCheckResourceAttr("tfe_stack_notification_configuration.test", "name", "stack-notification-updated"),
			},
			{
				ResourceName:      "tfe_stack_notification_configuration.test",
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}
