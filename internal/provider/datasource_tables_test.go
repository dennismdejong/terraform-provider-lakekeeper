//go:build acceptance

package provider

import (
	"fmt"
	"math/rand"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/lakekeeper/terraform-provider-lakekeeper/internal/provider/testutil"
)

func TestAccDataLakekeeperTables_basic(t *testing.T) {
	project := testutil.CreateProject(t)
	warehouse := testutil.CreateWarehouse(t, project.ID, fmt.Sprintf("key-prefix-%d", rand.Int()))

	parent := acctest.RandString(8)
	child := acctest.RandString(8)
	testutil.CreateNamespace(t, project.ID, warehouse, parent)
	testutil.CreateNamespace(t, project.ID, warehouse, parent, child)
	namespacePath := parent + "." + child

	tableName := acctest.RandString(8)
	tableID := testutil.CreateTableInNamespace(t, project.ID, warehouse.ID, []string{parent, child}, tableName)

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(`
data "lakekeeper_tables" "list" {
  warehouse_id = %q
  namespace    = %q
}
`, warehouse.ID, namespacePath),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("data.lakekeeper_tables.list", "warehouse_id", warehouse.ID),
					resource.TestCheckResourceAttr("data.lakekeeper_tables.list", "namespace", namespacePath),
					resource.TestCheckNoResourceAttr("data.lakekeeper_tables.list", "name"),
					resource.TestCheckNoResourceAttr("data.lakekeeper_tables.list", "table_id"),
					resource.TestCheckResourceAttr("data.lakekeeper_tables.list", "tables.#", "1"),
					resource.TestCheckResourceAttr("data.lakekeeper_tables.list", "tables.0.id", tableID),
					resource.TestCheckResourceAttr("data.lakekeeper_tables.list", "tables.0.type", "table"),
					resource.TestCheckResourceAttr("data.lakekeeper_tables.list", "tables.0.namespace", namespacePath),
					resource.TestCheckResourceAttr("data.lakekeeper_tables.list", "tables.0.name", tableName),
				),
			},
			{
				Config: fmt.Sprintf(`
data "lakekeeper_tables" "lookup" {
  warehouse_id = %q
  namespace    = %q
  name         = %q
}
`, warehouse.ID, namespacePath, tableName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("data.lakekeeper_tables.lookup", "name", tableName),
					resource.TestCheckResourceAttr("data.lakekeeper_tables.lookup", "table_id", tableID),
					resource.TestCheckResourceAttr("data.lakekeeper_tables.lookup", "tables.#", "1"),
					resource.TestCheckResourceAttr("data.lakekeeper_tables.lookup", "tables.0.id", tableID),
				),
			},
			{
				Config: fmt.Sprintf(`
data "lakekeeper_tables" "missing" {
  warehouse_id = %q
  namespace    = %q
  name         = "missing"
}
`, warehouse.ID, namespacePath),
				ExpectError: regexp.MustCompile("Table not found"),
			},
			{
				Config: fmt.Sprintf(`
data "lakekeeper_tables" "protected" {
  warehouse_id = %q
  namespace    = %q
  name         = %q
}

resource "lakekeeper_table_protection" "this" {
  warehouse_id = data.lakekeeper_tables.protected.warehouse_id
  table_id     = data.lakekeeper_tables.protected.table_id
  protected    = true
}
`, warehouse.ID, namespacePath, tableName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("data.lakekeeper_tables.protected", "table_id", tableID),
					resource.TestCheckResourceAttr("lakekeeper_table_protection.this", "id", warehouse.ID+"/"+tableID),
					resource.TestCheckResourceAttr("lakekeeper_table_protection.this", "warehouse_id", warehouse.ID),
					resource.TestCheckResourceAttr("lakekeeper_table_protection.this", "table_id", tableID),
					resource.TestCheckResourceAttr("lakekeeper_table_protection.this", "protected", "true"),
				),
			},
		},
	})
}
