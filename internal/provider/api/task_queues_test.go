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
	c := cannedServer(t, http.StatusNotFound, `{"error":{"code":404,"message":"queue not configured","type":"QueueNotFound"}}`)
	ctx := context.Background()

	if _, err := c.GetSoftDeletionConfig(ctx, "w1"); !IsNotFound(err) {
		t.Errorf("GetSoftDeletionConfig: IsNotFound(%v) = false", err)
	}
	if _, err := c.GetTabularPurgeConfig(ctx, "w1"); !IsNotFound(err) {
		t.Errorf("GetTabularPurgeConfig: IsNotFound(%v) = false", err)
	}
	if _, err := c.GetTaskLogCleanupConfig(ctx, "p1"); !IsNotFound(err) {
		t.Errorf("GetTaskLogCleanupConfig: IsNotFound(%v) = false", err)
	}
}
