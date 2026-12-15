// Copyright IBM Corp. 2018, 2025
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"fmt"

	"github.com/hashicorp/go-tfe/v2/api/organizations"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

var (
	_ datasource.DataSource              = &dataSourceTFESSHKey{}
	_ datasource.DataSourceWithConfigure = &dataSourceTFESSHKey{}
)

func NewSSHKeyDataSource() datasource.DataSource {
	return &dataSourceTFESSHKey{}
}

type dataSourceTFESSHKey struct {
	config ConfiguredClient
}

type modelTFESSHKeyDataSource struct {
	ID           types.String `tfsdk:"id"`
	Name         types.String `tfsdk:"name"`
	Organization types.String `tfsdk:"organization"`
}

// Metadata implements datasource.DataSource
func (d *dataSourceTFESSHKey) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_ssh_key"
}

// Schema implements datasource.DataSource
func (d *dataSourceTFESSHKey) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Gets information on an SSH key.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description: "The ID of the SSH key.",
				Computed:    true,
			},
			"name": schema.StringAttribute{
				Description: "Name of the SSH key.",
				Required:    true,
			},
			// Optional only, not Computed: SDKv2 never wrote the provider default
			// organization back to state, so neither does this.
			"organization": schema.StringAttribute{
				Description: "Name of the organization. If omitted, organization must be defined in the provider config.",
				Optional:    true,
			},
		},
	}
}

// Configure implements datasource.DataSourceWithConfigure
func (d *dataSourceTFESSHKey) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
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

// sshKeyDataSourceOrganization returns the configured organization, falling
// back to the provider's. SDKv2's GetOk treated an empty string as unset, so an
// empty organization also falls back to the provider's.
func sshKeyDataSourceOrganization(configured types.String, providerOrganization string) (string, error) {
	if organization := configured.ValueString(); organization != "" {
		return organization, nil
	}
	if providerOrganization == "" {
		return "", errMissingOrganization
	}
	return providerOrganization, nil
}

// Read implements datasource.DataSource
func (d *dataSourceTFESSHKey) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data modelTFESSHKeyDataSource
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	name := data.Name.ValueString()

	organization, err := sshKeyDataSourceOrganization(data.Organization, d.config.Organization)
	if err != nil {
		resp.Diagnostics.AddAttributeError(
			path.Root("organization"),
			"No organization was specified on the resource or provider",
			err.Error(),
		)
		return
	}

	pageSize := int32(100)
	queryParams := &organizations.ItemSshKeysRequestBuilderGetQueryParameters{
		Pagesize: &pageSize,
	}

	tflog.Debug(ctx, "Reading SSH key", map[string]any{"organization": organization, "name": name})
	for {
		l, err := d.config.ClientV2.API.Organizations().ByOrganization_name(organization).SshKeys().Get(ctx, withQueryParams(queryParams))
		if err != nil {
			resp.Diagnostics.AddError("Error reading SSH key", fmt.Sprintf("Error retrieving SSH keys: %s", err))
			return
		}

		for _, k := range l.GetData() {
			if attributes := k.GetAttributes(); attributes != nil && valueOrZero(attributes.GetName()) == name {
				data.ID = types.StringValue(valueOrZero(k.GetId()))
				resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
				return
			}
		}

		// Exit the loop when we've seen all pages.
		nextPage := nextPageFromMeta(l.GetMeta())
		if nextPage == nil {
			break
		}

		queryParams.Pagenumber = nextPage
	}

	resp.Diagnostics.AddError(
		"Error reading SSH key",
		fmt.Sprintf("could not find SSH key %s/%s", organization, name),
	)
}
