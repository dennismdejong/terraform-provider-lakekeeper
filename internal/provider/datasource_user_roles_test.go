//go:build acceptance

package provider

import (
	"fmt"
	"testing"

	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/lakekeeper/terraform-provider-lakekeeper/internal/provider/testutil"
)

func TestAccDataLakekeeperUserRoles_basic(t *testing.T) {
	project := testutil.CreateProject(t)
	role := testutil.CreateRole(t, project.ID)
	user := testutil.CreateUser(t, fmt.Sprintf("oidc~%s", uuid.New().String()))

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(`
				resource "lakekeeper_role_user_assignment" "foo" {
					role_id     = "%s"
					user_id     = "%s"
					assignments = ["assignee"]
				}

				data "lakekeeper_user_roles" "foo" {
					project_id = "%s"
					user_id    = "%s"

					depends_on = [lakekeeper_role_user_assignment.foo]
				}`, role.ID, user.ID, project.ID, user.ID),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("data.lakekeeper_user_roles.foo", "roles.#", "1"),
					resource.TestCheckResourceAttr("data.lakekeeper_user_roles.foo", "roles.0.id", role.ID),
					resource.TestCheckResourceAttr("data.lakekeeper_user_roles.foo", "roles.0.name", role.Name),
					resource.TestCheckResourceAttrSet("data.lakekeeper_user_roles.foo", "roles.0.ident"),
				),
			},
		},
	})
}
