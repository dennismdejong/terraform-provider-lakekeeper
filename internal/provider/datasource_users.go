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
	_ datasource.DataSource              = &lakekeeperUsersDataSource{}
	_ datasource.DataSourceWithConfigure = &lakekeeperUsersDataSource{}
)

func init() { registerDataSource(NewLakekeeperUsersDataSource) }

// NewLakekeeperUsersDataSource lists the users the caller can see.
func NewLakekeeperUsersDataSource() datasource.DataSource {
	return &lakekeeperUsersDataSource{}
}

type lakekeeperUsersDataSource struct {
	client *api.Client
}

type lakekeeperUsersDataSourceModel struct {
	Name  types.String               `tfsdk:"name"`
	Users []lakekeeperUsersItemModel `tfsdk:"users"`
}

type lakekeeperUsersItemModel struct {
	ID              types.String `tfsdk:"id"`
	Name            types.String `tfsdk:"name"`
	Email           types.String `tfsdk:"email"`
	UserType        types.String `tfsdk:"user_type"`
	CreatedAt       types.String `tfsdk:"created_at"`
	UpdatedAt       types.String `tfsdk:"updated_at"`
	LastUpdatedWith types.String `tfsdk:"last_updated_with"`
}

func (d *lakekeeperUsersDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_users"
}

func (d *lakekeeperUsersDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: `The ` + "`lakekeeper_users`" + ` data source lists the users the provider's identity can see, sorted by name. With an authorizer such as OpenFGA, Lakekeeper filters the list by the caller's permissions.

**Upstream API**: [Lakekeeper REST API docs](https://docs.lakekeeper.io/docs/nightly/api/management/#tag/user/operation/list_user)`,
		Attributes: map[string]schema.Attribute{
			"name": schema.StringAttribute{
				MarkdownDescription: "Only return the users whose name contains this value. Lakekeeper matches case-insensitively and applies the filter across all pages. Leave unset to list every user.",
				Optional:            true,
			},
			"users": schema.ListNestedAttribute{
				Computed:            true,
				MarkdownDescription: "The users, sorted by name and then ID.",
				NestedObject: schema.NestedAttributeObject{Attributes: map[string]schema.Attribute{
					"id": schema.StringAttribute{
						Computed:            true,
						MarkdownDescription: "The ID of the user.",
					},
					"name": schema.StringAttribute{
						Computed:            true,
						MarkdownDescription: "The name of the user.",
					},
					"email": schema.StringAttribute{
						Computed:            true,
						MarkdownDescription: "The email of the user.",
					},
					"user_type": schema.StringAttribute{
						Computed:            true,
						MarkdownDescription: "The type of the user.",
					},
					"created_at": schema.StringAttribute{
						Computed:            true,
						MarkdownDescription: "When the user has been created.",
					},
					"updated_at": schema.StringAttribute{
						Computed:            true,
						MarkdownDescription: "When the user has last been modified.",
					},
					"last_updated_with": schema.StringAttribute{
						Computed:            true,
						MarkdownDescription: "The endpoint who last modified the user.",
					},
				}},
			},
		},
	}
}

func (d *lakekeeperUsersDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, _ *datasource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}

	datasource := req.ProviderData.(*LakekeeperDatasourceData)
	d.client = datasource.Client
}

func (d *lakekeeperUsersDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var config lakekeeperUsersDataSourceModel

	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	users, err := d.client.ListUsers(ctx, config.Name.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Lakekeeper API error occurred", "Unable to list users: "+err.Error())
		return
	}

	state := lakekeeperUsersDataSourceModel{
		Name:  config.Name,
		Users: make([]lakekeeperUsersItemModel, 0, len(users)),
	}
	for _, u := range users {
		state.Users = append(state.Users, lakekeeperUsersItemModel{
			ID:              types.StringValue(u.ID),
			Name:            types.StringValue(u.Name),
			Email:           types.StringPointerValue(u.Email),
			UserType:        types.StringValue(u.UserType),
			CreatedAt:       types.StringValue(u.CreatedAt),
			UpdatedAt:       types.StringPointerValue(u.UpdatedAt),
			LastUpdatedWith: types.StringValue(u.LastUpdatedWith),
		})
	}
	slices.SortFunc(state.Users, func(a, b lakekeeperUsersItemModel) int {
		return cmp.Or(cmp.Compare(a.Name.ValueString(), b.Name.ValueString()), cmp.Compare(a.ID.ValueString(), b.ID.ValueString()))
	})
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}
