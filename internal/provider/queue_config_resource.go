package provider

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
	"github.com/lakekeeper/terraform-provider-lakekeeper/internal/provider/api"
)

// Ensure provider defined types fully satisfy framework interfaces
var (
	_ resource.Resource                = &warehouseQueueConfigResource{}
	_ resource.ResourceWithConfigure   = &warehouseQueueConfigResource{}
	_ resource.ResourceWithImportState = &warehouseQueueConfigResource{}
)

// warehouseQueueConfigKind declares one warehouse task queue configuration
// resource. The resources differ only in their type name, the queue they
// configure and the API calls that read and write the configuration.
type warehouseQueueConfigKind struct {
	typeName          string // e.g. "warehouse_soft_deletion_config"
	queueName         string // e.g. "soft_deletion", as listed in server info
	upstreamOperation string // e.g. "set_task_queue_config_soft_deletion"
	get               func(context.Context, *api.Client, string) (*api.WarehouseQueueConfig, error)
	set               func(context.Context, *api.Client, string, api.WarehouseQueueConfig) error
}

// newWarehouseQueueConfigResource builds the resource for one
// warehouseQueueConfigKind.
func newWarehouseQueueConfigResource(kind warehouseQueueConfigKind) resource.Resource {
	return &warehouseQueueConfigResource{kind: kind}
}

// warehouseQueueConfigResource manages one task queue configuration of a
// warehouse without managing the warehouse itself.
type warehouseQueueConfigResource struct {
	client *api.Client
	kind   warehouseQueueConfigKind
}

// warehouseQueueConfigResourceModel describes the resource data model.
type warehouseQueueConfigResourceModel struct {
	ID                           types.String `tfsdk:"id"`
	WarehouseID                  types.String `tfsdk:"warehouse_id"`
	MaxSecondsSinceLastHeartbeat types.Int64  `tfsdk:"max_seconds_since_last_heartbeat"`
}

func (r *warehouseQueueConfigResource) Metadata(ctx context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_" + r.kind.typeName
}

func (r *warehouseQueueConfigResource) Schema(ctx context.Context, req resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: fmt.Sprintf(`The `+"`lakekeeper_%s`"+` resource manages the `+"`%s`"+` task queue configuration of one warehouse in Lakekeeper.

The queue configuration is not part of the warehouse object and has its own endpoint. The provider always sends `+"`queue-config`"+` as `+"`{}`"+`.

Changing `+"`warehouse_id`"+` replaces the resource: it does not change the previous warehouse's queue configuration, which stays as it was. **Destroying this resource only removes it from Terraform state and does not reset or clear the configuration on the server.**

Reading the configuration returns 200 with `+"`max_seconds_since_last_heartbeat`"+` unset when the queue has no stored configuration on the warehouse, so the warehouse inherits the server default. A 404 with error type `+"`QueueNotFound`"+` means the server does not register or enable the `+"`%[2]s`"+` queue: the refresh fails and keeps the resource in state. A 404 of another type means the warehouse is gone and removes the resource from Terraform state so a later apply can configure it again.

**Upstream API**: [Lakekeeper REST API docs](https://docs.lakekeeper.io/docs/nightly/api/management/#tag/tasks/operation/%s)`,
			r.kind.typeName, r.kind.queueName, r.kind.upstreamOperation),

		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				MarkdownDescription: "The ID of this resource, in the form `{{warehouse_id}}`.",
				Computed:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"warehouse_id": schema.StringAttribute{
				MarkdownDescription: fmt.Sprintf("The ID of the warehouse whose `%s` task queue configuration this resource manages.", r.kind.queueName),
				Required:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"max_seconds_since_last_heartbeat": schema.Int64Attribute{
				MarkdownDescription: "Maximum seconds since the last heartbeat before a running task is considered stuck. Unset inherits the server default.",
				Optional:            true,
			},
		},
	}
}

// Configure adds the provider configured client to the resource.
func (r *warehouseQueueConfigResource) Configure(ctx context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	// Prevent panic if the provider has not been configured.
	if req.ProviderData == nil {
		return
	}

	resourceData := req.ProviderData.(*LakekeeperResourceData)
	r.client = resourceData.Client
}

// Create sets the queue configuration on a warehouse and adds the resource to
// the Terraform state.
func (r *warehouseQueueConfigResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan warehouseQueueConfigResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	warehouseID := plan.WarehouseID.ValueString()
	if err := r.kind.set(ctx, r.client, warehouseID, warehouseQueueConfigFromModel(plan)); err != nil {
		resp.Diagnostics.AddError("Lakekeeper API error occurred", fmt.Sprintf(
			"Unable to set %s task queue config for warehouse %s, %v", r.kind.queueName, warehouseID, err))
		return
	}

	cfg, err := r.kind.get(ctx, r.client, warehouseID)
	if err != nil {
		resp.Diagnostics.AddError("Lakekeeper API error occurred", fmt.Sprintf(
			"Unable to read %s task queue config for warehouse %s, %v", r.kind.queueName, warehouseID, err))
		return
	}

	r.setState(ctx, &resp.State, warehouseID, cfg, &resp.Diagnostics)

	tflog.Debug(ctx, "set task queue config", map[string]any{
		"warehouse_id": warehouseID,
		"queue_name":   r.kind.queueName,
	})
}

// Read refreshes the queue configuration from Lakekeeper. A 404 with error
// type QueueNotFound means the server does not register or enable the queue,
// which fails the refresh and keeps the resource in state. Any other 404 means
// the parent warehouse is gone, so the resource is removed from state and a
// later apply can configure the queue again.
func (r *warehouseQueueConfigResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state warehouseQueueConfigResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	warehouseID := state.ID.ValueString()
	if warehouseID == "" {
		resp.Diagnostics.AddError("Invalid resource ID", "The resource ID is empty; expected the warehouse ID.")
		return
	}

	cfg, err := r.kind.get(ctx, r.client, warehouseID)
	if err != nil {
		if api.IsNotFound(err) && !api.IsQueueNotFound(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Lakekeeper API error occurred", fmt.Sprintf(
			"Unable to read %s task queue config for warehouse %s, %v", r.kind.queueName, warehouseID, err))
		return
	}

	r.setState(ctx, &resp.State, warehouseID, cfg, &resp.Diagnostics)
}

// Update sets the queue configuration to its planned value.
func (r *warehouseQueueConfigResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan warehouseQueueConfigResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	warehouseID := plan.ID.ValueString()
	if warehouseID == "" {
		warehouseID = plan.WarehouseID.ValueString()
	}

	if err := r.kind.set(ctx, r.client, warehouseID, warehouseQueueConfigFromModel(plan)); err != nil {
		resp.Diagnostics.AddError("Lakekeeper API error occurred", fmt.Sprintf(
			"Unable to set %s task queue config for warehouse %s, %v", r.kind.queueName, warehouseID, err))
		return
	}

	cfg, err := r.kind.get(ctx, r.client, warehouseID)
	if err != nil {
		resp.Diagnostics.AddError("Lakekeeper API error occurred", fmt.Sprintf(
			"Unable to read %s task queue config for warehouse %s, %v", r.kind.queueName, warehouseID, err))
		return
	}

	r.setState(ctx, &resp.State, warehouseID, cfg, &resp.Diagnostics)
}

// Delete removes the resource from the Terraform state. It deliberately does
// not change the queue configuration on the server: destroying Terraform must
// not reset the warehouse's queue configuration.
func (r *warehouseQueueConfigResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state warehouseQueueConfigResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Debug(ctx, "removing task queue config resource from state without changing the server", map[string]any{
		"id":         state.ID.ValueString(),
		"queue_name": r.kind.queueName,
	})

	resp.State.RemoveResource(ctx)
}

// ImportState imports the resource into the Terraform state. The import ID is
// the warehouse ID.
func (r *warehouseQueueConfigResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	if req.ID == "" {
		resp.Diagnostics.AddError("Invalid import ID format", "The import ID must be the warehouse ID.")
		return
	}

	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

// warehouseQueueConfigFromModel converts a resource model to an API queue
// configuration. An unset attribute leaves the field nil so the server keeps
// inheriting its default.
func warehouseQueueConfigFromModel(m warehouseQueueConfigResourceModel) api.WarehouseQueueConfig {
	cfg := api.WarehouseQueueConfig{}
	if !m.MaxSecondsSinceLastHeartbeat.IsNull() && !m.MaxSecondsSinceLastHeartbeat.IsUnknown() {
		heartbeat := m.MaxSecondsSinceLastHeartbeat.ValueInt64()
		cfg.MaxSecondsSinceLastHeartbeat = &heartbeat
	}
	return cfg
}

// setState writes the queue configuration and identifiers to state.
func (r *warehouseQueueConfigResource) setState(ctx context.Context, state *tfsdk.State, warehouseID string, cfg *api.WarehouseQueueConfig, diags *diag.Diagnostics) {
	heartbeat := types.Int64Null()
	if cfg != nil {
		heartbeat = types.Int64PointerValue(cfg.MaxSecondsSinceLastHeartbeat)
	}
	diags.Append(state.Set(ctx, warehouseQueueConfigResourceModel{
		ID:                           types.StringValue(warehouseID),
		WarehouseID:                  types.StringValue(warehouseID),
		MaxSecondsSinceLastHeartbeat: heartbeat,
	})...)
}
