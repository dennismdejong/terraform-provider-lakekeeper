package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"
)

func wireSlice(t *testing.T, v any) []any {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	var out []any
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestTaskEntityFiltersToSDK(t *testing.T) {
	for _, tc := range []struct {
		name   string
		entity TaskEntity
		want   []any
	}{
		{
			name:   "table",
			entity: TaskEntity{Type: TaskEntityTypeTable, ID: "t1"},
			want:   []any{map[string]any{"type": "table", "table-id": "t1"}},
		},
		{
			name:   "view",
			entity: TaskEntity{Type: TaskEntityTypeView, ID: "v1"},
			want:   []any{map[string]any{"type": "view", "view-id": "v1"}},
		},
		{
			name:   "generic table",
			entity: TaskEntity{Type: TaskEntityTypeGenericTable, ID: "g1"},
			want:   []any{map[string]any{"type": "generic-table", "generic-table-id": "g1"}},
		},
		{
			name:   "warehouse",
			entity: TaskEntity{Type: TaskEntityTypeWarehouse},
			want:   []any{map[string]any{"type": "warehouse"}},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			filters, err := taskEntityFiltersToSDK([]TaskEntity{tc.entity})
			if err != nil {
				t.Fatal(err)
			}
			got := wireSlice(t, filters)
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got %v\nwant %v", got, tc.want)
			}
		})
	}

	for _, tc := range []struct {
		name   string
		entity TaskEntity
	}{
		{"unknown type", TaskEntity{Type: "unknown", ID: "x"}},
		{"non-warehouse missing id", TaskEntity{Type: TaskEntityTypeTable}},
		{"warehouse with id", TaskEntity{Type: TaskEntityTypeWarehouse, ID: "w1"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := taskEntityFiltersToSDK([]TaskEntity{tc.entity}); err == nil {
				t.Fatal("expected an error")
			} else if !strings.Contains(err.Error(), "entity") {
				t.Fatalf("error %q does not name the entity", err)
			}
		})
	}
}

func TestListWarehouseTasksFollowsPages(t *testing.T) {
	var paths []string
	var bodies []map[string]any
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.Path)
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		bodies = append(bodies, body)
		w.Header().Set("Content-Type", "application/json")
		if len(bodies) == 1 {
			_, _ = w.Write([]byte(`{"tasks":[{"attempt":1,"created-at":"2026-01-02T03:04:05Z","entity":{"type":"table","table-id":"t1"},"entity-name":["ns","tbl"],"last-heartbeat-at":"2026-01-02T03:04:10Z","parent-task-id":"parent","picked-up-at":"2026-01-02T03:04:06Z","progress":0.5,"project-id":"p1","queue-name":"tabular_purge","resource-demand":2,"scheduled-for":"2026-01-02T03:04:05Z","status":"SUCCESS","task-id":"task1","updated-at":"2026-01-02T03:04:06Z","warehouse-id":"w1"}],"next-page-token":"next"}`))
			return
		}
		_, _ = w.Write([]byte(`{"tasks":[{"attempt":1,"created-at":"2026-01-02T03:04:05Z","progress":0.25,"project-id":"p1","queue-name":"tabular_purge","scheduled-for":"2026-01-02T03:04:05Z","status":"RUNNING","task-id":"task2","warehouse-id":"w1"}],"next-page-token":null}`))
	}))
	defer s.Close()
	c, err := NewStaticTokenClient(t.Context(), s.URL, "test")
	if err != nil {
		t.Fatal(err)
	}

	createdAfter := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	createdBefore := time.Date(2026, 1, 3, 0, 0, 0, 0, time.UTC)
	tasks, err := c.ListWarehouseTasks(t.Context(), "w1", TaskListFilter{
		Status:        []string{TaskStatusSuccess},
		QueueNames:    []string{QueueTabularPurge},
		CreatedAfter:  &createdAfter,
		CreatedBefore: &createdBefore,
		ParentTaskID:  new("parent"),
		Entities:      []TaskEntity{{Type: TaskEntityTypeTable, ID: "t1"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(tasks) != 2 {
		t.Fatalf("tasks = %d, want 2", len(tasks))
	}
	if want := []string{"/management/v1/warehouse/w1/task/list", "/management/v1/warehouse/w1/task/list"}; !reflect.DeepEqual(paths, want) {
		t.Errorf("paths = %v, want %v", paths, want)
	}

	first := tasks[0]
	if first.TaskID != "task1" || first.Status != TaskStatusSuccess || first.QueueName != QueueTabularPurge || first.ProjectID != "p1" || first.WarehouseID != "w1" ||
		first.Attempt != 1 || first.Progress != 0.5 || first.ScheduledFor != "2026-01-02T03:04:05Z" || first.CreatedAt != "2026-01-02T03:04:05Z" ||
		first.UpdatedAt == nil || *first.UpdatedAt != "2026-01-02T03:04:06Z" ||
		first.LastHeartbeatAt == nil || *first.LastHeartbeatAt != "2026-01-02T03:04:10Z" ||
		first.PickedUpAt == nil || *first.PickedUpAt != "2026-01-02T03:04:06Z" ||
		first.ParentTaskID == nil || *first.ParentTaskID != "parent" ||
		first.ResourceDemand == nil || *first.ResourceDemand != 2 {
		t.Errorf("first task = %+v", first)
	}
	if first.Entity == nil || first.Entity.Type != TaskEntityTypeTable || first.Entity.ID != "t1" {
		t.Errorf("first entity = %+v", first.Entity)
	}
	if !reflect.DeepEqual(first.EntityName, []string{"ns", "tbl"}) {
		t.Errorf("first entity-name = %v", first.EntityName)
	}
	if second := tasks[1]; second.TaskID != "task2" || second.Status != TaskStatusRunning || second.Entity != nil {
		t.Errorf("second task = %+v", second)
	}

	if len(bodies) != 2 {
		t.Fatalf("requests = %d, want 2", len(bodies))
	}
	for i, body := range bodies {
		if !reflect.DeepEqual(body["status"], []any{"SUCCESS"}) {
			t.Errorf("request %d status = %v", i, body["status"])
		}
		if !reflect.DeepEqual(body["queue-name"], []any{"tabular_purge"}) {
			t.Errorf("request %d queue-name = %v", i, body["queue-name"])
		}
		if body["parent-task-id"] != "parent" {
			t.Errorf("request %d parent-task-id = %v", i, body["parent-task-id"])
		}
		if body["created-after"] != "2026-01-01T00:00:00Z" || body["created-before"] != "2026-01-03T00:00:00Z" {
			t.Errorf("request %d created bounds = %v, %v", i, body["created-after"], body["created-before"])
		}
		if !reflect.DeepEqual(body["entities"], []any{map[string]any{"type": "table", "table-id": "t1"}}) {
			t.Errorf("request %d entities = %v", i, body["entities"])
		}
	}
	if _, ok := bodies[0]["page-token"]; ok {
		t.Errorf("first request has page-token %v", bodies[0]["page-token"])
	}
	if bodies[1]["page-token"] != "next" {
		t.Errorf("second request page-token = %v, want next", bodies[1]["page-token"])
	}
}

func TestListProjectTasksFollowsPages(t *testing.T) {
	var projects []string
	var bodies []map[string]any
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/management/v1/project/task/list" {
			t.Errorf("path = %q", r.URL.Path)
		}
		projects = append(projects, r.Header.Get("x-project-id"))
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		bodies = append(bodies, body)
		w.Header().Set("Content-Type", "application/json")
		if len(bodies) == 1 {
			_, _ = w.Write([]byte(`{"tasks":[{"attempt":1,"created-at":"2026-01-02T03:04:05Z","progress":0,"project-id":"p1","queue-name":"task_log_cleanup","scheduled-for":"2026-01-02T03:04:05Z","status":"SCHEDULED","task-id":"task1"}],"next-page-token":"next"}`))
			return
		}
		_, _ = w.Write([]byte(`{"tasks":[{"attempt":2,"created-at":"2026-01-02T03:04:05Z","progress":0.5,"project-id":"p1","queue-name":"task_log_cleanup","scheduled-for":"2026-01-02T03:04:05Z","status":"RUNNING","task-id":"task2"}],"next-page-token":null}`))
	}))
	defer s.Close()
	c, err := NewStaticTokenClient(t.Context(), s.URL, "test")
	if err != nil {
		t.Fatal(err)
	}

	tasks, err := c.ListProjectTasks(t.Context(), "p1", TaskListFilter{
		Status:     []string{TaskStatusScheduled},
		QueueNames: []string{QueueTaskLogCleanup},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(tasks) != 2 {
		t.Fatalf("tasks = %d, want 2", len(tasks))
	}
	if tasks[0].TaskID != "task1" || tasks[0].Status != TaskStatusScheduled || tasks[0].QueueName != QueueTaskLogCleanup || tasks[0].ProjectID != "p1" {
		t.Errorf("first task = %+v", tasks[0])
	}
	if tasks[1].TaskID != "task2" || tasks[1].Status != TaskStatusRunning || tasks[1].Attempt != 2 || tasks[1].Progress != 0.5 {
		t.Errorf("second task = %+v", tasks[1])
	}
	if !reflect.DeepEqual(projects, []string{"p1", "p1"}) {
		t.Errorf("x-project-id = %v, want p1 on both requests", projects)
	}
	if len(bodies) != 2 {
		t.Fatalf("requests = %d, want 2", len(bodies))
	}
	for i, body := range bodies {
		if !reflect.DeepEqual(body["status"], []any{"SCHEDULED"}) || !reflect.DeepEqual(body["queue-name"], []any{"task_log_cleanup"}) {
			t.Errorf("request %d filters = %v", i, body)
		}
	}
	if bodies[1]["page-token"] != "next" {
		t.Errorf("second request page-token = %v, want next", bodies[1]["page-token"])
	}
}

func TestGetTaskDetailsOptions(t *testing.T) {
	warehouseJSON := `{"attempt":1,"created-at":"2026-01-02T03:04:05Z","entity":{"type":"table","table-id":"t1"},"entity-name":["ns","tbl"],"last-heartbeat-at":"2026-01-02T03:04:10Z","parent-task-id":"parent","picked-up-at":"2026-01-02T03:04:06Z","progress":0.5,"project-id":"p1","queue-name":"tabular_purge","resource-demand":2,"scheduled-for":"2026-01-02T03:04:05Z","status":"RUNNING","task-id":"t1","updated-at":"2026-01-02T03:04:06Z","warehouse-id":"w1","attempts":[{"attempt":1,"created-at":"2026-01-02T03:04:05Z","duration":"PT1S","execution-details":{"step":"a"},"message":"ok","progress":0.5,"resource-demand":2,"scheduled-for":"2026-01-02T03:04:05Z","started-at":"2026-01-02T03:04:06Z","status":"SUCCESS"}],"execution-details":{"step":"a"},"message":"ok","task-data":{"table-id":"t1"}}`
	projectJSON := `{"attempt":1,"created-at":"2026-01-02T03:04:05Z","last-heartbeat-at":"2026-01-02T03:04:10Z","parent-task-id":"parent","picked-up-at":"2026-01-02T03:04:06Z","progress":0.5,"project-id":"p1","queue-name":"task_log_cleanup","resource-demand":2,"scheduled-for":"2026-01-02T03:04:05Z","status":"RUNNING","task-id":"t1","updated-at":"2026-01-02T03:04:06Z","attempts":[{"attempt":1,"created-at":"2026-01-02T03:04:05Z","duration":"PT1S","execution-details":{"step":"a"},"message":"ok","progress":0.5,"resource-demand":2,"scheduled-for":"2026-01-02T03:04:05Z","started-at":"2026-01-02T03:04:06Z","status":"SUCCESS"}],"execution-details":{"step":"a"},"message":"ok","task-data":{"key":"value"}}`

	var queries []url.Values
	var paths []string
	var projects []string
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		queries = append(queries, r.URL.Query())
		paths = append(paths, r.URL.Path)
		projects = append(projects, r.Header.Get("x-project-id"))
		w.Header().Set("Content-Type", "application/json")
		if strings.Contains(r.URL.Path, "/warehouse/") {
			_, _ = w.Write([]byte(warehouseJSON))
			return
		}
		_, _ = w.Write([]byte(projectJSON))
	}))
	defer s.Close()
	c, err := NewStaticTokenClient(t.Context(), s.URL, "test")
	if err != nil {
		t.Fatal(err)
	}

	warehouse, err := c.GetWarehouseTaskDetails(t.Context(), "w1", "t1", 3)
	if err != nil {
		t.Fatal(err)
	}
	project, err := c.GetProjectTaskDetails(t.Context(), "p1", "t1", 0)
	if err != nil {
		t.Fatal(err)
	}

	if want := []string{"/management/v1/warehouse/w1/task/by-id/t1", "/management/v1/project/task/by-id/t1"}; !reflect.DeepEqual(paths, want) {
		t.Errorf("paths = %v, want %v", paths, want)
	}
	if got := queries[0].Get("numAttempts"); got != "3" {
		t.Errorf("warehouse numAttempts = %q, want 3", got)
	}
	if got := queries[1].Get("numAttempts"); got != "5" {
		t.Errorf("project numAttempts = %q, want 5 (SDK default)", got)
	}
	if projects[0] != "" || projects[1] != "p1" {
		t.Errorf("x-project-id = %v, want empty then p1", projects)
	}

	if warehouse.TaskID != "t1" || warehouse.Status != TaskStatusRunning || warehouse.QueueName != QueueTabularPurge ||
		warehouse.ProjectID != "p1" || warehouse.WarehouseID != "w1" || warehouse.Attempt != 1 || warehouse.Progress != 0.5 ||
		warehouse.ScheduledFor != "2026-01-02T03:04:05Z" || warehouse.CreatedAt != "2026-01-02T03:04:05Z" ||
		warehouse.UpdatedAt == nil || *warehouse.UpdatedAt != "2026-01-02T03:04:06Z" ||
		warehouse.LastHeartbeatAt == nil || *warehouse.LastHeartbeatAt != "2026-01-02T03:04:10Z" ||
		warehouse.PickedUpAt == nil || *warehouse.PickedUpAt != "2026-01-02T03:04:06Z" ||
		warehouse.ParentTaskID == nil || *warehouse.ParentTaskID != "parent" ||
		warehouse.ResourceDemand == nil || *warehouse.ResourceDemand != 2 ||
		warehouse.Message == nil || *warehouse.Message != "ok" {
		t.Errorf("warehouse details = %+v", warehouse)
	}
	if warehouse.Entity == nil || warehouse.Entity.Type != TaskEntityTypeTable || warehouse.Entity.ID != "t1" {
		t.Errorf("warehouse entity = %+v", warehouse.Entity)
	}
	if !reflect.DeepEqual(warehouse.EntityName, []string{"ns", "tbl"}) {
		t.Errorf("warehouse entity-name = %v", warehouse.EntityName)
	}
	if !reflect.DeepEqual(warehouse.ExecutionDetails, map[string]any{"step": "a"}) {
		t.Errorf("warehouse execution-details = %v", warehouse.ExecutionDetails)
	}
	if !reflect.DeepEqual(warehouse.TaskData, map[string]any{"table-id": "t1"}) {
		t.Errorf("warehouse task-data = %v", warehouse.TaskData)
	}
	if len(warehouse.Attempts) != 1 {
		t.Fatalf("warehouse attempts = %d, want 1", len(warehouse.Attempts))
	}
	a := warehouse.Attempts[0]
	if a.Attempt != 1 || a.CreatedAt != "2026-01-02T03:04:05Z" || a.Duration == nil || *a.Duration != "PT1S" ||
		a.Message == nil || *a.Message != "ok" || a.Progress != 0.5 || a.ResourceDemand == nil || *a.ResourceDemand != 2 ||
		a.ScheduledFor != "2026-01-02T03:04:05Z" || a.StartedAt == nil || *a.StartedAt != "2026-01-02T03:04:06Z" ||
		a.Status != TaskStatusSuccess || !reflect.DeepEqual(a.ExecutionDetails, map[string]any{"step": "a"}) {
		t.Errorf("warehouse attempt = %+v", a)
	}

	if project.TaskID != "t1" || project.Status != TaskStatusRunning || project.QueueName != QueueTaskLogCleanup ||
		project.ProjectID != "p1" || project.WarehouseID != "" || project.Entity != nil || project.EntityName != nil ||
		project.Attempt != 1 || project.Progress != 0.5 ||
		project.Message == nil || *project.Message != "ok" {
		t.Errorf("project details = %+v", project)
	}
	if !reflect.DeepEqual(project.ExecutionDetails, map[string]any{"step": "a"}) || !reflect.DeepEqual(project.TaskData, map[string]any{"key": "value"}) {
		t.Errorf("project details payloads = %v, %v", project.ExecutionDetails, project.TaskData)
	}
	if len(project.Attempts) != 1 || project.Attempts[0].Status != TaskStatusSuccess {
		t.Errorf("project attempts = %+v", project.Attempts)
	}
}

// Lakekeeper's task listings can return a trailing empty page whose
// next-page-token repeats the previous page's token. The listing ends there.
func TestListWarehouseTasksStopsOnEmptyPage(t *testing.T) {
	calls := 0
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.Header().Set("Content-Type", "application/json")
		if calls == 1 {
			_, _ = w.Write([]byte(`{"tasks":[{"attempt":1,"created-at":"2026-01-02T03:04:05Z","progress":0,"project-id":"p1","queue-name":"tabular_purge","scheduled-for":"2026-01-02T03:04:05Z","status":"SCHEDULED","task-id":"task1","warehouse-id":"w1"}],"next-page-token":"same"}`))
			return
		}
		_, _ = w.Write([]byte(`{"tasks":[],"next-page-token":"same"}`))
	}))
	defer s.Close()
	c, err := NewStaticTokenClient(t.Context(), s.URL, "test")
	if err != nil {
		t.Fatal(err)
	}

	tasks, err := c.ListWarehouseTasks(t.Context(), "w1", TaskListFilter{})
	if err != nil {
		t.Fatalf("ListWarehouseTasks = %v, want the listing to end on the empty page", err)
	}
	if len(tasks) != 1 || tasks[0].TaskID != "task1" {
		t.Errorf("tasks = %+v, want task1", tasks)
	}
	if calls != 2 {
		t.Errorf("requests = %d, want 2", calls)
	}
}

// A repeated next-page-token with a non-empty page would never make progress,
// so the listing fails instead of looping.
func TestListWarehouseTasksFailsOnRepeatedPageTokenWithItems(t *testing.T) {
	calls := 0
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"tasks":[{"attempt":1,"created-at":"2026-01-02T03:04:05Z","progress":0,"project-id":"p1","queue-name":"tabular_purge","scheduled-for":"2026-01-02T03:04:05Z","status":"SCHEDULED","task-id":"task1","warehouse-id":"w1"}],"next-page-token":"same"}`))
	}))
	defer s.Close()
	c, err := NewStaticTokenClient(t.Context(), s.URL, "test")
	if err != nil {
		t.Fatal(err)
	}

	_, err = c.ListWarehouseTasks(t.Context(), "w1", TaskListFilter{})
	if err == nil || !strings.Contains(err.Error(), "repeated page token") {
		t.Fatalf("ListWarehouseTasks = %v, want a repeated page token error", err)
	}
	if calls != 2 {
		t.Errorf("requests = %d, want 2", calls)
	}
}

func TestListProjectTasksFailsOnRepeatedPageTokenWithItems(t *testing.T) {
	calls := 0
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"tasks":[{"attempt":1,"created-at":"2026-01-02T03:04:05Z","progress":0,"project-id":"p1","queue-name":"task_log_cleanup","scheduled-for":"2026-01-02T03:04:05Z","status":"SCHEDULED","task-id":"task1"}],"next-page-token":"same"}`))
	}))
	defer s.Close()
	c, err := NewStaticTokenClient(t.Context(), s.URL, "test")
	if err != nil {
		t.Fatal(err)
	}

	_, err = c.ListProjectTasks(t.Context(), "p1", TaskListFilter{})
	if err == nil || !strings.Contains(err.Error(), "repeated page token") {
		t.Fatalf("ListProjectTasks = %v, want a repeated page token error", err)
	}
	if calls != 2 {
		t.Errorf("requests = %d, want 2", calls)
	}
}

func TestListProjectTasksStopsOnEmptyPage(t *testing.T) {
	calls := 0
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.Header().Set("Content-Type", "application/json")
		if calls == 1 {
			_, _ = w.Write([]byte(`{"tasks":[{"attempt":1,"created-at":"2026-01-02T03:04:05Z","progress":0,"project-id":"p1","queue-name":"task_log_cleanup","scheduled-for":"2026-01-02T03:04:05Z","status":"SCHEDULED","task-id":"task1"}],"next-page-token":"same"}`))
			return
		}
		_, _ = w.Write([]byte(`{"tasks":[],"next-page-token":"same"}`))
	}))
	defer s.Close()
	c, err := NewStaticTokenClient(t.Context(), s.URL, "test")
	if err != nil {
		t.Fatal(err)
	}

	tasks, err := c.ListProjectTasks(t.Context(), "p1", TaskListFilter{})
	if err != nil {
		t.Fatalf("ListProjectTasks = %v, want the listing to end on the empty page", err)
	}
	if len(tasks) != 1 || tasks[0].TaskID != "task1" {
		t.Errorf("tasks = %+v, want task1", tasks)
	}
	if calls != 2 {
		t.Errorf("requests = %d, want 2", calls)
	}
}
