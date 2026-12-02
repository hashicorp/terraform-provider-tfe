// Copyright IBM Corp. 2018, 2025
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
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

func TestAccTFETeamProjectAccess(t *testing.T) {
	tmAccess := &tfe.TeamProjectAccess{}

	for _, access := range []tfe.TeamProjectAccessType{tfe.TeamProjectAccessAdmin, tfe.TeamProjectAccessMaintain, tfe.TeamProjectAccessWrite, tfe.TeamProjectAccessRead} {
		resource.Test(t, resource.TestCase{
			PreCheck:                 func() { testAccPreCheck(t) },
			ProtoV6ProviderFactories: testAccMuxedProviders,
			CheckDestroy:             testAccCheckTFETeamProjectAccessDestroy,
			Steps: []resource.TestStep{
				{
					Config: testAccTFETeamProjectAccess(rand.New(rand.NewSource(time.Now().UnixNano())).Int(), access),
					Check: resource.ComposeTestCheckFunc(
						testAccCheckTFETeamProjectAccessExists(
							"tfe_team_project_access.foobar", tmAccess),
						testAccCheckTFETeamProjectAccessAttributesAccessIs(tmAccess, access),
						resource.TestCheckResourceAttr("tfe_team_project_access.foobar", "access", string(access)),
					),
				},
			},
		})
	}
}

func TestAccTFETeamProjectCustomAccess(t *testing.T) {
	tmAccess := &tfe.TeamProjectAccess{}
	rInt := rand.New(rand.NewSource(time.Now().UnixNano())).Int()
	access := tfe.TeamProjectAccessCustom

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccMuxedProviders,
		CheckDestroy:             testAccCheckTFETeamProjectAccessDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccTFETeamProjectCustomAccess(rInt, access),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckTFETeamProjectAccessExists(
						"tfe_team_project_access.custom_foobar", tmAccess),
					testAccCheckTFETeamProjectAccessAttributesAccessIs(tmAccess, access),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "access", string(access)),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "project_access.0.settings", "delete"),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "project_access.0.teams", "manage"),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "workspace_access.0.state_versions", "write"),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "workspace_access.0.sentinel_mocks", "read"),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "workspace_access.0.runs", "read"),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "workspace_access.0.variables", "write"),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "workspace_access.0.create", "true"),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "workspace_access.0.locking", "true"),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "workspace_access.0.move", "true"),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "workspace_access.0.delete", "false"),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "workspace_access.0.run_tasks", "false"),
				),
			},
		},
	})
}

func TestAccTFETeamProjectCustomAccess_policyOverrides(t *testing.T) {
	tmAccess := &tfe.TeamProjectAccess{}
	rInt := rand.New(rand.NewSource(time.Now().UnixNano())).Int()
	access := tfe.TeamProjectAccessCustom

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccMuxedProviders,
		CheckDestroy:             testAccCheckTFETeamProjectAccessDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccTFETeamProjectCustomAccess_policyOverrides(rInt, access),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckTFETeamProjectAccessExists(
						"tfe_team_project_access.custom_foobar", tmAccess),
					testAccCheckTFETeamProjectAccessAttributesAccessIs(tmAccess, access),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "access", string(access)),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "project_access.0.settings", "delete"),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "project_access.0.teams", "manage"),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "workspace_access.0.state_versions", "write"),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "workspace_access.0.sentinel_mocks", "read"),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "workspace_access.0.runs", "read"),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "workspace_access.0.variables", "write"),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "workspace_access.0.create", "true"),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "workspace_access.0.locking", "true"),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "workspace_access.0.move", "true"),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "workspace_access.0.delete", "false"),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "workspace_access.0.run_tasks", "false"),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "workspace_access.0.policy_overrides", "true"),
				),
			},
		},
	})
}

func TestAccTFETeamProjectCustomAccess_discardAndCancelRuns(t *testing.T) {
	skipUnlessBeta(t)
	rInt := rand.New(rand.NewSource(time.Now().UnixNano())).Int()

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccMuxedProviders,
		CheckDestroy:             testAccCheckTFETeamProjectAccessDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccTFETeamProjectCustomAccess_discardAndCancelRuns(rInt, true),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "access", "custom"),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "workspace_access.0.runs", "read"),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "workspace_access.0.discard_and_cancel_runs", "true"),
				),
			},
			{
				Config: testAccTFETeamProjectCustomAccess_discardAndCancelRuns(rInt, false),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "access", "custom"),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "workspace_access.0.discard_and_cancel_runs", "false"),
				),
			},
		},
	})
}

func TestAccTFETeamProjectCustomAccess_with_project_variable_sets(t *testing.T) {
	tmAccess := &tfe.TeamProjectAccess{}
	rInt := rand.New(rand.NewSource(time.Now().UnixNano())).Int()
	access := tfe.TeamProjectAccessCustom

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccMuxedProviders,
		CheckDestroy:             testAccCheckTFETeamProjectAccessDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccTFETeamProjectCustomAccess_with_project_variable_sets(rInt, access),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckTFETeamProjectAccessExists(
						"tfe_team_project_access.custom_foobar", tmAccess),
					testAccCheckTFETeamProjectAccessAttributesAccessIs(tmAccess, access),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "access", string(access)),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "project_access.0.variable_sets", "read"),
				),
			},
		},
	})
}

func TestAccTFETeamProjectAccess_import(t *testing.T) {
	rInt := rand.New(rand.NewSource(time.Now().UnixNano())).Int()

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccMuxedProviders,
		CheckDestroy:             testAccCheckTFETeamProjectAccessDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccTFETeamProjectAccess(rInt, tfe.TeamProjectAccessAdmin),
			},
			{
				ResourceName:      "tfe_team_project_access.foobar",
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

func TestAccTFETeamProjectCustomAccess_import(t *testing.T) {
	rInt := rand.New(rand.NewSource(time.Now().UnixNano())).Int()
	tmAccess := &tfe.TeamProjectAccess{}
	access := tfe.TeamProjectAccessCustom

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccMuxedProviders,
		CheckDestroy:             testAccCheckTFETeamProjectAccessDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccTFETeamProjectCustomAccess(rInt, access),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckTFETeamProjectAccessExists(
						"tfe_team_project_access.custom_foobar", tmAccess),
					testAccCheckTFETeamProjectAccessAttributesAccessIs(tmAccess, access),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "access", string(access)),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "project_access.0.settings", "delete"),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "project_access.0.teams", "manage"),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "workspace_access.0.state_versions", "write"),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "workspace_access.0.sentinel_mocks", "read"),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "workspace_access.0.runs", "read"),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "workspace_access.0.variables", "write"),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "workspace_access.0.create", "true"),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "workspace_access.0.locking", "true"),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "workspace_access.0.move", "true"),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "workspace_access.0.delete", "false"),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "workspace_access.0.run_tasks", "false"),
				),
			},
			{
				ResourceName:      "tfe_team_project_access.custom_foobar",
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

func TestAccTFETeamProjectCustomAccess_import_with_project_variable_set(t *testing.T) {
	rInt := rand.New(rand.NewSource(time.Now().UnixNano())).Int()
	tmAccess := &tfe.TeamProjectAccess{}
	access := tfe.TeamProjectAccessCustom

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccMuxedProviders,
		CheckDestroy:             testAccCheckTFETeamProjectAccessDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccTFETeamProjectCustomAccess_with_project_variable_sets(rInt, access),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckTFETeamProjectAccessExists(
						"tfe_team_project_access.custom_foobar", tmAccess),
					testAccCheckTFETeamProjectAccessAttributesAccessIs(tmAccess, access),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "access", string(access)),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "project_access.0.variable_sets", "read"),
				),
			},
			{
				ResourceName:      "tfe_team_project_access.custom_foobar",
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

func TestAccTFETeamProjectCustomAccess_full_update(t *testing.T) {
	tmAccess := &tfe.TeamProjectAccess{}
	rInt := rand.New(rand.NewSource(time.Now().UnixNano())).Int()
	access := tfe.TeamProjectAccessCustom

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccMuxedProviders,
		Steps: []resource.TestStep{
			{
				Config: testAccTFETeamProjectCustomAccess(rInt, access),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckTFETeamProjectAccessExists(
						"tfe_team_project_access.custom_foobar", tmAccess),
					testAccCheckTFETeamProjectAccessAttributesAccessIs(tmAccess, access),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "access", string(access)),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "project_access.0.settings", "delete"),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "project_access.0.teams", "manage"),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "workspace_access.0.state_versions", "write"),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "workspace_access.0.sentinel_mocks", "read"),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "workspace_access.0.runs", "read"),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "workspace_access.0.variables", "write"),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "workspace_access.0.create", "true"),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "workspace_access.0.locking", "true"),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "workspace_access.0.move", "true"),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "workspace_access.0.delete", "false"),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "workspace_access.0.run_tasks", "false"),
				),
			},
			{
				Config: testAccTFETeamProjectCustomAccess_full_update(rInt, access),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckTFETeamProjectAccessExists(
						"tfe_team_project_access.custom_foobar", tmAccess),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "access", string(access)),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "project_access.0.settings", "read"),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "project_access.0.teams", "none"),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "workspace_access.0.state_versions", "read"),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "workspace_access.0.sentinel_mocks", "none"),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "workspace_access.0.runs", "apply"),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "workspace_access.0.variables", "read"),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "workspace_access.0.create", "false"),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "workspace_access.0.locking", "false"),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "workspace_access.0.move", "false"),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "workspace_access.0.delete", "true"),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "workspace_access.0.run_tasks", "true"),
				),
			},
		},
	})
}

func TestAccTFETeamProjectCustomAccess_full_update_with_project_variable_sets(t *testing.T) {
	tmAccess := &tfe.TeamProjectAccess{}
	rInt := rand.New(rand.NewSource(time.Now().UnixNano())).Int()
	access := tfe.TeamProjectAccessCustom

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccMuxedProviders,
		Steps: []resource.TestStep{
			{
				Config: testAccTFETeamProjectCustomAccess_with_project_variable_sets(rInt, access),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckTFETeamProjectAccessExists(
						"tfe_team_project_access.custom_foobar", tmAccess),
					testAccCheckTFETeamProjectAccessAttributesAccessIs(tmAccess, access),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "access", string(access)),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "project_access.0.settings", "delete"),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "project_access.0.teams", "manage"),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "project_access.0.variable_sets", "read"),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "workspace_access.0.state_versions", "write"),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "workspace_access.0.sentinel_mocks", "read"),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "workspace_access.0.runs", "read"),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "workspace_access.0.variables", "write"),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "workspace_access.0.create", "true"),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "workspace_access.0.locking", "true"),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "workspace_access.0.move", "true"),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "workspace_access.0.delete", "false"),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "workspace_access.0.run_tasks", "false"),
				),
			},
			{
				Config: testAccTFETeamProjectCustomAccess_full_update_with_project_variable_sets(rInt, access),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckTFETeamProjectAccessExists(
						"tfe_team_project_access.custom_foobar", tmAccess),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "access", string(access)),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "project_access.0.settings", "read"),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "project_access.0.teams", "none"),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "project_access.0.variable_sets", "write"),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "workspace_access.0.state_versions", "read"),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "workspace_access.0.sentinel_mocks", "none"),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "workspace_access.0.runs", "apply"),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "workspace_access.0.variables", "read"),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "workspace_access.0.create", "false"),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "workspace_access.0.locking", "false"),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "workspace_access.0.move", "false"),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "workspace_access.0.delete", "true"),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "workspace_access.0.run_tasks", "true"),
				),
			},
		},
	})
}

func TestAccTFETeamProjectCustomAccess_partial_update(t *testing.T) {
	tmAccess := &tfe.TeamProjectAccess{}
	rInt := rand.New(rand.NewSource(time.Now().UnixNano())).Int()
	access := tfe.TeamProjectAccessCustom

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccMuxedProviders,
		Steps: []resource.TestStep{
			{
				Config: testAccTFETeamProjectCustomAccess(rInt, access),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckTFETeamProjectAccessExists(
						"tfe_team_project_access.custom_foobar", tmAccess),
					testAccCheckTFETeamProjectAccessAttributesAccessIs(tmAccess, access),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "access", string(access)),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "project_access.0.settings", "delete"),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "project_access.0.teams", "manage"),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "workspace_access.0.state_versions", "write"),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "workspace_access.0.sentinel_mocks", "read"),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "workspace_access.0.variables", "write"),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "workspace_access.0.create", "true"),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "workspace_access.0.locking", "true"),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "workspace_access.0.move", "true"),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "workspace_access.0.delete", "false"),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "workspace_access.0.run_tasks", "false"),
				),
			},
			{
				Config: testAccTFETeamProjectCustomAccess_partial_update(rInt, access),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckTFETeamProjectAccessExists(
						"tfe_team_project_access.custom_foobar", tmAccess),
					testAccCheckTFETeamProjectAccessAttributesAccessIs(tmAccess, access),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "access", string(access)),
					// changed access levels
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "project_access.0.settings", "read"),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "workspace_access.0.delete", "true"),
					// unchanged access levels
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "project_access.0.teams", "manage"),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "workspace_access.0.state_versions", "write"),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "workspace_access.0.sentinel_mocks", "read"),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "workspace_access.0.variables", "write"),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "workspace_access.0.create", "true"),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "workspace_access.0.locking", "true"),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "workspace_access.0.move", "true"),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "workspace_access.0.delete", "true"),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "workspace_access.0.run_tasks", "false"),
				),
			},
		},
	})
}

func TestAccTFETeamProjectCustomAccess_partial_update_with_project_variable_sets(t *testing.T) {
	tmAccess := &tfe.TeamProjectAccess{}
	rInt := rand.New(rand.NewSource(time.Now().UnixNano())).Int()
	access := tfe.TeamProjectAccessCustom

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccMuxedProviders,
		Steps: []resource.TestStep{
			{
				Config: testAccTFETeamProjectCustomAccess_with_project_variable_sets(rInt, access),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckTFETeamProjectAccessExists(
						"tfe_team_project_access.custom_foobar", tmAccess),
					testAccCheckTFETeamProjectAccessAttributesAccessIs(tmAccess, access),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "access", string(access)),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "project_access.0.settings", "delete"),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "project_access.0.teams", "manage"),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "project_access.0.variable_sets", "read"),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "workspace_access.0.state_versions", "write"),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "workspace_access.0.sentinel_mocks", "read"),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "workspace_access.0.variables", "write"),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "workspace_access.0.create", "true"),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "workspace_access.0.locking", "true"),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "workspace_access.0.move", "true"),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "workspace_access.0.delete", "false"),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "workspace_access.0.run_tasks", "false"),
				),
			},
			{
				Config: testAccTFETeamProjectCustomAccess_partial_update(rInt, access),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckTFETeamProjectAccessExists(
						"tfe_team_project_access.custom_foobar", tmAccess),
					testAccCheckTFETeamProjectAccessAttributesAccessIs(tmAccess, access),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "access", string(access)),
					// changed access levels
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "project_access.0.settings", "read"),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "workspace_access.0.delete", "true"),
					// unchanged access levels
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "project_access.0.teams", "manage"),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "project_access.0.variable_sets", "read"),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "workspace_access.0.state_versions", "write"),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "workspace_access.0.sentinel_mocks", "read"),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "workspace_access.0.variables", "write"),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "workspace_access.0.create", "true"),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "workspace_access.0.locking", "true"),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "workspace_access.0.move", "true"),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "workspace_access.0.delete", "true"),
					resource.TestCheckResourceAttr("tfe_team_project_access.custom_foobar", "workspace_access.0.run_tasks", "false"),
				),
			},
		},
	})
}

func testAccCheckTFETeamProjectAccessExists(
	n string, tmAccess *tfe.TeamProjectAccess) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[n]
		if !ok {
			return fmt.Errorf("not found: %s", n)
		}

		if rs.Primary.ID == "" {
			return fmt.Errorf("no instance ID is set")
		}

		ta, err := testAccConfiguredClient.Client.TeamProjectAccess.Read(ctx, rs.Primary.ID)
		if err != nil {
			return fmt.Errorf("error reading team project access %s: %w", rs.Primary.ID, err)
		}

		if ta == nil {
			return fmt.Errorf("TeamAccess not found")
		}

		*tmAccess = *ta

		return nil
	}
}

func TestAccTFETeamProjectCustomAccess_invalid_custom_access(t *testing.T) {
	rInt := rand.New(rand.NewSource(time.Now().UnixNano())).Int()

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccMuxedProviders,
		CheckDestroy:             testAccCheckTFETeamProjectAccessDestroy,
		Steps: []resource.TestStep{
			{
				Config:      testAccTFETeamProjectCustomAccess_invalid_custom_config(rInt),
				ExpectError: regexp.MustCompile("you can only set workspace_access permissions with access level custom"),
			},
		},
	})
}

func testAccCheckTFETeamProjectAccessAttributesAccessIs(tmAccess *tfe.TeamProjectAccess, access tfe.TeamProjectAccessType) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		if tmAccess.Access != access {
			return fmt.Errorf("Bad access: %s", tmAccess.Access)
		}
		return nil
	}
}

func testAccCheckTFETeamProjectAccessDestroy(s *terraform.State) error {
	for _, rs := range s.RootModule().Resources {
		if rs.Type != "tfe_team_project_access" {
			continue
		}

		if rs.Primary.ID == "" {
			return fmt.Errorf("No instance ID is set")
		}

		_, err := testAccConfiguredClient.Client.TeamProjectAccess.Read(ctx, rs.Primary.ID)
		if err == nil {
			return fmt.Errorf("Team project access %s still exists", rs.Primary.ID)
		}
	}

	return nil
}

func testAccTFETeamProjectAccess(rInt int, access tfe.TeamProjectAccessType) string {
	return fmt.Sprintf(`
resource "tfe_organization" "foobar" {
  name  = "tst-terraform-%d"
  email = "admin@company.com"
}

resource "tfe_team" "foobar" {
  name         = "team-test"
  organization = tfe_organization.foobar.id
}

resource "tfe_project" "foobar" {
  name         = "projecttest"
  organization = tfe_organization.foobar.id
}

resource "tfe_team_project_access" "foobar" {
  access       = "%s"
  team_id      = tfe_team.foobar.id
  project_id   = tfe_project.foobar.id
}`, rInt, access)
}

func testAccTFETeamProjectCustomAccess(rInt int, access tfe.TeamProjectAccessType) string {
	return fmt.Sprintf(`
resource "tfe_organization" "foobar_2" {
  name  = "tst-terraform-%d"
  email = "admin@company.com"
}

resource "tfe_team" "foobar_2" {
  name         = "team-test"
  organization = tfe_organization.foobar_2.id
}

resource "tfe_project" "foobar_2" {
  name         = "projecttest"
  organization = tfe_organization.foobar_2.id
}

resource "tfe_team_project_access" "custom_foobar" {
  access       = "%s"
  team_id      = tfe_team.foobar_2.id
  project_id   = tfe_project.foobar_2.id
  project_access {
    settings = "delete"
    teams    = "manage"
  }
  workspace_access {
    state_versions = "write"
    sentinel_mocks = "read"
    runs           = "read"
    variables      = "write"
    create         = true
    locking        = true
    move           = true
    delete         = false
    run_tasks      = false
  }

}`, rInt, access)
}

func testAccTFETeamProjectCustomAccess_policyOverrides(rInt int, access tfe.TeamProjectAccessType) string {
	return fmt.Sprintf(`
resource "tfe_organization" "foobar_2" {
  name  = "tst-terraform-%d"
  email = "admin@company.com"
}

resource "tfe_team" "foobar_2" {
  name         = "team-test"
  organization = tfe_organization.foobar_2.id
}

resource "tfe_project" "foobar_2" {
  name         = "projecttest"
  organization = tfe_organization.foobar_2.id
}

resource "tfe_team_project_access" "custom_foobar" {
  access       = "%s"
  team_id      = tfe_team.foobar_2.id
  project_id   = tfe_project.foobar_2.id
  project_access {
    settings = "delete"
    teams    = "manage"
  }
  workspace_access {
    state_versions   = "write"
    sentinel_mocks   = "read"
    runs             = "read"
    variables        = "write"
    create           = true
    locking          = true
    move             = true
    delete           = false
    run_tasks        = false
    policy_overrides = true
  }
}`, rInt, access)
}

func testAccTFETeamProjectCustomAccess_discardAndCancelRuns(rInt int, discardAndCancelRuns bool) string {
	return fmt.Sprintf(`
resource "tfe_organization" "foobar_2" {
  name  = "tst-terraform-%d"
  email = "admin@company.com"
}

resource "tfe_team" "foobar_2" {
  name         = "team-test"
  organization = tfe_organization.foobar_2.id
}

resource "tfe_project" "foobar_2" {
  name         = "projecttest"
  organization = tfe_organization.foobar_2.id
}

resource "tfe_team_project_access" "custom_foobar" {
  access       = "custom"
  team_id      = tfe_team.foobar_2.id
  project_id   = tfe_project.foobar_2.id
  workspace_access {
    runs                    = "read"
    discard_and_cancel_runs = %t
  }
}`, rInt, discardAndCancelRuns)
}

func testAccTFETeamProjectCustomAccess_with_project_variable_sets(rInt int, access tfe.TeamProjectAccessType) string {
	return fmt.Sprintf(`
resource "tfe_organization" "foobar_2" {
  name  = "tst-terraform-%d"
  email = "admin@company.com"
}

resource "tfe_team" "foobar_2" {
  name         = "team-test"
  organization = tfe_organization.foobar_2.id
}

resource "tfe_project" "foobar_2" {
  name         = "projecttest"
  organization = tfe_organization.foobar_2.id
}

resource "tfe_team_project_access" "custom_foobar" {
  access       = "%s"
  team_id      = tfe_team.foobar_2.id
  project_id   = tfe_project.foobar_2.id
  project_access {
    settings      = "delete"
    teams         = "manage"
    variable_sets = "read"
  }
  workspace_access {
    state_versions = "write"
    sentinel_mocks = "read"
    runs           = "read"
    variables      = "write"
    create         = true
    locking        = true
    move           = true
    delete         = false
    run_tasks      = false
  }

}`, rInt, access)
}

func testAccTFETeamProjectCustomAccess_full_update(rInt int, access tfe.TeamProjectAccessType) string {
	return fmt.Sprintf(`
resource "tfe_organization" "foobar_2" {
  name  = "tst-terraform-%d"
  email = "admin@company.com"
}

resource "tfe_team" "foobar_2" {
  name         = "team-test"
  organization = tfe_organization.foobar_2.id
}

resource "tfe_project" "foobar_2" {
  name         = "projecttest"
  organization = tfe_organization.foobar_2.id
}

resource "tfe_team_project_access" "custom_foobar" {
  access       = "%s"
  team_id      = tfe_team.foobar_2.id
  project_id   = tfe_project.foobar_2.id
  project_access {
    settings = "read"
    teams    = "none"
  }
  workspace_access {
    state_versions = "read"
    sentinel_mocks = "none"
    runs           = "apply"
    variables      = "read"
    create         = false
    locking        = false
    move           = false
    delete         = true
    run_tasks      = true
  }
}`, rInt, access)
}

func testAccTFETeamProjectCustomAccess_full_update_with_project_variable_sets(rInt int, access tfe.TeamProjectAccessType) string {
	return fmt.Sprintf(`
resource "tfe_organization" "foobar_2" {
  name  = "tst-terraform-%d"
  email = "admin@company.com"
}

resource "tfe_team" "foobar_2" {
  name         = "team-test"
  organization = tfe_organization.foobar_2.id
}

resource "tfe_project" "foobar_2" {
  name         = "projecttest"
  organization = tfe_organization.foobar_2.id
}

resource "tfe_team_project_access" "custom_foobar" {
  access       = "%s"
  team_id      = tfe_team.foobar_2.id
  project_id   = tfe_project.foobar_2.id
  project_access {
    settings      = "read"
    teams         = "none"
    variable_sets = "write"
  }
  workspace_access {
    state_versions = "read"
    sentinel_mocks = "none"
    runs           = "apply"
    variables      = "read"
    create         = false
    locking        = false
    move           = false
    delete         = true
    run_tasks      = true
  }
}`, rInt, access)
}

func testAccTFETeamProjectCustomAccess_partial_update(rInt int, access tfe.TeamProjectAccessType) string {
	return fmt.Sprintf(`
resource "tfe_organization" "foobar_2" {
  name  = "tst-terraform-%d"
  email = "admin@company.com"
}

resource "tfe_team" "foobar_2" {
  name         = "team-test"
  organization = tfe_organization.foobar_2.id
}

resource "tfe_project" "foobar_2" {
  name         = "projecttest"
  organization = tfe_organization.foobar_2.id
}

resource "tfe_team_project_access" "custom_foobar" {
  access       = "%s"
  team_id      = tfe_team.foobar_2.id
  project_id   = tfe_project.foobar_2.id
  project_access {
    settings = "read"
  }
  workspace_access {
    delete = true
  }
}`, rInt, access)
}

func testAccTFETeamProjectCustomAccess_invalid_custom_config(rInt int) string {
	return fmt.Sprintf(`
resource "tfe_organization" "foobar_2" {
  name  = "tst-terraform-%d"
  email = "admin@company.com"
}

resource "tfe_team" "foobar_invalid" {
  name         = "team-test"
  organization = tfe_organization.foobar_2.id
}

resource "tfe_project" "foobar_invalid" {
  name         = "projecttest"
  organization = tfe_organization.foobar_2.id
}

resource "tfe_team_project_access" "custom_invalid" {
  access       = "read"
  team_id      = tfe_team.foobar_invalid.id
  project_id   = tfe_project.foobar_invalid.id

  workspace_access {
    delete = true
  }
}`, rInt)
}
