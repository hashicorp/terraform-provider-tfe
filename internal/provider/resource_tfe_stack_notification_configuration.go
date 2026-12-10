// Copyright IBM Corp. 2018, 2026
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"errors"
	"fmt"

	tfe "github.com/hashicorp/go-tfe/v2"
	"github.com/hashicorp/go-tfe/v2/api/models"
	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/setvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-provider-tfe/internal/provider/validators"
	abstractions "github.com/microsoft/kiota-abstractions-go"
)

var (
	_ resource.Resource                = &resourceTFEStackNotificationConfiguration{}
	_ resource.ResourceWithConfigure   = &resourceTFEStackNotificationConfiguration{}
	_ resource.ResourceWithImportState = &resourceTFEStackNotificationConfiguration{}
	_ resource.ResourceWithModifyPlan  = &resourceTFEStackNotificationConfiguration{}
)

func NewStackNotificationConfigurationResource() resource.Resource {
	return &resourceTFEStackNotificationConfiguration{}
}

type resourceTFEStackNotificationConfiguration struct {
	config ConfiguredClient
}

type modelTFEStackNotificationConfiguration struct {
	ID              types.String `tfsdk:"id"`
	Name            types.String `tfsdk:"name"`
	DestinationType types.String `tfsdk:"destination_type"`
	Enabled         types.Bool   `tfsdk:"enabled"`
	Token           types.String `tfsdk:"token"`
	TokenWO         types.String `tfsdk:"token_wo"`
	TokenWOVersion  types.Int64  `tfsdk:"token_wo_version"`
	Triggers        types.Set    `tfsdk:"triggers"`
	URL             types.String `tfsdk:"url"`
	URLWO           types.String `tfsdk:"url_wo"`
	URLWOVersion    types.Int64  `tfsdk:"url_wo_version"`
	StackID         types.String `tfsdk:"stack_id"`
}

func (r *resourceTFEStackNotificationConfiguration) Metadata(ctx context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_stack_notification_configuration"
}

func (r *resourceTFEStackNotificationConfiguration) Configure(ctx context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	client, ok := req.ProviderData.(ConfiguredClient)
	if !ok {
		resp.Diagnostics.AddError("Unexpected resource Configure type", fmt.Sprintf("Expected ConfiguredClient, got %T. This is a bug in the tfe provider, so please report it on GitHub.", req.ProviderData))
		return
	}
	r.config = client
}

func (r *resourceTFEStackNotificationConfiguration) Schema(ctx context.Context, req resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manages a stack notification configuration for deployment group lifecycle events. Stack notifications currently support generic webhooks only and require stack notifications to be enabled for the organization. Deployment group exclusions are not supported.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description:   "ID of the stack notification configuration.",
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"name": schema.StringAttribute{
				Description: "Name of the stack notification configuration.",
				Required:    true,
			},
			"destination_type": schema.StringAttribute{
				Description:   "The notification destination type. Only `generic` is supported.",
				Required:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
				Validators:    []validator.String{stringvalidator.OneOf("generic")},
			},
			"enabled": schema.BoolAttribute{
				MarkdownDescription: "Whether the stack notification configuration is enabled. Defaults to `false`.",
				Optional:            true,
				Computed:            true,
				Default:             booldefault.StaticBool(false),
			},
			"token": schema.StringAttribute{
				MarkdownDescription: "A sensitive token used by the receiver to verify the authenticity of generic webhook requests. Use `token_wo` to prevent it from being stored in state.",
				Optional:            true,
				Sensitive:           true,
				Validators: []validator.String{
					validators.AttributeValueConflictValidator("destination_type", []string{"email", "microsoft-teams", "slack"}),
					stringvalidator.ConflictsWith(path.MatchRoot("token_wo")),
					stringvalidator.PreferWriteOnlyAttribute(path.MatchRoot("token_wo")),
				},
			},
			"token_wo": schema.StringAttribute{
				MarkdownDescription: "Write-only alternative to `token`; never stored in Terraform state. Cannot be used with `token`. The provider detects changes using a hash in private state unless `token_wo_version` is set explicitly.",
				Optional:            true,
				WriteOnly:           true,
				Sensitive:           true,
				Validators: []validator.String{
					validators.AttributeValueConflictValidator("destination_type", []string{"email", "microsoft-teams", "slack"}),
					stringvalidator.ConflictsWith(path.MatchRoot("token")),
				},
			},
			"token_wo_version": schema.Int64Attribute{
				MarkdownDescription: "Tracks the version of `token_wo`. When omitted, the provider detects changes using a hash in private state. Set and increment this value to manage updates manually without storing a hash. Requires `token_wo` and cannot be used with `token`.",
				Optional:            true,
				Computed:            true,
				PlanModifiers:       []planmodifier.Int64{int64planmodifier.UseStateForUnknown()},
				Validators:          []validator.Int64{int64validator.ConflictsWith(path.MatchRoot("token")), int64validator.AlsoRequires(path.MatchRoot("token_wo"))},
			},
			"triggers": schema.SetAttribute{
				Description: "Deployment group events that trigger notifications. If omitted, no triggers are configured. Valid values are `deployment_group:pre_deploying`, `deployment_group:deploying`, `deployment_group:succeeded`, `deployment_group:failed`, and `deployment_group:abandoned`.",
				Optional:    true,
				ElementType: types.StringType,
				Validators: []validator.Set{setvalidator.ValueStringsAre(stringvalidator.OneOf(
					"deployment_group:pre_deploying", "deployment_group:deploying", "deployment_group:succeeded", "deployment_group:failed", "deployment_group:abandoned",
				))},
			},
			"url": schema.StringAttribute{
				MarkdownDescription: "The HTTP or HTTPS URL where notification requests will be made. Required unless `url_wo` is set. Use `url_wo` instead to prevent the URL from being stored in state.",
				Optional:            true,
				Sensitive:           true,
				Validators: []validator.String{
					validators.AttributeRequiredIfValueStringUnlessOtherSet("destination_type", []string{"generic"}, "url_wo"),
					stringvalidator.ConflictsWith(path.MatchRoot("url_wo")),
				},
			},
			"url_wo": schema.StringAttribute{
				Description: "Write-only alternative to `url`. The HTTP or HTTPS URL where notification requests will be made. Use this instead of `url` to prevent the URL from being stored in state. Changes are detected automatically via a hash stored in private state; increment `url_wo_version` manually to force an update without changing the value.",
				Optional:    true,
				WriteOnly:   true,
				Sensitive:   true,
				Validators: []validator.String{
					validators.AttributeRequiredIfValueStringUnlessOtherSet("destination_type", []string{"generic"}, "url"),
					stringvalidator.ConflictsWith(path.MatchRoot("url")),
				},
			},
			"url_wo_version": schema.Int64Attribute{
				Description:   "Tracks the version of the write-only URL. When `url_wo` is set and this attribute is not explicitly configured, the provider automatically detects URL changes via a hash stored in private state and increments this value. Set this manually to force a URL update without changing the value, or for maximum privacy (disables hash storage).",
				Optional:      true,
				Computed:      true,
				PlanModifiers: []planmodifier.Int64{int64planmodifier.UseStateForUnknown()},
				Validators:    []validator.Int64{int64validator.ConflictsWith(path.MatchRoot("url")), int64validator.AlsoRequires(path.MatchRoot("url_wo"))},
			},
			"stack_id": schema.StringAttribute{
				Description:   "The ID of the stack that owns the notification configuration.",
				Required:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
		},
	}
}

func modelFromTFEStackNotificationConfiguration(ctx context.Context, v models.NotificationConfigurationsable, tokenWOVersion, urlWOVersion types.Int64, lastToken types.String, priorTriggers types.Set) (*modelTFEStackNotificationConfiguration, diag.Diagnostics) {
	result := &modelTFEStackNotificationConfiguration{
		ID:             types.StringValue(valueOrZero(v.GetId())),
		StackID:        types.StringValue(notificationConfigurationSubscribableID(v.GetRelationships())),
		TokenWOVersion: tokenWOVersion,
		URLWOVersion:   urlWOVersion,
		Triggers:       priorTriggers,
	}
	var diags diag.Diagnostics
	if attrs := v.GetAttributes(); attrs != nil {
		result.Name = types.StringValue(valueOrZero(attrs.GetName()))
		result.Enabled = types.BoolValue(valueOrZero(attrs.GetEnabled()))
		if destination := attrs.GetDestinationType(); destination != nil {
			result.DestinationType = types.StringValue(destination.String())
		}
		if triggers := attrs.GetTriggers(); len(triggers) > 0 {
			result.Triggers, diags = types.SetValueFrom(ctx, types.StringType, triggers)
		}
		if url := valueOrZero(attrs.GetUrl()); url != "" && urlWOVersion.IsNull() {
			result.URL = types.StringValue(url)
		}
	}
	if tokenWOVersion.IsNull() && lastToken.ValueString() != "" {
		result.Token = lastToken
	}
	return result, diags
}

func (r *resourceTFEStackNotificationConfiguration) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan, config modelTFEStackNotificationConfiguration
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}
	token, url := plan.Token.ValueStringPointer(), plan.URL.ValueStringPointer()
	lastToken := plan.Token
	if !config.TokenWO.IsNull() {
		token = config.TokenWO.ValueStringPointer()
		lastToken = types.StringNull()
	}
	if !config.URLWO.IsNull() {
		url = config.URLWO.ValueStringPointer()
	}
	var triggerValues []types.String
	resp.Diagnostics.Append(plan.Triggers.ElementsAs(ctx, &triggerValues, true)...)
	if resp.Diagnostics.HasError() {
		return
	}
	triggers := make([]string, 0, len(triggerValues))
	for _, trigger := range triggerValues {
		triggers = append(triggers, trigger.ValueString())
	}
	envelope, err := newNotificationConfigurationCreateEnvelope(plan.StackID.ValueString(), models.STACKS_SUBSCRIBABLEIDENTIFIER_TYPE, plan.Name.ValueString(), plan.Enabled.ValueBool(), plan.DestinationType.ValueString(), token, url, triggers, nil, nil)
	if err != nil {
		resp.Diagnostics.AddError("Unable to create stack notification configuration", err.Error())
		return
	}
	created, err := r.createNotificationConfiguration(ctx, plan.StackID.ValueString(), envelope)
	if err != nil {
		resp.Diagnostics.AddError("Unable to create stack notification configuration", err.Error())
		return
	}
	if created == nil || created.GetData() == nil {
		resp.Diagnostics.AddError("Unable to create stack notification configuration", "No notification configuration data was returned by the API")
		return
	}
	result, diags := modelFromTFEStackNotificationConfiguration(ctx, created.GetData(), plan.TokenWOVersion, plan.URLWOVersion, lastToken, plan.Triggers)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	storeWOHashIfAutoManaged(ctx, resp.Private, "token_wo_hash", config.TokenWO, config.TokenWOVersion, &resp.Diagnostics)
	storeWOHashIfAutoManaged(ctx, resp.Private, "url_wo_hash", config.URLWO, config.URLWOVersion, &resp.Diagnostics)
	resp.Diagnostics.Append(resp.State.Set(ctx, result)...)
}

func (r *resourceTFEStackNotificationConfiguration) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state modelTFEStackNotificationConfiguration
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	envelope, err := r.config.ClientV2.API.NotificationConfigurations().ByNotification_configuration_id(state.ID.ValueString()).Get(ctx, nil)
	if err != nil {
		if errors.Is(err, tfe.ErrNotFound) {
			resp.State.RemoveResource(ctx)
		} else {
			resp.Diagnostics.AddError("Error reading stack notification configuration", err.Error())
		}
		return
	}
	if envelope == nil || envelope.GetData() == nil {
		resp.State.RemoveResource(ctx)
		return
	}
	result, diags := modelFromTFEStackNotificationConfiguration(ctx, envelope.GetData(), state.TokenWOVersion, state.URLWOVersion, state.Token, state.Triggers)
	resp.Diagnostics.Append(diags...)
	if !resp.Diagnostics.HasError() {
		resp.Diagnostics.Append(resp.State.Set(ctx, result)...)
	}
}

func (r *resourceTFEStackNotificationConfiguration) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state, config modelTFEStackNotificationConfiguration
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}
	token, url := plan.Token.ValueStringPointer(), plan.URL.ValueStringPointer()
	lastToken := state.Token
	if !plan.TokenWOVersion.IsNull() && !config.TokenWO.IsNull() &&
		(state.TokenWOVersion.IsNull() || plan.TokenWOVersion.ValueInt64() != state.TokenWOVersion.ValueInt64()) {
		token = config.TokenWO.ValueStringPointer()
	} else if plan.TokenWOVersion.IsNull() && !plan.Token.Equal(state.Token) {
		token = plan.Token.ValueStringPointer()
		lastToken = plan.Token
	}
	if !plan.URLWOVersion.IsNull() && !config.URLWO.IsNull() &&
		(state.URLWOVersion.IsNull() || plan.URLWOVersion.ValueInt64() != state.URLWOVersion.ValueInt64()) {
		url = config.URLWO.ValueStringPointer()
	}
	var triggerValues []types.String
	resp.Diagnostics.Append(plan.Triggers.ElementsAs(ctx, &triggerValues, true)...)
	if resp.Diagnostics.HasError() {
		return
	}
	triggers := make([]string, 0, len(triggerValues))
	for _, trigger := range triggerValues {
		triggers = append(triggers, trigger.ValueString())
	}
	envelope, err := newNotificationConfigurationUpdateEnvelope(state.ID.ValueString(), plan.Name.ValueString(), plan.Enabled.ValueBool(), plan.DestinationType.ValueString(), token, url, triggers, nil, nil)
	if err != nil {
		resp.Diagnostics.AddError("Unable to update stack notification configuration", err.Error())
		return
	}
	updated, err := r.config.ClientV2.API.NotificationConfigurations().ByNotification_configuration_id(state.ID.ValueString()).Patch(ctx, envelope, nil)
	if err != nil {
		resp.Diagnostics.AddError("Unable to update stack notification configuration", err.Error())
		return
	}
	if updated == nil || updated.GetData() == nil {
		resp.Diagnostics.AddError("Unable to update stack notification configuration", "No notification configuration data was returned by the API")
		return
	}
	result, diags := modelFromTFEStackNotificationConfiguration(ctx, updated.GetData(), plan.TokenWOVersion, plan.URLWOVersion, lastToken, plan.Triggers)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	storeWOHashIfAutoManaged(ctx, resp.Private, "token_wo_hash", config.TokenWO, config.TokenWOVersion, &resp.Diagnostics)
	storeWOHashIfAutoManaged(ctx, resp.Private, "url_wo_hash", config.URLWO, config.URLWOVersion, &resp.Diagnostics)
	resp.Diagnostics.Append(resp.State.Set(ctx, result)...)
}

func (r *resourceTFEStackNotificationConfiguration) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state modelTFEStackNotificationConfiguration
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.config.ClientV2.API.NotificationConfigurations().ByNotification_configuration_id(state.ID.ValueString()).Delete(ctx, nil); err != nil {
		resp.Diagnostics.AddError("Unable to delete stack notification configuration", err.Error())
	}
}

func (r *resourceTFEStackNotificationConfiguration) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), req.ID)...)
}

func (r *resourceTFEStackNotificationConfiguration) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.Plan.Raw.IsNull() {
		return
	}
	if !req.State.Raw.IsNull() {
		blockWOToPlaintextTransition(ctx, req, resp, "token_wo_version", "token")
		if resp.Diagnostics.HasError() {
			return
		}
		blockWOToPlaintextTransition(ctx, req, resp, "url_wo_version", "url")
		if resp.Diagnostics.HasError() {
			return
		}
	}
	modifyPlanWOVersion(ctx, req, resp, "token_wo", "token_wo_version", "token_wo_hash")
	if !resp.Diagnostics.HasError() {
		modifyPlanWOVersion(ctx, req, resp, "url_wo", "url_wo_version", "url_wo_hash")
	}
}

func (r *resourceTFEStackNotificationConfiguration) createNotificationConfiguration(ctx context.Context, stackID string, envelope *models.NotificationConfigurationsEnvelope) (models.NotificationConfigurationsEnvelopeable, error) {
	// go-tfe v2 does not yet expose the stack notification creation endpoint.
	adapter := r.config.ClientV2.API.BaseRequestBuilder.RequestAdapter
	request := abstractions.NewRequestInformationWithMethodAndUrlTemplateAndPathParameters(
		abstractions.POST, "{+baseurl}/stacks/{stack_id}/notification-configurations", map[string]string{"stack_id": stackID},
	)
	request.Headers.TryAdd("Accept", "application/vnd.api+json")
	if err := request.SetContentFromParsable(ctx, adapter, "application/vnd.api+json", envelope); err != nil {
		return nil, err
	}
	result, err := adapter.Send(ctx, request, models.CreateNotificationConfigurationsEnvelopeFromDiscriminatorValue, abstractions.ErrorMappings{
		"400": models.CreateErrorsFromDiscriminatorValue,
		"404": models.CreateErrorsFromDiscriminatorValue,
		"422": models.CreateErrorsFromDiscriminatorValue,
	})
	if err != nil || result == nil {
		return nil, err
	}
	notification, ok := result.(models.NotificationConfigurationsEnvelopeable)
	if !ok {
		return nil, fmt.Errorf("unexpected notification configuration response type %T", result)
	}
	return notification, nil
}
