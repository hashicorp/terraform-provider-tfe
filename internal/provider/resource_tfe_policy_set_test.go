// Copyright IBM Corp. 2018, 2026
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"errors"
	"fmt"
	"math/rand"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/hashicorp/go-cty/cty"
	tfe "github.com/hashicorp/go-tfe"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/retry"
	sdkterraform "github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfversion"
)

func TestAccTFEPolicySet_basic(t *testing.T) {
	tfeClient, err := getClientUsingEnv()
	if err != nil {
		t.Fatal(err)
	}

	org, orgCleanup := createBusinessOrganization(t, tfeClient)
	t.Cleanup(orgCleanup)

	policySet := &tfe.PolicySet{}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccMuxedProviders,
		CheckDestroy:             testAccCheckTFEPolicySetDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccTFEPolicySet_basic(org.Name),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckTFEPolicySetExists("tfe_policy_set.foobar", policySet),
					testAccCheckTFEPolicySetAttributes(policySet),
					resource.TestCheckResourceAttr(
						"tfe_policy_set.foobar", "name", "tst-terraform"),
					resource.TestCheckResourceAttr(
						"tfe_policy_set.foobar", "description", "Policy Set"),
					resource.TestCheckResourceAttr(
						"tfe_policy_set.foobar", "global", "false"),
					resource.TestCheckResourceAttr(
						"tfe_policy_set.foobar", "agent_enabled", "false"),
					resource.TestCheckResourceAttr(
						"tfe_policy_set.foobar", "policy_ids.#", "1"),
				),
			},
		},
	})
}

func TestAccTFEPolicySet_pinnedPolicyRuntimeVersion(t *testing.T) {
	tfeClient, err := getClientUsingEnv()
	if err != nil {
		t.Fatal(err)
	}

	sha := genSentinelSha(t, "secret", "data")
	version := genSafeRandomSentinelVersion()

	adminClient := tfeClient
	if !enterpriseEnabled() {
		adminClient = testAdminClient(t, versionMaintenanceAdmin)
	}

	opts := tfe.AdminSentinelVersionCreateOptions{
		Version: version,
		SHA:     sha,
		URL:     "https://hashicorp.com",
	}

	tool, err := adminClient.Admin.SentinelVersions.Create(context.Background(), opts)
	if err != nil {
		t.Fatal(err)
	}

	org, orgCleanup := createBusinessOrganization(t, tfeClient)
	t.Cleanup(orgCleanup)

	policySet := &tfe.PolicySet{}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccMuxedProviders,
		CheckDestroy:             testAccCheckTFEPolicySetDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccTFEPolicySet_pinnedPolicyRuntimeVersion(org.Name, tool.Version),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckTFEPolicySetExists("tfe_policy_set.foobar", policySet),
					testAccCheckTFEPolicySetAttributes(policySet),
					resource.TestCheckResourceAttr(
						"tfe_policy_set.foobar", "name", "tst-terraform"),
					resource.TestCheckResourceAttr(
						"tfe_policy_set.foobar", "description", "Policy Set"),
					resource.TestCheckResourceAttr(
						"tfe_policy_set.foobar", "global", "false"),
					resource.TestCheckResourceAttr(
						"tfe_policy_set.foobar", "agent_enabled", "true"),
					resource.TestCheckResourceAttr(
						"tfe_policy_set.foobar", "policy_tool_version", version),
					resource.TestCheckResourceAttr(
						"tfe_policy_set.foobar", "policy_ids.#", "1"),
				),
			},
		},
	})
}

func TestAccTFEPolicySetOPA_basic(t *testing.T) {
	tfeClient, err := getClientUsingEnv()
	if err != nil {
		t.Fatal(err)
	}

	sha := genSentinelSha(t, "secret", "data")
	version := genSafeRandomOPAVersion()

	org, orgCleanup := createBusinessOrganization(t, tfeClient)
	t.Cleanup(orgCleanup)

	policySet := &tfe.PolicySet{}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccMuxedProviders,
		CheckDestroy:             testAccCheckTFEPolicySetDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccTFEPolicySetOPA_basic(org.Name, version, sha),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckTFEPolicySetExists("tfe_policy_set.foobar", policySet),
					testAccCheckTFEPolicySetAttributes(policySet),
					resource.TestCheckResourceAttr(
						"tfe_policy_set.foobar", "name", "tst-terraform"),
					resource.TestCheckResourceAttr(
						"tfe_policy_set.foobar", "kind", "opa"),
					resource.TestCheckResourceAttr(
						"tfe_policy_set.foobar", "overridable", "true"),
					resource.TestCheckResourceAttr(
						"tfe_policy_set.foobar", "agent_enabled", "true"),
					resource.TestCheckResourceAttr(
						"tfe_policy_set.foobar", "policy_tool_version", version),
					resource.TestCheckResourceAttr(
						"tfe_policy_set.foobar", "description", "Policy Set"),
					resource.TestCheckResourceAttr(
						"tfe_policy_set.foobar", "global", "false"),
				),
			},
		},
	})
}

func TestAccTFEPolicySetTFPolicy_basic(t *testing.T) {
	orgName := "tst-" + randomString(t)
	policySet := &tfe.PolicySet{}
	deletedPolicySet := &tfe.PolicySet{}
	resourceName := "tfe_policy_set.foobar-tfpolicy"

	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccPreCheck(t)
			testAccCreateTFPolicyOrganizationNamed(t, orgName)
		},
		ProtoV6ProviderFactories: testAccMuxedProviders,
		CheckDestroy:             testAccCheckTFEPolicySetDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccTFEPolicySetTFPolicy_basic(orgName),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckTFEPolicySetExists(resourceName, policySet),
					testAccCheckTFEPolicySetKind(policySet, tfe.TFPolicy),
					testAccCheckTFEPolicySetNotOverridable(policySet),
					resource.TestCheckResourceAttr(resourceName, "name", "tst-terraform-tfpolicy"),
					resource.TestCheckResourceAttr(resourceName, "description", "TFPolicy Policy Set"),
					resource.TestCheckResourceAttr(resourceName, "kind", "tfpolicy"),
					resource.TestCheckResourceAttr(resourceName, "global", "false"),
					resource.TestCheckResourceAttr(resourceName, "overridable", "false"),
					resource.TestCheckResourceAttrSet(resourceName, "agent_enabled"),
					resource.TestCheckResourceAttr(resourceName, "policy_tool_version", "latest"),
				),
			},
			{
				Config: testAccTFEPolicySetTFPolicy_updated(orgName, true),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(resourceName, plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrPtr(resourceName, "id", &policySet.ID),
					testAccCheckTFEPolicySetExists(resourceName, policySet),
					testAccCheckTFEPolicySetKind(policySet, tfe.TFPolicy),
					testAccCheckTFEPolicySetNotOverridable(policySet),
					resource.TestCheckResourceAttr(resourceName, "name", "tst-terraform-tfpolicy-updated"),
					resource.TestCheckResourceAttr(resourceName, "description", "Updated TFPolicy Policy Set"),
					resource.TestCheckResourceAttr(resourceName, "global", "true"),
					resource.TestCheckResourceAttr(resourceName, "overridable", "false"),
				),
			},
			{
				ResourceName:      resourceName,
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config: testAccTFEPolicySetTFPolicy_updated(orgName, false),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(resourceName, plancheck.ResourceActionUpdate),
					},
					PostApplyPostRefresh: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
				Check: resource.ComposeTestCheckFunc(
					testAccCheckTFEPolicySetExists(resourceName, policySet),
					testAccCheckTFEPolicySetKind(policySet, tfe.TFPolicy),
					resource.TestCheckResourceAttr(resourceName, "global", "false"),
				),
			},
			{
				Config: testAccTFEPolicySetTFPolicy_updated(orgName, false),
				PreConfig: func() {
					*deletedPolicySet = *policySet
					testAccDeletePolicySetOutOfBand(t, policySet.ID)
				},
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(resourceName, plancheck.ResourceActionCreate),
					},
				},
				Check: resource.ComposeTestCheckFunc(
					testAccCheckTFEPolicySetExists(resourceName, policySet),
					testAccCheckTFEPolicySetKind(policySet, tfe.TFPolicy),
					testAccCheckTFEPolicySetRecreated(deletedPolicySet, policySet),
				),
			},
		},
	})
}

func testAccCreateOrganizationNamed(t *testing.T, orgName string) *tfe.Organization {
	t.Helper()

	client, err := getClientUsingEnv()
	if err != nil {
		t.Fatal(err)
	}

	org, orgCleanup := createOrganization(t, client, tfe.OrganizationCreateOptions{
		Name:  tfe.String(orgName),
		Email: tfe.String(fmt.Sprintf("%s@tfe.local", orgName)),
	})
	t.Cleanup(orgCleanup)

	return org
}

const minTFEVersionTFPolicy = "2.1.0"

// testAccCreateTFPolicyOrganizationNamed skips the test on Terraform Enterprise
// older than v2.1.0, then creates a Business plan organization for tfpolicy tests.
func testAccCreateTFPolicyOrganizationNamed(t *testing.T, orgName string) {
	t.Helper()

	pc, err := getProviderClientUsingEnv()
	if err != nil {
		t.Fatalf("failed to build client: %v", err)
	}
	client := ConfiguredClient{Client: pc.TfeClient, ClientV2: pc.TFEClientV2, Hostname: pc.Hostname}
	supported, err := client.MeetsMinRemoteTFEVersion(minTFEVersionTFPolicy)
	if err != nil {
		t.Fatalf("failed to check Terraform Enterprise version: %v", err)
	}
	if !supported {
		t.Skipf("Terraform policy (tfpolicy) policy sets require Terraform Enterprise %s or later, got %s",
			minTFEVersionTFPolicy, client.RemoteTFEVersion())
	}

	org := testAccCreateOrganizationNamed(t, orgName)
	newSubscriptionUpdater(org).WithBusinessPlan().Update(t)
}

func testAccDeletePolicySetOutOfBand(t *testing.T, policySetID string) {
	t.Helper()

	client, err := getClientUsingEnv()
	if err != nil {
		t.Fatal(err)
	}

	if err := client.PolicySets.Delete(ctx, policySetID); err != nil {
		t.Fatalf("error deleting policy set %s: %v", policySetID, err)
	}

	// Wait for the deletion to be visible so the next refresh does not race replica lag.
	err = retry.RetryContext(ctx, 30*time.Second, func() *retry.RetryError {
		_, err := client.PolicySets.Read(ctx, policySetID)
		if errors.Is(err, tfe.ErrResourceNotFound) {
			return nil
		}
		if err != nil {
			return retry.NonRetryableError(err)
		}
		return retry.RetryableError(fmt.Errorf("policy set %s still exists", policySetID))
	})
	if err != nil {
		t.Fatal(err)
	}
}

func testAccCheckTFEPolicySetNotOverridable(policySet *tfe.PolicySet) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		if policySet.Overridable != nil && *policySet.Overridable {
			return fmt.Errorf("expected TFPolicy policy set %s not to be overridable", policySet.ID)
		}

		return nil
	}
}

func TestAccTFEPolicySetTFPolicy_unsupportedAttributes(t *testing.T) {
	for _, attribute := range []string{"agent_enabled", "overridable"} {
		for _, value := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/%t", attribute, value), func(t *testing.T) {
				resource.Test(t, resource.TestCase{
					PreCheck:                 func() { testAccPreCheck(t) },
					ProtoV6ProviderFactories: testAccMuxedProviders,
					Steps: []resource.TestStep{
						{
							Config: fmt.Sprintf(`
resource "tfe_policy_set" "test" {
  name         = "tst-tfpolicy-invalid"
  organization = "unused-for-plan-validation"
  kind         = "tfpolicy"
  %s = %t
}`, attribute, value),
							PlanOnly:    true,
							ExpectError: regexp.MustCompile(attribute + ` is not supported when kind is "tfpolicy"`),
						},
					},
				})
			})
		}
	}
}

func TestAccTFEPolicySetTFPolicy_unsupportedDeferredAttributes(t *testing.T) {
	for _, attribute := range []string{"agent_enabled", "overridable"} {
		for _, value := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/%t", attribute, value), func(t *testing.T) {
				resource.Test(t, resource.TestCase{
					PreCheck:                 func() { testAccPreCheck(t) },
					ProtoV6ProviderFactories: testAccMuxedProviders,
					TerraformVersionChecks: []tfversion.TerraformVersionCheck{
						tfversion.SkipBelow(tfversion.Version1_4_0),
					},
					Steps: []resource.TestStep{
						{
							// terraform_data.output is unknown during plan, so validation is deferred to apply.
							Config: fmt.Sprintf(`
resource "terraform_data" "test" {
  input = %t
}

resource "tfe_policy_set" "test" {
  name         = "tst-tfpolicy-invalid"
  organization = "unused-for-apply-validation"
  kind         = "tfpolicy"
  %s = terraform_data.test.output
}`, value, attribute),
							ExpectError: regexp.MustCompile(attribute + ` is not supported when kind is "tfpolicy"`),
						},
					},
				})
			})
		}
	}
}

func TestAccTFEPolicySetTFPolicy_managedToolVersion(t *testing.T) {
	orgName := "tst-" + randomString(t)
	policySet := &tfe.PolicySet{}
	resourceName := "tfe_policy_set.foobar-tfpolicy"

	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccPreCheck(t)
			testAccCreateTFPolicyOrganizationNamed(t, orgName)
		},
		ProtoV6ProviderFactories: testAccMuxedProviders,
		CheckDestroy:             testAccCheckTFEPolicySetDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccTFEPolicySetTFPolicy_managedToolVersion(orgName),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PostApplyPostRefresh: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
				Check: resource.ComposeTestCheckFunc(
					testAccCheckTFEPolicySetExists(resourceName, policySet),
					testAccCheckTFEPolicySetKind(policySet, tfe.TFPolicy),
					resource.TestCheckResourceAttr(resourceName, "kind", "tfpolicy"),
					resource.TestCheckResourceAttr(resourceName, "policy_tool_version", "managed"),
				),
			},
			{
				ResourceName:      resourceName,
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

func TestAccTFEPolicySetTFPolicy_workspaceIDs(t *testing.T) {
	orgName := "tst-" + randomString(t)
	policySet := &tfe.PolicySet{}
	resourceName := "tfe_policy_set.foobar-tfpolicy"

	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccPreCheck(t)
			testAccCreateTFPolicyOrganizationNamed(t, orgName)
		},
		ProtoV6ProviderFactories: testAccMuxedProviders,
		CheckDestroy:             testAccCheckTFEPolicySetDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccTFEPolicySetTFPolicy_workspaceIDs(orgName, "tfe_workspace.foo.id"),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckTFEPolicySetExists(resourceName, policySet),
					testAccCheckTFEPolicySetKind(policySet, tfe.TFPolicy),
					testAccCheckTFEPolicySetWorkspaceCount(policySet, 1),
					resource.TestCheckResourceAttr(resourceName, "global", "false"),
					resource.TestCheckResourceAttr(resourceName, "workspace_ids.#", "1"),
					resource.TestCheckTypeSetElemAttrPair(resourceName, "workspace_ids.*", "tfe_workspace.foo", "id"),
				),
			},
			{
				Config: testAccTFEPolicySetTFPolicy_workspaceIDs(orgName, "tfe_workspace.foo.id, tfe_workspace.bar.id"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(resourceName, plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrPtr(resourceName, "id", &policySet.ID),
					testAccCheckTFEPolicySetExists(resourceName, policySet),
					testAccCheckTFEPolicySetWorkspaceCount(policySet, 2),
					resource.TestCheckResourceAttr(resourceName, "workspace_ids.#", "2"),
					resource.TestCheckTypeSetElemAttrPair(resourceName, "workspace_ids.*", "tfe_workspace.foo", "id"),
					resource.TestCheckTypeSetElemAttrPair(resourceName, "workspace_ids.*", "tfe_workspace.bar", "id"),
				),
			},
			{
				Config: testAccTFEPolicySetTFPolicy_workspaceIDs(orgName, "tfe_workspace.bar.id"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(resourceName, plancheck.ResourceActionUpdate),
					},
					PostApplyPostRefresh: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
				Check: resource.ComposeTestCheckFunc(
					testAccCheckTFEPolicySetExists(resourceName, policySet),
					testAccCheckTFEPolicySetWorkspaceCount(policySet, 1),
					resource.TestCheckResourceAttr(resourceName, "workspace_ids.#", "1"),
					resource.TestCheckTypeSetElemAttrPair(resourceName, "workspace_ids.*", "tfe_workspace.bar", "id"),
				),
			},
			{
				ResourceName:      resourceName,
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

func TestAccTFEPolicySetTFPolicy_vcs(t *testing.T) {
	orgName := "tst-" + randomString(t)
	policySet := &tfe.PolicySet{}
	resourceName := "tfe_policy_set.foobar-tfpolicy"

	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccPreCheck(t)
			if envGithubToken == "" {
				t.Skip("Please set GITHUB_TOKEN to run this test")
			}
			if envGithubPolicySetIdentifier == "" {
				t.Skip("Please set GITHUB_POLICY_SET_IDENTIFIER to run this test")
			}
			if envGithubPolicySetPath == "" {
				t.Skip("Please set GITHUB_POLICY_SET_PATH to run this test")
			}
			testAccCreateTFPolicyOrganizationNamed(t, orgName)
		},
		ProtoV6ProviderFactories: testAccMuxedProviders,
		CheckDestroy:             testAccCheckTFEPolicySetDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccTFEPolicySetTFPolicy_vcs(orgName, `"policies/**/*.hcl"`),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckTFEPolicySetExists(resourceName, policySet),
					testAccCheckTFEPolicySetKind(policySet, tfe.TFPolicy),
					resource.TestCheckResourceAttr(resourceName, "kind", "tfpolicy"),
					resource.TestCheckResourceAttr(resourceName, "vcs_repo.0.identifier", envGithubPolicySetIdentifier),
					resource.TestCheckResourceAttr(resourceName, "vcs_repo.0.branch", "main"),
					resource.TestCheckResourceAttr(resourceName, "policies_path", envGithubPolicySetPath),
					resource.TestCheckResourceAttr(resourceName, "policy_update_patterns.#", "1"),
					resource.TestCheckResourceAttr(resourceName, "policy_update_patterns.0", "policies/**/*.hcl"),
				),
			},
			{
				Config: testAccTFEPolicySetTFPolicy_vcs(orgName, `"policies/**/*.hcl", "policy-1/**"`),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(resourceName, plancheck.ResourceActionUpdate),
					},
					PostApplyPostRefresh: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrPtr(resourceName, "id", &policySet.ID),
					testAccCheckTFEPolicySetExists(resourceName, policySet),
					testAccCheckTFEPolicySetKind(policySet, tfe.TFPolicy),
					resource.TestCheckResourceAttr(resourceName, "policy_update_patterns.#", "2"),
					resource.TestCheckResourceAttr(resourceName, "policy_update_patterns.0", "policies/**/*.hcl"),
					resource.TestCheckResourceAttr(resourceName, "policy_update_patterns.1", "policy-1/**"),
				),
			},
		},
	})
}

func testAccCheckTFEPolicySetWorkspaceCount(policySet *tfe.PolicySet, expected int) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		if len(policySet.Workspaces) != expected {
			return fmt.Errorf("expected policy set %s to have %d workspaces, got %d", policySet.ID, expected, len(policySet.Workspaces))
		}

		return nil
	}
}

func TestValidateTFPolicySetAttributes(t *testing.T) {
	testCases := map[string]struct {
		kind        tfe.PolicyKind
		config      cty.Value
		expectedErr string
	}{
		"sentinel allows overridable": {
			kind:   tfe.Sentinel,
			config: tfPolicySetRawConfig(cty.NullVal(cty.Bool), cty.True),
		},
		"opa allows overridable": {
			kind:   tfe.OPA,
			config: tfPolicySetRawConfig(cty.NullVal(cty.Bool), cty.True),
		},
		"opa allows agent_enabled": {
			kind:   tfe.OPA,
			config: tfPolicySetRawConfig(cty.False, cty.NullVal(cty.Bool)),
		},
		"sentinel allows agent_enabled": {
			kind:   tfe.Sentinel,
			config: tfPolicySetRawConfig(cty.False, cty.NullVal(cty.Bool)),
		},
		"tfpolicy allows omitted attributes": {
			kind:   tfe.TFPolicy,
			config: tfPolicySetRawConfig(cty.NullVal(cty.Bool), cty.NullVal(cty.Bool)),
		},
		"tfpolicy rejects overridable false": {
			kind:        tfe.TFPolicy,
			config:      tfPolicySetRawConfig(cty.NullVal(cty.Bool), cty.False),
			expectedErr: "overridable",
		},
		"tfpolicy rejects overridable true": {
			kind:        tfe.TFPolicy,
			config:      tfPolicySetRawConfig(cty.NullVal(cty.Bool), cty.True),
			expectedErr: "overridable",
		},
		"tfpolicy rejects agent_enabled false": {
			kind:        tfe.TFPolicy,
			config:      tfPolicySetRawConfig(cty.False, cty.NullVal(cty.Bool)),
			expectedErr: "agent_enabled",
		},
		"tfpolicy rejects agent_enabled true": {
			kind:        tfe.TFPolicy,
			config:      tfPolicySetRawConfig(cty.True, cty.NullVal(cty.Bool)),
			expectedErr: "agent_enabled",
		},
		"tfpolicy defers unknown attribute": {
			kind:   tfe.TFPolicy,
			config: tfPolicySetRawConfig(cty.NullVal(cty.Bool), cty.UnknownVal(cty.Bool)),
		},
		"tfpolicy defers unknown config": {
			kind:   tfe.TFPolicy,
			config: cty.DynamicVal,
		},
		"tfpolicy allows null config": {
			kind:   tfe.TFPolicy,
			config: cty.NullVal(cty.DynamicPseudoType),
		},
	}

	for name, tc := range testCases {
		t.Run(name, func(t *testing.T) {
			err := validateTFPolicySetAttributes(tc.config, tc.kind)

			if tc.expectedErr == "" {
				if err != nil {
					t.Fatalf("expected no error, got: %v", err)
				}
				return
			}

			if err == nil {
				t.Fatalf("expected error containing %q, got nil", tc.expectedErr)
			}
			if !strings.Contains(err.Error(), tc.expectedErr) {
				t.Fatalf("expected error containing %q, got: %v", tc.expectedErr, err)
			}
		})
	}
}

func tfPolicySetRawConfig(agentEnabled, overridable cty.Value) cty.Value {
	return cty.ObjectVal(map[string]cty.Value{
		"agent_enabled": agentEnabled,
		"overridable":   overridable,
	})
}

func TestAccTFEPolicySet_updateOverridable(t *testing.T) {
	tfeClient, err := getClientUsingEnv()
	if err != nil {
		t.Fatal(err)
	}
	sha := genSentinelSha(t, "secret", "data")
	version := genSafeRandomOPAVersion()

	org, orgCleanup := createBusinessOrganization(t, tfeClient)
	t.Cleanup(orgCleanup)

	policySet := &tfe.PolicySet{}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccMuxedProviders,
		CheckDestroy:             testAccCheckTFEPolicySetDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccTFEPolicySetOPA_basic(org.Name, version, sha),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckTFEPolicySetExists("tfe_policy_set.foobar", policySet),
					testAccCheckTFEPolicySetAttributes(policySet),
					resource.TestCheckResourceAttr(
						"tfe_policy_set.foobar", "name", "tst-terraform"),
					resource.TestCheckResourceAttr(
						"tfe_policy_set.foobar", "description", "Policy Set"),
					resource.TestCheckResourceAttr(
						"tfe_policy_set.foobar", "kind", "opa"),
					resource.TestCheckResourceAttr(
						"tfe_policy_set.foobar", "agent_enabled", "true"),
					resource.TestCheckResourceAttr(
						"tfe_policy_set.foobar", "global", "false"),
					resource.TestCheckResourceAttr(
						"tfe_policy_set.foobar", "overridable", "true"),
				),
			},

			{
				Config: testAccTFEPolicySetOPA_overridable(org.Name, version, sha),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckTFEPolicySetExists("tfe_policy_set.foobar", policySet),
					resource.TestCheckResourceAttr(
						"tfe_policy_set.foobar", "name", "tst-terraform-overridable"),
					resource.TestCheckResourceAttr(
						"tfe_policy_set.foobar", "global", "false"),
					resource.TestCheckResourceAttr(
						"tfe_policy_set.foobar", "kind", "opa"),
					resource.TestCheckResourceAttr(
						"tfe_policy_set.foobar", "agent_enabled", "true"),
					resource.TestCheckResourceAttr(
						"tfe_policy_set.foobar", "workspace_ids.#", "1"),
					resource.TestCheckResourceAttr(
						"tfe_policy_set.foobar", "overridable", "false"),
				),
			},
		},
	})
}

func TestAccTFEPolicySet_update(t *testing.T) {
	tfeClient, err := getClientUsingEnv()
	if err != nil {
		t.Fatal(err)
	}

	org, orgCleanup := createBusinessOrganization(t, tfeClient)
	t.Cleanup(orgCleanup)

	policySet := &tfe.PolicySet{}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccMuxedProviders,
		CheckDestroy:             testAccCheckTFEPolicySetDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccTFEPolicySet_basic(org.Name),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckTFEPolicySetExists("tfe_policy_set.foobar", policySet),
					testAccCheckTFEPolicySetAttributes(policySet),
					resource.TestCheckResourceAttr(
						"tfe_policy_set.foobar", "name", "tst-terraform"),
					resource.TestCheckResourceAttr(
						"tfe_policy_set.foobar", "description", "Policy Set"),
					resource.TestCheckResourceAttr(
						"tfe_policy_set.foobar", "global", "false"),
					resource.TestCheckResourceAttr(
						"tfe_policy_set.foobar", "policy_ids.#", "1"),
				),
			},

			{
				Config: testAccTFEPolicySet_populated(org.Name),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckTFEPolicySetExists("tfe_policy_set.foobar", policySet),
					testAccCheckTFEPolicySetPopulated(policySet, org.Name),
					resource.TestCheckResourceAttr(
						"tfe_policy_set.foobar", "name", "terraform-populated"),
					resource.TestCheckResourceAttr(
						"tfe_policy_set.foobar", "global", "false"),
					resource.TestCheckResourceAttr(
						"tfe_policy_set.foobar", "kind", "sentinel"),
					resource.TestCheckResourceAttr(
						"tfe_policy_set.foobar", "policy_ids.#", "1"),
					resource.TestCheckResourceAttr(
						"tfe_policy_set.foobar", "workspace_ids.#", "1"),
				),
			},
		},
	})
}

func TestAccTFEPolicySet_updateEmpty(t *testing.T) {
	tfeClient, err := getClientUsingEnv()
	if err != nil {
		t.Fatal(err)
	}

	org, orgCleanup := createBusinessOrganization(t, tfeClient)
	t.Cleanup(orgCleanup)

	policySet := &tfe.PolicySet{}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccMuxedProviders,
		CheckDestroy:             testAccCheckTFEPolicySetDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccTFEPolicySet_basic(org.Name),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckTFEPolicySetExists("tfe_policy_set.foobar", policySet),
					testAccCheckTFEPolicySetAttributes(policySet),
					resource.TestCheckResourceAttr(
						"tfe_policy_set.foobar", "name", "tst-terraform"),
					resource.TestCheckResourceAttr(
						"tfe_policy_set.foobar", "description", "Policy Set"),
					resource.TestCheckResourceAttr(
						"tfe_policy_set.foobar", "global", "false"),
					resource.TestCheckResourceAttr(
						"tfe_policy_set.foobar", "policy_ids.#", "1"),
				),
			},

			{
				Config: testAccTFEPolicySet_empty(org.Name),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckTFEPolicySetExists("tfe_policy_set.foobar", policySet),
					testAccCheckTFEPolicySetAttributes(policySet),
					resource.TestCheckResourceAttr(
						"tfe_policy_set.foobar", "name", "tst-terraform"),
					resource.TestCheckResourceAttr(
						"tfe_policy_set.foobar", "description", "Policy Set"),
					resource.TestCheckResourceAttr(
						"tfe_policy_set.foobar", "global", "false"),
					resource.TestCheckResourceAttr(
						"tfe_policy_set.foobar", "policy_ids.#", "0"),
				),
			},
		},
	})
}

func TestAccTFEPolicySet_updatePopulated(t *testing.T) {
	tfeClient, err := getClientUsingEnv()
	if err != nil {
		t.Fatal(err)
	}

	org, orgCleanup := createBusinessOrganization(t, tfeClient)
	t.Cleanup(orgCleanup)

	policySet := &tfe.PolicySet{}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccMuxedProviders,
		CheckDestroy:             testAccCheckTFEPolicySetDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccTFEPolicySet_populated(org.Name),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckTFEPolicySetExists("tfe_policy_set.foobar", policySet),
					testAccCheckTFEPolicySetPopulated(policySet, org.Name),
					resource.TestCheckResourceAttr(
						"tfe_policy_set.foobar", "name", "terraform-populated"),
					resource.TestCheckResourceAttr(
						"tfe_policy_set.foobar", "global", "false"),
					resource.TestCheckResourceAttr(
						"tfe_policy_set.foobar", "policy_ids.#", "1"),
					resource.TestCheckResourceAttr(
						"tfe_policy_set.foobar", "workspace_ids.#", "1"),
				),
			},

			{
				Config: testAccTFEPolicySet_updatePopulated(org.Name),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckTFEPolicySetExists("tfe_policy_set.foobar", policySet),
					testAccCheckTFEPolicySetPopulatedUpdated(policySet, org.Name),
					resource.TestCheckResourceAttr(
						"tfe_policy_set.foobar", "name", "terraform-populated-updated"),
					resource.TestCheckResourceAttr(
						"tfe_policy_set.foobar", "global", "false"),
					resource.TestCheckResourceAttr(
						"tfe_policy_set.foobar", "kind", "sentinel"),
					resource.TestCheckResourceAttr(
						"tfe_policy_set.foobar", "policy_ids.#", "1"),
					resource.TestCheckResourceAttr(
						"tfe_policy_set.foobar", "workspace_ids.#", "1"),
				),
			},
		},
	})
}

func TestAccTFEPolicySet_updateToGlobal(t *testing.T) {
	tfeClient, err := getClientUsingEnv()
	if err != nil {
		t.Fatal(err)
	}

	org, orgCleanup := createBusinessOrganization(t, tfeClient)
	t.Cleanup(orgCleanup)

	policySet := &tfe.PolicySet{}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccMuxedProviders,
		CheckDestroy:             testAccCheckTFEPolicySetDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccTFEPolicySet_populated(org.Name),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckTFEPolicySetExists("tfe_policy_set.foobar", policySet),
					testAccCheckTFEPolicySetPopulated(policySet, org.Name),
					resource.TestCheckResourceAttr(
						"tfe_policy_set.foobar", "name", "terraform-populated"),
					resource.TestCheckResourceAttr(
						"tfe_policy_set.foobar", "global", "false"),
					resource.TestCheckResourceAttr(
						"tfe_policy_set.foobar", "policy_ids.#", "1"),
					resource.TestCheckResourceAttr(
						"tfe_policy_set.foobar", "workspace_ids.#", "1"),
				),
			},

			{
				Config: testAccTFEPolicySet_global(org.Name),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckTFEPolicySetExists("tfe_policy_set.foobar", policySet),
					testAccCheckTFEPolicySetGlobal(policySet),
					resource.TestCheckResourceAttr(
						"tfe_policy_set.foobar", "name", "terraform-global"),
					resource.TestCheckResourceAttr(
						"tfe_policy_set.foobar", "global", "true"),
					resource.TestCheckResourceAttr(
						"tfe_policy_set.foobar", "kind", "sentinel"),
					resource.TestCheckResourceAttr(
						"tfe_policy_set.foobar", "policy_ids.#", "1"),
				),
			},
		},
	})
}

func TestAccTFEPolicySet_updateToWorkspace(t *testing.T) {
	tfeClient, err := getClientUsingEnv()
	if err != nil {
		t.Fatal(err)
	}

	org, orgCleanup := createBusinessOrganization(t, tfeClient)
	t.Cleanup(orgCleanup)

	policySet := &tfe.PolicySet{}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccMuxedProviders,
		CheckDestroy:             testAccCheckTFEPolicySetDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccTFEPolicySet_global(org.Name),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckTFEPolicySetExists("tfe_policy_set.foobar", policySet),
					testAccCheckTFEPolicySetGlobal(policySet),
					resource.TestCheckResourceAttr(
						"tfe_policy_set.foobar", "name", "terraform-global"),
					resource.TestCheckResourceAttr(
						"tfe_policy_set.foobar", "global", "true"),
					resource.TestCheckResourceAttr(
						"tfe_policy_set.foobar", "policy_ids.#", "1"),
				),
			},

			{
				Config: testAccTFEPolicySet_populated(org.Name),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckTFEPolicySetExists("tfe_policy_set.foobar", policySet),
					testAccCheckTFEPolicySetPopulated(policySet, org.Name),
					resource.TestCheckResourceAttr(
						"tfe_policy_set.foobar", "name", "terraform-populated"),
					resource.TestCheckResourceAttr(
						"tfe_policy_set.foobar", "global", "false"),
					resource.TestCheckResourceAttr(
						"tfe_policy_set.foobar", "policy_ids.#", "1"),
					resource.TestCheckResourceAttr(
						"tfe_policy_set.foobar", "workspace_ids.#", "1"),
				),
			},
		},
	})
}

func TestAccTFEPolicySet_vcs(t *testing.T) {
	tfeClient, err := getClientUsingEnv()
	if err != nil {
		t.Fatal(err)
	}

	org, orgCleanup := createBusinessOrganization(t, tfeClient)
	t.Cleanup(orgCleanup)

	policySet := &tfe.PolicySet{}

	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccPreCheck(t)
			if envGithubToken == "" {
				t.Skip("Please set GITHUB_TOKEN to run this test")
			}
			if envGithubPolicySetIdentifier == "" {
				t.Skip("Please set GITHUB_POLICY_SET_IDENTIFIER to run this test")
			}
			if envGithubPolicySetBranch == "" {
				t.Skip("Please set GITHUB_POLICY_SET_BRANCH to run this test")
			}
			if envGithubPolicySetPath == "" {
				t.Skip("Please set GITHUB_POLICY_SET_PATH to run this test")
			}
		},
		ProtoV6ProviderFactories: testAccMuxedProviders,
		CheckDestroy:             testAccCheckTFEPolicySetDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccTFEPolicySet_vcs(org.Name),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckTFEPolicySetExists("tfe_policy_set.foobar", policySet),
					testAccCheckTFEPolicySetAttributes(policySet),
					resource.TestCheckResourceAttr(
						"tfe_policy_set.foobar", "name", "tst-terraform"),
					resource.TestCheckResourceAttr(
						"tfe_policy_set.foobar", "description", "Policy Set"),
					resource.TestCheckResourceAttr(
						"tfe_policy_set.foobar", "global", "false"),
					resource.TestCheckResourceAttr(
						"tfe_policy_set.foobar", "vcs_repo.0.identifier", envGithubPolicySetIdentifier),
					resource.TestCheckResourceAttr(
						"tfe_policy_set.foobar", "vcs_repo.0.branch", "main"),
					resource.TestCheckResourceAttr(
						"tfe_policy_set.foobar", "vcs_repo.0.ingress_submodules", "true"),
					resource.TestCheckResourceAttr(
						"tfe_policy_set.foobar", "policies_path", envGithubPolicySetPath),
					resource.TestCheckResourceAttr(
						"tfe_policy_set.foobar", "policy_update_patterns.#", "2"),
					resource.TestCheckResourceAttr(
						"tfe_policy_set.foobar", "policy_update_patterns.0", "**/*.sentinel"),
					resource.TestCheckResourceAttr(
						"tfe_policy_set.foobar", "policy_update_patterns.1", "policies/**/*.hcl"),
				),
			},
		},
	})
}

func TestAccTFEPolicySet_GithubApp(t *testing.T) {
	tfeClient, err := getClientUsingEnv()
	if err != nil {
		t.Fatal(err)
	}

	org, orgCleanup := createBusinessOrganization(t, tfeClient)
	t.Cleanup(orgCleanup)

	policySet := &tfe.PolicySet{}

	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccGHAInstallationPreCheck(t)
			if envGithubToken == "" {
				t.Skip("Please set GITHUB_TOKEN to run this test")
			}
			if envGithubPolicySetIdentifier == "" {
				t.Skip("Please set GITHUB_POLICY_SET_IDENTIFIER to run this test")
			}
			if envGithubPolicySetBranch == "" {
				t.Skip("Please set GITHUB_POLICY_SET_BRANCH to run this test")
			}
			if envGithubPolicySetPath == "" {
				t.Skip("Please set GITHUB_POLICY_SET_PATH to run this test")
			}
		},
		ProtoV6ProviderFactories: testAccMuxedProviders,
		CheckDestroy:             testAccCheckTFEPolicySetDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccTFEPolicySet_GithubApp(org.Name),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckTFEPolicySetExists("tfe_policy_set.foobar", policySet),
					testAccCheckTFEPolicySetAttributes(policySet),
					resource.TestCheckResourceAttr(
						"tfe_policy_set.foobar", "name", "tst-terraform"),
					resource.TestCheckResourceAttr(
						"tfe_policy_set.foobar", "description", "Policy Set"),
					resource.TestCheckResourceAttr(
						"tfe_policy_set.foobar", "global", "false"),
					resource.TestCheckResourceAttr(
						"tfe_policy_set.foobar", "vcs_repo.0.identifier", envGithubPolicySetIdentifier),
					resource.TestCheckResourceAttr(
						"tfe_policy_set.foobar", "vcs_repo.0.branch", "main"),
					resource.TestCheckResourceAttr(
						"tfe_policy_set.foobar", "vcs_repo.0.ingress_submodules", "true"),
					resource.TestCheckResourceAttr(
						"tfe_policy_set.foobar", "policies_path", envGithubPolicySetPath),
					resource.TestCheckResourceAttr(
						"tfe_policy_set.foobar", "policy_update_patterns.#", "2"),
					resource.TestCheckResourceAttr(
						"tfe_policy_set.foobar", "policy_update_patterns.0", "**/*.sentinel"),
					resource.TestCheckResourceAttr(
						"tfe_policy_set.foobar", "policy_update_patterns.1", "policies/**/*.hcl"),
				),
			},
		},
	})
}

func TestAccTFEPolicySet_updateVCSBranch(t *testing.T) {
	tfeClient, err := getClientUsingEnv()
	if err != nil {
		t.Fatal(err)
	}

	org, orgCleanup := createBusinessOrganization(t, tfeClient)
	t.Cleanup(orgCleanup)

	policySet := &tfe.PolicySet{}

	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccPreCheck(t)
			if envGithubToken == "" {
				t.Skip("Please set GITHUB_TOKEN to run this test")
			}
			if envGithubPolicySetIdentifier == "" {
				t.Skip("Please set GITHUB_POLICY_SET_IDENTIFIER to run this test")
			}
			if envGithubPolicySetBranch == "" {
				t.Skip("Please set GITHUB_POLICY_SET_BRANCH to run this test")
			}
			if envGithubPolicySetPath == "" {
				t.Skip("Please set GITHUB_POLICY_SET_PATH to run this test")
			}
		},
		ProtoV6ProviderFactories: testAccMuxedProviders,
		CheckDestroy:             testAccCheckTFEPolicySetDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccTFEPolicySet_vcs(org.Name),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckTFEPolicySetExists("tfe_policy_set.foobar", policySet),
					testAccCheckTFEPolicySetAttributes(policySet),
					resource.TestCheckResourceAttr(
						"tfe_policy_set.foobar", "name", "tst-terraform"),
					resource.TestCheckResourceAttr(
						"tfe_policy_set.foobar", "description", "Policy Set"),
					resource.TestCheckResourceAttr(
						"tfe_policy_set.foobar", "global", "false"),
					resource.TestCheckResourceAttr(
						"tfe_policy_set.foobar", "vcs_repo.0.identifier", envGithubPolicySetIdentifier),
					resource.TestCheckResourceAttr(
						"tfe_policy_set.foobar", "vcs_repo.0.branch", "main"),
					resource.TestCheckResourceAttr(
						"tfe_policy_set.foobar", "vcs_repo.0.ingress_submodules", "true"),
					resource.TestCheckResourceAttr(
						"tfe_policy_set.foobar", "policies_path", envGithubPolicySetPath),
					resource.TestCheckResourceAttr(
						"tfe_policy_set.foobar", "policy_update_patterns.#", "2"),
					resource.TestCheckResourceAttr(
						"tfe_policy_set.foobar", "policy_update_patterns.0", "**/*.sentinel"),
					resource.TestCheckResourceAttr(
						"tfe_policy_set.foobar", "policy_update_patterns.1", "policies/**/*.hcl"),
				),
			},

			{
				Config: testAccTFEPolicySet_updateVCSBranch(org.Name),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckTFEPolicySetExists("tfe_policy_set.foobar", policySet),
					testAccCheckTFEPolicySetAttributes(policySet),
					resource.TestCheckResourceAttr(
						"tfe_policy_set.foobar", "name", "tst-terraform"),
					resource.TestCheckResourceAttr(
						"tfe_policy_set.foobar", "description", "Policy Set"),
					resource.TestCheckResourceAttr(
						"tfe_policy_set.foobar", "global", "false"),
					resource.TestCheckResourceAttr(
						"tfe_policy_set.foobar", "vcs_repo.0.identifier", envGithubPolicySetIdentifier),
					resource.TestCheckResourceAttr(
						"tfe_policy_set.foobar", "vcs_repo.0.branch", envGithubPolicySetBranch),
					resource.TestCheckResourceAttr(
						"tfe_policy_set.foobar", "vcs_repo.0.ingress_submodules", "true"),
					resource.TestCheckResourceAttr(
						"tfe_policy_set.foobar", "policies_path", envGithubPolicySetPath),
					resource.TestCheckResourceAttr(
						"tfe_policy_set.foobar", "policy_update_patterns.#", "2"),
					resource.TestCheckResourceAttr(
						"tfe_policy_set.foobar", "policy_update_patterns.0", "**/*.sentinel"),
					resource.TestCheckResourceAttr(
						"tfe_policy_set.foobar", "policy_update_patterns.1", "policies/**/*.hcl"),
				),
			},
		},
	})
}

func TestAccTFEPolicySet_versionedSlug(t *testing.T) {
	skipIfUnitTest(t)

	tfeClient, err := getClientUsingEnv()
	if err != nil {
		t.Fatal(err)
	}

	org, orgCleanup := createBusinessOrganization(t, tfeClient)
	t.Cleanup(orgCleanup)

	policySet := &tfe.PolicySet{}
	checksum, err := hashPolicies(testFixtureVersionFiles)
	if err != nil {
		t.Fatalf("Unable to generate checksum for policies %v", err)
	}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccMuxedProviders,
		CheckDestroy:             testAccCheckTFEPolicySetDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccTFEPolicySet_versionSlug(org.Name, testFixtureVersionFiles),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckTFEPolicySetExists("tfe_policy_set.foobar", policySet),
					testAccCheckTFEPolicySetAttributes(policySet),
					resource.TestCheckResourceAttr(
						"tfe_policy_set.foobar", "name", "tst-terraform"),
					resource.TestCheckResourceAttr(
						"tfe_policy_set.foobar", "description", "Policy Set"),
					resource.TestCheckResourceAttr(
						"tfe_policy_set.foobar", "slug.%", "2"),
					resource.TestCheckResourceAttrSet(
						"tfe_policy_set.foobar", "slug.source_path"),
					resource.TestCheckResourceAttr(
						"tfe_policy_set.foobar", "slug.source_path", testFixtureVersionFiles),
					resource.TestCheckResourceAttrSet(
						"tfe_policy_set.foobar", "slug.id"),
					resource.TestCheckResourceAttr(
						"tfe_policy_set.foobar", "slug.id", checksum),
				),
			},
		},
	})
}

func TestAccTFEPolicySet_versionedSlugUpdate(t *testing.T) {
	skipIfUnitTest(t)

	tfeClient, err := getClientUsingEnv()
	if err != nil {
		t.Fatal(err)
	}

	org, orgCleanup := createBusinessOrganization(t, tfeClient)
	t.Cleanup(orgCleanup)

	policySet := &tfe.PolicySet{}

	originalChecksum, err := hashPolicies(testFixtureVersionFiles)
	if err != nil {
		t.Fatalf("Unable to generate checksum for policies %v", err)
	}

	newFile := fmt.Sprintf("%s/newfile.test.sentinel", testFixtureVersionFiles)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccMuxedProviders,
		CheckDestroy:             testAccCheckTFEPolicySetDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccTFEPolicySet_versionSlug(org.Name, testFixtureVersionFiles),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckTFEPolicySetExists("tfe_policy_set.foobar", policySet),
					testAccCheckTFEPolicySetAttributes(policySet),
					resource.TestCheckResourceAttr(
						"tfe_policy_set.foobar", "name", "tst-terraform"),
					resource.TestCheckResourceAttr(
						"tfe_policy_set.foobar", "description", "Policy Set"),
					resource.TestCheckResourceAttr(
						"tfe_policy_set.foobar", "global", "false"),
					resource.TestCheckResourceAttr(
						"tfe_policy_set.foobar", "slug.id", originalChecksum),
				),
			},
			{
				PreConfig: func() {
					err = os.WriteFile(newFile, []byte("main = rule { true }"), 0o755)
					if err != nil {
						t.Fatalf("error writing to file %s", newFile)
					}
					t.Cleanup(func() {
						os.Remove(newFile)
					})
				},
				Config: testAccTFEPolicySet_versionSlug(org.Name, testFixtureVersionFiles),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckTFEPolicySetExists("tfe_policy_set.foobar", policySet),
					resource.TestCheckResourceAttr(
						"tfe_policy_set.foobar", "name", "tst-terraform"),
					testAccCheckTFEPolicySetVersionValidateChecksum("tfe_policy_set.foobar", testFixtureVersionFiles),
				),
			},
		},
	})
}

func TestAccTFEPolicySet_versionedNoConflicts(t *testing.T) {
	tfeClient, err := getClientUsingEnv()
	if err != nil {
		t.Fatal(err)
	}

	org, orgCleanup := createBusinessOrganization(t, tfeClient)
	t.Cleanup(orgCleanup)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccMuxedProviders,
		CheckDestroy:             testAccCheckTFEPolicySetDestroy,
		Steps: []resource.TestStep{
			{
				Config:      testAccTFEPolicySet_versionsConflict(org.Name, testFixtureVersionFiles),
				ExpectError: regexp.MustCompile(`Conflicting configuration`),
			},
		},
	})
}

func testAccCheckTFEPolicySetVersionValidateChecksum(n string, sourcePath string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[n]
		if !ok {
			return fmt.Errorf("Not found: %s", n)
		}

		if rs.Primary.ID == "" {
			return fmt.Errorf("No instance ID is set")
		}

		newChecksum, err := hashPolicies(sourcePath)
		if err != nil {
			return fmt.Errorf("unable to generate checksum for policies %w", err)
		}

		if rs.Primary.Attributes["slug.id"] != newChecksum {
			return fmt.Errorf("the new checksum for the policies contents did not match")
		}

		return nil
	}
}

func TestAccTFEPolicySet_invalidName(t *testing.T) {
	tfeClient, err := getClientUsingEnv()
	if err != nil {
		t.Fatal(err)
	}

	org, orgCleanup := createBusinessOrganization(t, tfeClient)
	t.Cleanup(orgCleanup)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccMuxedProviders,
		CheckDestroy:             testAccCheckTFEPolicySetDestroy,
		Steps: []resource.TestStep{
			{
				Config:      testAccTFEPolicySet_invalidName(org.Name),
				ExpectError: regexp.MustCompile(`can only include letters, numbers, -, and _.`),
			},
		},
	})
}

func TestAccTFEPolicySetImport(t *testing.T) {
	tfeClient, err := getClientUsingEnv()
	if err != nil {
		t.Fatal(err)
	}

	org, orgCleanup := createBusinessOrganization(t, tfeClient)
	t.Cleanup(orgCleanup)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccMuxedProviders,
		CheckDestroy:             testAccCheckTFEPolicySetDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccTFEPolicySet_populated(org.Name),
			},

			{
				ResourceName:      "tfe_policy_set.foobar",
				ImportState:       true,
				ImportStateVerify: true,
				// Note: We ignore the optional fields below, since the old API endpoints send empty values
				// and the results may vary depending on the API version
				ImportStateVerifyIgnore: []string{"kind", "overridable"},
			},
		},
	})
}

func TestAccTFEPolicySet_importByIdentity(t *testing.T) {
	tfeClient, err := getClientUsingEnv()
	if err != nil {
		t.Fatal(err)
	}

	org, orgCleanup := createBusinessOrganization(t, tfeClient)
	t.Cleanup(orgCleanup)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccMuxedProviders,
		CheckDestroy:             testAccCheckTFEPolicySetDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccTFEPolicySet_populated(org.Name),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectIdentity("tfe_policy_set.foobar", map[string]knownvalue.Check{
						"id":       knownvalue.NotNull(),
						"hostname": knownvalue.StringExact(os.Getenv("TFE_HOSTNAME")),
					}),
				},
			},

			{
				ResourceName:    "tfe_policy_set.foobar",
				ImportState:     true,
				ImportStateKind: resource.ImportBlockWithResourceIdentity,
				// Note: We ignore the optional fields below, since the old API endpoints send empty values
				// and the results may vary depending on the API version
				ImportStateVerifyIgnore: []string{"kind", "overridable"},
			},
		},
	})
}

func testAccCheckTFEPolicySetExists(n string, policySet *tfe.PolicySet) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[n]
		if !ok {
			return fmt.Errorf("Not found: %s", n)
		}

		if rs.Primary.ID == "" {
			return fmt.Errorf("No instance ID is set")
		}

		ps, err := testAccConfiguredClient.Client.PolicySets.Read(ctx, rs.Primary.ID)
		if err != nil {
			return err
		}

		if ps.ID != rs.Primary.ID {
			return fmt.Errorf("PolicySet not found")
		}

		*policySet = *ps

		return nil
	}
}

func testAccCheckTFEPolicySetAttributes(policySet *tfe.PolicySet) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		if policySet.Name != "tst-terraform" {
			return fmt.Errorf("Bad name: %s", policySet.Name)
		}

		if policySet.Description != "Policy Set" {
			return fmt.Errorf("Bad description: %s", policySet.Description)
		}

		if policySet.Global {
			return fmt.Errorf("Bad value for global: %v", policySet.Global)
		}

		return nil
	}
}

func testAccCheckTFEPolicySetPopulated(policySet *tfe.PolicySet, orgName string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		if policySet.Name != "terraform-populated" {
			return fmt.Errorf("Bad name: %s", policySet.Name)
		}

		if policySet.Global {
			return fmt.Errorf("Bad value for global: %v", policySet.Global)
		}

		if len(policySet.Policies) != 1 {
			return fmt.Errorf("Wrong number of policies: %v", len(policySet.Policies))
		}

		policyID := policySet.Policies[0].ID
		policy, _ := testAccConfiguredClient.Client.Policies.Read(ctx, policyID)
		if policy.Name != "policy-foo" {
			return fmt.Errorf("Wrong member policy: %v", policy.Name)
		}

		if len(policySet.Workspaces) != 1 {
			return fmt.Errorf("Wrong number of workspaces: %v", len(policySet.Workspaces))
		}

		workspaceID := policySet.Workspaces[0].ID
		workspace, _ := testAccConfiguredClient.Client.Workspaces.Read(ctx, orgName, "workspace-foo")
		if workspace.ID != workspaceID {
			return fmt.Errorf("Wrong member workspace: %v", workspace.Name)
		}

		return nil
	}
}

func testAccCheckTFEPolicySetPopulatedUpdated(policySet *tfe.PolicySet, orgName string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		if policySet.Name != "terraform-populated-updated" {
			return fmt.Errorf("Bad name: %s", policySet.Name)
		}

		if policySet.Global {
			return fmt.Errorf("Bad value for global: %v", policySet.Global)
		}

		if len(policySet.Policies) != 1 {
			return fmt.Errorf("Wrong number of policies: %v", len(policySet.Policies))
		}

		policyID := policySet.Policies[0].ID
		policy, _ := testAccConfiguredClient.Client.Policies.Read(ctx, policyID)
		if policy.Name != "policy-bar" {
			return fmt.Errorf("Wrong member policy: %v", policy.Name)
		}

		if len(policySet.Workspaces) != 1 {
			return fmt.Errorf("Wrong number of workspaces: %v", len(policySet.Workspaces))
		}

		workspaceID := policySet.Workspaces[0].ID
		workspace, _ := testAccConfiguredClient.Client.Workspaces.Read(ctx, orgName, "workspace-bar")
		if workspace.ID != workspaceID {
			return fmt.Errorf("Wrong member workspace: %v", workspace.Name)
		}

		return nil
	}
}

func testAccCheckTFEPolicySetGlobal(policySet *tfe.PolicySet) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		if policySet.Name != "terraform-global" {
			return fmt.Errorf("Bad name: %s", policySet.Name)
		}

		if !policySet.Global {
			return fmt.Errorf("Bad value for global: %v", policySet.Global)
		}

		if len(policySet.Policies) != 1 {
			return fmt.Errorf("Wrong number of policies: %v", len(policySet.Policies))
		}

		policyID := policySet.Policies[0].ID
		policy, _ := testAccConfiguredClient.Client.Policies.Read(ctx, policyID)
		if policy.Name != "policy-foo" {
			return fmt.Errorf("Wrong member policy: %v", policy.Name)
		}

		// No workspaces are returned for global policy sets
		if len(policySet.Workspaces) != 0 {
			return fmt.Errorf("Wrong number of workspaces: %v", len(policySet.Workspaces))
		}

		return nil
	}
}

func testAccCheckTFEPolicySetKind(policySet *tfe.PolicySet, kind tfe.PolicyKind) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		if policySet.Kind != kind {
			return fmt.Errorf("Bad kind: expected %q, got %q", kind, policySet.Kind)
		}

		return nil
	}
}

func testAccCheckTFEPolicySetRecreated(before, after *tfe.PolicySet) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		if before.ID == after.ID {
			return fmt.Errorf("Expected policy set to be recreated, but ID %q was reused", before.ID)
		}

		return nil
	}
}

func testAccCheckTFEPolicySetDestroy(s *terraform.State) error {
	for _, rs := range s.RootModule().Resources {
		if rs.Type != "tfe_policy_set" {
			continue
		}

		if rs.Primary.ID == "" {
			return fmt.Errorf("No instance ID is set")
		}

		_, err := testAccConfiguredClient.Client.PolicySets.Read(ctx, rs.Primary.ID)
		if err == nil {
			return fmt.Errorf("Sentinel policy %s still exists", rs.Primary.ID)
		}
	}

	return nil
}

func testAccTFEPolicySet_basic(organization string) string {
	return fmt.Sprintf(`
resource "tfe_sentinel_policy" "foo" {
  name         = "policy-foo"
  policy       = "main = rule { true }"
  organization = "%s"
}

resource "tfe_policy_set" "foobar" {
  name         = "tst-terraform"
  description  = "Policy Set"
  organization = "%s"
  policy_ids   = [tfe_sentinel_policy.foo.id]
}`, organization, organization)
}

func testAccTFEPolicySet_pinnedPolicyRuntimeVersion(organization string, version string) string {
	return fmt.Sprintf(`
resource "tfe_sentinel_policy" "foo" {
  name         = "policy-foo"
  policy       = "main = rule { true }"
  organization = "%s"
}

resource "tfe_policy_set" "foobar" {
  name         = "tst-terraform"
  description  = "Policy Set"
  organization = "%s"
  agent_enabled = true
  policy_tool_version = "%s"
  policy_ids   = [tfe_sentinel_policy.foo.id]
}`, organization, organization, version)
}

func testAccTFEPolicySetOPA_basic(organization string, version string, sha string) string {
	return fmt.Sprintf(`
resource "tfe_opa_version" "foobar" {
  version = "%s"
  url = "https://www.hashicorp.com"
  sha = "%s"
}

resource "tfe_policy_set" "foobar" {
  name         = "tst-terraform"
  description  = "Policy Set"
  organization = "%s"
  kind         = "opa"
  overridable = "true"
  agent_enabled = "true"
  policy_tool_version = "%s"
  depends_on = [tfe_opa_version.foobar]
}`, version, sha, organization, version)
}

func testAccTFEPolicySetTFPolicy_basic(organization string) string {
	return fmt.Sprintf(`
resource "tfe_policy_set" "foobar-tfpolicy" {
  name         = "tst-terraform-tfpolicy"
  description  = "TFPolicy Policy Set"
  organization = "%s"
  kind         = "tfpolicy"
}`, organization)
}

func testAccTFEPolicySetTFPolicy_updated(organization string, global bool) string {
	return fmt.Sprintf(`
resource "tfe_policy_set" "foobar-tfpolicy" {
  name         = "tst-terraform-tfpolicy-updated"
  description  = "Updated TFPolicy Policy Set"
  organization = "%s"
  kind         = "tfpolicy"
  global       = %t
}`, organization, global)
}

func testAccTFEPolicySetTFPolicy_managedToolVersion(organization string) string {
	return fmt.Sprintf(`
resource "tfe_policy_set" "foobar-tfpolicy" {
  name                = "tst-terraform-tfpolicy-managed"
  description         = "Managed TFPolicy Policy Set"
  organization        = "%s"
  kind                = "tfpolicy"
  policy_tool_version = "managed"
}`, organization)
}

func testAccTFEPolicySetTFPolicy_workspaceIDs(organization string, workspaceIDs string) string {
	return fmt.Sprintf(`
resource "tfe_workspace" "foo" {
  name         = "workspace-foo"
  organization = "%s"
}

resource "tfe_workspace" "bar" {
  name         = "workspace-bar"
  organization = "%s"
}

resource "tfe_policy_set" "foobar-tfpolicy" {
  name          = "tst-terraform-tfpolicy-workspaces"
  description   = "TFPolicy Policy Set"
  organization  = "%s"
  kind          = "tfpolicy"
  workspace_ids = [%s]
}`, organization, organization, organization, workspaceIDs)
}

func testAccTFEPolicySetTFPolicy_vcs(organization string, policyUpdatePatterns string) string {
	return fmt.Sprintf(`
resource "tfe_oauth_client" "test" {
  organization     = "%s"
  api_url          = "https://api.github.com"
  http_url         = "https://github.com"
  oauth_token      = "%s"
  service_provider = "github"
}

resource "tfe_policy_set" "foobar-tfpolicy" {
  name                   = "tst-terraform-tfpolicy-vcs"
  description            = "TFPolicy Policy Set"
  organization           = "%s"
  kind                   = "tfpolicy"
  policies_path          = "%s"
  policy_update_patterns = [%s]

  vcs_repo {
    identifier         = "%s"
    branch             = "main"
    ingress_submodules = true
    oauth_token_id     = tfe_oauth_client.test.oauth_token_id
  }
}`, organization,
		envGithubToken,
		organization,
		envGithubPolicySetPath,
		policyUpdatePatterns,
		envGithubPolicySetIdentifier,
	)
}

func testAccTFEPolicySet_empty(organization string) string {
	return fmt.Sprintf(`
 resource "tfe_policy_set" "foobar" {
  name         = "tst-terraform"
  description  = "Policy Set"
  organization = "%s"
}`, organization)
}

func testAccTFEPolicySet_populated(organization string) string {
	return fmt.Sprintf(`
locals {
    organization_name = "%s"
}

resource "tfe_sentinel_policy" "foo" {
  name         = "policy-foo"
  policy       = "main = rule { true }"
  organization = local.organization_name
}

resource "tfe_workspace" "foo" {
  name         = "workspace-foo"
  organization = local.organization_name
}

resource "tfe_policy_set" "foobar" {
  name          = "terraform-populated"
  organization = local.organization_name
  policy_ids    = [tfe_sentinel_policy.foo.id]
  workspace_ids = [tfe_workspace.foo.id]
}`, organization)
}

func testAccTFEPolicySetOPA_overridable(organization string, version string, sha string) string {
	return fmt.Sprintf(`
locals {
    organization_name = "%s"
}

resource "tfe_opa_version" "foobar" {
  version = "%s"
  url = "https://www.hashicorp.com"
  sha = "%s"
}

resource "tfe_workspace" "foo" {
  name         = "workspace-foo"
  organization = local.organization_name
}

resource "tfe_policy_set" "foobar" {
  name          = "tst-terraform-overridable"
  organization = local.organization_name
  workspace_ids = [tfe_workspace.foo.id]
  overridable = "false"
  agent_enabled = "true"
  policy_tool_version = "%s"
  kind = "opa"
}`, organization, version, sha, version)
}

func testAccTFEPolicySet_updatePopulated(organization string) string {
	return fmt.Sprintf(`
locals {
    organization_name = "%s"
}

resource "tfe_sentinel_policy" "foo" {
  name         = "policy-foo"
  policy       = "main = rule { true }"
  organization = local.organization_name
}

resource "tfe_sentinel_policy" "bar" {
  name         = "policy-bar"
  policy       = "main = rule { false }"
  organization = local.organization_name
}

resource "tfe_workspace" "foo" {
  name         = "workspace-foo"
  organization = local.organization_name
}

resource "tfe_workspace" "bar" {
  name         = "workspace-bar"
  organization = local.organization_name
}

resource "tfe_policy_set" "foobar" {
  name          = "terraform-populated-updated"
  organization = local.organization_name
  policy_ids    = [tfe_sentinel_policy.bar.id]
  workspace_ids = [tfe_workspace.bar.id]
}`, organization)
}

func testAccTFEPolicySet_global(organization string) string {
	return fmt.Sprintf(`
locals {
    organization_name = "%s"
}

resource "tfe_sentinel_policy" "foo" {
  name         = "policy-foo"
  policy       = "main = rule { true }"
  organization = local.organization_name
}

resource "tfe_workspace" "foo" {
  name         = "workspace-foo"
  organization = local.organization_name
}

resource "tfe_policy_set" "foobar" {
  name         = "terraform-global"
  organization = local.organization_name
  global       = true
  policy_ids   = [tfe_sentinel_policy.foo.id]
}`, organization)
}

func testAccTFEPolicySet_vcs(organization string) string {
	return fmt.Sprintf(`
locals {
    organization_name = "%s"
}

resource "tfe_oauth_client" "test" {
  organization     = local.organization_name
  api_url          = "https://api.github.com"
  http_url         = "https://github.com"
  oauth_token      = "%s"
  service_provider = "github"
}

resource "tfe_policy_set" "foobar" {
  name         = "tst-terraform"
  description  = "Policy Set"
  organization     = local.organization_name
  vcs_repo {
    identifier         = "%s"
    branch             = "main"
    ingress_submodules = true
    oauth_token_id     = tfe_oauth_client.test.oauth_token_id
  }

  policy_update_patterns = ["**/*.sentinel", "policies/**/*.hcl"]
  policies_path = "%s"
}
`, organization,
		envGithubToken,
		envGithubPolicySetIdentifier,
		envGithubPolicySetPath,
	)
}

func testAccTFEPolicySet_GithubApp(organization string) string {
	return fmt.Sprintf(`
locals {
    organization_name = "%s"
}

resource "tfe_policy_set" "foobar" {
  name         = "tst-terraform"
  description  = "Policy Set"
  organization     = local.organization_name
  vcs_repo {
    identifier         = "%s"
    branch             = "main"
    ingress_submodules = true
    github_app_installation_id = "%s"
  }

  policy_update_patterns = ["**/*.sentinel", "policies/**/*.hcl"]
  policies_path = "%s"
}
`, organization,
		envGithubPolicySetIdentifier,
		envGithubAppInstallationID,
		envGithubPolicySetPath,
	)
}

func testAccTFEPolicySet_updateVCSBranch(organization string) string {
	return fmt.Sprintf(`
locals {
    organization_name = "%s"
}

resource "tfe_oauth_client" "test" {
  organization     = local.organization_name
  api_url          = "https://api.github.com"
  http_url         = "https://github.com"
  oauth_token      = "%s"
  service_provider = "github"
}

resource "tfe_policy_set" "foobar" {
  name         = "tst-terraform"
  description  = "Policy Set"
  organization     = local.organization_name
  vcs_repo {
    identifier         = "%s"
    branch             = "%s"
    ingress_submodules = true
    oauth_token_id     = tfe_oauth_client.test.oauth_token_id
  }

  policy_update_patterns = ["**/*.sentinel", "policies/**/*.hcl"]
  policies_path = "%s"
}
`, organization,
		envGithubToken,
		envGithubPolicySetIdentifier,
		envGithubPolicySetBranch,
		envGithubPolicySetPath,
	)
}

func testAccTFEPolicySet_invalidName(organization string) string {
	return fmt.Sprintf(`
locals {
    organization_name = "%s"
}

resource "tfe_sentinel_policy" "foo" {
  name         = "policy-foo"
  policy       = "main = rule { true }"
  organization = local.organization_name
}

resource "tfe_policy_set" "foobar" {
  name         = "not the right format"
  description  = "Policy Set"
  organization = local.organization_name
  policy_ids   = [tfe_sentinel_policy.foo.id]
}`, organization)
}

func testAccTFEPolicySet_versionSlug(organization string, sourcePath string) string {
	return fmt.Sprintf(`
data "tfe_slug" "policy" {
  source_path = "%s"
}

resource "tfe_policy_set" "foobar" {
  name         = "tst-terraform"
  description  = "Policy Set"
  organization = "%s"
  slug         = data.tfe_slug.policy
}`, sourcePath, organization)
}

func testAccTFEPolicySet_versionsConflict(organization string, sourcePath string) string {
	return fmt.Sprintf(`
data "tfe_slug" "policy" {
  source_path = "%s"
}

resource "tfe_policy_set" "foobar" {
  name         = "tst-terraform"
  description  = "Policy Set"
  organization = "%s"
	slug = data.tfe_slug.policy
  vcs_repo {
    identifier         = "foo"
    branch             = "foo"
    ingress_submodules = true
    oauth_token_id     = "id"
  }
} `, sourcePath, organization)
}

func TestAccTFEPolicySet_tagMatchLogicAll(t *testing.T) {
	rInt := rand.New(rand.NewSource(time.Now().UnixNano())).Int()

	tfeClient, err := getClientUsingEnv()
	if err != nil {
		t.Fatal(err)
	}

	org, orgCleanup := createOrganization(t, tfeClient, tfe.OrganizationCreateOptions{
		Name:  tfe.String("tst-" + randomString(t)),
		Email: tfe.String(fmt.Sprintf("%s@tfe.local", randomString(t))),
	})
	t.Cleanup(orgCleanup)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccMuxedProviders,
		CheckDestroy:             testAccCheckTFEPolicySetDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccTFEPolicySet_tagMatchLogicWithTagSelectorAll(org.Name, rInt),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("tfe_policy_set.test", "tag_match_logic", "all"),
				),
			},
			{
				// Update tag_match_logic to "any".
				Config: testAccTFEPolicySet_tagMatchLogicWithTagSelectorAny(org.Name, rInt),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("tfe_policy_set.test", "tag_match_logic", "any"),
				),
			},
			{
				ResourceName:            "tfe_policy_set.test",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"overridable"},
			},
			{
				Config: testAccTFEPolicySet_tagMatchLogicNoTagSelectors(org.Name, rInt),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("tfe_policy_set.test", "tag_match_logic", ""),
				),
			},
			{
				Config: testAccTFEPolicySet_tagMatchLogicWorkspaceScope(org.Name, rInt),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("tfe_policy_set.test", "tag_match_logic", ""),
				),
			},
			{
				// Switch back from workspace scope to tag-based scoping with "any".
				// Verifies the full round-trip: tag → workspace → tag.
				Config: testAccTFEPolicySet_tagMatchLogicWithTagSelectorAny(org.Name, rInt),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("tfe_policy_set.test", "tag_match_logic", "any"),
				),
			},
			{
				// Upgrade tag_match_logic from "any" to "all" to verify the full cycle.
				Config: testAccTFEPolicySet_tagMatchLogicWithTagSelectorAll(org.Name, rInt),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("tfe_policy_set.test", "tag_match_logic", "all"),
				),
			},
		},
	})
}

func testAccTFEPolicySet_tagMatchLogicWithTagSelectorAll(organization string, rInt int) string {
	return fmt.Sprintf(`
resource "tfe_workspace" "test" {
  name         = "tst-workspace-%d"
  organization = %q
  tags = {
    env    = "prod"
    region = "us-east-1"
  }
}

resource "tfe_policy_set" "test" {
  name            = "tst-tag-match-%d"
  organization    = %q
  tag_match_logic = "all"
}

resource "tfe_tag_policy_set" "test" {
  policy_set_id = tfe_policy_set.test.id
  key           = "env"
  value         = "prod"
  depends_on    = [tfe_workspace.test]
}

resource "tfe_tag_policy_set" "test2" {
  policy_set_id = tfe_policy_set.test.id
  key           = "region"
  value         = "us-east-1"
  depends_on    = [tfe_workspace.test]
}`, rInt, organization, rInt, organization)
}

func testAccTFEPolicySet_tagMatchLogicWithTagSelectorAny(organization string, rInt int) string {
	return fmt.Sprintf(`
resource "tfe_workspace" "test" {
  name         = "tst-workspace-%d"
  organization = %q
  tags = {
    env    = "prod"
    region = "us-east-1"
  }
}

resource "tfe_policy_set" "test" {
  name            = "tst-tag-match-%d"
  organization    = %q
  tag_match_logic = "any"
}

resource "tfe_tag_policy_set" "test" {
  policy_set_id = tfe_policy_set.test.id
  key           = "env"
  value         = "prod"
  depends_on    = [tfe_workspace.test]
}

resource "tfe_tag_policy_set" "test2" {
  policy_set_id = tfe_policy_set.test.id
  key           = "region"
  value         = "us-east-1"
  depends_on    = [tfe_workspace.test]
}`, rInt, organization, rInt, organization)
}

func testAccTFEPolicySet_tagMatchLogicNoTagSelectors(organization string, rInt int) string {
	return fmt.Sprintf(`
resource "tfe_workspace" "test" {
  name         = "tst-workspace-%d"
  organization = %q
  tags = {
    env    = "prod"
    region = "us-east-1"
  }
}

resource "tfe_policy_set" "test" {
  name            = "tst-tag-match-%d"
  organization    = %q
}`, rInt, organization, rInt, organization)
}

func testAccTFEPolicySet_tagMatchLogicWorkspaceScope(organization string, rInt int) string {
	return fmt.Sprintf(`
resource "tfe_workspace" "test" {
  name         = "tst-workspace-%d"
  organization = %q
  tags = {
    env    = "prod"
    region = "us-east-1"
  }
}

resource "tfe_policy_set" "test" {
  name         = "tst-tag-match-%d"
  organization = %q
}

resource "tfe_workspace_policy_set" "test" {
  policy_set_id = tfe_policy_set.test.id
  workspace_id  = tfe_workspace.test.id
}`, rInt, organization, rInt, organization)
}

func TestAccTFEPolicySet_tagMatchLogicExclusion(t *testing.T) {
	rInt := rand.New(rand.NewSource(time.Now().UnixNano())).Int()

	tfeClient, err := getClientUsingEnv()
	if err != nil {
		t.Fatal(err)
	}

	org, orgCleanup := createOrganization(t, tfeClient, tfe.OrganizationCreateOptions{
		Name:  tfe.String("tst-" + randomString(t)),
		Email: tfe.String(fmt.Sprintf("%s@tfe.local", randomString(t))),
	})
	t.Cleanup(orgCleanup)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccMuxedProviders,
		CheckDestroy:             testAccCheckTFEPolicySetDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccTFEPolicySet_tagMatchLogicExclusionAll(org.Name, rInt),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("tfe_policy_set.test", "tag_match_logic", "all"),
				),
			},
			{
				Config: testAccTFEPolicySet_tagMatchLogicExclusionAny(org.Name, rInt),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("tfe_policy_set.test", "tag_match_logic", "any"),
				),
			},
			{
				ResourceName:            "tfe_policy_set.test",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"overridable"},
			},
			{
				Config: testAccTFEPolicySet_tagMatchLogicExclusionNoTagSelectors(org.Name, rInt),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("tfe_policy_set.test", "tag_match_logic", ""),
				),
			},
			{
				Config: testAccTFEPolicySet_tagMatchLogicExclusionWorkspaceScope(org.Name, rInt),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("tfe_policy_set.test", "tag_match_logic", ""),
				),
			},
			{
				// Switch back from workspace scope to tag-based scoping with "any".
				// Verifies the full round-trip: tag → workspace → tag.
				Config: testAccTFEPolicySet_tagMatchLogicExclusionAny(org.Name, rInt),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("tfe_policy_set.test", "tag_match_logic", "any"),
				),
			},
			{
				// Upgrade tag_match_logic from "any" to "all" to verify the full cycle.
				Config: testAccTFEPolicySet_tagMatchLogicExclusionAll(org.Name, rInt),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("tfe_policy_set.test", "tag_match_logic", "all"),
				),
			},
		},
	})
}

func testAccTFEPolicySet_tagMatchLogicExclusionAll(organization string, rInt int) string {
	return fmt.Sprintf(`
resource "tfe_workspace" "test" {
  name         = "tst-workspace-%d"
  organization = %q
  tags = {
    env    = "staging"
    region = "us-west-2"
  }
}

resource "tfe_policy_set" "test" {
  name            = "tst-tag-match-excl-%d"
  organization    = %q
  global          = true
  tag_match_logic = "all"
}

resource "tfe_tag_policy_set_exclusion" "test" {
  policy_set_id = tfe_policy_set.test.id
  key           = "env"
  value         = "staging"
  depends_on    = [tfe_workspace.test]
}

resource "tfe_tag_policy_set_exclusion" "test2" {
  policy_set_id = tfe_policy_set.test.id
  key           = "region"
  value         = "us-west-2"
  depends_on    = [tfe_workspace.test]
}`, rInt, organization, rInt, organization)
}

func testAccTFEPolicySet_tagMatchLogicExclusionAny(organization string, rInt int) string {
	return fmt.Sprintf(`
resource "tfe_workspace" "test" {
  name         = "tst-workspace-%d"
  organization = %q
  tags = {
    env    = "staging"
    region = "us-west-2"
  }
}

resource "tfe_policy_set" "test" {
  name            = "tst-tag-match-excl-%d"
  organization    = %q
  global          = true
  tag_match_logic = "any"
}

resource "tfe_tag_policy_set_exclusion" "test" {
  policy_set_id = tfe_policy_set.test.id
  key           = "env"
  value         = "staging"
  depends_on    = [tfe_workspace.test]
}

resource "tfe_tag_policy_set_exclusion" "test2" {
  policy_set_id = tfe_policy_set.test.id
  key           = "region"
  value         = "us-west-2"
  depends_on    = [tfe_workspace.test]
}`, rInt, organization, rInt, organization)
}

func testAccTFEPolicySet_tagMatchLogicExclusionNoTagSelectors(organization string, rInt int) string {
	return fmt.Sprintf(`
resource "tfe_workspace" "test" {
  name         = "tst-workspace-%d"
  organization = %q
  tags = {
    env    = "staging"
    region = "us-west-2"
  }
}

resource "tfe_policy_set" "test" {
  name            = "tst-tag-match-excl-%d"
  organization    = %q
}`, rInt, organization, rInt, organization)
}

func testAccTFEPolicySet_tagMatchLogicExclusionWorkspaceScope(organization string, rInt int) string {
	return fmt.Sprintf(`
resource "tfe_workspace" "test" {
  name         = "tst-workspace-%d"
  organization = %q
  tags = {
    env    = "staging"
    region = "us-west-2"
  }
}

resource "tfe_policy_set" "test" {
  name         = "tst-tag-match-excl-%d"
  organization = %q
}

resource "tfe_workspace_policy_set_exclusion" "test" {
  policy_set_id = tfe_policy_set.test.id
  workspace_id  = tfe_workspace.test.id
}`, rInt, organization, rInt, organization)
}

func TestPolicySetGlobalForInclusionType(t *testing.T) {
	cases := map[string][3]bool{ // sentinel, opa, tfpolicy
		"global":     {true, true, true},
		"workspaces": {true, true, false},
		"stacks":     {false, false, false},
		"explicit":   {false, false, false},
		"tags":       {false, false, false},
	}
	for it, want := range cases {
		for i, kind := range []tfe.PolicyKind{tfe.Sentinel, tfe.OPA, tfe.TFPolicy} {
			if got := policySetGlobalForInclusionType(it, kind); got != want[i] {
				t.Errorf("%s/%s: got %v, want %v", it, kind, got, want[i])
			}
		}
	}
}

func TestIsAllScopePolicySetInclusionType(t *testing.T) {
	for it, want := range map[string]bool{
		"global": true, "workspaces": true, "stacks": true,
		"explicit": false, "tags": false, "": false,
	} {
		if got := isAllScopePolicySetInclusionType(it); got != want {
			t.Errorf("%q: got %v, want %v", it, got, want)
		}
	}
}

func policySetInclusionTypeRawConfig(inclusionType, workspaceIDs cty.Value) cty.Value {
	return cty.ObjectVal(map[string]cty.Value{
		"inclusion_type": inclusionType,
		"workspace_ids":  workspaceIDs,
	})
}

func TestValidatePolicySetInclusionTypeWorkspaceIDs(t *testing.T) {
	str := cty.String
	nonEmpty := cty.SetVal([]cty.Value{cty.StringVal("ws-1")})
	cases := map[string]struct {
		config  cty.Value
		wantErr bool
	}{
		"null config":             {cty.NullVal(cty.DynamicPseudoType), false},
		"dynamic unknown":         {cty.DynamicVal, false},
		"inclusion_type null":     {policySetInclusionTypeRawConfig(cty.NullVal(str), nonEmpty), false},
		"inclusion_type unknown":  {policySetInclusionTypeRawConfig(cty.UnknownVal(str), nonEmpty), false},
		"explicit non-empty":      {policySetInclusionTypeRawConfig(cty.StringVal("explicit"), nonEmpty), false},
		"set with unknown member": {policySetInclusionTypeRawConfig(cty.StringVal("global"), cty.SetVal([]cty.Value{cty.UnknownVal(str)})), false},
	}
	for _, it := range []string{"global", "workspaces", "stacks", "tags"} {
		v := cty.StringVal(it)
		cases[it+" non-empty"] = struct {
			config  cty.Value
			wantErr bool
		}{policySetInclusionTypeRawConfig(v, nonEmpty), true}
		cases[it+" null"] = struct {
			config  cty.Value
			wantErr bool
		}{policySetInclusionTypeRawConfig(v, cty.NullVal(cty.Set(str))), false}
		cases[it+" empty"] = struct {
			config  cty.Value
			wantErr bool
		}{policySetInclusionTypeRawConfig(v, cty.SetValEmpty(str)), false}
		cases[it+" unknown"] = struct {
			config  cty.Value
			wantErr bool
		}{policySetInclusionTypeRawConfig(v, cty.UnknownVal(cty.Set(str))), false}
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			err := validatePolicySetInclusionTypeWorkspaceIDs(tc.config)
			if !tc.wantErr {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), "workspace_ids must be empty when inclusion_type is") {
				t.Fatalf("expected workspace_ids error, got: %v", err)
			}
		})
	}
}

const EnablePolicySetInclusionTypeEnvName = "ENABLE_POLICY_SET_INCLUSION_TYPE"

func skipUnlessPolicySetInclusionTypeEnabled(t *testing.T) {
	t.Helper()
	skipIfUnitTest(t)
	skipIfEnterprise(t)

	if value, ok := os.LookupEnv(EnablePolicySetInclusionTypeEnvName); !ok || value == "" {
		t.Skipf("Skipping tests for policy set inclusion_type. Set '%s' to enable tests.", EnablePolicySetInclusionTypeEnvName)
	}
}

func TestAccTFEPolicySet_inclusionTypeWorkspaces(t *testing.T) {
	skipUnlessPolicySetInclusionTypeEnabled(t)

	tfeClient, err := getClientUsingEnv()
	if err != nil {
		t.Fatal(err)
	}

	org, orgCleanup := createBusinessOrganization(t, tfeClient)
	t.Cleanup(orgCleanup)

	resourceName := "tfe_policy_set.foobar"
	wsScope := `inclusion_type = "workspaces"`

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccMuxedProviders,
		CheckDestroy:             testAccCheckTFEPolicySetDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccTFEPolicySet_inclusionType(org.Name, "initial", wsScope),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "inclusion_type", "workspaces"),
					resource.TestCheckResourceAttr(resourceName, "global", "true"),
				),
			},
			{
				// Regression: an unrelated update must not send global.
				Config: testAccTFEPolicySet_inclusionType(org.Name, "changed", wsScope),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "description", "changed"),
					resource.TestCheckResourceAttr(resourceName, "inclusion_type", "workspaces"),
					resource.TestCheckResourceAttr(resourceName, "global", "true"),
				),
			},
			{
				Config: testAccTFEPolicySet_inclusionType(org.Name, "changed", `inclusion_type = "explicit"
  workspace_ids  = [tfe_workspace.foo.id]`),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "inclusion_type", "explicit"),
					resource.TestCheckResourceAttr(resourceName, "global", "false"),
					resource.TestCheckResourceAttr(resourceName, "workspace_ids.#", "1"),
				),
			},
			{
				Config: testAccTFEPolicySet_inclusionType(org.Name, "changed", wsScope),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "inclusion_type", "workspaces"),
					resource.TestCheckResourceAttr(resourceName, "global", "true"),
					resource.TestCheckResourceAttr(resourceName, "workspace_ids.#", "0"),
				),
			},
		},
	})
}

func TestAccTFEPolicySet_inclusionTypeTFPolicy(t *testing.T) {
	skipUnlessPolicySetInclusionTypeEnabled(t)

	orgName := "tst-" + randomString(t)
	resourceName := "tfe_policy_set.foobar"

	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccPreCheck(t)
			testAccCreateTFPolicyOrganizationNamed(t, orgName)
		},
		ProtoV6ProviderFactories: testAccMuxedProviders,
		CheckDestroy:             testAccCheckTFEPolicySetDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccTFEPolicySetTFPolicy_inclusionType(orgName, "workspaces"),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "inclusion_type", "workspaces"),
					resource.TestCheckResourceAttr(resourceName, "global", "false"),
				),
			},
			{
				// "global"/"stacks" are covered by TestAccTFEPolicySet_inclusionTypeTFPolicyAllScopes.
				Config: testAccTFEPolicySetTFPolicy_inclusionType(orgName, "explicit"),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "inclusion_type", "explicit"),
					resource.TestCheckResourceAttr(resourceName, "global", "false"),
				),
			},
		},
	})
}

func TestAccTFEPolicySet_inclusionTypeWorkspaceIDsConflict(t *testing.T) {
	skipUnlessPolicySetInclusionTypeEnabled(t)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccMuxedProviders,
		Steps: []resource.TestStep{
			{
				// Fully known literals so validation runs at plan time.
				Config: `
resource "tfe_policy_set" "test" {
  name           = "tst-inclusion-conflict"
  organization   = "unused-for-plan-validation"
  kind           = "sentinel"
  inclusion_type = "workspaces"
  workspace_ids  = ["ws-placeholder"]
}`,
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`workspace_ids must be empty when inclusion_type is "workspaces"`),
			},
		},
	})
}

func TestPolicySetGlobalNotDeprecated(t *testing.T) {
	if d := resourceTFEPolicySet().Schema["global"].Deprecated; d != "" {
		t.Fatalf("global must not be deprecated, got %q", d)
	}
}

func TestAccTFEPolicySet_inclusionTypeTFPolicyAllScopes(t *testing.T) {
	skipUnlessPolicySetInclusionTypeEnabled(t)
	skipUnlessStackPolicySetsSupported(t)

	rInt := rand.New(rand.NewSource(time.Now().UnixNano())).Int()
	resourceName := "tfe_policy_set.test"
	cfg := func(inclusionType string) string {
		return fmt.Sprintf(`
resource "tfe_organization" "test" {
  name           = "tst-terraform-%d"
  email          = "admin@tfe.local"
  stacks_enabled = true
}

resource "tfe_policy_set" "test" {
  name           = "tst-all-scopes"
  organization   = tfe_organization.test.name
  kind           = "tfpolicy"
  inclusion_type = %q
}`, rInt, inclusionType)
	}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccMuxedProviders,
		CheckDestroy:             testAccCheckTFEPolicySetDestroy,
		Steps: []resource.TestStep{
			{
				Config: cfg("global"),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "inclusion_type", "global"),
					resource.TestCheckResourceAttr(resourceName, "global", "true"),
				),
			},
			{
				Config: cfg("stacks"),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "inclusion_type", "stacks"),
					resource.TestCheckResourceAttr(resourceName, "global", "false"),
				),
			},
			{
				Config: cfg("explicit"),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "inclusion_type", "explicit"),
					resource.TestCheckResourceAttr(resourceName, "global", "false"),
				),
			},
		},
	})
}

func testAccTFEPolicySet_inclusionTypeTags(organization, tagMatchLogic string) string {
	return fmt.Sprintf(`
resource "tfe_workspace" "test" {
  name         = "tst-inclusion-tags-ws"
  organization = "%[1]s"
  tags = {
    env = "prod"
  }
}

resource "tfe_policy_set" "test" {
  name           = "tst-inclusion-tags"
  organization   = "%[1]s"
  inclusion_type = "tags"
  %[2]s
}

resource "tfe_tag_policy_set" "test" {
  policy_set_id = tfe_policy_set.test.id
  depends_on    = [tfe_workspace.test]
  key           = "env"
  value         = "prod"
}`, organization, tagMatchLogic)
}

func TestAccTFEPolicySet_inclusionTypeTags(t *testing.T) {
	skipUnlessPolicySetInclusionTypeEnabled(t)

	tfeClient, err := getClientUsingEnv()
	if err != nil {
		t.Fatal(err)
	}

	org, orgCleanup := createBusinessOrganization(t, tfeClient)
	t.Cleanup(orgCleanup)

	resourceName := "tfe_policy_set.test"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccMuxedProviders,
		CheckDestroy:             testAccCheckTFEPolicySetDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccTFEPolicySet_inclusionTypeTags(org.Name, `tag_match_logic = "any"`),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "inclusion_type", "tags"),
					resource.TestCheckResourceAttr(resourceName, "global", "false"),
					resource.TestCheckResourceAttr(resourceName, "tag_match_logic", "any"),
				),
			},
			{
				// Removing tag_match_logic keeps the existing value.
				Config: testAccTFEPolicySet_inclusionTypeTags(org.Name, ""),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
				Check: resource.TestCheckResourceAttr(resourceName, "tag_match_logic", "any"),
			},
		},
	})
}

func TestAccTFEPolicySet_inclusionTypeExplicitRejectsTagPolicySet(t *testing.T) {
	skipUnlessPolicySetInclusionTypeEnabled(t)

	tfeClient, err := getClientUsingEnv()
	if err != nil {
		t.Fatal(err)
	}

	org, orgCleanup := createBusinessOrganization(t, tfeClient)
	t.Cleanup(orgCleanup)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccMuxedProviders,
		CheckDestroy:             testAccCheckTFEPolicySetDestroy,
		Steps: []resource.TestStep{
			{
				Config:      strings.Replace(testAccTFEPolicySet_inclusionTypeTags(org.Name, ""), `"tags"`, `"explicit"`, 1),
				ExpectError: regexp.MustCompile(`cannot\s+have\s+tag\s+inclusions`),
			},
		},
	})
}

// Removing inclusion_type: all-scope types fall back to the global default (false);
// scoped types keep their current value.
func TestAccTFEPolicySet_removeInclusionType(t *testing.T) {
	skipUnlessPolicySetInclusionTypeEnabled(t)

	tfeClient, err := getClientUsingEnv()
	if err != nil {
		t.Fatal(err)
	}

	org, orgCleanup := createBusinessOrganization(t, tfeClient)
	t.Cleanup(orgCleanup)

	resourceName := "tfe_policy_set.foobar"
	// inclusion_type is computed, so it may be null or empty once removed.
	checkInclusionTypeEmpty := func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[resourceName]
		if !ok {
			return fmt.Errorf("not found: %s", resourceName)
		}
		if v := rs.Primary.Attributes["inclusion_type"]; v != "" {
			return fmt.Errorf("expected empty inclusion_type, got %q", v)
		}
		return nil
	}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccMuxedProviders,
		CheckDestroy:             testAccCheckTFEPolicySetDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccTFEPolicySet_inclusionType(org.Name, "d", `inclusion_type = "workspaces"`),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "inclusion_type", "workspaces"),
					resource.TestCheckResourceAttr(resourceName, "global", "true"),
				),
			},
			{
				Config: testAccTFEPolicySet_inclusionType(org.Name, "d", ""),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(resourceName, plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "global", "false"),
					checkInclusionTypeEmpty,
				),
			},
			{
				Config: testAccTFEPolicySet_inclusionType(org.Name, "d", `inclusion_type = "explicit"
  workspace_ids  = [tfe_workspace.foo.id]`),
				Check: resource.TestCheckResourceAttr(resourceName, "inclusion_type", "explicit"),
			},
			{
				Config: testAccTFEPolicySet_inclusionType(org.Name, "d", `workspace_ids = [tfe_workspace.foo.id]`),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
				Check: resource.TestCheckResourceAttr(resourceName, "inclusion_type", "explicit"),
			},
		},
	})
}

// Not gated: configs written for the released provider must plan empty with this one.
func TestAccTFEPolicySet_upgradeFromReleasedProvider(t *testing.T) {
	skipIfUnitTest(t)

	tfeClient, err := getClientUsingEnv()
	if err != nil {
		t.Fatal(err)
	}

	org, orgCleanup := createBusinessOrganization(t, tfeClient)
	t.Cleanup(orgCleanup)

	cfg := fmt.Sprintf(`
resource "tfe_policy_set" "global_true" {
  name         = "tst-upgrade-global-true"
  organization = "%[1]s"
  kind         = "sentinel"
  global       = true
}

resource "tfe_policy_set" "global_false" {
  name         = "tst-upgrade-global-false"
  organization = "%[1]s"
  kind         = "sentinel"
  global       = false
}

resource "tfe_policy_set" "global_unset" {
  name         = "tst-upgrade-global-unset"
  organization = "%[1]s"
  kind         = "sentinel"
}

resource "tfe_workspace" "x" {
  name         = "tst-upgrade-ws"
  organization = "%[1]s"
}

resource "tfe_policy_set" "workspace_ids" {
  name          = "tst-upgrade-workspace-ids"
  organization  = "%[1]s"
  kind          = "sentinel"
  workspace_ids = [tfe_workspace.x.id]
}

resource "tfe_policy_set" "tag_match_logic" {
  name            = "tst-upgrade-tag-match-logic"
  organization    = "%[1]s"
  kind            = "opa"
  tag_match_logic = "any"
}`, org.Name)

	resource.Test(t, resource.TestCase{
		PreCheck:     func() { testAccPreCheck(t) },
		CheckDestroy: testAccCheckTFEPolicySetDestroy,
		// inclusion_type was added after 0.84.0, so it is absent from the recorded state.
		Steps: testAccFrameworkMigrationSteps(t, "tfe_policy_set", "0.84.0", cfg,
			withIgnoredAttributes("inclusion_type")),
	})
}

// Not gated: removing global from the config reverts it to the default of false, as in the released provider.
func TestAccTFEPolicySet_removeGlobalRevertsToDefault(t *testing.T) {
	skipIfUnitTest(t)

	tfeClient, err := getClientUsingEnv()
	if err != nil {
		t.Fatal(err)
	}

	org, orgCleanup := createBusinessOrganization(t, tfeClient)
	t.Cleanup(orgCleanup)

	resourceName := "tfe_policy_set.foobar"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccMuxedProviders,
		CheckDestroy:             testAccCheckTFEPolicySetDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccTFEPolicySet_inclusionType(org.Name, "global", "global = true"),
				Check:  resource.TestCheckResourceAttr(resourceName, "global", "true"),
			},
			{
				Config: testAccTFEPolicySet_inclusionType(org.Name, "global", ""),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("tfe_policy_set.foobar", plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.TestCheckResourceAttr(resourceName, "global", "false"),
			},
		},
	})
}

func testAccTFEPolicySet_inclusionType(organization, description, scope string) string {
	return fmt.Sprintf(`
resource "tfe_sentinel_policy" "foo" {
  name         = "policy-foo"
  policy       = "main = rule { true }"
  organization = "%[1]s"
}

resource "tfe_workspace" "foo" {
  name         = "workspace-foo"
  organization = "%[1]s"
}

resource "tfe_policy_set" "foobar" {
  name         = "tst-inclusion-type"
  description  = "%[2]s"
  organization = "%[1]s"
  kind         = "sentinel"
  policy_ids   = [tfe_sentinel_policy.foo.id]
  %[3]s
}`, organization, description, scope)
}

func testAccTFEPolicySetTFPolicy_inclusionType(organization, inclusionType string) string {
	return fmt.Sprintf(`
resource "tfe_policy_set" "foobar" {
  name           = "tst-tfpolicy-inclusion-type"
  organization   = "%s"
  kind           = "tfpolicy"
  inclusion_type = "%s"
}`, organization, inclusionType)
}

func TestPolicySetCustomizeDiffInclusionType(t *testing.T) {
	str := cty.String
	res := resourceTFEPolicySet()
	block := res.CoreConfigSchema()
	ty := block.ImpliedType()

	build := func(vals map[string]cty.Value) cty.Value {
		attrs := map[string]cty.Value{}
		for name, at := range ty.AttributeTypes() {
			attrs[name] = cty.NullVal(at)
		}
		for k, v := range vals {
			attrs[k] = v
		}
		return cty.ObjectVal(attrs)
	}
	wsIDs := cty.SetVal([]cty.Value{cty.StringVal("ws-x")})

	cases := map[string]struct {
		state, config  map[string]cty.Value
		wantGlobal     string // "" means no planned change expected
		wantITComputed bool
		wantGlobalComp bool
		wantIT         string
		noState        bool // new resource
		wantNoDiff     bool // no planned change to global or inclusion_type
	}{
		"workspace_ids only makes global set non-global": {
			state:      map[string]cty.Value{"global": cty.True, "inclusion_type": cty.StringVal("")},
			config:     map[string]cty.Value{"workspace_ids": wsIDs},
			wantGlobal: "false", wantITComputed: true,
		},
		"unknown inclusion_type makes global computed": {
			state:          map[string]cty.Value{"global": cty.False, "inclusion_type": cty.StringVal("")},
			config:         map[string]cty.Value{"inclusion_type": cty.UnknownVal(str)},
			wantGlobalComp: true,
		},
		"unknown global makes inclusion_type computed": {
			state:          map[string]cty.Value{"global": cty.False, "inclusion_type": cty.StringVal("explicit")},
			config:         map[string]cty.Value{"global": cty.UnknownVal(cty.Bool)},
			wantITComputed: true,
		},
		"wholly unknown workspace_ids still plans known global false": {
			state:      map[string]cty.Value{"global": cty.True, "inclusion_type": cty.StringVal("")},
			config:     map[string]cty.Value{"workspace_ids": cty.UnknownVal(cty.Set(str))},
			wantGlobal: "false", wantITComputed: true,
		},
		"neither attribute reverts drifted global": {
			state:      map[string]cty.Value{"global": cty.True, "inclusion_type": cty.StringVal("")},
			config:     map[string]cty.Value{},
			wantGlobal: "false", wantITComputed: true,
		},
		"neither attribute with global false has no diff": {
			state:      map[string]cty.Value{"global": cty.False, "inclusion_type": cty.StringVal("")},
			config:     map[string]cty.Value{},
			wantNoDiff: true,
		},
		"new resource with neither attribute plans global false": {
			config:     map[string]cty.Value{},
			noState:    true,
			wantGlobal: "false",
		},
		"inclusion_type workspaces config matches state": {
			state:      map[string]cty.Value{"global": cty.True, "inclusion_type": cty.StringVal("workspaces")},
			config:     map[string]cty.Value{"inclusion_type": cty.StringVal("workspaces")},
			wantNoDiff: true,
		},
		"inclusion_type workspaces plans global true": {
			state:      map[string]cty.Value{"global": cty.False, "inclusion_type": cty.StringVal("")},
			config:     map[string]cty.Value{"inclusion_type": cty.StringVal("workspaces")},
			wantGlobal: "true", wantIT: "workspaces",
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			common := map[string]cty.Value{
				"id": cty.StringVal("polset-1"), "name": cty.StringVal("p"), "organization": cty.StringVal("org"),
				"kind": cty.StringVal("sentinel"),
			}
			merge := func(m map[string]cty.Value) map[string]cty.Value {
				out := map[string]cty.Value{}
				for k, v := range common {
					out[k] = v
				}
				for k, v := range m {
					out[k] = v
				}
				return out
			}
			var s *sdkterraform.InstanceState
			if !tc.noState {
				s = sdkterraform.NewInstanceStateShimmedFromValue(build(merge(tc.state)), 0)
				s.ID = "polset-1"
			} else {
				s = &sdkterraform.InstanceState{}
			}
			cfgVal := build(merge(tc.config))
			s.RawConfig = cfgVal
			rc := sdkterraform.NewResourceConfigShimmed(cfgVal, block)
			diff, err := res.SimpleDiff(context.Background(), s, rc, ConfiguredClient{Organization: "org"})
			if err != nil {
				t.Fatal(err)
			}
			if tc.wantNoDiff {
				if diff != nil && (diff.Attributes["global"] != nil || diff.Attributes["inclusion_type"] != nil) {
					t.Fatalf("unexpected diff: %#v", diff.Attributes)
				}
				return
			}
			if diff == nil {
				t.Fatal("expected a diff")
			}
			g, it := diff.Attributes["global"], diff.Attributes["inclusion_type"]
			if tc.wantGlobal != "" && (g == nil || g.New != tc.wantGlobal) {
				t.Fatalf("global diff = %#v, want new %q", g, tc.wantGlobal)
			}
			if tc.wantGlobalComp && (g == nil || !g.NewComputed) {
				t.Fatalf("global diff = %#v, want computed", g)
			}
			if tc.wantITComputed && (it == nil || !it.NewComputed) {
				t.Fatalf("inclusion_type diff = %#v, want computed", it)
			}
			if tc.wantIT != "" && (it == nil || it.New != tc.wantIT) {
				t.Fatalf("inclusion_type diff = %#v, want new %q", it, tc.wantIT)
			}
		})
	}
}

func TestValidatePolicySetInclusionTypeConfig(t *testing.T) {
	str := cty.String
	cfg := func(it, tml cty.Value) cty.Value {
		return cty.ObjectVal(map[string]cty.Value{"inclusion_type": it, "tag_match_logic": tml})
	}
	s := cty.StringVal
	null := cty.NullVal(str)
	unk := cty.UnknownVal(str)
	cases := map[string]struct {
		config    cty.Value
		kind      tfe.PolicyKind
		kindKnown bool
		stored    string
		wantErr   string
	}{
		"null config":             {cty.NullVal(cty.DynamicPseudoType), tfe.Sentinel, true, "", ""},
		"dynamic unknown":         {cty.DynamicVal, tfe.Sentinel, true, "", ""},
		"inclusion_type null":     {cfg(null, s("any")), tfe.Sentinel, true, "", ""},
		"inclusion_type unknown":  {cfg(unk, s("any")), tfe.Sentinel, true, "", ""},
		"global sentinel":         {cfg(s("global"), null), tfe.Sentinel, true, "", `inclusion_type "global" requires kind "tfpolicy"`},
		"stacks opa":              {cfg(s("stacks"), null), tfe.OPA, true, "", `inclusion_type "stacks" requires kind "tfpolicy"`},
		"global tfpolicy":         {cfg(s("global"), null), tfe.TFPolicy, true, "", ""},
		"global kind unknown":     {cfg(s("global"), null), tfe.Sentinel, false, "", ""},
		"workspaces sentinel":     {cfg(s("workspaces"), null), tfe.Sentinel, true, "", ""},
		"explicit opa":            {cfg(s("explicit"), null), tfe.OPA, true, "", ""},
		"stacks with tml":         {cfg(s("stacks"), s("any")), tfe.TFPolicy, true, "", "tag_match_logic must be omitted"},
		"explicit with tml":       {cfg(s("explicit"), s("all")), tfe.Sentinel, true, "", "tag_match_logic must be omitted"},
		"stacks with unknown tml": {cfg(s("stacks"), unk), tfe.TFPolicy, true, "", ""},
		"workspaces with tml":     {cfg(s("workspaces"), s("any")), tfe.Sentinel, true, "", ""},
		"tags create no tml":      {cfg(s("tags"), null), tfe.Sentinel, true, "", `must be "any" or "all"`},
		"tags stored empty":       {cfg(s("tags"), null), tfe.Sentinel, true, "", `must be "any" or "all"`},
		"tags stored any":         {cfg(s("tags"), null), tfe.Sentinel, true, "any", ""},
		"tags stored all":         {cfg(s("tags"), null), tfe.Sentinel, true, "all", ""},
		"tags with tml":           {cfg(s("tags"), s("all")), tfe.Sentinel, true, "", ""},
		"tags with unknown tml":   {cfg(s("tags"), unk), tfe.Sentinel, true, "", ""},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			err := validatePolicySetInclusionTypeConfig(tc.config, tc.kind, tc.kindKnown, tc.stored)
			if tc.wantErr == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("want error containing %q, got: %v", tc.wantErr, err)
			}
		})
	}
}

func TestCheckPolicySetInclusionTypeSupported(t *testing.T) {
	const prefix = "inclusion_type requires HCP Terraform or Terraform Enterprise 2.2"
	cases := []struct {
		cloud   bool
		version string
		wantErr bool
	}{
		{true, "", false},
		{true, "2.0.0", false},
		{false, "2.2.0", false},
		{false, "2.3.1", false},
		{false, "2.1.0", true},
		{false, "v202401-1", true},
		{false, "", true},
	}
	for _, tc := range cases {
		err := checkPolicySetInclusionTypeSupported(tc.cloud, tc.version)
		if !tc.wantErr {
			if err != nil {
				t.Errorf("cloud=%v version=%q: unexpected error: %v", tc.cloud, tc.version, err)
			}
			continue
		}
		if err == nil || !strings.HasPrefix(err.Error(), prefix) || !strings.Contains(err.Error(), "global") {
			t.Errorf("cloud=%v version=%q: want 2.2 error, got: %v", tc.cloud, tc.version, err)
		}
		if err != nil && tc.version == "2.1.0" && strings.Contains(err.Error(), "<nil>") {
			t.Errorf("version=%q: message must not contain <nil>: %v", tc.version, err)
		}
	}
}

func TestPolicySetTagMatchLogicOmission(t *testing.T) {
	res := resourceTFEPolicySet()
	block := res.CoreConfigSchema()
	ty := block.ImpliedType()
	build := func(vals map[string]cty.Value) cty.Value {
		attrs := map[string]cty.Value{}
		for name, at := range ty.AttributeTypes() {
			attrs[name] = cty.NullVal(at)
		}
		for k, v := range vals {
			attrs[k] = v
		}
		return cty.ObjectVal(attrs)
	}
	common := map[string]cty.Value{
		"id": cty.StringVal("polset-1"), "name": cty.StringVal("p"), "organization": cty.StringVal("org"),
		"kind": cty.StringVal("sentinel"),
	}
	merge := func(m map[string]cty.Value) map[string]cty.Value {
		out := map[string]cty.Value{}
		for k, v := range common {
			out[k] = v
		}
		for k, v := range m {
			out[k] = v
		}
		return out
	}
	cases := map[string]struct {
		state, config map[string]cty.Value
		noState       bool
		wantTMLDiff   bool
		wantErr       string
	}{
		"tags suppresses reset": {
			state:  map[string]cty.Value{"global": cty.False, "inclusion_type": cty.StringVal("tags"), "tag_match_logic": cty.StringVal("any")},
			config: map[string]cty.Value{"inclusion_type": cty.StringVal("tags")},
		},
		"null inclusion_type still plans reset": {
			state:       map[string]cty.Value{"global": cty.False, "inclusion_type": cty.StringVal(""), "tag_match_logic": cty.StringVal("any")},
			config:      map[string]cty.Value{},
			wantTMLDiff: true,
		},
		"create tags without tml errors": {
			config:  map[string]cty.Value{"inclusion_type": cty.StringVal("tags")},
			noState: true,
			wantErr: `must be "any" or "all"`,
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			var s *sdkterraform.InstanceState
			if tc.noState {
				s = &sdkterraform.InstanceState{}
			} else {
				s = sdkterraform.NewInstanceStateShimmedFromValue(build(merge(tc.state)), 0)
				s.ID = "polset-1"
			}
			cfgVal := build(merge(tc.config))
			s.RawConfig = cfgVal
			rc := sdkterraform.NewResourceConfigShimmed(cfgVal, block)
			diff, err := res.SimpleDiff(context.Background(), s, rc, ConfiguredClient{Organization: "org"})
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("want error containing %q, got: %v", tc.wantErr, err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			var got bool
			if diff != nil {
				got = diff.Attributes["tag_match_logic"] != nil
			}
			if got != tc.wantTMLDiff {
				t.Fatalf("tag_match_logic diff present = %v, want %v (%#v)", got, tc.wantTMLDiff, diff)
			}
		})
	}
}
