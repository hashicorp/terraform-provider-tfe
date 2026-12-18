// Copyright IBM Corp. 2018, 2025
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"fmt"
	"time"

	"github.com/hashicorp/go-tfe"
	"github.com/hashicorp/terraform-plugin-framework-validators/datasourcevalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

var (
	_ datasource.DataSource                     = &dataSourceTFEOAuthClient{}
	_ datasource.DataSourceWithConfigure        = &dataSourceTFEOAuthClient{}
	_ datasource.DataSourceWithConfigValidators = &dataSourceTFEOAuthClient{}
)

func NewOauthClientDataSource() datasource.DataSource {
	return &dataSourceTFEOAuthClient{}
}

type dataSourceTFEOAuthClient struct {
	config ConfiguredClient
}

type modelTFEOAuthClientDataSource struct {
	ID                         types.String `tfsdk:"id"`
	OAuthClientID              types.String `tfsdk:"oauth_client_id"`
	Organization               types.String `tfsdk:"organization"`
	Name                       types.String `tfsdk:"name"`
	ServiceProvider            types.String `tfsdk:"service_provider"`
	ServiceProviderDisplayName types.String `tfsdk:"service_provider_display_name"`
	APIUrl                     types.String `tfsdk:"api_url"`
	ADOOrgName                 types.String `tfsdk:"ado_org_name"`
	CallbackURL                types.String `tfsdk:"callback_url"`
	CreatedAt                  types.String `tfsdk:"created_at"`
	HTTPUrl                    types.String `tfsdk:"http_url"`
	OAuthTokenID               types.String `tfsdk:"oauth_token_id"`
	OrganizationScoped         types.Bool   `tfsdk:"organization_scoped"`
	ProjectIDs                 types.Set    `tfsdk:"project_ids"`
}

func (d *dataSourceTFEOAuthClient) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_oauth_client"
}

func (d *dataSourceTFEOAuthClient) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Gets information about an OAuth client.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description: "The OAuth client ID. This will match `oauth_client_id`.",
				Computed:    true,
			},
			"oauth_client_id": schema.StringAttribute{
				Description: "ID of the OAuth client.",
				Optional:    true,
			},
			"organization": schema.StringAttribute{
				Description: "The name of the organization in which to search.",
				Optional:    true,
			},
			// name, service_provider and oauth_client_id are Optional only, not
			// Computed, as in SDKv2, even though Read fills them in.
			"name": schema.StringAttribute{
				Description: "Name of the OAuth client (may be `null`).",
				Optional:    true,
				Validators: []validator.String{
					// SDKv2 RequiredWith: one-directional, and the provider's
					// default organization does not satisfy it.
					stringvalidator.AlsoRequires(path.MatchRoot("organization")),
				},
			},
			"service_provider": schema.StringAttribute{
				Description: "The API identifier of the OAuth service provider. If set, must be one of: `ado_server`, `ado_services`, `bitbucket_data_center`,  `bitbucket_hosted`, `bitbucket_server`(deprecated), `github`, `github_enterprise`, `gitlab_hosted`, `gitlab_community_edition`, or `gitlab_enterprise_edition`.",
				Optional:    true,
				Validators: []validator.String{
					stringvalidator.AlsoRequires(path.MatchRoot("organization")),
					stringvalidator.OneOf(
						string(tfe.ServiceProviderAzureDevOpsServer),
						string(tfe.ServiceProviderAzureDevOpsServices),
						string(tfe.ServiceProviderBitbucket),
						string(tfe.ServiceProviderBitbucketDataCenter),
						string(tfe.ServiceProviderBitbucketServer),
						string(tfe.ServiceProviderBitbucketServerLegacy),
						string(tfe.ServiceProviderGithub),
						string(tfe.ServiceProviderGithubEE),
						string(tfe.ServiceProviderGitlab),
						string(tfe.ServiceProviderGitlabCE),
						string(tfe.ServiceProviderGitlabEE),
					),
				},
			},
			"service_provider_display_name": schema.StringAttribute{
				Description: "The display name of the OAuth service provider.",
				Computed:    true,
			},
			"api_url": schema.StringAttribute{
				Description: "The client's API URL.",
				Computed:    true,
			},
			"ado_org_name": schema.StringAttribute{
				Description: "The Azure DevOps organization name for connections using an organization-scoped personal access token.",
				Computed:    true,
			},
			"callback_url": schema.StringAttribute{
				Description: "OAuth callback URL to provide to the OAuth service provider.",
				Computed:    true,
			},
			"created_at": schema.StringAttribute{
				Description: "The date and time this OAuth client was created in RFC3339 format.",
				Computed:    true,
			},
			"http_url": schema.StringAttribute{
				Description: "The client's HTTP URL.",
				Computed:    true,
			},
			"oauth_token_id": schema.StringAttribute{
				Description: "The ID of the OAuth token associated with the OAuth client.",
				Computed:    true,
			},
			"organization_scoped": schema.BoolAttribute{
				Description: "Whether or not the OAuth client is scoped to all workspaces and projects in the organization.",
				Computed:    true,
			},
			"project_ids": schema.SetAttribute{
				Description: "IDs of the projects that use the oauth client.",
				ElementType: types.StringType,
				Computed:    true,
			},
		},
	}
}

// ConfigValidators implements datasource.DataSourceWithConfigValidators
func (d *dataSourceTFEOAuthClient) ConfigValidators(_ context.Context) []datasource.ConfigValidator {
	return []datasource.ConfigValidator{
		datasourcevalidator.AtLeastOneOf(
			path.MatchRoot("oauth_client_id"),
			path.MatchRoot("name"),
			path.MatchRoot("service_provider"),
		),
	}
}

func (d *dataSourceTFEOAuthClient) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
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

// oauthClientDataSourceOrganization returns the configured organization,
// falling back to the provider's. SDKv2's GetOk treated an empty string as
// unset, so an empty organization also falls back to the provider's.
func oauthClientDataSourceOrganization(configured types.String, providerOrganization string) (string, error) {
	if organization := configured.ValueString(); organization != "" {
		return organization, nil
	}
	if providerOrganization == "" {
		return "", errMissingOrganization
	}
	return providerOrganization, nil
}

// modelFromTFEOAuthClient builds the state for a found OAuth client. `current`
// is the configuration: organization is never written by Read, and name keeps
// its configured value when the API has none, as with SDKv2.
func modelFromTFEOAuthClient(ctx context.Context, oc *tfe.OAuthClient, adoOrgName string, current modelTFEOAuthClientDataSource) (modelTFEOAuthClientDataSource, diag.Diagnostics) {
	var diags diag.Diagnostics

	oauthTokenID := ""
	switch len(oc.OAuthTokens) {
	case 0:
	case 1:
		oauthTokenID = oc.OAuthTokens[0].ID
	default:
		diags.AddError("Error reading OAuth client", fmt.Sprintf("unexpected number of OAuth tokens: %d", len(oc.OAuthTokens)))
		return current, diags
	}

	// Always a non-nil slice so the set is empty, not null, as with SDKv2.
	projectIDs := make([]string, 0, len(oc.Projects))
	for _, project := range oc.Projects {
		projectIDs = append(projectIDs, project.ID)
	}
	projectIDSet, setDiags := types.SetValueFrom(ctx, types.StringType, projectIDs)
	diags.Append(setDiags...)

	name := current.Name
	if oc.Name != nil {
		name = types.StringValue(*oc.Name)
	}

	return modelTFEOAuthClientDataSource{
		ID:                         types.StringValue(oc.ID),
		OAuthClientID:              types.StringValue(oc.ID),
		Organization:               current.Organization,
		Name:                       name,
		ServiceProvider:            types.StringValue(string(oc.ServiceProvider)),
		ServiceProviderDisplayName: types.StringValue(oc.ServiceProviderName),
		APIUrl:                     types.StringValue(oc.APIURL),
		ADOOrgName:                 types.StringValue(adoOrgName),
		CallbackURL:                types.StringValue(oc.CallbackURL),
		CreatedAt:                  types.StringValue(oc.CreatedAt.Format(time.RFC3339)),
		HTTPUrl:                    types.StringValue(oc.HTTPURL),
		OAuthTokenID:               types.StringValue(oauthTokenID),
		OrganizationScoped:         types.BoolValue(valueOrZero(oc.OrganizationScoped)),
		ProjectIDs:                 projectIDSet,
	}, diags
}

// Read implements datasource.DataSource
func (d *dataSourceTFEOAuthClient) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data modelTFEOAuthClientDataSource
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	var oc *tfe.OAuthClient
	var err error

	// An empty string is treated as unset, as with SDKv2's GetOk.
	if oauthClientID := data.OAuthClientID.ValueString(); oauthClientID != "" {
		tflog.Debug(ctx, "Reading OAuth client by ID")
		oc, err = d.config.Client.OAuthClients.Read(ctx, oauthClientID)
		if err != nil {
			resp.Diagnostics.AddError("Error reading OAuth client", fmt.Sprintf("Error retrieving OAuth client: %s", err))
			return
		}
	} else {
		// search by name or service provider within a specific organization instead
		organization, err := oauthClientDataSourceOrganization(data.Organization, d.config.Organization)
		if err != nil {
			resp.Diagnostics.AddAttributeError(
				path.Root("organization"),
				"No organization was specified on the resource or provider",
				err.Error(),
			)
			return
		}

		tflog.Debug(ctx, "Searching for OAuth client", map[string]any{"organization": organization})
		oc, err = fetchOAuthClientByNameOrServiceProvider(
			ctx,
			d.config.Client,
			organization,
			data.Name.ValueString(),
			tfe.ServiceProviderType(data.ServiceProvider.ValueString()),
		)
		if err != nil {
			resp.Diagnostics.AddError("Error reading OAuth client", err.Error())
			return
		}
	}

	var adoOrgName string
	if oc.ServiceProvider == tfe.ServiceProviderAzureDevOpsServices {
		adoOrgName, err = readOAuthClientADOOrgName(d.config, oc.ID)
		if err != nil {
			resp.Diagnostics.AddError("Error reading OAuth client", err.Error())
			return
		}
	}

	model, diags := modelFromTFEOAuthClient(ctx, oc, adoOrgName, data)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &model)...)
}
