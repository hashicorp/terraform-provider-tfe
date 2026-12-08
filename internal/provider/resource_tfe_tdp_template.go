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
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ resource.Resource                = &resourceTFETDPTemplate{}
	_ resource.ResourceWithConfigure   = &resourceTFETDPTemplate{}
	_ resource.ResourceWithModifyPlan  = &resourceTFETDPTemplate{}
	_ resource.ResourceWithImportState = &resourceTFETDPTemplate{}

	tdpTemplateNameRegexp = regexp.MustCompile(`^[a-zA-Z0-9_-]*$`)
)

type resourceTFETDPTemplate struct {
	config ConfiguredClient
}

type modelTFETDPTemplate struct {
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

type modelTDPVariableOption struct {
	VariableName types.String `tfsdk:"variable_name"`
	Options      types.List   `tfsdk:"options"`
	UserEditable types.Bool   `tfsdk:"user_editable"`
}

var tdpVariableOptionAttrTypes = map[string]attr.Type{
	"variable_name": types.StringType,
	"options":       types.ListType{ElemType: types.StringType},
	"user_editable": types.BoolType,
}

var tdpVariableOptionObjectType = types.ObjectType{
	AttrTypes: tdpVariableOptionAttrTypes,
}

func NewTDPTemplateResource() resource.Resource {
	return &resourceTFETDPTemplate{}
}

func (r *resourceTFETDPTemplate) Metadata(ctx context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_tdp_template"
}

func (r *resourceTFETDPTemplate) Configure(ctx context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (r *resourceTFETDPTemplate) Schema(ctx context.Context, req resource.SchemaRequest, resp *resource.SchemaResponse) {
	replace := []planmodifier.String{stringplanmodifier.RequiresReplace()}
	stable := []planmodifier.String{stringplanmodifier.UseStateForUnknown()}
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manages an application template in a Terraform Developer Portal-enabled organization. The referenced registry module must already be configured as a no-code module." +
			"\n\n~> **Warning:** Terraform Developer Portal is currently in public beta. This resource is subject to change or be removed.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:      true,
				Description:   "The template UUID.",
				PlanModifiers: stable,
			},
			"organization": schema.StringAttribute{
				Optional:      true,
				Computed:      true,
				PlanModifiers: replace,
				Description:   "Organization that owns the template. Defaults to the provider organization. Changing it replaces the template.",
			},
			"name": schema.StringAttribute{
				Required:    true,
				Description: "Template name. Renaming does not update existing applications' template references and can prevent their workspace upgrades.",
				Validators: []validator.String{
					stringvalidator.LengthBetween(1, 64),
					stringvalidator.RegexMatches(tdpTemplateNameRegexp, "must contain only alphanumeric characters, underscores, and hyphens"),
				},
			},
			"summary": schema.StringAttribute{
				Required:    true,
				Description: "Short summary displayed in the developer portal.",
				Validators:  []validator.String{stringvalidator.LengthBetween(1, 64)},
			},
			"description": schema.StringAttribute{
				Optional:    true,
				Computed:    true,
				Default:     stringdefault.StaticString(""),
				Description: "Description of the template. Defaults to an empty string.",
				Validators:  []validator.String{stringvalidator.LengthAtMost(512)},
			},
			"module_source": schema.StringAttribute{
				Required:      true,
				Description:   "Registry source address of the template's no-code module, as `<hostname>/<namespace>/<name>/<provider>` or `<registry name>/<namespace>/<name>/<provider>` (for example, `private/my-org/web-service/aws`). Changing it replaces the template.",
				PlanModifiers: replace,
				Validators: []validator.String{
					stringvalidator.LengthAtMost(256),
					stringvalidator.RegexMatches(regexp.MustCompile(`.+/.+/.+`), "must be a registry module source"),
				},
			},
			"module_id": schema.StringAttribute{
				Required:      true,
				Description:   "ID of the no-code module corresponding to module_source. Changing it replaces the template.",
				PlanModifiers: replace,
			},
			"readme_template": schema.StringAttribute{
				Optional:    true,
				Computed:    true,
				Default:     stringdefault.StaticString(""),
				Description: "README template used for applications. Defaults to an empty string.",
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
				Description: "Module input variables and their allowed values. Must list every input variable of the module.",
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

func (r *resourceTFETDPTemplate) templates(org string) *devportal.OrganizationsItemTemplatesRequestBuilder {
	return r.config.ClientV2.API.DevPortal().Organizations().ByOrganization_name(org).Templates()
}

func (r *resourceTFETDPTemplate) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.Plan.Raw.IsNull() {
		return
	}

	modifyPlanForDefaultOrganizationChange(ctx, r.config.Organization, req.State, req.Config, req.Plan, resp)

	var plan modelTFETDPTemplate
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() || plan.ModuleID.IsUnknown() || plan.ModuleSource.IsUnknown() {
		return
	}

	if !req.State.Raw.IsNull() {
		var state modelTFETDPTemplate
		resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
		if resp.Diagnostics.HasError() || (plan.ModuleID.Equal(state.ModuleID) && plan.ModuleSource.Equal(state.ModuleSource)) {
			return
		}
	}

	module, err := r.config.Client.RegistryNoCodeModules.Read(ctx, plan.ModuleID.ValueString(), nil)
	if err != nil {
		if errors.Is(err, tfe.ErrResourceNotFound) {
			resp.Diagnostics.AddAttributeError(
				path.Root("module_id"),
				"No-code module not found",
				fmt.Sprintf("Template %q references no-code module %q, which could not be found.", plan.Name.ValueString(), plan.ModuleID.ValueString()),
			)
			return
		}
		resp.Diagnostics.AddAttributeError(
			path.Root("module_id"),
			"Cannot read no-code module",
			fmt.Sprintf("Template %q references module %q: %s", plan.Name.ValueString(), plan.ModuleID.ValueString(), err),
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
	registryNameForm := string(registry.RegistryName) + "/" + source
	matchesPublicShorthand := registry.RegistryName == tfe.PublicRegistry && plannedSource == source
	if plannedSource != expected && plannedSource != registryNameForm && !matchesPublicShorthand {
		resp.Diagnostics.AddAttributeError(
			path.Root("module_source"),
			"Module references do not match",
			fmt.Sprintf("No-code module %q refers to %s or %s, not %s.", plan.ModuleID.ValueString(), expected, registryNameForm, plannedSource),
		)
	}
}

func (r *resourceTFETDPTemplate) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	org, name, err := parseTDPTemplateImport(req.ID)
	if err != nil {
		resp.Diagnostics.AddError("Invalid TDP template import identifier", err.Error())
		return
	}

	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("organization"), org)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("name"), name)...)
}

func parseTDPTemplateImport(identifier string) (string, string, error) {
	parts := strings.Split(identifier, "/")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return "", "", fmt.Errorf("expected import identifier in the format <organization>/<name>, got %q", identifier)
	}
	org, name := parts[0], parts[1]
	if len(name) > 64 || !tdpTemplateNameRegexp.MatchString(name) {
		return "", "", fmt.Errorf("template name %q in import identifier %q must be 1-64 characters and contain only alphanumeric characters, underscores, and hyphens; expected <organization>/<name>", name, identifier)
	}
	return org, name, nil
}

func (r *resourceTFETDPTemplate) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan modelTFETDPTemplate
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	var org string
	resp.Diagnostics.Append(r.config.dataOrDefaultOrganization(ctx, req.Config, &org)...)
	if resp.Diagnostics.HasError() {
		return
	}

	envelope, diags := newTDPTemplateCreateEnvelope(ctx, plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	result, err := r.templates(org).Post(ctx, envelope, nil)
	if err != nil {
		resp.Diagnostics.AddError(
			"Error creating TDP template",
			fmt.Sprintf("Could not create TDP template %q in organization %q: %s", plan.Name.ValueString(), org, err),
		)
		return
	}

	model, diags := modelFromTDPTemplate(ctx, org, result)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &model)...)
}

func (r *resourceTFETDPTemplate) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state modelTFETDPTemplate
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	org := state.Organization.ValueString()
	lookupID := state.ID.ValueString()
	if lookupID == "" {
		lookupID = state.Name.ValueString()
	}

	result, err := r.templates(org).ByTemplate_id(lookupID).Get(ctx, nil)
	if err != nil {
		if errors.Is(err, tfev2.ErrNotFound) {
			if r.confirmNotFound(ctx, org, "reading", lookupID, &resp.Diagnostics) {
				resp.State.RemoveResource(ctx)
			}
			return
		}

		resp.Diagnostics.AddError(
			"Error reading TDP template",
			fmt.Sprintf("Could not read TDP template %q in organization %q: %s", lookupID, org, err),
		)
		return
	}

	model, diags := modelFromTDPTemplate(ctx, org, result)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &model)...)
}

func (r *resourceTFETDPTemplate) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var state modelTFETDPTemplate
	var plan modelTFETDPTemplate
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	org := state.Organization.ValueString()
	id := state.ID.ValueString()

	envelope, diags := newTDPTemplateUpdateEnvelope(ctx, state, plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	result, err := r.templates(org).ByTemplate_id(id).Patch(ctx, envelope, nil)
	if err != nil {
		resp.Diagnostics.AddError(
			"Error updating TDP template",
			fmt.Sprintf("Could not update TDP template %q in organization %q: %s", id, org, err),
		)
		return
	}

	model, diags := modelFromTDPTemplate(ctx, org, result)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &model)...)
}

func (r *resourceTFETDPTemplate) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state modelTFETDPTemplate
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	org := state.Organization.ValueString()
	id := state.ID.ValueString()

	err := r.templates(org).ByTemplate_id(id).Delete(ctx, nil)
	if err != nil {
		if errors.Is(err, tfev2.ErrNotFound) {
			r.confirmNotFound(ctx, org, "deleting", id, &resp.Diagnostics)
			return
		}

		resp.Diagnostics.AddError(
			"Error deleting TDP template",
			fmt.Sprintf("Could not delete TDP template %q in organization %q: %s", id, org, err),
		)
	}
}

// confirmNotFound distinguishes a deleted template from TDP being unavailable
// in the organization, which also returns 404.
func (r *resourceTFETDPTemplate) confirmNotFound(
	ctx context.Context,
	org, action, id string,
	diags *diag.Diagnostics,
) bool {
	if _, err := r.templates(org).Get(ctx, nil); err != nil {
		if errors.Is(err, tfev2.ErrNotFound) {
			if _, orgErr := r.config.Client.Organizations.Read(ctx, org); errors.Is(orgErr, tfe.ErrResourceNotFound) {
				return true
			}
		}
		diags.AddError(
			fmt.Sprintf("Error %s TDP template", action),
			fmt.Sprintf("Received 404 %s TDP template %q in organization %q, and TDP availability check failed: %s", action, id, org, err),
		)
		return false
	}
	return true
}

func newTDPTemplateCreateEnvelope(ctx context.Context, plan modelTFETDPTemplate) (models.TdpTemplateEnvelopeable, diag.Diagnostics) {
	attrs := models.NewTdpTemplates_attributes()
	attrs.SetName(plan.Name.ValueStringPointer())
	attrs.SetSummary(plan.Summary.ValueStringPointer())
	attrs.SetDescription(plan.Description.ValueStringPointer())
	attrs.SetModuleSource(plan.ModuleSource.ValueStringPointer())
	attrs.SetModuleId(plan.ModuleID.ValueStringPointer())
	attrs.SetReadmeTemplate(plan.ReadmeTemplate.ValueStringPointer())

	varOpts, diags := tdpTemplateVariableOptionsToAPI(ctx, plan.VariableOptions)
	if diags.HasError() {
		return nil, diags
	}
	attrs.SetVariableOptions(varOpts)

	return wrapTDPTemplateAttributes(attrs), diags
}

// newTDPTemplateUpdateEnvelope builds a partial PATCH payload containing only
// changed attributes. module_source is never included because TDP rejects it
// on template updates.
func newTDPTemplateUpdateEnvelope(ctx context.Context, state, plan modelTFETDPTemplate) (models.TdpTemplateEnvelopeable, diag.Diagnostics) {
	var diags diag.Diagnostics
	attrs := models.NewTdpTemplates_attributes()

	if !plan.Name.Equal(state.Name) {
		attrs.SetName(plan.Name.ValueStringPointer())
	}
	if !plan.Summary.Equal(state.Summary) {
		attrs.SetSummary(plan.Summary.ValueStringPointer())
	}
	if !plan.Description.Equal(state.Description) {
		attrs.SetDescription(plan.Description.ValueStringPointer())
	}
	if !plan.ReadmeTemplate.Equal(state.ReadmeTemplate) {
		attrs.SetReadmeTemplate(plan.ReadmeTemplate.ValueStringPointer())
	}
	if !plan.VariableOptions.Equal(state.VariableOptions) {
		varOpts, optDiags := tdpTemplateVariableOptionsToAPI(ctx, plan.VariableOptions)
		diags.Append(optDiags...)
		if diags.HasError() {
			return nil, diags
		}
		attrs.SetVariableOptions(varOpts)
	}

	return wrapTDPTemplateAttributes(attrs), diags
}

func wrapTDPTemplateAttributes(attrs models.TdpTemplates_attributesable) models.TdpTemplateEnvelopeable {
	data := models.NewTdpTemplates()
	data.SetTypeEscaped(ptr(models.TDPTEMPLATES_TDPTEMPLATES_TYPE))
	data.SetAttributes(attrs)

	envelope := models.NewTdpTemplateEnvelope()
	envelope.SetData(data)
	return envelope
}

// tdpTemplateVariableOptionsToAPI always returns a non-nil slice so a removed
// set is sent as [] rather than omitted.
func tdpTemplateVariableOptionsToAPI(
	ctx context.Context,
	set types.Set,
) ([]models.TdpTemplates_attributes_variableOptionsable, diag.Diagnostics) {
	var diags diag.Diagnostics
	result := []models.TdpTemplates_attributes_variableOptionsable{}
	if set.IsNull() || set.IsUnknown() {
		return result, diags
	}

	var items []modelTDPVariableOption
	diags.Append(set.ElementsAs(ctx, &items, false)...)
	if diags.HasError() {
		return nil, diags
	}

	for _, item := range items {
		values := []string{}
		if !item.Options.IsNull() && !item.Options.IsUnknown() {
			diags.Append(item.Options.ElementsAs(ctx, &values, false)...)
			if diags.HasError() {
				return nil, diags
			}
		}

		opt := models.NewTdpTemplates_attributes_variableOptions()
		opt.SetVariableName(item.VariableName.ValueStringPointer())
		opt.SetUserEditable(ptr(item.UserEditable.ValueBool()))
		opt.SetOptions(values)
		result = append(result, opt)
	}

	return result, diags
}

func modelFromTDPTemplate(
	ctx context.Context,
	org string,
	envelope models.TdpTemplateEnvelopeable,
) (modelTFETDPTemplate, diag.Diagnostics) {
	var diags diag.Diagnostics
	if envelope == nil || envelope.GetData() == nil {
		diags.AddError("Empty TDP template response", "The API response did not contain template data.")
		return modelTFETDPTemplate{}, diags
	}

	data := envelope.GetData()
	attrs := data.GetAttributes()
	if valueOrZero(data.GetId()) == "" || attrs == nil {
		diags.AddError("Incomplete TDP template response", "The API response did not contain template attributes.")
		return modelTFETDPTemplate{}, diags
	}

	model := modelTFETDPTemplate{
		ID:             types.StringValue(*data.GetId()),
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

	varOpts, optDiags := tdpTemplateVariableOptionsFromAPI(ctx, attrs.GetVariableOptions())
	diags.Append(optDiags...)
	if diags.HasError() {
		return modelTFETDPTemplate{}, diags
	}
	model.VariableOptions = varOpts

	return model, diags
}

// tdpTemplateVariableOptionsFromAPI maps an empty remote list to a null set and
// empty per-variable options to a null list, matching what the schema accepts.
func tdpTemplateVariableOptionsFromAPI(
	ctx context.Context,
	remote []models.TdpTemplates_attributes_variableOptionsable,
) (types.Set, diag.Diagnostics) {
	var diags diag.Diagnostics
	if len(remote) == 0 {
		return types.SetNull(tdpVariableOptionObjectType), diags
	}

	items := make([]modelTDPVariableOption, 0, len(remote))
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

		items = append(items, modelTDPVariableOption{
			VariableName: types.StringValue(valueOrZero(opt.GetVariableName())),
			Options:      optionsList,
			UserEditable: types.BoolValue(valueOrZero(opt.GetUserEditable())),
		})
	}

	setVal, setDiags := types.SetValueFrom(ctx, tdpVariableOptionObjectType, items)
	diags.Append(setDiags...)
	return setVal, diags
}
