//go:build acceptance

package provider

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/lakekeeper/terraform-provider-lakekeeper/internal/provider/api"
	"github.com/lakekeeper/terraform-provider-lakekeeper/internal/provider/testutil"
)

// A fresh project has no project-level tasks yet: the task_log_cleanup
// schedule only creates one on its next daily run. The test verifies the data
// source reads the empty listing and accepts its filters. Warehouse task
// listings are covered with a real task by
// TestAccDataLakekeeperWarehouseTasks_basic.
func TestAccDataLakekeeperProjectTasks_basic(t *testing.T) {
	requireServerQueue(t, api.QueueTaskLogCleanup)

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
					resource.TestCheckResourceAttr(resourceName, "tasks.#", "0"),
				),
			},
			{
				Config: fmt.Sprintf(`
data "lakekeeper_project_tasks" "this" {
  project_id     = %q
  status         = ["SCHEDULED"]
  queue_name     = [%q]
  created_after  = "2020-01-01T00:00:00Z"
  created_before = "2030-01-01T00:00:00Z"
}
`, project.ID, api.QueueTaskLogCleanup),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "project_id", project.ID),
					resource.TestCheckResourceAttr(resourceName, "status.#", "1"),
					resource.TestCheckResourceAttr(resourceName, "status.0", api.TaskStatusScheduled),
					resource.TestCheckResourceAttr(resourceName, "queue_name.#", "1"),
					resource.TestCheckResourceAttr(resourceName, "queue_name.0", api.QueueTaskLogCleanup),
					resource.TestCheckResourceAttr(resourceName, "created_after", "2020-01-01T00:00:00Z"),
					resource.TestCheckResourceAttr(resourceName, "created_before", "2030-01-01T00:00:00Z"),
					resource.TestCheckResourceAttr(resourceName, "tasks.#", "0"),
				),
			},
		},
	})
}
