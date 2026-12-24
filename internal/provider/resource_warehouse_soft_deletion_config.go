package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/lakekeeper/terraform-provider-lakekeeper/internal/provider/api"
)

func init() {
	registerResource(NewLakekeeperWarehouseSoftDeletionConfigResource)
}

// NewLakekeeperWarehouseSoftDeletionConfigResource is a helper function to
// simplify the provider implementation.
func NewLakekeeperWarehouseSoftDeletionConfigResource() resource.Resource {
	return newWarehouseQueueConfigResource(warehouseQueueConfigKind{
		typeName:          "warehouse_soft_deletion_config",
		queueName:         api.QueueSoftDeletion,
		upstreamOperation: "set_task_queue_config_soft_deletion",
		get: func(ctx context.Context, client *api.Client, warehouseID string) (*api.WarehouseQueueConfig, error) {
			return client.GetSoftDeletionConfig(ctx, warehouseID)
		},
		set: func(ctx context.Context, client *api.Client, warehouseID string, cfg api.WarehouseQueueConfig) error {
			return client.SetSoftDeletionConfig(ctx, warehouseID, cfg)
		},
	})
}
