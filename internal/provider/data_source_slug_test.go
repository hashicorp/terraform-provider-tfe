// Copyright IBM Corp. 2018, 2025
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

const (
	testFixtureVersionFiles = "test-fixtures/policy-set-version"
)

func TestAccTFEVersionFiles_basic(t *testing.T) {
	expectedChecksum, err := hashPolicies(testFixtureVersionFiles)
	if err != nil {
		t.Fatalf("expected no error, but got %v", err)
	}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccMuxedProviders,
		Steps: []resource.TestStep{
			{
				Config: testAccTFEVersionFilesConfig_basic(testFixtureVersionFiles),
				Check: resource.ComposeAggregateTestCheckFunc(
					// check data attrs
					resource.TestCheckResourceAttr("data.tfe_slug.policy", "source_path", testFixtureVersionFiles),
					resource.TestCheckResourceAttr("data.tfe_slug.policy", "id", expectedChecksum),
				),
			},
		},
	})
}

func TestAccTFEVersionFiles_pathNotFound(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccMuxedProviders,
		Steps: []resource.TestStep{
			{
				Config:      testAccTFEVersionFilesConfig_basic("test-fixtures/does-not-exist"),
				ExpectError: regexp.MustCompile(`Error generating the checksum for the source path files`),
			},
		},
	})
}

func TestAccTFEVersionFiles_pathNotDirectory(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccMuxedProviders,
		Steps: []resource.TestStep{
			{
				Config:      testAccTFEVersionFilesConfig_basic(testFixtureVersionFiles + "/sentinel.hcl"),
				ExpectError: regexp.MustCompile(`the path is not a\s+directory`),
			},
		},
	})
}

func TestAccTFEVersionFiles_frameworkMigration(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck: func() { testAccPreCheck(t) },
		Steps:    testAccFrameworkMigrationSteps(t, "terraform_data", "0.84.0", testAccTFEVersionFilesConfig_migration(testFixtureVersionFiles)),
	})
}

func testAccTFEVersionFilesConfig_migration(sourcePath string) string {
	return fmt.Sprintf(`
data "tfe_slug" "policy" {
  source_path = "%s"
}

resource "terraform_data" "slug" {
  input = data.tfe_slug.policy
}
`, sourcePath)
}

func testAccTFEVersionFilesConfig_basic(sourcePath string) string {
	return fmt.Sprintf(`
data "tfe_slug" "policy" {
  source_path = "%s"
}
`, sourcePath)
}

func TestHashPolicies(t *testing.T) {
	t.Run("same directory hashes the same", func(t *testing.T) {
		first, err := hashPolicies(testFixtureVersionFiles)
		if err != nil {
			t.Fatalf("expected no error, got %v", err)
		}
		second, err := hashPolicies(testFixtureVersionFiles)
		if err != nil {
			t.Fatalf("expected no error, got %v", err)
		}
		if first != second {
			t.Fatalf("expected a stable checksum, got %q and %q", first, second)
		}
	})

	t.Run("changed contents change the checksum", func(t *testing.T) {
		dir := t.TempDir()
		file := filepath.Join(dir, "main.sentinel")
		if err := os.WriteFile(file, []byte("main = true"), 0o600); err != nil {
			t.Fatal(err)
		}
		before, err := hashPolicies(dir)
		if err != nil {
			t.Fatalf("expected no error, got %v", err)
		}
		if err := os.WriteFile(file, []byte("main = false"), 0o600); err != nil {
			t.Fatal(err)
		}
		after, err := hashPolicies(dir)
		if err != nil {
			t.Fatalf("expected no error, got %v", err)
		}
		if before == after {
			t.Fatal("expected the checksum to change when file contents change")
		}
	})

	t.Run("missing path errors", func(t *testing.T) {
		if _, err := hashPolicies(filepath.Join(t.TempDir(), "missing")); err == nil {
			t.Fatal("expected an error for a missing path")
		}
	})

	t.Run("file path errors", func(t *testing.T) {
		file := filepath.Join(t.TempDir(), "file.txt")
		if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		_, err := hashPolicies(file)
		if err == nil || err.Error() != "the path is not a directory" {
			t.Fatalf("expected a not-a-directory error, got %v", err)
		}
	})
}
