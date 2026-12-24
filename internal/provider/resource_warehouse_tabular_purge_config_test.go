//go:build acceptance

package provider

import (
	"context"
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/lakekeeper/terraform-provider-lakekeeper/internal/provider/api"
	"github.com/lakekeeper/terraform-provider-lakekeeper/internal/provider/testutil"
)

func TestAccLakekeeperWarehouseTabularPurgeConfig_basic(t *testing.T) {
	requireServerQueue(t, api.QueueTabularPurge)

	project := testutil.CreateProject(t)
	warehouse := testutil.CreateWarehouse(t, project.ID, acctest.RandString(8))

	const resourceName = "lakekeeper_warehouse_tabular_purge_config.this"

	config := func(heartbeat int64) string {
		return fmt.Sprintf(`
		resource "lakekeeper_warehouse_tabular_purge_config" "this" {
			warehouse_id                     = "%s"
			max_seconds_since_last_heartbeat = %d
		}
		`, warehouse.ID, heartbeat)
	}

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckWarehouseTabularPurgeConfigDestroy(warehouse.ID, 120),
		Steps: []resource.TestStep{
			{
				Config: config(60),
				Check:  checkWarehouseQueueConfig(resourceName, warehouse.ID, 60),
			},
			// Verify import
			{
				ResourceName:      resourceName,
				ImportState:       true,
				ImportStateVerify: true,
			},
			// Leave 120 on the warehouse so CheckDestroy can prove that destroy
			// leaves it untouched.
			{
				Config: config(120),
				Check:  checkWarehouseQueueConfig(resourceName, warehouse.ID, 120),
			},
			// Verify import
			{
				ResourceName:      resourceName,
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

func testAccCheckWarehouseTabularPurgeConfigDestroy(warehouseID string, wantHeartbeat int64) resource.TestCheckFunc {
	return func(*terraform.State) error {
		cfg, err := testutil.TestLakekeeperClient.GetTabularPurgeConfig(context.Background(), warehouseID)
		if err != nil {
			return fmt.Errorf("could not read tabular purge config after destroy: %w", err)
		}
		if cfg.MaxSecondsSinceLastHeartbeat == nil || *cfg.MaxSecondsSinceLastHeartbeat != wantHeartbeat {
			return fmt.Errorf("destroy changed the tabular purge config: heartbeat = %v, want %d; it must leave the server untouched", cfg.MaxSecondsSinceLastHeartbeat, wantHeartbeat)
		}
		return nil
	}
}
