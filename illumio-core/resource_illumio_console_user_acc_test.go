// Copyright 2021 Illumio, Inc. All Rights Reserved.

package illumiocore

import (
	"fmt"
	"os"
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/acctest"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/resource"
)

// Acceptance tests for the Console resources need a tenant on illumio.ai and
// an API key with the Owner role there. They are skipped unless
// ILLUMIO_CONSOLE_HOST is set, since most PCE test environments have no
// Console at all.
func testAccPreCheckConsole(t *testing.T) {
	testAccPreCheck(t)
	if os.Getenv("ILLUMIO_CONSOLE_HOST") == "" {
		t.Skip("skipping: ILLUMIO_CONSOLE_HOST is not set")
	}
}

func TestAccIllumioConsoleUser_CRUD(t *testing.T) {
	suffix := acctest.RandStringFromCharSet(8, acctest.CharSetAlphaNum)
	email := fmt.Sprintf("tf-acc-%s@example.com", suffix)

	resource.Test(t, resource.TestCase{
		PreCheck:          func() { testAccPreCheckConsole(t) },
		ProviderFactories: TestAccProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: testAccConsoleUserConfig(email, "Terraform", "Acceptance", false, ""),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("illumio-core_console_user.test", "email", email),
					resource.TestCheckResourceAttr("illumio-core_console_user.test", "first_name", "Terraform"),
					resource.TestCheckResourceAttr("illumio-core_console_user.test", "locked", "false"),
					resource.TestCheckResourceAttrSet("illumio-core_console_user.test", "id"),
					resource.TestCheckResourceAttrSet("illumio-core_console_user.test", "display_name"),
				),
			},
			{
				// Rename, lock, and grant the first unscoped role the tenant has.
				Config: testAccConsoleUserConfig(email, "Terraform", "Renamed", true, `
  roles_and_scopes {
    role_id = local.unscoped_role
  }`),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("illumio-core_console_user.test", "last_name", "Renamed"),
					resource.TestCheckResourceAttr("illumio-core_console_user.test", "locked", "true"),
					resource.TestCheckResourceAttr("illumio-core_console_user.test", "roles_and_scopes.#", "1"),
				),
			},
			{
				ResourceName:      "illumio-core_console_user.test",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				// Dropping the block removes every role.
				Config: testAccConsoleUserConfig(email, "Terraform", "Renamed", false, ""),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("illumio-core_console_user.test", "roles_and_scopes.#", "0"),
					resource.TestCheckResourceAttr("illumio-core_console_user.test", "locked", "false"),
				),
			},
		},
	})
}

func testAccConsoleUserConfig(email, first, last string, locked bool, roles string) string {
	return fmt.Sprintf(`
data "illumio-core_console_roles" "all" {}

locals {
  unscoped_role = [for r in data.illumio-core_console_roles.all.items : r.id if r.scope != "required"][0]
}

resource "illumio-core_console_user" "test" {
  email      = %q
  first_name = %q
  last_name  = %q
  locked     = %t
%s
}

data "illumio-core_console_user" "by_email" {
  email = illumio-core_console_user.test.email
}
`, email, first, last, locked, roles)
}

func TestAccIllumioConsoleExternalGroup_CRUD(t *testing.T) {
	suffix := acctest.RandStringFromCharSet(8, acctest.CharSetAlphaNum)
	claim := "tf-acc-" + suffix

	resource.Test(t, resource.TestCase{
		PreCheck:          func() { testAccPreCheckConsole(t) },
		ProviderFactories: TestAccProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: testAccConsoleExternalGroupConfig(claim, "Terraform Acceptance", ""),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("illumio-core_console_external_group.test", "claim", claim),
					resource.TestCheckResourceAttr("illumio-core_console_external_group.test", "roles_and_scopes.#", "0"),
				),
			},
			{
				Config: testAccConsoleExternalGroupConfig(claim, "Terraform Acceptance Renamed", `
  roles_and_scopes {
    role_id = local.unscoped_role
  }`),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("illumio-core_console_external_group.test", "name", "Terraform Acceptance Renamed"),
					resource.TestCheckResourceAttr("illumio-core_console_external_group.test", "roles_and_scopes.#", "1"),
				),
			},
			{
				ResourceName:      "illumio-core_console_external_group.test",
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

func testAccConsoleExternalGroupConfig(claim, name, roles string) string {
	return fmt.Sprintf(`
data "illumio-core_console_roles" "all" {}

locals {
  unscoped_role = [for r in data.illumio-core_console_roles.all.items : r.id if r.scope != "required"][0]
}

resource "illumio-core_console_external_group" "test" {
  name  = %q
  claim = %q
%s
}
`, name, claim, roles)
}

func TestAccIllumioConsoleServiceAccount_CRUD(t *testing.T) {
	suffix := acctest.RandStringFromCharSet(8, acctest.CharSetAlphaNum)
	name := "tf-acc-" + suffix

	resource.Test(t, resource.TestCase{
		PreCheck:          func() { testAccPreCheckConsole(t) },
		ProviderFactories: TestAccProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: testAccConsoleServiceAccountConfig(name, "created by the acceptance tests"),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("illumio-core_console_service_account.test", "name", name),
					resource.TestCheckResourceAttrSet("illumio-core_console_service_account.test", "auth_username"),
					resource.TestCheckResourceAttrSet("illumio-core_console_service_account.test", "secret"),
				),
			},
			{
				Config: testAccConsoleServiceAccountConfig(name, "updated by the acceptance tests"),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("illumio-core_console_service_account.test", "description", "updated by the acceptance tests"),
					resource.TestCheckResourceAttrSet("illumio-core_console_service_account.test", "secret"),
				),
			},
			{
				ResourceName:            "illumio-core_console_service_account.test",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"secret", "expires_in_seconds"},
			},
		},
	})
}

func testAccConsoleServiceAccountConfig(name, description string) string {
	return fmt.Sprintf(`
data "illumio-core_console_roles" "all" {}

locals {
  unscoped_role = [for r in data.illumio-core_console_roles.all.items : r.id if r.scope != "required"][0]
}

resource "illumio-core_console_service_account" "test" {
  name        = %q
  description = %q

  roles_and_scopes {
    role_id = local.unscoped_role
  }
}
`, name, description)
}
