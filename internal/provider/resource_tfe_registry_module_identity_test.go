// Copyright IBM Corp. 2018, 2026
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	tfe "github.com/hashicorp/go-tfe"
	"github.com/hashicorp/terraform-plugin-go/tfprotov5"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

const (
	testRMHostname = "tfe.example.com"
	testRMOrg      = "my-org"
	testRMID       = "mod-abc123"
	testRMName     = "example"
	testRMProvider = "aws"
	testRMType     = "tfe_registry_module"
)

func correctRMIdentity() map[string]interface{} {
	return map[string]interface{}{
		"id":              testRMID,
		"hostname":        testRMHostname,
		"organization":    testRMOrg,
		"registry_name":   "private",
		"namespace":       testRMOrg,
		"name":            testRMName,
		"module_provider": testRMProvider,
	}
}

func allNullRMIdentity() map[string]interface{} {
	identity := map[string]interface{}{}
	for _, attribute := range registryModuleIdentityAttributes {
		identity[attribute] = nil
	}
	return identity
}

func withRMIdentity(changes map[string]interface{}) map[string]interface{} {
	identity := correctRMIdentity()
	for k, v := range changes {
		identity[k] = v
	}
	return identity
}

func TestUpgradeRegistryModuleIdentityV0(t *testing.T) {
	cases := map[string]struct {
		stored map[string]interface{}
		want   map[string]interface{}
	}{
		"empty namespace and registry_name (pre-0.33.0 state or 4-part import)": {
			stored: withRMIdentity(map[string]interface{}{"namespace": "", "registry_name": ""}),
			want:   allNullRMIdentity(),
		},
		"empty namespace": {
			stored: withRMIdentity(map[string]interface{}{"namespace": ""}),
			want:   allNullRMIdentity(),
		},
		"empty registry_name": {
			stored: withRMIdentity(map[string]interface{}{"registry_name": ""}),
			want:   allNullRMIdentity(),
		},
		"null namespace and registry_name": {
			stored: withRMIdentity(map[string]interface{}{"namespace": nil, "registry_name": nil}),
			want:   allNullRMIdentity(),
		},
		"missing namespace and registry_name": {
			stored: func() map[string]interface{} {
				identity := correctRMIdentity()
				delete(identity, "namespace")
				delete(identity, "registry_name")
				return identity
			}(),
			want: allNullRMIdentity(),
		},
		"organization and namespace in non-canonical case (6-part import)": {
			stored: withRMIdentity(map[string]interface{}{"organization": "My-Org", "namespace": "My-Org"}),
			want:   allNullRMIdentity(),
		},
		"organization in non-canonical case": {
			stored: withRMIdentity(map[string]interface{}{"organization": "MY-ORG"}),
			want:   allNullRMIdentity(),
		},
		"non-canonical organization with empty namespace (4-part import)": {
			stored: withRMIdentity(map[string]interface{}{"organization": "My-Org", "namespace": "", "registry_name": ""}),
			want:   allNullRMIdentity(),
		},
		"correct private module identity": {
			stored: correctRMIdentity(),
			want:   correctRMIdentity(),
		},
		"correct public module identity": {
			stored: withRMIdentity(map[string]interface{}{"registry_name": "public", "namespace": "terraform-aws-modules", "name": "vpc"}),
			want:   withRMIdentity(map[string]interface{}{"registry_name": "public", "namespace": "terraform-aws-modules", "name": "vpc"}),
		},
		"correct public module identity with an uppercase namespace": {
			stored: withRMIdentity(map[string]interface{}{"registry_name": "public", "namespace": "Azure", "name": "network"}),
			want:   withRMIdentity(map[string]interface{}{"registry_name": "public", "namespace": "Azure", "name": "network"}),
		},
		"private module namespace in non-canonical case": {
			stored: withRMIdentity(map[string]interface{}{"namespace": "My-Org"}),
			want:   allNullRMIdentity(),
		},
		"correct identity without a hostname": {
			stored: withRMIdentity(map[string]interface{}{"hostname": nil}),
			want:   withRMIdentity(map[string]interface{}{"hostname": nil}),
		},
		"all-null identity": {
			stored: allNullRMIdentity(),
			want:   allNullRMIdentity(),
		},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			got, err := upgradeRegistryModuleIdentityV0(context.Background(), tc.stored, nil)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("upgraded identity\n got: %#v\nwant: %#v", got, tc.want)
			}
		})
	}

	t.Run("nil identity", func(t *testing.T) {
		got, err := upgradeRegistryModuleIdentityV0(context.Background(), nil, nil)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got != nil {
			t.Fatalf("expected nil, got %#v", got)
		}
	})
}

// HCP Terraform matches the organization in a module path case-insensitively
// and answers with the canonical, lowercase name.
func newRegistryModuleTestServer(t *testing.T) tfprotov5.ProviderServer {
	t.Helper()

	moduleJSON := fmt.Sprintf(`{
  "data": {
    "id": %q,
    "type": "registry-modules",
    "attributes": {
      "name": %q,
      "provider": %q,
      "registry-name": "private",
      "namespace": %q,
      "no-code": false,
      "publishing-mechanism": "git_tag",
      "status": "setup_complete"
    },
    "relationships": {
      "organization": {"data": {"id": %q, "type": "organizations"}}
    }
  }
}`, testRMID, testRMName, testRMProvider, testRMOrg, testRMOrg)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/vnd.api+json")
		w.Header().Set("TFP-API-Version", "2.6")
		if r.URL.Path == "/api/v2/ping" {
			w.WriteHeader(http.StatusNoContent)
			return
		}

		want := fmt.Sprintf("/api/v2/organizations/%s/registry-modules/private/%s/%s/%s", testRMOrg, testRMOrg, testRMName, testRMProvider)
		if r.Method == http.MethodGet && strings.EqualFold(r.URL.Path, want) {
			_, _ = w.Write([]byte(moduleJSON))
			return
		}

		t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
		w.WriteHeader(http.StatusNotFound)
	}))
	t.Cleanup(server.Close)

	client, err := tfe.NewClient(&tfe.Config{Address: server.URL, Token: "not-a-token"})
	if err != nil {
		t.Fatalf("error creating tfe client: %v", err)
	}

	p := &schema.Provider{
		ResourcesMap: map[string]*schema.Resource{
			testRMType: resourceTFERegistryModule(),
		},
	}
	p.SetMeta(ConfiguredClient{Client: client, Hostname: testRMHostname})

	return schema.NewGRPCProviderServer(p)
}

type rmTestServer struct {
	t      *testing.T
	server tfprotov5.ProviderServer
}

func (s rmTestServer) schemas() (tftypes.Type, tftypes.Type) {
	s.t.Helper()
	ctx := context.Background()

	schemaResp, err := s.server.GetProviderSchema(ctx, &tfprotov5.GetProviderSchemaRequest{})
	if err != nil || hasErrorDiags(schemaResp.Diagnostics) {
		s.t.Fatalf("GetProviderSchema: %v %v", err, schemaResp.Diagnostics)
	}
	identityResp, err := s.server.GetResourceIdentitySchemas(ctx, &tfprotov5.GetResourceIdentitySchemasRequest{})
	if err != nil || hasErrorDiags(identityResp.Diagnostics) {
		s.t.Fatalf("GetResourceIdentitySchemas: %v %v", err, identityResp.Diagnostics)
	}

	return schemaResp.ResourceSchemas[testRMType].ValueType(), identityResp.IdentitySchemas[testRMType].ValueType()
}

func (s rmTestServer) identityVersion() int64 {
	s.t.Helper()
	resp, err := s.server.GetResourceIdentitySchemas(context.Background(), &tfprotov5.GetResourceIdentitySchemasRequest{})
	if err != nil || hasErrorDiags(resp.Diagnostics) {
		s.t.Fatalf("GetResourceIdentitySchemas: %v %v", err, resp.Diagnostics)
	}
	return resp.IdentitySchemas[testRMType].Version
}

func (s rmTestServer) upgrade(stateJSON map[string]interface{}, identityJSON map[string]interface{}, identityVersion int64) (*tfprotov5.DynamicValue, *tfprotov5.ResourceIdentityData) {
	s.t.Helper()
	ctx := context.Background()

	rawState, err := json.Marshal(stateJSON)
	if err != nil {
		s.t.Fatal(err)
	}
	stateResp, err := s.server.UpgradeResourceState(ctx, &tfprotov5.UpgradeResourceStateRequest{
		TypeName: testRMType,
		Version:  0,
		RawState: &tfprotov5.RawState{JSON: rawState},
	})
	if err != nil || hasErrorDiags(stateResp.Diagnostics) {
		s.t.Fatalf("UpgradeResourceState: %v %v", err, diagSummaries(stateResp.Diagnostics))
	}

	if identityJSON == nil {
		return stateResp.UpgradedState, nil
	}

	rawIdentity, err := json.Marshal(identityJSON)
	if err != nil {
		s.t.Fatal(err)
	}
	identityResp, err := s.server.UpgradeResourceIdentity(ctx, &tfprotov5.UpgradeResourceIdentityRequest{
		TypeName:    testRMType,
		Version:     identityVersion,
		RawIdentity: &tfprotov5.RawState{JSON: rawIdentity},
	})
	if err != nil || hasErrorDiags(identityResp.Diagnostics) {
		s.t.Fatalf("UpgradeResourceIdentity: %v %v", err, diagSummaries(identityResp.Diagnostics))
	}

	return stateResp.UpgradedState, identityResp.UpgradedIdentity
}

func (s rmTestServer) importID(id string) (*tfprotov5.DynamicValue, *tfprotov5.ResourceIdentityData) {
	s.t.Helper()
	ctx := context.Background()

	importResp, err := s.server.ImportResourceState(ctx, &tfprotov5.ImportResourceStateRequest{
		TypeName: testRMType,
		ID:       id,
	})
	if err != nil || hasErrorDiags(importResp.Diagnostics) {
		s.t.Fatalf("ImportResourceState: %v %v", err, diagSummaries(importResp.Diagnostics))
	}
	if len(importResp.ImportedResources) != 1 {
		s.t.Fatalf("expected 1 imported resource, got %d", len(importResp.ImportedResources))
	}
	imported := importResp.ImportedResources[0]

	state, identity, diags := s.read(imported.State, imported.Identity, imported.Private)
	if hasErrorDiags(diags) {
		s.t.Fatalf("Read following import: %v", diagSummaries(diags))
	}
	return state, identity
}

func (s rmTestServer) read(state *tfprotov5.DynamicValue, identity *tfprotov5.ResourceIdentityData, private []byte) (*tfprotov5.DynamicValue, *tfprotov5.ResourceIdentityData, []*tfprotov5.Diagnostic) {
	s.t.Helper()
	resp, err := s.server.ReadResource(context.Background(), &tfprotov5.ReadResourceRequest{
		TypeName:        testRMType,
		CurrentState:    state,
		CurrentIdentity: identity,
		Private:         private,
	})
	if err != nil {
		s.t.Fatalf("ReadResource: %v", err)
	}
	return resp.NewState, resp.NewIdentity, resp.Diagnostics
}

func (s rmTestServer) refreshAndPlan(n int, state *tfprotov5.DynamicValue, identity *tfprotov5.ResourceIdentityData) (*tfprotov5.DynamicValue, *tfprotov5.ResourceIdentityData) {
	s.t.Helper()
	ctx := context.Background()
	stateType, _ := s.schemas()

	for i := 1; i <= n; i++ {
		var diags []*tfprotov5.Diagnostic
		state, identity, diags = s.read(state, identity, nil)
		if hasErrorDiags(diags) {
			s.t.Fatalf("refresh %d: %v", i, diagSummaries(diags))
		}
		if identity == nil {
			s.t.Fatalf("refresh %d: no identity returned", i)
		}

		planResp, err := s.server.PlanResourceChange(ctx, &tfprotov5.PlanResourceChangeRequest{
			TypeName:         testRMType,
			PriorState:       state,
			ProposedNewState: state,
			Config:           state,
			PriorIdentity:    identity,
		})
		if err != nil || hasErrorDiags(planResp.Diagnostics) {
			s.t.Fatalf("plan %d: %v %v", i, err, diagSummaries(planResp.Diagnostics))
		}
		if len(planResp.RequiresReplace) > 0 {
			s.t.Fatalf("plan %d: unexpected replacement of %v", i, planResp.RequiresReplace)
		}
		prior, err := state.Unmarshal(stateType)
		if err != nil {
			s.t.Fatal(err)
		}
		planned, err := planResp.PlannedState.Unmarshal(stateType)
		if err != nil {
			s.t.Fatal(err)
		}
		if !prior.Equal(planned) {
			s.t.Fatalf("plan %d: expected an empty plan\nprior:   %s\nplanned: %s", i, prior, planned)
		}
		if planResp.PlannedIdentity != nil {
			identity = planResp.PlannedIdentity
		}
	}

	return state, identity
}

func (s rmTestServer) assertIdentity(identity *tfprotov5.ResourceIdentityData, want map[string]interface{}) {
	s.t.Helper()
	_, identityType := s.schemas()

	value, err := identity.IdentityData.Unmarshal(identityType)
	if err != nil {
		s.t.Fatal(err)
	}
	var attributes map[string]tftypes.Value
	if err := value.As(&attributes); err != nil {
		s.t.Fatal(err)
	}
	got := map[string]interface{}{}
	for name, attribute := range attributes {
		if attribute.IsNull() {
			got[name] = nil
			continue
		}
		var str string
		if err := attribute.As(&str); err != nil {
			s.t.Fatal(err)
		}
		got[name] = str
	}
	if !reflect.DeepEqual(got, want) {
		s.t.Fatalf("identity\n got: %#v\nwant: %#v", got, want)
	}
}

func (s rmTestServer) assertStateAttributes(state *tfprotov5.DynamicValue, want map[string]string) {
	s.t.Helper()
	stateType, _ := s.schemas()

	value, err := state.Unmarshal(stateType)
	if err != nil {
		s.t.Fatal(err)
	}
	var attributes map[string]tftypes.Value
	if err := value.As(&attributes); err != nil {
		s.t.Fatal(err)
	}
	for name, wantValue := range want {
		var got string
		if err := attributes[name].As(&got); err != nil {
			s.t.Fatalf("attribute %s: %v", name, err)
		}
		if got != wantValue {
			s.t.Fatalf("attribute %s: got %q, want %q", name, got, wantValue)
		}
	}
}

func hasErrorDiags(diags []*tfprotov5.Diagnostic) bool {
	for _, d := range diags {
		if d.Severity == tfprotov5.DiagnosticSeverityError {
			return true
		}
	}
	return false
}

func diagSummaries(diags []*tfprotov5.Diagnostic) []string {
	summaries := make([]string, 0, len(diags))
	for _, d := range diags {
		summaries = append(summaries, d.Summary+": "+d.Detail)
	}
	return summaries
}

func rmStateJSON(organization string, namespace, registryName *string) map[string]interface{} {
	state := map[string]interface{}{
		"id":                   testRMID,
		"organization":         organization,
		"name":                 testRMName,
		"module_provider":      testRMProvider,
		"publishing_mechanism": "git_tag",
		"no_code":              false,
		"vcs_repo":             []interface{}{},
		"test_config":          []interface{}{},
		"initial_version":      nil,
	}
	if namespace != nil {
		state["namespace"] = *namespace
	}
	if registryName != nil {
		state["registry_name"] = *registryName
	}
	return state
}

var canonicalRMAttributes = map[string]string{
	"organization":  testRMOrg,
	"namespace":     testRMOrg,
	"registry_name": "private",
}

func TestRegistryModuleIdentity_SchemaVersion(t *testing.T) {
	s := rmTestServer{t: t, server: newRegistryModuleTestServer(t)}
	if got := s.identityVersion(); got != 1 {
		t.Fatalf("expected identity schema version 1, got %d", got)
	}
}

func TestRegistryModuleIdentity_UpgradeFromPre033State(t *testing.T) {
	s := rmTestServer{t: t, server: newRegistryModuleTestServer(t)}

	state, identity := s.upgrade(rmStateJSON(testRMOrg, nil, nil), nil, 0)
	if identity != nil {
		t.Fatalf("expected no identity before the first refresh, got %v", identity)
	}

	state, identity = s.refreshAndPlan(3, state, identity)

	s.assertIdentity(identity, correctRMIdentity())
	s.assertStateAttributes(state, canonicalRMAttributes)
}

func TestRegistryModuleIdentity_ImportWith4PartID(t *testing.T) {
	s := rmTestServer{t: t, server: newRegistryModuleTestServer(t)}

	state, identity := s.importID(fmt.Sprintf("%s/%s/%s/%s", testRMOrg, testRMName, testRMProvider, testRMID))
	s.assertIdentity(identity, correctRMIdentity())

	state, identity = s.refreshAndPlan(2, state, identity)
	s.assertIdentity(identity, correctRMIdentity())
	s.assertStateAttributes(state, canonicalRMAttributes)
}

func TestRegistryModuleIdentity_ImportWith6PartIDInNonCanonicalCase(t *testing.T) {
	s := rmTestServer{t: t, server: newRegistryModuleTestServer(t)}

	upper := strings.ToUpper(testRMOrg)
	state, identity := s.importID(fmt.Sprintf("%s/private/%s/%s/%s/%s", upper, upper, testRMName, testRMProvider, testRMID))
	s.assertIdentity(identity, correctRMIdentity())

	state, identity = s.refreshAndPlan(2, state, identity)
	s.assertIdentity(identity, correctRMIdentity())
	s.assertStateAttributes(state, canonicalRMAttributes)
}

func TestRegistryModuleIdentity_ImportWithCanonical6PartID(t *testing.T) {
	s := rmTestServer{t: t, server: newRegistryModuleTestServer(t)}

	state, identity := s.importID(fmt.Sprintf("%s/private/%s/%s/%s/%s", testRMOrg, testRMOrg, testRMName, testRMProvider, testRMID))
	s.assertIdentity(identity, correctRMIdentity())

	_, identity = s.refreshAndPlan(2, state, identity)
	s.assertIdentity(identity, correctRMIdentity())
}

func TestRegistryModuleIdentity_ImportByIdentity(t *testing.T) {
	s := rmTestServer{t: t, server: newRegistryModuleTestServer(t)}
	_, identityType := s.schemas()

	attributes := map[string]tftypes.Value{}
	for name, value := range correctRMIdentity() {
		attributes[name] = tftypes.NewValue(tftypes.String, value)
	}
	identityValue, err := tfprotov5.NewDynamicValue(identityType, tftypes.NewValue(identityType, attributes))
	if err != nil {
		t.Fatal(err)
	}

	importResp, err := s.server.ImportResourceState(context.Background(), &tfprotov5.ImportResourceStateRequest{
		TypeName: testRMType,
		Identity: &tfprotov5.ResourceIdentityData{IdentityData: &identityValue},
	})
	if err != nil || hasErrorDiags(importResp.Diagnostics) {
		t.Fatalf("ImportResourceState: %v %v", err, diagSummaries(importResp.Diagnostics))
	}
	imported := importResp.ImportedResources[0]
	state, identity, diags := s.read(imported.State, imported.Identity, imported.Private)
	if hasErrorDiags(diags) {
		t.Fatalf("Read following import: %v", diagSummaries(diags))
	}
	s.assertIdentity(identity, correctRMIdentity())

	_, identity = s.refreshAndPlan(2, state, identity)
	s.assertIdentity(identity, correctRMIdentity())
}

func TestRegistryModuleIdentity_UpgradeRepairsBrokenStoredIdentity(t *testing.T) {
	empty := ""
	private := "private"
	org := testRMOrg
	upper := strings.ToUpper(testRMOrg)

	cases := map[string]struct {
		state    map[string]interface{}
		identity map[string]interface{}
	}{
		"empty namespace and registry_name": {
			state:    rmStateJSON(org, &org, &private),
			identity: withRMIdentity(map[string]interface{}{"namespace": "", "registry_name": ""}),
		},
		"empty namespace and registry_name in state and identity": {
			state:    rmStateJSON(org, &empty, &empty),
			identity: withRMIdentity(map[string]interface{}{"namespace": "", "registry_name": ""}),
		},
		"organization and namespace in non-canonical case": {
			state:    rmStateJSON(org, &org, &private),
			identity: withRMIdentity(map[string]interface{}{"organization": upper, "namespace": upper}),
		},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			s := rmTestServer{t: t, server: newRegistryModuleTestServer(t)}

			state, identity := s.upgrade(tc.state, tc.identity, 0)
			s.assertIdentity(identity, allNullRMIdentity())

			state, identity = s.refreshAndPlan(3, state, identity)
			s.assertIdentity(identity, correctRMIdentity())
			s.assertStateAttributes(state, canonicalRMAttributes)
		})
	}
}

func TestRegistryModuleIdentity_UpgradeKeepsCorrectIdentity(t *testing.T) {
	s := rmTestServer{t: t, server: newRegistryModuleTestServer(t)}
	org := testRMOrg
	private := "private"

	state, identity := s.upgrade(rmStateJSON(org, &org, &private), correctRMIdentity(), 0)
	s.assertIdentity(identity, correctRMIdentity())

	_, identity = s.refreshAndPlan(3, state, identity)
	s.assertIdentity(identity, correctRMIdentity())
}

func TestRegistryModuleIdentity_BrokenIdentityFailsRefreshWithoutUpgrade(t *testing.T) {
	s := rmTestServer{t: t, server: newRegistryModuleTestServer(t)}
	org := testRMOrg
	private := "private"
	broken := withRMIdentity(map[string]interface{}{"namespace": "", "registry_name": ""})

	// The SDK runs identity upgraders only for versions below the current one.
	state, identity := s.upgrade(rmStateJSON(org, &org, &private), broken, 1)
	s.assertIdentity(identity, broken)

	_, _, diags := s.read(state, identity, nil)
	if !hasErrorDiags(diags) || !strings.Contains(strings.Join(diagSummaries(diags), "\n"), "Unexpected Identity Change") {
		t.Fatalf("expected an Unexpected Identity Change error, got %v", diagSummaries(diags))
	}
}
