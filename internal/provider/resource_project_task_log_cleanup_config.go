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
	_ resource.Resource                = &lakekeeperProjectTaskLogCleanupConfigResource{}
	_ resource.ResourceWithConfigure   = &lakekeeperProjectTaskLogCleanupConfigResource{}
	_ resource.ResourceWithImportState = &lakekeeperProjectTaskLogCleanupConfigResource{}
)

func init() {
	registerResource(NewLakekeeperProjectTaskLogCleanupConfigResource)
}

// NewLakekeeperProjectTaskLogCleanupConfigResource is a helper function to
// simplify the provider implementation.
func NewLakekeeperProjectTaskLogCleanupConfigResource() resource.Resource {
	return &lakekeeperProjectTaskLogCleanupConfigResource{}
}

// lakekeeperProjectTaskLogCleanupConfigResource manages the task_log_cleanup
// task queue configuration of a project.
type lakekeeperProjectTaskLogCleanupConfigResource struct {
	client *api.Client
}

// projectTaskLogCleanupConfigResourceModel describes the resource data model.
type projectTaskLogCleanupConfigResourceModel struct {
	ID                           types.String `tfsdk:"id"`
	ProjectID                    types.String `tfsdk:"project_id"`
	MaxSecondsSinceLastHeartbeat types.Int64  `tfsdk:"max_seconds_since_last_heartbeat"`
	CleanupPeriod                types.String `tfsdk:"cleanup_period"`
	RetentionPeriod              types.String `tfsdk:"retention_period"`
}

func (r *lakekeeperProjectTaskLogCleanupConfigResource) Metadata(ctx context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_project_task_log_cleanup_config"
}

func (r *lakekeeperProjectTaskLogCleanupConfigResource) Schema(ctx context.Context, req resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: `The ` + "`lakekeeper_project_task_log_cleanup_config`" + ` resource manages the ` + "`task_log_cleanup`" + ` task queue configuration of one project in Lakekeeper.

The configuration is per project and shared by all instances of the task. Setting it replaces the stored configuration; unset attributes stay unset, so the project keeps inheriting the server defaults (a cleanup period of one day and a retention period of 90 days).

Changing ` + "`project_id`" + ` replaces the resource and leaves the previous project's configuration untouched. **Destroying this resource only removes it from Terraform state and does not reset or clear the configuration on the server.**

Reading the configuration returns 200 with unset fields when the project has no stored configuration, so the project inherits the server defaults. A 404 with error type ` + "`QueueNotFound`" + ` means the server does not register or enable the ` + "`task_log_cleanup`" + ` queue: the refresh fails and keeps the resource in state. A 404 of another type means the project is gone and removes the resource from Terraform state so a later apply can configure it again.

**Upstream API**: [Lakekeeper REST API docs](https://docs.lakekeeper.io/docs/nightly/api/management/#tag/tasks/operation/set_project_task_queue_config_task_log_cleanup)`,

		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				MarkdownDescription: "The ID of this resource, in the form `{{project_id}}`.",
				Computed:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"project_id": schema.StringAttribute{
				MarkdownDescription: "Project UUID.",
				Required:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"max_seconds_since_last_heartbeat": schema.Int64Attribute{
				MarkdownDescription: "Maximum seconds since the last heartbeat before a running task is considered stuck. Unset inherits the server default.",
				Optional:            true,
			},
			"cleanup_period": schema.StringAttribute{
				MarkdownDescription: "ISO 8601 duration between cleanup runs, for example `P1D`. Unset inherits the server default (one day).",
				Optional:            true,
			},
			"retention_period": schema.StringAttribute{
				MarkdownDescription: "ISO 8601 duration to retain task logs, for example `P90D`. Unset inherits the server default (90 days).",
				Optional:            true,
			},
		},
	}
}

// Configure adds the provider configured client to the resource.
func (r *lakekeeperProjectTaskLogCleanupConfigResource) Configure(ctx context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	// Prevent panic if the provider has not been configured.
	if req.ProviderData == nil {
		return
	}

	resourceData := req.ProviderData.(*LakekeeperResourceData)
	r.client = resourceData.Client
}

// Create sets the queue configuration on a project and adds the resource to
// the Terraform state.
func (r *lakekeeperProjectTaskLogCleanupConfigResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan projectTaskLogCleanupConfigResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	projectID := plan.ProjectID.ValueString()
	if err := r.client.SetTaskLogCleanupConfig(ctx, projectID, taskLogCleanupConfigFromModel(plan)); err != nil {
		resp.Diagnostics.AddError("Lakekeeper API error occurred", fmt.Sprintf(
			"Unable to set task_log_cleanup task queue config for project %s, %v", projectID, err))
		return
	}

	cfg, err := r.client.GetTaskLogCleanupConfig(ctx, projectID)
	if err != nil {
		resp.Diagnostics.AddError("Lakekeeper API error occurred", fmt.Sprintf(
			"Unable to read task_log_cleanup task queue config for project %s, %v", projectID, err))
		return
	}

	r.setState(ctx, &resp.State, projectID, cfg, &resp.Diagnostics)

	tflog.Debug(ctx, "set project task_log_cleanup queue config", map[string]any{
		"project_id": projectID,
	})
}

// Read refreshes the queue configuration from Lakekeeper. A 404 with error
// type QueueNotFound means the server does not register or enable the queue,
// which fails the refresh and keeps the resource in state. Any other 404 means
// the parent project is gone, so the resource is removed from state and a
// later apply can configure it again.
func (r *lakekeeperProjectTaskLogCleanupConfigResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state projectTaskLogCleanupConfigResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	projectID := state.ID.ValueString()
	if projectID == "" {
		resp.Diagnostics.AddError("Invalid resource ID", "The resource ID is empty; expected the project ID.")
		return
	}

	cfg, err := r.client.GetTaskLogCleanupConfig(ctx, projectID)
	if err != nil {
		if api.IsNotFound(err) && !api.IsQueueNotFound(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Lakekeeper API error occurred", fmt.Sprintf(
			"Unable to read task_log_cleanup task queue config for project %s, %v", projectID, err))
		return
	}

	r.setState(ctx, &resp.State, projectID, cfg, &resp.Diagnostics)
}

// Update sets the queue configuration to its planned value.
func (r *lakekeeperProjectTaskLogCleanupConfigResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan projectTaskLogCleanupConfigResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	projectID := plan.ID.ValueString()
	if projectID == "" {
		projectID = plan.ProjectID.ValueString()
	}

	if err := r.client.SetTaskLogCleanupConfig(ctx, projectID, taskLogCleanupConfigFromModel(plan)); err != nil {
		resp.Diagnostics.AddError("Lakekeeper API error occurred", fmt.Sprintf(
			"Unable to set task_log_cleanup task queue config for project %s, %v", projectID, err))
		return
	}

	cfg, err := r.client.GetTaskLogCleanupConfig(ctx, projectID)
	if err != nil {
		resp.Diagnostics.AddError("Lakekeeper API error occurred", fmt.Sprintf(
			"Unable to read task_log_cleanup task queue config for project %s, %v", projectID, err))
		return
	}

	r.setState(ctx, &resp.State, projectID, cfg, &resp.Diagnostics)
}

// Delete removes the resource from the Terraform state. It deliberately does
// not change the queue configuration on the server: destroying Terraform must
// not reset the project's queue configuration.
func (r *lakekeeperProjectTaskLogCleanupConfigResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state projectTaskLogCleanupConfigResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Debug(ctx, "removing project task_log_cleanup queue config resource from state without changing the server", map[string]any{
		"id": state.ID.ValueString(),
	})

	resp.State.RemoveResource(ctx)
}

// ImportState imports the resource into the Terraform state. The import ID is
// the project ID.
func (r *lakekeeperProjectTaskLogCleanupConfigResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	if req.ID == "" {
		resp.Diagnostics.AddError("Invalid import ID format", "The import ID must be the project ID.")
		return
	}

	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

// taskLogCleanupConfigFromModel converts a resource model to an API queue
// configuration. An unset attribute leaves the field nil so the project keeps
// inheriting the server default.
func taskLogCleanupConfigFromModel(m projectTaskLogCleanupConfigResourceModel) api.TaskLogCleanupConfig {
	cfg := api.TaskLogCleanupConfig{}
	if !m.MaxSecondsSinceLastHeartbeat.IsNull() && !m.MaxSecondsSinceLastHeartbeat.IsUnknown() {
		heartbeat := m.MaxSecondsSinceLastHeartbeat.ValueInt64()
		cfg.MaxSecondsSinceLastHeartbeat = &heartbeat
	}
	if !m.CleanupPeriod.IsNull() && !m.CleanupPeriod.IsUnknown() {
		cleanupPeriod := m.CleanupPeriod.ValueString()
		cfg.CleanupPeriod = &cleanupPeriod
	}
	if !m.RetentionPeriod.IsNull() && !m.RetentionPeriod.IsUnknown() {
		retentionPeriod := m.RetentionPeriod.ValueString()
		cfg.RetentionPeriod = &retentionPeriod
	}
	return cfg
}

// setState writes the queue configuration and identifiers to state.
func (r *lakekeeperProjectTaskLogCleanupConfigResource) setState(ctx context.Context, state *tfsdk.State, projectID string, cfg *api.TaskLogCleanupConfig, diags *diag.Diagnostics) {
	heartbeat := types.Int64Null()
	cleanupPeriod := types.StringNull()
	retentionPeriod := types.StringNull()
	if cfg != nil {
		heartbeat = types.Int64PointerValue(cfg.MaxSecondsSinceLastHeartbeat)
		cleanupPeriod = types.StringPointerValue(cfg.CleanupPeriod)
		retentionPeriod = types.StringPointerValue(cfg.RetentionPeriod)
	}
	diags.Append(state.Set(ctx, projectTaskLogCleanupConfigResourceModel{
		ID:                           types.StringValue(projectID),
		ProjectID:                    types.StringValue(projectID),
		MaxSecondsSinceLastHeartbeat: heartbeat,
		CleanupPeriod:                cleanupPeriod,
		RetentionPeriod:              retentionPeriod,
	})...)
}
