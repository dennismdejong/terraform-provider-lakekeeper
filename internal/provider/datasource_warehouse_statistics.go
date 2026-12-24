package provider

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/lakekeeper/terraform-provider-lakekeeper/internal/provider/api"
)

var (
	_ datasource.DataSource              = &lakekeeperWarehouseStatisticsDataSource{}
	_ datasource.DataSourceWithConfigure = &lakekeeperWarehouseStatisticsDataSource{}
)

func init() { registerDataSource(NewLakekeeperWarehouseStatisticsDataSource) }

// NewLakekeeperWarehouseStatisticsDataSource reads the usage statistics of one
// warehouse.
func NewLakekeeperWarehouseStatisticsDataSource() datasource.DataSource {
	return &lakekeeperWarehouseStatisticsDataSource{}
}

type lakekeeperWarehouseStatisticsDataSource struct {
	client *api.Client
}

type lakekeeperWarehouseStatisticsDataSourceModel struct {
	WarehouseID    types.String                    `tfsdk:"warehouse_id"`
	WarehouseIdent types.String                    `tfsdk:"warehouse_ident"`
	Stats          []warehouseStatisticsEntryModel `tfsdk:"stats"`
}

type warehouseStatisticsEntryModel struct {
	NumberOfTables types.Int64  `tfsdk:"number_of_tables"`
	NumberOfViews  types.Int64  `tfsdk:"number_of_views"`
	Timestamp      types.String `tfsdk:"timestamp"`
	UpdatedAt      types.String `tfsdk:"updated_at"`
}

func (d *lakekeeperWarehouseStatisticsDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_warehouse_statistics"
}

func (d *lakekeeperWarehouseStatisticsDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: `The ` + "`lakekeeper_warehouse_statistics`" + ` data source reads the usage statistics of one warehouse and follows every page of the API.

Statistics are collected hourly and may contain gaps.

**Upstream API**: [Lakekeeper REST API docs](https://docs.lakekeeper.io/docs/nightly/api/management/#tag/warehouse/operation/get_warehouse_statistics)`,
		Attributes: map[string]schema.Attribute{
			"warehouse_id": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Warehouse UUID whose statistics to read.",
			},
			"warehouse_ident": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Warehouse identifier returned by the server.",
			},
			"stats": schema.ListNestedAttribute{
				Computed:            true,
				MarkdownDescription: "Usage statistics entries of the warehouse, oldest first.",
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"number_of_tables": schema.Int64Attribute{
							Computed:            true,
							MarkdownDescription: "Number of tables in the warehouse at the sample time.",
						},
						"number_of_views": schema.Int64Attribute{
							Computed:            true,
							MarkdownDescription: "Number of views in the warehouse at the sample time.",
						},
						"timestamp": schema.StringAttribute{
							Computed:            true,
							MarkdownDescription: "Sample interval timestamp, in RFC 3339 format.",
						},
						"updated_at": schema.StringAttribute{
							Computed:            true,
							MarkdownDescription: "When the statistics entry was last updated, in RFC 3339 format.",
						},
					},
				},
			},
		},
	}
}

func (d *lakekeeperWarehouseStatisticsDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, _ *datasource.ConfigureResponse) {
	if req.ProviderData != nil {
		d.client = req.ProviderData.(*LakekeeperDatasourceData).Client
	}
}

func (d *lakekeeperWarehouseStatisticsDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var config lakekeeperWarehouseStatisticsDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	warehouseID := config.WarehouseID.ValueString()
	statistics, err := d.client.GetWarehouseStatistics(ctx, warehouseID)
	if err != nil {
		resp.Diagnostics.AddError("Lakekeeper API error occurred", fmt.Sprintf("Unable to read statistics of warehouse %s, %v", warehouseID, err))
		return
	}

	state := warehouseStatisticsModelFromAPI(statistics, config.WarehouseID)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func warehouseStatisticsModelFromAPI(statistics *api.WarehouseStatistics, warehouseID types.String) lakekeeperWarehouseStatisticsDataSourceModel {
	if statistics == nil {
		statistics = &api.WarehouseStatistics{}
	}
	entries := make([]warehouseStatisticsEntryModel, 0, len(statistics.Stats))
	for _, s := range statistics.Stats {
		entries = append(entries, warehouseStatisticsEntryModel{
			NumberOfTables: types.Int64Value(s.NumberOfTables),
			NumberOfViews:  types.Int64Value(s.NumberOfViews),
			Timestamp:      types.StringValue(s.Timestamp),
			UpdatedAt:      types.StringValue(s.UpdatedAt),
		})
	}
	return lakekeeperWarehouseStatisticsDataSourceModel{
		WarehouseID:    warehouseID,
		WarehouseIdent: types.StringValue(statistics.WarehouseIdent),
		Stats:          entries,
	}
}
