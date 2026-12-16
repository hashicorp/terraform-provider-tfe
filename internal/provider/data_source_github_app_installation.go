// Copyright IBM Corp. 2018, 2025
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"fmt"

	"github.com/hashicorp/go-tfe"
	"github.com/hashicorp/terraform-plugin-framework-validators/datasourcevalidator"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

var (
	_ datasource.DataSource                     = &dataSourceTFEGHAInstallation{}
	_ datasource.DataSourceWithConfigure        = &dataSourceTFEGHAInstallation{}
	_ datasource.DataSourceWithConfigValidators = &dataSourceTFEGHAInstallation{}
)

func NewGHAInstallationDataSource() datasource.DataSource {
	return &dataSourceTFEGHAInstallation{}
}

type dataSourceTFEGHAInstallation struct {
	config ConfiguredClient
}

type modelTFEGHAInstallationDataSource struct {
	ID             types.String `tfsdk:"id"`
	InstallationID types.Int64  `tfsdk:"installation_id"`
	Name           types.String `tfsdk:"name"`
}

func modelFromTFEGHAInstallation(ghai *tfe.GHAInstallation) modelTFEGHAInstallationDataSource {
	return modelTFEGHAInstallationDataSource{
		ID:             types.StringValue(valueOrZero(ghai.ID)),
		InstallationID: types.Int64Value(int64(valueOrZero(ghai.InstallationID))),
		Name:           types.StringValue(valueOrZero(ghai.Name)),
	}
}

// Metadata implements datasource.DataSource
func (d *dataSourceTFEGHAInstallation) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_github_app_installation"
}

// Schema implements datasource.DataSource
func (d *dataSourceTFEGHAInstallation) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	// installation_id and name are Optional only, not Computed, as in SDKv2,
	// even though Read fills in whichever one was not configured.
	resp.Schema = schema.Schema{
		Description: "Gets information about the Github App installation." +
			"\n\nAt least one of `installation_id` or `name` must be set.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description: "The internal ID of the Github Installation. This is different from the `installation_id`.",
				Computed:    true,
			},
			"installation_id": schema.Int64Attribute{
				Description: "ID of the Github Installation. The installation ID can be found in the URL slug when visiting the installation's configuration page, e.g `https://github.com/settings/installations/12345678`.",
				Optional:    true,
			},
			"name": schema.StringAttribute{
				Description: "Name of the Github user or organization account that installed the app.",
				Optional:    true,
			},
		},
	}
}

// ConfigValidators implements datasource.DataSourceWithConfigValidators
func (d *dataSourceTFEGHAInstallation) ConfigValidators(_ context.Context) []datasource.ConfigValidator {
	return []datasource.ConfigValidator{
		datasourcevalidator.AtLeastOneOf(
			path.MatchRoot("name"),
			path.MatchRoot("installation_id"),
		),
	}
}

// Configure implements datasource.DataSourceWithConfigure
func (d *dataSourceTFEGHAInstallation) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}

	client, ok := req.ProviderData.(ConfiguredClient)
	if !ok {
		resp.Diagnostics.AddError(
			"Unexpected Data Source Configure Type",
			fmt.Sprintf("Expected tfe.ConfiguredClient, got %T. This is a bug in the tfe provider, so please report it on GitHub.", req.ProviderData),
		)
		return
	}

	d.config = client
}

// Read implements datasource.DataSource
func (d *dataSourceTFEGHAInstallation) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data modelTFEGHAInstallationDataSource
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Null and zero values are both "unset", as with SDKv2's GetOk. The helper
	// treats "" and 0 as unset.
	name := data.Name.ValueString()
	installationID := int(data.InstallationID.ValueInt64())

	tflog.Debug(ctx, "Reading Github App installation")
	ghai, err := fetchGithubAppInstallationByNameOrGHID(ctx, d.config.Client, name, installationID)
	if err != nil {
		resp.Diagnostics.AddError("Error reading Github App installation", err.Error())
		return
	}

	data = modelFromTFEGHAInstallation(ghai)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}
