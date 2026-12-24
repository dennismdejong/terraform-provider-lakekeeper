//go:build acceptance

package provider

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/lakekeeper/terraform-provider-lakekeeper/internal/provider/api"
	"github.com/lakekeeper/terraform-provider-lakekeeper/internal/provider/testutil"
)

// createSoftDeleteWarehouse creates a warehouse whose delete profile soft-deletes
// tabulars, so dropped tabulars stay listed as deleted tabulars until purged.
func createSoftDeleteWarehouse(t *testing.T, projectID, keyPrefix string) *api.Warehouse {
	t.Helper()

	warehouseID, err := testutil.TestLakekeeperClient.CreateWarehouse(t.Context(), projectID, api.CreateWarehouseRequest{
		Name: acctest.RandString(8),
		StorageProfile: &api.S3StorageProfile{
			Bucket:          "testacc",
			Region:          "local-01",
			Endpoint:        new("http://objectstore:9000/"),
			PathStyleAccess: new(true),
			KeyPrefix:       new(keyPrefix),
		},
		StorageCredential: &api.S3AccessKeyCredential{
			AccessKeyID:     "testacc-access-key",
			SecretAccessKey: "testacc-secret-key",
		},
		DeleteProfile: &api.DeleteProfile{Type: api.DeleteProfileTypeSoft, ExpirationSeconds: 3600},
	})
	if err != nil {
		t.Fatalf("could not create test warehouse: %v", err)
	}

	t.Cleanup(func() {
		ctx := context.Background()
		var err error
		for attempt := 0; attempt < 30; attempt++ {
			if err = testutil.TestLakekeeperClient.DeleteWarehouse(ctx, warehouseID, true); err == nil {
				return
			}
			if !strings.Contains(err.Error(), "WarehouseHasUnfinishedTasks") {
				break
			}
			time.Sleep(time.Second)
		}
		t.Fatalf("could not cleanup test warehouse: %v", err)
	})

	warehouse, err := testutil.TestLakekeeperClient.GetWarehouse(t.Context(), warehouseID)
	if err != nil {
		t.Fatalf("could not get test warehouse: %v", err)
	}
	return warehouse
}

func TestAccDataLakekeeperWarehouseDeletedTabulars_basic(t *testing.T) {
	project := testutil.CreateProject(t)
	warehouse := createSoftDeleteWarehouse(t, project.ID, acctest.RandString(8))
	namespace := acctest.RandString(8)
	testutil.CreateNamespace(t, project.ID, warehouse, namespace)

	gt, err := testutil.TestLakekeeperClient.CreateGenericTable(t.Context(), project.ID, warehouse.ID, []string{namespace}, api.GenericTableRequest{Name: acctest.RandString(8), Format: "lance"})
	if err != nil {
		t.Fatalf("could not create test generic table: %v", err)
	}
	if err := testutil.TestLakekeeperClient.DeleteGenericTable(t.Context(), project.ID, warehouse.ID, []string{namespace}, gt.Name, false, true); err != nil {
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
