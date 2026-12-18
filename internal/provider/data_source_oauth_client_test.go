// Copyright IBM Corp. 2018, 2025
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"fmt"
	"math/rand"
	"regexp"
	"testing"
	"time"

	"github.com/hashicorp/go-tfe"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func testAccTFEOAuthClientDataSourcePreCheck(t *testing.T) {
	testAccPreCheck(t)
	if envGithubToken == "" {
		t.Skip("Please set GITHUB_TOKEN to run this test")
	}
}

func TestAccTFEOAuthClientDataSource_basic(t *testing.T) {
	rInt := rand.New(rand.NewSource(time.Now().UnixNano())).Int()

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccTFEOAuthClientDataSourcePreCheck(t) },
		ProtoV6ProviderFactories: testAccMuxedProviders,
		Steps: []resource.TestStep{
			{
				Config: testAccTFEOAuthClientDataSourceConfig_basic(rInt),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet("data.tfe_oauth_client.client", "id"),
					resource.TestCheckResourceAttr(
						"data.tfe_oauth_client.client", "organization_scoped", "true"),
					resource.TestCheckResourceAttr(
						"data.tfe_oauth_client.client", "project_ids.#", "1"),
				),
			},
		},
	},
	)
}

func TestAccTFEOAuthClientDataSource_findByID(t *testing.T) {
	rInt := rand.New(rand.NewSource(time.Now().UnixNano())).Int()
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccTFEOAuthClientDataSourcePreCheck(t) },
		ProtoV6ProviderFactories: testAccMuxedProviders,
		Steps: []resource.TestStep{
			{
				Config: testAccTFEOAuthClientDataSourceConfig_findByID(rInt),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrPair(
						"tfe_oauth_client.test", "api_url",
						"data.tfe_oauth_client.client", "api_url"),
					resource.TestCheckResourceAttrPair(
						"tfe_oauth_client.test", "http_url",
						"data.tfe_oauth_client.client", "http_url"),
					resource.TestCheckResourceAttrPair(
						"tfe_oauth_client.test", "service_provider",
						"data.tfe_oauth_client.client", "service_provider"),
					resource.TestCheckResourceAttrPair(
						"tfe_oauth_client.test", "oauth_token_id",
						"data.tfe_oauth_client.client", "oauth_token_id"),
					resource.TestCheckResourceAttrPair(
						"tfe_oauth_client.test", "organization_scoped",
						"data.tfe_oauth_client.client", "organization_scoped"),
				),
			},
		},
	})
}

func TestAccTFEOAuthClientDataSource_findByName(t *testing.T) {
	rInt := rand.New(rand.NewSource(time.Now().UnixNano())).Int()
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccTFEOAuthClientDataSourcePreCheck(t) },
		ProtoV6ProviderFactories: testAccMuxedProviders,
		Steps: []resource.TestStep{
			{
				Config: testAccTFEOAuthClientDataSourceConfig_findByName(rInt),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrPair(
						"tfe_oauth_client.test", "api_url",
						"data.tfe_oauth_client.client", "api_url"),
					resource.TestCheckResourceAttrPair(
						"tfe_oauth_client.test", "http_url",
						"data.tfe_oauth_client.client", "http_url"),
					resource.TestCheckResourceAttrPair(
						"tfe_oauth_client.test", "service_provider",
						"data.tfe_oauth_client.client", "service_provider"),
					resource.TestCheckResourceAttrPair(
						"tfe_oauth_client.test", "oauth_token_id",
						"data.tfe_oauth_client.client", "oauth_token_id"),
					resource.TestCheckResourceAttrPair(
						"tfe_oauth_client.test", "organization_scoped",
						"data.tfe_oauth_client.client", "organization_scoped"),
				),
			},
		},
	})
}

func TestAccTFEOAuthClientDataSource_findByServiceProvider(t *testing.T) {
	rInt := rand.New(rand.NewSource(time.Now().UnixNano())).Int()
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccTFEOAuthClientDataSourcePreCheck(t) },
		ProtoV6ProviderFactories: testAccMuxedProviders,
		Steps: []resource.TestStep{
			{
				Config: testAccTFEOAuthClientDataSourceConfig_findByServiceProvider(rInt),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrPair(
						"tfe_oauth_client.test", "api_url",
						"data.tfe_oauth_client.client", "api_url"),
					resource.TestCheckResourceAttrPair(
						"tfe_oauth_client.test", "http_url",
						"data.tfe_oauth_client.client", "http_url"),
					resource.TestCheckResourceAttrPair(
						"tfe_oauth_client.test", "service_provider",
						"data.tfe_oauth_client.client", "service_provider"),
					resource.TestCheckResourceAttrPair(
						"tfe_oauth_client.test", "oauth_token_id",
						"data.tfe_oauth_client.client", "oauth_token_id"),
				),
			},
		},
	})
}

func TestAccTFEOAuthClientDataSource_missingParameters(t *testing.T) {
	rInt := rand.New(rand.NewSource(time.Now().UnixNano())).Int()
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccTFEOAuthClientDataSourcePreCheck(t) },
		ProtoV6ProviderFactories: testAccMuxedProviders,
		Steps: []resource.TestStep{
			{
				Config:      testAccTFEOAuthClientDataSourceConfig_missingParameters(rInt),
				ExpectError: regexp.MustCompile(`At\s+least\s+one\s+of\s+these\s+attributes\s+must\s+be\s+configured`),
			},
		},
	})
}

func TestAccTFEOAuthClientDataSource_missingOrgWithName(t *testing.T) {
	rInt := rand.New(rand.NewSource(time.Now().UnixNano())).Int()
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccTFEOAuthClientDataSourcePreCheck(t) },
		ProtoV6ProviderFactories: testAccMuxedProviders,
		Steps: []resource.TestStep{
			{
				Config:      testAccTFEOAuthClientDataSourceConfig_missingOrgWithName(rInt),
				ExpectError: regexp.MustCompile(`Attribute\s+"organization"\s+must\s+be\s+specified\s+when\s+"name"\s+is\s+specified`),
			},
		},
	})
}

func TestAccTFEOAuthClientDataSource_missingOrgWithServiceProvider(t *testing.T) {
	rInt := rand.New(rand.NewSource(time.Now().UnixNano())).Int()
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccTFEOAuthClientDataSourcePreCheck(t) },
		ProtoV6ProviderFactories: testAccMuxedProviders,
		Steps: []resource.TestStep{
			{
				Config:      testAccTFEOAuthClientDataSourceConfig_missingOrgWithServiceProvider(rInt),
				ExpectError: regexp.MustCompile(`Attribute\s+"organization"\s+must\s+be\s+specified\s+when\s+"service_provider"\s+is\s+specified`),
			},
		},
	})
}

func TestAccTFEOAuthClientDataSource_sameName(t *testing.T) {
	rInt := rand.New(rand.NewSource(time.Now().UnixNano())).Int()
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccTFEOAuthClientDataSourcePreCheck(t) },
		ProtoV6ProviderFactories: testAccMuxedProviders,
		Steps: []resource.TestStep{
			{
				Config:      testAccTFEOAuthClientDataSourceConfig_sameName(rInt),
				ExpectError: regexp.MustCompile("too many OAuthClients were found to match the given parameters"),
			},
		},
	})
}

func TestAccTFEOAuthClientDataSource_noName(t *testing.T) {
	rInt := rand.New(rand.NewSource(time.Now().UnixNano())).Int()
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccTFEOAuthClientDataSourcePreCheck(t) },
		ProtoV6ProviderFactories: testAccMuxedProviders,
		Steps: []resource.TestStep{
			{
				Config:      testAccTFEOAuthClientDataSourceConfig_noName(rInt),
				ExpectError: regexp.MustCompile("no OAuthClients found matching the given parameters"),
			},
		},
	})
}

func TestAccTFEOAuthClientDataSource_sameServiceProvider(t *testing.T) {
	rInt := rand.New(rand.NewSource(time.Now().UnixNano())).Int()
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccTFEOAuthClientDataSourcePreCheck(t) },
		ProtoV6ProviderFactories: testAccMuxedProviders,
		Steps: []resource.TestStep{
			{
				Config:      testAccTFEOAuthClientDataSourceConfig_sameServiceProvider(rInt),
				ExpectError: regexp.MustCompile("too many OAuthClients were found to match the given parameters"),
			},
		},
	})
}

// Both name and service_provider set: both must match.
func TestAccTFEOAuthClientDataSource_findByNameAndServiceProvider(t *testing.T) {
	rInt := rand.New(rand.NewSource(time.Now().UnixNano())).Int()
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccTFEOAuthClientDataSourcePreCheck(t) },
		ProtoV6ProviderFactories: testAccMuxedProviders,
		Steps: []resource.TestStep{
			{
				Config: testAccTFEOAuthClientDataSourceConfig_findByNameAndServiceProvider(rInt, "github"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrPair("data.tfe_oauth_client.client", "id", "tfe_oauth_client.test", "id"),
					resource.TestCheckResourceAttrPair("data.tfe_oauth_client.client", "oauth_client_id", "tfe_oauth_client.test", "id"),
					resource.TestCheckResourceAttr("data.tfe_oauth_client.client", "name", fmt.Sprintf("tst-github-%d", rInt)),
					resource.TestCheckResourceAttr("data.tfe_oauth_client.client", "service_provider", "github"),
				),
			},
		},
	})
}

// Both set but only one matches: no client is found.
func TestAccTFEOAuthClientDataSource_nameAndServiceProviderMismatch(t *testing.T) {
	rInt := rand.New(rand.NewSource(time.Now().UnixNano())).Int()
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccTFEOAuthClientDataSourcePreCheck(t) },
		ProtoV6ProviderFactories: testAccMuxedProviders,
		Steps: []resource.TestStep{
			{
				Config:      testAccTFEOAuthClientDataSourceConfig_findByNameAndServiceProvider(rInt, "gitlab_hosted"),
				ExpectError: regexp.MustCompile("no OAuthClients found matching the given parameters"),
			},
		},
	})
}

// Computed attributes that are empty for a plain GitHub client with no
// projects: ado_org_name is "" and project_ids is an empty set, not null.
func TestAccTFEOAuthClientDataSource_emptyComputedValues(t *testing.T) {
	rInt := rand.New(rand.NewSource(time.Now().UnixNano())).Int()
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccTFEOAuthClientDataSourcePreCheck(t) },
		ProtoV6ProviderFactories: testAccMuxedProviders,
		Steps: []resource.TestStep{
			{
				Config: testAccTFEOAuthClientDataSourceConfig_findByID(rInt),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrPair("data.tfe_oauth_client.client", "oauth_client_id", "tfe_oauth_client.test", "id"),
					resource.TestCheckResourceAttr("data.tfe_oauth_client.client", "ado_org_name", ""),
					resource.TestCheckResourceAttr("data.tfe_oauth_client.client", "project_ids.#", "0"),
					resource.TestCheckResourceAttrSet("data.tfe_oauth_client.client", "created_at"),
					resource.TestCheckResourceAttrSet("data.tfe_oauth_client.client", "callback_url"),
					resource.TestCheckResourceAttrSet("data.tfe_oauth_client.client", "service_provider_display_name"),
				),
			},
		},
	})
}

// When looked up by ID, name is overwritten with the API's value even if the
// configuration set a different one.
func TestAccTFEOAuthClientDataSource_findByIDWithDifferentName(t *testing.T) {
	rInt := rand.New(rand.NewSource(time.Now().UnixNano())).Int()
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccTFEOAuthClientDataSourcePreCheck(t) },
		ProtoV6ProviderFactories: testAccMuxedProviders,
		Steps: []resource.TestStep{
			{
				Config: testAccTFEOAuthClientDataSourceConfig_findByIDWithDifferentName(rInt),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrPair("data.tfe_oauth_client.client", "id", "tfe_oauth_client.test", "id"),
					resource.TestCheckResourceAttr("data.tfe_oauth_client.client", "name", fmt.Sprintf("tst-github-%d", rInt)),
				),
			},
		},
	})
}

// An empty organization is treated as unset, so the provider default is used.
func TestAccTFEOAuthClientDataSource_emptyOrganization(t *testing.T) {
	defaultOrgName, rInt := setupDefaultOrganization(t)
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccTFEOAuthClientDataSourcePreCheck(t) },
		ProtoV6ProviderFactories: muxedProvidersWithDefaultOrganization(defaultOrgName),
		Steps: []resource.TestStep{
			{
				Config: testAccTFEOAuthClientDataSourceConfig_emptyOrganization(defaultOrgName, rInt),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrPair("data.tfe_oauth_client.client", "id", "tfe_oauth_client.test", "id"),
					resource.TestCheckResourceAttr("data.tfe_oauth_client.client", "organization", ""),
				),
			},
		},
	})
}

func TestAccTFEOAuthClientDataSource_invalidServiceProvider(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccMuxedProviders,
		Steps: []resource.TestStep{
			{
				Config: `
data "tfe_oauth_client" "client" {
  organization     = "tst-terraform-org"
  service_provider = "not_a_provider"
}`,
				ExpectError: regexp.MustCompile(`value\s+must\s+be\s+one\s+of`),
			},
		},
	})
}

// Migration tests. Data sources have no prior state, so each config passes the
// data source's value through terraform_data, which the helper compares.
// Each test is a distinct way of looking up the client, which changes which
// Optional attributes Read has to fill in.
func TestAccTFEOAuthClientDataSource_frameworkMigration_findByID(t *testing.T) {
	rInt := rand.New(rand.NewSource(time.Now().UnixNano())).Int()
	resource.Test(t, resource.TestCase{
		PreCheck: func() { testAccTFEOAuthClientDataSourcePreCheck(t) },
		Steps: testAccFrameworkMigrationSteps(t, "terraform_data", "0.84.0",
			testAccTFEOAuthClientDataSourceConfig_findByID(rInt)+testAccTFEOAuthClientDataSourceMigrationPassthrough),
	})
}

func TestAccTFEOAuthClientDataSource_frameworkMigration_findByName(t *testing.T) {
	rInt := rand.New(rand.NewSource(time.Now().UnixNano())).Int()
	resource.Test(t, resource.TestCase{
		PreCheck: func() { testAccTFEOAuthClientDataSourcePreCheck(t) },
		Steps: testAccFrameworkMigrationSteps(t, "terraform_data", "0.84.0",
			testAccTFEOAuthClientDataSourceConfig_findByName(rInt)+testAccTFEOAuthClientDataSourceMigrationPassthrough),
	})
}

func TestAccTFEOAuthClientDataSource_frameworkMigration_findByServiceProvider(t *testing.T) {
	rInt := rand.New(rand.NewSource(time.Now().UnixNano())).Int()
	resource.Test(t, resource.TestCase{
		PreCheck: func() { testAccTFEOAuthClientDataSourcePreCheck(t) },
		Steps: testAccFrameworkMigrationSteps(t, "terraform_data", "0.84.0",
			testAccTFEOAuthClientDataSourceConfig_findByServiceProvider(rInt)+testAccTFEOAuthClientDataSourceMigrationPassthrough),
	})
}

func TestAccTFEOAuthClientDataSource_frameworkMigration_findByNameAndServiceProvider(t *testing.T) {
	rInt := rand.New(rand.NewSource(time.Now().UnixNano())).Int()
	resource.Test(t, resource.TestCase{
		PreCheck: func() { testAccTFEOAuthClientDataSourcePreCheck(t) },
		Steps: testAccFrameworkMigrationSteps(t, "terraform_data", "0.84.0",
			testAccTFEOAuthClientDataSourceConfig_findByNameAndServiceProvider(rInt, "github")+testAccTFEOAuthClientDataSourceMigrationPassthrough),
	})
}

// Organization-scoped client with a project attached: project_ids is a
// non-empty set.
func TestAccTFEOAuthClientDataSource_frameworkMigration_withProject(t *testing.T) {
	rInt := rand.New(rand.NewSource(time.Now().UnixNano())).Int()
	resource.Test(t, resource.TestCase{
		PreCheck: func() { testAccTFEOAuthClientDataSourcePreCheck(t) },
		Steps: testAccFrameworkMigrationSteps(t, "terraform_data", "0.84.0",
			testAccTFEOAuthClientDataSourceConfig_basic(rInt)+testAccTFEOAuthClientDataSourceMigrationPassthrough),
	})
}

// organization = "" with the default set in a provider block (the helper has
// no default-organization option), which must stay "" in state.
func TestAccTFEOAuthClientDataSource_frameworkMigration_emptyOrganization(t *testing.T) {
	defaultOrgName, rInt := setupDefaultOrganization(t)
	resource.Test(t, resource.TestCase{
		PreCheck: func() { testAccTFEOAuthClientDataSourcePreCheck(t) },
		Steps: testAccFrameworkMigrationSteps(t, "terraform_data", "0.84.0",
			fmt.Sprintf(`
provider "tfe" {
  organization = "%s"
}
`, defaultOrgName)+testAccTFEOAuthClientDataSourceConfig_emptyOrganization(defaultOrgName, rInt)+testAccTFEOAuthClientDataSourceMigrationPassthrough),
	})
}

const testAccTFEOAuthClientDataSourceMigrationPassthrough = `
resource "terraform_data" "oauth_client" {
  input = data.tfe_oauth_client.client
}
`

func testAccTFEOAuthClientDataSourceConfig_findByNameAndServiceProvider(rInt int, serviceProvider string) string {
	return fmt.Sprintf(`
resource "tfe_organization" "foobar" {
	name  = "tst-terraform-%d"
	email = "admin@company.com"
}
resource "tfe_oauth_client" "test" {
	organization     = tfe_organization.foobar.name
	api_url          = "https://api.github.com"
	http_url         = "https://github.com"
	name             = "tst-github-%d"
	oauth_token      = "%s"
	service_provider = "github"
}
data "tfe_oauth_client" "client" {
	organization     = tfe_organization.foobar.name
	name             = tfe_oauth_client.test.name
	service_provider = "%s"
}
`, rInt, rInt, envGithubToken, serviceProvider)
}

func testAccTFEOAuthClientDataSourceConfig_findByIDWithDifferentName(rInt int) string {
	return fmt.Sprintf(`
resource "tfe_organization" "foobar" {
	name  = "tst-terraform-%d"
	email = "admin@company.com"
}
resource "tfe_oauth_client" "test" {
	organization     = tfe_organization.foobar.name
	api_url          = "https://api.github.com"
	http_url         = "https://github.com"
	name             = "tst-github-%d"
	oauth_token      = "%s"
	service_provider = "github"
}
data "tfe_oauth_client" "client" {
	oauth_client_id = tfe_oauth_client.test.id
	organization    = tfe_organization.foobar.name
	name            = "tst-different-name-%d"
}
`, rInt, rInt, envGithubToken, rInt)
}

func testAccTFEOAuthClientDataSourceConfig_emptyOrganization(orgName string, rInt int) string {
	return fmt.Sprintf(`
resource "tfe_oauth_client" "test" {
	organization     = "%s"
	api_url          = "https://api.github.com"
	http_url         = "https://github.com"
	name             = "tst-github-%d"
	oauth_token      = "%s"
	service_provider = "github"
}
data "tfe_oauth_client" "client" {
	organization = ""
	name         = tfe_oauth_client.test.name
}
`, orgName, rInt, envGithubToken)
}

func testAccTFEOAuthClientDataSourceConfig_basic(rInt int) string {
	return fmt.Sprintf(`
resource "tfe_organization" "foobar" {
	name  = "tst-terraform-%d"
	email = "admin@company.com"
}

resource "tfe_project" "foobar" {
  	name         = "project-foo-%d"
  	organization = tfe_organization.foobar.name
}

resource "tfe_oauth_client" "test" {
	organization     = tfe_organization.foobar.name
	api_url          = "https://api.github.com"
	http_url         = "https://github.com"
	oauth_token      = "%s"
	service_provider = "github"
	organization_scoped = true
}

resource "tfe_project_oauth_client" "foobar" {
	oauth_client_id = tfe_oauth_client.test.id
	project_id = tfe_project.foobar.id
}

data "tfe_oauth_client" "client" {
	name  = tfe_oauth_client.test.name
	organization = tfe_organization.foobar.name
	oauth_client_id = tfe_oauth_client.test.id
	depends_on=[tfe_project_oauth_client.foobar]
}
`, rInt, rInt, envGithubToken)
}

func testAccTFEOAuthClientDataSourceConfig_findByID(rInt int) string {
	return fmt.Sprintf(`
resource "tfe_organization" "foobar" {
	name  = "tst-terraform-%d"
	email = "admin@company.com"
}
resource "tfe_oauth_client" "test" {
	organization     = tfe_organization.foobar.name
	api_url          = "https://api.github.com"
	http_url         = "https://github.com"
	oauth_token      = "%s"
	service_provider = "github"
	organization_scoped = true
}
data "tfe_oauth_client" "client" {
	oauth_client_id = tfe_oauth_client.test.id
}
`, rInt, envGithubToken)
}

func testAccTFEOAuthClientDataSourceConfig_findByName(rInt int) string {
	return fmt.Sprintf(`
resource "tfe_organization" "foobar" {
	name  = "tst-terraform-%d"
	email = "admin@company.com"
}
resource "tfe_oauth_client" "test" {
	organization     = tfe_organization.foobar.name
	api_url          = "https://api.github.com"
	http_url         = "https://github.com"
	name             = "tst-github-%d"
	oauth_token      = "%s"
	service_provider = "github"
	organization_scoped = true
}
data "tfe_oauth_client" "client" {
    organization = "tst-terraform-%d"
	name         = "tst-github-%d"
	depends_on = [tfe_oauth_client.test]
}
`, rInt, rInt, envGithubToken, rInt, rInt)
}

func testAccTFEOAuthClientDataSourceConfig_findByServiceProvider(rInt int) string {
	return fmt.Sprintf(`
resource "tfe_organization" "foobar" {
	name  = "tst-terraform-%d"
	email = "admin@company.com"
}
resource "tfe_oauth_client" "test" {
	organization     = tfe_organization.foobar.name
	api_url          = "https://api.github.com"
	http_url         = "https://github.com"
	oauth_token      = "%s"
	service_provider = "github"
}
data "tfe_oauth_client" "client" {
    organization = "tst-terraform-%d"
	service_provider = "github"
	depends_on = [tfe_oauth_client.test]
}
`, rInt, envGithubToken, rInt)
}

func testAccTFEOAuthClientDataSourceConfig_missingParameters(rInt int) string {
	return fmt.Sprintf(`
resource "tfe_organization" "foobar" {
	name  = "tst-terraform-%d"
	email = "admin@company.com"
}
resource "tfe_oauth_client" "test" {
	organization     = tfe_organization.foobar.name
	api_url          = "https://api.github.com"
	http_url         = "https://github.com"
	oauth_token      = "%s"
	service_provider = "github"
}
data "tfe_oauth_client" "client" {
    organization = "tst-terraform-%d"
	depends_on = [tfe_oauth_client.test]
}
`, rInt, envGithubToken, rInt)
}

func testAccTFEOAuthClientDataSourceConfig_missingOrgWithName(rInt int) string {
	return fmt.Sprintf(`
resource "tfe_organization" "foobar" {
	name  = "tst-terraform-%d"
	email = "admin@company.com"
}
resource "tfe_oauth_client" "test" {
	organization     = tfe_organization.foobar.name
	api_url          = "https://api.github.com"
	http_url         = "https://github.com"
	oauth_token      = "%s"
	service_provider = "github"
}
data "tfe_oauth_client" "client" {
	name = "github"
	depends_on = [tfe_oauth_client.test]
}
`, rInt, envGithubToken)
}

func testAccTFEOAuthClientDataSourceConfig_missingOrgWithServiceProvider(rInt int) string {
	return fmt.Sprintf(`
resource "tfe_organization" "foobar" {
	name  = "tst-terraform-%d"
	email = "admin@company.com"
}
resource "tfe_oauth_client" "test" {
	organization     = tfe_organization.foobar.name
	api_url          = "https://api.github.com"
	http_url         = "https://github.com"
	oauth_token      = "%s"
	service_provider = "github"
}
data "tfe_oauth_client" "client" {
	service_provider = "github"
	depends_on = [tfe_oauth_client.test]
}
`, rInt, envGithubToken)
}

func testAccTFEOAuthClientDataSourceConfig_sameName(rInt int) string {
	return fmt.Sprintf(`
resource "tfe_organization" "foobar" {
	name  = "tst-terraform-%d"
	email = "admin@company.com"
}
resource "tfe_oauth_client" "test1" {
	organization     = tfe_organization.foobar.name
	api_url          = "https://api.github.com"
	http_url         = "https://github.com"
	name             = "tst-github"
	oauth_token      = "%s"
	service_provider = "github"
}
resource "tfe_oauth_client" "test2" {
	organization     = tfe_organization.foobar.name
	api_url          = "https://api.github.com"
	http_url         = "https://github.com"
	name             = "tst-github"
	oauth_token      = "%s"
	service_provider = "github"
}
data "tfe_oauth_client" "client" {
	organization = tfe_organization.foobar.name
	name         = tfe_oauth_client.test1.name
	depends_on = [tfe_oauth_client.test1, tfe_oauth_client.test2]
}
`, rInt, envGithubToken, envGithubToken)
}

func testAccTFEOAuthClientDataSourceConfig_noName(rInt int) string {
	return fmt.Sprintf(`
resource "tfe_organization" "foobar" {
	name  = "tst-terraform-%d"
	email = "admin@company.com"
}
resource "tfe_oauth_client" "test" {
	organization     = tfe_organization.foobar.name
	api_url          = "https://api.github.com"
	http_url         = "https://github.com"
	oauth_token      = "%s"
	service_provider = "github"
}
data "tfe_oauth_client" "client" {
	organization = tfe_organization.foobar.name
	name         = "tst-github"
	depends_on = [tfe_oauth_client.test]
}
`, rInt, envGithubToken)
}

func testAccTFEOAuthClientDataSourceConfig_sameServiceProvider(rInt int) string {
	return fmt.Sprintf(`
resource "tfe_organization" "foobar" {
	name  = "tst-terraform-%d"
	email = "admin@company.com"
}
resource "tfe_oauth_client" "test1" {
	organization     = tfe_organization.foobar.name
	api_url          = "https://api.github.com"
	http_url         = "https://github.com"
	oauth_token      = "%s"
	service_provider = "github"
}
resource "tfe_oauth_client" "test2" {
	organization     = tfe_organization.foobar.name
	api_url          = "https://api.github.com"
	http_url         = "https://github.com"
	oauth_token      = "%s"
	service_provider = "github"
}
data "tfe_oauth_client" "client" {
    organization     = tfe_organization.foobar.name
	service_provider = "github"
	depends_on = [tfe_oauth_client.test1, tfe_oauth_client.test2]
}
`, rInt, envGithubToken, envGithubToken)
}

// testReadOAuthClientDataSourceADOOrgName runs the data source's Read against
// a configured client (for example one backed by a test server) with the given
// string configuration values, and returns the resulting ado_org_name.
func testReadOAuthClientDataSourceADOOrgName(t *testing.T, config ConfiguredClient, values map[string]interface{}) string {
	t.Helper()
	ctx := context.Background()

	ds := &dataSourceTFEOAuthClient{config: config}
	var schemaResp datasource.SchemaResponse
	ds.Schema(ctx, datasource.SchemaRequest{}, &schemaResp)

	objType, ok := schemaResp.Schema.Type().TerraformType(ctx).(tftypes.Object)
	if !ok {
		t.Fatal("expected the schema to be an object type")
	}
	configValues := make(map[string]tftypes.Value, len(objType.AttributeTypes))
	for name, attrType := range objType.AttributeTypes {
		if v, ok := values[name]; ok {
			configValues[name] = tftypes.NewValue(attrType, v)
		} else {
			configValues[name] = tftypes.NewValue(attrType, nil)
		}
	}

	req := datasource.ReadRequest{
		Config: tfsdk.Config{Schema: schemaResp.Schema, Raw: tftypes.NewValue(objType, configValues)},
	}
	resp := datasource.ReadResponse{
		State: tfsdk.State{Schema: schemaResp.Schema, Raw: tftypes.NewValue(objType, nil)},
	}
	ds.Read(ctx, req, &resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected error reading data source: %v", resp.Diagnostics)
	}

	var adoOrgName string
	if diags := resp.State.GetAttribute(ctx, path.Root("ado_org_name"), &adoOrgName); diags.HasError() {
		t.Fatalf("unexpected error reading ado_org_name: %v", diags)
	}
	return adoOrgName
}

func TestOAuthClientDataSourceOrganization(t *testing.T) {
	cases := map[string]struct {
		configured types.String
		provider   string
		want       string
		wantErr    bool
	}{
		"configured wins":              {types.StringValue("cfg"), "prov", "cfg", false},
		"null uses provider":           {types.StringNull(), "prov", "prov", false},
		"empty string uses provider":   {types.StringValue(""), "prov", "prov", false},
		"null and no provider":         {types.StringNull(), "", "", true},
		"empty string and no provider": {types.StringValue(""), "", "", true},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			got, err := oauthClientDataSourceOrganization(tc.configured, tc.provider)
			if (err != nil) != tc.wantErr {
				t.Fatalf("expected error=%v, got %v", tc.wantErr, err)
			}
			if got != tc.want {
				t.Fatalf("expected %q, got %q", tc.want, got)
			}
		})
	}
}

func TestModelFromTFEOAuthClient(t *testing.T) {
	ctx := context.Background()
	created := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	scoped := true

	t.Run("all fields", func(t *testing.T) {
		name := "my-client"
		got, diags := modelFromTFEOAuthClient(ctx, &tfe.OAuthClient{
			ID:                  "oc-123",
			APIURL:              "https://api.github.com",
			CallbackURL:         "https://callback",
			CreatedAt:           created,
			HTTPURL:             "https://github.com",
			Name:                &name,
			ServiceProvider:     tfe.ServiceProviderGithub,
			ServiceProviderName: "GitHub",
			OrganizationScoped:  &scoped,
			OAuthTokens:         []*tfe.OAuthToken{{ID: "ot-1"}},
			Projects:            []*tfe.Project{{ID: "prj-1"}, {ID: "prj-2"}},
		}, "my-company", modelTFEOAuthClientDataSource{Organization: types.StringValue("my-org")})
		if diags.HasError() {
			t.Fatalf("unexpected diagnostics: %v", diags)
		}
		if got.ID.ValueString() != "oc-123" || got.OAuthClientID.ValueString() != "oc-123" {
			t.Errorf("unexpected ids: %+v", got)
		}
		if got.Name.ValueString() != "my-client" || got.ServiceProvider.ValueString() != "github" || got.ServiceProviderDisplayName.ValueString() != "GitHub" {
			t.Errorf("unexpected lookup fields: %+v", got)
		}
		if got.CreatedAt.ValueString() != "2026-01-02T03:04:05Z" {
			t.Errorf("unexpected created_at: %s", got.CreatedAt)
		}
		if got.ADOOrgName.ValueString() != "my-company" || got.OAuthTokenID.ValueString() != "ot-1" || !got.OrganizationScoped.ValueBool() {
			t.Errorf("unexpected computed fields: %+v", got)
		}
		if got.Organization.ValueString() != "my-org" {
			t.Errorf("organization must be kept from config, got %s", got.Organization)
		}
		if n := len(got.ProjectIDs.Elements()); n != 2 {
			t.Errorf("expected 2 project ids, got %d", n)
		}
	})

	t.Run("empty values are zero values, not null", func(t *testing.T) {
		got, diags := modelFromTFEOAuthClient(ctx, &tfe.OAuthClient{ID: "oc-123", CreatedAt: created}, "", modelTFEOAuthClientDataSource{})
		if diags.HasError() {
			t.Fatalf("unexpected diagnostics: %v", diags)
		}
		if got.ADOOrgName.IsNull() || got.ADOOrgName.ValueString() != "" {
			t.Errorf("expected ado_org_name \"\", got %s", got.ADOOrgName)
		}
		if got.OAuthTokenID.IsNull() || got.OAuthTokenID.ValueString() != "" {
			t.Errorf("expected oauth_token_id \"\", got %s", got.OAuthTokenID)
		}
		if got.ProjectIDs.IsNull() || len(got.ProjectIDs.Elements()) != 0 {
			t.Errorf("expected an empty (non-null) project_ids, got %s", got.ProjectIDs)
		}
		if got.OrganizationScoped.IsNull() || got.OrganizationScoped.ValueBool() {
			t.Errorf("expected organization_scoped false, got %s", got.OrganizationScoped)
		}
	})

	t.Run("name is kept from config when the API has none", func(t *testing.T) {
		got, _ := modelFromTFEOAuthClient(ctx, &tfe.OAuthClient{ID: "oc-123", CreatedAt: created}, "", modelTFEOAuthClientDataSource{Name: types.StringValue("configured")})
		if got.Name.ValueString() != "configured" {
			t.Errorf("expected configured name, got %s", got.Name)
		}
		got, _ = modelFromTFEOAuthClient(ctx, &tfe.OAuthClient{ID: "oc-123", CreatedAt: created}, "", modelTFEOAuthClientDataSource{})
		if !got.Name.IsNull() {
			t.Errorf("expected null name, got %s", got.Name)
		}
	})

	t.Run("more than one token errors", func(t *testing.T) {
		_, diags := modelFromTFEOAuthClient(ctx, &tfe.OAuthClient{
			ID:          "oc-123",
			CreatedAt:   created,
			OAuthTokens: []*tfe.OAuthToken{{ID: "ot-1"}, {ID: "ot-2"}},
		}, "", modelTFEOAuthClientDataSource{})
		if !diags.HasError() {
			t.Fatal("expected an error for multiple OAuth tokens")
		}
	})
}
