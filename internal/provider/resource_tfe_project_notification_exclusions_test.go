// Copyright IBM Corp. 2018, 2026
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

func TestProjectNotificationExcludedStacksLifecycle(t *testing.T) {
	ctx := context.Background()
	ids := func(values ...string) types.Set {
		t.Helper()
		result, diags := types.SetValueFrom(ctx, types.StringType, append([]string{}, values...))
		if diags.HasError() {
			t.Fatal(diags)
		}
		return result
	}

	var lastAttributes map[string]json.RawMessage
	remoteIDs := []string{"stack-existing"}
	includeIDs := true
	var responseIDs any
	reject := false
	client := testTfeClientV2(t, http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		w.Header().Set("Content-Type", "application/vnd.api+json")
		if reject {
			w.WriteHeader(http.StatusUnprocessableEntity)
			fmt.Fprint(w, `{"errors":[{"status":"422","title":"Invalid stack"}]}`)
			return
		}
		switch {
		case req.Method == http.MethodPost && req.URL.Path == "/api/v2/projects/prj-123/notification-configurations",
			req.Method == http.MethodPatch && req.URL.Path == "/api/v2/notification-configurations/nc-123":
			var body struct {
				Data struct {
					Attributes map[string]json.RawMessage `json:"attributes"`
				} `json:"data"`
			}
			if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
				t.Error(err)
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			lastAttributes = body.Data.Attributes
			if raw, ok := lastAttributes["excluded-stack-ids"]; ok {
				if err := json.Unmarshal(raw, &remoteIDs); err != nil {
					t.Error(err)
				}
			}
		case req.Method == http.MethodGet && req.URL.Path == "/api/v2/notification-configurations/nc-123":
		default:
			t.Errorf("unexpected request: %s %s", req.Method, req.URL.Path)
			w.WriteHeader(http.StatusNotFound)
			return
		}
		attributes := map[string]any{
			"name": "example", "enabled": true, "destination-type": "generic",
			"url": "https://example.com", "triggers": []string{"deployment_group:failed"},
			"excluded-workspace-ids": []string{"ws-existing"},
		}
		if includeIDs {
			attributes["excluded-stack-ids"] = remoteIDs
			if responseIDs != nil {
				attributes["excluded-stack-ids"] = responseIDs
			}
		}
		body := map[string]any{"data": map[string]any{
			"type": "notification-configurations", "id": "nc-123", "attributes": attributes,
			"relationships": map[string]any{
				"subscribable": map[string]any{"data": map[string]string{"type": "projects", "id": "prj-123"}},
				"users":        map[string]any{"data": []any{}},
			},
		}}
		if err := json.NewEncoder(w).Encode(body); err != nil {
			t.Error(err)
		}
	}))

	r := &resourceTFEProjectNotificationConfiguration{config: ConfiguredClient{ClientV2: client}}
	var schemaResp resource.SchemaResponse
	r.Schema(ctx, resource.SchemaRequest{}, &schemaResp)
	if schemaResp.Diagnostics.HasError() {
		t.Fatal(schemaResp.Diagnostics)
	}
	s := schemaResp.Schema
	model := modelTFEProjectNotificationConfiguration{
		ID: types.StringUnknown(), ProjectID: types.StringValue("prj-123"),
		Name: types.StringValue("example"), DestinationType: types.StringValue("generic"), Enabled: types.BoolValue(true),
		URL: types.StringValue("https://example.com"), URLWO: types.StringNull(), URLWOVersion: types.Int64Null(),
		Token: types.StringNull(), TokenWO: types.StringNull(), TokenWOVersion: types.Int64Null(),
		EmailAddresses: types.SetNull(types.StringType), EmailUserIDs: types.SetNull(types.StringType),
		Triggers: ids("deployment_group:failed"), ExcludedStackIDs: ids("stack-1", "stack-2"),
	}
	plan := tfsdk.Plan{Schema: s, Raw: tftypes.NewValue(s.Type().TerraformType(ctx), nil)}
	configPlan := tfsdk.Plan{Schema: s, Raw: tftypes.NewValue(s.Type().TerraformType(ctx), nil)}
	setPlan := func(m modelTFEProjectNotificationConfiguration) {
		t.Helper()
		if diags := plan.Set(ctx, &m); diags.HasError() {
			t.Fatal(diags)
		}
	}
	setConfig := func(m modelTFEProjectNotificationConfiguration) tfsdk.Config {
		t.Helper()
		m.TokenWOVersion, m.URLWOVersion = types.Int64Value(1), types.Int64Value(1)
		if diags := configPlan.Set(ctx, &m); diags.HasError() {
			t.Fatal(diags)
		}
		return tfsdk.Config{Schema: s, Raw: configPlan.Raw}
	}
	checkRequest := func(expected []string, present bool) {
		t.Helper()
		raw, ok := lastAttributes["excluded-stack-ids"]
		if ok != present {
			t.Fatalf("excluded-stack-ids presence = %t, want %t", ok, present)
		}
		if _, ok := lastAttributes["excluded-workspace-ids"]; ok {
			t.Fatal("request must not change workspace exclusions")
		}
		if present {
			var got []string
			if err := json.Unmarshal(raw, &got); err != nil || !reflect.DeepEqual(got, expected) {
				t.Fatalf("excluded stack IDs = %s, want %v (error: %v)", raw, expected, err)
			}
		}
	}
	readState := func(state tfsdk.State) modelTFEProjectNotificationConfiguration {
		t.Helper()
		var got modelTFEProjectNotificationConfiguration
		if diags := state.Get(ctx, &got); diags.HasError() {
			t.Fatal(diags)
		}
		return got
	}

	setPlan(model)
	configModel := model
	configModel.ExcludedStackIDs = types.SetUnknown(types.StringType)
	config := setConfig(configModel)
	create := &resource.CreateResponse{State: tfsdk.State{Schema: s}}
	r.Create(ctx, resource.CreateRequest{Plan: plan, Config: config}, create)
	if create.Diagnostics.HasError() {
		t.Fatal(create.Diagnostics)
	}
	checkRequest([]string{"stack-1", "stack-2"}, true)
	if got := readState(create.State); !got.ExcludedStackIDs.Equal(model.ExcludedStackIDs) {
		t.Fatalf("created exclusions: %s", got.ExcludedStackIDs)
	}

	model = readState(create.State)
	model.ExcludedStackIDs = ids("stack-3")
	setPlan(model)
	config = setConfig(model)
	update := &resource.UpdateResponse{State: tfsdk.State{Schema: s}}
	r.Update(ctx, resource.UpdateRequest{Plan: plan, State: create.State, Config: config}, update)
	if update.Diagnostics.HasError() {
		t.Fatal(update.Diagnostics)
	}
	checkRequest([]string{"stack-3"}, true)

	model.ExcludedStackIDs = ids()
	setPlan(model)
	config = setConfig(model)
	clear := &resource.UpdateResponse{State: tfsdk.State{Schema: s}}
	r.Update(ctx, resource.UpdateRequest{Plan: plan, State: update.State, Config: config}, clear)
	if clear.Diagnostics.HasError() {
		t.Fatal(clear.Diagnostics)
	}
	checkRequest([]string{}, true)
	if got := readState(clear.State); !got.ExcludedStackIDs.Equal(ids()) {
		t.Fatalf("cleared exclusions: %s", got.ExcludedStackIDs)
	}

	remoteIDs = []string{"stack-remote"}
	refresh := &resource.ReadResponse{State: clear.State}
	r.Read(ctx, resource.ReadRequest{State: clear.State}, refresh)
	if refresh.Diagnostics.HasError() || !readState(refresh.State).ExcludedStackIDs.Equal(ids("stack-remote")) {
		t.Fatalf("refresh did not detect drift: %v", refresh.Diagnostics)
	}
	model = readState(refresh.State)
	setPlan(model)
	configModel = model
	configModel.ExcludedStackIDs = types.SetNull(types.StringType)
	config = setConfig(configModel)
	unmanaged := &resource.UpdateResponse{State: tfsdk.State{Schema: s}}
	r.Update(ctx, resource.UpdateRequest{Plan: plan, State: refresh.State, Config: config}, unmanaged)
	if unmanaged.Diagnostics.HasError() {
		t.Fatal(unmanaged.Diagnostics)
	}
	checkRequest(nil, false)
	if !reflect.DeepEqual(remoteIDs, []string{"stack-remote"}) {
		t.Fatalf("unmanaged exclusions changed: %v", remoteIDs)
	}

	imported := &resource.ImportStateResponse{State: tfsdk.State{Schema: s, Raw: tftypes.NewValue(s.Type().TerraformType(ctx), nil)}}
	r.ImportState(ctx, resource.ImportStateRequest{ID: "nc-123"}, imported)
	if imported.Diagnostics.HasError() {
		t.Fatal(imported.Diagnostics)
	}
	importRead := &resource.ReadResponse{State: imported.State}
	r.Read(ctx, resource.ReadRequest{State: imported.State}, importRead)
	if importRead.Diagnostics.HasError() || !readState(importRead.State).ExcludedStackIDs.Equal(ids("stack-remote")) {
		t.Fatalf("import did not read exclusions: %v", importRead.Diagnostics)
	}

	includeIDs = false
	oldServerRead := &resource.ReadResponse{State: imported.State}
	r.Read(ctx, resource.ReadRequest{State: imported.State}, oldServerRead)
	if oldServerRead.Diagnostics.HasError() || !readState(oldServerRead.State).ExcludedStackIDs.IsNull() {
		t.Fatalf("old server read: %v", oldServerRead.Diagnostics)
	}
	missing := &resource.ReadResponse{State: importRead.State}
	r.Read(ctx, resource.ReadRequest{State: importRead.State}, missing)
	if !missing.Diagnostics.HasError() {
		t.Fatal("missing previously observed exclusions must produce a diagnostic")
	}
	setPlan(model)
	createOld := &resource.CreateResponse{State: tfsdk.State{Schema: s}}
	r.Create(ctx, resource.CreateRequest{Plan: plan, Config: config}, createOld)
	if createOld.Diagnostics.HasError() {
		t.Fatal(createOld.Diagnostics)
	}
	checkRequest(nil, false)
	if !readState(createOld.State).ExcludedStackIDs.IsNull() {
		t.Fatal("old server must leave exclusions null")
	}
	configModel.ExcludedStackIDs = ids("stack-remote")
	missingOnCreate := &resource.CreateResponse{State: tfsdk.State{Schema: s}}
	r.Create(ctx, resource.CreateRequest{Plan: plan, Config: setConfig(configModel)}, missingOnCreate)
	if !missingOnCreate.Diagnostics.HasError() {
		t.Fatal("expected error when configured exclusions are missing from the create response")
	}

	includeIDs = true
	for _, invalid := range []any{"not an array", []any{"stack-1", float64(1)}, []any{nil}} {
		responseIDs = invalid
		badRead := &resource.ReadResponse{State: importRead.State}
		r.Read(ctx, resource.ReadRequest{State: importRead.State}, badRead)
		if !badRead.Diagnostics.HasError() {
			t.Fatalf("expected error for invalid API exclusions: %v", invalid)
		}
	}
	reject = true
	failed := &resource.UpdateResponse{State: tfsdk.State{Schema: s}}
	r.Update(ctx, resource.UpdateRequest{Plan: plan, State: unmanaged.State, Config: config}, failed)
	if !failed.Diagnostics.HasError() {
		t.Fatal("expected diagnostic for API rejection")
	}
}

func TestProjectNotificationStackTriggerValidation(t *testing.T) {
	ctx := context.Background()
	server, err := providerserver.NewProtocol6WithError(NewFrameworkProvider())()
	if err != nil {
		t.Fatal(err)
	}
	var response resource.SchemaResponse
	NewProjectNotificationConfigurationResource().Schema(ctx, resource.SchemaRequest{}, &response)
	objectType := response.Schema.Type().TerraformType(ctx).(tftypes.Object)
	attrs := make(map[string]tftypes.Value, len(objectType.AttributeTypes))
	for name, typ := range objectType.AttributeTypes {
		attrs[name] = tftypes.NewValue(typ, nil)
	}
	attrs["name"] = tftypes.NewValue(tftypes.String, "example")
	attrs["project_id"] = tftypes.NewValue(tftypes.String, "prj-123")
	attrs["destination_type"] = tftypes.NewValue(tftypes.String, "generic")
	attrs["url"] = tftypes.NewValue(tftypes.String, "https://example.com")
	triggers := []tftypes.Value{}
	for _, trigger := range []string{"run:created", "workspace:auto_destroy_reminder", "deployment_group:pre_deploying", "deployment_group:deploying", "deployment_group:succeeded", "deployment_group:failed", "deployment_group:abandoned"} {
		triggers = append(triggers, tftypes.NewValue(tftypes.String, trigger))
	}
	attrs["triggers"] = tftypes.NewValue(objectType.AttributeTypes["triggers"], triggers)
	config, err := tfprotov6.NewDynamicValue(objectType, tftypes.NewValue(objectType, attrs))
	if err != nil {
		t.Fatal(err)
	}
	resp, err := server.ValidateResourceConfig(ctx, &tfprotov6.ValidateResourceConfigRequest{
		TypeName: "tfe_project_notification_configuration", Config: &config,
		ClientCapabilities: &tfprotov6.ValidateResourceConfigClientCapabilities{WriteOnlyAttributesAllowed: true},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range resp.Diagnostics {
		if d.Severity == tfprotov6.DiagnosticSeverityError {
			t.Fatalf("unexpected validation diagnostic: %+v", d)
		}
	}
}

func TestProjectNotificationExcludedStacksInvalidPlan(t *testing.T) {
	ctx := context.Background()
	for _, invalid := range []types.Set{
		types.SetUnknown(types.StringType),
		types.SetValueMust(types.StringType, []attr.Value{types.StringNull()}),
	} {
		envelope, err := newNotificationConfigurationUpdateEnvelope("nc-123", "example", true, "generic", nil, nil, nil, nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		if diags := setProjectNotificationExcludedStacks(ctx, envelope, invalid, invalid); !diags.HasError() {
			t.Fatalf("expected diagnostic for invalid plan %s", invalid)
		}
	}
}
