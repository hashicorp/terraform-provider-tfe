// Copyright IBM Corp. 2018, 2026
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"fmt"
	"math/rand"
	"regexp"
	"testing"
	"time"

	tfe "github.com/hashicorp/go-tfe"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

// Known Tool Versions that will exist in the TFE/TFC instance that's
// being used for acceptance testing. Once the /api/v2/tool-versions endpoint
// is available in go-tfe, we can retrieve this dynamically.
const KnownOPAToolVersion = "0.44.0"
const KnownSentinelToolVersion = "0.22.1"

func TestAccTFEPolicySetDataSource_basic(t *testing.T) {
	tfeClient, err := getClientUsingEnv()
	if err != nil {
		t.Fatal(err)
	}

	org, orgCleanup := createBusinessOrganization(t, tfeClient)
	t.Cleanup(orgCleanup)

	rInt := rand.New(rand.NewSource(time.Now().UnixNano())).Int()

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccMuxedProviders,
		Steps: []resource.TestStep{
			{
				Config: testAccTFEPolicySetDataSourceConfig_basic(org.Name, rInt),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet("data.tfe_policy_set.bar", "id"),
					resource.TestCheckResourceAttr(
						"data.tfe_policy_set.bar", "name", fmt.Sprintf("tst-policy-set-%d", rInt)),
					resource.TestCheckResourceAttr(
						"data.tfe_policy_set.bar", "description", "Policy Set"),
					resource.TestCheckResourceAttr(
						"data.tfe_policy_set.bar", "global", "false"),
					resource.TestCheckResourceAttr(
						"data.tfe_policy_set.bar", "organization", org.Name),
					resource.TestCheckResourceAttr(
						"data.tfe_policy_set.bar", "policy_ids.#", "1"),
					resource.TestCheckResourceAttr(
						"data.tfe_policy_set.bar", "agent_enabled", "false"),
					resource.TestCheckResourceAttr(
						"data.tfe_policy_set.bar", "workspace_ids.#", "1"),
					resource.TestCheckResourceAttr(
						"data.tfe_policy_set.bar", "excluded_workspace_ids.#", "1"),
					resource.TestCheckResourceAttr(
						"data.tfe_policy_set.bar", "project_ids.#", "1"),
					resource.TestCheckResourceAttr(
						"data.tfe_policy_set.bar", "vcs_repo.#", "0"),
				),
			},
		},
	},
	)
}

func TestAccTFEPolicySetDataSource_pinnedPolicyRuntimeVersion(t *testing.T) {
	tfeClient, err := getClientUsingEnv()
	if err != nil {
		t.Fatal(err)
	}

	org, orgCleanup := createBusinessOrganization(t, tfeClient)
	t.Cleanup(orgCleanup)

	rInt := rand.New(rand.NewSource(time.Now().UnixNano())).Int()

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		CheckDestroy:             testAccCheckTFESentinelVersionDestroy,
		ProtoV6ProviderFactories: testAccMuxedProviders,
		Steps: []resource.TestStep{
			{
				Config: testAccTFEPolicySetDataSourceConfig_pinnedPolicyRuntimeVersion(org.Name, rInt, KnownSentinelToolVersion),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet("data.tfe_policy_set.bar", "id"),
					resource.TestCheckResourceAttr(
						"data.tfe_policy_set.bar", "name", fmt.Sprintf("tst-policy-set-%d", rInt)),
					resource.TestCheckResourceAttr(
						"data.tfe_policy_set.bar", "description", "Policy Set"),
					resource.TestCheckResourceAttr(
						"data.tfe_policy_set.bar", "global", "false"),
					resource.TestCheckResourceAttr(
						"data.tfe_policy_set.bar", "organization", org.Name),
					resource.TestCheckResourceAttr(
						"data.tfe_policy_set.bar", "policy_ids.#", "1"),
					resource.TestCheckResourceAttr(
						"data.tfe_policy_set.bar", "agent_enabled", "true"),
					resource.TestCheckResourceAttr(
						"data.tfe_policy_set.bar", "policy_tool_version", KnownSentinelToolVersion),
					resource.TestCheckResourceAttr(
						"data.tfe_policy_set.bar", "workspace_ids.#", "1"),
					resource.TestCheckResourceAttr(
						"data.tfe_policy_set.bar", "excluded_workspace_ids.#", "1"),
					resource.TestCheckResourceAttr(
						"data.tfe_policy_set.bar", "project_ids.#", "1"),
					resource.TestCheckResourceAttr(
						"data.tfe_policy_set.bar", "vcs_repo.#", "0"),
				),
			},
		},
	},
	)
}

func TestAccTFEPolicySetDataSourceOPA_basic(t *testing.T) {
	tfeClient, err := getClientUsingEnv()
	if err != nil {
		t.Fatal(err)
	}

	org, orgCleanup := createBusinessOrganization(t, tfeClient)
	t.Cleanup(orgCleanup)

	rInt := rand.New(rand.NewSource(time.Now().UnixNano())).Int()

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		CheckDestroy:             testAccCheckTFEOPAVersionDestroy,
		ProtoV6ProviderFactories: testAccMuxedProviders,
		Steps: []resource.TestStep{
			{
				Config: testAccTFEPolicySetDataSourceConfigOPA_basic(org.Name, rInt, KnownOPAToolVersion),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet("data.tfe_policy_set.bar", "id"),
					resource.TestCheckResourceAttr(
						"data.tfe_policy_set.bar", "name", fmt.Sprintf("tst-policy-set-%d", rInt)),
					resource.TestCheckResourceAttr(
						"data.tfe_policy_set.bar", "description", "Policy Set"),
					resource.TestCheckResourceAttr(
						"data.tfe_policy_set.bar", "global", "false"),
					resource.TestCheckResourceAttr(
						"data.tfe_policy_set.bar", "organization", org.Name),
					resource.TestCheckResourceAttr(
						"data.tfe_policy_set.bar", "kind", "opa"),
					resource.TestCheckResourceAttr(
						"data.tfe_policy_set.bar", "agent_enabled", "true"),
					resource.TestCheckResourceAttr(
						"data.tfe_policy_set.bar", "overridable", "true"),
					resource.TestCheckResourceAttr(
						"data.tfe_policy_set.bar", "workspace_ids.#", "1"),
					resource.TestCheckResourceAttr(
						"data.tfe_policy_set.bar", "excluded_workspace_ids.#", "1"),
					resource.TestCheckResourceAttr(
						"data.tfe_policy_set.bar", "project_ids.#", "1"),
					resource.TestCheckResourceAttr(
						"data.tfe_policy_set.bar", "vcs_repo.#", "0"),
				),
			},
		},
	},
	)
}

func TestAccTFEPolicySetDataSourceTFPolicy_basic(t *testing.T) {
	orgName := "tst-" + randomString(t)
	rInt := rand.New(rand.NewSource(time.Now().UnixNano())).Int()

	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccPreCheck(t)
			testAccCreateTFPolicyOrganizationNamed(t, orgName)
		},
		ProtoV6ProviderFactories: testAccMuxedProviders,
		Steps: []resource.TestStep{
			{
				Config: testAccTFEPolicySetDataSourceConfigTFPolicy_basic(orgName, rInt),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrPair(
						"data.tfe_policy_set.bar", "id", "tfe_policy_set.foobar", "id"),
					resource.TestCheckResourceAttr(
						"data.tfe_policy_set.bar", "name", fmt.Sprintf("tst-policy-set-%d", rInt)),
					resource.TestCheckResourceAttr(
						"data.tfe_policy_set.bar", "organization", orgName),
					resource.TestCheckResourceAttr(
						"data.tfe_policy_set.bar", "kind", "tfpolicy"),
					resource.TestCheckResourceAttr(
						"data.tfe_policy_set.bar", "overridable", "false"),
					resource.TestCheckResourceAttrSet(
						"data.tfe_policy_set.bar", "agent_enabled"),
					resource.TestCheckResourceAttr(
						"data.tfe_policy_set.bar", "policy_tool_version", "latest"),
				),
			},
		},
	})
}

func TestAccTFEPolicySetDataSource_vcs(t *testing.T) {
	tfeClient, err := getClientUsingEnv()
	if err != nil {
		t.Fatal(err)
	}

	org, orgCleanup := createBusinessOrganization(t, tfeClient)
	t.Cleanup(orgCleanup)

	rInt := rand.New(rand.NewSource(time.Now().UnixNano())).Int()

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
				t.Skip("Please set GITHUB_POLIY_SET_PATH to run this test")
			}
		},
		ProtoV6ProviderFactories: testAccMuxedProviders,
		Steps: []resource.TestStep{
			{
				Config: testAccTFEPolicySetDataSourceConfig_vcs(org.Name, rInt),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet("data.tfe_policy_set.bar", "id"),
					resource.TestCheckResourceAttr(
						"data.tfe_policy_set.bar", "name", fmt.Sprintf("tst-policy-set-%d", rInt)),
					resource.TestCheckResourceAttr(
						"data.tfe_policy_set.bar", "description", "Policy Set"),
					resource.TestCheckResourceAttr(
						"data.tfe_policy_set.bar", "global", "false"),
					resource.TestCheckResourceAttr(
						"data.tfe_policy_set.bar", "kind", "sentinel"),
					resource.TestCheckResourceAttr(
						"data.tfe_policy_set.bar", "agent_enabled", "false"),
					resource.TestCheckResourceAttr(
						"data.tfe_policy_set.bar", "organization", org.Name),
					resource.TestCheckResourceAttr(
						"data.tfe_policy_set.bar", "policy_ids.#", "0"),
					resource.TestCheckResourceAttr(
						"data.tfe_policy_set.bar", "workspace_ids.#", "0"),
					resource.TestCheckResourceAttr(
						"data.tfe_policy_set.bar", "excluded_workspace_ids.#", "0"),
					resource.TestCheckResourceAttr(
						"data.tfe_policy_set.bar", "project_ids.#", "0"),
					resource.TestCheckResourceAttr(
						"data.tfe_policy_set.bar", "vcs_repo.#", "1"),
					resource.TestCheckResourceAttr(
						"data.tfe_policy_set.bar", "policy_update_patterns.#", "2"),
					resource.TestCheckResourceAttr(
						"data.tfe_policy_set.bar", "policy_update_patterns.0", "**/*.sentinel"),
					resource.TestCheckResourceAttr(
						"data.tfe_policy_set.bar", "policy_update_patterns.1", "policies/**/*.hcl"),
				),
			},
		},
	},
	)
}

func TestAccTFEPolicySetDataSource_notFound(t *testing.T) {
	rInt := rand.New(rand.NewSource(time.Now().UnixNano())).Int()

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccMuxedProviders,
		Steps: []resource.TestStep{
			{
				Config:      testAccTFEPolicySetDataSourceConfig_notFound(rInt),
				ExpectError: regexp.MustCompile(`Error: could not find policy set`),
			},
		},
	},
	)
}

func testAccTFEPolicySetDataSourceConfig_basic(organization string, rInt int) string {
	return fmt.Sprintf(`
locals {
  organization_name = "%s"
}

resource "tfe_workspace" "foobar" {
  name         = "workspace-foo-%d"
  organization = local.organization_name
}

resource "tfe_project" "foobar" {
  name         = "project-foo-%d"
  organization = local.organization_name
}

resource "tfe_sentinel_policy" "foo" {
  name         = "policy-foo"
  policy       = "main = rule { true }"
  organization = local.organization_name
}

resource "tfe_policy_set" "foobar" {
  name         = "tst-policy-set-%d"
  description  = "Policy Set"
  organization = local.organization_name
  policy_ids   = [tfe_sentinel_policy.foo.id]
  workspace_ids = [tfe_workspace.foobar.id]
}

resource "tfe_project_policy_set" "foobar" {
	policy_set_id = tfe_policy_set.foobar.id
	project_id = tfe_project.foobar.id
}

resource "tfe_workspace_policy_set_exclusion" "foobar" {
	policy_set_id = tfe_policy_set.foobar.id
	workspace_id = tfe_workspace.foobar.id
}

data "tfe_policy_set" "bar" {
  name = tfe_policy_set.foobar.name
  organization = local.organization_name
  depends_on=[tfe_policy_set.foobar, tfe_project_policy_set.foobar, tfe_workspace_policy_set_exclusion.foobar]
}`, organization, rInt, rInt, rInt)
}

func testAccTFEPolicySetDataSourceConfig_pinnedPolicyRuntimeVersion(organization string, rInt int, version string) string {
	return fmt.Sprintf(`
locals {
  organization_name = "%s"
}

resource "tfe_workspace" "foobar" {
  name         = "workspace-foo-%d"
  organization = local.organization_name
}

resource "tfe_project" "foobar" {
  name         = "project-foo-%d"
  organization = local.organization_name
}

resource "tfe_sentinel_policy" "foo" {
  name         = "policy-foo"
  policy       = "main = rule { true }"
  organization = local.organization_name
}

resource "tfe_policy_set" "foobar" {
  name         = "tst-policy-set-%d"
  description  = "Policy Set"
  organization = local.organization_name
  agent_enabled = true
  policy_tool_version = "%s"
  policy_ids   = [tfe_sentinel_policy.foo.id]
  workspace_ids = [tfe_workspace.foobar.id]
}

resource "tfe_project_policy_set" "foobar" {
	policy_set_id = tfe_policy_set.foobar.id
	project_id = tfe_project.foobar.id
}

resource "tfe_workspace_policy_set_exclusion" "foobar" {
	policy_set_id = tfe_policy_set.foobar.id
	workspace_id = tfe_workspace.foobar.id
}

data "tfe_policy_set" "bar" {
  name = tfe_policy_set.foobar.name
  organization = local.organization_name
  depends_on=[tfe_policy_set.foobar, tfe_project_policy_set.foobar, tfe_workspace_policy_set_exclusion.foobar]
}`, organization, rInt, rInt, rInt, version)
}

func testAccTFEPolicySetDataSourceConfigOPA_basic(organization string, rInt int, version string) string {
	return fmt.Sprintf(`
locals {
  organization_name = "%s"
}

resource "tfe_workspace" "foobar" {
  name         = "workspace-foo-%d"
  organization = local.organization_name
}

resource "tfe_project" "foobar" {
  name         = "project-foo-%d"
  organization = local.organization_name
}

resource "tfe_policy_set" "foobar" {
  name         = "tst-policy-set-%d"
  description  = "Policy Set"
  organization = local.organization_name
  kind         = "opa"
  agent_enabled = true
  policy_tool_version = "%s"
  overridable  = true
  workspace_ids = [tfe_workspace.foobar.id]
}

resource "tfe_project_policy_set" "foobar" {
	policy_set_id = tfe_policy_set.foobar.id
	project_id = tfe_project.foobar.id
}

resource "tfe_workspace_policy_set_exclusion" "foobar" {
	policy_set_id = tfe_policy_set.foobar.id
	workspace_id = tfe_workspace.foobar.id
}

data "tfe_policy_set" "bar" {
  name = tfe_policy_set.foobar.name
  organization = local.organization_name
  kind = "opa"
  depends_on=[tfe_policy_set.foobar, tfe_project_policy_set.foobar, tfe_workspace_policy_set_exclusion.foobar]
}`, organization, rInt, rInt, rInt, version)
}

func testAccTFEPolicySetDataSourceConfigTFPolicy_basic(organization string, rInt int) string {
	return fmt.Sprintf(`
resource "tfe_policy_set" "foobar" {
  name         = "tst-policy-set-%d"
  description  = "Policy Set"
  organization = "%s"
  kind         = "tfpolicy"
}

data "tfe_policy_set" "bar" {
  name         = tfe_policy_set.foobar.name
  organization = tfe_policy_set.foobar.organization
  kind         = "tfpolicy"
}`, rInt, organization)
}

func testAccTFEPolicySetDataSourceConfig_vcs(organization string, rInt int) string {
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
  name         = "tst-policy-set-%d"
  description  = "Policy Set"
  organization = local.organization_name
  policy_update_patterns = ["**/*.sentinel", "policies/**/*.hcl"]
  vcs_repo {
	identifier         = "%s"
	branch             = "main"
	ingress_submodules = true
	oauth_token_id     = tfe_oauth_client.test.oauth_token_id
  }

  policies_path = "%s"
}

data "tfe_policy_set" "bar" {
  name         = tfe_policy_set.foobar.name
  organization = local.organization_name
}
`, organization,
		envGithubToken,
		rInt,
		envGithubPolicySetIdentifier,
		envGithubPolicySetPath,
	)
}

func testAccTFEPolicySetDataSourceConfig_notFound(rInt int) string {
	return fmt.Sprintf(`
resource "tfe_organization" "foobar" {
  name  = "tst-terraform-%d"
  email = "admin@company.com"
}

data "tfe_policy_set" "not-found" {
  name = "does-not-exist"
  organization = tfe_organization.foobar.id
}`, rInt)
}

func TestAccTFEPolicySetDataSource_tagMatchLogic(t *testing.T) {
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
		Steps: []resource.TestStep{
			{
				// "all" — data source reads back the value set on the resource.
				Config: testAccTFEPolicySetDataSourceConfig_tagMatchLogic(org.Name, rInt, "all"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("data.tfe_policy_set.bar", "tag_match_logic", "all"),
				),
			},
			{
				// "any" — update the resource and verify the data source reflects the change.
				Config: testAccTFEPolicySetDataSourceConfig_tagMatchLogic(org.Name, rInt, "any"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("data.tfe_policy_set.bar", "tag_match_logic", "any"),
				),
			},
			{
				// No tag_match_logic set on the resource (selectors removed) — data source reads back "".
				Config: testAccTFEPolicySetDataSourceConfig_tagMatchLogicNoSelectors(org.Name, rInt),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("data.tfe_policy_set.bar", "tag_match_logic", ""),
				),
			},
		},
	})
}

func testAccTFEPolicySetDataSourceConfig_tagMatchLogic(organization string, rInt int, tagMatchLogic string) string {
	return fmt.Sprintf(`
resource "tfe_workspace" "test" {
  name         = "tst-workspace-%d"
  organization = %q
  tags = {
    env = "prod"
  }
}

resource "tfe_policy_set" "test" {
  name            = "tst-tag-match-%d"
  organization    = %q
  tag_match_logic = %q
}

resource "tfe_tag_policy_set" "test" {
  policy_set_id = tfe_policy_set.test.id
  key           = "env"
  value         = "prod"
  depends_on    = [tfe_workspace.test]
}

data "tfe_policy_set" "bar" {
  name         = tfe_policy_set.test.name
  organization = %q
  depends_on   = [tfe_policy_set.test, tfe_tag_policy_set.test]
}`, rInt, organization, rInt, organization, tagMatchLogic, organization)
}

func testAccTFEPolicySetDataSourceConfig_tagMatchLogicNoSelectors(organization string, rInt int) string {
	return fmt.Sprintf(`
resource "tfe_workspace" "test" {
  name         = "tst-workspace-%d"
  organization = %q
  tags = {
    env = "prod"
  }
}

resource "tfe_policy_set" "test" {
  name         = "tst-tag-match-%d"
  organization = %q
}

data "tfe_policy_set" "bar" {
  name         = tfe_policy_set.test.name
  organization = %q
  depends_on   = [tfe_policy_set.test]
}`, rInt, organization, rInt, organization, organization)
}

func TestAccTFEPolicySetDataSource_inclusionType(t *testing.T) {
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
		Steps: []resource.TestStep{
			{
				Config: testAccTFEPolicySetDataSourceConfig_inclusionType(org.Name),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("data.tfe_policy_set.bar", "inclusion_type", "workspaces"),
					resource.TestCheckResourceAttr("data.tfe_policy_set.bar", "global", "true"),
				),
			},
		},
	})
}

func testAccTFEPolicySetDataSourceConfig_inclusionType(organization string) string {
	return fmt.Sprintf(`
resource "tfe_sentinel_policy" "foo" {
  name         = "policy-foo"
  policy       = "main = rule { true }"
  organization = "%[1]s"
}

resource "tfe_policy_set" "foobar" {
  name           = "tst-inclusion-type-ds"
  organization   = "%[1]s"
  kind           = "sentinel"
  policy_ids     = [tfe_sentinel_policy.foo.id]
  inclusion_type = "workspaces"
}

data "tfe_policy_set" "bar" {
  name         = tfe_policy_set.foobar.name
  organization = "%[1]s"
}`, organization)
}
