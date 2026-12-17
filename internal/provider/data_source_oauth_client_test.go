// Copyright IBM Corp. 2018, 2025
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"fmt"
	"math/rand"
	"regexp"
	"testing"
	"time"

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
				ExpectError: regexp.MustCompile("one of `name,oauth_client_id,service_provider` must"),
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
				ExpectError: regexp.MustCompile("all of `name,organization` must"),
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
				ExpectError: regexp.MustCompile("all of `organization,service_provider` must be"),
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
				ExpectError: regexp.MustCompile(`expected service_provider to be one of`),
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
