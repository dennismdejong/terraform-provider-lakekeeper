package provider

import (
	"cmp"
	"context"
	"fmt"
	"slices"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/lakekeeper/terraform-provider-lakekeeper/internal/provider/api"
)

// Ensure the implementation satisfies the expected interfaces.
var (
	_ datasource.DataSource              = &lakekeeperRoleMembersDataSource{}
	_ datasource.DataSourceWithConfigure = &lakekeeperRoleMembersDataSource{}
)

func init() { registerDataSource(NewLakekeeperRoleMembersDataSource) }

// NewLakekeeperRoleMembersDataSource lists a role's members in a project.
func NewLakekeeperRoleMembersDataSource() datasource.DataSource {
	return &lakekeeperRoleMembersDataSource{}
}

// lakekeeperRoleMembersDataSource is the data source implementation.
type lakekeeperRoleMembersDataSource struct {
	client *api.Client
}

// lakekeeperRoleMembersDataSourceModel describes the data source data model.
type lakekeeperRoleMembersDataSourceModel struct {
	ProjectID  types.String                     `tfsdk:"project_id"`
	RoleID     types.String                     `tfsdk:"role_id"`
	Transitive types.Bool                       `tfsdk:"transitive"`
	MemberType types.String                     `tfsdk:"member_type"`
	Members    []lakekeeperRoleMembersItemModel `tfsdk:"members"`
}

// lakekeeperRoleMembersItemModel describes one member of a role.
type lakekeeperRoleMembersItemModel struct {
	Type     types.String `tfsdk:"type"`
	ID       types.String `tfsdk:"id"`
	Name     types.String `tfsdk:"name"`
	Email    types.String `tfsdk:"email"`
	UserType types.String `tfsdk:"user_type"`
	Ident    types.String `tfsdk:"ident"`
}

func (d *lakekeeperRoleMembersDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_role_members"
}

func (d *lakekeeperRoleMembersDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "The `lakekeeper_role_members` data source lists the members of a role in a project. " +
			"By default it lists direct members of `role_id` in `project_id`; set `transitive = true` to list transitive members too. " +
			"Results are sorted by `type` then `id`.\n\n" +
			"A membership makes a user or role a member of the role, so the member inherits the role's grants. " +
			"Assignment vs membership: an assignment grants permissions on a scope object to a user or role, while a membership makes a user or role a member of a role. " +
			"Manage membership with `lakekeeper_role_member` and list it here.\n\n" +
			"Every request is scoped to `project_id`: the list addresses that project explicitly and only lists members of the requested role. " +
			"Use `member_type` to list only users or only roles; results of another kind are dropped client-side.\n\n" +
			"Nullability: an unprovisioned user has null `name`, `email` and `user_type`; a role has null `email` and `user_type` and a non-null `ident`; users have a null `ident`. " +
			"An absent optional value is null, never an empty string.\n\n" +
			"`transitive = true` requires catalog-managed role assignments. " +
			"With an authorizer such as OpenFGA, which does not support transitive role membership, Lakekeeper answers HTTP 501 and this data source reports an error instead of an empty list; retry with `transitive = false`.\n\n" +
			"**Upstream API**: [Lakekeeper REST API docs](https://docs.lakekeeper.io/docs/nightly/api/management/#tag/role/operation/list_role_members), " +
			"[list_role_transitive_members](https://docs.lakekeeper.io/docs/nightly/api/management/#tag/role/operation/list_role_transitive_members)",
		Attributes: map[string]schema.Attribute{
			"project_id": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "The ID of the project the role belongs to. Every request addresses this project explicitly.",
				Validators: []validator.String{
					uuidValidator,
				},
			},
			"role_id": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "The ID of the role whose members are listed.",
				Validators: []validator.String{
					uuidValidator,
				},
			},
			"transitive": schema.BoolAttribute{
				Optional: true,
				Computed: true,
				MarkdownDescription: "Whether to list transitive members (members of member roles as well). " +
					"Defaults to `false` when omitted; null or unknown also means direct. " +
					"`transitive = true` requires catalog-managed role assignments; OpenFGA does not support it and Lakekeeper answers HTTP 501, which surfaces as an error.",
			},
			"member_type": schema.StringAttribute{
				Optional: true,
				MarkdownDescription: fmt.Sprintf("List only members of this kind: `%s` or `%s`. Results not matching the requested kind are dropped client-side.",
					api.RoleMemberTypeUser, api.RoleMemberTypeRole),
				Validators: []validator.String{
					stringvalidator.OneOf(api.RoleMemberTypeUser, api.RoleMemberTypeRole),
				},
			},
			"members": schema.ListNestedAttribute{
				Computed: true,
				MarkdownDescription: "Members of the role, sorted by `type` then `id`. " +
					"An empty list when the role has no members, never null; absent optional fields are null.",
				NestedObject: schema.NestedAttributeObject{Attributes: map[string]schema.Attribute{
					"type": schema.StringAttribute{
						Computed:            true,
						MarkdownDescription: fmt.Sprintf("Member kind: `%s` or `%s`.", api.RoleMemberTypeUser, api.RoleMemberTypeRole),
					},
					"id": schema.StringAttribute{
						Computed:            true,
						MarkdownDescription: "Member ID: a user ID in the form `<idp>~<subject>`, or a role UUID.",
					},
					"name": schema.StringAttribute{
						Computed:            true,
						MarkdownDescription: "Display name; null for an unprovisioned user.",
					},
					"email": schema.StringAttribute{
						Computed:            true,
						MarkdownDescription: "Email address. Users only; null if unknown or for a role.",
					},
					"user_type": schema.StringAttribute{
						Computed: true,
						MarkdownDescription: fmt.Sprintf("User kind: `%s` or `%s`. Users only; null if the user is unprovisioned or for a role.",
							api.UserTypeHuman, api.UserTypeApplication),
					},
					"ident": schema.StringAttribute{
						Computed:            true,
						MarkdownDescription: "Role identifier in the form `<provider>~<source_id>`. Roles only; null for a user.",
					},
				}},
			},
		},
	}
}

func (d *lakekeeperRoleMembersDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, _ *datasource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	datasource := req.ProviderData.(*LakekeeperDatasourceData)
	d.client = datasource.Client
}

func (d *lakekeeperRoleMembersDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var state lakekeeperRoleMembersDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	projectID := state.ProjectID.ValueString()
	if !isUUID(projectID) {
		resp.Diagnostics.AddError("Invalid project_id", "project_id must be a UUID")
		return
	}
	roleID := state.RoleID.ValueString()
	if !isUUID(roleID) {
		resp.Diagnostics.AddError("Invalid role_id", "role_id must be a UUID")
		return
	}

	transitive := !state.Transitive.IsNull() && !state.Transitive.IsUnknown() && state.Transitive.ValueBool()

	var memberType *string
	if !state.MemberType.IsNull() && !state.MemberType.IsUnknown() {
		mt := state.MemberType.ValueString()
		memberType = &mt
	}

	op := "list role members"
	if transitive {
		op = "list transitive role members"
	}
	members, err := collectPages(op, func(pageToken *string) ([]api.RoleMember, *string, error) {
		opts := api.RoleMemberListOptions{Type: memberType, PageToken: pageToken}
		var page *api.RoleMemberListResult
		var err error
		if transitive {
			page, err = d.client.ListRoleTransitiveMembers(ctx, projectID, roleID, opts)
		} else {
			page, err = d.client.ListRoleMembers(ctx, projectID, roleID, opts)
		}
		if err != nil {
			return nil, nil, err
		}
		return page.Members, page.NextPageToken, nil
	})
	if err != nil {
		if !addTransitiveUnsupportedError(&resp.Diagnostics, err, transitive) {
			resp.Diagnostics.AddError(
				"Lakekeeper API error occurred",
				fmt.Sprintf("Unable to list members of role %s in project %s: %v", roleID, projectID, err),
			)
		}
		return
	}

	state.Members = make([]lakekeeperRoleMembersItemModel, 0, len(members))
	for _, m := range members {
		if memberType != nil && m.Type != *memberType {
			continue
		}
		state.Members = append(state.Members, lakekeeperRoleMembersItemModel{
			Type:     types.StringValue(m.Type),
			ID:       types.StringValue(m.ID),
			Name:     roleMembersNullableString(m.Name),
			Email:    roleMembersNullableString(m.Email),
			UserType: roleMembersNullableString(m.UserType),
			Ident:    roleMembersNullableString(m.Ident),
		})
	}
	slices.SortFunc(state.Members, func(a, b lakekeeperRoleMembersItemModel) int {
		return cmp.Or(
			cmp.Compare(a.Type.ValueString(), b.Type.ValueString()),
			cmp.Compare(a.ID.ValueString(), b.ID.ValueString()),
		)
	})
	state.Transitive = types.BoolValue(transitive)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// roleMembersNullableString maps a nil or empty member field to a Terraform
// null, so absent optional values are never empty strings.
func roleMembersNullableString(value *string) types.String {
	if value == nil || *value == "" {
		return types.StringNull()
	}
	return types.StringValue(*value)
}
