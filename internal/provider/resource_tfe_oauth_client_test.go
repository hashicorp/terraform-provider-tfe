// Copyright IBM Corp. 2018, 2025
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	cryptorand "crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"math/rand"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	tfe "github.com/hashicorp/go-tfe"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	fwresource "github.com/hashicorp/terraform-plugin-framework/resource"
	fwschema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/hashicorp/terraform-plugin-mux/tf5to6server"
	"github.com/hashicorp/terraform-plugin-mux/tf6muxserver"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

// mockClientFrameworkProvider is the framework provider with its client
// replaced by a ConfiguredClient (for example one backed by a mock server).
type mockClientFrameworkProvider struct {
	*frameworkProvider
	config ConfiguredClient
}

func (p *mockClientFrameworkProvider) Configure(_ context.Context, _ provider.ConfigureRequest, res *provider.ConfigureResponse) {
	res.DataSourceData = p.config
	res.ResourceData = p.config
}

// muxedProvidersWithConfiguredClient serves both the SDKv2 and the framework
// provider with the given client, so tests can run against a mock server
// whichever implementation a resource or data source is registered in.
func muxedProvidersWithConfiguredClient(config ConfiguredClient) map[string]func() (tfprotov6.ProviderServer, error) {
	return map[string]func() (tfprotov6.ProviderServer, error){
		"tfe": func() (tfprotov6.ProviderServer, error) {
			ctx := context.Background()

			nextProvider := providerserver.NewProtocol6(&mockClientFrameworkProvider{frameworkProvider: &frameworkProvider{}, config: config})

			sdkProvider := Provider()
			sdkProvider.ConfigureContextFunc = func(context.Context, *schema.ResourceData) (interface{}, diag.Diagnostics) {
				return config, nil
			}
			if err := sdkProvider.InternalValidate(); err != nil {
				return nil, err
			}

			upgradedSDKProvider, err := tf5to6server.UpgradeServer(ctx, sdkProvider.GRPCProvider)
			if err != nil {
				return nil, err
			}

			mux, err := tf6muxserver.NewMuxServer(ctx,
				func() tfprotov6.ProviderServer { return nextProvider() },
				func() tfprotov6.ProviderServer { return upgradedSDKProvider },
			)
			if err != nil {
				return nil, err
			}
			return mux.ProviderServer(), nil
		},
	}
}

func TestTFEOAuthClientADOOrgNameValidation(t *testing.T) {
	ctx := context.Background()
	var schemaResp fwresource.SchemaResponse
	NewOAuthClientResource().Schema(ctx, fwresource.SchemaRequest{}, &schemaResp)
	adoOrgName, ok := schemaResp.Schema.Attributes["ado_org_name"].(fwschema.StringAttribute)
	if !ok {
		t.Fatal("expected ado_org_name to be a string attribute")
	}

	tests := map[string]bool{
		"":            true,
		"a":           true,
		"my-company":  true,
		"1-company-2": true,
		"-my-company": false,
		"my-company-": false,
		"my_company":  false,
		"my company":  false,
		"abcdefghijklmnopqrstuvwxyzabcdefghijklmnopqrstuvwx":  true,
		"abcdefghijklmnopqrstuvwxyzabcdefghijklmnopqrstuvwxy": false,
	}
	for value, valid := range tests {
		t.Run(value, func(t *testing.T) {
			req := validator.StringRequest{Path: path.Root("ado_org_name"), ConfigValue: types.StringValue(value)}
			var resp validator.StringResponse
			for _, v := range adoOrgName.Validators {
				v.ValidateString(ctx, req, &resp)
			}
			if valid && resp.Diagnostics.HasError() {
				t.Fatalf("expected %q to be valid, got %v", value, resp.Diagnostics)
			}
			if !valid && !resp.Diagnostics.HasError() {
				t.Fatalf("expected %q to be invalid", value)
			}
		})
	}
}

func TestNewADOServiceOAuthClientEnvelopeWithADOOrgName(t *testing.T) {
	m := modelTFEOAuthClient{
		ADOOrgName:         types.StringValue("my-company"),
		AgentPoolID:        types.StringValue("apool-123"),
		APIUrl:             types.StringValue("https://dev.azure.com"),
		HTTPUrl:            types.StringValue("https://dev.azure.com"),
		Key:                types.StringValue("key"),
		Name:               types.StringValue("ado"),
		OAuthToken:         types.StringValue("token"),
		OrganizationScoped: types.BoolValue(true),
		ServiceProvider:    types.StringValue("ado_services"),
	}
	envelope := newADOServiceOAuthClientEnvelope(m, true)
	client := envelope.GetData()
	attrs := client.GetAttributes()

	if got := valueOrZero(attrs.GetAdoOrgName()); got != "my-company" {
		t.Fatalf("expected ado_org_name my-company, got %q", got)
	}
	if got := attrs.GetAdditionalData()["oauth-token-string"]; got != "token" {
		t.Fatalf("expected oauth-token-string token, got %#v", got)
	}
	if got := valueOrZero(attrs.GetServiceProvider()); got != "ado_services" {
		t.Fatalf("expected service_provider ado_services, got %q", got)
	}
	agentPool := client.GetRelationships().GetAgentPool().GetData()
	if got := valueOrZero(agentPool.GetId()); got != "apool-123" {
		t.Fatalf("expected agent_pool_id apool-123, got %q", got)
	}
}

func TestOAuthClientEnvelopeSerializesADOOrgName(t *testing.T) {
	client := testTfeClientV2(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/v2/organizations/my-org/oauth-clients" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		}

		var payload struct {
			Data struct {
				Attributes map[string]interface{} `json:"attributes"`
			} `json:"data"`
		}
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Errorf("failed to decode request: %v", err)
		}
		if got := payload.Data.Attributes["ado-org-name"]; got != "my-company" {
			t.Errorf("expected ado-org-name my-company, got %#v", got)
		}
		if got := payload.Data.Attributes["oauth-token-string"]; got != "token" {
			t.Errorf("expected oauth-token-string token, got %#v", got)
		}

		w.Header().Set("Content-Type", "application/vnd.api+json")
		fmt.Fprint(w, `{"data":{"id":"oc-123","type":"oauth-clients","attributes":{"ado-org-name":"my-company"}}}`)
	}))
	m := modelTFEOAuthClient{
		ADOOrgName:         types.StringValue("my-company"),
		APIUrl:             types.StringValue("https://dev.azure.com"),
		HTTPUrl:            types.StringValue("https://dev.azure.com"),
		OAuthToken:         types.StringValue("token"),
		OrganizationScoped: types.BoolValue(true),
		ServiceProvider:    types.StringValue("ado_services"),
	}

	if _, err := client.API.Organizations().ByOrganization_name("my-org").OauthClients().Post(ctx, newADOServiceOAuthClientEnvelope(m, true), nil); err != nil {
		t.Fatal(err)
	}
}

func TestOAuthClientEnvelopeSerializesClearedADOOrgName(t *testing.T) {
	client := testTfeClientV2(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPatch || r.URL.Path != "/api/v2/oauth-clients/oc-123" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		}

		var payload struct {
			Data struct {
				Attributes map[string]interface{} `json:"attributes"`
			} `json:"data"`
		}
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Errorf("failed to decode request: %v", err)
		}
		value, present := payload.Data.Attributes["ado-org-name"]
		if !present || value != nil {
			t.Errorf("expected ado-org-name to be null, got %#v", value)
		}
		if value, present := payload.Data.Attributes["oauth-token-string"]; present {
			t.Errorf("expected oauth-token-string to be omitted, got %#v", value)
		}

		w.Header().Set("Content-Type", "application/vnd.api+json")
		fmt.Fprint(w, `{"data":{"id":"oc-123","type":"oauth-clients","attributes":{"ado-org-name":null}}}`)
	}))
	m := modelTFEOAuthClient{
		ID:                 types.StringValue("oc-123"),
		OrganizationScoped: types.BoolValue(true),
		ServiceProvider:    types.StringValue("ado_services"),
	}

	if _, err := client.API.OauthClients().ByOauth_client_id("oc-123").Patch(ctx, newADOServiceOAuthClientEnvelope(m, false), nil); err != nil {
		t.Fatal(err)
	}
}

func TestReadOAuthClientADOOrgName(t *testing.T) {
	client := testTfeClientV2(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v2/oauth-clients/oc-123" {
			t.Fatalf("unexpected request path %q", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/vnd.api+json")
		fmt.Fprint(w, `{"data":{"id":"oc-123","type":"oauth-clients","attributes":{"ado-org-name":"my-company"}}}`)
	}))

	got, err := readOAuthClientADOOrgName(ConfiguredClient{ClientV2: client}, "oc-123")
	if err != nil {
		t.Fatal(err)
	}
	if got != "my-company" {
		t.Fatalf("expected ado_org_name my-company, got %q", got)
	}
}

func TestReadOAuthClientADOOrgNameIncludesAPIErrorDetail(t *testing.T) {
	client := testTfeClientV2(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/vnd.api+json")
		w.WriteHeader(http.StatusUnprocessableEntity)
		fmt.Fprint(w, `{"errors":[{"status":"422","detail":"The PAT cannot access this Azure DevOps organization"}]}`)
	}))

	_, err := readOAuthClientADOOrgName(ConfiguredClient{ClientV2: client}, "oc-123")
	if err == nil || !strings.Contains(err.Error(), "The PAT cannot access this Azure DevOps organization") {
		t.Fatalf("expected API error detail, got %v", err)
	}
}

func testOAuthClientConfiguredClient(t *testing.T, handler http.Handler) ConfiguredClient {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v2/ping", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	mux.Handle("/", handler)
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	client, err := tfe.NewClient(&tfe.Config{
		Address: server.URL,
		Token:   "not-a-token",
	})
	if err != nil {
		t.Fatal(err)
	}
	return ConfiguredClient{Client: client, ClientV2: testTfeClientV2(t, mux)}
}

func testOAuthClientResponse(serviceProvider, adoOrgName string, list bool) string {
	data := fmt.Sprintf(`{
		"id":"oc-123","type":"oauth-clients",
		"attributes":{
			"name":"my-client",
			"service-provider":%q,
			"ado-org-name":%q,
			"api-url":"https://dev.azure.com",
			"http-url":"https://dev.azure.com",
			"organization-scoped":true
		},
		"relationships":{
			"organization":{"data":{"id":"my-org","type":"organizations"}},
			"oauth-tokens":{"data":[{"id":"ot-123","type":"oauth-tokens"}]}
		}
	}`, serviceProvider, adoOrgName)
	if list {
		data = "[" + data + "]"
	}
	return fmt.Sprintf(`{"data":%s,"included":[
		{"id":"my-org","type":"organizations","attributes":{"name":"my-org"}}
	]}`, data)
}

func TestTFEOAuthClientReadADOOrgNameByServiceProvider(t *testing.T) {
	for _, serviceProvider := range []string{"github", "gitlab_hosted", "bitbucket_hosted", "ado_services"} {
		for _, lookup := range []string{"resource", "id", "name", "service_provider"} {
			t.Run(serviceProvider+"/"+lookup, func(t *testing.T) {
				var mu sync.Mutex
				requests := 0
				config := testOAuthClientConfiguredClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					mu.Lock()
					defer mu.Unlock()
					requests++
					list := r.URL.Path == "/api/v2/organizations/my-org/oauth-clients"
					if r.Method != http.MethodGet || (!list && r.URL.Path != "/api/v2/oauth-clients/oc-123") {
						t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
						http.Error(w, "unexpected request", http.StatusBadRequest)
						return
					}
					w.Header().Set("Content-Type", "application/vnd.api+json")
					fmt.Fprint(w, testOAuthClientResponse(serviceProvider, "my-company", list))
				}))

				values := map[string]interface{}{"organization": "my-org"}
				switch lookup {
				case "id":
					values["oauth_client_id"] = "oc-123"
				case "name":
					values["name"] = "my-client"
				case "service_provider":
					values["service_provider"] = serviceProvider
				}

				var gotName string
				if lookup == "resource" {
					gotName = testReadOAuthClientResourceADOOrgName(t, config, modelTFEOAuthClient{
						ID:           types.StringValue("oc-123"),
						Organization: types.StringValue("my-org"),
						// A stale value that Read must replace.
						ADOOrgName: types.StringValue("stale-company"),
					})
				} else {
					// The data source is a framework data source: read it with
					// the configuration that the lookup uses.
					gotName = testReadOAuthClientDataSourceADOOrgName(t, config, values)
				}
				wantName, wantRequests := "", 1
				if serviceProvider == "ado_services" {
					wantName, wantRequests = "my-company", 2
				}
				if gotName != wantName {
					t.Errorf("expected ado_org_name %q, got %q", wantName, gotName)
				}
				mu.Lock()
				defer mu.Unlock()
				if requests != wantRequests {
					t.Errorf("expected %d API requests, got %d", wantRequests, requests)
				}
			})
		}
	}
}

// testReadOAuthClientResourceADOOrgName runs the resource's Read against a
// configured client with the given prior state, and returns the resulting
// ado_org_name.
func testReadOAuthClientResourceADOOrgName(t *testing.T, config ConfiguredClient, prior modelTFEOAuthClient) string {
	t.Helper()
	ctx := context.Background()

	r := &resourceTFEOAuthClient{config: config}
	var schemaResp fwresource.SchemaResponse
	r.Schema(ctx, fwresource.SchemaRequest{}, &schemaResp)

	objType, ok := schemaResp.Schema.Type().TerraformType(ctx).(tftypes.Object)
	if !ok {
		t.Fatal("expected the schema to be an object type")
	}
	state := tfsdk.State{Schema: schemaResp.Schema, Raw: tftypes.NewValue(objType, nil)}
	if diags := state.Set(ctx, &prior); diags.HasError() {
		t.Fatalf("setting prior state: %v", diags)
	}

	resp := fwresource.ReadResponse{State: state}
	r.Read(ctx, fwresource.ReadRequest{State: state}, &resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected error reading resource: %v", resp.Diagnostics)
	}

	var adoOrgName string
	if diags := resp.State.GetAttribute(ctx, path.Root("ado_org_name"), &adoOrgName); diags.HasError() {
		t.Fatalf("unexpected error reading ado_org_name: %v", diags)
	}
	return adoOrgName
}

func TestTFEOAuthClientADOOrgNameLifecycle(t *testing.T) {
	var mu sync.Mutex
	var adoOrgName string
	var exists bool
	creates, updates, deletes := 0, 0, 0
	config := testOAuthClientConfiguredClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		w.Header().Set("Content-Type", "application/vnd.api+json")
		if r.Method == http.MethodPost {
			if r.URL.Path != "/api/v2/organizations/my-org/oauth-clients" || exists {
				t.Errorf("unexpected create request %s (exists: %t)", r.URL.Path, exists)
				http.Error(w, "unexpected create", http.StatusBadRequest)
				return
			}
		} else if r.URL.Path != "/api/v2/oauth-clients/oc-123" || !exists {
			http.Error(w, `{"errors":[{"status":"404"}]}`, http.StatusNotFound)
			return
		}
		switch r.Method {
		case http.MethodPost, http.MethodPatch:
			var payload struct {
				Data struct {
					Attributes map[string]interface{} `json:"attributes"`
				} `json:"data"`
			}
			if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
				t.Errorf("invalid request body: %v", err)
				http.Error(w, "invalid request", http.StatusBadRequest)
				return
			}
			value, present := payload.Data.Attributes["ado-org-name"]
			if !present {
				t.Error("missing ado-org-name in write request")
				http.Error(w, "missing ado-org-name", http.StatusBadRequest)
				return
			}
			if value == nil {
				adoOrgName = ""
			} else {
				var ok bool
				adoOrgName, ok = value.(string)
				if !ok || adoOrgName == "" {
					t.Errorf("expected a nonempty ado-org-name or null, got %#v", value)
					http.Error(w, "invalid ado-org-name", http.StatusBadRequest)
					return
				}
			}
			if got := payload.Data.Attributes["oauth-token-string"]; got != "not-a-pat" {
				t.Errorf("expected oauth-token-string not-a-pat, got %#v", got)
			}
			if r.Method == http.MethodPost {
				if got := payload.Data.Attributes["service-provider"]; got != "ado_services" {
					t.Errorf("expected service-provider ado_services, got %#v", got)
				}
				exists = true
				creates++
				w.WriteHeader(http.StatusCreated)
			} else {
				updates++
			}
		case http.MethodGet:
		case http.MethodDelete:
			exists = false
			deletes++
			w.WriteHeader(http.StatusNoContent)
			return
		default:
			t.Errorf("unexpected request method %s", r.Method)
			http.Error(w, "unexpected method", http.StatusMethodNotAllowed)
			return
		}
		fmt.Fprint(w, testOAuthClientResponse("ado_services", adoOrgName, false))
	}))

	step := func(configuredName *string, expectedName string, wantUpdates int) resource.TestStep {
		attribute := ""
		if configuredName != nil {
			attribute = fmt.Sprintf("ado_org_name = %q", *configuredName)
		}
		return resource.TestStep{
			Config: fmt.Sprintf(`
resource "tfe_oauth_client" "test" {
  organization     = "my-org"
  api_url          = "https://dev.azure.com"
  http_url         = "https://dev.azure.com"
  service_provider = "ado_services"
  oauth_token      = "not-a-pat"
  %s
}

data "tfe_oauth_client" "test" {
  oauth_client_id = tfe_oauth_client.test.id
  depends_on     = [tfe_oauth_client.test]
}
`, attribute),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr("tfe_oauth_client.test", "ado_org_name", expectedName),
				resource.TestCheckResourceAttr("data.tfe_oauth_client.test", "ado_org_name", expectedName),
				resource.TestCheckResourceAttr("tfe_oauth_client.test", "oauth_token_id", "ot-123"),
				resource.TestCheckResourceAttr("data.tfe_oauth_client.test", "oauth_token_id", "ot-123"),
				func(_ *terraform.State) error {
					mu.Lock()
					defer mu.Unlock()
					if creates != 1 || updates != wantUpdates || adoOrgName != expectedName {
						return fmt.Errorf("expected one create, %d updates, and ado-org-name %q; got %d creates, %d updates, and %q",
							wantUpdates, expectedName, creates, updates, adoOrgName)
					}
					return nil
				},
			),
		}
	}
	resource.Test(t, resource.TestCase{
		IsUnitTest:               true,
		ProtoV6ProviderFactories: muxedProvidersWithConfiguredClient(config),
		Steps: []resource.TestStep{
			step(ptr("my-company"), "my-company", 0),
			step(nil, "my-company", 0),
			step(ptr("other-company"), "other-company", 1),
			step(nil, "other-company", 1),
			step(ptr(""), "", 2),
		},
		CheckDestroy: func(_ *terraform.State) error {
			mu.Lock()
			defer mu.Unlock()
			if exists || deletes != 1 {
				return fmt.Errorf("expected the OAuth client to be deleted once; exists: %t, deletes: %d", exists, deletes)
			}
			return nil
		},
	})
}

func TestTFEOAuthClientEmptyADOOrgNameUsesLegacyUpdateForOtherProviders(t *testing.T) {
	var mu sync.Mutex
	var exists bool
	updates := 0
	config := testOAuthClientConfiguredClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		w.Header().Set("Content-Type", "application/vnd.api+json")

		if r.Method == http.MethodPost {
			exists = true
		} else if r.URL.Path != "/api/v2/oauth-clients/oc-123" || !exists {
			http.Error(w, `{"errors":[{"status":"404"}]}`, http.StatusNotFound)
			return
		}

		switch r.Method {
		case http.MethodPost, http.MethodPatch:
			var payload struct {
				Data struct {
					Attributes map[string]interface{} `json:"attributes"`
				} `json:"data"`
			}
			if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
				t.Errorf("invalid request body: %v", err)
				http.Error(w, "invalid request", http.StatusBadRequest)
				return
			}
			if _, present := payload.Data.Attributes["ado-org-name"]; present {
				t.Error("expected non-ADO request to omit ado-org-name")
				http.Error(w, "unexpected ado-org-name", http.StatusBadRequest)
				return
			}
			if r.Method == http.MethodPatch {
				updates++
			} else {
				w.WriteHeader(http.StatusCreated)
			}
		case http.MethodGet:
		case http.MethodDelete:
			exists = false
			w.WriteHeader(http.StatusNoContent)
			return
		default:
			t.Errorf("unexpected request method %s", r.Method)
			http.Error(w, "unexpected method", http.StatusMethodNotAllowed)
			return
		}
		fmt.Fprint(w, `{
			"data":{
				"id":"oc-123",
				"type":"oauth-clients",
				"attributes":{
					"service-provider":"github",
					"api-url":"https://api.github.com",
					"http-url":"https://github.com",
					"organization-scoped":true
				},
				"relationships":{
					"organization":{"data":{"id":"my-org","type":"organizations"}},
					"oauth-tokens":{"data":[{"id":"ot-123","type":"oauth-tokens"}]}
				}
			},
			"included":[
				{"id":"my-org","type":"organizations","attributes":{"name":"my-org"}}
			]
		}`)
	}))

	providerFactories := muxedProvidersWithConfiguredClient(config)
	testConfig := func(token string) string {
		return fmt.Sprintf(`
resource "tfe_oauth_client" "test" {
  organization     = "my-org"
  api_url          = "https://api.github.com"
  http_url         = "https://github.com"
  service_provider = "github"
  oauth_token      = %q
  ado_org_name     = ""
}
`, token)
	}

	resource.Test(t, resource.TestCase{
		IsUnitTest:               true,
		ProtoV6ProviderFactories: providerFactories,
		Steps: []resource.TestStep{
			{Config: testConfig("token-one")},
			{
				Config: testConfig("token-two"),
				Check: func(_ *terraform.State) error {
					mu.Lock()
					defer mu.Unlock()
					if updates != 1 {
						return fmt.Errorf("expected one legacy update, got %d", updates)
					}
					return nil
				},
			},
		},
	})
}

func TestAccTFEOAuthClient_basic(t *testing.T) {
	oc := &tfe.OAuthClient{}
	rInt := rand.New(rand.NewSource(time.Now().UnixNano())).Int()

	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccPreCheck(t)
			if envGithubToken == "" {
				t.Skip("Please set GITHUB_TOKEN to run this test")
			}
		},
		ProtoV6ProviderFactories: testAccMuxedProviders,
		CheckDestroy:             testAccCheckTFEOAuthClientDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccTFEOAuthClient_basic(rInt),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckTFEOAuthClientExists("tfe_oauth_client.foobar", oc),
					testAccCheckTFEOAuthClientAttributes(oc),
					resource.TestCheckResourceAttr(
						"tfe_oauth_client.foobar", "api_url", "https://api.github.com"),
					resource.TestCheckResourceAttr(
						"tfe_oauth_client.foobar", "http_url", "https://github.com"),
					resource.TestCheckResourceAttr(
						"tfe_oauth_client.foobar", "service_provider", "github"),
				),
			},
		},
	})
}

func TestAccTFEOAuthClientWithOrganizationScoped_basic(t *testing.T) {
	oc := &tfe.OAuthClient{}
	rInt := rand.New(rand.NewSource(time.Now().UnixNano())).Int()

	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccPreCheck(t)
			if envGithubToken == "" {
				t.Skip("Please set GITHUB_TOKEN to run this test")
			}
		},
		ProtoV6ProviderFactories: testAccMuxedProviders,
		CheckDestroy:             testAccCheckTFEOAuthClientDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccTFEOAuthClient_basic(rInt),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckTFEOAuthClientExists("tfe_oauth_client.foobar", oc),
					testAccCheckTFEOAuthClientAttributes(oc),
					resource.TestCheckResourceAttr(
						"tfe_oauth_client.foobar", "api_url", "https://api.github.com"),
					resource.TestCheckResourceAttr(
						"tfe_oauth_client.foobar", "http_url", "https://github.com"),
					resource.TestCheckResourceAttr(
						"tfe_oauth_client.foobar", "service_provider", "github"),
					resource.TestCheckResourceAttr(
						"tfe_oauth_client.foobar", "organization_scoped", "true"),
				),
			},
		},
	})
}

func TestAccTFEOAuthClient_rsaKeys(t *testing.T) {
	oc := &tfe.OAuthClient{}
	rInt := rand.New(rand.NewSource(time.Now().UnixNano())).Int()
	privateKey, publicKey := testAccOAuthClientRSAKeys(t)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccMuxedProviders,
		CheckDestroy:             testAccCheckTFEOAuthClientDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccTFEOAuthClient_rsaKeys(rInt, privateKey, publicKey),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckTFEOAuthClientExists("tfe_oauth_client.foobar", oc),
					testAccCheckTFEOAuthClientAttributes(oc),
					resource.TestCheckResourceAttr(
						"tfe_oauth_client.foobar", "api_url", "https://bbdc.example.com"),
					resource.TestCheckResourceAttr(
						"tfe_oauth_client.foobar", "http_url", "https://bbdc.example.com"),
					resource.TestCheckResourceAttr(
						"tfe_oauth_client.foobar", "service_provider", "bitbucket_data_center"),
					resource.TestCheckResourceAttr(
						"tfe_oauth_client.foobar", "key", "1e4843e138b0d44911a50d15e0f7cee4"),
					resource.TestCheckResourceAttr("tfe_oauth_client.foobar", "secret", privateKey),
					resource.TestCheckResourceAttr("tfe_oauth_client.foobar", "rsa_public_key", publicKey),
				),
			},
		},
	})
}

func TestAccTFEOAuthClient_agentPool(t *testing.T) {
	skipUnlessBeta(t)
	oc := &tfe.OAuthClient{}
	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccPreCheck(t)
			if envGithubToken == "" {
				t.Skip("Please set GITHUB_TOKEN to run this test")
			}
		},
		ProtoV6ProviderFactories: testAccMuxedProviders,
		CheckDestroy:             testAccCheckTFEOAuthClientDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccTFEOAuthClient_agentPool(),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckTFEOAuthClientExists("tfe_oauth_client.foobar", oc),
					testAccCheckTFEOAuthClientAttributes(oc),
					resource.TestCheckResourceAttr(
						"tfe_oauth_client.foobar", "service_provider", "github_enterprise"),
				),
			},
		},
	})
}

func TestAccTFEOAuthClient_updateOAuthTokenID(t *testing.T) {
	oc := &tfe.OAuthClient{}
	rInt := rand.New(rand.NewSource(time.Now().UnixNano())).Int()
	var initialOAuthTokenID string

	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccPreCheck(t)
			if envGithubToken == "" {
				t.Skip("Please set GITHUB_TOKEN to run this test")
			}

			if envGithubToken2 == "" {
				t.Skip("Please set GITHUB_TOKEN2 to run this test")
			}
		},
		ProtoV6ProviderFactories: testAccMuxedProviders,
		CheckDestroy:             testAccCheckTFEOAuthClientDestroy,
		Steps: []resource.TestStep{
			// Step 1: Create with the initial oauth_token_id.
			{
				Config: testAccTFEOAuthClient_updateOAuthTokenID(rInt, envGithubToken),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckTFEOAuthClientExists("tfe_oauth_client.foobar", oc),
					resource.TestCheckResourceAttrSet("tfe_oauth_client.foobar", "oauth_token_id"),
					func(s *terraform.State) error {
						initialOAuthTokenID = oc.OAuthTokens[0].ID
						return nil
					},
				),
			},
			// Step 2: Update the oauth_token_id value.
			{
				Config: testAccTFEOAuthClient_updateOAuthTokenID(rInt, envGithubToken2),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckTFEOAuthClientExists("tfe_oauth_client.foobar", oc),
					resource.TestCheckResourceAttrSet("tfe_oauth_client.foobar", "oauth_token_id"),
					func(s *terraform.State) error {
						if initialOAuthTokenID != oc.OAuthTokens[0].ID {
							return fmt.Errorf("oauth_token_id changed")
						}
						return nil
					},
				),
			},
			// Step 3: Run a plan-only step to ensure no changes.
			{
				Config:   testAccTFEOAuthClient_updateOAuthTokenID(rInt, envGithubToken2),
				PlanOnly: true,
			},
		},
	})
}

func testAccTFEOAuthClientPreCheck(t *testing.T) {
	testAccPreCheck(t)
	if envGithubToken == "" {
		t.Skip("Please set GITHUB_TOKEN to run this test")
	}
}

// organization_scoped = false, then updated in place to true.
func TestAccTFEOAuthClient_updateOrganizationScoped(t *testing.T) {
	oc := &tfe.OAuthClient{}
	rInt := rand.New(rand.NewSource(time.Now().UnixNano())).Int()
	var initialID string

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccTFEOAuthClientPreCheck(t) },
		ProtoV6ProviderFactories: testAccMuxedProviders,
		CheckDestroy:             testAccCheckTFEOAuthClientDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccTFEOAuthClient_organizationScoped(rInt, "name = \"scoped-test\"", false),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckTFEOAuthClientExists("tfe_oauth_client.foobar", oc),
					resource.TestCheckResourceAttr("tfe_oauth_client.foobar", "organization_scoped", "false"),
					func(s *terraform.State) error {
						initialID = oc.ID
						return nil
					},
				),
			},
			{
				Config: testAccTFEOAuthClient_organizationScoped(rInt, "name = \"scoped-test\"", true),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckTFEOAuthClientExists("tfe_oauth_client.foobar", oc),
					resource.TestCheckResourceAttr("tfe_oauth_client.foobar", "organization_scoped", "true"),
					func(s *terraform.State) error {
						if oc.ID != initialID {
							return fmt.Errorf("expected an in-place update, but the OAuth client was replaced (%s -> %s)", initialID, oc.ID)
						}
						return nil
					},
				),
			},
		},
	})
}

// name is optional and never written by Read; changing it replaces the client.
func TestAccTFEOAuthClient_name(t *testing.T) {
	oc := &tfe.OAuthClient{}
	rInt := rand.New(rand.NewSource(time.Now().UnixNano())).Int()
	var initialID string

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccTFEOAuthClientPreCheck(t) },
		ProtoV6ProviderFactories: testAccMuxedProviders,
		CheckDestroy:             testAccCheckTFEOAuthClientDestroy,
		Steps: []resource.TestStep{
			{
				// Omitted: name stays unset in state.
				Config: testAccTFEOAuthClient_organizationScoped(rInt, "", true),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckTFEOAuthClientExists("tfe_oauth_client.foobar", oc),
					resource.TestCheckNoResourceAttr("tfe_oauth_client.foobar", "name"),
				),
			},
			{
				Config: testAccTFEOAuthClient_organizationScoped(rInt, "name = \"name-one\"", true),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckTFEOAuthClientExists("tfe_oauth_client.foobar", oc),
					resource.TestCheckResourceAttr("tfe_oauth_client.foobar", "name", "name-one"),
					func(s *terraform.State) error {
						initialID = oc.ID
						return nil
					},
				),
			},
			{
				Config: testAccTFEOAuthClient_organizationScoped(rInt, "name = \"name-two\"", true),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckTFEOAuthClientExists("tfe_oauth_client.foobar", oc),
					resource.TestCheckResourceAttr("tfe_oauth_client.foobar", "name", "name-two"),
					func(s *terraform.State) error {
						if oc.ID == initialID {
							return fmt.Errorf("expected changing name to replace the OAuth client, but the ID is unchanged (%s)", oc.ID)
						}
						return nil
					},
				),
			},
		},
	})
}

// The OAuth client is deleted outside Terraform: Read removes it from state
// and the next apply recreates it.
func TestAccTFEOAuthClient_deletedOutsideTerraform(t *testing.T) {
	oc := &tfe.OAuthClient{}
	rInt := rand.New(rand.NewSource(time.Now().UnixNano())).Int()
	var deletedID string

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccTFEOAuthClientPreCheck(t) },
		ProtoV6ProviderFactories: testAccMuxedProviders,
		CheckDestroy:             testAccCheckTFEOAuthClientDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccTFEOAuthClient_basic(rInt),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckTFEOAuthClientExists("tfe_oauth_client.foobar", oc),
					func(s *terraform.State) error {
						deletedID = oc.ID
						return nil
					},
				),
			},
			{
				PreConfig: func() {
					if err := testAccConfiguredClient.Client.OAuthClients.Delete(ctx, deletedID); err != nil {
						t.Fatalf("deleting OAuth client %s failed: %v", deletedID, err)
					}
				},
				Config: testAccTFEOAuthClient_basic(rInt),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckTFEOAuthClientExists("tfe_oauth_client.foobar", oc),
					func(s *terraform.State) error {
						if oc.ID == deletedID {
							return fmt.Errorf("expected a new OAuth client, got the deleted ID %s", deletedID)
						}
						return nil
					},
				),
			},
		},
	})
}

// organization comes from the provider config when omitted.
func TestAccTFEOAuthClient_defaultOrganization(t *testing.T) {
	oc := &tfe.OAuthClient{}
	defaultOrgName, _ := setupDefaultOrganization(t)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccTFEOAuthClientPreCheck(t) },
		ProtoV6ProviderFactories: muxedProvidersWithDefaultOrganization(defaultOrgName),
		CheckDestroy:             testAccCheckTFEOAuthClientDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccTFEOAuthClient_defaultOrganization(),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckTFEOAuthClientExists("tfe_oauth_client.foobar", oc),
					resource.TestCheckResourceAttr("tfe_oauth_client.foobar", "organization", defaultOrgName),
				),
			},
		},
	})
}

// An empty organization is rejected: omit it, or set it to null, to use the
// provider's default organization.
func TestAccTFEOAuthClient_emptyOrganization(t *testing.T) {
	defaultOrgName, _ := setupDefaultOrganization(t)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccTFEOAuthClientPreCheck(t) },
		ProtoV6ProviderFactories: muxedProvidersWithDefaultOrganization(defaultOrgName),
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(`
resource "tfe_oauth_client" "foobar" {
  organization     = ""
  api_url          = "https://api.github.com"
  http_url         = "https://github.com"
  oauth_token      = "%s"
  service_provider = "github"
}`, envGithubToken),
				ExpectError: regexp.MustCompile(`organization\s+must\s+not\s+be\s+an\s+empty\s+string`),
			},
		},
	})
}

// The provider default organization changes but the config does not: the
// OAuth client is replaced in the new organization.
func TestAccTFEOAuthClient_providerDefaultOrgChanged(t *testing.T) {
	oc := &tfe.OAuthClient{}
	defaultOrgName, rInt := setupDefaultOrganization(t)

	client, err := getClientUsingEnv()
	if err != nil {
		t.Fatal(err)
	}
	anotherOrg, cleanup := createOrganization(t, client, tfe.OrganizationCreateOptions{
		Name:  tfe.String(fmt.Sprintf("another-organization-%d", rInt)),
		Email: tfe.String(fmt.Sprintf("%s@tfe.local", randomString(t))),
	})
	t.Cleanup(cleanup)

	resource.Test(t, resource.TestCase{
		PreCheck:     func() { testAccTFEOAuthClientPreCheck(t) },
		CheckDestroy: testAccCheckTFEOAuthClientDestroy,
		Steps: []resource.TestStep{
			{
				ProtoV6ProviderFactories: muxedProvidersWithDefaultOrganization(defaultOrgName),
				Config:                   testAccTFEOAuthClient_defaultOrganization(),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckTFEOAuthClientExists("tfe_oauth_client.foobar", oc),
					resource.TestCheckResourceAttr("tfe_oauth_client.foobar", "organization", defaultOrgName),
				),
			},
			{
				ProtoV6ProviderFactories: muxedProvidersWithDefaultOrganization(anotherOrg.Name),
				Config:                   testAccTFEOAuthClient_defaultOrganization(),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckTFEOAuthClientExists("tfe_oauth_client.foobar", oc),
					resource.TestCheckResourceAttr("tfe_oauth_client.foobar", "organization", anotherOrg.Name),
				),
			},
		},
	})
}

// Bitbucket Hosted sends the secret and no RSA public key.
func TestAccTFEOAuthClient_bitbucketHosted(t *testing.T) {
	oc := &tfe.OAuthClient{}
	rInt := rand.New(rand.NewSource(time.Now().UnixNano())).Int()

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccMuxedProviders,
		CheckDestroy:             testAccCheckTFEOAuthClientDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccTFEOAuthClient_bitbucketHosted(rInt),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckTFEOAuthClientExists("tfe_oauth_client.foobar", oc),
					resource.TestCheckResourceAttr("tfe_oauth_client.foobar", "service_provider", "bitbucket_hosted"),
					resource.TestCheckResourceAttr("tfe_oauth_client.foobar", "key", "bitbucket-key"),
					resource.TestCheckResourceAttr("tfe_oauth_client.foobar", "secret", "bitbucket-secret"),
				),
			},
		},
	})
}

// Migration tests. The pinned release is the last one where tfe_oauth_client is
// SDKv2. Each test is a meaningfully different configuration.

// Basic GitHub client, then an in-place update after the migration to exercise
// the framework Update.
func TestAccTFEOAuthClient_frameworkMigration(t *testing.T) {
	rInt := rand.New(rand.NewSource(time.Now().UnixNano())).Int()

	steps := testAccFrameworkMigrationSteps(t, "tfe_oauth_client", "0.84.0", testAccTFEOAuthClient_basic(rInt))
	steps = append(steps, resource.TestStep{
		ProtoV6ProviderFactories: testAccMuxedProviders,
		Config:                   testAccTFEOAuthClient_organizationScoped(rInt, "", false),
		Check:                    resource.TestCheckResourceAttr("tfe_oauth_client.foobar", "organization_scoped", "false"),
	})

	resource.Test(t, resource.TestCase{
		PreCheck:     func() { testAccTFEOAuthClientPreCheck(t) },
		CheckDestroy: testAccCheckTFEOAuthClientDestroy,
		Steps:        steps,
	})
}

// organization comes from a provider block (the helper has no default
// organization option), and the optional arguments with defaults are left out.
func TestAccTFEOAuthClient_frameworkMigration_defaultOrganization(t *testing.T) {
	defaultOrgName, _ := setupDefaultOrganization(t)

	resource.Test(t, resource.TestCase{
		PreCheck:     func() { testAccTFEOAuthClientPreCheck(t) },
		CheckDestroy: testAccCheckTFEOAuthClientDestroy,
		Steps: testAccFrameworkMigrationSteps(t, "tfe_oauth_client", "0.84.0",
			testAccTFEOAuthClientProviderBlock(defaultOrgName)+testAccTFEOAuthClient_defaultOrganization()),
	})
}

// name set and organization_scoped changed from its default.
func TestAccTFEOAuthClient_frameworkMigration_nameAndOrganizationScoped(t *testing.T) {
	rInt := rand.New(rand.NewSource(time.Now().UnixNano())).Int()

	resource.Test(t, resource.TestCase{
		PreCheck:     func() { testAccTFEOAuthClientPreCheck(t) },
		CheckDestroy: testAccCheckTFEOAuthClientDestroy,
		Steps: testAccFrameworkMigrationSteps(t, "tfe_oauth_client", "0.84.0",
			testAccTFEOAuthClient_organizationScoped(rInt, "name = \"migration-test\"", false)),
	})
}

// ado_org_name = "" on a provider that is not Azure DevOps Services: state must
// hold "" and the plan must stay empty.
func TestAccTFEOAuthClient_frameworkMigration_emptyADOOrgName(t *testing.T) {
	rInt := rand.New(rand.NewSource(time.Now().UnixNano())).Int()

	resource.Test(t, resource.TestCase{
		PreCheck:     func() { testAccTFEOAuthClientPreCheck(t) },
		CheckDestroy: testAccCheckTFEOAuthClientDestroy,
		Steps: testAccFrameworkMigrationSteps(t, "tfe_oauth_client", "0.84.0",
			testAccTFEOAuthClient_organizationScoped(rInt, `ado_org_name = ""`, true)),
	})
}

// Sensitive key, secret and rsa_public_key, which Read never writes.
func TestAccTFEOAuthClient_frameworkMigration_bitbucketDataCenter(t *testing.T) {
	rInt := rand.New(rand.NewSource(time.Now().UnixNano())).Int()
	// Generated once so that both migration steps use the same configuration.
	privateKey, publicKey := testAccOAuthClientRSAKeys(t)

	resource.Test(t, resource.TestCase{
		PreCheck:     func() { testAccPreCheck(t) },
		CheckDestroy: testAccCheckTFEOAuthClientDestroy,
		Steps:        testAccFrameworkMigrationSteps(t, "tfe_oauth_client", "0.84.0", testAccTFEOAuthClient_rsaKeys(rInt, privateKey, publicKey)),
	})
}

func testAccTFEOAuthClientProviderBlock(organization string) string {
	return fmt.Sprintf(`
provider "tfe" {
  organization = "%s"
}
`, organization)
}

// Validation and apply-time errors that need no VCS provider connection.
func TestAccTFEOAuthClient_errors(t *testing.T) {
	cases := map[string]struct {
		providers map[string]func() (tfprotov6.ProviderServer, error)
		config    string
		wantError string
	}{
		"invalid ado_org_name": {
			providers: testAccMuxedProviders,
			config:    testAccTFEOAuthClient_errorConfig(`service_provider = "ado_services"`, `ado_org_name = "-not-valid"`),
			wantError: `must be 50 characters or fewer`,
		},
		"invalid service_provider": {
			providers: testAccMuxedProviders,
			config:    testAccTFEOAuthClient_errorConfig(`service_provider = "not_a_provider"`, ""),
			wantError: `expected service_provider to be one of`,
		},
		"rsa_public_key without secret and key": {
			providers: testAccMuxedProviders,
			config:    testAccTFEOAuthClient_errorConfig(`service_provider = "bitbucket_data_center"`, `rsa_public_key = "public-key"`),
			wantError: `all of .*must be specified`,
		},
		"ado_server without private_key": {
			providers: testAccMuxedProviders,
			config:    testAccTFEOAuthClient_errorConfig(`service_provider = "ado_server"`, ""),
			wantError: `private_key is required for service_provider ado_server`,
		},
		"ado_org_name with another service_provider": {
			providers: testAccMuxedProviders,
			config:    testAccTFEOAuthClient_errorConfig(`service_provider = "github"`, `ado_org_name = "my-company"`),
			wantError: `ado_org_name is only valid for service_provider ado_services`,
		},
		"no organization": {
			providers: muxedProvidersWithDefaultOrganization(""),
			config: `
resource "tfe_oauth_client" "foobar" {
  api_url          = "https://api.github.com"
  http_url         = "https://github.com"
  oauth_token      = "token"
  service_provider = "github"
}`,
			wantError: `No organization was specified on the resource or provider`,
		},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			resource.Test(t, resource.TestCase{
				PreCheck:                 func() { testAccPreCheck(t) },
				ProtoV6ProviderFactories: tc.providers,
				Steps: []resource.TestStep{
					{
						Config:      tc.config,
						ExpectError: regexp.MustCompile(tc.wantError),
					},
				},
			})
		})
	}
}

func testAccTFEOAuthClient_organizationScoped(rInt int, nameArg string, organizationScoped bool) string {
	return fmt.Sprintf(`
resource "tfe_organization" "foobar" {
  name  = "tst-terraform-%d"
  email = "admin@company.com"
}

resource "tfe_oauth_client" "foobar" {
  organization        = tfe_organization.foobar.id
  %s
  api_url             = "https://api.github.com"
  http_url            = "https://github.com"
  oauth_token         = "%s"
  service_provider    = "github"
  organization_scoped = %t
}`, rInt, nameArg, envGithubToken, organizationScoped)
}

func testAccTFEOAuthClient_defaultOrganization() string {
	return fmt.Sprintf(`
resource "tfe_oauth_client" "foobar" {
  api_url          = "https://api.github.com"
  http_url         = "https://github.com"
  oauth_token      = "%s"
  service_provider = "github"
}`, envGithubToken)
}

func testAccTFEOAuthClient_bitbucketHosted(rInt int) string {
	return fmt.Sprintf(`
resource "tfe_organization" "foobar" {
  name  = "tst-terraform-%d"
  email = "admin@company.com"
}

resource "tfe_oauth_client" "foobar" {
  organization     = tfe_organization.foobar.id
  api_url          = "https://api.bitbucket.org"
  http_url         = "https://bitbucket.org"
  service_provider = "bitbucket_hosted"
  key              = "bitbucket-key"
  secret           = "bitbucket-secret"
}`, rInt)
}

// testAccTFEOAuthClient_errorConfig builds a config for the error cases. They
// fail at validation or at the start of Create, before any API call, so the
// organization does not need to exist.
func testAccTFEOAuthClient_errorConfig(serviceProviderArg, extraArg string) string {
	return fmt.Sprintf(`
resource "tfe_oauth_client" "foobar" {
  organization = "tst-terraform-error-case"
  api_url      = "https://api.github.com"
  http_url     = "https://github.com"
  oauth_token  = "token"
  %s
  %s
}`, serviceProviderArg, extraArg)
}

func testAccCheckTFEOAuthClientExists(
	n string, oc *tfe.OAuthClient) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[n]
		if !ok {
			return fmt.Errorf("Not found: %s", n)
		}

		if rs.Primary.ID == "" {
			return fmt.Errorf("No instance ID is set")
		}

		client, err := testAccConfiguredClient.Client.OAuthClients.Read(ctx, rs.Primary.ID)
		if err != nil {
			return err
		}

		if client.ID != rs.Primary.ID {
			return fmt.Errorf("OAuth client not found")
		}

		*oc = *client

		return nil
	}
}

func testAccCheckTFEOAuthClientAttributes(
	oc *tfe.OAuthClient) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		if oc.ServiceProvider == tfe.ServiceProviderGithub && oc.APIURL != "https://api.github.com" {
			return fmt.Errorf("Bad API URL: %s", oc.APIURL)
		}

		if oc.ServiceProvider == tfe.ServiceProviderGithub && oc.HTTPURL != "https://github.com" {
			return fmt.Errorf("Bad HTTP URL: %s", oc.HTTPURL)
		}

		return nil
	}
}

func testAccCheckTFEOAuthClientDestroy(s *terraform.State) error {
	for _, rs := range s.RootModule().Resources {
		if rs.Type != "tfe_oauth_client" {
			continue
		}

		if rs.Primary.ID == "" {
			return fmt.Errorf("No instance ID is set")
		}

		_, err := testAccConfiguredClient.Client.OAuthClients.Read(ctx, rs.Primary.ID)
		if err == nil {
			return fmt.Errorf("OAuth client %s still exists", rs.Primary.ID)
		}
	}

	return nil
}

func testAccTFEOAuthClient_basic(rInt int) string {
	return fmt.Sprintf(`
resource "tfe_organization" "foobar" {
  name  = "tst-terraform-%d"
  email = "admin@company.com"
}

resource "tfe_oauth_client" "foobar" {
  organization     = tfe_organization.foobar.id
  api_url          = "https://api.github.com"
  http_url         = "https://github.com"
  oauth_token      = "%s"
  service_provider = "github"
  organization_scoped = true
}`, rInt, envGithubToken)
}

// testAccOAuthClientRSAKeys generates a throwaway RSA key pair for a test, so
// that no key material is committed to the repository. It returns the
// PEM-encoded private key (PKCS #1) and public key (PKIX), each ending in a
// newline.
func testAccOAuthClientRSAKeys(t *testing.T) (privateKey, publicKey string) {
	t.Helper()

	key, err := rsa.GenerateKey(cryptorand.Reader, 2048)
	if err != nil {
		t.Fatalf("generating an RSA key: %v", err)
	}

	publicKeyDER, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		t.Fatalf("encoding the RSA public key: %v", err)
	}

	privateKey = string(pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)}))
	publicKey = string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: publicKeyDER}))
	return privateKey, publicKey
}

func TestOAuthClientRSAKeysFixture(t *testing.T) {
	privateKey, publicKey := testAccOAuthClientRSAKeys(t)

	privateBlock, _ := pem.Decode([]byte(privateKey))
	if privateBlock == nil || privateBlock.Type != "RSA PRIVATE KEY" {
		t.Fatalf("expected a PEM RSA private key, got %q", privateKey)
	}
	key, err := x509.ParsePKCS1PrivateKey(privateBlock.Bytes)
	if err != nil {
		t.Fatalf("private key does not parse: %v", err)
	}

	publicBlock, _ := pem.Decode([]byte(publicKey))
	if publicBlock == nil || publicBlock.Type != "PUBLIC KEY" {
		t.Fatalf("expected a PEM public key, got %q", publicKey)
	}
	parsed, err := x509.ParsePKIXPublicKey(publicBlock.Bytes)
	if err != nil {
		t.Fatalf("public key does not parse: %v", err)
	}
	if !key.PublicKey.Equal(parsed) {
		t.Fatal("the public key does not match the private key")
	}

	// Heredoc values in the test configuration rely on the trailing newline.
	if privateKey[len(privateKey)-1] != '\n' || publicKey[len(publicKey)-1] != '\n' {
		t.Fatal("expected PEM values to end in a newline")
	}

	otherPrivateKey, _ := testAccOAuthClientRSAKeys(t)
	if otherPrivateKey == privateKey {
		t.Fatal("expected a different key on every call")
	}
}

// testAccTFEOAuthClient_rsaKeys is a Bitbucket Data Center client. secret and
// rsaPublicKey are PEM values ending in a newline.
func testAccTFEOAuthClient_rsaKeys(rInt int, secret, rsaPublicKey string) string {
	return fmt.Sprintf(`
resource "tfe_organization" "foobar" {
  name  = "tst-terraform-%d"
  email = "admin@company.com"
}

resource "tfe_oauth_client" "foobar" {
  organization     = tfe_organization.foobar.id
  name             = "foobar_oauth"
  api_url          = "https://bbdc.example.com"
  http_url         = "https://bbdc.example.com"
  service_provider = "bitbucket_data_center"
  key              = "1e4843e138b0d44911a50d15e0f7cee4"
  secret           = <<EOT
%sEOT
  rsa_public_key   = <<EOT
%sEOT
}`, rInt, secret, rsaPublicKey)
}

func testAccTFEOAuthClient_agentPool() string {
	return fmt.Sprintf(`
data "tfe_organization" "foobar" {
  name  = "xxx"
}

data "tfe_agent_pool" "foobar" {
  name = "xxx"
  organization = data.tfe_organization.foobar.name
}

resource "tfe_oauth_client" "foobar" {
  organization     = data.tfe_organization.foobar.name
  api_url          = "https://githubenterprise.xxx/api/v3"
  http_url         = "https://githubenterprise.xxx"
  oauth_token      = "%s"
  service_provider = "github_enterprise"
  agent_pool_id    = data.tfe_agent_pool.foobar.id
}`, envGithubToken)
}

func testAccTFEOAuthClient_updateOAuthTokenID(rInt int, oAuthToken string) string {
	return fmt.Sprintf(`
resource "tfe_organization" "foobar" {
  name  = "tst-terraform-%d"
  email = "admin@company.com"
}
resource "tfe_oauth_client" "foobar" {
  organization     = tfe_organization.foobar.id
  api_url          = "https://api.github.com"
  http_url         = "https://github.com"
  oauth_token      = "%s"
  service_provider = "github"
  organization_scoped = true
}`, rInt, oAuthToken)
}

func TestApplyOAuthClientToModel(t *testing.T) {
	scoped := false

	t.Run("writes what the API returns and keeps the rest", func(t *testing.T) {
		m := modelTFEOAuthClient{
			ID:           types.StringValue("oc-123"),
			Name:         types.StringValue("configured-name"),
			Key:          types.StringValue("key"),
			OAuthToken:   types.StringValue("token"),
			PrivateKey:   types.StringValue("private"),
			Secret:       types.StringValue("secret"),
			RSAPublicKey: types.StringValue("public"),
			AgentPoolID:  types.StringValue("apool-123"),
			ADOOrgName:   types.StringValue("stale"),
		}
		err := applyOAuthClientToModel(&m, &tfe.OAuthClient{
			ID:                 "oc-123",
			APIURL:             "https://api.github.com",
			HTTPURL:            "https://github.com",
			ServiceProvider:    tfe.ServiceProviderGithub,
			OrganizationScoped: &scoped,
			Organization:       &tfe.Organization{Name: "my-org"},
			OAuthTokens:        []*tfe.OAuthToken{{ID: "ot-1"}},
		}, "my-company")
		if err != nil {
			t.Fatal(err)
		}
		if m.Organization.ValueString() != "my-org" || m.APIUrl.ValueString() != "https://api.github.com" || m.HTTPUrl.ValueString() != "https://github.com" {
			t.Errorf("unexpected API values: %+v", m)
		}
		if m.ServiceProvider.ValueString() != "github" || m.OrganizationScoped.IsNull() || m.OrganizationScoped.ValueBool() {
			t.Errorf("unexpected service provider or organization_scoped: %+v", m)
		}
		if m.ADOOrgName.ValueString() != "my-company" || m.OAuthTokenID.ValueString() != "ot-1" {
			t.Errorf("unexpected computed values: %+v", m)
		}
		// Values the API never returns are left alone.
		if m.Name.ValueString() != "configured-name" || m.Key.ValueString() != "key" || m.OAuthToken.ValueString() != "token" ||
			m.PrivateKey.ValueString() != "private" || m.Secret.ValueString() != "secret" || m.RSAPublicKey.ValueString() != "public" ||
			m.AgentPoolID.ValueString() != "apool-123" {
			t.Errorf("values the API does not return were changed: %+v", m)
		}
	})

	t.Run("no token gives an empty token ID, not null", func(t *testing.T) {
		m := modelTFEOAuthClient{}
		if err := applyOAuthClientToModel(&m, &tfe.OAuthClient{Organization: &tfe.Organization{Name: "my-org"}}, ""); err != nil {
			t.Fatal(err)
		}
		if m.OAuthTokenID.IsNull() || m.OAuthTokenID.ValueString() != "" || m.ADOOrgName.IsNull() || m.ADOOrgName.ValueString() != "" {
			t.Errorf("expected empty, non-null token ID and ado_org_name: %+v", m)
		}
	})

	t.Run("nil organization_scoped keeps the previous value", func(t *testing.T) {
		m := modelTFEOAuthClient{OrganizationScoped: types.BoolValue(true)}
		if err := applyOAuthClientToModel(&m, &tfe.OAuthClient{Organization: &tfe.Organization{Name: "my-org"}}, ""); err != nil {
			t.Fatal(err)
		}
		if !m.OrganizationScoped.ValueBool() {
			t.Errorf("expected organization_scoped to stay true, got %s", m.OrganizationScoped)
		}
	})

	t.Run("more than one token errors", func(t *testing.T) {
		m := modelTFEOAuthClient{}
		err := applyOAuthClientToModel(&m, &tfe.OAuthClient{
			Organization: &tfe.Organization{Name: "my-org"},
			OAuthTokens:  []*tfe.OAuthToken{{ID: "ot-1"}, {ID: "ot-2"}},
		}, "")
		if err == nil {
			t.Fatal("expected an error for multiple OAuth tokens")
		}
	})
}

// An empty organization is rejected at validation, for both the resource and
// the data source, before any API call is made.
func TestTFEOAuthClientEmptyOrganizationRejected(t *testing.T) {
	config := testOAuthClientConfiguredClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		http.Error(w, "unexpected request", http.StatusBadRequest)
	}))
	wantError := regexp.MustCompile(`organization\s+must\s+not\s+be\s+an\s+empty\s+string`)

	resource.Test(t, resource.TestCase{
		IsUnitTest:               true,
		ProtoV6ProviderFactories: muxedProvidersWithConfiguredClient(config),
		Steps: []resource.TestStep{
			{
				Config: `
resource "tfe_oauth_client" "test" {
  organization     = ""
  api_url          = "https://api.github.com"
  http_url         = "https://github.com"
  oauth_token      = "token"
  service_provider = "github"
}`,
				ExpectError: wantError,
			},
			{
				Config: `
data "tfe_oauth_client" "test" {
  organization = ""
  name         = "my-client"
}`,
				ExpectError: wantError,
			},
		},
	})
}
