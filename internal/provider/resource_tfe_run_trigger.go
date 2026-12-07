// Copyright IBM Corp. 2018, 2026
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/hashicorp/go-tfe/v2"
	"github.com/hashicorp/go-tfe/v2/api/models"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/retry"
)

type resourceTFERunTrigger struct {
	config ConfiguredClient
}

type modelTFERunTrigger struct {
	ID           types.String `tfsdk:"id"`
	WorkspaceID  types.String `tfsdk:"workspace_id"`
	SourceableID types.String `tfsdk:"sourceable_id"`
}

func NewRunTriggerResource() resource.Resource {
	return &resourceTFERunTrigger{}
}

func modelFromRunTrigger(env models.RunTriggersEnvelopeable) (modelTFERunTrigger, error) {
	if env == nil || env.GetData() == nil {
		return modelTFERunTrigger{}, fmt.Errorf("Run trigger response did not contain any data")
	}
	data := env.GetData()
	rels := data.GetRelationships()

	return modelTFERunTrigger{
		ID:           types.StringValue(valueOrZero(data.GetId())),
		WorkspaceID:  types.StringValue(runTriggerWorkspaceID(rels)),
		SourceableID: types.StringValue(runTriggerSourceableID(rels)),
	}, nil
}

func runTriggerCreateEnvelope(sourceableID string) *models.RunTriggersEnvelope { // TO-DO: if this is just for create, add that to name
	sourceableData := models.NewWorkspacesHasOne_data()
	sourceableData.SetId(&sourceableID)
	wsType := models.WORKSPACES_WORKSPACESIDENTIFIER_TYPE
	sourceableData.SetTypeEscaped(&wsType)
	sourceable := models.NewWorkspacesHasOne()
	sourceable.SetData(sourceableData)

	relationships := models.NewRunTriggers_relationships()
	relationships.SetSourceable(sourceable)

	data := models.NewRunTriggers()
	data.SetRelationships(relationships)
	rtType := models.RUNTRIGGERS_RUNTRIGGERS_TYPE
	data.SetTypeEscaped(&rtType)

	envelope := models.NewRunTriggersEnvelope()
	envelope.SetData(data)
	return envelope
}

var (
	_ resource.Resource              = &resourceTFERunTrigger{}
	_ resource.ResourceWithConfigure = &resourceTFERunTrigger{}
)

// Metadata implements resource.Resource
func (r *resourceTFERunTrigger) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_run_trigger"
}

// Configure implements resource.ResourceWithConfigure
func (r *resourceTFERunTrigger) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}

	client, ok := req.ProviderData.(ConfiguredClient)
	if !ok {
		resp.Diagnostics.AddError(
			"Unexpected resource Configure type",
			fmt.Sprintf("Expected tfe.ConfiguredClient, got %T. This is a bug in the tfe provider, so please report it on GitHub.", req.ProviderData),
		)
		return
	}
	r.config = client
}

func (r *resourceTFERunTrigger) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manages run triggers." +
			"\n\nHCP Terraform provides a way to connect your workspace to one or more workspaces within your organization, known as \"source workspaces\". These connections, called run triggers, allow runs to queue automatically in your workspace on successful apply of runs in any of the source workspaces. You can connect your workspace to up to 20 source workspaces.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description: "The ID of the run trigger.",
				Computed:    true,
			},
			"workspace_id": schema.StringAttribute{
				Description: "The ID of the workspace that owns the run trigger. This is the workspace where runs will be triggered.",
				Required:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"sourceable_id": schema.StringAttribute{
				Description: "The ID of the sourceable. The sourceable must be a workspace.",
				Required:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
		},
	}
}

func (r *resourceTFERunTrigger) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan modelTFERunTrigger
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	workspaceID := plan.WorkspaceID.ValueString()
	sourceableID := plan.SourceableID.ValueString()

	envelope := runTriggerCreateEnvelope(sourceableID)

	tflog.Debug(ctx, "Creating run trigger")
	var result models.RunTriggersEnvelopeable
	err := retry.RetryContext(ctx, 1*time.Minute, func() *retry.RetryError {
		rt, postErr := r.config.ClientV2.API.Workspaces().ByWorkspace_id(workspaceID).RunTriggers().Post(ctx, envelope, nil)
		if postErr == nil {
			if rt == nil || rt.GetData() == nil || rt.GetData().GetId() == nil {
				return retry.NonRetryableError(errors.New("no run trigger data was returned by the API"))
			}

			result = rt
			return nil
		}

		if strings.Contains(postErr.Error(), "Run Trigger creation locked") {
			tflog.Debug(ctx, "Unable to create run trigger: workspace locked")
			return retry.RetryableError(postErr)
		}

		return retry.NonRetryableError(postErr)
	})

	if err != nil {
		resp.Diagnostics.AddError("Unable to create run trigger", fmt.Errorf("Error creating run trigger on workspace %s with sourceable %s: %w", workspaceID, sourceableID, err).Error())
		return
	}

	plan.ID = types.StringValue(*result.GetData().GetId())
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	model, err := r.readRunTrigger(ctx, plan.ID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Unable to create run trigger", err.Error())
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &model)...)
}

func (r *resourceTFERunTrigger) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state modelTFERunTrigger
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	tflog.Debug(ctx, "Reading Run Trigger")

	runTriggerID := state.ID.ValueString()
	result, err := r.readRunTrigger(ctx, runTriggerID)
	if err != nil {
		if errors.Is(err, tfe.ErrNotFound) {
			tflog.Debug(ctx, fmt.Sprintf("Run trigger %s no longer exists", runTriggerID))
			resp.State.RemoveResource(ctx)
			return
		}

		resp.Diagnostics.AddError("Error reading Run Trigger", "Could not read Run Trigger, unexpected error: "+err.Error())
		return
	}

	diags := resp.State.Set(ctx, &result)
	resp.Diagnostics.Append(diags...)
}

func (r *resourceTFERunTrigger) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	// If the resource does not support modification and should always be recreated on
	// configuration value updates, the Update logic can be left empty and ensure all
	// configurable schema attributes implement the resource.RequiresReplace()
	// attribute plan modifier.
	resp.Diagnostics.AddError("Update not supported", "The update operation is not supported on this resource. This is a bug in the provider.")
}

func (r *resourceTFERunTrigger) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state modelTFERunTrigger
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	runTriggerID := state.ID.ValueString()

	tflog.Debug(ctx, "Deleting run trigger")
	err := r.config.ClientV2.API.RunTriggers().ById(runTriggerID).Delete(ctx, nil)
	if err != nil {
		if errors.Is(err, tfe.ErrNotFound) {
			return
		}
		resp.Diagnostics.AddError("Error deleting run trigger", err.Error())
		return
	}
}

func (r *resourceTFERunTrigger) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

func (r *resourceTFERunTrigger) readRunTrigger(ctx context.Context, rtID string) (modelTFERunTrigger, error) {
	runTriggerEnvelope, err := r.config.ClientV2.API.RunTriggers().ById(rtID).Get(ctx, nil)
	if err != nil {
		return modelTFERunTrigger{}, err
	}

	result, err := modelFromRunTrigger(runTriggerEnvelope)
	if err != nil {
		return result, tfe.ErrNotFound
	}

	return result, nil
}

func runTriggerWorkspaceID(relationships models.RunTriggers_relationshipsable) string {
	if relationships == nil || relationships.GetWorkspace() == nil || relationships.GetWorkspace().GetData() == nil {
		return ""
	}
	return valueOrZero(relationships.GetWorkspace().GetData().GetId())
}

func runTriggerSourceableID(relationships models.RunTriggers_relationshipsable) string {
	if relationships == nil || relationships.GetSourceable() == nil || relationships.GetSourceable().GetData() == nil {
		return ""
	}
	return valueOrZero(relationships.GetSourceable().GetData().GetId())
}
