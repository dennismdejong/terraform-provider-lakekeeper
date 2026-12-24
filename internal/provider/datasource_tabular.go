package provider

import (
	"context"
	"fmt"
	"slices"

	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/lakekeeper/terraform-provider-lakekeeper/internal/provider/api"
)

var (
	_ datasource.DataSource              = &lakekeeperTabularDataSource{}
	_ datasource.DataSourceWithConfigure = &lakekeeperTabularDataSource{}
)

func init() { registerDataSource(NewLakekeeperTabularDataSource) }

// NewLakekeeperTabularDataSource searches a warehouse's tabulars without
// managing their lifecycle.
func NewLakekeeperTabularDataSource() datasource.DataSource {
	return &lakekeeperTabularDataSource{}
}

type lakekeeperTabularDataSource struct {
	client *api.Client
}

type lakekeeperTabularDataSourceModel struct {
	WarehouseID types.String `tfsdk:"warehouse_id"`
	Search      types.String `tfsdk:"search"`
	Tabulars    types.List   `tfsdk:"tabulars"`
}

func (d *lakekeeperTabularDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_tabular"
}

func (d *lakekeeperTabularDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: `The ` + "`lakekeeper_tabular`" + ` data source searches a warehouse's tabulars (tables, views and generic tables) and returns the matches with their type, UUID, namespace and name. Multiple matches are returned as separate items; no match returns an empty list rather than an error.

This provider deliberately does not manage Iceberg tables or views as Terraform resources. Their lifecycle belongs to query engines and the data plane, not to infrastructure state, so there is no ` + "`lakekeeper_table`" + ` resource. Use this data source to resolve a tabular's UUID for protection and permission resources. The search is fuzzy and returns only the server's best matches, so a tabular missing from the result may still exist; list its namespace to prove that a name is absent.

**Upstream API**: [Lakekeeper REST API docs](https://docs.lakekeeper.io/docs/nightly/api/management/#tag/warehouse/operation/search_tabular)`,
		Attributes: map[string]schema.Attribute{
			"warehouse_id": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "UUID of the warehouse to search. Warehouse names are not used to select warehouses.",
				Validators:          []validator.String{stringvalidator.LengthAtLeast(1)},
			},
			"search": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Search string, ranked best match first. Fuzzy-matches the namespace-qualified name (`namespace.tabular_name`), and when the string parses as a UUID, matches the UUID of a tabular or a namespace; a namespace UUID returns every tabular in that namespace (tables, views and generic tables). The server truncates searches to 64 characters and returns only its best matches.",
				Validators:          []validator.String{stringvalidator.LengthAtLeast(1)},
			},
			"tabulars": schema.ListNestedAttribute{
				Computed:            true,
				MarkdownDescription: "Matching tabulars, best match first. Empty when nothing matches. Multiple matches are returned as separate items.",
				NestedObject: schema.NestedAttributeObject{
					Attributes: tabularEntryAttributes(),
				},
			},
		},
	}
}

func (d *lakekeeperTabularDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, _ *datasource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	datasource := req.ProviderData.(*LakekeeperDatasourceData)
	d.client = datasource.Client
}

func (d *lakekeeperTabularDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var state lakekeeperTabularDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	warehouseID := state.WarehouseID.ValueString()
	if _, err := uuid.Parse(warehouseID); err != nil {
		resp.Diagnostics.AddError("Invalid warehouse_id", "warehouse_id must be a UUID")
		return
	}

	tabulars, err := d.client.SearchTabular(ctx, warehouseID, state.Search.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Cannot search tabulars", err.Error())
		return
	}

	entries := make([]tabularEntryModel, 0, len(tabulars))
	for _, tabular := range tabulars {
		if _, err := uuid.Parse(tabular.ID); err != nil {
			resp.Diagnostics.AddError("Invalid tabular UUID", fmt.Sprintf(
				"Catalog returned invalid tabular UUID %q for %q", tabular.ID, tabular.Name))
			return
		}
		if tabular.Name == "" {
			resp.Diagnostics.AddError("Invalid tabular name", fmt.Sprintf(
				"Catalog returned a tabular with an empty name and UUID %q", tabular.ID))
			return
		}
		if len(tabular.Namespace) == 0 || slices.Contains(tabular.Namespace, "") {
			resp.Diagnostics.AddError("Invalid tabular namespace", fmt.Sprintf(
				"Catalog returned tabular %q with an invalid namespace %q", tabular.Name, joinNamespacePath(tabular.Namespace)))
			return
		}
		entries = append(entries, tabularEntryModel{
			ID:        types.StringValue(tabular.ID),
			Type:      types.StringValue(tabular.Type),
			Namespace: types.StringValue(joinNamespacePath(tabular.Namespace)),
			Name:      types.StringValue(tabular.Name),
		})
	}

	tabularList, diags := tabularEntryList(ctx, entries)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	state.Tabulars = tabularList

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}
