// Copyright IBM Corp. 2018, 2026
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"

	tfe "github.com/hashicorp/go-tfe"
	tfev2 "github.com/hashicorp/go-tfe/v2"
	"github.com/hashicorp/go-tfe/v2/api/devportal"
	"github.com/hashicorp/go-tfe/v2/api/models"
	"github.com/hashicorp/terraform-plugin-framework-validators/listvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/setvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ resource.Resource                = &resourceTFETDPAddonDefinition{}
	_ resource.ResourceWithConfigure   = &resourceTFETDPAddonDefinition{}
	_ resource.ResourceWithModifyPlan  = &resourceTFETDPAddonDefinition{}
	_ resource.ResourceWithImportState = &resourceTFETDPAddonDefinition{}

	tdpAddonDefinitionNameRegexp = regexp.MustCompile(`^[a-zA-Z0-9_-]*$`)
)

type resourceTFETDPAddonDefinition struct {
	config ConfiguredClient
}

type modelTFETDPAddonDefinition struct {
	ID              types.String `tfsdk:"id"`
	Organization    types.String `tfsdk:"organization"`
	Name            types.String `tfsdk:"name"`
	Summary         types.String `tfsdk:"summary"`
	Description     types.String `tfsdk:"description"`
	ModuleSource    types.String `tfsdk:"module_source"`
	ModuleID        types.String `tfsdk:"module_id"`
	ReadmeTemplate  types.String `tfsdk:"readme_template"`
	VariableOptions types.Set    `tfsdk:"variable_options"`
	CreatedAt       types.String `tfsdk:"created_at"`
	UpdatedAt       types.String `tfsdk:"updated_at"`
}

type modelTDPAddonDefinitionVariableOption struct {
	VariableName types.String `tfsdk:"variable_name"`
	Options      types.List   `tfsdk:"options"`
	UserEditable types.Bool   `tfsdk:"user_editable"`
}

var tdpAddonDefinitionVariableOptionAttrTypes = map[string]attr.Type{
	"variable_name": types.StringType,
	"options":       types.ListType{ElemType: types.StringType},
	"user_editable": types.BoolType,
}

var tdpAddonDefinitionVariableOptionObjectType = types.ObjectType{
	AttrTypes: tdpAddonDefinitionVariableOptionAttrTypes,
}

func NewTDPAddonDefinitionResource() resource.Resource {
	return &resourceTFETDPAddonDefinition{}
}

func (r *resourceTFETDPAddonDefinition) Metadata(ctx context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_tdp_addon_definition"
}

func (r *resourceTFETDPAddonDefinition) Configure(ctx context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (r *resourceTFETDPAddonDefinition) Schema(ctx context.Context, req resource.SchemaRequest, resp *resource.SchemaResponse) {
	replace := []planmodifier.String{stringplanmodifier.RequiresReplace()}
	stable := []planmodifier.String{stringplanmodifier.UseStateForUnknown()}
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manages an add-on definition in a Terraform Developer Portal-enabled organization. The referenced registry module must already be configured as a no-code module." +
			"\n\n~> **Warning:** Terraform Developer Portal is currently in public beta. This resource is subject to change or be removed.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:      true,
				Description:   "The add-on definition UUID.",
				PlanModifiers: stable,
			},
			"organization": schema.StringAttribute{
				Optional:      true,
				Computed:      true,
				PlanModifiers: replace,
				Description:   "Organization that owns the add-on definition. Defaults to the provider organization. Changing it replaces the add-on definition.",
			},
			"name": schema.StringAttribute{
				Required:    true,
				Description: "Add-on definition name.",
				Validators: []validator.String{
					stringvalidator.LengthBetween(1, 50),
					stringvalidator.RegexMatches(tdpAddonDefinitionNameRegexp, "must contain only alphanumeric characters, underscores, and hyphens"),
				},
			},
			"summary": schema.StringAttribute{
				Required:    true,
				Description: "Short summary displayed in the developer portal.",
				Validators:  []validator.String{stringvalidator.LengthAtMost(64)},
			},
			"description": schema.StringAttribute{
				Optional:    true,
				Computed:    true,
				Default:     stringdefault.StaticString(""),
				Description: "Description of the add-on definition. Defaults to an empty string.",
				Validators:  []validator.String{stringvalidator.LengthAtMost(512)},
			},
			"module_source": schema.StringAttribute{
				Required:      true,
				Description:   "Registry source address of the add-on definition's no-code module. Changing it replaces the add-on definition.",
				PlanModifiers: replace,
				Validators:    []validator.String{stringvalidator.LengthAtMost(256)},
			},
			"module_id": schema.StringAttribute{
				Required:      true,
				Description:   "ID of the no-code module corresponding to module_source. Changing it replaces the add-on definition.",
				PlanModifiers: replace,
			},
			"readme_template": schema.StringAttribute{
				Optional:    true,
				Computed:    true,
				Default:     stringdefault.StaticString(""),
				Description: "README template used for add-ons. Defaults to an empty string.",
			},
			"created_at": schema.StringAttribute{
				Computed:      true,
				Description:   "Creation timestamp.",
				PlanModifiers: stable,
			},
			"updated_at": schema.StringAttribute{
				Computed:    true,
				Description: "Last update timestamp.",
			},
			"variable_options": schema.SetNestedAttribute{
				Optional:    true,
				Description: "Module input variables and their allowed values.",
				Validators:  []validator.Set{setvalidator.SizeAtLeast(1)},
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"variable_name": schema.StringAttribute{
							Required:    true,
							Description: "Name of the module input variable.",
							Validators: []validator.String{
								stringvalidator.NoneOf(
									"developer_portal_application",
									"developer_portal_add_on_definition",
									"developer_portal_add_on",
									"waypoint_application",
									"waypoint_add_on_definition",
									"waypoint_add_on",
								),
							},
						},
						"options": schema.ListAttribute{
							Optional:    true,
							ElementType: types.StringType,
							Description: "Allowed values for this variable.",
							Validators:  []validator.List{listvalidator.SizeAtLeast(1)},
						},
						"user_editable": schema.BoolAttribute{
							Optional:    true,
							Computed:    true,
							Default:     booldefault.StaticBool(false),
							Description: "Whether application developers may edit the value. Defaults to false.",
						},
					},
				},
			},
		},
	}
}

func (r *resourceTFETDPAddonDefinition) addonDefinitions(org string) *devportal.OrganizationsItemAddonDefinitionsRequestBuilder {
	return r.config.ClientV2.API.DevPortal().Organizations().ByOrganization_name(org).AddonDefinitions()
}

func (r *resourceTFETDPAddonDefinition) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.Plan.Raw.IsNull() {
		return
	}

	modifyPlanForDefaultOrganizationChange(ctx, r.config.Organization, req.State, req.Config, req.Plan, resp)

	var plan modelTFETDPAddonDefinition
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() || plan.ModuleID.IsUnknown() || plan.ModuleSource.IsUnknown() {
		return
	}

	module, err := r.config.Client.RegistryNoCodeModules.Read(ctx, plan.ModuleID.ValueString(), nil)
	if err != nil {
		if errors.Is(err, tfe.ErrResourceNotFound) {
			resp.Diagnostics.AddAttributeError(
				path.Root("module_id"),
				"No-code module not found",
				fmt.Sprintf("Add-on definition %q references no-code module %q, which could not be found.", plan.Name.ValueString(), plan.ModuleID.ValueString()),
			)
			return
		}
		resp.Diagnostics.AddAttributeError(
			path.Root("module_id"),
			"Cannot read no-code module",
			fmt.Sprintf("Add-on definition %q references module %q: %s", plan.Name.ValueString(), plan.ModuleID.ValueString(), err),
		)
		return
	}
	if module == nil || module.RegistryModule == nil || module.RegistryModule.ID == "" {
		resp.Diagnostics.AddError("Missing registry module", "The no-code module response did not identify its registry module.")
		return
	}

	registry, err := r.config.Client.RegistryModules.Read(ctx, tfe.RegistryModuleID{ID: module.RegistryModule.ID})
	if err != nil {
		resp.Diagnostics.AddError("Cannot read registry module", err.Error())
		return
	}

	source := strings.Join([]string{registry.Namespace, registry.Name, registry.Provider}, "/")
	expected := source
	if registry.RegistryName == tfe.PublicRegistry {
		expected = "registry.terraform.io/" + source
	} else if r.config.Hostname != "" {
		expected = r.config.Hostname + "/" + source
	}

	plannedSource := plan.ModuleSource.ValueString()
	matchesPublicShorthand := registry.RegistryName == tfe.PublicRegistry && plannedSource == source
	if plannedSource != expected && !matchesPublicShorthand {
		resp.Diagnostics.AddAttributeError(
			path.Root("module_source"),
			"Module references do not match",
			fmt.Sprintf("No-code module %q refers to %s, not %s.", plan.ModuleID.ValueString(), expected, plannedSource),
		)
	}
}

func (r *resourceTFETDPAddonDefinition) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	org, name, err := parseTDPAddonDefinitionImport(req.ID)
	if err != nil {
		resp.Diagnostics.AddError("Invalid TDP add-on definition import identifier", err.Error())
		return
	}

	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("organization"), org)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("name"), name)...)
}

func parseTDPAddonDefinitionImport(identifier string) (string, string, error) {
	parts := strings.Split(identifier, "/")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return "", "", fmt.Errorf("expected import identifier in the format <organization>/<name>, got %q", identifier)
	}
	org, name := parts[0], parts[1]
	if len(name) > 50 || !tdpAddonDefinitionNameRegexp.MatchString(name) {
		return "", "", fmt.Errorf("add-on definition name %q in import identifier %q must be 1-50 characters and contain only alphanumeric characters, underscores, and hyphens; expected <organization>/<name>", name, identifier)
	}
	return org, name, nil
}

func (r *resourceTFETDPAddonDefinition) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan modelTFETDPAddonDefinition
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	var org string
	resp.Diagnostics.Append(r.config.dataOrDefaultOrganization(ctx, req.Config, &org)...)
	if resp.Diagnostics.HasError() {
		return
	}

	envelope, diags := newTDPAddonDefinitionEnvelope(ctx, plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	result, err := r.addonDefinitions(org).Post(ctx, envelope, nil)
	if err != nil {
		resp.Diagnostics.AddError(
			"Error creating TDP add-on definition",
			fmt.Sprintf("Could not create TDP add-on definition %q in organization %q: %s", plan.Name.ValueString(), org, err),
		)
		return
	}

	r.saveWrittenAddonDefinition(ctx, org, result, &resp.State, &resp.Diagnostics)
}

func (r *resourceTFETDPAddonDefinition) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state modelTFETDPAddonDefinition
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	org := state.Organization.ValueString()
	lookupID := state.ID.ValueString()
	if lookupID == "" {
		lookupID = state.Name.ValueString()
	}

	result, err := r.addonDefinitions(org).ByAdd_on_definition_id(lookupID).Get(ctx, nil)
	if err != nil {
		if errors.Is(err, tfev2.ErrNotFound) {
			if r.confirmNotFound(ctx, org, "reading", lookupID, &resp.Diagnostics) {
				resp.State.RemoveResource(ctx)
			}
			return
		}

		resp.Diagnostics.AddError(
			"Error reading TDP add-on definition",
			fmt.Sprintf("Could not read TDP add-on definition %q in organization %q: %s", lookupID, org, err),
		)
		return
	}

	model, diags := modelFromTDPAddonDefinition(ctx, org, result)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &model)...)
}

func (r *resourceTFETDPAddonDefinition) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var state modelTFETDPAddonDefinition
	var plan modelTFETDPAddonDefinition
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	org := state.Organization.ValueString()
	id := state.ID.ValueString()

	envelope, diags := newTDPAddonDefinitionEnvelope(ctx, plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	result, err := r.addonDefinitions(org).ByAdd_on_definition_id(id).Patch(ctx, envelope, nil)
	if err != nil {
		resp.Diagnostics.AddError(
			"Error updating TDP add-on definition",
			fmt.Sprintf("Could not update TDP add-on definition %q in organization %q: %s", id, org, err),
		)
		return
	}

	r.saveWrittenAddonDefinition(ctx, org, result, &resp.State, &resp.Diagnostics)
}

func (r *resourceTFETDPAddonDefinition) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state modelTFETDPAddonDefinition
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	org := state.Organization.ValueString()
	id := state.ID.ValueString()

	err := r.addonDefinitions(org).ByAdd_on_definition_id(id).Delete(ctx, nil)
	if err != nil {
		if errors.Is(err, tfev2.ErrNotFound) {
			r.confirmNotFound(ctx, org, "deleting", id, &resp.Diagnostics)
			return
		}

		resp.Diagnostics.AddError(
			"Error deleting TDP add-on definition",
			fmt.Sprintf("Could not delete TDP add-on definition %q in organization %q: %s", id, org, err),
		)
	}
}

func (r *resourceTFETDPAddonDefinition) confirmNotFound(
	ctx context.Context,
	org, action, id string,
	diags *diag.Diagnostics,
) bool {
	if _, err := r.addonDefinitions(org).Get(ctx, nil); err != nil {
		diags.AddError(
			fmt.Sprintf("Error %s TDP add-on definition", action),
			fmt.Sprintf("Received 404 %s TDP add-on definition %q in organization %q, and TDP availability check failed: %s", action, id, org, err),
		)
		return false
	}
	return true
}

func (r *resourceTFETDPAddonDefinition) saveWrittenAddonDefinition(
	ctx context.Context,
	org string,
	result models.TdpAddonDefinitionEnvelopeable,
	state *tfsdk.State,
	diags *diag.Diagnostics,
) {
	var id string
	var attrs models.TdpAddonDefinitions_attributesable
	if result != nil && result.GetData() != nil {
		id = valueOrZero(result.GetData().GetId())
		attrs = result.GetData().GetAttributes()
	}
	if id == "" {
		diags.AddError("Incomplete TDP add-on definition response", "The API response did not include an add-on definition ID.")
		return
	}

	if attrs == nil || attrs.GetName() == nil || attrs.GetSummary() == nil || attrs.GetModuleSource() == nil || attrs.GetModuleId() == nil {
		fetched, err := r.addonDefinitions(org).ByAdd_on_definition_id(id).Get(ctx, nil)
		if err != nil {
			diags.AddError(
				"Error reading TDP add-on definition after write",
				fmt.Sprintf("Could not read TDP add-on definition %q in organization %q: %s", id, org, err),
			)
			return
		}
		result = fetched
	}

	model, convertDiags := modelFromTDPAddonDefinition(ctx, org, result)
	diags.Append(convertDiags...)
	if diags.HasError() {
		return
	}

	diags.Append(state.Set(ctx, &model)...)
}

// Atlas treats add-on definition PATCHes as full updates and drops nulls, so every field is always sent.
func newTDPAddonDefinitionEnvelope(ctx context.Context, plan modelTFETDPAddonDefinition) (models.TdpAddonDefinitionEnvelopeable, diag.Diagnostics) {
	var diags diag.Diagnostics

	attrs := models.NewTdpAddonDefinitions_attributes()
	attrs.SetName(plan.Name.ValueStringPointer())
	attrs.SetSummary(plan.Summary.ValueStringPointer())
	attrs.SetModuleSource(plan.ModuleSource.ValueStringPointer())
	attrs.SetModuleId(plan.ModuleID.ValueStringPointer())
	attrs.SetDescription(ptr(plan.Description.ValueString()))
	attrs.SetReadmeTemplate(ptr(plan.ReadmeTemplate.ValueString()))

	if !plan.VariableOptions.IsNull() && !plan.VariableOptions.IsUnknown() {
		varOpts, optDiags := tdpAddonDefinitionVariableOptionsToAPI(ctx, plan.VariableOptions)
		diags.Append(optDiags...)
		if diags.HasError() {
			return nil, diags
		}
		attrs.SetVariableOptions(varOpts)
	} else {
		attrs.SetVariableOptions([]models.TdpAddonDefinitions_attributes_variableOptionsable{})
	}

	data := models.NewTdpAddonDefinitions()
	data.SetTypeEscaped(ptr(models.TDPADDONDEFINITIONS_TDPADDONDEFINITIONS_TYPE))
	data.SetAttributes(attrs)

	envelope := models.NewTdpAddonDefinitionEnvelope()
	envelope.SetData(data)
	return envelope, diags
}

func tdpAddonDefinitionVariableOptionsToAPI(
	ctx context.Context,
	set types.Set,
) ([]models.TdpAddonDefinitions_attributes_variableOptionsable, diag.Diagnostics) {
	var diags diag.Diagnostics
	var items []modelTDPAddonDefinitionVariableOption
	diags.Append(set.ElementsAs(ctx, &items, false)...)
	if diags.HasError() {
		return nil, diags
	}

	result := make([]models.TdpAddonDefinitions_attributes_variableOptionsable, 0, len(items))
	for _, item := range items {
		opt := models.NewTdpAddonDefinitions_attributes_variableOptions()
		opt.SetVariableName(item.VariableName.ValueStringPointer())
		opt.SetUserEditable(ptr(item.UserEditable.ValueBool()))

		values := []string{}
		if !item.Options.IsNull() && !item.Options.IsUnknown() {
			diags.Append(item.Options.ElementsAs(ctx, &values, false)...)
			if diags.HasError() {
				return nil, diags
			}
		}
		opt.SetOptions(values)

		result = append(result, opt)
	}

	return result, diags
}

func modelFromTDPAddonDefinition(
	ctx context.Context,
	org string,
	envelope models.TdpAddonDefinitionEnvelopeable,
) (modelTFETDPAddonDefinition, diag.Diagnostics) {
	var diags diag.Diagnostics
	if envelope == nil || envelope.GetData() == nil {
		diags.AddError("Empty TDP add-on definition response", "The API response did not contain add-on definition data.")
		return modelTFETDPAddonDefinition{}, diags
	}

	data := envelope.GetData()
	id := valueOrZero(data.GetId())
	attrs := data.GetAttributes()
	if id == "" || attrs == nil {
		diags.AddError("Incomplete TDP add-on definition response", "The API response did not contain add-on definition attributes.")
		return modelTFETDPAddonDefinition{}, diags
	}

	model := modelTFETDPAddonDefinition{
		ID:             types.StringValue(id),
		Organization:   types.StringValue(org),
		Name:           types.StringPointerValue(attrs.GetName()),
		Summary:        types.StringPointerValue(attrs.GetSummary()),
		Description:    types.StringValue(valueOrZero(attrs.GetDescription())),
		ModuleSource:   types.StringPointerValue(attrs.GetModuleSource()),
		ModuleID:       types.StringPointerValue(attrs.GetModuleId()),
		ReadmeTemplate: types.StringValue(valueOrZero(attrs.GetReadmeTemplate())),
		CreatedAt:      types.StringNull(),
		UpdatedAt:      types.StringNull(),
	}

	if createdAt := attrs.GetCreatedAt(); createdAt != nil {
		model.CreatedAt = timeStringOrNull(*createdAt)
	}
	if updatedAt := attrs.GetUpdatedAt(); updatedAt != nil {
		model.UpdatedAt = timeStringOrNull(*updatedAt)
	}

	varOpts, optDiags := tdpAddonDefinitionVariableOptionsFromAPI(ctx, attrs.GetVariableOptions())
	diags.Append(optDiags...)
	if diags.HasError() {
		return modelTFETDPAddonDefinition{}, diags
	}
	model.VariableOptions = varOpts

	return model, diags
}

func tdpAddonDefinitionVariableOptionsFromAPI(
	ctx context.Context,
	remote []models.TdpAddonDefinitions_attributes_variableOptionsable,
) (types.Set, diag.Diagnostics) {
	var diags diag.Diagnostics
	if len(remote) == 0 {
		return types.SetNull(tdpAddonDefinitionVariableOptionObjectType), diags
	}

	items := make([]modelTDPAddonDefinitionVariableOption, 0, len(remote))
	for _, opt := range remote {
		if opt == nil {
			continue
		}

		optionsList := types.ListNull(types.StringType)
		if remoteOpts := opt.GetOptions(); len(remoteOpts) > 0 {
			var listDiags diag.Diagnostics
			optionsList, listDiags = types.ListValueFrom(ctx, types.StringType, remoteOpts)
			diags.Append(listDiags...)
		}

		items = append(items, modelTDPAddonDefinitionVariableOption{
			VariableName: types.StringValue(valueOrZero(opt.GetVariableName())),
			Options:      optionsList,
			UserEditable: types.BoolValue(valueOrZero(opt.GetUserEditable())),
		})
	}

	setVal, setDiags := types.SetValueFrom(ctx, tdpAddonDefinitionVariableOptionObjectType, items)
	diags.Append(setDiags...)
	return setVal, diags
}
