//go:build acceptance

package provider

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/lakekeeper/terraform-provider-lakekeeper/internal/provider/testutil"
)

func TestAccDataLakekeeperWarehouseStatistics_basic(t *testing.T) {
	project := testutil.CreateProject(t)
	warehouse := testutil.CreateWarehouse(t, project.ID, acctest.RandString(8))

	const resourceName = "data.lakekeeper_warehouse_statistics.this"

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(`
data "lakekeeper_warehouse_statistics" "this" {
  warehouse_id = %q
}
`, warehouse.ID),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "warehouse_id", warehouse.ID),
					resource.TestCheckResourceAttrSet(resourceName, "warehouse_ident"),
					resource.TestCheckResourceAttrSet(resourceName, "stats.#"),
				),
			},
		},
	})
}
