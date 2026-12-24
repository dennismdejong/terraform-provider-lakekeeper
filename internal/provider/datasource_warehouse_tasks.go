package provider

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/lakekeeper/terraform-provider-lakekeeper/internal/provider/api"
)

var (
	_ datasource.DataSource              = &lakekeeperWarehouseTasksDataSource{}
	_ datasource.DataSourceWithConfigure = &lakekeeperWarehouseTasksDataSource{}
)

func init() { registerDataSource(NewLakekeeperWarehouseTasksDataSource) }

// NewLakekeeperWarehouseTasksDataSource lists the tasks of one warehouse.
func NewLakekeeperWarehouseTasksDataSource() datasource.DataSource {
	return &lakekeeperWarehouseTasksDataSource{}
}

type lakekeeperWarehouseTasksDataSource struct {
	client *api.Client
}

type lakekeeperWarehouseTasksDataSourceModel struct {
	WarehouseID   types.String            `tfsdk:"warehouse_id"`
	Status        []types.String          `tfsdk:"status"`
	QueueName     []types.String          `tfsdk:"queue_name"`
	CreatedAfter  types.String            `tfsdk:"created_after"`
	CreatedBefore types.String            `tfsdk:"created_before"`
	ParentTaskID  types.String            `tfsdk:"parent_task_id"`
	Entities      []taskEntityFilterModel `tfsdk:"entities"`
	Tasks         []warehouseTaskModel    `tfsdk:"tasks"`
}

func (d *lakekeeperWarehouseTasksDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_warehouse_tasks"
}

func (d *lakekeeperWarehouseTasksDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	attributes := taskFilterAttributes()
	attributes["warehouse_id"] = schema.StringAttribute{
		Required:            true,
		MarkdownDescription: "Warehouse UUID whose tasks to list.",
	}
	attributes["entities"] = schema.ListNestedAttribute{
		Optional:            true,
		MarkdownDescription: "Only return tasks operating on these entities. Omit to list tasks for every entity.",
		NestedObject: schema.NestedAttributeObject{
			Attributes: map[string]schema.Attribute{
				"type": schema.StringAttribute{
					Required:            true,
					MarkdownDescription: "Entity type: `table`, `view`, `generic-table`, or `warehouse`.",
					Validators: []validator.String{
						stringvalidator.OneOf(api.TaskEntityTypeTable, api.TaskEntityTypeView, api.TaskEntityTypeGenericTable, api.TaskEntityTypeWarehouse),
					},
				},
				"id": schema.StringAttribute{
					Optional:            true,
					MarkdownDescription: "Entity ID. Required for `table`, `view` and `generic-table`; omit for `warehouse`.",
				},
			},
		},
	}
	attributes["tasks"] = schema.ListNestedAttribute{
		Computed:            true,
		MarkdownDescription: "Tasks of the warehouse matching the filters, including active and historic tasks.",
		NestedObject: schema.NestedAttributeObject{
			Attributes: warehouseTaskSchemaAttributes(),
		},
	}
	resp.Schema = schema.Schema{
		MarkdownDescription: `The ` + "`lakekeeper_warehouse_tasks`" + ` data source lists the tasks of one warehouse, including active and historic tasks. The data source follows every page of the API.

Task control (cancel, stop, run now) is out of scope for this provider; use the Lakekeeper API directly for those operations.

**Upstream API**: [Lakekeeper REST API docs](https://docs.lakekeeper.io/docs/nightly/api/management/#tag/tasks/operation/list_tasks)`,
		Attributes: attributes,
	}
}

func (d *lakekeeperWarehouseTasksDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, _ *datasource.ConfigureResponse) {
	if req.ProviderData != nil {
		d.client = req.ProviderData.(*LakekeeperDatasourceData).Client
	}
}

func (d *lakekeeperWarehouseTasksDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var config lakekeeperWarehouseTasksDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	filter, err := taskFilterFromModel(config.Status, config.QueueName, config.CreatedAfter, config.CreatedBefore, config.ParentTaskID)
	if err != nil {
		resp.Diagnostics.AddError("Invalid filter", err.Error())
		return
	}
	entities, err := taskEntitiesFromModel(config.Entities)
	if err != nil {
		resp.Diagnostics.AddError("Invalid filter", err.Error())
		return
	}
	filter.Entities = entities

	warehouseID := config.WarehouseID.ValueString()
	tasks, err := d.client.ListWarehouseTasks(ctx, warehouseID, filter)
	if err != nil {
		resp.Diagnostics.AddError("Lakekeeper API error occurred", fmt.Sprintf("Unable to list tasks of warehouse %s, %v", warehouseID, err))
		return
	}

	state := lakekeeperWarehouseTasksDataSourceModel{
		WarehouseID:   config.WarehouseID,
		Status:        config.Status,
		QueueName:     config.QueueName,
		CreatedAfter:  config.CreatedAfter,
		CreatedBefore: config.CreatedBefore,
		ParentTaskID:  config.ParentTaskID,
		Entities:      config.Entities,
		Tasks:         make([]warehouseTaskModel, 0, len(tasks)),
	}
	for _, task := range tasks {
		model, diags := warehouseTaskModelFromAPI(ctx, task)
		resp.Diagnostics.Append(diags...)
		if resp.Diagnostics.HasError() {
			return
		}
		state.Tasks = append(state.Tasks, model)
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}
