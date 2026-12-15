// Copyright IBM Corp. 2018, 2025
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"fmt"
	"math/rand"
	"regexp"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestAccTFESSHKeyDataSource_basic(t *testing.T) {
	rInt := rand.New(rand.NewSource(time.Now().UnixNano())).Int()
	orgName := fmt.Sprintf("tst-terraform-%d", rInt)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccMuxedProviders,
		Steps: []resource.TestStep{
			{
				Config: testAccTFESSHKeyDataSourceConfig(rInt),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(
						"data.tfe_ssh_key.foobar", "name", fmt.Sprintf("ssh-key-test-%d", rInt)),
					resource.TestCheckResourceAttr(
						"data.tfe_ssh_key.foobar", "organization", orgName),
					resource.TestCheckResourceAttrSet("data.tfe_ssh_key.foobar", "id"),
				),
			},
		},
	})
}

// The data source uses the organization from the provider config if omitted,
// and leaves `organization` null in state.
func TestAccTFESSHKeyDataSource_defaultOrganization(t *testing.T) {
	defaultOrgName, rInt := setupDefaultOrganization(t)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: muxedProvidersWithDefaultOrganization(defaultOrgName),
		Steps: []resource.TestStep{
			{
				Config: testAccTFESSHKeyDataSourceConfig_defaultOrganization(rInt),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(
						"data.tfe_ssh_key.foobar", "name", fmt.Sprintf("ssh-key-test-%d", rInt)),
					resource.TestCheckNoResourceAttr("data.tfe_ssh_key.foobar", "organization"),
					resource.TestCheckResourceAttrSet("data.tfe_ssh_key.foobar", "id"),
					resource.TestCheckResourceAttrPair("data.tfe_ssh_key.foobar", "id", "tfe_ssh_key.foobar", "id"),
				),
			},
		},
	})
}

// An empty organization is treated as unset, so the provider default is used.
func TestAccTFESSHKeyDataSource_emptyOrganization(t *testing.T) {
	defaultOrgName, rInt := setupDefaultOrganization(t)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: muxedProvidersWithDefaultOrganization(defaultOrgName),
		Steps: []resource.TestStep{
			{
				Config: testAccTFESSHKeyDataSourceConfig_emptyOrganization(rInt),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("data.tfe_ssh_key.foobar", "organization", ""),
					resource.TestCheckResourceAttrPair("data.tfe_ssh_key.foobar", "id", "tfe_ssh_key.foobar", "id"),
				),
			},
		},
	})
}

func TestAccTFESSHKeyDataSource_notFound(t *testing.T) {
	rInt := rand.New(rand.NewSource(time.Now().UnixNano())).Int()

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccMuxedProviders,
		Steps: []resource.TestStep{
			{
				Config:      testAccTFESSHKeyDataSourceConfig_notFound(rInt),
				ExpectError: regexp.MustCompile(`could not find SSH key tst-terraform-\d+/does-not-exist`),
			},
		},
	})
}

func TestAccTFESSHKeyDataSource_missingOrganization(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: muxedProvidersWithDefaultOrganization(""),
		Steps: []resource.TestStep{
			{
				Config: `
data "tfe_ssh_key" "foobar" {
  name = "ssh-key-test"
}`,
				ExpectError: regexp.MustCompile(`no organization was specified on the resource or provider`),
			},
		},
	})
}

func TestAccTFESSHKeyDataSource_frameworkMigration(t *testing.T) {
	rInt := rand.New(rand.NewSource(time.Now().UnixNano())).Int()

	resource.Test(t, resource.TestCase{
		PreCheck: func() { testAccPreCheck(t) },
		Steps:    testAccFrameworkMigrationSteps(t, "terraform_data", "0.84.0", testAccTFESSHKeyDataSourceConfig_migration(rInt)),
	})
}

// The organization comes from the provider block, so `organization` must stay
// null in the data source's state.
func TestAccTFESSHKeyDataSource_frameworkMigration_defaultOrganization(t *testing.T) {
	defaultOrgName, rInt := setupDefaultOrganization(t)

	resource.Test(t, resource.TestCase{
		PreCheck: func() { testAccPreCheck(t) },
		Steps:    testAccFrameworkMigrationSteps(t, "terraform_data", "0.84.0", testAccTFESSHKeyDataSourceConfig_migrationDefaultOrganization(defaultOrgName, rInt, "")),
	})
}

// An empty organization is treated as unset and must stay "" in state.
func TestAccTFESSHKeyDataSource_frameworkMigration_emptyOrganization(t *testing.T) {
	defaultOrgName, rInt := setupDefaultOrganization(t)

	resource.Test(t, resource.TestCase{
		PreCheck: func() { testAccPreCheck(t) },
		Steps:    testAccFrameworkMigrationSteps(t, "terraform_data", "0.84.0", testAccTFESSHKeyDataSourceConfig_migrationDefaultOrganization(defaultOrgName, rInt, `organization = ""`)),
	})
}

func testAccTFESSHKeyDataSourceConfig_migration(rInt int) string {
	return testAccTFESSHKeyDataSourceConfig(rInt) + `

resource "terraform_data" "ssh_key" {
  input = data.tfe_ssh_key.foobar
}`
}

func testAccTFESSHKeyDataSourceConfig_migrationDefaultOrganization(orgName string, rInt int, organizationArg string) string {
	return fmt.Sprintf(`
provider "tfe" {
  organization = "%s"
}

resource "tfe_ssh_key" "foobar" {
  name = "ssh-key-test-%d"
  key  = "SSH-KEY-CONTENT"
}

data "tfe_ssh_key" "foobar" {
  name = tfe_ssh_key.foobar.name
  %s
}

resource "terraform_data" "ssh_key" {
  input = data.tfe_ssh_key.foobar
}`, orgName, rInt, organizationArg)
}

func testAccTFESSHKeyDataSourceConfig(rInt int) string {
	return fmt.Sprintf(`
resource "tfe_organization" "foobar" {
  name  = "tst-terraform-%d"
  email = "admin@company.com"
}

resource "tfe_ssh_key" "foobar" {
  name         = "ssh-key-test-%d"
  organization = tfe_organization.foobar.id
  key          = "SSH-KEY-CONTENT"
}

data "tfe_ssh_key" "foobar" {
  name         = tfe_ssh_key.foobar.name
  organization = tfe_ssh_key.foobar.organization
}`, rInt, rInt)
}

func testAccTFESSHKeyDataSourceConfig_defaultOrganization(rInt int) string {
	return fmt.Sprintf(`
resource "tfe_ssh_key" "foobar" {
  name = "ssh-key-test-%d"
  key  = "SSH-KEY-CONTENT"
}

data "tfe_ssh_key" "foobar" {
  name = tfe_ssh_key.foobar.name
}`, rInt)
}

func testAccTFESSHKeyDataSourceConfig_emptyOrganization(rInt int) string {
	return fmt.Sprintf(`
resource "tfe_ssh_key" "foobar" {
  name = "ssh-key-test-%d"
  key  = "SSH-KEY-CONTENT"
}

data "tfe_ssh_key" "foobar" {
  name         = tfe_ssh_key.foobar.name
  organization = ""
}`, rInt)
}

func testAccTFESSHKeyDataSourceConfig_notFound(rInt int) string {
	return fmt.Sprintf(`
resource "tfe_organization" "foobar" {
  name  = "tst-terraform-%d"
  email = "admin@company.com"
}

data "tfe_ssh_key" "foobar" {
  name         = "does-not-exist"
  organization = tfe_organization.foobar.id
}`, rInt)
}

func TestSSHKeyDataSourceOrganization(t *testing.T) {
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
			got, err := sshKeyDataSourceOrganization(tc.configured, tc.provider)
			if (err != nil) != tc.wantErr {
				t.Fatalf("expected error=%v, got %v", tc.wantErr, err)
			}
			if got != tc.want {
				t.Fatalf("expected %q, got %q", tc.want, got)
			}
		})
	}
}
