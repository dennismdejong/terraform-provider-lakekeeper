//go:build acceptance

package provider

import (
	"fmt"
	"testing"

	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/lakekeeper/terraform-provider-lakekeeper/internal/provider/testutil"
)

func TestAccDataLakekeeperTabular_basic(t *testing.T) {
	project := testutil.CreateProject(t)
	warehouse := testutil.CreateWarehouse(t, project.ID, "test-data-tabular")

	// Lakekeeper's search_tabular fuzzy-matches the namespace-qualified name
	// with trigram similarity, so names share no prefix or tokens. Searching
	// the unique parent namespace returns every tabular in it.
	parent := acctest.RandString(10)
	child := acctest.RandString(10)
	testutil.CreateNamespace(t, project.ID, warehouse, parent)
	testutil.CreateNamespace(t, project.ID, warehouse, parent, child)
	namespace := []string{parent, child}
	namespacePath := parent + "." + child

	tableName := acctest.RandString(10)
	viewName := acctest.RandString(10)
	genericTableName := acctest.RandString(10)

	tableID := testutil.CreateTableInNamespace(t, project.ID, warehouse.ID, namespace, tableName)
	viewID := testutil.CreateViewInNamespace(t, project.ID, warehouse.ID, namespace, viewName)
	genericTableID := testutil.CreateGenericTable(t, project.ID, warehouse, namespace, genericTableName, "dataset")

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(`
data "lakekeeper_tabular" "table" {
  warehouse_id = %q
  search       = %q
}

data "lakekeeper_tabular" "view" {
  warehouse_id = %q
  search       = %q
}

data "lakekeeper_tabular" "generic_table" {
  warehouse_id = %q
  search       = %q
}

data "lakekeeper_tabular" "missing" {
  warehouse_id = %q
  search       = %q
}

data "lakekeeper_tabular" "namespace" {
  warehouse_id = %q
  search       = %q
}
`, warehouse.ID, tableName,
					warehouse.ID, viewName,
					warehouse.ID, genericTableName,
					warehouse.ID, uuid.NewString(),
					warehouse.ID, parent),
				Check: resource.ComposeAggregateTestCheckFunc(
					// Fuzzy search can return other best matches, so assert the
					// expected entry is present with its exact attributes rather
					// than requiring it to be the only result.
					testAccListContains("data.lakekeeper_tabular.table", "tabulars", map[string]string{
						"id":        tableID,
						"type":      "table",
						"namespace": namespacePath,
						"name":      tableName,
					}),
					testAccListContains("data.lakekeeper_tabular.view", "tabulars", map[string]string{
						"id":        viewID,
						"type":      "view",
						"namespace": namespacePath,
						"name":      viewName,
					}),
					testAccListContains("data.lakekeeper_tabular.generic_table", "tabulars", map[string]string{
						"id":        genericTableID,
						"type":      "generic-table",
						"namespace": namespacePath,
						"name":      genericTableName,
					}),

					// A random UUID matches neither a tabular nor a namespace UUID.
					resource.TestCheckResourceAttr("data.lakekeeper_tabular.missing", "tabulars.#", "0"),

					// The unique parent namespace contains exactly these three
					// tabulars, returned together as separate items.
					resource.TestCheckResourceAttr("data.lakekeeper_tabular.namespace", "tabulars.#", "3"),
					testAccListContains("data.lakekeeper_tabular.namespace", "tabulars", map[string]string{
						"id":        tableID,
						"type":      "table",
						"namespace": namespacePath,
						"name":      tableName,
					}),
					testAccListContains("data.lakekeeper_tabular.namespace", "tabulars", map[string]string{
						"id":        viewID,
						"type":      "view",
						"namespace": namespacePath,
						"name":      viewName,
					}),
					testAccListContains("data.lakekeeper_tabular.namespace", "tabulars", map[string]string{
						"id":        genericTableID,
						"type":      "generic-table",
						"namespace": namespacePath,
						"name":      genericTableName,
					}),
				),
			},
		},
	})
}
