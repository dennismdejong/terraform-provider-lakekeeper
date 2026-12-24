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

func TestAccDataLakekeeperWarehouseTasks_basic(t *testing.T) {
	requireServerQueue(t, api.QueueTabularPurge)

	project := testutil.CreateProject(t)
	warehouse := testutil.CreateWarehouse(t, project.ID, acctest.RandString(8))
	namespace := acctest.RandString(8)
	testutil.CreateNamespace(t, project.ID, warehouse, namespace)

	// Drop a generic table so a tabular_purge task is queued on the warehouse.
	gt, err := testutil.TestLakekeeperClient.CreateGenericTable(t.Context(), project.ID, warehouse.ID, []string{namespace}, api.GenericTableRequest{Name: acctest.RandString(8), Format: "lance"})
	if err != nil {
		t.Fatalf("could not create test generic table: %v", err)
	}
	if err := testutil.TestLakekeeperClient.DeleteGenericTable(t.Context(), project.ID, warehouse.ID, []string{namespace}, gt.Name, true, true); err != nil {
		t.Fatalf("could not delete test generic table: %v", err)
	}

	const resourceName = "data.lakekeeper_warehouse_tasks.this"

	config := func(createdAfter string) string {
		createdAfterLine := ""
		if createdAfter != "" {
			createdAfterLine = fmt.Sprintf("  created_after = %q\n", createdAfter)
		}
		return fmt.Sprintf(`
data "lakekeeper_warehouse_tasks" "this" {
  warehouse_id = %q
  queue_name   = [%q]
%s}
`, warehouse.ID, api.QueueTabularPurge, createdAfterLine)
	}

	check := resource.ComposeAggregateTestCheckFunc(
		resource.TestCheckResourceAttrSet(resourceName, "tasks.0.task_id"),
		resource.TestCheckResourceAttr(resourceName, "tasks.0.warehouse_id", warehouse.ID),
		resource.TestCheckResourceAttr(resourceName, "tasks.0.project_id", project.ID),
		resource.TestCheckResourceAttr(resourceName, "tasks.0.queue_name", api.QueueTabularPurge),
		resource.TestCheckResourceAttrSet(resourceName, "tasks.0.status"),
	)

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: config(""),
				Check:  check,
			},
			{
				Config: config("2020-01-01T00:00:00Z"),
				Check:  check,
			},
		},
	})
}
