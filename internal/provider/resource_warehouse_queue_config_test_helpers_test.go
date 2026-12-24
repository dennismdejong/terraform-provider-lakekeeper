//go:build acceptance

package provider

import (
	"slices"
	"strconv"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/lakekeeper/terraform-provider-lakekeeper/internal/provider/testutil"
)

// requireServerQueue skips the test when the server does not run queue.
func requireServerQueue(t *testing.T, queue string) {
	t.Helper()
	info, err := testutil.TestLakekeeperClient.GetServerInfo(t.Context())
	if err != nil {
		t.Fatalf("could not read server info: %v", err)
	}
	if !slices.Contains(info.Queues, queue) {
		t.Skipf("server does not run queue %q", queue)
	}
}

// checkWarehouseQueueConfig verifies the attributes shared by the warehouse
// queue config resources.
func checkWarehouseQueueConfig(resourceName, warehouseID string, heartbeat int64) resource.TestCheckFunc {
	return resource.ComposeAggregateTestCheckFunc(
		resource.TestCheckResourceAttr(resourceName, "id", warehouseID),
		resource.TestCheckResourceAttr(resourceName, "warehouse_id", warehouseID),
		resource.TestCheckResourceAttr(resourceName, "max_seconds_since_last_heartbeat", strconv.FormatInt(heartbeat, 10)),
	)
}
