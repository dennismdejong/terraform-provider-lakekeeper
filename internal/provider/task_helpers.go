package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hashicorp/terraform-plugin-framework-validators/listvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/lakekeeper/terraform-provider-lakekeeper/internal/provider/api"
)

// taskStatusValues are the task statuses the server accepts as list filters.
var taskStatusValues = []string{
	api.TaskStatusRunning,
	api.TaskStatusScheduled,
	api.TaskStatusStopping,
	api.TaskStatusCancelled,
	api.TaskStatusSuccess,
	api.TaskStatusFailed,
}

// taskFilterAttributes returns the schema attributes shared by the task list
// data sources.
func taskFilterAttributes() map[string]schema.Attribute {
	return map[string]schema.Attribute{
		"status": schema.ListAttribute{
			ElementType:         types.StringType,
			Optional:            true,
			MarkdownDescription: "Only return tasks with one of these statuses. Allowed values: `RUNNING`, `SCHEDULED`, `STOPPING`, `CANCELLED`, `SUCCESS`, `FAILED`.",
			Validators: []validator.List{
				listvalidator.ValueStringsAre(stringvalidator.OneOf(taskStatusValues...)),
			},
		},
		"queue_name": schema.ListAttribute{
			ElementType:         types.StringType,
			Optional:            true,
			MarkdownDescription: "Only return tasks from one of these queues, for example `tabular_purge` or `task_log_cleanup`.",
		},
		"created_after": schema.StringAttribute{
			Optional:            true,
			MarkdownDescription: "Only return tasks created after this timestamp, as an RFC 3339 timestamp such as `2026-01-02T03:04:05Z`.",
		},
		"created_before": schema.StringAttribute{
			Optional:            true,
			MarkdownDescription: "Only return tasks created before this timestamp, as an RFC 3339 timestamp such as `2026-01-02T03:04:05Z`.",
		},
		"parent_task_id": schema.StringAttribute{
			Optional:            true,
			MarkdownDescription: "Only return tasks whose parent task is this task ID.",
			Validators: []validator.String{
				stringvalidator.LengthAtLeast(1),
			},
		},
	}
}

// taskEntityFilterModel is one entity filter of a warehouse task listing.
type taskEntityFilterModel struct {
	Type types.String `tfsdk:"type"`
	ID   types.String `tfsdk:"id"`
}

// taskFilterFromModel builds an API task list filter from the configured data
// source attributes, validating statuses and RFC 3339 timestamps.
func taskFilterFromModel(status, queueName []types.String, createdAfter, createdBefore, parentTaskID types.String) (api.TaskListFilter, error) {
	filter := api.TaskListFilter{}
	for _, s := range status {
		v := s.ValueString()
		if !slices.Contains(taskStatusValues, v) {
			return api.TaskListFilter{}, fmt.Errorf("invalid status %q: allowed values are %s", v, strings.Join(taskStatusValues, ", "))
		}
		filter.Status = append(filter.Status, v)
	}
	for _, q := range queueName {
		if q.IsNull() || q.IsUnknown() {
			continue
		}
		filter.QueueNames = append(filter.QueueNames, q.ValueString())
	}
	if !createdAfter.IsNull() && !createdAfter.IsUnknown() && createdAfter.ValueString() != "" {
		v := createdAfter.ValueString()
		t, err := time.Parse(time.RFC3339, v)
		if err != nil {
			return api.TaskListFilter{}, fmt.Errorf("invalid created_after %q: must be RFC 3339", v)
		}
		utc := t.UTC()
		filter.CreatedAfter = &utc
	}
	if !createdBefore.IsNull() && !createdBefore.IsUnknown() && createdBefore.ValueString() != "" {
		v := createdBefore.ValueString()
		t, err := time.Parse(time.RFC3339, v)
		if err != nil {
			return api.TaskListFilter{}, fmt.Errorf("invalid created_before %q: must be RFC 3339", v)
		}
		utc := t.UTC()
		filter.CreatedBefore = &utc
	}
	if !parentTaskID.IsNull() && !parentTaskID.IsUnknown() {
		v := parentTaskID.ValueString()
		filter.ParentTaskID = &v
	}
	return filter, nil
}

// taskEntitiesFromModel converts configured entity filters to API entity
// filters. Table, view and generic-table entities require an ID; warehouse
// entities must not have one.
func taskEntitiesFromModel(entities []taskEntityFilterModel) ([]api.TaskEntity, error) {
	out := make([]api.TaskEntity, 0, len(entities))
	for i, e := range entities {
		typ := e.Type.ValueString()
		id := e.ID.ValueString()
		switch typ {
		case api.TaskEntityTypeTable, api.TaskEntityTypeView, api.TaskEntityTypeGenericTable:
			if id == "" {
				return nil, fmt.Errorf("entity filter %d: %s entity requires an id", i, typ)
			}
		case api.TaskEntityTypeWarehouse:
			if id != "" {
				return nil, fmt.Errorf("entity filter %d: warehouse entity must not have an id", i)
			}
		default:
			return nil, fmt.Errorf("entity filter %d: unknown entity type %q", i, typ)
		}
		out = append(out, api.TaskEntity{Type: typ, ID: id})
	}
	return out, nil
}

// jsonObjectString renders a JSON object map as a JSON string attribute. A nil
// map becomes null.
func jsonObjectString(v map[string]any) (types.String, error) {
	if v == nil {
		return types.StringNull(), nil
	}
	b, err := json.Marshal(v)
	if err != nil {
		return types.StringNull(), err
	}
	return types.StringValue(string(b)), nil
}

// taskEntityModel is the model of a task's entity.
type taskEntityModel struct {
	Type types.String `tfsdk:"type"`
	ID   types.String `tfsdk:"id"`
}

// taskAttemptModel is the model of one task attempt.
type taskAttemptModel struct {
	Attempt          types.Int64   `tfsdk:"attempt"`
	CreatedAt        types.String  `tfsdk:"created_at"`
	Duration         types.String  `tfsdk:"duration"`
	ExecutionDetails types.String  `tfsdk:"execution_details"`
	Message          types.String  `tfsdk:"message"`
	Progress         types.Float64 `tfsdk:"progress"`
	ResourceDemand   types.Int64   `tfsdk:"resource_demand"`
	ScheduledFor     types.String  `tfsdk:"scheduled_for"`
	StartedAt        types.String  `tfsdk:"started_at"`
	Status           types.String  `tfsdk:"status"`
}

// warehouseTaskModel is one task of a warehouse task listing.
type warehouseTaskModel struct {
	TaskID          types.String     `tfsdk:"task_id"`
	Status          types.String     `tfsdk:"status"`
	QueueName       types.String     `tfsdk:"queue_name"`
	ProjectID       types.String     `tfsdk:"project_id"`
	WarehouseID     types.String     `tfsdk:"warehouse_id"`
	Attempt         types.Int64      `tfsdk:"attempt"`
	Progress        types.Float64    `tfsdk:"progress"`
	ScheduledFor    types.String     `tfsdk:"scheduled_for"`
	CreatedAt       types.String     `tfsdk:"created_at"`
	UpdatedAt       types.String     `tfsdk:"updated_at"`
	LastHeartbeatAt types.String     `tfsdk:"last_heartbeat_at"`
	PickedUpAt      types.String     `tfsdk:"picked_up_at"`
	ParentTaskID    types.String     `tfsdk:"parent_task_id"`
	Entity          *taskEntityModel `tfsdk:"entity"`
	EntityName      types.List       `tfsdk:"entity_name"`
	ResourceDemand  types.Int64      `tfsdk:"resource_demand"`
}

// projectTaskModel is one task of a project task listing. Project tasks carry
// no warehouse ID or entity.
type projectTaskModel struct {
	TaskID          types.String  `tfsdk:"task_id"`
	Status          types.String  `tfsdk:"status"`
	QueueName       types.String  `tfsdk:"queue_name"`
	ProjectID       types.String  `tfsdk:"project_id"`
	Attempt         types.Int64   `tfsdk:"attempt"`
	Progress        types.Float64 `tfsdk:"progress"`
	ScheduledFor    types.String  `tfsdk:"scheduled_for"`
	CreatedAt       types.String  `tfsdk:"created_at"`
	UpdatedAt       types.String  `tfsdk:"updated_at"`
	LastHeartbeatAt types.String  `tfsdk:"last_heartbeat_at"`
	PickedUpAt      types.String  `tfsdk:"picked_up_at"`
	ParentTaskID    types.String  `tfsdk:"parent_task_id"`
	ResourceDemand  types.Int64   `tfsdk:"resource_demand"`
}

// taskEntitySchemaAttribute is the computed schema of a task's entity.
func taskEntitySchemaAttribute() schema.SingleNestedAttribute {
	return schema.SingleNestedAttribute{
		Computed:            true,
		MarkdownDescription: "The entity the task operates on, when the task is bound to a table, view or generic table.",
		Attributes: map[string]schema.Attribute{
			"type": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Entity type: `table`, `view` or `generic-table`.",
			},
			"id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Entity ID.",
			},
		},
	}
}

// entityNameSchemaAttribute is the computed schema of a task's entity name.
func entityNameSchemaAttribute() schema.ListAttribute {
	return schema.ListAttribute{
		ElementType:         types.StringType,
		Computed:            true,
		MarkdownDescription: "Namespace levels and name of the entity the task operates on. Null when the task is not bound to an entity or the listing does not include entities.",
	}
}

// taskAttemptSchemaAttributes returns the nested attributes of a task attempt.
func taskAttemptSchemaAttributes() map[string]schema.Attribute {
	return map[string]schema.Attribute{
		"attempt": schema.Int64Attribute{
			Computed:            true,
			MarkdownDescription: "Attempt number.",
		},
		"created_at": schema.StringAttribute{
			Computed:            true,
			MarkdownDescription: "When the attempt was created, in RFC 3339 format.",
		},
		"duration": schema.StringAttribute{
			Computed:            true,
			MarkdownDescription: "Duration of the attempt as an ISO 8601 duration, if it finished.",
		},
		"execution_details": schema.StringAttribute{
			Computed:            true,
			MarkdownDescription: "Execution details of the attempt as a JSON object string, or null when absent.",
		},
		"message": schema.StringAttribute{
			Computed:            true,
			MarkdownDescription: "Message reported by the attempt, if any.",
		},
		"progress": schema.Float64Attribute{
			Computed:            true,
			MarkdownDescription: "Progress fraction from 0 to 1.",
		},
		"resource_demand": schema.Int64Attribute{
			Computed:            true,
			MarkdownDescription: "Resource demand reported by the attempt, if any.",
		},
		"scheduled_for": schema.StringAttribute{
			Computed:            true,
			MarkdownDescription: "When the attempt was scheduled, in RFC 3339 format.",
		},
		"started_at": schema.StringAttribute{
			Computed:            true,
			MarkdownDescription: "When the attempt started, in RFC 3339 format, if it started.",
		},
		"status": schema.StringAttribute{
			Computed:            true,
			MarkdownDescription: "Attempt status.",
		},
	}
}

// taskAttemptsSchemaAttribute is the computed schema of a task's attempts.
func taskAttemptsSchemaAttribute() schema.ListNestedAttribute {
	return schema.ListNestedAttribute{
		Computed:            true,
		MarkdownDescription: "Attempts of the task, up to the requested `num_attempts`.",
		NestedObject: schema.NestedAttributeObject{
			Attributes: taskAttemptSchemaAttributes(),
		},
	}
}

// taskListCommonSchemaAttributes returns the nested attributes shared by
// warehouse and project task listings.
func taskListCommonSchemaAttributes() map[string]schema.Attribute {
	return map[string]schema.Attribute{
		"task_id": schema.StringAttribute{
			Computed:            true,
			MarkdownDescription: "Task ID. Use it with `lakekeeper_task` to read the task's details.",
		},
		"status": schema.StringAttribute{
			Computed:            true,
			MarkdownDescription: "Task status: `RUNNING`, `SCHEDULED`, `STOPPING`, `CANCELLED`, `SUCCESS`, or `FAILED`.",
		},
		"queue_name": schema.StringAttribute{
			Computed:            true,
			MarkdownDescription: "Name of the task queue, for example `tabular_purge` or `task_log_cleanup`.",
		},
		"project_id": schema.StringAttribute{
			Computed:            true,
			MarkdownDescription: "Project UUID the task belongs to.",
		},
		"attempt": schema.Int64Attribute{
			Computed:            true,
			MarkdownDescription: "Current attempt number.",
		},
		"progress": schema.Float64Attribute{
			Computed:            true,
			MarkdownDescription: "Progress fraction from 0 to 1.",
		},
		"scheduled_for": schema.StringAttribute{
			Computed:            true,
			MarkdownDescription: "When the task was scheduled, in RFC 3339 format.",
		},
		"created_at": schema.StringAttribute{
			Computed:            true,
			MarkdownDescription: "When the task was created, in RFC 3339 format.",
		},
		"updated_at": schema.StringAttribute{
			Computed:            true,
			MarkdownDescription: "When the task was last updated, in RFC 3339 format, if known.",
		},
		"last_heartbeat_at": schema.StringAttribute{
			Computed:            true,
			MarkdownDescription: "When a worker last reported the task as alive, in RFC 3339 format, if known.",
		},
		"picked_up_at": schema.StringAttribute{
			Computed:            true,
			MarkdownDescription: "When a worker picked up the task, in RFC 3339 format, if known.",
		},
		"parent_task_id": schema.StringAttribute{
			Computed:            true,
			MarkdownDescription: "Parent task ID, if this task was scheduled by another task.",
		},
		"resource_demand": schema.Int64Attribute{
			Computed:            true,
			MarkdownDescription: "Resource demand reported by the task, if any.",
		},
	}
}

// warehouseTaskSchemaAttributes returns the nested attributes of a warehouse
// task listing entry.
func warehouseTaskSchemaAttributes() map[string]schema.Attribute {
	attrs := taskListCommonSchemaAttributes()
	attrs["warehouse_id"] = schema.StringAttribute{
		Computed:            true,
		MarkdownDescription: "Warehouse UUID the task belongs to.",
	}
	attrs["entity"] = taskEntitySchemaAttribute()
	attrs["entity_name"] = entityNameSchemaAttribute()
	return attrs
}

// projectTaskSchemaAttributes returns the nested attributes of a project task
// listing entry.
func projectTaskSchemaAttributes() map[string]schema.Attribute {
	return taskListCommonSchemaAttributes()
}

// float32ToFloat64 converts a float32 to the shortest float64 decimal
// representation of that float32. A direct conversion exposes binary noise
// (float32(0.1) becomes 0.10000000149011612), while the API reports progress
// as float32 and users expect 0.1.
func float32ToFloat64(v float32) float64 {
	f, err := strconv.ParseFloat(strconv.FormatFloat(float64(v), 'g', -1, 32), 64)
	if err != nil {
		return float64(v)
	}
	return f
}

func taskEntityModelFromAPI(e *api.TaskEntity) *taskEntityModel {
	if e == nil {
		return nil
	}
	return &taskEntityModel{
		Type: types.StringValue(e.Type),
		ID:   types.StringValue(e.ID),
	}
}

func taskAttemptModelFromAPI(a api.TaskAttempt) (taskAttemptModel, diag.Diagnostics) {
	var diags diag.Diagnostics
	executionDetails, err := jsonObjectString(a.ExecutionDetails)
	if err != nil {
		diags.AddError("Unable to encode execution details", err.Error())
	}
	return taskAttemptModel{
		Attempt:          types.Int64Value(int64(a.Attempt)),
		CreatedAt:        types.StringValue(a.CreatedAt),
		Duration:         types.StringPointerValue(a.Duration),
		ExecutionDetails: executionDetails,
		Message:          types.StringPointerValue(a.Message),
		Progress:         types.Float64Value(float32ToFloat64(a.Progress)),
		ResourceDemand:   types.Int64PointerValue(a.ResourceDemand),
		ScheduledFor:     types.StringValue(a.ScheduledFor),
		StartedAt:        types.StringPointerValue(a.StartedAt),
		Status:           types.StringValue(a.Status),
	}, diags
}

// warehouseTaskModelFromAPI converts a warehouse task listing entry.
func warehouseTaskModelFromAPI(ctx context.Context, t api.WarehouseTask) (warehouseTaskModel, diag.Diagnostics) {
	var diags diag.Diagnostics
	entityName, nameDiags := types.ListValueFrom(ctx, types.StringType, t.EntityName)
	diags.Append(nameDiags...)
	return warehouseTaskModel{
		TaskID:          types.StringValue(t.TaskID),
		Status:          types.StringValue(t.Status),
		QueueName:       types.StringValue(t.QueueName),
		ProjectID:       types.StringValue(t.ProjectID),
		WarehouseID:     types.StringValue(t.WarehouseID),
		Attempt:         types.Int64Value(int64(t.Attempt)),
		Progress:        types.Float64Value(float32ToFloat64(t.Progress)),
		ScheduledFor:    types.StringValue(t.ScheduledFor),
		CreatedAt:       types.StringValue(t.CreatedAt),
		UpdatedAt:       types.StringPointerValue(t.UpdatedAt),
		LastHeartbeatAt: types.StringPointerValue(t.LastHeartbeatAt),
		PickedUpAt:      types.StringPointerValue(t.PickedUpAt),
		ParentTaskID:    types.StringPointerValue(t.ParentTaskID),
		Entity:          taskEntityModelFromAPI(t.Entity),
		EntityName:      entityName,
		ResourceDemand:  types.Int64PointerValue(t.ResourceDemand),
	}, diags
}

// projectTaskModelFromAPI converts a project task listing entry.
func projectTaskModelFromAPI(_ context.Context, t api.ProjectTask) projectTaskModel {
	return projectTaskModel{
		TaskID:          types.StringValue(t.TaskID),
		Status:          types.StringValue(t.Status),
		QueueName:       types.StringValue(t.QueueName),
		ProjectID:       types.StringValue(t.ProjectID),
		Attempt:         types.Int64Value(int64(t.Attempt)),
		Progress:        types.Float64Value(float32ToFloat64(t.Progress)),
		ScheduledFor:    types.StringValue(t.ScheduledFor),
		CreatedAt:       types.StringValue(t.CreatedAt),
		UpdatedAt:       types.StringPointerValue(t.UpdatedAt),
		LastHeartbeatAt: types.StringPointerValue(t.LastHeartbeatAt),
		PickedUpAt:      types.StringPointerValue(t.PickedUpAt),
		ParentTaskID:    types.StringPointerValue(t.ParentTaskID),
		ResourceDemand:  types.Int64PointerValue(t.ResourceDemand),
	}
}

// taskDetailsModelFromAPI converts task details into the task data source
// model. Configuration attributes are filled by the caller.
func taskDetailsModelFromAPI(ctx context.Context, d *api.TaskDetails) (lakekeeperTaskDataSourceModel, diag.Diagnostics) {
	var diags diag.Diagnostics
	entityName, nameDiags := types.ListValueFrom(ctx, types.StringType, d.EntityName)
	diags.Append(nameDiags...)
	executionDetails, err := jsonObjectString(d.ExecutionDetails)
	if err != nil {
		diags.AddError("Unable to encode execution details", err.Error())
	}
	taskData, err := jsonObjectString(d.TaskData)
	if err != nil {
		diags.AddError("Unable to encode task data", err.Error())
	}
	attempts := make([]taskAttemptModel, 0, len(d.Attempts))
	for _, a := range d.Attempts {
		m, attemptDiags := taskAttemptModelFromAPI(a)
		diags.Append(attemptDiags...)
		attempts = append(attempts, m)
	}
	warehouseID := types.StringNull()
	if d.WarehouseID != "" {
		warehouseID = types.StringValue(d.WarehouseID)
	}
	return lakekeeperTaskDataSourceModel{
		ID:               types.StringValue(d.TaskID),
		TaskID:           types.StringValue(d.TaskID),
		WarehouseID:      warehouseID,
		ProjectID:        types.StringValue(d.ProjectID),
		Status:           types.StringValue(d.Status),
		QueueName:        types.StringValue(d.QueueName),
		Attempt:          types.Int64Value(int64(d.Attempt)),
		Progress:         types.Float64Value(float32ToFloat64(d.Progress)),
		ScheduledFor:     types.StringValue(d.ScheduledFor),
		CreatedAt:        types.StringValue(d.CreatedAt),
		UpdatedAt:        types.StringPointerValue(d.UpdatedAt),
		LastHeartbeatAt:  types.StringPointerValue(d.LastHeartbeatAt),
		PickedUpAt:       types.StringPointerValue(d.PickedUpAt),
		ParentTaskID:     types.StringPointerValue(d.ParentTaskID),
		ResourceDemand:   types.Int64PointerValue(d.ResourceDemand),
		Message:          types.StringPointerValue(d.Message),
		Entity:           taskEntityModelFromAPI(d.Entity),
		EntityName:       entityName,
		Attempts:         attempts,
		ExecutionDetails: executionDetails,
		TaskData:         taskData,
	}, diags
}
