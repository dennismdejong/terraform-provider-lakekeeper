package provider

import (
	"cmp"
	"context"
	"slices"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/lakekeeper/terraform-provider-lakekeeper/internal/provider/api"
)

var (
	_ datasource.DataSource              = &lakekeeperUserRolesDataSource{}
	_ datasource.DataSourceWithConfigure = &lakekeeperUserRolesDataSource{}
)

func init() { registerDataSource(NewLakekeeperUserRolesDataSource) }

// NewLakekeeperUserRolesDataSource lists the roles a user holds in a project.
func NewLakekeeperUserRolesDataSource() datasource.DataSource {
	return &lakekeeperUserRolesDataSource{}
}

type lakekeeperUserRolesDataSource struct {
	client *api.Client
}

type lakekeeperUserRolesDataSourceModel struct {
	ProjectID  types.String                   `tfsdk:"project_id"`
	UserID     types.String                   `tfsdk:"user_id"`
	Transitive types.Bool                     `tfsdk:"transitive"`
	Roles      []lakekeeperUserRolesItemModel `tfsdk:"roles"`
}

type lakekeeperUserRolesItemModel struct {
	ID    types.String `tfsdk:"id"`
	Ident types.String `tfsdk:"ident"`
	Name  types.String `tfsdk:"name"`
}

func (d *lakekeeperUserRolesDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_user_roles"
}

func (d *lakekeeperUserRolesDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: `The ` + "`lakekeeper_user_roles`" + ` data source lists the roles a user holds in a project. By default it returns the roles the user is directly assigned to; with ` + "`transitive`" + ` it also returns the roles reached through role membership.

**Upstream API**: [Lakekeeper REST API docs](https://docs.lakekeeper.io/docs/nightly/api/management/#tag/user/operation/list_user_roles)`,
		Attributes: map[string]schema.Attribute{
			"project_id": schema.StringAttribute{
				MarkdownDescription: "The ID of the project the roles belong to.",
				Required:            true,
			},
			"user_id": schema.StringAttribute{
				MarkdownDescription: "The ID of the user. The ID may contain `/`.",
				Required:            true,
			},
			"transitive": schema.BoolAttribute{
				MarkdownDescription: "Also return the roles the user holds through role membership, not just the direct assignments. Transitive roles need a server that manages assignments itself; with an authorizer such as OpenFGA, Lakekeeper answers 501 and the data source reports that transitive roles are not supported there.",
				Optional:            true,
			},
			"roles": schema.ListNestedAttribute{
				Computed:            true,
				MarkdownDescription: "The roles the user holds in the project, sorted by name and then ID.",
				NestedObject: schema.NestedAttributeObject{Attributes: map[string]schema.Attribute{
					"id": schema.StringAttribute{
						Computed:            true,
						MarkdownDescription: "The internal ID of the role.",
					},
					"ident": schema.StringAttribute{
						Computed:            true,
						MarkdownDescription: "The role's stable external handle, in the form `{provider}/{source-id}`.",
					},
					"name": schema.StringAttribute{
						Computed:            true,
						MarkdownDescription: "The name of the role.",
					},
				}},
			},
		},
	}
}

func (d *lakekeeperUserRolesDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, _ *datasource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}

	datasource := req.ProviderData.(*LakekeeperDatasourceData)
	d.client = datasource.Client
}

func (d *lakekeeperUserRolesDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var config lakekeeperUserRolesDataSourceModel

	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	transitive := config.Transitive.ValueBool()
	roles, err := d.client.GetUserRoles(ctx, config.ProjectID.ValueString(), config.UserID.ValueString(), transitive)
	if err != nil {
		if transitive && api.IsNotImplemented(err) {
			resp.Diagnostics.AddError(
				"Transitive roles are not supported",
				"Lakekeeper answered 501 Not Implemented: this server does not list transitive roles, because an authorizer such as OpenFGA manages the assignments. Leave transitive unset or false to list the user's direct roles instead.",
			)
			return
		}
		resp.Diagnostics.AddError("Lakekeeper API error occurred", "Unable to list user roles: "+err.Error())
		return
	}

	state := lakekeeperUserRolesDataSourceModel{
		ProjectID:  config.ProjectID,
		UserID:     config.UserID,
		Transitive: config.Transitive,
		Roles:      make([]lakekeeperUserRolesItemModel, 0, len(roles)),
	}
	for _, r := range roles {
		state.Roles = append(state.Roles, lakekeeperUserRolesItemModel{
			ID:    types.StringValue(r.ID),
			Ident: types.StringValue(r.Ident),
			Name:  types.StringValue(r.Name),
		})
	}
	slices.SortFunc(state.Roles, func(a, b lakekeeperUserRolesItemModel) int {
		return cmp.Or(cmp.Compare(a.Name.ValueString(), b.Name.ValueString()), cmp.Compare(a.ID.ValueString(), b.ID.ValueString()))
	})
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}
