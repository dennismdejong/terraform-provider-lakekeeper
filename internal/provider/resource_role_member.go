package provider

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/lakekeeper/terraform-provider-lakekeeper/internal/provider/api"
)

// Ensure provider defined types fully satisfy framework interfaces.
var (
	_ resource.Resource                   = &lakekeeperRoleMemberResource{}
	_ resource.ResourceWithConfigure      = &lakekeeperRoleMemberResource{}
	_ resource.ResourceWithImportState    = &lakekeeperRoleMemberResource{}
	_ resource.ResourceWithValidateConfig = &lakekeeperRoleMemberResource{}
)

// lakekeeperRoleMemberResourceModel describes one direct role membership.
type lakekeeperRoleMemberResourceModel struct {
	ID         types.String `tfsdk:"id"`
	ProjectID  types.String `tfsdk:"project_id"`
	RoleID     types.String `tfsdk:"role_id"`
	MemberType types.String `tfsdk:"member_type"`
	MemberID   types.String `tfsdk:"member_id"`
}

func init() {
	registerResource(NewLakekeeperRoleMemberResource)
}

// NewLakekeeperRoleMemberResource returns the lakekeeper_role_member resource.
func NewLakekeeperRoleMemberResource() resource.Resource {
	return &lakekeeperRoleMemberResource{}
}

type lakekeeperRoleMemberResource struct {
	client *api.Client
}

func (r *lakekeeperRoleMemberResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_role_member"
}

func (r *lakekeeperRoleMemberResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "The `lakekeeper_role_member` resource manages one direct membership of a user or role in a role.\n\n" +
			"A membership makes the user or role a member of the role, so the member inherits the role's grants. " +
			"Assignment vs membership: an assignment grants permissions on a scope object to a user or role, while a membership makes a user or role a member of a role. " +
			"Manage membership with this resource and grant permissions with the assignment resources.\n\n" +
			"Every request is scoped to `project_id`: reads and writes address that project explicitly, and the role and member must belong to it.\n\n" +
			"Create fails if the member is already a direct member of the role. Bring an existing membership under Terraform with `terraform import` first, using the ID `{{project_id}}/{{role_id}}/{{member_type}}/{{member_id}}`.\n\n" +
			"**Upstream API**: [Lakekeeper REST API docs](https://docs.lakekeeper.io/docs/nightly/api/management/#tag/role/operation/add_role_members), " +
			"[remove_role_member](https://docs.lakekeeper.io/docs/nightly/api/management/#tag/role/operation/remove_role_member), " +
			"[list_role_members](https://docs.lakekeeper.io/docs/nightly/api/management/#tag/role/operation/list_role_members)",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				MarkdownDescription: "The internal ID of this resource, in the form `{{project_id}}/{{role_id}}/{{member_type}}/{{member_id}}`.",
				Computed:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"project_id": schema.StringAttribute{
				MarkdownDescription: "The ID of the project the role belongs to. Every membership request addresses this project explicitly. Changing it replaces the membership.",
				Required:            true,
				Validators: []validator.String{
					uuidValidator,
				},
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"role_id": schema.StringAttribute{
				MarkdownDescription: "The ID of the role the member belongs to. Changing it replaces the membership.",
				Required:            true,
				Validators: []validator.String{
					uuidValidator,
				},
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"member_type": schema.StringAttribute{
				MarkdownDescription: fmt.Sprintf("The kind of direct member: `%s` or `%s`. Changing it replaces the membership.", api.RoleMemberTypeUser, api.RoleMemberTypeRole),
				Required:            true,
				Validators: []validator.String{
					stringvalidator.OneOf(api.RoleMemberTypeUser, api.RoleMemberTypeRole),
				},
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"member_id": schema.StringAttribute{
				MarkdownDescription: "The ID of the member. A `user` member ID is in the form `<idp>~<subject>`, with at most 127 bytes after `~` and no control characters; the subject may contain `/`. A `role` member ID is a UUID. Changing it replaces the membership.",
				Required:            true,
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
				},
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
		},
	}
}

func (r *lakekeeperRoleMemberResource) Configure(_ context.Context, req resource.ConfigureRequest, _ *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	r.client = req.ProviderData.(*LakekeeperResourceData).Client
}

func (r *lakekeeperRoleMemberResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var config lakekeeperRoleMemberResourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if config.MemberType.IsNull() || config.MemberType.IsUnknown() || config.MemberID.IsNull() || config.MemberID.IsUnknown() {
		return
	}
	if err := validateRoleMemberID(config.MemberType.ValueString(), config.MemberID.ValueString()); err != nil {
		resp.Diagnostics.AddAttributeError(path.Root("member_id"), "Invalid role member ID", err.Error())
	}
}

func (r *lakekeeperRoleMemberResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan lakekeeperRoleMemberResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	projectID := plan.ProjectID.ValueString()
	roleID := plan.RoleID.ValueString()
	memberType := plan.MemberType.ValueString()
	memberID := plan.MemberID.ValueString()

	// ValidateConfig skips unknown values; revalidate the resolved pair before
	// any state write or API call.
	if err := validateRoleMemberID(memberType, memberID); err != nil {
		resp.Diagnostics.AddAttributeError(path.Root("member_id"), "Invalid role member ID", err.Error())
		return
	}

	existing, err := r.findMember(ctx, projectID, roleID, memberType, memberID)
	if err != nil {
		addRoleMemberAPIError(&resp.Diagnostics, "list role members", roleID, projectID, err)
		return
	}
	id := buildRoleMemberID(projectID, roleID, memberType, memberID)
	if existing != nil {
		resp.Diagnostics.AddError(
			"The role member already exists",
			fmt.Sprintf("The %s %q is already a direct member of role %s in project %s. To manage it with Terraform, import it first: terraform import <resource address> %q",
				memberType, memberID, roleID, projectID, id),
		)
		return
	}

	// Store the ID before writing so a lost response still leaves the membership
	// tracked; a failed add keeps this pre-write state.
	resp.State.Raw = req.Plan.Raw.Copy()
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), id)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.client.AddRoleMember(ctx, projectID, roleID, api.RoleMemberRef{Type: memberType, ID: memberID}); err != nil {
		addRoleMemberAPIError(&resp.Diagnostics, "add role member", roleID, projectID, err)
		return
	}
}

func (r *lakekeeperRoleMemberResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state lakekeeperRoleMemberResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	projectID := state.ProjectID.ValueString()
	roleID := state.RoleID.ValueString()
	existing, err := r.findMember(ctx, projectID, roleID, state.MemberType.ValueString(), state.MemberID.ValueString())
	if err != nil {
		gone, checkErr := roleGone(ctx, r.client, roleID, err)
		if checkErr != nil {
			addRoleMemberAPIError(&resp.Diagnostics, "confirm role deletion", roleID, projectID, roleDeletionCheckError(err, checkErr))
			return
		}
		if gone {
			resp.State.RemoveResource(ctx)
			return
		}
		addRoleMemberAPIError(&resp.Diagnostics, "list role members", roleID, projectID, err)
		return
	}
	if existing == nil {
		resp.State.RemoveResource(ctx)
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *lakekeeperRoleMemberResource) Update(_ context.Context, _ resource.UpdateRequest, resp *resource.UpdateResponse) {
	resp.Diagnostics.AddError(
		"Role membership updates require replacement",
		"All attributes of lakekeeper_role_member force replacement, so role membership updates are not supported in place.",
	)
}

func (r *lakekeeperRoleMemberResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state lakekeeperRoleMemberResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	projectID := state.ProjectID.ValueString()
	roleID := state.RoleID.ValueString()
	err := r.client.RemoveRoleMember(ctx, projectID, roleID, state.MemberType.ValueString(), state.MemberID.ValueString())
	if err != nil {
		gone, checkErr := roleGone(ctx, r.client, roleID, err)
		if checkErr != nil {
			addRoleMemberAPIError(&resp.Diagnostics, "confirm role deletion", roleID, projectID, roleDeletionCheckError(err, checkErr))
			return
		}
		if !gone {
			addRoleMemberAPIError(&resp.Diagnostics, "remove role member", roleID, projectID, err)
			return
		}
	}
	resp.State.RemoveResource(ctx)
}

func (r *lakekeeperRoleMemberResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	projectID, roleID, memberType, memberID, err := parseRoleMemberID(req.ID)
	if err != nil {
		resp.Diagnostics.AddError("Invalid import ID", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("project_id"), projectID)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("role_id"), roleID)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("member_type"), memberType)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("member_id"), memberID)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), req.ID)...)
}

// findMember looks up one direct member of a role in a project. It requests the
// server-side type filter and also matches (Type, ID) client-side, so a server
// ignoring the filter cannot match another principal. Only direct membership
// is queried.
func (r *lakekeeperRoleMemberResource) findMember(ctx context.Context, projectID, roleID, memberType, memberID string) (*api.RoleMember, error) {
	members, err := collectPages("list role members", func(pageToken *string) ([]api.RoleMember, *string, error) {
		page, err := r.client.ListRoleMembers(ctx, projectID, roleID, api.RoleMemberListOptions{
			Type:      &memberType,
			PageToken: pageToken,
		})
		if err != nil {
			return nil, nil, err
		}
		return page.Members, page.NextPageToken, nil
	})
	if err != nil {
		return nil, err
	}
	for i := range members {
		if members[i].Type == memberType && members[i].ID == memberID {
			return &members[i], nil
		}
	}
	return nil, nil
}

// addRoleMemberAPIError reports a failed role membership API operation with
// the operation, role and project context.
func addRoleMemberAPIError(diags *diag.Diagnostics, op, roleID, projectID string, err error) {
	diags.AddError(
		"Lakekeeper API error occurred",
		fmt.Sprintf("Unable to %s for role %s in project %s, %v", op, roleID, projectID, err),
	)
}

// roleDeletionCheckError combines the original membership error with the
// failed role existence check so the diagnostic preserves both causes.
func roleDeletionCheckError(err, checkErr error) error {
	return fmt.Errorf("%w; role existence check failed: %v", err, checkErr)
}
