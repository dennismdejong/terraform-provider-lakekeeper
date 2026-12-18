package provider

import (
	"cmp"
	"context"
	"slices"

	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/lakekeeper/terraform-provider-lakekeeper/internal/provider/api"
)

var (
	_ datasource.DataSource              = &lakekeeperRolesDataSource{}
	_ datasource.DataSourceWithConfigure = &lakekeeperRolesDataSource{}
)

func init() { registerDataSource(NewLakekeeperRolesDataSource) }

// NewLakekeeperRolesDataSource lists a project's roles the caller can see.
func NewLakekeeperRolesDataSource() datasource.DataSource {
	return &lakekeeperRolesDataSource{}
}

type lakekeeperRolesDataSource struct {
	client *api.Client
}

type lakekeeperRolesDataSourceModel struct {
	ProjectID types.String               `tfsdk:"project_id"`
	Roles     []lakekeeperRolesItemModel `tfsdk:"roles"`
}

type lakekeeperRolesItemModel struct {
	ID          types.String `tfsdk:"id"`
	RoleID      types.String `tfsdk:"role_id"`
	Name        types.String `tfsdk:"name"`
	Description types.String `tfsdk:"description"`
	CreatedAt   types.String `tfsdk:"created_at"`
	UpdatedAt   types.String `tfsdk:"updated_at"`
}

func (d *lakekeeperRolesDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_roles"
}

func (d *lakekeeperRolesDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: `The ` + "`lakekeeper_roles`" + ` data source lists a project's roles that the provider's identity can see, sorted by name and then role_id so the order is stable for ` + "`for_each`" + `. With an authorizer such as OpenFGA, Lakekeeper filters the list by the caller's permissions. It follows every page of the management role list.

**Upstream API**: [Lakekeeper REST API docs](https://docs.lakekeeper.io/docs/nightly/api/management/#tag/role/operation/list_roles)`,
		Attributes: map[string]schema.Attribute{
			"project_id": schema.StringAttribute{Required: true, MarkdownDescription: "Project UUID."},
			"roles": schema.ListNestedAttribute{
				Computed:            true,
				MarkdownDescription: "Visible roles in the project, sorted by name and then role_id.",
				NestedObject: schema.NestedAttributeObject{Attributes: map[string]schema.Attribute{
					"id":          schema.StringAttribute{Computed: true, MarkdownDescription: "The ID of the role in the form `{{project_id}}/{{role_id}}`."},
					"role_id":     schema.StringAttribute{Computed: true, MarkdownDescription: "The internal ID of the role."},
					"name":        schema.StringAttribute{Computed: true, MarkdownDescription: "The role name."},
					"description": schema.StringAttribute{Computed: true, MarkdownDescription: "The description of the role."},
					"created_at":  schema.StringAttribute{Computed: true, MarkdownDescription: "When the role has been created."},
					"updated_at":  schema.StringAttribute{Computed: true, MarkdownDescription: "When the role has last been modified."},
				}},
			},
		},
	}
}

func (d *lakekeeperRolesDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, _ *datasource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	datasource := req.ProviderData.(*LakekeeperDatasourceData)
	d.client = datasource.Client
}

func (d *lakekeeperRolesDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var state lakekeeperRolesDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	project := state.ProjectID.ValueString()
	if _, err := uuid.Parse(project); err != nil {
		resp.Diagnostics.AddError("Invalid project_id", "project_id must be a UUID")
		return
	}
	var roles []*api.Role
	var nextPageToken *string
	seenTokens := map[string]bool{}
	for {
		page, err := d.client.ListRoles(ctx, project, nextPageToken)
		if err != nil {
			resp.Diagnostics.AddError("Lakekeeper API error occurred", "Unable to list roles in project "+project+": "+err.Error())
			return
		}
		roles = append(roles, page.Roles...)
		if page.NextPageToken == nil {
			break
		}
		token := *page.NextPageToken
		if seenTokens[token] {
			resp.Diagnostics.AddError("Lakekeeper API error occurred", "Unable to list roles in project "+project+": role list repeated a page token")
			return
		}
		seenTokens[token] = true
		nextPageToken = &token
	}
	state.Roles = make([]lakekeeperRolesItemModel, 0, len(roles))
	for _, role := range roles {
		if role.ProjectID != project {
			resp.Diagnostics.AddError("Unexpected role", "Lakekeeper listed role "+role.ID+" from project "+role.ProjectID+" for project "+project)
			return
		}
		state.Roles = append(state.Roles, lakekeeperRolesItemModel{
			ID:          types.StringValue(role.ProjectID + "/" + role.ID),
			RoleID:      types.StringValue(role.ID),
			Name:        types.StringValue(role.Name),
			Description: types.StringPointerValue(role.Description),
			CreatedAt:   types.StringValue(role.CreatedAt),
			UpdatedAt:   types.StringPointerValue(role.UpdatedAt),
		})
	}
	slices.SortFunc(state.Roles, func(a, b lakekeeperRolesItemModel) int {
		return cmp.Or(cmp.Compare(a.Name.ValueString(), b.Name.ValueString()), cmp.Compare(a.RoleID.ValueString(), b.RoleID.ValueString()))
	})
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}
