//go:build acceptance

package provider

import (
	"fmt"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/lakekeeper/terraform-provider-lakekeeper/internal/provider/testutil"
)

func TestAccDataLakekeeperViews_basic(t *testing.T) {
	project := testutil.CreateProject(t)
	warehouse := testutil.CreateWarehouse(t, project.ID, "test-data-views")

	parent := acctest.RandString(8)
	child := acctest.RandString(8)
	namespacePath := parent + "." + child
	testutil.CreateNamespace(t, project.ID, warehouse, parent)
	testutil.CreateNamespace(t, project.ID, warehouse, parent, child)

	viewName := acctest.RandString(8)
	viewID := testutil.CreateViewInNamespace(t, project.ID, warehouse.ID, []string{parent, child}, viewName)

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(`
data "lakekeeper_views" "list" {
  warehouse_id = %q
  namespace    = %q
}
`, warehouse.ID, namespacePath),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("data.lakekeeper_views.list", "warehouse_id", warehouse.ID),
					resource.TestCheckResourceAttr("data.lakekeeper_views.list", "namespace", namespacePath),
					resource.TestCheckNoResourceAttr("data.lakekeeper_views.list", "view_id"),
					resource.TestCheckResourceAttr("data.lakekeeper_views.list", "views.#", "1"),
					resource.TestCheckResourceAttr("data.lakekeeper_views.list", "views.0.id", viewID),
					resource.TestCheckResourceAttr("data.lakekeeper_views.list", "views.0.type", "view"),
					resource.TestCheckResourceAttr("data.lakekeeper_views.list", "views.0.namespace", namespacePath),
					resource.TestCheckResourceAttr("data.lakekeeper_views.list", "views.0.name", viewName),
				),
			},
			{
				Config: fmt.Sprintf(`
data "lakekeeper_views" "lookup" {
  warehouse_id = %q
  namespace    = %q
  name         = %q
}
`, warehouse.ID, namespacePath, viewName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("data.lakekeeper_views.lookup", "view_id", viewID),
					resource.TestCheckResourceAttrPair("data.lakekeeper_views.lookup", "view_id", "data.lakekeeper_views.lookup", "views.0.id"),
					resource.TestCheckResourceAttr("data.lakekeeper_views.lookup", "views.#", "1"),
					resource.TestCheckResourceAttr("data.lakekeeper_views.lookup", "views.0.name", viewName),
				),
			},
			{
				Config: fmt.Sprintf(`
data "lakekeeper_views" "missing" {
  warehouse_id = %q
  namespace    = %q
  name         = "missing-view"
}
`, warehouse.ID, namespacePath),
				ExpectError: regexp.MustCompile(`View not found`),
			},
			{
				Config: fmt.Sprintf(`
data "lakekeeper_views" "lookup" {
  warehouse_id = %q
  namespace    = %q
  name         = %q
}

resource "lakekeeper_view_protection" "this" {
  warehouse_id = data.lakekeeper_views.lookup.warehouse_id
  view_id      = data.lakekeeper_views.lookup.view_id
  protected    = true
}
`, warehouse.ID, namespacePath, viewName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("data.lakekeeper_views.lookup", "view_id", viewID),
					resource.TestCheckResourceAttr("lakekeeper_view_protection.this", "warehouse_id", warehouse.ID),
					resource.TestCheckResourceAttr("lakekeeper_view_protection.this", "view_id", viewID),
					resource.TestCheckResourceAttr("lakekeeper_view_protection.this", "protected", "true"),
				),
			},
		},
	})
}
