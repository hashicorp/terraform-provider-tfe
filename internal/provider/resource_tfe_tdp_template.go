// Copyright IBM Corp. 2018, 2026
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"fmt"
	"regexp"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ resource.Resource              = (*resourceTFETDPTemplate)(nil)
	_ resource.ResourceWithConfigure = (*resourceTFETDPTemplate)(nil)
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

func (r *resourceTFETDPTemplate) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	resp.Diagnostics.AddError("TDP template Create is not implemented", "This resource currently provides its schema only.")
}

func (r *resourceTFETDPTemplate) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	resp.Diagnostics.AddError("TDP template Update is not implemented", "This resource currently provides its schema only.")
}

func (r *resourceTFETDPTemplate) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	resp.Diagnostics.AddError("TDP template Read is not implemented", "This resource currently provides its schema only.")
}

func (r *resourceTFETDPTemplate) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	resp.Diagnostics.AddError("TDP template Delete is not implemented", "This resource currently provides its schema only.")
}
