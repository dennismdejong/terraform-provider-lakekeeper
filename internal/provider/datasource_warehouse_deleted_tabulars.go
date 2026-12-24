package provider

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/lakekeeper/terraform-provider-lakekeeper/internal/provider/api"
)

var (
	_ datasource.DataSource              = &lakekeeperWarehouseDeletedTabularsDataSource{}
	_ datasource.DataSourceWithConfigure = &lakekeeperWarehouseDeletedTabularsDataSource{}
)

func init() { registerDataSource(NewLakekeeperWarehouseDeletedTabularsDataSource) }

// NewLakekeeperWarehouseDeletedTabularsDataSource lists the soft-deleted
// tabulars of one warehouse.
func NewLakekeeperWarehouseDeletedTabularsDataSource() datasource.DataSource {
	return &lakekeeperWarehouseDeletedTabularsDataSource{}
}

type lakekeeperWarehouseDeletedTabularsDataSource struct {
	client *api.Client
}

type lakekeeperWarehouseDeletedTabularsDataSourceModel struct {
	WarehouseID types.String          `tfsdk:"warehouse_id"`
	NamespaceID types.String          `tfsdk:"namespace_id"`
	Tabulars    []deletedTabularModel `tfsdk:"tabulars"`
}

type deletedTabularModel struct {
	ID             types.String `tfsdk:"id"`
	Name           types.String `tfsdk:"name"`
	Namespace      types.List   `tfsdk:"namespace"`
	Type           types.String `tfsdk:"type"`
	WarehouseID    types.String `tfsdk:"warehouse_id"`
	CreatedAt      types.String `tfsdk:"created_at"`
	DeletedAt      types.String `tfsdk:"deleted_at"`
	ExpirationDate types.String `tfsdk:"expiration_date"`
	PurgePending   types.Bool   `tfsdk:"purge_pending"`
}

func (d *lakekeeperWarehouseDeletedTabularsDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_warehouse_deleted_tabulars"
}

func (d *lakekeeperWarehouseDeletedTabularsDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: `The ` + "`lakekeeper_warehouse_deleted_tabulars`" + ` data source lists the soft-deleted tables, views and generic tables of one warehouse and follows every page of the API.

Every returned entry has a scheduled expiration (purge) task, so ` + "`purge_pending`" + ` is ` + "`true`" + ` for every listed entry: Lakekeeper omits tabulars without an expiration task.

Undrop (` + "`.../deleted-tabulars/undrop`" + `) is out of scope for this provider; undrop tabulars directly through the Lakekeeper API.

**Upstream API**: [Lakekeeper REST API docs](https://docs.lakekeeper.io/docs/nightly/api/management/#tag/warehouse/operation/list_deleted_tabulars)`,
		Attributes: map[string]schema.Attribute{
			"warehouse_id": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Warehouse UUID whose deleted tabulars to list.",
			},
			"namespace_id": schema.StringAttribute{
				Optional:            true,
				MarkdownDescription: "Namespace UUID to filter by; requires namespace IDs, not dotted names.",
			},
			"tabulars": schema.ListNestedAttribute{
				Computed:            true,
				MarkdownDescription: "Soft-deleted tabulars of the warehouse.",
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"id": schema.StringAttribute{
							Computed:            true,
							MarkdownDescription: "Tabular UUID.",
						},
						"name": schema.StringAttribute{
							Computed:            true,
							MarkdownDescription: "Tabular name.",
						},
						"namespace": schema.ListAttribute{
							Computed:            true,
							ElementType:         types.StringType,
							MarkdownDescription: "Namespace levels of the tabular.",
						},
						"type": schema.StringAttribute{
							Computed:            true,
							MarkdownDescription: "Tabular type: `table`, `view`, or `generic-table`.",
						},
						"warehouse_id": schema.StringAttribute{
							Computed:            true,
							MarkdownDescription: "Warehouse UUID.",
						},
						"created_at": schema.StringAttribute{
							Computed:            true,
							MarkdownDescription: "When the tabular was created, in RFC 3339 format.",
						},
						"deleted_at": schema.StringAttribute{
							Computed:            true,
							MarkdownDescription: "When the tabular was soft-deleted, in RFC 3339 format.",
						},
						"expiration_date": schema.StringAttribute{
							Computed:            true,
							MarkdownDescription: "When the soft-deleted tabular expires and is purged, in RFC 3339 format.",
						},
						"purge_pending": schema.BoolAttribute{
							Computed:            true,
							MarkdownDescription: "Always `true` for listed entries: Lakekeeper only returns soft-deleted tabulars that have an expiration (purge) task.",
						},
					},
				},
			},
		},
	}
}

func (d *lakekeeperWarehouseDeletedTabularsDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, _ *datasource.ConfigureResponse) {
	if req.ProviderData != nil {
		d.client = req.ProviderData.(*LakekeeperDatasourceData).Client
	}
}

func (d *lakekeeperWarehouseDeletedTabularsDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var config lakekeeperWarehouseDeletedTabularsDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	namespaceID := ""
	if !config.NamespaceID.IsNull() && !config.NamespaceID.IsUnknown() {
		namespaceID = config.NamespaceID.ValueString()
	}

	warehouseID := config.WarehouseID.ValueString()
	tabulars, err := d.client.ListDeletedTabulars(ctx, warehouseID, namespaceID)
	if err != nil {
		resp.Diagnostics.AddError("Lakekeeper API error occurred", fmt.Sprintf("Unable to list deleted tabulars of warehouse %s, %v", warehouseID, err))
		return
	}

	state := lakekeeperWarehouseDeletedTabularsDataSourceModel{
		WarehouseID: config.WarehouseID,
		NamespaceID: config.NamespaceID,
		Tabulars:    make([]deletedTabularModel, 0, len(tabulars)),
	}
	for _, tabular := range tabulars {
		model, diags := deletedTabularModelFromAPI(ctx, tabular)
		resp.Diagnostics.Append(diags...)
		if resp.Diagnostics.HasError() {
			return
		}
		state.Tabulars = append(state.Tabulars, model)
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func deletedTabularModelFromAPI(ctx context.Context, tabular api.DeletedTabular) (deletedTabularModel, diag.Diagnostics) {
	var diags diag.Diagnostics
	namespace, nsDiags := types.ListValueFrom(ctx, types.StringType, tabular.Namespace)
	diags.Append(nsDiags...)
	return deletedTabularModel{
		ID:             types.StringValue(tabular.ID),
		Name:           types.StringValue(tabular.Name),
		Namespace:      namespace,
		Type:           types.StringValue(tabular.Type),
		WarehouseID:    types.StringValue(tabular.WarehouseID),
		CreatedAt:      types.StringValue(tabular.CreatedAt),
		DeletedAt:      types.StringValue(tabular.DeletedAt),
		ExpirationDate: types.StringValue(tabular.ExpirationDate),
		// Lakekeeper only lists soft-deleted tabulars that have an expiration
		// (purge) task scheduled.
		PurgePending: types.BoolValue(true),
	}, diags
}
