//go:build acceptance

package provider

import (
	"context"
	"fmt"
	"strconv"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/lakekeeper/terraform-provider-lakekeeper/internal/provider/api"
	"github.com/lakekeeper/terraform-provider-lakekeeper/internal/provider/testutil"
)

func TestAccLakekeeperProjectTaskLogCleanupConfig_basic(t *testing.T) {
	requireServerQueue(t, api.QueueTaskLogCleanup)

	project := testutil.CreateProject(t)

	const resourceName = "lakekeeper_project_task_log_cleanup_config.this"

	config := func(heartbeat int64, cleanupPeriod, retentionPeriod string) string {
		return fmt.Sprintf(`
		resource "lakekeeper_project_task_log_cleanup_config" "this" {
			project_id                       = "%s"
			max_seconds_since_last_heartbeat = %d
			cleanup_period                   = "%s"
			retention_period                 = "%s"
		}
		`, project.ID, heartbeat, cleanupPeriod, retentionPeriod)
	}

	check := func(heartbeat int64, cleanupPeriod, retentionPeriod string) resource.TestCheckFunc {
		return resource.ComposeAggregateTestCheckFunc(
			resource.TestCheckResourceAttr(resourceName, "id", project.ID),
			resource.TestCheckResourceAttr(resourceName, "project_id", project.ID),
			resource.TestCheckResourceAttr(resourceName, "max_seconds_since_last_heartbeat", strconv.FormatInt(heartbeat, 10)),
			resource.TestCheckResourceAttr(resourceName, "cleanup_period", cleanupPeriod),
			resource.TestCheckResourceAttr(resourceName, "retention_period", retentionPeriod),
		)
	}

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckProjectTaskLogCleanupConfigDestroy(project.ID, 75, "P3D", "P45D"),
		Steps: []resource.TestStep{
			{
				Config: config(60, "P2D", "P30D"),
				Check:  check(60, "P2D", "P30D"),
			},
			// Verify import
			{
				ResourceName:      resourceName,
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config: config(120, "P3D", "P45D"),
				Check:  check(120, "P3D", "P45D"),
			},
			{
				// Change the config outside Terraform with the same periods:
				// the refresh must detect the drift and plan an update back to
				// 120.
				PreConfig: func() {
					if err := testutil.TestLakekeeperClient.SetTaskLogCleanupConfig(context.Background(), project.ID, api.TaskLogCleanupConfig{
						MaxSecondsSinceLastHeartbeat: new(int64(90)),
						CleanupPeriod:                new("P3D"),
						RetentionPeriod:              new("P45D"),
					}); err != nil {
						t.Fatalf("could not change task log cleanup config outside Terraform: %v", err)
					}
				},
				Config: config(120, "P3D", "P45D"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(resourceName, plancheck.ResourceActionUpdate),
					},
				},
				Check: check(120, "P3D", "P45D"),
			},
			// Leave 75/P3D/P45D so CheckDestroy can prove that destroy leaves
			// it untouched.
			{
				Config: config(75, "P3D", "P45D"),
				Check:  check(75, "P3D", "P45D"),
			},
		},
	})
}

func testAccCheckProjectTaskLogCleanupConfigDestroy(projectID string, wantHeartbeat int64, wantCleanupPeriod, wantRetentionPeriod string) resource.TestCheckFunc {
	return func(*terraform.State) error {
		cfg, err := testutil.TestLakekeeperClient.GetTaskLogCleanupConfig(context.Background(), projectID)
		if err != nil {
			return fmt.Errorf("could not read task log cleanup config after destroy: %w", err)
		}
		if cfg.MaxSecondsSinceLastHeartbeat == nil || *cfg.MaxSecondsSinceLastHeartbeat != wantHeartbeat {
			return fmt.Errorf("destroy changed the task log cleanup config: heartbeat = %v, want %d; it must leave the server untouched", cfg.MaxSecondsSinceLastHeartbeat, wantHeartbeat)
		}
		if cfg.CleanupPeriod == nil || *cfg.CleanupPeriod != wantCleanupPeriod {
			return fmt.Errorf("destroy changed the task log cleanup config: cleanup_period = %v, want %q; it must leave the server untouched", cfg.CleanupPeriod, wantCleanupPeriod)
		}
		if cfg.RetentionPeriod == nil || *cfg.RetentionPeriod != wantRetentionPeriod {
			return fmt.Errorf("destroy changed the task log cleanup config: retention_period = %v, want %q; it must leave the server untouched", cfg.RetentionPeriod, wantRetentionPeriod)
		}
		return nil
	}
}
