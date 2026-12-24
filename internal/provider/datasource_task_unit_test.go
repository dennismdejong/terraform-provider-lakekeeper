package provider

import (
	"net/http"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/types"
)

const taskDataSourceWarehouseDetailsJSON = `{"attempt":1,"created-at":"2026-01-02T03:04:05Z","entity":{"type":"table","table-id":"t1"},"entity-name":["ns","tbl"],"last-heartbeat-at":"2026-01-02T03:04:10Z","parent-task-id":"parent","picked-up-at":"2026-01-02T03:04:06Z","progress":0.5,"project-id":"p1","queue-name":"tabular_purge","resource-demand":2,"scheduled-for":"2026-01-02T03:04:05Z","status":"RUNNING","task-id":"t1","updated-at":"2026-01-02T03:04:06Z","warehouse-id":"w1","attempts":[{"attempt":1,"created-at":"2026-01-02T03:04:05Z","duration":"PT1S","execution-details":{"step":"a"},"message":"ok","progress":0.5,"resource-demand":2,"scheduled-for":"2026-01-02T03:04:05Z","started-at":"2026-01-02T03:04:06Z","status":"SUCCESS"}],"execution-details":{"step":"a"},"message":"ok","task-data":{"table-id":"t1"}}`

const taskDataSourceProjectDetailsJSON = `{"attempt":1,"created-at":"2026-01-02T03:04:05Z","last-heartbeat-at":"2026-01-02T03:04:10Z","parent-task-id":"parent","picked-up-at":"2026-01-02T03:04:06Z","progress":0.5,"project-id":"p1","queue-name":"task_log_cleanup","resource-demand":2,"scheduled-for":"2026-01-02T03:04:05Z","status":"RUNNING","task-id":"t1","updated-at":"2026-01-02T03:04:06Z","attempts":[{"attempt":1,"created-at":"2026-01-02T03:04:05Z","duration":"PT1S","execution-details":{"step":"a"},"message":"ok","progress":0.5,"resource-demand":2,"scheduled-for":"2026-01-02T03:04:05Z","started-at":"2026-01-02T03:04:06Z","status":"SUCCESS"}],"execution-details":{"step":"a"},"message":"ok","task-data":{"key":"value"}}`

func taskDataSourceTestConfig() lakekeeperTaskDataSourceModel {
	return lakekeeperTaskDataSourceModel{
		TaskID:      types.StringValue("t1"),
		WarehouseID: types.StringNull(),
		ProjectID:   types.StringNull(),
		NumAttempts: types.Int64Null(),
		EntityName:  types.ListNull(types.StringType),
	}
}

func TestTaskDataSourceScopeValidation(t *testing.T) {
	client := listTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("unexpected request %s %s", r.Method, r.URL)
		w.WriteHeader(http.StatusInternalServerError)
	})

	both := taskDataSourceTestConfig()
	both.WarehouseID = types.StringValue("w1")
	both.ProjectID = types.StringValue("p1")

	neither := taskDataSourceTestConfig()

	for _, tc := range []struct {
		name  string
		model lakekeeperTaskDataSourceModel
	}{
		{"both", both},
		{"neither", neither},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, errText := readListDataSource(t, &lakekeeperTaskDataSource{client: client}, tc.model)
			if !strings.Contains(errText, "exactly one") {
				t.Fatalf("error %q, want exactly one", errText)
			}
		})
	}
}

func TestTaskDataSourceLookupEndpoints(t *testing.T) {
	t.Run("warehouse", func(t *testing.T) {
		client := listTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodGet || r.URL.Path != "/management/v1/warehouse/w1/task/by-id/t1" {
				t.Errorf("unexpected request %s %s", r.Method, r.URL)
			}
			if got := r.URL.Query().Get("numAttempts"); got != "2" {
				t.Errorf("numAttempts = %q, want 2", got)
			}
			if got := r.Header.Get("x-project-id"); got != "" {
				t.Errorf("x-project-id = %q, want empty", got)
			}
			_, _ = w.Write([]byte(taskDataSourceWarehouseDetailsJSON))
		})

		config := taskDataSourceTestConfig()
		config.WarehouseID = types.StringValue("w1")
		config.NumAttempts = types.Int64Value(2)

		result, errText := readListDataSource(t, &lakekeeperTaskDataSource{client: client}, config)
		if errText != "" {
			t.Fatal(errText)
		}
		if result.ID.ValueString() != "t1" || result.TaskID.ValueString() != "t1" ||
			result.WarehouseID.ValueString() != "w1" || result.ProjectID.ValueString() != "p1" ||
			result.Status.ValueString() != "RUNNING" || result.QueueName.ValueString() != "tabular_purge" {
			t.Errorf("result attributes = %+v", result)
		}
		if got, want := result.TaskData.ValueString(), `{"table-id":"t1"}`; got != want {
			t.Errorf("task_data = %q, want %q", got, want)
		}
		if result.Entity == nil || result.Entity.Type.ValueString() != "table" || result.Entity.ID.ValueString() != "t1" {
			t.Errorf("entity = %+v", result.Entity)
		}
		if len(result.Attempts) != 1 {
			t.Fatalf("attempts = %d, want 1", len(result.Attempts))
		}
		if got, want := result.Attempts[0].ExecutionDetails.ValueString(), `{"step":"a"}`; got != want {
			t.Errorf("attempt execution details = %q, want %q", got, want)
		}
	})

	t.Run("project", func(t *testing.T) {
		client := listTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodGet || r.URL.Path != "/management/v1/project/task/by-id/t1" {
				t.Errorf("unexpected request %s %s", r.Method, r.URL)
			}
			if got := r.Header.Get("x-project-id"); got != "p1" {
				t.Errorf("x-project-id = %q, want p1", got)
			}
			_, _ = w.Write([]byte(taskDataSourceProjectDetailsJSON))
		})

		config := taskDataSourceTestConfig()
		config.ProjectID = types.StringValue("p1")

		result, errText := readListDataSource(t, &lakekeeperTaskDataSource{client: client}, config)
		if errText != "" {
			t.Fatal(errText)
		}
		if result.ID.ValueString() != "t1" || result.ProjectID.ValueString() != "p1" ||
			result.Status.ValueString() != "RUNNING" || result.QueueName.ValueString() != "task_log_cleanup" {
			t.Errorf("result attributes = %+v", result)
		}
		if !result.WarehouseID.IsNull() {
			t.Errorf("warehouse_id = %v, want null", result.WarehouseID)
		}
		if result.Entity != nil {
			t.Errorf("entity = %+v, want null", result.Entity)
		}
		if !result.EntityName.IsNull() {
			t.Errorf("entity_name = %v, want null", result.EntityName)
		}
		if got, want := result.TaskData.ValueString(), `{"key":"value"}`; got != want {
			t.Errorf("task_data = %q, want %q", got, want)
		}
	})
}
