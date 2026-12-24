package api

import (
	"context"
	"net/http"
	"testing"

	managementv1 "github.com/lakekeeper/go-lakekeeper/pkg/apis/management/v1"
)

func TestNewEnumConstantsMatchSDK(t *testing.T) {
	for _, tc := range []struct {
		name string
		got  string
		want string
	}{
		{"TaskStatusRunning", TaskStatusRunning, string(managementv1.TASKSTATUS_RUNNING)},
		{"TaskStatusScheduled", TaskStatusScheduled, string(managementv1.TASKSTATUS_SCHEDULED)},
		{"TaskStatusStopping", TaskStatusStopping, string(managementv1.TASKSTATUS_STOPPING)},
		{"TaskStatusCancelled", TaskStatusCancelled, string(managementv1.TASKSTATUS_CANCELLED)},
		{"TaskStatusSuccess", TaskStatusSuccess, string(managementv1.TASKSTATUS_SUCCESS)},
		{"TaskStatusFailed", TaskStatusFailed, string(managementv1.TASKSTATUS_FAILED)},
		{"TabularTypeTable", TabularTypeTable, string(managementv1.TABULARTYPE_TABLE)},
		{"TabularTypeView", TabularTypeView, string(managementv1.TABULARTYPE_VIEW)},
		{"TabularTypeGenericTable", TabularTypeGenericTable, string(managementv1.TABULARTYPE_GENERIC_TABLE)},
	} {
		if tc.got != tc.want {
			t.Errorf("%s = %q, want %q", tc.name, tc.got, tc.want)
		}
	}
	if TaskEntityTypeTable != TabularTypeTable {
		t.Errorf("TaskEntityTypeTable = %q, want %q", TaskEntityTypeTable, TabularTypeTable)
	}
	if TaskEntityTypeView != TabularTypeView {
		t.Errorf("TaskEntityTypeView = %q, want %q", TaskEntityTypeView, TabularTypeView)
	}
	if TaskEntityTypeGenericTable != TabularTypeGenericTable {
		t.Errorf("TaskEntityTypeGenericTable = %q, want %q", TaskEntityTypeGenericTable, TabularTypeGenericTable)
	}
	if TaskEntityTypeWarehouse != "warehouse" {
		t.Errorf("TaskEntityTypeWarehouse = %q, want %q", TaskEntityTypeWarehouse, "warehouse")
	}
}

func TestQueueConfigErrorStatus(t *testing.T) {
	ctx := context.Background()

	t.Run("404 QueueNotFound", func(t *testing.T) {
		c := cannedServer(t, http.StatusNotFound, `{"error":{"code":404,"message":"queue not configured","type":"QueueNotFound"}}`)
		for _, tc := range []struct {
			name string
			get  func() error
		}{
			{"GetSoftDeletionConfig", func() error { _, err := c.GetSoftDeletionConfig(ctx, "w1"); return err }},
			{"GetTabularPurgeConfig", func() error { _, err := c.GetTabularPurgeConfig(ctx, "w1"); return err }},
			{"GetTaskLogCleanupConfig", func() error { _, err := c.GetTaskLogCleanupConfig(ctx, "p1"); return err }},
		} {
			err := tc.get()
			if !IsNotFound(err) || !IsQueueNotFound(err) {
				t.Errorf("%s: IsNotFound(%v)=%v, IsQueueNotFound=%v, want both true", tc.name, err, IsNotFound(err), IsQueueNotFound(err))
			}
			if got := StatusCode(err); got != http.StatusNotFound {
				t.Errorf("%s: StatusCode(%v) = %d, want %d", tc.name, err, got, http.StatusNotFound)
			}
		}
	})

	t.Run("404 parent missing is not QueueNotFound", func(t *testing.T) {
		c := cannedServer(t, http.StatusNotFound, `{"error":{"code":404,"message":"warehouse not found","type":"WarehouseNotFound"}}`)
		for _, tc := range []struct {
			name string
			get  func() error
		}{
			{"GetSoftDeletionConfig", func() error { _, err := c.GetSoftDeletionConfig(ctx, "w1"); return err }},
			{"GetTabularPurgeConfig", func() error { _, err := c.GetTabularPurgeConfig(ctx, "w1"); return err }},
			{"GetTaskLogCleanupConfig", func() error { _, err := c.GetTaskLogCleanupConfig(ctx, "p1"); return err }},
		} {
			err := tc.get()
			if !IsNotFound(err) || IsQueueNotFound(err) {
				t.Errorf("%s: IsNotFound(%v)=%v, IsQueueNotFound=%v, want only IsNotFound true", tc.name, err, IsNotFound(err), IsQueueNotFound(err))
			}
		}
	})

	t.Run("400 QueueNotFound on set", func(t *testing.T) {
		c := cannedServer(t, http.StatusBadRequest, `{"error":{"code":400,"message":"queue not configured","type":"QueueNotFound"}}`)
		for _, tc := range []struct {
			name string
			set  func() error
		}{
			{"SetSoftDeletionConfig", func() error { return c.SetSoftDeletionConfig(ctx, "w1", WarehouseQueueConfig{}) }},
			{"SetTabularPurgeConfig", func() error { return c.SetTabularPurgeConfig(ctx, "w1", WarehouseQueueConfig{}) }},
			{"SetTaskLogCleanupConfig", func() error { return c.SetTaskLogCleanupConfig(ctx, "p1", TaskLogCleanupConfig{}) }},
		} {
			err := tc.set()
			if IsNotFound(err) || !IsQueueNotFound(err) {
				t.Errorf("%s: IsNotFound(%v)=%v, IsQueueNotFound=%v, want only IsQueueNotFound true", tc.name, err, IsNotFound(err), IsQueueNotFound(err))
			}
			if got := StatusCode(err); got != http.StatusBadRequest {
				t.Errorf("%s: StatusCode(%v) = %d, want %d", tc.name, err, got, http.StatusBadRequest)
			}
		}
	})

	if IsQueueNotFound(nil) {
		t.Error("IsQueueNotFound(nil) = true")
	}
	if IsQueueNotFound(context.Canceled) {
		t.Error("IsQueueNotFound(context.Canceled) = true")
	}
}
