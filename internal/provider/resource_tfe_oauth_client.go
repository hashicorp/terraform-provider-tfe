// Copyright IBM Corp. 2018, 2025
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"errors"
	"fmt"
	"regexp"

	tfe "github.com/hashicorp/go-tfe"
	"github.com/hashicorp/go-tfe/v2/api/models"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"

	"github.com/hashicorp/terraform-provider-tfe/internal/provider/validators"
)

var (
	_ resource.Resource               = &resourceTFEOAuthClient{}
	_ resource.ResourceWithConfigure  = &resourceTFEOAuthClient{}
	_ resource.ResourceWithModifyPlan = &resourceTFEOAuthClient{}
)

func NewOAuthClientResource() resource.Resource {
	return &resourceTFEOAuthClient{}
}

type resourceTFEOAuthClient struct {
	config ConfiguredClient
}

type modelTFEOAuthClient struct {
	ID                 types.String `tfsdk:"id"`
	Name               types.String `tfsdk:"name"`
	Organization       types.String `tfsdk:"organization"`
	APIUrl             types.String `tfsdk:"api_url"`
	HTTPUrl            types.String `tfsdk:"http_url"`
	Key                types.String `tfsdk:"key"`
	OAuthToken         types.String `tfsdk:"oauth_token"`
	ADOOrgName         types.String `tfsdk:"ado_org_name"`
	PrivateKey         types.String `tfsdk:"private_key"`
	Secret             types.String `tfsdk:"secret"`
	RSAPublicKey       types.String `tfsdk:"rsa_public_key"`
	ServiceProvider    types.String `tfsdk:"service_provider"`
	OAuthTokenID       types.String `tfsdk:"oauth_token_id"`
	AgentPoolID        types.String `tfsdk:"agent_pool_id"`
	OrganizationScoped types.Bool   `tfsdk:"organization_scoped"`
}

// Metadata implements resource.Resource
func (r *resourceTFEOAuthClient) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_oauth_client"
}

// Schema implements resource.Resource
func (r *resourceTFEOAuthClient) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manages an OAuth client, which represents the connection between an organization and a VCS provider.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description: "The ID of the OAuth client.",
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"name": schema.StringAttribute{
				Description: "Display name for the OAuth Client. Defaults to the `service_provider` if not supplied.",
				Optional:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"organization": schema.StringAttribute{
				Description: "Name of the organization. If omitted, organization must be defined in the provider config.",
				Optional:    true,
				Computed:    true,
				Validators: []validator.String{
					validators.OrganizationNotEmpty(),
				},
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
					stringplanmodifier.RequiresReplace(),
				},
			},
			"api_url": schema.StringAttribute{
				Description: "The base URL of your VCS provider's API (e.g. https://api.github.com or https://ghe.example.com/api/v3).",
				Required:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"http_url": schema.StringAttribute{
				Description: "The homepage of your VCS provider (e.g. https://github.com or https://ghe.example.com).",
				Required:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"key": schema.StringAttribute{
				Description: "The OAuth Client key. Can refer to a Consumer Key, Application Key, or another type of client key for the VCS provider.",
				Optional:    true,
				Sensitive:   true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"oauth_token": schema.StringAttribute{
				Description: "The token string you were given by your VCS provider, e.g. `ghp_xxxxxxxxxxxxxxx` for a GitHub personal access token. For more information on how to generate this token string for your VCS provider, see the [Create an OAuth Client](https://developer.hashicorp.com/terraform/cloud-docs/api-docs/oauth-clients#create-an-oauth-client) documentation.",
				Optional:    true,
				Sensitive:   true,
			},
			"ado_org_name": schema.StringAttribute{
				Description: "The Azure DevOps organization name for connections using an organization-scoped personal access token. Only valid for `ado_services`. Leave blank when using a globally-scoped personal access token.",
				Optional:    true,
				Computed:    true,
				Validators: []validator.String{
					stringvalidator.RegexMatches(
						regexp.MustCompile(`^$|^[A-Za-z0-9](?:[A-Za-z0-9-]{0,48}[A-Za-z0-9])?$`),
						"must be 50 characters or fewer, start and end with a letter or number, and contain only letters, numbers, and hyphens",
					),
				},
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"private_key": schema.StringAttribute{
				Description: "The text of the private key associated with your Azure DevOps Server account. Required for `ado_server`.",
				Optional:    true,
				Sensitive:   true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"secret": schema.StringAttribute{
				Description: "The OAuth Client secret, used for Bitbucket Data Center. This secret is the text of the SSH private key associated with your Bitbucket Data Center Application Link. Required for `bitbucket_data_center`.",
				Optional:    true,
				Sensitive:   true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"rsa_public_key": schema.StringAttribute{
				Description: "The text of the SSH public key associated with your Bitbucket Data Center Application Link. Required for Bitbucket Data Center in conjunction with the secret. Not used for any other providers.",
				Optional:    true,
				Validators: []validator.String{
					// this field is only for BitBucket Data Center, and requires these other
					stringvalidator.AlsoRequires(path.MatchRoot("secret"), path.MatchRoot("key")),
				},
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"service_provider": schema.StringAttribute{
				Description: "The VCS provider being connected with. Valid options are `ado_server`, `ado_services`, `bitbucket_data_center`, `bitbucket_hosted`, `bitbucket_server`(deprecated), `github`, `github_enterprise`, `gitlab_hosted`, `gitlab_community_edition`, or `gitlab_enterprise_edition`.",
				Required:    true,
				Validators: []validator.String{
					stringvalidator.OneOf(
						string(tfe.ServiceProviderAzureDevOpsServer),
						string(tfe.ServiceProviderAzureDevOpsServices),
						string(tfe.ServiceProviderBitbucket),
						string(tfe.ServiceProviderBitbucketServer),
						string(tfe.ServiceProviderBitbucketDataCenter),
						string(tfe.ServiceProviderGithub),
						string(tfe.ServiceProviderGithubEE),
						string(tfe.ServiceProviderGitlab),
						string(tfe.ServiceProviderGitlabCE),
						string(tfe.ServiceProviderGitlabEE),
					),
				},
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"oauth_token_id": schema.StringAttribute{
				Description: "The ID of the OAuth token associated with the OAuth client.",
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			// agent_pool_id is never sent on update and never written by read, as
			// in SDKv2: the configured value is simply kept in state.
			"agent_pool_id": schema.StringAttribute{
				Description: "An existing agent pool ID within the organization that has Private VCS support enabled.",
				Optional:    true,
				Computed:    true,
			},
			"organization_scoped": schema.BoolAttribute{
				Description: "Whether or not the OAuth client is scoped to all projects and workspaces in the organization. Defaults to `true`.",
				Optional:    true,
				Computed:    true,
				Default:     booldefault.StaticBool(true),
			},
		},
	}
}

// Configure implements resource.ResourceWithConfigure
func (r *resourceTFEOAuthClient) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	// Early exit if provider is unconfigured (i.e. we're only validating config or something)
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

// ModifyPlan implements resource.ResourceWithModifyPlan
func (r *resourceTFEOAuthClient) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	modifyPlanForDefaultOrganizationChange(ctx, r.config.Organization, req.State, req.Config, req.Plan, resp)
}

// oauthClientTokenID returns the ID of the client's single OAuth token, or ""
// if it has none.
func oauthClientTokenID(oc *tfe.OAuthClient) (string, error) {
	switch len(oc.OAuthTokens) {
	case 0:
		return "", nil
	case 1:
		return oc.OAuthTokens[0].ID, nil
	default:
		return "", fmt.Errorf("unexpected number of OAuth tokens: %d", len(oc.OAuthTokens))
	}
}

// applyOAuthClientToModel writes what the API returns into the model, as the
// SDKv2 Read did. It deliberately leaves alone name, key, oauth_token,
// private_key, secret, rsa_public_key and agent_pool_id, which the API does not
// return.
func applyOAuthClientToModel(m *modelTFEOAuthClient, oc *tfe.OAuthClient, adoOrgName string) error {
	tokenID, err := oauthClientTokenID(oc)
	if err != nil {
		return err
	}

	if oc.Organization != nil {
		m.Organization = types.StringValue(oc.Organization.Name)
	}
	m.APIUrl = types.StringValue(oc.APIURL)
	m.HTTPUrl = types.StringValue(oc.HTTPURL)
	m.ServiceProvider = types.StringValue(string(oc.ServiceProvider))
	if oc.OrganizationScoped != nil {
		m.OrganizationScoped = types.BoolValue(*oc.OrganizationScoped)
	}
	m.ADOOrgName = types.StringValue(adoOrgName)
	m.OAuthTokenID = types.StringValue(tokenID)
	return nil
}

// readOAuthClient fetches the OAuth client and, for Azure DevOps Services, its
// organization name.
func (r *resourceTFEOAuthClient) readOAuthClient(ctx context.Context, id string) (*tfe.OAuthClient, string, error) {
	oc, err := r.config.Client.OAuthClients.Read(ctx, id)
	if err != nil {
		return nil, "", err
	}

	var adoOrgName string
	if oc.ServiceProvider == tfe.ServiceProviderAzureDevOpsServices {
		adoOrgName, err = readOAuthClientADOOrgName(r.config, id)
		if err != nil {
			return nil, "", err
		}
	}
	return oc, adoOrgName, nil
}

// createWithADOOrgName creates the OAuth client through the v2 API, which is
// needed to send ado_org_name.
func (r *resourceTFEOAuthClient) createWithADOOrgName(ctx context.Context, organization string, plan modelTFEOAuthClient) (string, error) {
	tflog.Debug(ctx, "Creating an OAuth client with an Azure DevOps organization name", map[string]any{"organization": organization})
	env, err := r.config.ClientV2.API.Organizations().ByOrganization_name(organization).OauthClients().Post(ctx, newADOServiceOAuthClientEnvelope(plan, true), nil)
	if err != nil {
		return "", fmt.Errorf("Error creating OAuth client for organization %s: %s", organization, err.Error())
	}
	if env == nil || env.GetData() == nil || env.GetData().GetId() == nil {
		return "", fmt.Errorf("Error creating OAuth client for organization %s: API returned no data", organization)
	}
	return *env.GetData().GetId(), nil
}

// createLegacy creates the OAuth client through the v1 API. It returns the new
// client's ID and the ID of its OAuth token, if any.
func (r *resourceTFEOAuthClient) createLegacy(ctx context.Context, organization string, serviceProvider tfe.ServiceProviderType, plan modelTFEOAuthClient) (string, string, error) {
	// The tfe.OAuthClientCreateOptions has omitempty for these values, so if it
	// is empty, then it will be ignored in the create request
	options := tfe.OAuthClientCreateOptions{
		Name:               tfe.String(plan.Name.ValueString()),
		APIURL:             tfe.String(plan.APIUrl.ValueString()),
		HTTPURL:            tfe.String(plan.HTTPUrl.ValueString()),
		OAuthToken:         tfe.String(plan.OAuthToken.ValueString()),
		Key:                tfe.String(plan.Key.ValueString()),
		ServiceProvider:    tfe.ServiceProvider(serviceProvider),
		OrganizationScoped: tfe.Bool(plan.OrganizationScoped.ValueBool()),
	}

	if serviceProvider == tfe.ServiceProviderAzureDevOpsServer {
		options.PrivateKey = tfe.String(plan.PrivateKey.ValueString())
	}
	if serviceProvider == tfe.ServiceProviderBitbucketServer || serviceProvider == tfe.ServiceProviderBitbucketDataCenter {
		options.RSAPublicKey = tfe.String(plan.RSAPublicKey.ValueString())
		options.Secret = tfe.String(plan.Secret.ValueString())
	}
	if serviceProvider == tfe.ServiceProviderBitbucket {
		options.Secret = tfe.String(plan.Secret.ValueString())
	}
	if agentPoolID := plan.AgentPoolID.ValueString(); agentPoolID != "" {
		options.AgentPool = &tfe.AgentPool{ID: agentPoolID}
	}

	tflog.Debug(ctx, "Creating an OAuth client", map[string]any{"organization": organization})
	oc, err := r.config.Client.OAuthClients.Create(ctx, organization, options)
	if err != nil {
		return "", "", fmt.Errorf("Error creating OAuth client for organization %s: %w", organization, err)
	}

	var tokenID string
	if len(oc.OAuthTokens) > 0 {
		tokenID = oc.OAuthTokens[0].ID
	}
	return oc.ID, tokenID, nil
}

// resolveUnknownComputed fills in computed values that are still unknown in
// the model from the API. With the plan modifiers none should be, so this is a
// safeguard.
func (r *resourceTFEOAuthClient) resolveUnknownComputed(ctx context.Context, id string, m *modelTFEOAuthClient) error {
	if !m.Organization.IsUnknown() && !m.ADOOrgName.IsUnknown() && !m.OAuthTokenID.IsUnknown() {
		return nil
	}

	oc, adoOrgName, err := r.readOAuthClient(ctx, id)
	if err != nil {
		return err
	}
	tokenID, err := oauthClientTokenID(oc)
	if err != nil {
		return err
	}
	if m.Organization.IsUnknown() && oc.Organization != nil {
		m.Organization = types.StringValue(oc.Organization.Name)
	}
	if m.ADOOrgName.IsUnknown() {
		m.ADOOrgName = types.StringValue(adoOrgName)
	}
	if m.OAuthTokenID.IsUnknown() {
		m.OAuthTokenID = types.StringValue(tokenID)
	}
	return nil
}

// Create implements resource.Resource
func (r *resourceTFEOAuthClient) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan modelTFEOAuthClient
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Get the organization and provider.
	var organization string
	resp.Diagnostics.Append(r.config.dataOrDefaultOrganization(ctx, req.Plan, &organization)...)
	if resp.Diagnostics.HasError() {
		return
	}
	serviceProvider := tfe.ServiceProviderType(plan.ServiceProvider.ValueString())
	privateKey := plan.PrivateKey.ValueString()
	adoOrgName := plan.ADOOrgName.ValueString()

	if serviceProvider == tfe.ServiceProviderAzureDevOpsServer && privateKey == "" {
		resp.Diagnostics.AddError("Error creating OAuth client", fmt.Sprintf("private_key is required for service_provider %s", serviceProvider))
		return
	}
	if adoOrgName != "" && serviceProvider != tfe.ServiceProviderAzureDevOpsServices {
		resp.Diagnostics.AddError("Error creating OAuth client", fmt.Sprintf("ado_org_name is only valid for service_provider %s", tfe.ServiceProviderAzureDevOpsServices))
		return
	}

	var id, tokenID string
	var err error
	if adoOrgName != "" {
		id, err = r.createWithADOOrgName(ctx, organization, plan)
	} else {
		id, tokenID, err = r.createLegacy(ctx, organization, serviceProvider, plan)
	}
	if err != nil {
		resp.Diagnostics.AddError("Error creating OAuth client", err.Error())
		return
	}

	// Save the client in state right away, as SDKv2 did with SetId, so that it is
	// tracked (tainted) if reading it back fails. Values the API owns are
	// resolved from the plan and the create response first, and refined below.
	organizationUnknown := plan.Organization.IsUnknown()
	adoOrgNameUnknown := plan.ADOOrgName.IsUnknown()

	state := plan
	state.ID = types.StringValue(id)
	state.OAuthTokenID = types.StringValue(tokenID)
	if state.AgentPoolID.IsUnknown() {
		state.AgentPoolID = types.StringNull()
	}
	if organizationUnknown {
		state.Organization = types.StringValue(organization)
	}
	if adoOrgNameUnknown {
		state.ADOOrgName = types.StringValue("")
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	oc, readADOOrgName, err := r.readOAuthClient(ctx, id)
	if err != nil {
		resp.Diagnostics.AddError("Error reading OAuth client", err.Error())
		return
	}
	readTokenID, err := oauthClientTokenID(oc)
	if err != nil {
		resp.Diagnostics.AddError("Error reading OAuth client", err.Error())
		return
	}

	// Only values that were unknown in the plan may differ from it.
	if organizationUnknown && oc.Organization != nil {
		state.Organization = types.StringValue(oc.Organization.Name)
	}
	if adoOrgNameUnknown {
		state.ADOOrgName = types.StringValue(readADOOrgName)
	}
	state.OAuthTokenID = types.StringValue(readTokenID)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// Read implements resource.Resource
func (r *resourceTFEOAuthClient) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state modelTFEOAuthClient
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	id := state.ID.ValueString()
	tflog.Debug(ctx, "Reading OAuth client", map[string]any{"id": id})
	oc, adoOrgName, err := r.readOAuthClient(ctx, id)
	if err != nil {
		if errors.Is(err, tfe.ErrResourceNotFound) {
			tflog.Debug(ctx, "OAuth client no longer exists", map[string]any{"id": id})
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Error reading OAuth client", err.Error())
		return
	}

	if err := applyOAuthClientToModel(&state, oc, adoOrgName); err != nil {
		resp.Diagnostics.AddError("Error reading OAuth client", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// Update implements resource.Resource
func (r *resourceTFEOAuthClient) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state modelTFEOAuthClient
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	plan.ID = state.ID
	id := state.ID.ValueString()

	var configuredADOOrgName types.String
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("ado_org_name"), &configuredADOOrgName)...)
	if resp.Diagnostics.HasError() {
		return
	}
	adoOrgNameConfiguredEmpty := !configuredADOOrgName.IsNull() && !configuredADOOrgName.IsUnknown() && configuredADOOrgName.ValueString() == ""

	serviceProvider := tfe.ServiceProviderType(plan.ServiceProvider.ValueString())
	if !plan.ADOOrgName.Equal(state.ADOOrgName) ||
		(serviceProvider == tfe.ServiceProviderAzureDevOpsServices && adoOrgNameConfiguredEmpty) {
		if plan.ADOOrgName.ValueString() != "" && serviceProvider != tfe.ServiceProviderAzureDevOpsServices {
			resp.Diagnostics.AddError("Error updating OAuth client", fmt.Sprintf("ado_org_name is only valid for service_provider %s", tfe.ServiceProviderAzureDevOpsServices))
			return
		}

		tflog.Debug(ctx, "Updating an OAuth client with an Azure DevOps organization name", map[string]any{"id": id})
		_, err := r.config.ClientV2.API.OauthClients().ByOauth_client_id(id).Patch(ctx, newADOServiceOAuthClientEnvelope(plan, false), nil)
		if err != nil {
			resp.Diagnostics.AddError("Error updating OAuth client", fmt.Sprintf("Error updating OAuth client %s: %s", id, err.Error()))
			return
		}
	} else {
		options := tfe.OAuthClientUpdateOptions{
			OrganizationScoped: tfe.Bool(plan.OrganizationScoped.ValueBool()),
			OAuthToken:         tfe.String(plan.OAuthToken.ValueString()),
		}

		tflog.Debug(ctx, "Updating an OAuth client", map[string]any{"id": id})
		if _, err := r.config.Client.OAuthClients.Update(ctx, id, options); err != nil {
			resp.Diagnostics.AddError("Error updating OAuth client", fmt.Sprintf("Error updating OAuth client %s: %s", id, err))
			return
		}
	}

	// agent_pool_id is never sent, so it keeps its previous value when not
	// configured (SDKv2 behavior).
	if plan.AgentPoolID.IsUnknown() {
		plan.AgentPoolID = state.AgentPoolID
	}

	if err := r.resolveUnknownComputed(ctx, id, &plan); err != nil {
		resp.Diagnostics.AddError("Error reading OAuth client", err.Error())
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

// Delete implements resource.Resource
func (r *resourceTFEOAuthClient) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state modelTFEOAuthClient
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	id := state.ID.ValueString()
	tflog.Debug(ctx, "Deleting OAuth client", map[string]any{"id": id})
	if err := r.config.Client.OAuthClients.Delete(ctx, id); err != nil {
		if errors.Is(err, tfe.ErrResourceNotFound) {
			return
		}
		resp.Diagnostics.AddError("Error deleting OAuth client", fmt.Sprintf("Error deleting OAuth client %s: %s", id, err))
	}
}

// newADOServiceOAuthClientEnvelope builds the v2 request body. For an update,
// an empty ado_org_name is sent as null to clear it.
func newADOServiceOAuthClientEnvelope(m modelTFEOAuthClient, create bool) models.OauthClientsEnvelopeable {
	attrs := models.NewOauthClients_attributes()
	adoOrgName := m.ADOOrgName.ValueString()
	if adoOrgName != "" {
		attrs.SetAdoOrgName(&adoOrgName)
	} else if !create {
		attrs.GetAdditionalData()["ado-org-name"] = nil
	}
	attrs.SetOrganizationScoped(ptr(m.OrganizationScoped.ValueBool()))
	// Omit the write-only token when it is unavailable, such as after import.
	if oauthToken := m.OAuthToken.ValueString(); oauthToken != "" {
		attrs.GetAdditionalData()["oauth-token-string"] = oauthToken
	}

	client := models.NewOauthClients()
	clientType := models.OAUTHCLIENTS_OAUTHCLIENTS_TYPE
	client.SetTypeEscaped(&clientType)
	client.SetAttributes(attrs)

	if create {
		setADOServiceOAuthClientCreateFields(m, attrs, client)
	} else {
		client.SetId(ptr(m.ID.ValueString()))
	}

	envelope := models.NewOauthClientsEnvelope()
	envelope.SetData(client)
	return envelope
}

func setADOServiceOAuthClientCreateFields(m modelTFEOAuthClient, attrs models.OauthClients_attributesable, client models.OauthClientsable) {
	attrs.SetName(ptr(m.Name.ValueString()))
	attrs.SetApiUrl(ptr(m.APIUrl.ValueString()))
	attrs.SetHttpUrl(ptr(m.HTTPUrl.ValueString()))
	attrs.SetKey(ptr(m.Key.ValueString()))
	attrs.SetServiceProvider(ptr(m.ServiceProvider.ValueString()))

	if agentPoolID := m.AgentPoolID.ValueString(); agentPoolID != "" {
		agentPoolData := models.NewAgentPoolsHasOne_data()
		agentPoolData.SetId(&agentPoolID)
		agentPoolType := models.AGENTPOOLS_AGENTPOOLSIDENTIFIER_TYPE
		agentPoolData.SetTypeEscaped(&agentPoolType)

		agentPool := models.NewAgentPoolsHasOne()
		agentPool.SetData(agentPoolData)
		relationships := models.NewOauthClients_relationships()
		relationships.SetAgentPool(agentPool)
		client.SetRelationships(relationships)
	}
}

func readOAuthClientADOOrgName(config ConfiguredClient, oauthClientID string) (string, error) {
	env, err := config.ClientV2.API.OauthClients().ByOauth_client_id(oauthClientID).Get(ctx, nil)
	if err != nil {
		return "", fmt.Errorf("Error reading Azure DevOps organization name for OAuth client %s: %s", oauthClientID, err.Error())
	}
	if env == nil || env.GetData() == nil || env.GetData().GetAttributes() == nil {
		return "", fmt.Errorf("Error reading Azure DevOps organization name for OAuth client %s: API returned no data", oauthClientID)
	}
	return valueOrZero(env.GetData().GetAttributes().GetAdoOrgName()), nil
}
