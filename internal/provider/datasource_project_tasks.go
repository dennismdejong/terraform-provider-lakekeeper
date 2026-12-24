package provider

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/lakekeeper/terraform-provider-lakekeeper/internal/provider/api"
)

var (
	_ datasource.DataSource              = &lakekeeperProjectTasksDataSource{}
	_ datasource.DataSourceWithConfigure = &lakekeeperProjectTasksDataSource{}
)

func init() { registerDataSource(NewLakekeeperProjectTasksDataSource) }

// NewLakekeeperProjectTasksDataSource lists the project-level tasks of one
// project.
func NewLakekeeperProjectTasksDataSource() datasource.DataSource {
	return &lakekeeperProjectTasksDataSource{}
}

type lakekeeperProjectTasksDataSource struct {
	client *api.Client
}

type lakekeeperProjectTasksDataSourceModel struct {
	ProjectID     types.String       `tfsdk:"project_id"`
	Status        []types.String     `tfsdk:"status"`
	QueueName     []types.String     `tfsdk:"queue_name"`
	CreatedAfter  types.String       `tfsdk:"created_after"`
	CreatedBefore types.String       `tfsdk:"created_before"`
	ParentTaskID  types.String       `tfsdk:"parent_task_id"`
	Tasks         []projectTaskModel `tfsdk:"tasks"`
}

func (d *lakekeeperProjectTasksDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_project_tasks"
}

func (d *lakekeeperProjectTasksDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	attributes := taskFilterAttributes()
	attributes["project_id"] = schema.StringAttribute{
		Required:            true,
		MarkdownDescription: "Project UUID whose tasks to list.",
	}
	attributes["tasks"] = schema.ListNestedAttribute{
		Computed:            true,
		MarkdownDescription: "Project-level tasks matching the filters, including active and historic tasks.",
		NestedObject: schema.NestedAttributeObject{
			Attributes: projectTaskSchemaAttributes(),
		},
	}
	resp.Schema = schema.Schema{
		MarkdownDescription: `The ` + "`lakekeeper_project_tasks`" + ` data source lists the project-level tasks of one project and follows every page of the API.

Project tasks carry no warehouse ID or entity. Use ` + "`lakekeeper_warehouse_tasks`" + ` for warehouse tasks and ` + "`lakekeeper_task`" + ` to read a task's details and ` + "`task_data`" + `.

Task control (cancel, stop, run now) is out of scope for this provider; use the Lakekeeper API directly for those operations.

**Upstream API**: [Lakekeeper REST API docs](https://docs.lakekeeper.io/docs/nightly/api/management/#tag/tasks/operation/list_project_tasks)`,
		Attributes: attributes,
	}
}

func (d *lakekeeperProjectTasksDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, _ *datasource.ConfigureResponse) {
	if req.ProviderData != nil {
		d.client = req.ProviderData.(*LakekeeperDatasourceData).Client
	}
}

func (d *lakekeeperProjectTasksDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var config lakekeeperProjectTasksDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	filter, err := taskFilterFromModel(config.Status, config.QueueName, config.CreatedAfter, config.CreatedBefore, config.ParentTaskID)
	if err != nil {
		resp.Diagnostics.AddError("Invalid filter", err.Error())
		return
	}

	projectID := config.ProjectID.ValueString()
	tasks, err := d.client.ListProjectTasks(ctx, projectID, filter)
	if err != nil {
		resp.Diagnostics.AddError("Lakekeeper API error occurred", fmt.Sprintf("Unable to list tasks of project %s, %v", projectID, err))
		return
	}

	state := lakekeeperProjectTasksDataSourceModel{
		ProjectID:     config.ProjectID,
		Status:        config.Status,
		QueueName:     config.QueueName,
		CreatedAfter:  config.CreatedAfter,
		CreatedBefore: config.CreatedBefore,
		ParentTaskID:  config.ParentTaskID,
		Tasks:         make([]projectTaskModel, 0, len(tasks)),
	}
	for _, task := range tasks {
		state.Tasks = append(state.Tasks, projectTaskModelFromAPI(ctx, task))
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}
