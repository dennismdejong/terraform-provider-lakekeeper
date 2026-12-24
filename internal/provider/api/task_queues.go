package api

import (
	"context"

	managementv1 "github.com/lakekeeper/go-lakekeeper/pkg/apis/management/v1"
	lakekeeper "github.com/lakekeeper/go-lakekeeper/pkg/client"
)

// WarehouseQueueConfig is the configuration of a per-warehouse task queue.
type WarehouseQueueConfig struct {
	// MaxSecondsSinceLastHeartbeat is the maximum time without a heartbeat
	// before a running task is considered stuck. nil inherits the server
	// default.
	MaxSecondsSinceLastHeartbeat *int64
}

// TaskLogCleanupConfig is the configuration of a project's task_log_cleanup
// queue.
type TaskLogCleanupConfig struct {
	// MaxSecondsSinceLastHeartbeat is the maximum time without a heartbeat
	// before a running task is considered stuck. nil inherits the server
	// default.
	MaxSecondsSinceLastHeartbeat *int64
	// CleanupPeriod is an ISO 8601 duration between cleanup runs. nil
	// inherits the server default.
	CleanupPeriod *string
	// RetentionPeriod is an ISO 8601 duration to retain task logs. nil
	// inherits the server default.
	RetentionPeriod *string
}

// GetSoftDeletionConfig returns the soft_deletion queue configuration of a
// warehouse. A 200 response with no max-seconds-since-last-heartbeat set means
// the warehouse has no stored configuration and inherits the server default.
// A 404 with error type QueueNotFound means the server does not register or
// enable the queue; a 404 of another type means the warehouse does not exist.
// Use IsQueueNotFound to tell them apart.
func (c *Client) GetSoftDeletionConfig(ctx context.Context, warehouseID string) (*WarehouseQueueConfig, error) {
	r, err := c.sdk.TaskQueues.SoftDeletionConfig(ctx, warehouseID)
	if err != nil {
		return nil, wrapErr(err)
	}
	return &WarehouseQueueConfig{MaxSecondsSinceLastHeartbeat: r.MaxSecondsSinceLastHeartbeat.Get()}, nil
}

// SetSoftDeletionConfig replaces the soft_deletion queue configuration of a
// warehouse. Unset fields stay unset, so the warehouse keeps inheriting the
// server default. A 400 with error type QueueNotFound means the server does
// not register or enable the queue.
func (c *Client) SetSoftDeletionConfig(ctx context.Context, warehouseID string, cfg WarehouseQueueConfig) error {
	body := managementv1.NewSetSoftDeletionQueueConfig(map[string]interface{}{})
	if cfg.MaxSecondsSinceLastHeartbeat != nil {
		body.SetMaxSecondsSinceLastHeartbeat(*cfg.MaxSecondsSinceLastHeartbeat)
	}
	return wrapErr(c.sdk.TaskQueues.SetSoftDeletionConfig(ctx, warehouseID, body))
}

// GetTabularPurgeConfig returns the tabular_purge queue configuration of a
// warehouse. A 200 response with no max-seconds-since-last-heartbeat set means
// the warehouse has no stored configuration and inherits the server default.
// A 404 with error type QueueNotFound means the server does not register or
// enable the queue; a 404 of another type means the warehouse does not exist.
// Use IsQueueNotFound to tell them apart.
func (c *Client) GetTabularPurgeConfig(ctx context.Context, warehouseID string) (*WarehouseQueueConfig, error) {
	r, err := c.sdk.TaskQueues.TabularPurgeConfig(ctx, warehouseID)
	if err != nil {
		return nil, wrapErr(err)
	}
	return &WarehouseQueueConfig{MaxSecondsSinceLastHeartbeat: r.MaxSecondsSinceLastHeartbeat.Get()}, nil
}

// SetTabularPurgeConfig replaces the tabular_purge queue configuration of a
// warehouse. Unset fields stay unset, so the warehouse keeps inheriting the
// server default. A 400 with error type QueueNotFound means the server does
// not register or enable the queue.
func (c *Client) SetTabularPurgeConfig(ctx context.Context, warehouseID string, cfg WarehouseQueueConfig) error {
	body := managementv1.NewSetPurgeQueueConfig(map[string]interface{}{})
	if cfg.MaxSecondsSinceLastHeartbeat != nil {
		body.SetMaxSecondsSinceLastHeartbeat(*cfg.MaxSecondsSinceLastHeartbeat)
	}
	return wrapErr(c.sdk.TaskQueues.SetTabularPurgeConfig(ctx, warehouseID, body))
}

// GetTaskLogCleanupConfig returns the task_log_cleanup queue configuration of
// a project. A 200 response with unset fields means the project has no stored
// configuration and inherits the server defaults. A 404 with error type
// QueueNotFound means the server does not register or enable the queue; a 404
// of another type means the project does not exist. Use IsQueueNotFound to
// tell them apart.
func (c *Client) GetTaskLogCleanupConfig(ctx context.Context, projectID string) (*TaskLogCleanupConfig, error) {
	r, err := c.sdk.TaskQueues.TaskLogCleanupConfig(ctx, lakekeeper.WithProject(projectID))
	if err != nil {
		return nil, wrapErr(err)
	}
	return &TaskLogCleanupConfig{
		MaxSecondsSinceLastHeartbeat: r.MaxSecondsSinceLastHeartbeat.Get(),
		CleanupPeriod:                r.QueueConfig.CleanupPeriod.Get(),
		RetentionPeriod:              r.QueueConfig.RetentionPeriod.Get(),
	}, nil
}

// SetTaskLogCleanupConfig replaces the task_log_cleanup queue configuration
// of a project. Unset fields stay unset, so the project keeps inheriting the
// server default. A 400 with error type QueueNotFound means the server does
// not register or enable the queue.
func (c *Client) SetTaskLogCleanupConfig(ctx context.Context, projectID string, cfg TaskLogCleanupConfig) error {
	qc := managementv1.TaskLogCleanupConfig{}
	if cfg.CleanupPeriod != nil {
		qc.SetCleanupPeriod(*cfg.CleanupPeriod)
	}
	if cfg.RetentionPeriod != nil {
		qc.SetRetentionPeriod(*cfg.RetentionPeriod)
	}
	body := managementv1.NewSetTaskLogCleanupConfig(qc)
	if cfg.MaxSecondsSinceLastHeartbeat != nil {
		body.SetMaxSecondsSinceLastHeartbeat(*cfg.MaxSecondsSinceLastHeartbeat)
	}
	return wrapErr(c.sdk.TaskQueues.SetTaskLogCleanupConfig(ctx, body, lakekeeper.WithProject(projectID)))
}
