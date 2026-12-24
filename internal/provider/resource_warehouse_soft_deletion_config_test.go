//go:build acceptance

package provider

import (
	"context"
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/lakekeeper/terraform-provider-lakekeeper/internal/provider/api"
	"github.com/lakekeeper/terraform-provider-lakekeeper/internal/provider/testutil"
)

func TestAccLakekeeperWarehouseSoftDeletionConfig_basic(t *testing.T) {
	requireServerQueue(t, api.QueueSoftDeletion)

	project := testutil.CreateProject(t)
	wh1 := testutil.CreateWarehouse(t, project.ID, acctest.RandString(8))
	wh2 := testutil.CreateWarehouse(t, project.ID, acctest.RandString(8))

	const resourceName = "lakekeeper_warehouse_soft_deletion_config.this"

	config := func(warehouseID string, heartbeat int64) string {
		return fmt.Sprintf(`
		resource "lakekeeper_warehouse_soft_deletion_config" "this" {
			warehouse_id                     = "%s"
			max_seconds_since_last_heartbeat = %d
		}
		`, warehouseID, heartbeat)
	}

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckWarehouseSoftDeletionConfigDestroy(wh2.ID, 45),
		Steps: []resource.TestStep{
			{
				Config: config(wh1.ID, 60),
				Check:  checkWarehouseQueueConfig(resourceName, wh1.ID, 60),
			},
			// Verify import
			{
				ResourceName:      resourceName,
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config: config(wh1.ID, 120),
				Check:  checkWarehouseQueueConfig(resourceName, wh1.ID, 120),
			},
			// Verify import
			{
				ResourceName:      resourceName,
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				// Change the queue config outside Terraform: the refresh must
				// detect the drift and plan an update back to 120.
				PreConfig: func() {
					if err := testutil.TestLakekeeperClient.SetSoftDeletionConfig(context.Background(), wh1.ID, api.WarehouseQueueConfig{
						MaxSecondsSinceLastHeartbeat: new(int64(90)),
					}); err != nil {
						t.Fatalf("could not change soft deletion config outside Terraform: %v", err)
					}
				},
				Config: config(wh1.ID, 120),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(resourceName, plancheck.ResourceActionUpdate),
					},
				},
				Check: checkWarehouseQueueConfig(resourceName, wh1.ID, 120),
			},
			{
				// Changing warehouse_id replaces the resource and must leave
				// the old warehouse's config untouched.
				Config: config(wh2.ID, 30),
				Check: resource.ComposeAggregateTestCheckFunc(
					checkWarehouseQueueConfig(resourceName, wh2.ID, 30),
					func(*terraform.State) error {
						cfg, err := testutil.TestLakekeeperClient.GetSoftDeletionConfig(context.Background(), wh1.ID)
						if err != nil {
							return fmt.Errorf("could not read the old warehouse's soft deletion config: %w", err)
						}
						if cfg.MaxSecondsSinceLastHeartbeat == nil || *cfg.MaxSecondsSinceLastHeartbeat != 120 {
							return fmt.Errorf("replacing warehouse_id changed the old warehouse's soft deletion config: %v", cfg.MaxSecondsSinceLastHeartbeat)
						}
						return nil
					},
				),
			},
			// Leave 45 on wh2 so CheckDestroy can prove that destroy leaves it
			// untouched.
			{
				Config: config(wh2.ID, 45),
				Check:  checkWarehouseQueueConfig(resourceName, wh2.ID, 45),
			},
		},
	})
}

func testAccCheckWarehouseSoftDeletionConfigDestroy(warehouseID string, wantHeartbeat int64) resource.TestCheckFunc {
	return func(*terraform.State) error {
		cfg, err := testutil.TestLakekeeperClient.GetSoftDeletionConfig(context.Background(), warehouseID)
		if err != nil {
			return fmt.Errorf("could not read soft deletion config after destroy: %w", err)
		}
		if cfg.MaxSecondsSinceLastHeartbeat == nil || *cfg.MaxSecondsSinceLastHeartbeat != wantHeartbeat {
			return fmt.Errorf("destroy changed the soft deletion config: heartbeat = %v, want %d; it must leave the server untouched", cfg.MaxSecondsSinceLastHeartbeat, wantHeartbeat)
		}
		return nil
	}
}
