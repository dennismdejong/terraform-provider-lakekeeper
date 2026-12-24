package provider

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/lakekeeper/terraform-provider-lakekeeper/internal/provider/api"
)

var (
	_ datasource.DataSource              = &lakekeeperTaskDataSource{}
	_ datasource.DataSourceWithConfigure = &lakekeeperTaskDataSource{}
)

func init() { registerDataSource(NewLakekeeperTaskDataSource) }

// NewLakekeeperTaskDataSource reads the details of one task by its ID.
func NewLakekeeperTaskDataSource() datasource.DataSource {
	return &lakekeeperTaskDataSource{}
}

type lakekeeperTaskDataSource struct {
	client *api.Client
}

type lakekeeperTaskDataSourceModel struct {
	ID               types.String       `tfsdk:"id"`
	TaskID           types.String       `tfsdk:"task_id"`
	WarehouseID      types.String       `tfsdk:"warehouse_id"`
	ProjectID        types.String       `tfsdk:"project_id"`
	NumAttempts      types.Int64        `tfsdk:"num_attempts"`
	Status           types.String       `tfsdk:"status"`
	QueueName        types.String       `tfsdk:"queue_name"`
	Attempt          types.Int64        `tfsdk:"attempt"`
	Progress         types.Float64      `tfsdk:"progress"`
	ScheduledFor     types.String       `tfsdk:"scheduled_for"`
	CreatedAt        types.String       `tfsdk:"created_at"`
	UpdatedAt        types.String       `tfsdk:"updated_at"`
	LastHeartbeatAt  types.String       `tfsdk:"last_heartbeat_at"`
	PickedUpAt       types.String       `tfsdk:"picked_up_at"`
	ParentTaskID     types.String       `tfsdk:"parent_task_id"`
	ResourceDemand   types.Int64        `tfsdk:"resource_demand"`
	Message          types.String       `tfsdk:"message"`
	Entity           *taskEntityModel   `tfsdk:"entity"`
	EntityName       types.List         `tfsdk:"entity_name"`
	Attempts         []taskAttemptModel `tfsdk:"attempts"`
	ExecutionDetails types.String       `tfsdk:"execution_details"`
	TaskData         types.String       `tfsdk:"task_data"`
}

func (d *lakekeeperTaskDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_task"
}

func (d *lakekeeperTaskDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: `The ` + "`lakekeeper_task`" + ` data source reads the details of one task by its ID, including its attempts, execution details and task data.

Configure exactly one of ` + "`warehouse_id`" + ` (warehouse task endpoint) or ` + "`project_id`" + ` (project task endpoint). Warehouse task lookups also populate ` + "`warehouse_id`" + `, ` + "`entity`" + ` and ` + "`entity_name`" + `; project task lookups leave them null.

Task control (cancel, stop, run now) is out of scope for this provider; use the Lakekeeper API directly for those operations.

**Upstream API**: [Lakekeeper REST API docs](https://docs.lakekeeper.io/docs/nightly/api/management/#tag/tasks/operation/get_task_details) for warehouse tasks and [get_project_task_details](https://docs.lakekeeper.io/docs/nightly/api/management/#tag/tasks/operation/get_project_task_details) for project tasks.`,
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "The task ID.",
			},
			"task_id": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Task UUID to read.",
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
				},
			},
			"warehouse_id": schema.StringAttribute{
				Optional:            true,
				MarkdownDescription: "Warehouse UUID to look the task up in the warehouse task API. Configure exactly one of `warehouse_id` or `project_id`.",
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
					stringvalidator.ExactlyOneOf(path.MatchRoot("project_id")),
				},
			},
			"project_id": schema.StringAttribute{
				Optional:            true,
				Computed:            true,
				MarkdownDescription: "Project UUID to look the task up in the project task API. Configure exactly one of `warehouse_id` or `project_id`.",
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
				},
			},
			"num_attempts": schema.Int64Attribute{
				Optional:            true,
				MarkdownDescription: "Number of attempts to include in `attempts`. Unset uses the server's default of 5.",
			},
			"status": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Task status: `RUNNING`, `SCHEDULED`, `STOPPING`, `CANCELLED`, `SUCCESS`, or `FAILED`.",
			},
			"queue_name": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Name of the task queue, for example `tabular_purge` or `task_log_cleanup`.",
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
			"message": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Message reported by the task, if any.",
			},
			"entity":      taskEntitySchemaAttribute(),
			"entity_name": entityNameSchemaAttribute(),
			"attempts":    taskAttemptsSchemaAttribute(),
			"execution_details": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Execution details as a JSON object string, or null when absent.",
			},
			"task_data": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Task data as a JSON object string, or null when absent.",
			},
		},
	}
}

func (d *lakekeeperTaskDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, _ *datasource.ConfigureResponse) {
	if req.ProviderData != nil {
		d.client = req.ProviderData.(*LakekeeperDatasourceData).Client
	}
}

func (d *lakekeeperTaskDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var config lakekeeperTaskDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	hasWarehouse := !config.WarehouseID.IsNull() && !config.WarehouseID.IsUnknown()
	hasProject := !config.ProjectID.IsNull() && !config.ProjectID.IsUnknown()
	if hasWarehouse == hasProject {
		resp.Diagnostics.AddError("Invalid task lookup", "Configure exactly one of `warehouse_id` or `project_id`.")
		return
	}

	taskID := config.TaskID.ValueString()
	numAttempts := 0
	if !config.NumAttempts.IsNull() && !config.NumAttempts.IsUnknown() {
		numAttempts = int(config.NumAttempts.ValueInt64())
	}

	var details *api.TaskDetails
	var err error
	if hasWarehouse {
		details, err = d.client.GetWarehouseTaskDetails(ctx, config.WarehouseID.ValueString(), taskID, numAttempts)
	} else {
		details, err = d.client.GetProjectTaskDetails(ctx, config.ProjectID.ValueString(), taskID, numAttempts)
	}
	if err != nil {
		resp.Diagnostics.AddError("Lakekeeper API error occurred", fmt.Sprintf("Unable to read task %s, %v", taskID, err))
		return
	}

	state, diags := taskDetailsModelFromAPI(ctx, details)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	state.ID = types.StringValue(taskID)
	state.TaskID = config.TaskID
	state.NumAttempts = config.NumAttempts
	state.ProjectID = types.StringValue(details.ProjectID)
	if hasWarehouse {
		state.WarehouseID = types.StringValue(details.WarehouseID)
	} else {
		state.WarehouseID = types.StringNull()
		state.Entity = nil
		state.EntityName = types.ListNull(types.StringType)
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}
