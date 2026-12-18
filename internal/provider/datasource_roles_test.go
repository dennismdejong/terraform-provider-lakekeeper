//go:build acceptance

package provider

import (
	"cmp"
	"fmt"
	"slices"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/lakekeeper/terraform-provider-lakekeeper/internal/provider/api"
	"github.com/lakekeeper/terraform-provider-lakekeeper/internal/provider/testutil"
)

func TestAccDataLakekeeperRoles_basic(t *testing.T) {
	project := testutil.CreateProject(t)
	roles := []*api.Role{testutil.CreateRole(t, project.ID), testutil.CreateRole(t, project.ID)}
	slices.SortFunc(roles, func(a, b *api.Role) int {
		return cmp.Or(cmp.Compare(a.Name, b.Name), cmp.Compare(a.ID, b.ID))
	})

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(`
data "lakekeeper_roles" "test" {
  project_id = %q
}
`, project.ID),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("data.lakekeeper_roles.test", "project_id", project.ID),
					resource.TestCheckResourceAttr("data.lakekeeper_roles.test", "roles.#", "2"),
					resource.TestCheckResourceAttr("data.lakekeeper_roles.test", "roles.0.id", project.ID+"/"+roles[0].ID),
					resource.TestCheckResourceAttr("data.lakekeeper_roles.test", "roles.0.role_id", roles[0].ID),
					resource.TestCheckResourceAttr("data.lakekeeper_roles.test", "roles.0.name", roles[0].Name),
					resource.TestCheckResourceAttr("data.lakekeeper_roles.test", "roles.0.description", *roles[0].Description),
					resource.TestCheckResourceAttr("data.lakekeeper_roles.test", "roles.0.created_at", roles[0].CreatedAt),
					resource.TestCheckResourceAttr("data.lakekeeper_roles.test", "roles.1.id", project.ID+"/"+roles[1].ID),
					resource.TestCheckResourceAttr("data.lakekeeper_roles.test", "roles.1.role_id", roles[1].ID),
					resource.TestCheckResourceAttr("data.lakekeeper_roles.test", "roles.1.name", roles[1].Name),
					resource.TestCheckResourceAttr("data.lakekeeper_roles.test", "roles.1.description", *roles[1].Description),
					resource.TestCheckResourceAttr("data.lakekeeper_roles.test", "roles.1.created_at", roles[1].CreatedAt),
				),
			},
		},
	})
}
