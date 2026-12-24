package api

import (
	"context"
	"fmt"
	"time"

	managementv1 "github.com/lakekeeper/go-lakekeeper/pkg/apis/management/v1"
)

// TaskEntity identifies the warehouse entity a task operates on, as an entity
// filter on a task listing or as the entity of a task.
type TaskEntity struct {
	Type string // TaskEntityType* constant
	ID   string
}

// TaskListFilter filters a task listing.
type TaskListFilter struct {
	// Status filters by task status (TaskStatus* constants).
	Status []string
	// QueueNames filters by queue name (Queue* constants).
	QueueNames []string
	// CreatedAfter and CreatedBefore bound the task's creation time.
	CreatedAfter  *time.Time
	CreatedBefore *time.Time
	// ParentTaskID lists only the tasks whose parent is this task.
	ParentTaskID *string
	// Entities filters by the entity the task operates on. Only warehouse
	// task listings support entity filters.
	Entities []TaskEntity
}

// TaskAttempt is one attempt of a task.
type TaskAttempt struct {
	Attempt          int32
	CreatedAt        string
	Duration         *string
	ExecutionDetails map[string]any
	Message          *string
	Progress         float32
	ResourceDemand   *int64
	ScheduledFor     string
	StartedAt        *string
	Status           string // TaskStatus* constant
}

// WarehouseTask is a task in a warehouse's task listing.
type WarehouseTask struct {
	TaskID          string
	Status          string // TaskStatus* constant
	QueueName       string
	ProjectID       string
	WarehouseID     string
	Attempt         int32
	Progress        float32
	ScheduledFor    string
	CreatedAt       string
	UpdatedAt       *string
	LastHeartbeatAt *string
	PickedUpAt      *string
	ParentTaskID    *string
	Entity          *TaskEntity
	EntityName      []string
	ResourceDemand  *int64
}

// ProjectTask is a task in a project's task listing.
type ProjectTask struct {
	TaskID          string
	Status          string // TaskStatus* constant
	QueueName       string
	ProjectID       string
	Attempt         int32
	Progress        float32
	ScheduledFor    string
	CreatedAt       string
	UpdatedAt       *string
	LastHeartbeatAt *string
	PickedUpAt      *string
	ParentTaskID    *string
	ResourceDemand  *int64
}

// TaskDetails is the details of one task, including its past attempts.
// WarehouseID, Entity and EntityName are empty for project-level tasks.
type TaskDetails struct {
	TaskID           string
	Status           string // TaskStatus* constant
	QueueName        string
	ProjectID        string
	WarehouseID      string
	Attempt          int32
	Progress         float32
	ScheduledFor     string
	CreatedAt        string
	UpdatedAt        *string
	LastHeartbeatAt  *string
	PickedUpAt       *string
	ParentTaskID     *string
	Entity           *TaskEntity
	EntityName       []string
	ResourceDemand   *int64
	Attempts         []TaskAttempt
	ExecutionDetails map[string]any
	Message          *string
	TaskData         map[string]any
}

func taskEntityFiltersToSDK(filters []TaskEntity) ([]managementv1.WarehouseTaskEntityFilter, error) {
	filtersSDK := make([]managementv1.WarehouseTaskEntityFilter, 0, len(filters))
	for i, f := range filters {
		switch f.Type {
		case TaskEntityTypeTable:
			if f.ID == "" {
				return nil, fmt.Errorf("task entity filter %d: table entity requires an id", i)
			}
			filtersSDK = append(filtersSDK, managementv1.WarehouseTaskEntityFilterTableAsWarehouseTaskEntityFilter(
				managementv1.NewWarehouseTaskEntityFilterTable(f.ID, TaskEntityTypeTable)))
		case TaskEntityTypeView:
			if f.ID == "" {
				return nil, fmt.Errorf("task entity filter %d: view entity requires an id", i)
			}
			filtersSDK = append(filtersSDK, managementv1.WarehouseTaskEntityFilterViewAsWarehouseTaskEntityFilter(
				managementv1.NewWarehouseTaskEntityFilterView(TaskEntityTypeView, f.ID)))
		case TaskEntityTypeGenericTable:
			if f.ID == "" {
				return nil, fmt.Errorf("task entity filter %d: generic-table entity requires an id", i)
			}
			filtersSDK = append(filtersSDK, managementv1.WarehouseTaskEntityFilterGenericTableAsWarehouseTaskEntityFilter(
				managementv1.NewWarehouseTaskEntityFilterGenericTable(f.ID, TaskEntityTypeGenericTable)))
		case TaskEntityTypeWarehouse:
			if f.ID != "" {
				return nil, fmt.Errorf("task entity filter %d: warehouse entity must not have an id", i)
			}
			filtersSDK = append(filtersSDK, managementv1.WarehouseTaskEntityFilterWarehouseAsWarehouseTaskEntityFilter(
				managementv1.NewWarehouseTaskEntityFilterWarehouse(TaskEntityTypeWarehouse)))
		default:
			return nil, fmt.Errorf("task entity filter %d: unknown entity type %q", i, f.Type)
		}
	}
	return filtersSDK, nil
}

func taskStatusesFromStrings(statuses []string) []managementv1.TaskStatus {
	out := make([]managementv1.TaskStatus, len(statuses))
	for i, s := range statuses {
		out[i] = managementv1.TaskStatus(s)
	}
	return out
}

func newListTasksRequest(filter TaskListFilter, entities []managementv1.WarehouseTaskEntityFilter, pageToken string) *managementv1.ListTasksRequest {
	req := managementv1.NewListTasksRequest()
	if len(filter.Status) > 0 {
		req.SetStatus(taskStatusesFromStrings(filter.Status))
	}
	if len(filter.QueueNames) > 0 {
		req.SetQueueName(filter.QueueNames)
	}
	if filter.CreatedAfter != nil {
		req.SetCreatedAfter(*filter.CreatedAfter)
	}
	if filter.CreatedBefore != nil {
		req.SetCreatedBefore(*filter.CreatedBefore)
	}
	if filter.ParentTaskID != nil {
		req.SetParentTaskId(*filter.ParentTaskID)
	}
	if len(entities) > 0 {
		req.SetEntities(entities)
	}
	if pageToken != "" {
		req.SetPageToken(pageToken)
	}
	return req
}

func newListProjectTasksRequest(filter TaskListFilter, pageToken string) *managementv1.ListProjectTasksRequest {
	req := managementv1.NewListProjectTasksRequest()
	if len(filter.Status) > 0 {
		req.SetStatus(taskStatusesFromStrings(filter.Status))
	}
	if len(filter.QueueNames) > 0 {
		req.SetQueueName(filter.QueueNames)
	}
	if filter.CreatedAfter != nil {
		req.SetCreatedAfter(*filter.CreatedAfter)
	}
	if filter.CreatedBefore != nil {
		req.SetCreatedBefore(*filter.CreatedBefore)
	}
	if filter.ParentTaskID != nil {
		req.SetParentTaskId(*filter.ParentTaskID)
	}
	if pageToken != "" {
		req.SetPageToken(pageToken)
	}
	return req
}

func taskEntityFromSDK(e managementv1.NullableWarehouseTaskEntityId) *TaskEntity {
	v := e.Get()
	if v == nil {
		return nil
	}
	switch {
	case v.WarehouseTaskEntityIdTable != nil:
		return &TaskEntity{Type: TaskEntityTypeTable, ID: v.WarehouseTaskEntityIdTable.GetTableId()}
	case v.WarehouseTaskEntityIdView != nil:
		return &TaskEntity{Type: TaskEntityTypeView, ID: v.WarehouseTaskEntityIdView.GetViewId()}
	case v.WarehouseTaskEntityIdGenericTable != nil:
		return &TaskEntity{Type: TaskEntityTypeGenericTable, ID: v.WarehouseTaskEntityIdGenericTable.GetGenericTableId()}
	}
	return nil
}

func taskAttemptFromSDK(a *managementv1.TaskAttempt) *TaskAttempt {
	return &TaskAttempt{
		Attempt:          a.Attempt,
		CreatedAt:        formatTime(a.CreatedAt),
		Duration:         a.Duration.Get(),
		ExecutionDetails: a.ExecutionDetails,
		Message:          a.Message.Get(),
		Progress:         a.Progress,
		ResourceDemand:   a.ResourceDemand.Get(),
		ScheduledFor:     formatTime(a.ScheduledFor),
		StartedAt:        formatNullableTime(a.StartedAt),
		Status:           string(a.Status),
	}
}

func taskAttemptsFromSDK(attempts []managementv1.TaskAttempt) []TaskAttempt {
	out := make([]TaskAttempt, 0, len(attempts))
	for i := range attempts {
		out = append(out, *taskAttemptFromSDK(&attempts[i]))
	}
	return out
}

func warehouseTaskFromSDK(info *managementv1.WarehouseTaskInfo) *WarehouseTask {
	return &WarehouseTask{
		TaskID:          info.TaskId,
		Status:          string(info.Status),
		QueueName:       info.QueueName,
		ProjectID:       info.ProjectId,
		WarehouseID:     info.WarehouseId,
		Attempt:         info.Attempt,
		Progress:        info.Progress,
		ScheduledFor:    formatTime(info.ScheduledFor),
		CreatedAt:       formatTime(info.CreatedAt),
		UpdatedAt:       formatNullableTime(info.UpdatedAt),
		LastHeartbeatAt: formatNullableTime(info.LastHeartbeatAt),
		PickedUpAt:      formatNullableTime(info.PickedUpAt),
		ParentTaskID:    info.ParentTaskId.Get(),
		Entity:          taskEntityFromSDK(info.Entity),
		EntityName:      info.EntityName,
		ResourceDemand:  info.ResourceDemand.Get(),
	}
}

func projectTaskFromSDK(info *managementv1.ProjectTaskInfo) *ProjectTask {
	return &ProjectTask{
		TaskID:          info.TaskId,
		Status:          string(info.Status),
		QueueName:       info.QueueName,
		ProjectID:       info.ProjectId,
		Attempt:         info.Attempt,
		Progress:        info.Progress,
		ScheduledFor:    formatTime(info.ScheduledFor),
		CreatedAt:       formatTime(info.CreatedAt),
		UpdatedAt:       formatNullableTime(info.UpdatedAt),
		LastHeartbeatAt: formatNullableTime(info.LastHeartbeatAt),
		PickedUpAt:      formatNullableTime(info.PickedUpAt),
		ParentTaskID:    info.ParentTaskId.Get(),
		ResourceDemand:  info.ResourceDemand.Get(),
	}
}

func taskDetailsFromSDK(info *managementv1.GetTaskDetailsResponse) *TaskDetails {
	return &TaskDetails{
		TaskID:           info.TaskId,
		Status:           string(info.Status),
		QueueName:        info.QueueName,
		ProjectID:        info.ProjectId,
		WarehouseID:      info.WarehouseId,
		Attempt:          info.Attempt,
		Progress:         info.Progress,
		ScheduledFor:     formatTime(info.ScheduledFor),
		CreatedAt:        formatTime(info.CreatedAt),
		UpdatedAt:        formatNullableTime(info.UpdatedAt),
		LastHeartbeatAt:  formatNullableTime(info.LastHeartbeatAt),
		PickedUpAt:       formatNullableTime(info.PickedUpAt),
		ParentTaskID:     info.ParentTaskId.Get(),
		Entity:           taskEntityFromSDK(info.Entity),
		EntityName:       info.EntityName,
		ResourceDemand:   info.ResourceDemand.Get(),
		Attempts:         taskAttemptsFromSDK(info.Attempts),
		ExecutionDetails: info.ExecutionDetails,
		Message:          info.Message.Get(),
		TaskData:         info.TaskData,
	}
}

// followTaskPages follows a task listing until a page returns no items.
// Lakekeeper's task listings may return a trailing empty page whose
// next-page-token repeats the previous page's token, so that page ends the
// listing instead of being a repeated-token error. A repeated token with items
// still fails, since it would never make progress.
func followTaskPages[T any](op string, fetch func(token string) (items []T, next string, err error)) ([]T, error) {
	all := []T{}
	seen := map[string]bool{}
	token := ""
	for {
		items, next, err := fetch(token)
		if err != nil {
			return nil, err
		}
		all = append(all, items...)
		if len(items) == 0 || next == "" {
			return all, nil
		}
		if seen[next] {
			return nil, &Error{err: fmt.Errorf("%s: repeated page token", op)}
		}
		seen[next] = true
		token = next
	}
}

// ListWarehouseTasks returns every task of a warehouse that matches filter,
// following next-page-token to the end.
func (c *Client) ListWarehouseTasks(ctx context.Context, warehouseID string, filter TaskListFilter) ([]WarehouseTask, error) {
	entities, err := taskEntityFiltersToSDK(filter.Entities)
	if err != nil {
		return nil, err
	}
	return followTaskPages("list warehouse tasks", func(token string) ([]WarehouseTask, string, error) {
		req := newListTasksRequest(filter, entities, token)
		page, resp, err := c.sdk.TasksAPI.ListTasks(ctx, warehouseID).ListTasksRequest(*req).Execute()
		if err != nil {
			return nil, "", wrapGenErr("list warehouse tasks", resp, err)
		}
		tasks := make([]WarehouseTask, 0, len(page.GetTasks()))
		for i := range page.GetTasks() {
			tasks = append(tasks, *warehouseTaskFromSDK(&page.GetTasks()[i]))
		}
		return tasks, page.GetNextPageToken(), nil
	})
}

// ListProjectTasks returns every project-level task that matches filter,
// following next-page-token to the end. Entity filters do not apply to
// project-level tasks and are ignored.
func (c *Client) ListProjectTasks(ctx context.Context, projectID string, filter TaskListFilter) ([]ProjectTask, error) {
	return followTaskPages("list project tasks", func(token string) ([]ProjectTask, string, error) {
		req := newListProjectTasksRequest(filter, token)
		page, resp, err := c.sdk.TasksAPI.ListProjectTasks(ctx).
			XProjectId(projectID).
			ListProjectTasksRequest(*req).
			Execute()
		if err != nil {
			return nil, "", wrapGenErr("list project tasks", resp, err)
		}
		tasks := make([]ProjectTask, 0, len(page.GetTasks()))
		for i := range page.GetTasks() {
			tasks = append(tasks, *projectTaskFromSDK(&page.GetTasks()[i]))
		}
		return tasks, page.GetNextPageToken(), nil
	})
}

// GetWarehouseTaskDetails returns a warehouse task's details. numAttempts
// caps the number of attempts returned; zero uses the server's default.
func (c *Client) GetWarehouseTaskDetails(ctx context.Context, warehouseID, taskID string, numAttempts int) (*TaskDetails, error) {
	req := c.sdk.TasksAPI.GetTaskDetails(ctx, warehouseID, taskID)
	if numAttempts > 0 {
		req = req.NumAttempts(int32(numAttempts))
	}
	info, resp, err := req.Execute()
	if err != nil {
		return nil, wrapGenErr("get warehouse task details", resp, err)
	}
	return taskDetailsFromSDK(info), nil
}

// GetProjectTaskDetails returns a project-level task's details. numAttempts
// caps the number of attempts returned; zero uses the server's default.
func (c *Client) GetProjectTaskDetails(ctx context.Context, projectID, taskID string, numAttempts int) (*TaskDetails, error) {
	req := c.sdk.TasksAPI.GetProjectTaskDetails(ctx, taskID).XProjectId(projectID)
	if numAttempts > 0 {
		req = req.NumAttempts(int32(numAttempts))
	}
	info, resp, err := req.Execute()
	if err != nil {
		return nil, wrapGenErr("get project task details", resp, err)
	}
	return taskDetailsFromSDK(&managementv1.GetTaskDetailsResponse{
		Attempt:          info.Attempt,
		CreatedAt:        info.CreatedAt,
		LastHeartbeatAt:  info.LastHeartbeatAt,
		ParentTaskId:     info.ParentTaskId,
		PickedUpAt:       info.PickedUpAt,
		Progress:         info.Progress,
		ProjectId:        info.ProjectId,
		QueueName:        info.QueueName,
		ResourceDemand:   info.ResourceDemand,
		ScheduledFor:     info.ScheduledFor,
		Status:           info.Status,
		TaskId:           info.TaskId,
		UpdatedAt:        info.UpdatedAt,
		Attempts:         info.Attempts,
		ExecutionDetails: info.ExecutionDetails,
		Message:          info.Message,
		TaskData:         info.TaskData,
	}), nil
}
