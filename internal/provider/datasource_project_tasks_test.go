//go:build acceptance

package provider

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/lakekeeper/terraform-provider-lakekeeper/internal/provider/testutil"
)

func TestAccDataLakekeeperProjectTasks_basic(t *testing.T) {
	project := testutil.CreateProject(t)

	const resourceName = "data.lakekeeper_project_tasks.this"

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(`
data "lakekeeper_project_tasks" "this" {
  project_id = %q
}
`, project.ID),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "project_id", project.ID),
					resource.TestCheckResourceAttrSet(resourceName, "tasks.#"),
				),
			},
		},
	})
}
