//go:build acceptance

package provider

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/lakekeeper/terraform-provider-lakekeeper/internal/provider/api"
	"github.com/lakekeeper/terraform-provider-lakekeeper/internal/provider/testutil"
)

func TestAccDataLakekeeperTask_basic(t *testing.T) {
	requireServerQueue(t, api.QueueTabularPurge)

	project := testutil.CreateProject(t)
	warehouse := testutil.CreateWarehouse(t, project.ID, acctest.RandString(8))
	namespace := acctest.RandString(8)
	testutil.CreateNamespace(t, project.ID, warehouse, namespace)

	gt, err := testutil.TestLakekeeperClient.CreateGenericTable(t.Context(), project.ID, warehouse.ID, []string{namespace}, api.GenericTableRequest{Name: acctest.RandString(8), Format: "lance"})
	if err != nil {
		t.Fatalf("could not create test generic table: %v", err)
	}
	if err := testutil.TestLakekeeperClient.DeleteGenericTable(t.Context(), project.ID, warehouse.ID, []string{namespace}, gt.Name, true, true); err != nil {
		t.Fatalf("could not delete test generic table: %v", err)
	}

	tasks, err := testutil.TestLakekeeperClient.ListWarehouseTasks(t.Context(), warehouse.ID, api.TaskListFilter{
		QueueNames: []string{api.QueueTabularPurge},
	})
	if err != nil {
		t.Fatalf("could not list warehouse tasks: %v", err)
	}
	if len(tasks) == 0 {
		t.Fatal("expected a tabular_purge task on the warehouse")
	}
	taskID := tasks[0].TaskID

	const resourceName = "data.lakekeeper_task.this"

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(`
data "lakekeeper_task" "this" {
  warehouse_id = %q
  task_id      = %q
}
`, warehouse.ID, taskID),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "id", taskID),
					resource.TestCheckResourceAttr(resourceName, "task_id", taskID),
					resource.TestCheckResourceAttr(resourceName, "warehouse_id", warehouse.ID),
					resource.TestCheckResourceAttr(resourceName, "project_id", project.ID),
					resource.TestCheckResourceAttr(resourceName, "queue_name", api.QueueTabularPurge),
					resource.TestCheckResourceAttrSet(resourceName, "status"),
					resource.TestCheckResourceAttrSet(resourceName, "attempt"),
					resource.TestCheckResourceAttrSet(resourceName, "scheduled_for"),
					resource.TestCheckResourceAttrSet(resourceName, "created_at"),
					resource.TestCheckResourceAttrSet(resourceName, "task_data"),
				),
			},
		},
	})
}
