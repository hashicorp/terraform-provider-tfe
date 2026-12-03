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
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ resource.Resource                = (*resourceTFETDPAddonDefinition)(nil)
	_ resource.ResourceWithConfigure   = (*resourceTFETDPAddonDefinition)(nil)
	_ resource.ResourceWithModifyPlan  = (*resourceTFETDPAddonDefinition)(nil)
	_ resource.ResourceWithImportState = (*resourceTFETDPAddonDefinition)(nil)

	tdpAddonDefinitionNameRegexp = regexp.MustCompile(`^[a-zA-Z0-9_-]*$`)
)

type resourceTFETDPAddonDefinition struct{ config ConfiguredClient }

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

func NewTDPAddonDefinitionResource() resource.Resource { return &resourceTFETDPAddonDefinition{} }

func (r *resourceTFETDPAddonDefinition) Metadata(ctx context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_tdp_addon_definition"
}

func (r *resourceTFETDPAddonDefinition) Configure(ctx context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	client, ok := req.ProviderData.(ConfiguredClient)
	if !ok {
		resp.Diagnostics.AddError("Unexpected resource Configure type", fmt.Sprintf("Expected ConfiguredClient, got %T", req.ProviderData))
		return
	}
	r.config = client
}

func (r *resourceTFETDPAddonDefinition) Schema(ctx context.Context, req resource.SchemaRequest, resp *resource.SchemaResponse) {
	replace := []planmodifier.String{stringplanmodifier.RequiresReplace()}
	stable := []planmodifier.String{stringplanmodifier.UseStateForUnknown()}
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manages an add-on definition in a Terraform Developer Portal-enabled organization. The referenced registry module must already be configured as a no-code module.",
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
				Description: "Description of the add-on definition.",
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
				Description: "README template used for add-ons.",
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

	var plan modelTFETDPAddonDefinition
	var configuredOrg types.String
	orgPath := path.Root("organization")

	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, orgPath, &configuredOrg)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if !configuredOrg.IsUnknown() {
		var org string
		resp.Diagnostics.Append(r.config.dataOrDefaultOrganization(ctx, req.Config, &org)...)
		if resp.Diagnostics.HasError() {
			return
		}
		resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, orgPath, org)...)
		if !req.State.Raw.IsNull() {
			var prior types.String
			resp.Diagnostics.Append(req.State.GetAttribute(ctx, orgPath, &prior)...)
			if !resp.Diagnostics.HasError() && !prior.Equal(types.StringValue(org)) {
				resp.RequiresReplace.Append(orgPath)
			}
		}
	}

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

	host := r.config.Hostname
	if registry.RegistryName == tfe.PublicRegistry {
		host = "registry.terraform.io"
	}
	source := strings.Join([]string{registry.Namespace, registry.Name, registry.Provider}, "/")
	plannedSource := plan.ModuleSource.ValueString()
	if plannedSource != source && (host == "" || plannedSource != host+"/"+source) {
		expected := source
		if host != "" {
			expected = host + "/" + source
		}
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

	envelope, diags := newTDPAddonDefinitionCreateEnvelope(ctx, plan)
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

	r.saveWrittenAddonDefinition(ctx, org, plan, result, &resp.State, &resp.Diagnostics)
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
			if _, listErr := r.addonDefinitions(org).Get(ctx, nil); listErr == nil {
				resp.State.RemoveResource(ctx)
				return
			} else {
				resp.Diagnostics.AddError(
					"Error reading TDP add-on definition",
					fmt.Sprintf("Received 404 reading TDP add-on definition %q in organization %q, and TDP availability check failed: %s", lookupID, org, listErr),
				)
				return
			}
		}

		resp.Diagnostics.AddError(
			"Error reading TDP add-on definition",
			fmt.Sprintf("Could not read TDP add-on definition %q in organization %q: %s", lookupID, org, err),
		)
		return
	}

	model, diags := modelFromTDPAddonDefinition(ctx, org, state, result)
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

	envelope, diags := newTDPAddonDefinitionUpdateEnvelope(ctx, plan)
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

	r.saveWrittenAddonDefinition(ctx, org, plan, result, &resp.State, &resp.Diagnostics)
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
			if _, listErr := r.addonDefinitions(org).Get(ctx, nil); listErr == nil {
				return
			} else {
				resp.Diagnostics.AddError(
					"Error deleting TDP add-on definition",
					fmt.Sprintf("Received 404 deleting TDP add-on definition %q in organization %q, and TDP availability check failed: %s", id, org, listErr),
				)
				return
			}
		}

		resp.Diagnostics.AddError(
			"Error deleting TDP add-on definition",
			fmt.Sprintf("Could not delete TDP add-on definition %q in organization %q: %s", id, org, err),
		)
	}
}

func (r *resourceTFETDPAddonDefinition) saveWrittenAddonDefinition(
	ctx context.Context,
	org string,
	prior modelTFETDPAddonDefinition,
	result models.TdpAddonDefinitionEnvelopeable,
	state *tfsdk.State,
	diags *diag.Diagnostics,
) {
	if result == nil || result.GetData() == nil || result.GetData().GetId() == nil || *result.GetData().GetId() == "" {
		diags.AddError("Incomplete TDP add-on definition response", "The API response did not include an add-on definition ID.")
		return
	}

	if !completeTDPAddonDefinition(result) {
		id := *result.GetData().GetId()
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

	model, convertDiags := modelFromTDPAddonDefinition(ctx, org, prior, result)
	diags.Append(convertDiags...)
	if diags.HasError() {
		return
	}

	diags.Append(state.Set(ctx, &model)...)
}

func completeTDPAddonDefinition(result models.TdpAddonDefinitionEnvelopeable) bool {
	if result == nil || result.GetData() == nil || result.GetData().GetAttributes() == nil {
		return false
	}
	attrs := result.GetData().GetAttributes()
	return attrs.GetName() != nil &&
		attrs.GetSummary() != nil &&
		attrs.GetModuleSource() != nil &&
		attrs.GetModuleId() != nil
}

func newTDPAddonDefinitionCreateEnvelope(ctx context.Context, plan modelTFETDPAddonDefinition) (models.TdpAddonDefinitionEnvelopeable, diag.Diagnostics) {
	var diags diag.Diagnostics

	attrs := models.NewTdpAddonDefinitions_attributes()
	attrs.SetName(plan.Name.ValueStringPointer())
	attrs.SetSummary(plan.Summary.ValueStringPointer())
	attrs.SetModuleSource(plan.ModuleSource.ValueStringPointer())
	attrs.SetModuleId(plan.ModuleID.ValueStringPointer())

	if !plan.Description.IsNull() && !plan.Description.IsUnknown() {
		attrs.SetDescription(plan.Description.ValueStringPointer())
	}
	if !plan.ReadmeTemplate.IsNull() && !plan.ReadmeTemplate.IsUnknown() {
		attrs.SetReadmeTemplate(plan.ReadmeTemplate.ValueStringPointer())
	}
	if !plan.VariableOptions.IsNull() && !plan.VariableOptions.IsUnknown() {
		varOpts, optDiags := tdpAddonDefinitionVariableOptionsToAPI(ctx, plan.VariableOptions, false)
		diags.Append(optDiags...)
		if diags.HasError() {
			return nil, diags
		}
		attrs.SetVariableOptions(varOpts)
	}

	return wrapTDPAddonDefinitionAttributes(attrs), diags
}

// newTDPAddonDefinitionUpdateEnvelope builds a full-body PATCH payload.
// Atlas converts add-on definition PATCHes into full updates and drops null
// attributes, so every attribute is populated and cleared optional fields are
// sent as empty values.
func newTDPAddonDefinitionUpdateEnvelope(ctx context.Context, plan modelTFETDPAddonDefinition) (models.TdpAddonDefinitionEnvelopeable, diag.Diagnostics) {
	var diags diag.Diagnostics

	attrs := models.NewTdpAddonDefinitions_attributes()
	attrs.SetName(plan.Name.ValueStringPointer())
	attrs.SetSummary(plan.Summary.ValueStringPointer())
	attrs.SetModuleSource(plan.ModuleSource.ValueStringPointer())
	attrs.SetModuleId(plan.ModuleID.ValueStringPointer())

	empty := ""
	if !plan.Description.IsNull() && !plan.Description.IsUnknown() {
		attrs.SetDescription(plan.Description.ValueStringPointer())
	} else {
		attrs.SetDescription(&empty)
	}

	if !plan.ReadmeTemplate.IsNull() && !plan.ReadmeTemplate.IsUnknown() {
		attrs.SetReadmeTemplate(plan.ReadmeTemplate.ValueStringPointer())
	} else {
		attrs.SetReadmeTemplate(&empty)
	}

	if !plan.VariableOptions.IsNull() && !plan.VariableOptions.IsUnknown() {
		varOpts, optDiags := tdpAddonDefinitionVariableOptionsToAPI(ctx, plan.VariableOptions, true)
		diags.Append(optDiags...)
		if diags.HasError() {
			return nil, diags
		}
		attrs.SetVariableOptions(varOpts)
	} else {
		attrs.SetVariableOptions([]models.TdpAddonDefinitions_attributes_variableOptionsable{})
	}

	return wrapTDPAddonDefinitionAttributes(attrs), diags
}

func wrapTDPAddonDefinitionAttributes(attrs models.TdpAddonDefinitions_attributesable) models.TdpAddonDefinitionEnvelopeable {
	resourceType := models.TDPADDONDEFINITIONS_TDPADDONDEFINITIONS_TYPE
	data := models.NewTdpAddonDefinitions()
	data.SetTypeEscaped(&resourceType)
	data.SetAttributes(attrs)

	envelope := models.NewTdpAddonDefinitionEnvelope()
	envelope.SetData(data)
	return envelope
}

func tdpAddonDefinitionVariableOptionsToAPI(
	ctx context.Context,
	set types.Set,
	includeEmptyOptions bool,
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

		userEditable := false
		if !item.UserEditable.IsNull() && !item.UserEditable.IsUnknown() {
			userEditable = item.UserEditable.ValueBool()
		}
		opt.SetUserEditable(&userEditable)

		if !item.Options.IsNull() && !item.Options.IsUnknown() {
			var values []string
			diags.Append(item.Options.ElementsAs(ctx, &values, false)...)
			if diags.HasError() {
				return nil, diags
			}
			if values == nil {
				values = []string{}
			}
			opt.SetOptions(values)
		} else if includeEmptyOptions {
			opt.SetOptions([]string{})
		}

		result = append(result, opt)
	}

	return result, diags
}

func modelFromTDPAddonDefinition(
	ctx context.Context,
	org string,
	prior modelTFETDPAddonDefinition,
	envelope models.TdpAddonDefinitionEnvelopeable,
) (modelTFETDPAddonDefinition, diag.Diagnostics) {
	var diags diag.Diagnostics
	if envelope == nil || envelope.GetData() == nil {
		diags.AddError("Empty TDP add-on definition response", "The API response did not contain add-on definition data.")
		return modelTFETDPAddonDefinition{}, diags
	}

	data := envelope.GetData()
	attrs := data.GetAttributes()
	if data.GetId() == nil || *data.GetId() == "" || attrs == nil {
		diags.AddError("Incomplete TDP add-on definition response", "The API response did not contain add-on definition attributes.")
		return modelTFETDPAddonDefinition{}, diags
	}

	model := modelTFETDPAddonDefinition{
		ID:             types.StringValue(*data.GetId()),
		Organization:   types.StringValue(org),
		Name:           types.StringPointerValue(attrs.GetName()),
		Summary:        types.StringPointerValue(attrs.GetSummary()),
		Description:    tdpAddonDefinitionOptionalString(attrs.GetDescription(), prior.Description),
		ModuleSource:   types.StringPointerValue(attrs.GetModuleSource()),
		ModuleID:       types.StringPointerValue(attrs.GetModuleId()),
		ReadmeTemplate: tdpAddonDefinitionOptionalString(attrs.GetReadmeTemplate(), prior.ReadmeTemplate),
		CreatedAt:      types.StringNull(),
		UpdatedAt:      types.StringNull(),
	}

	if createdAt := attrs.GetCreatedAt(); createdAt != nil {
		model.CreatedAt = timeStringOrNull(*createdAt)
	}
	if updatedAt := attrs.GetUpdatedAt(); updatedAt != nil {
		model.UpdatedAt = timeStringOrNull(*updatedAt)
	}

	varOpts, optDiags := tdpAddonDefinitionVariableOptionsFromAPI(ctx, attrs.GetVariableOptions(), prior.VariableOptions)
	diags.Append(optDiags...)
	if diags.HasError() {
		return modelTFETDPAddonDefinition{}, diags
	}
	model.VariableOptions = varOpts

	return model, diags
}

func tdpAddonDefinitionOptionalString(remote *string, prior types.String) types.String {
	if remote == nil || *remote == "" {
		if !prior.IsNull() && !prior.IsUnknown() && prior.ValueString() == "" {
			return types.StringValue("")
		}
		return types.StringNull()
	}
	return types.StringValue(*remote)
}

func tdpAddonDefinitionVariableOptionsFromAPI(
	ctx context.Context,
	remote []models.TdpAddonDefinitions_attributes_variableOptionsable,
	prior types.Set,
) (types.Set, diag.Diagnostics) {
	var diags diag.Diagnostics

	priorByName := make(map[string]modelTDPAddonDefinitionVariableOption)
	if !prior.IsNull() && !prior.IsUnknown() {
		var priorItems []modelTDPAddonDefinitionVariableOption
		diags.Append(prior.ElementsAs(ctx, &priorItems, false)...)
		if diags.HasError() {
			return types.SetNull(tdpAddonDefinitionVariableOptionObjectType), diags
		}
		for _, item := range priorItems {
			priorByName[item.VariableName.ValueString()] = item
		}
	}

	if len(remote) == 0 {
		if prior.IsNull() || prior.IsUnknown() {
			return types.SetNull(tdpAddonDefinitionVariableOptionObjectType), diags
		}
		emptySet, setDiags := types.SetValue(tdpAddonDefinitionVariableOptionObjectType, []attr.Value{})
		diags.Append(setDiags...)
		return emptySet, diags
	}

	items := make([]modelTDPAddonDefinitionVariableOption, 0, len(remote))
	for _, opt := range remote {
		if opt == nil {
			continue
		}

		varName := ""
		if opt.GetVariableName() != nil {
			varName = *opt.GetVariableName()
		}

		userEditable := false
		if opt.GetUserEditable() != nil {
			userEditable = *opt.GetUserEditable()
		}

		var optionsList types.List
		remoteOpts := opt.GetOptions()
		if len(remoteOpts) == 0 {
			priorOpt, hasPrior := priorByName[varName]
			if hasPrior && !priorOpt.Options.IsNull() && !priorOpt.Options.IsUnknown() {
				var listDiags diag.Diagnostics
				optionsList, listDiags = types.ListValue(types.StringType, []attr.Value{})
				diags.Append(listDiags...)
			} else {
				optionsList = types.ListNull(types.StringType)
			}
		} else {
			var listDiags diag.Diagnostics
			optionsList, listDiags = types.ListValueFrom(ctx, types.StringType, remoteOpts)
			diags.Append(listDiags...)
		}

		items = append(items, modelTDPAddonDefinitionVariableOption{
			VariableName: types.StringValue(varName),
			Options:      optionsList,
			UserEditable: types.BoolValue(userEditable),
		})
	}

	setVal, setDiags := types.SetValueFrom(ctx, tdpAddonDefinitionVariableOptionObjectType, items)
	diags.Append(setDiags...)
	return setVal, diags
}
