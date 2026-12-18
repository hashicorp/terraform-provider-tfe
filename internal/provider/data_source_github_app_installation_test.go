// Copyright IBM Corp. 2018, 2025
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"fmt"
	"regexp"
	"testing"

	"github.com/hashicorp/go-tfe"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func testAccTFEGHAInstallationDataSourcePreCheck(t *testing.T) {
	testAccPreCheck(t)
	if envGithubAppInstallationName == "" {
		t.Skip("Please set GITHUB_APP_INSTALLATION_NAME to run this test")
	}
}

func TestAccTFEGHAInstallationDataSource_findByName(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccTFEGHAInstallationDataSourcePreCheck(t) },
		ProtoV6ProviderFactories: testAccMuxedProviders,
		Steps: []resource.TestStep{
			{
				Config: testAccTFEGHAInstallationDataSourceConfig_findByName(envGithubAppInstallationName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("data.tfe_github_app_installation.gha_installation", "name", envGithubAppInstallationName),
					resource.TestCheckResourceAttrSet("data.tfe_github_app_installation.gha_installation", "installation_id"),
					resource.TestCheckResourceAttrSet("data.tfe_github_app_installation.gha_installation", "id"),
				),
			},
		},
	})
}

// installation_id is looked up through the name data source, so only
// GITHUB_APP_INSTALLATION_NAME is needed.
func TestAccTFEGHAInstallationDataSource_findByInstallationID(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccTFEGHAInstallationDataSourcePreCheck(t) },
		ProtoV6ProviderFactories: testAccMuxedProviders,
		Steps: []resource.TestStep{
			{
				Config: testAccTFEGHAInstallationDataSourceConfig_findByInstallationID(envGithubAppInstallationName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("data.tfe_github_app_installation.by_id", "name", envGithubAppInstallationName),
					resource.TestCheckResourceAttrPair("data.tfe_github_app_installation.by_id", "installation_id", "data.tfe_github_app_installation.by_name", "installation_id"),
					resource.TestCheckResourceAttrPair("data.tfe_github_app_installation.by_id", "id", "data.tfe_github_app_installation.by_name", "id"),
				),
			},
		},
	})
}

func TestAccTFEGHAInstallationDataSource_findByNameAndInstallationID(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccTFEGHAInstallationDataSourcePreCheck(t) },
		ProtoV6ProviderFactories: testAccMuxedProviders,
		Steps: []resource.TestStep{
			{
				Config: testAccTFEGHAInstallationDataSourceConfig_findByNameAndInstallationID(envGithubAppInstallationName, "0"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("data.tfe_github_app_installation.both", "name", envGithubAppInstallationName),
					resource.TestCheckResourceAttrPair("data.tfe_github_app_installation.both", "installation_id", "data.tfe_github_app_installation.by_name", "installation_id"),
					resource.TestCheckResourceAttrPair("data.tfe_github_app_installation.both", "id", "data.tfe_github_app_installation.by_name", "id"),
				),
			},
		},
	})
}

// When both are set, both must match.
func TestAccTFEGHAInstallationDataSource_nameAndInstallationIDMismatch(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccTFEGHAInstallationDataSourcePreCheck(t) },
		ProtoV6ProviderFactories: testAccMuxedProviders,
		Steps: []resource.TestStep{
			{
				Config:      testAccTFEGHAInstallationDataSourceConfig_findByNameAndInstallationID(envGithubAppInstallationName, "1"),
				ExpectError: regexp.MustCompile(`no Github App Installation found matching the given parameters`),
			},
		},
	})
}

func TestAccTFEGHAInstallationDataSource_notFound(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccTFEGHAInstallationDataSourcePreCheck(t) },
		ProtoV6ProviderFactories: testAccMuxedProviders,
		Steps: []resource.TestStep{
			{
				Config:      testAccTFEGHAInstallationDataSourceConfig_findByName("tfe-provider-test-no-such-installation"),
				ExpectError: regexp.MustCompile(`no Github App Installation found matching the given parameters`),
			},
		},
	})
}

// At least one of name or installation_id is required.
func TestAccTFEGHAInstallationDataSource_noArguments(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccMuxedProviders,
		Steps: []resource.TestStep{
			{
				Config: `
data "tfe_github_app_installation" "gha_installation" {
}`,
				ExpectError: regexp.MustCompile(`At least one of these attributes\s+must be configured`),
			},
		},
	})
}

// Name only: Read also fills in `installation_id`, which was not configured.
func TestAccTFEGHAInstallationDataSource_frameworkMigration_findByName(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck: func() { testAccTFEGHAInstallationDataSourcePreCheck(t) },
		Steps: testAccFrameworkMigrationSteps(t, "terraform_data", "0.84.0",
			testAccTFEGHAInstallationDataSourceConfig_findByName(envGithubAppInstallationName)+testAccTFEGHAInstallationDataSourceMigrationPassthrough("gha_installation")),
	})
}

// Installation ID only: Read also fills in `name`, which was not configured.
func TestAccTFEGHAInstallationDataSource_frameworkMigration_findByInstallationID(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck: func() { testAccTFEGHAInstallationDataSourcePreCheck(t) },
		Steps: testAccFrameworkMigrationSteps(t, "terraform_data", "0.84.0",
			testAccTFEGHAInstallationDataSourceConfig_findByInstallationID(envGithubAppInstallationName)+testAccTFEGHAInstallationDataSourceMigrationPassthrough("by_id")),
	})
}

// Both set: nothing is filled in by Read.
func TestAccTFEGHAInstallationDataSource_frameworkMigration_findByNameAndInstallationID(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck: func() { testAccTFEGHAInstallationDataSourcePreCheck(t) },
		Steps: testAccFrameworkMigrationSteps(t, "terraform_data", "0.84.0",
			testAccTFEGHAInstallationDataSourceConfig_findByNameAndInstallationID(envGithubAppInstallationName, "0")+testAccTFEGHAInstallationDataSourceMigrationPassthrough("both")),
	})
}

// testAccTFEGHAInstallationDataSourceMigrationPassthrough passes a data
// source's value through terraform_data, since data sources have no prior
// state for the migration helper to compare.
func testAccTFEGHAInstallationDataSourceMigrationPassthrough(dataSourceName string) string {
	return fmt.Sprintf(`
resource "terraform_data" "gha_installation" {
  input = data.tfe_github_app_installation.%s
}
`, dataSourceName)
}

func testAccTFEGHAInstallationDataSourceConfig_findByInstallationID(name string) string {
	return fmt.Sprintf(`
data "tfe_github_app_installation" "by_name" {
  name = "%s"
}

data "tfe_github_app_installation" "by_id" {
  installation_id = data.tfe_github_app_installation.by_name.installation_id
}
`, name)
}

// installationIDOffset is added to the installation ID found by name, so
// "0" gives the matching ID and "1" gives a mismatching one.
func testAccTFEGHAInstallationDataSourceConfig_findByNameAndInstallationID(name, installationIDOffset string) string {
	return fmt.Sprintf(`
data "tfe_github_app_installation" "by_name" {
  name = "%s"
}

data "tfe_github_app_installation" "both" {
  name            = "%s"
  installation_id = data.tfe_github_app_installation.by_name.installation_id + %s
}
`, name, name, installationIDOffset)
}

func testAccTFEGHAInstallationDataSourceConfig_findByName(name string) string {
	return fmt.Sprintf(`
data "tfe_github_app_installation" "gha_installation" {
	name = "%s"
}
`, name)
}

func TestModelFromTFEGHAInstallation(t *testing.T) {
	t.Run("all fields", func(t *testing.T) {
		got := modelFromTFEGHAInstallation(&tfe.GHAInstallation{
			ID:             tfe.String("ghain-abc"),
			InstallationID: tfe.Int(12345678),
			Name:           tfe.String("my-org"),
		})
		if got.ID.ValueString() != "ghain-abc" || got.InstallationID.ValueInt64() != 12345678 || got.Name.ValueString() != "my-org" {
			t.Fatalf("unexpected model: %+v", got)
		}
	})

	t.Run("nil fields do not panic", func(t *testing.T) {
		got := modelFromTFEGHAInstallation(&tfe.GHAInstallation{})
		if got.ID.ValueString() != "" || got.InstallationID.ValueInt64() != 0 || got.Name.ValueString() != "" {
			t.Fatalf("unexpected model: %+v", got)
		}
	})
}
