//go:build acceptance

package provider

import (
	"context"
	"fmt"
	"math/rand"
	"testing"

	"github.com/apache/iceberg-go/catalog"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/lakekeeper/terraform-provider-lakekeeper/internal/provider/testutil"
)

func TestAccDataLakekeeperNamespace_basic(t *testing.T) {
	project := testutil.CreateProject(t)
	warehouse := testutil.CreateWarehouse(t, project.ID, fmt.Sprintf("key-prefix-%d", rand.Int()))
	rName := acctest.RandString(8)
	testutil.CreateNamespace(t, project.ID, warehouse, rName)

	ctx := context.Background()
	cat, err := testutil.TestLakekeeperClient.Catalog(ctx, project.ID, warehouse.Name)
	if err != nil {
		t.Fatalf("could not create the Iceberg Catalog client: %v", err)
	}
	if _, err := cat.UpdateNamespaceProperties(ctx, catalog.ToIdentifier(rName), nil, map[string]string{
		"owner":   "data",
		"comment": "hello",
	}); err != nil {
		t.Fatalf("could not set namespace properties: %v", err)
	}
	props, err := cat.LoadNamespaceProperties(ctx, catalog.ToIdentifier(rName))
	if err != nil {
		t.Fatalf("could not load namespace properties: %v", err)
	}
	nsID := props["namespace_id"]
	if _, err := testutil.TestLakekeeperClient.SetNamespaceProtection(ctx, warehouse.ID, nsID, true); err != nil {
		t.Fatalf("could not protect namespace: %v", err)
	}
	// Registered after CreateNamespace, so it runs before that helper drops the namespace.
	t.Cleanup(func() {
		if _, err := testutil.TestLakekeeperClient.SetNamespaceProtection(context.Background(), warehouse.ID, nsID, false); err != nil {
			t.Errorf("could not unprotect test namespace: %v", err)
		}
	})

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(`
				data "lakekeeper_namespace" "this" {
					project_id   = "%s"
					warehouse_id = "%s"
					name         = "%s"
				}
				`, project.ID, warehouse.ID, rName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("data.lakekeeper_namespace.this", "id", fmt.Sprintf("%s/%s/%s", project.ID, warehouse.ID, nsID)),
					resource.TestCheckResourceAttr("data.lakekeeper_namespace.this", "namespace_id", nsID),
					resource.TestCheckResourceAttr("data.lakekeeper_namespace.this", "protected", "true"),
					resource.TestCheckResourceAttr("data.lakekeeper_namespace.this", "comment", "hello"),
					resource.TestCheckResourceAttr("data.lakekeeper_namespace.this", "properties.%", "1"),
					resource.TestCheckResourceAttr("data.lakekeeper_namespace.this", "properties.owner", "data"),
					resource.TestCheckNoResourceAttr("data.lakekeeper_namespace.this", "properties.namespace_id"),
					resource.TestCheckNoResourceAttr("data.lakekeeper_namespace.this", "properties.comment"),
					resource.TestCheckNoResourceAttr("data.lakekeeper_namespace.this", "properties.location"),
				),
			},
		},
	})
}
