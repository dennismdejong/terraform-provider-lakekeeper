package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/lakekeeper/terraform-provider-lakekeeper/internal/provider/api"
)

func init() {
	registerResource(NewLakekeeperWarehouseTabularPurgeConfigResource)
}

// NewLakekeeperWarehouseTabularPurgeConfigResource is a helper function to
// simplify the provider implementation.
func NewLakekeeperWarehouseTabularPurgeConfigResource() resource.Resource {
	return newWarehouseQueueConfigResource(warehouseQueueConfigKind{
		typeName:          "warehouse_tabular_purge_config",
		queueName:         api.QueueTabularPurge,
		upstreamOperation: "set_task_queue_config_tabular_purge",
		get: func(ctx context.Context, client *api.Client, warehouseID string) (*api.WarehouseQueueConfig, error) {
			return client.GetTabularPurgeConfig(ctx, warehouseID)
		},
		set: func(ctx context.Context, client *api.Client, warehouseID string, cfg api.WarehouseQueueConfig) error {
			return client.SetTabularPurgeConfig(ctx, warehouseID, cfg)
		},
	})
}
