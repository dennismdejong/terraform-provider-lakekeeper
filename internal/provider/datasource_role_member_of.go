package provider

import (
	"cmp"
	"context"
	"fmt"
	"slices"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/lakekeeper/terraform-provider-lakekeeper/internal/provider/api"
)

// Ensure the implementation satisfies the expected interfaces.
var (
	_ datasource.DataSource              = &lakekeeperRoleMemberOfDataSource{}
	_ datasource.DataSourceWithConfigure = &lakekeeperRoleMemberOfDataSource{}
)

func init() { registerDataSource(NewLakekeeperRoleMemberOfDataSource) }

// NewLakekeeperRoleMemberOfDataSource lists the parent roles of a role in a
// project.
func NewLakekeeperRoleMemberOfDataSource() datasource.DataSource {
	return &lakekeeperRoleMemberOfDataSource{}
}

// lakekeeperRoleMemberOfDataSource is the data source implementation.
type lakekeeperRoleMemberOfDataSource struct {
	client *api.Client
}

// lakekeeperRoleMemberOfDataSourceModel describes the data source data model.
type lakekeeperRoleMemberOfDataSourceModel struct {
	ProjectID  types.String                      `tfsdk:"project_id"`
	RoleID     types.String                      `tfsdk:"role_id"`
	Transitive types.Bool                        `tfsdk:"transitive"`
	Roles      []lakekeeperRoleMemberOfItemModel `tfsdk:"roles"`
}

// lakekeeperRoleMemberOfItemModel describes one parent role of a role.
type lakekeeperRoleMemberOfItemModel struct {
	ID    types.String `tfsdk:"id"`
	Ident types.String `tfsdk:"ident"`
	Name  types.String `tfsdk:"name"`
}

func (d *lakekeeperRoleMemberOfDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_role_member_of"
}

func (d *lakekeeperRoleMemberOfDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "The `lakekeeper_role_member_of` data source lists the parent roles of a role in a project: the roles `role_id` is a member of. " +
			"By default it lists the direct parent roles of `role_id` in `project_id`; set `transitive = true` to list transitive parent roles too. " +
			"Results are sorted by `name` then `id`.\n\n" +
			"A membership makes a user or role a member of a role, so the member inherits the role's grants. " +
			"This listing is role-scoped: it returns the parent roles of `role_id` only, with no user-side reverse lookup of the roles a user is a member of and no member kind filter. " +
			"Manage membership with `lakekeeper_role_member` and list a role's members with `lakekeeper_role_members`.\n\n" +
			"Every request is scoped to `project_id`: the list addresses that project explicitly and only lists parent roles of the requested role.\n\n" +
			"Nullability: every role field (`id`, `ident`, `name`) is a non-null string, and `roles` is an empty list when the role is a member of no roles, never null.\n\n" +
			"`transitive = true` requires catalog-managed role assignments. " +
			"With an authorizer such as OpenFGA, which does not support transitive role membership, Lakekeeper answers HTTP 501 and this data source reports an error instead of an empty list; retry with `transitive = false`.\n\n" +
			"**Upstream API**: [Lakekeeper REST API docs](https://docs.lakekeeper.io/docs/nightly/api/management/#tag/role/operation/list_role_member_of), " +
			"[list_role_transitive_member_of](https://docs.lakekeeper.io/docs/nightly/api/management/#tag/role/operation/list_role_transitive_member_of)",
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
				MarkdownDescription: "The ID of the role whose parent roles are listed.",
				Validators: []validator.String{
					uuidValidator,
				},
			},
			"transitive": schema.BoolAttribute{
				Optional: true,
				Computed: true,
				MarkdownDescription: "Whether to list transitive parent roles (parent roles of parent roles as well). " +
					"Defaults to `false` when omitted; null or unknown also means direct. " +
					"`transitive = true` requires catalog-managed role assignments; OpenFGA does not support it and Lakekeeper answers HTTP 501, which surfaces as an error.",
			},
			"roles": schema.ListNestedAttribute{
				Computed: true,
				MarkdownDescription: "Parent roles of `role_id`, sorted by `name` then `id`. " +
					"An empty list when the role is a member of no roles, never null; all fields are non-null strings.",
				NestedObject: schema.NestedAttributeObject{Attributes: map[string]schema.Attribute{
					"id": schema.StringAttribute{
						Computed:            true,
						MarkdownDescription: "Role UUID of the parent role.",
					},
					"ident": schema.StringAttribute{
						Computed:            true,
						MarkdownDescription: "Role identifier in the form `<provider>~<source_id>`.",
					},
					"name": schema.StringAttribute{
						Computed:            true,
						MarkdownDescription: "Display name of the parent role.",
					},
				}},
			},
		},
	}
}

func (d *lakekeeperRoleMemberOfDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, _ *datasource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	datasource := req.ProviderData.(*LakekeeperDatasourceData)
	d.client = datasource.Client
}

func (d *lakekeeperRoleMemberOfDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var state lakekeeperRoleMemberOfDataSourceModel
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

	op := "list role member-of"
	if transitive {
		op = "list transitive role member-of"
	}
	roles, err := collectPages(op, func(pageToken *string) ([]api.RoleMembership, *string, error) {
		opts := api.RoleMembershipListOptions{PageToken: pageToken}
		var page *api.RoleMembershipListResult
		var err error
		if transitive {
			page, err = d.client.ListRoleTransitiveMemberOf(ctx, projectID, roleID, opts)
		} else {
			page, err = d.client.ListRoleMemberOf(ctx, projectID, roleID, opts)
		}
		if err != nil {
			return nil, nil, err
		}
		return page.Roles, page.NextPageToken, nil
	})
	if err != nil {
		if !addTransitiveUnsupportedError(&resp.Diagnostics, err, transitive) {
			resp.Diagnostics.AddError(
				"Lakekeeper API error occurred",
				fmt.Sprintf("Unable to list roles that role %s is a member of in project %s: %v", roleID, projectID, err),
			)
		}
		return
	}

	state.Roles = make([]lakekeeperRoleMemberOfItemModel, 0, len(roles))
	for _, r := range roles {
		state.Roles = append(state.Roles, lakekeeperRoleMemberOfItemModel{
			ID:    types.StringValue(r.ID),
			Ident: types.StringValue(r.Ident),
			Name:  types.StringValue(r.Name),
		})
	}
	slices.SortFunc(state.Roles, func(a, b lakekeeperRoleMemberOfItemModel) int {
		return cmp.Or(
			cmp.Compare(a.Name.ValueString(), b.Name.ValueString()),
			cmp.Compare(a.ID.ValueString(), b.ID.ValueString()),
		)
	})
	state.Transitive = types.BoolValue(transitive)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}
