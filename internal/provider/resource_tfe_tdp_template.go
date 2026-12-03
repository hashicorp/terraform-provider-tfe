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
	_ resource.Resource                = (*resourceTFETDPTemplate)(nil)
	_ resource.ResourceWithConfigure   = (*resourceTFETDPTemplate)(nil)
	_ resource.ResourceWithModifyPlan  = (*resourceTFETDPTemplate)(nil)
	_ resource.ResourceWithImportState = (*resourceTFETDPTemplate)(nil)
)

type resourceTFETDPTemplate struct{ config ConfiguredClient }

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

func NewTDPTemplateResource() resource.Resource { return &resourceTFETDPTemplate{} }

func (r *resourceTFETDPTemplate) Metadata(ctx context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_tdp_template"
}

func (r *resourceTFETDPTemplate) Configure(ctx context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (r *resourceTFETDPTemplate) Schema(ctx context.Context, req resource.SchemaRequest, resp *resource.SchemaResponse) {
	replace := []planmodifier.String{stringplanmodifier.RequiresReplace()}
	stable := []planmodifier.String{stringplanmodifier.UseStateForUnknown()}
	resp.Schema = schema.Schema{MarkdownDescription: "Manages an application template in a Terraform Developer Portal-enabled organization. The referenced registry module must already be configured as a no-code module.", Attributes: map[string]schema.Attribute{
		"id":              schema.StringAttribute{Computed: true, Description: "The template UUID.", PlanModifiers: stable},
		"organization":    schema.StringAttribute{Optional: true, Computed: true, PlanModifiers: replace, Description: "Organization that owns the template. Defaults to the provider organization. Changing it replaces the template."},
		"name":            schema.StringAttribute{Required: true, Description: "Template name. Renaming does not update existing applications' template references and can prevent their workspace upgrades.", Validators: []validator.String{stringvalidator.LengthBetween(1, 64)}},
		"summary":         schema.StringAttribute{Required: true, Description: "Short summary displayed in the developer portal.", Validators: []validator.String{stringvalidator.LengthAtMost(64)}},
		"description":     schema.StringAttribute{Optional: true, Description: "Description of the template.", Validators: []validator.String{stringvalidator.LengthAtMost(512)}},
		"module_source":   schema.StringAttribute{Required: true, Description: "Registry source address of the template's no-code module. Changing it replaces the template.", PlanModifiers: replace, Validators: []validator.String{stringvalidator.LengthAtMost(256), stringvalidator.RegexMatches(regexp.MustCompile(`.+/.+/.+`), "must be a registry module source")}},
		"module_id":       schema.StringAttribute{Required: true, Description: "ID of the no-code module corresponding to module_source. Changing it replaces the template.", PlanModifiers: replace},
		"readme_template": schema.StringAttribute{Optional: true, Description: "README template used for applications."},
		"created_at":      schema.StringAttribute{Computed: true, Description: "Creation timestamp.", PlanModifiers: stable},
		"updated_at":      schema.StringAttribute{Computed: true, Description: "Last update timestamp."},
		"variable_options": schema.SetNestedAttribute{Optional: true, Description: "Module input variables and their allowed values.", NestedObject: schema.NestedAttributeObject{Attributes: map[string]schema.Attribute{
			"variable_name": schema.StringAttribute{Required: true, Description: "Name of the module input variable.", Validators: []validator.String{stringvalidator.NoneOf("developer_portal_application", "developer_portal_add_on_definition", "developer_portal_add_on", "waypoint_application", "waypoint_add_on_definition", "waypoint_add_on")}},
			"options":       schema.ListAttribute{Optional: true, ElementType: types.StringType, Description: "Allowed values for this variable."},
			"user_editable": schema.BoolAttribute{Optional: true, Computed: true, Default: booldefault.StaticBool(false), Description: "Whether application developers may edit the value. Defaults to false."},
		}}},
	}}
}

func (r *resourceTFETDPTemplate) templates(org string) *devportal.OrganizationsItemTemplatesRequestBuilder {
	return r.config.ClientV2.API.DevPortal().Organizations().ByOrganization_name(org).Templates()
}

func (r *resourceTFETDPTemplate) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.Plan.Raw.IsNull() {
		return
	}

	var plan modelTFETDPTemplate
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
	if len(name) > 64 {
		return "", "", fmt.Errorf("template name %q in import identifier %q exceeds 64 characters; expected <organization>/<name>", name, identifier)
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

	r.saveWrittenTemplate(ctx, org, plan, result, &resp.State, &resp.Diagnostics)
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
			if _, listErr := r.templates(org).Get(ctx, nil); listErr == nil {
				resp.State.RemoveResource(ctx)
				return
			} else {
				resp.Diagnostics.AddError(
					"Error reading TDP template",
					fmt.Sprintf("Received 404 reading TDP template %q in organization %q, and TDP availability check failed: %s", lookupID, org, listErr),
				)
				return
			}
		}

		resp.Diagnostics.AddError(
			"Error reading TDP template",
			fmt.Sprintf("Could not read TDP template %q in organization %q: %s", lookupID, org, err),
		)
		return
	}

	model, diags := modelFromTDPTemplate(ctx, org, state, result)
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

	r.saveWrittenTemplate(ctx, org, plan, result, &resp.State, &resp.Diagnostics)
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
			if _, listErr := r.templates(org).Get(ctx, nil); listErr == nil {
				return
			} else {
				resp.Diagnostics.AddError(
					"Error deleting TDP template",
					fmt.Sprintf("Received 404 deleting TDP template %q in organization %q, and TDP availability check failed: %s", id, org, listErr),
				)
				return
			}
		}

		resp.Diagnostics.AddError(
			"Error deleting TDP template",
			fmt.Sprintf("Could not delete TDP template %q in organization %q: %s", id, org, err),
		)
	}
}

func (r *resourceTFETDPTemplate) saveWrittenTemplate(
	ctx context.Context,
	org string,
	prior modelTFETDPTemplate,
	result models.TdpTemplateEnvelopeable,
	state *tfsdk.State,
	diags *diag.Diagnostics,
) {
	if result == nil || result.GetData() == nil || result.GetData().GetId() == nil || *result.GetData().GetId() == "" {
		diags.AddError("Incomplete TDP template response", "The API response did not include a template ID.")
		return
	}

	if !completeTDPTemplate(result) {
		id := *result.GetData().GetId()
		fetched, err := r.templates(org).ByTemplate_id(id).Get(ctx, nil)
		if err != nil {
			diags.AddError(
				"Error reading TDP template after write",
				fmt.Sprintf("Could not read TDP template %q in organization %q: %s", id, org, err),
			)
			return
		}
		result = fetched
	}

	model, convertDiags := modelFromTDPTemplate(ctx, org, prior, result)
	diags.Append(convertDiags...)
	if diags.HasError() {
		return
	}

	diags.Append(state.Set(ctx, &model)...)
}

func completeTDPTemplate(result models.TdpTemplateEnvelopeable) bool {
	if result == nil || result.GetData() == nil || result.GetData().GetAttributes() == nil {
		return false
	}
	attrs := result.GetData().GetAttributes()
	return attrs.GetName() != nil &&
		attrs.GetSummary() != nil &&
		attrs.GetModuleSource() != nil &&
		attrs.GetModuleId() != nil
}

func newTDPTemplateCreateEnvelope(ctx context.Context, plan modelTFETDPTemplate) (models.TdpTemplateEnvelopeable, diag.Diagnostics) {
	var diags diag.Diagnostics

	attrs := models.NewTdpTemplates_attributes()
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
		varOpts, optDiags := tdpTemplateVariableOptionsToAPI(ctx, plan.VariableOptions, false)
		diags.Append(optDiags...)
		if diags.HasError() {
			return nil, diags
		}
		attrs.SetVariableOptions(varOpts)
	}

	return wrapTDPTemplateAttributes(attrs), diags
}

// newTDPTemplateUpdateEnvelope builds a partial PATCH payload containing only
// changed attributes. module_source is never included because TDP rejects it
// on template updates, and cleared optional fields are sent as empty values
// because Atlas drops nulls.
func newTDPTemplateUpdateEnvelope(ctx context.Context, state, plan modelTFETDPTemplate) (models.TdpTemplateEnvelopeable, diag.Diagnostics) {
	var diags diag.Diagnostics

	attrs := models.NewTdpTemplates_attributes()
	empty := ""

	if !plan.Name.Equal(state.Name) {
		attrs.SetName(plan.Name.ValueStringPointer())
	}
	if !plan.Summary.Equal(state.Summary) {
		attrs.SetSummary(plan.Summary.ValueStringPointer())
	}
	if !plan.Description.Equal(state.Description) {
		if !plan.Description.IsNull() && !plan.Description.IsUnknown() {
			attrs.SetDescription(plan.Description.ValueStringPointer())
		} else {
			attrs.SetDescription(&empty)
		}
	}
	if !plan.ReadmeTemplate.Equal(state.ReadmeTemplate) {
		if !plan.ReadmeTemplate.IsNull() && !plan.ReadmeTemplate.IsUnknown() {
			attrs.SetReadmeTemplate(plan.ReadmeTemplate.ValueStringPointer())
		} else {
			attrs.SetReadmeTemplate(&empty)
		}
	}
	if !plan.VariableOptions.Equal(state.VariableOptions) {
		if !plan.VariableOptions.IsNull() && !plan.VariableOptions.IsUnknown() {
			varOpts, optDiags := tdpTemplateVariableOptionsToAPI(ctx, plan.VariableOptions, true)
			diags.Append(optDiags...)
			if diags.HasError() {
				return nil, diags
			}
			attrs.SetVariableOptions(varOpts)
		} else {
			attrs.SetVariableOptions([]models.TdpTemplates_attributes_variableOptionsable{})
		}
	}

	return wrapTDPTemplateAttributes(attrs), diags
}

func wrapTDPTemplateAttributes(attrs models.TdpTemplates_attributesable) models.TdpTemplateEnvelopeable {
	resourceType := models.TDPTEMPLATES_TDPTEMPLATES_TYPE
	data := models.NewTdpTemplates()
	data.SetTypeEscaped(&resourceType)
	data.SetAttributes(attrs)

	envelope := models.NewTdpTemplateEnvelope()
	envelope.SetData(data)
	return envelope
}

func tdpTemplateVariableOptionsToAPI(
	ctx context.Context,
	set types.Set,
	includeEmptyOptions bool,
) ([]models.TdpTemplates_attributes_variableOptionsable, diag.Diagnostics) {
	var diags diag.Diagnostics
	var items []modelTDPVariableOption
	diags.Append(set.ElementsAs(ctx, &items, false)...)
	if diags.HasError() {
		return nil, diags
	}

	result := make([]models.TdpTemplates_attributes_variableOptionsable, 0, len(items))
	for _, item := range items {
		opt := models.NewTdpTemplates_attributes_variableOptions()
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

func modelFromTDPTemplate(
	ctx context.Context,
	org string,
	prior modelTFETDPTemplate,
	envelope models.TdpTemplateEnvelopeable,
) (modelTFETDPTemplate, diag.Diagnostics) {
	var diags diag.Diagnostics
	if envelope == nil || envelope.GetData() == nil {
		diags.AddError("Empty TDP template response", "The API response did not contain template data.")
		return modelTFETDPTemplate{}, diags
	}

	data := envelope.GetData()
	attrs := data.GetAttributes()
	if data.GetId() == nil || *data.GetId() == "" || attrs == nil {
		diags.AddError("Incomplete TDP template response", "The API response did not contain template attributes.")
		return modelTFETDPTemplate{}, diags
	}

	model := modelTFETDPTemplate{
		ID:             types.StringValue(*data.GetId()),
		Organization:   types.StringValue(org),
		Name:           types.StringPointerValue(attrs.GetName()),
		Summary:        types.StringPointerValue(attrs.GetSummary()),
		Description:    tdpTemplateOptionalString(attrs.GetDescription(), prior.Description),
		ModuleSource:   types.StringPointerValue(attrs.GetModuleSource()),
		ModuleID:       types.StringPointerValue(attrs.GetModuleId()),
		ReadmeTemplate: tdpTemplateOptionalString(attrs.GetReadmeTemplate(), prior.ReadmeTemplate),
		CreatedAt:      types.StringNull(),
		UpdatedAt:      types.StringNull(),
	}

	if createdAt := attrs.GetCreatedAt(); createdAt != nil {
		model.CreatedAt = timeStringOrNull(*createdAt)
	}
	if updatedAt := attrs.GetUpdatedAt(); updatedAt != nil {
		model.UpdatedAt = timeStringOrNull(*updatedAt)
	}

	varOpts, optDiags := tdpTemplateVariableOptionsFromAPI(ctx, attrs.GetVariableOptions(), prior.VariableOptions)
	diags.Append(optDiags...)
	if diags.HasError() {
		return modelTFETDPTemplate{}, diags
	}
	model.VariableOptions = varOpts

	return model, diags
}

func tdpTemplateOptionalString(remote *string, prior types.String) types.String {
	if remote == nil || *remote == "" {
		if !prior.IsNull() && !prior.IsUnknown() && prior.ValueString() == "" {
			return types.StringValue("")
		}
		return types.StringNull()
	}
	return types.StringValue(*remote)
}

func tdpTemplateVariableOptionsFromAPI(
	ctx context.Context,
	remote []models.TdpTemplates_attributes_variableOptionsable,
	prior types.Set,
) (types.Set, diag.Diagnostics) {
	var diags diag.Diagnostics

	priorByName := make(map[string]modelTDPVariableOption)
	if !prior.IsNull() && !prior.IsUnknown() {
		var priorItems []modelTDPVariableOption
		diags.Append(prior.ElementsAs(ctx, &priorItems, false)...)
		if diags.HasError() {
			return types.SetNull(tdpVariableOptionObjectType), diags
		}
		for _, item := range priorItems {
			priorByName[item.VariableName.ValueString()] = item
		}
	}

	if len(remote) == 0 {
		if prior.IsNull() || prior.IsUnknown() {
			return types.SetNull(tdpVariableOptionObjectType), diags
		}
		emptySet, setDiags := types.SetValue(tdpVariableOptionObjectType, []attr.Value{})
		diags.Append(setDiags...)
		return emptySet, diags
	}

	items := make([]modelTDPVariableOption, 0, len(remote))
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

		items = append(items, modelTDPVariableOption{
			VariableName: types.StringValue(varName),
			Options:      optionsList,
			UserEditable: types.BoolValue(userEditable),
		})
	}

	setVal, setDiags := types.SetValueFrom(ctx, tdpVariableOptionObjectType, items)
	diags.Append(setDiags...)
	return setVal, diags
}
