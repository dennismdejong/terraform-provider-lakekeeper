//go:build acceptance

package provider

import (
	"fmt"
	"slices"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/lakekeeper/terraform-provider-lakekeeper/internal/provider/api"
	"github.com/lakekeeper/terraform-provider-lakekeeper/internal/provider/testutil"
)

func TestAccDataLakekeeperWarehouseDeletedTabulars_basic(t *testing.T) {
	requireServerQueue(t, api.QueueSoftDeletion)

	project := testutil.CreateProject(t)
	warehouse := testutil.CreateWarehouseWithDeleteProfile(t, project.ID, acctest.RandString(8), &api.DeleteProfile{
		Type:              api.DeleteProfileTypeSoft,
		ExpirationSeconds: 3600,
	})
	namespace := acctest.RandString(8)
	testutil.CreateNamespace(t, project.ID, warehouse, namespace)

	gt, err := testutil.TestLakekeeperClient.CreateGenericTable(t.Context(), project.ID, warehouse.ID, []string{namespace}, api.GenericTableRequest{Name: acctest.RandString(8), Format: "lance"})
	if err != nil {
		t.Fatalf("could not create test generic table: %v", err)
	}
	if err := testutil.TestLakekeeperClient.DeleteGenericTable(t.Context(), project.ID, warehouse.ID, []string{namespace}, gt.Name, false, false); err != nil {
		t.Fatalf("could not soft-delete test generic table: %v", err)
	}

	namespaces, err := testutil.TestLakekeeperClient.ListNamespaces(t.Context(), warehouse.ID, nil)
	if err != nil {
		t.Fatalf("could not list namespaces: %v", err)
	}
	namespaceID := ""
	for _, item := range namespaces {
		if slices.Equal(item.Parts, []string{namespace}) {
			namespaceID = item.ID
			break
		}
	}
	if namespaceID == "" {
		t.Fatalf("namespace %q not found in warehouse %s", namespace, warehouse.ID)
	}

	const resourceName = "data.lakekeeper_warehouse_deleted_tabulars.this"

	config := func(namespaceFilter string) string {
		namespaceLine := ""
		if namespaceFilter != "" {
			namespaceLine = fmt.Sprintf("  namespace_id = %q\n", namespaceFilter)
		}
		return fmt.Sprintf(`
data "lakekeeper_warehouse_deleted_tabulars" "this" {
  warehouse_id = %q
%s}
`, warehouse.ID, namespaceLine)
	}

	check := resource.ComposeAggregateTestCheckFunc(
		resource.TestCheckResourceAttrSet(resourceName, "tabulars.0.id"),
		resource.TestCheckResourceAttrSet(resourceName, "tabulars.0.name"),
		resource.TestCheckResourceAttr(resourceName, "tabulars.0.type", "generic-table"),
		resource.TestCheckResourceAttr(resourceName, "tabulars.0.warehouse_id", warehouse.ID),
		resource.TestCheckResourceAttrSet(resourceName, "tabulars.0.deleted_at"),
		resource.TestCheckResourceAttr(resourceName, "tabulars.0.purge_pending", "true"),
		resource.TestCheckResourceAttr(resourceName, "tabulars.0.namespace.0", namespace),
	)

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: config(namespaceID),
				Check:  check,
			},
			{
				Config: config(""),
				Check:  check,
			},
		},
	})
}
