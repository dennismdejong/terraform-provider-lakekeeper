package provider

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
	"github.com/lakekeeper/terraform-provider-lakekeeper/internal/provider/api"
)

// Ensure provider defined types fully satisfy framework interfaces
var (
	_ resource.Resource                = &lakekeeperRoleResource{}
	_ resource.ResourceWithConfigure   = &lakekeeperRoleResource{}
	_ resource.ResourceWithImportState = &lakekeeperRoleResource{}
)

type LakekeeperRoleResourceModel struct {
	ID          types.String `tfsdk:"id"`
	RoleID      types.String `tfsdk:"role_id"`
	ProjectID   types.String `tfsdk:"project_id"`
	Name        types.String `tfsdk:"name"`
	Description types.String `tfsdk:"description"`

	Ident      types.String `tfsdk:"ident"`
	ProviderID types.String `tfsdk:"provider_id"`
	SourceID   types.String `tfsdk:"source_id"`

	SourceSystem *lakekeeperRoleSourceSystemModel `tfsdk:"source_system"`

	CreatedAt types.String `tfsdk:"created_at"`
	UpdatedAt types.String `tfsdk:"updated_at"`
}

// lakekeeperRoleSourceSystemModel is the optional source_system block.
type lakekeeperRoleSourceSystemModel struct {
	ProviderID types.String `tfsdk:"provider_id"`
	SourceID   types.String `tfsdk:"source_id"`
}

func init() {
	registerResource(NewLakekeeperRoleResource)
}

// NewLakekeeperRoleResource is a helper function to simplify the provider implementation.
func NewLakekeeperRoleResource() resource.Resource {
	return &lakekeeperRoleResource{}
}

func (r *lakekeeperRoleResource) Metadata(ctx context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_role"
}

// lakekeeperRoleResource defines the resource implementation.
type lakekeeperRoleResource struct {
	client *api.Client
}

func (r *lakekeeperRoleResource) Schema(ctx context.Context, req resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: fmt.Sprintf(`The ` + "`lakekeeper_role`" + ` resource allows to manage the lifecycle of a lakekeeper role.

**Upstream API**: [Lakekeeper REST API docs](https://docs.lakekeeper.io/docs/nightly/api/management/#tag/role)`),

		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				MarkdownDescription: "The ID of the role. in the form `{{project_id}}/{{role_id}}`",
				Computed:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"role_id": schema.StringAttribute{
				MarkdownDescription: `The internal ID of the role.`,
				Computed:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"project_id": schema.StringAttribute{
				MarkdownDescription: `The ID of the project the role belongs to. Changing it replaces the role.`,
				Required:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"name": schema.StringAttribute{
				MarkdownDescription: "The name of the role.",
				Required:            true,
			},
			"description": schema.StringAttribute{
				MarkdownDescription: "The description of the role.",
				Optional:            true,
			},
			"ident": schema.StringAttribute{
				MarkdownDescription: "The role's identifier in the form `<provider>~<source_id>` from the server's role metadata (a server actual). In the default source system the provider is `lakekeeper` and the source ID is the role ID.\n\n" +
					"**Upstream API**: [get_role](https://docs.lakekeeper.io/docs/nightly/api/management/#tag/role/operation/get_role), " +
					"[get_role_metadata](https://docs.lakekeeper.io/docs/nightly/api/management/#tag/role/operation/get_role_metadata)",
				Computed: true,
			},
			"provider_id": schema.StringAttribute{
				MarkdownDescription: "The ID of the source-system provider that owns the role, from the server's role metadata (a server actual). Defaults to `lakekeeper` in the default source system.\n\n" +
					"**Upstream API**: [get_role](https://docs.lakekeeper.io/docs/nightly/api/management/#tag/role/operation/get_role), " +
					"[get_role_metadata](https://docs.lakekeeper.io/docs/nightly/api/management/#tag/role/operation/get_role_metadata)",
				Computed: true,
			},
			"source_id": schema.StringAttribute{
				MarkdownDescription: "The role's ID within its source system, from the server's role metadata (a server actual). Defaults to the role ID in the default source system.\n\n" +
					"**Upstream API**: [get_role](https://docs.lakekeeper.io/docs/nightly/api/management/#tag/role/operation/get_role), " +
					"[get_role_metadata](https://docs.lakekeeper.io/docs/nightly/api/management/#tag/role/operation/get_role_metadata)",
				Computed: true,
			},
			"source_system": schema.SingleNestedAttribute{
				MarkdownDescription: "The role's source system to manage. When this block is present, Terraform manages both fields: it sends both on create and replaces both fields through the source-system API when the planned pair differs from the server's actual `provider_id` and `source_id`. " +
					"Lakekeeper replaces both fields together, so omitting or removing the block stops managing the source system without resetting it; the server keeps its current values. " +
					"The PUT is skipped when the block matches the server's actual values, including a block added after import, where the block is null. " +
					"Roles managed by the provider or system are rejected by the API; the rejection is reported as an error and the computed actuals remain. " +
					"Removing the block leaves the computed `ident`, `provider_id`, and `source_id` actuals in state.\n\n" +
					"**Upstream API**: [create_role](https://docs.lakekeeper.io/docs/nightly/api/management/#tag/role/operation/create_role), " +
					"[update_role](https://docs.lakekeeper.io/docs/nightly/api/management/#tag/role/operation/update_role), " +
					"[get_role_metadata](https://docs.lakekeeper.io/docs/nightly/api/management/#tag/role/operation/get_role_metadata), " +
					"[update_role_source_system](https://docs.lakekeeper.io/docs/nightly/api/management/#tag/role/operation/update_role_source_system)",
				Optional: true,
				Attributes: map[string]schema.Attribute{
					"provider_id": schema.StringAttribute{
						MarkdownDescription: "The ID of the source-system provider that should own the role, such as `lakekeeper` or an OIDC provider. Required and non-empty when `source_system` is configured.",
						Required:            true,
						Validators: []validator.String{
							stringvalidator.LengthAtLeast(1),
						},
					},
					"source_id": schema.StringAttribute{
						MarkdownDescription: "The role's ID within its source system. Required and non-empty when `source_system` is configured.",
						Required:            true,
						Validators: []validator.String{
							stringvalidator.LengthAtLeast(1),
						},
					},
				},
			},
			"created_at": schema.StringAttribute{
				MarkdownDescription: "When the role has been created.",
				Computed:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"updated_at": schema.StringAttribute{
				MarkdownDescription: "When the role has last been modified.",
				Computed:            true,
			},
		},
	}
}

// Configure adds the provider configured client to the resource.
func (r *lakekeeperRoleResource) Configure(ctx context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	// Prevent panic if the provider has not been configured.
	if req.ProviderData == nil {
		return
	}

	resourceData := req.ProviderData.(*LakekeeperResourceData)
	r.client = resourceData.Client
}

// applyRoleToResourceState copies a role's fields into the resource state. It
// leaves SourceSystem untouched.
func applyRoleToResourceState(state *LakekeeperRoleResourceModel, role *api.Role) {
	state.ID = types.StringValue(fmt.Sprintf("%s/%s", role.ProjectID, role.ID))
	state.RoleID = types.StringValue(role.ID)
	state.ProjectID = types.StringValue(role.ProjectID)
	state.Name = types.StringValue(role.Name)
	state.Description = types.StringPointerValue(role.Description)
	state.Ident = types.StringValue(role.Ident)
	state.ProviderID = types.StringValue(role.ProviderID)
	state.SourceID = types.StringValue(role.SourceID)
	state.CreatedAt = types.StringValue(role.CreatedAt)
	state.UpdatedAt = types.StringPointerValue(role.UpdatedAt)
}

// Create creates a new upstream resources and adds it into the Terraform state.
func (r *lakekeeperRoleResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var state LakekeeperRoleResourceModel

	// Read Terraform plan data into the model
	resp.Diagnostics.Append(req.Plan.Get(ctx, &state)...)

	if resp.Diagnostics.HasError() {
		return
	}

	roleReq := api.RoleRequest{
		Name:        state.Name.ValueString(),
		Description: state.Description.ValueStringPointer(),
	}
	if state.SourceSystem != nil {
		roleReq.ProviderID = state.SourceSystem.ProviderID.ValueStringPointer()
		roleReq.SourceID = state.SourceSystem.SourceID.ValueStringPointer()
	}

	role, err := r.client.CreateRole(ctx, state.ProjectID.ValueString(), roleReq)
	if err != nil {
		resp.Diagnostics.AddError("Lakekeeper API error occurred", fmt.Sprintf("Unable to create role, %v", err))
		return
	}

	applyRoleToResourceState(&state, role)

	// Log the creation of the resource
	tflog.Debug(ctx, "created a role", map[string]any{
		"name": state.Name.ValueString(), "id": state.ID.ValueString(),
	})

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// Read refreshes the Terraform state with the latest data.
func (r *lakekeeperRoleResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state LakekeeperRoleResourceModel

	// Read Terraform plan data into the model
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)

	if resp.Diagnostics.HasError() {
		return
	}

	projectID, roleID, err := splitInternalID(state.ID)
	if err != nil {
		resp.Diagnostics.AddError("Invalid resource ID", err.Error())
		return
	}

	role, err := r.client.GetRole(ctx, projectID, roleID)
	if err != nil {
		if api.IsNotFound(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Lakekeeper API error occurred", fmt.Sprintf("Unable to read role %s in project %s, %v", roleID, projectID, err))
		return
	}

	applyRoleToResourceState(&state, role)
	if state.SourceSystem != nil {
		state.SourceSystem = &lakekeeperRoleSourceSystemModel{
			ProviderID: types.StringValue(role.ProviderID),
			SourceID:   types.StringValue(role.SourceID),
		}
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// Updates updates the resource in-place.
func (r *lakekeeperRoleResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var state LakekeeperRoleResourceModel
	var plan LakekeeperRoleResourceModel

	// Read Terraform state data into the model
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)

	// Read Terraform plan data into the model
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)

	if resp.Diagnostics.HasError() {
		return
	}

	if state.ID.IsNull() || state.ID.IsUnknown() || state.ID.ValueString() == "" {
		resp.Diagnostics.AddError("Incorrect resource definition", "Resource was requested to perform an in-place upgrade with a null ID.")
		return
	}

	projectID, roleID, err := splitInternalID(state.ID)
	if err != nil {
		resp.Diagnostics.AddError("Invalid resource ID", err.Error())
		return
	}

	var actualRole *api.Role
	if !plan.Name.Equal(state.Name) || !plan.Description.Equal(state.Description) {
		role, err := r.client.UpdateRole(ctx, projectID, roleID, api.RoleRequest{
			Name:        plan.Name.ValueString(),
			Description: plan.Description.ValueStringPointer(),
		})
		if err != nil {
			resp.Diagnostics.AddError("Lakekeeper API error occurred", fmt.Sprintf("Unable to update role %s in project %s, %v", roleID, projectID, err))
			return
		}
		actualRole = role
	}

	actualProviderID := state.ProviderID.ValueString()
	actualSourceID := state.SourceID.ValueString()
	if actualRole != nil {
		actualProviderID = actualRole.ProviderID
		actualSourceID = actualRole.SourceID
	}

	if plan.SourceSystem != nil {
		providerID := plan.SourceSystem.ProviderID.ValueString()
		sourceID := plan.SourceSystem.SourceID.ValueString()
		if providerID != actualProviderID || sourceID != actualSourceID {
			role, err := r.client.UpdateRoleSourceSystem(ctx, projectID, roleID, api.RoleSourceSystemRequest{
				ProviderID: providerID,
				SourceID:   sourceID,
			})
			if err != nil {
				resp.Diagnostics.AddError("Lakekeeper API error occurred", fmt.Sprintf("Unable to update role source system for role %s in project %s, %v", roleID, projectID, err))
				return
			}
			actualRole = role
		}
	}

	if actualRole != nil {
		applyRoleToResourceState(&state, actualRole)
	}
	if plan.SourceSystem != nil {
		state.SourceSystem = &lakekeeperRoleSourceSystemModel{
			ProviderID: plan.SourceSystem.ProviderID,
			SourceID:   plan.SourceSystem.SourceID,
		}
	} else {
		state.SourceSystem = nil
	}

	// Log the modification of the resource
	tflog.Debug(ctx, "updated a role", map[string]any{
		"name": state.Name.ValueString(), "id": state.ID.ValueString(),
	})

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// Deletes removes the resource.
func (r *lakekeeperRoleResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state LakekeeperRoleResourceModel

	// Read Terraform plan data into the model
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)

	if resp.Diagnostics.HasError() {
		return
	}

	projectID, roleID, err := splitInternalID(state.ID)
	if err != nil {
		resp.Diagnostics.AddError("Invalid resource ID", err.Error())
		return
	}

	err = r.client.DeleteRole(ctx, projectID, roleID)
	if err != nil && !api.IsNotFound(err) {
		resp.Diagnostics.AddError("Lakekeeper API error occurred", fmt.Sprintf("Unable to delete role %s in project %s, %v", roleID, projectID, err))
		return
	}

	resp.State.RemoveResource(ctx)
}

// ImportState imports the resource into the Terraform state.
func (r *lakekeeperRoleResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	// Expected format: "project_id/role_id"
	projectID, roleID, err := splitInternalID(types.StringValue(req.ID))
	if err != nil {
		resp.Diagnostics.AddError(
			"Invalid import ID format",
			err.Error(),
		)
		return
	}

	resp.State.SetAttribute(ctx, path.Root("project_id"), projectID)
	resp.State.SetAttribute(ctx, path.Root("role_id"), roleID)

	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}
