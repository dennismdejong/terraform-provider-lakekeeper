package provider

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/lakekeeper/terraform-provider-lakekeeper/internal/provider/api"
)

var (
	_ datasource.DataSource              = &lakekeeperTablesDataSource{}
	_ datasource.DataSourceWithConfigure = &lakekeeperTablesDataSource{}
)

func init() { registerDataSource(NewLakekeeperTablesDataSource) }

// NewLakekeeperTablesDataSource lists the tables in a namespace or looks up
// one table by exact name.
func NewLakekeeperTablesDataSource() datasource.DataSource {
	return &lakekeeperTablesDataSource{}
}

type lakekeeperTablesDataSource struct {
	client *api.Client
}

type lakekeeperTablesDataSourceModel struct {
	WarehouseID types.String `tfsdk:"warehouse_id"`
	Namespace   types.String `tfsdk:"namespace"`
	Name        types.String `tfsdk:"name"`
	TableID     types.String `tfsdk:"table_id"`
	Tables      types.List   `tfsdk:"tables"`
}

func (d *lakekeeperTablesDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_tables"
}

func (d *lakekeeperTablesDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: `The ` + "`lakekeeper_tables`" + ` data source lists the Iceberg tables in a namespace, or looks up one table by exact name, returning the table UUID plus metadata. It follows every page of the Iceberg REST catalog list. With an authorizer such as OpenFGA, Lakekeeper filters the list by the caller's permissions.

There is no ` + "`lakekeeper_table`" + ` resource by design: Iceberg tables are data-plane objects created and dropped by query engines, while Terraform manages catalog infrastructure. This data source only reads existing table UUIDs, for example to feed ` + "`lakekeeper_table_protection`" + ` and permission resources. Use ` + "`lakekeeper_tabular`" + ` for a warehouse-wide lookup.

**Upstream API**: [Lakekeeper REST API docs](https://docs.lakekeeper.io/docs/nightly/api/catalog/#tag/Catalog-API/operation/listTables)`,
		Attributes: map[string]schema.Attribute{
			"warehouse_id": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Warehouse UUID.",
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
				},
			},
			"namespace": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Dotted namespace path containing the tables, including all parent levels. A level can itself contain `.`, which makes the dotted path ambiguous; such a namespace cannot be addressed by this path.",
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
				},
			},
			"name": schema.StringAttribute{
				Optional:            true,
				MarkdownDescription: "Exact table name. When set, `table_id` is the UUID of that table and the read fails if it is missing.",
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
				},
			},
			"table_id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "UUID of the table named by `name`. Null when `name` is not set.",
			},
			"tables": schema.ListNestedAttribute{
				Computed:            true,
				MarkdownDescription: "All tables in the namespace, sorted by name. When `name` is set, `table_id` selects that table from the list.",
				NestedObject: schema.NestedAttributeObject{
					Attributes: tabularEntryAttributes(),
				},
			},
		},
	}
}

func (d *lakekeeperTablesDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, _ *datasource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	d.client = req.ProviderData.(*LakekeeperDatasourceData).Client
}

func (d *lakekeeperTablesDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var state lakekeeperTablesDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	warehouseID := state.WarehouseID.ValueString()
	if _, err := uuid.Parse(warehouseID); err != nil {
		resp.Diagnostics.AddError("Invalid warehouse_id", "warehouse_id must be a UUID")
		return
	}

	namespace, err := splitNamespacePath(state.Namespace.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Invalid namespace", err.Error())
		return
	}

	refs, err := d.client.ListTables(ctx, warehouseID, namespace)
	if err != nil {
		resp.Diagnostics.AddError("Cannot list tables", err.Error())
		return
	}

	entries := make([]tabularEntryModel, 0, len(refs))
	for _, ref := range refs {
		if !slices.Equal(ref.Namespace, namespace) {
			resp.Diagnostics.AddError("Unexpected table namespace", fmt.Sprintf("Catalog returned table %q in namespace %q instead of %q", ref.Name, joinNamespacePath(ref.Namespace), joinNamespacePath(namespace)))
			return
		}
		if _, err := uuid.Parse(ref.ID); err != nil {
			resp.Diagnostics.AddError("Invalid table UUID", fmt.Sprintf("Catalog returned invalid table UUID %q for %q", ref.ID, ref.Name))
			return
		}
		entries = append(entries, tabularEntryModel{
			ID:        types.StringValue(ref.ID),
			Type:      types.StringValue(api.TabularTypeTable),
			Namespace: types.StringValue(joinNamespacePath(ref.Namespace)),
			Name:      types.StringValue(ref.Name),
		})
	}

	slices.SortFunc(entries, func(a, b tabularEntryModel) int {
		if c := cmp.Compare(a.Name.ValueString(), b.Name.ValueString()); c != 0 {
			return c
		}
		if c := cmp.Compare(a.Namespace.ValueString(), b.Namespace.ValueString()); c != 0 {
			return c
		}
		return cmp.Compare(a.ID.ValueString(), b.ID.ValueString())
	})

	state.TableID = types.StringNull()
	if !state.Name.IsNull() && !state.Name.IsUnknown() {
		name := state.Name.ValueString()
		id, err := findTabularByName(entries, name)
		var lookupErr *tabularLookupError
		switch {
		case err == nil:
			state.TableID = id
		case errors.Is(err, errTabularNotFound):
			resp.Diagnostics.AddError("Table not found", fmt.Sprintf("no table with name %q in namespace %q", name, joinNamespacePath(namespace)))
			return
		case errors.As(err, &lookupErr):
			resp.Diagnostics.AddError("Table name is ambiguous", fmt.Sprintf("multiple tables with name %q in namespace %q: %s", name, joinNamespacePath(namespace), strings.Join(lookupErr.ids, ", ")))
			return
		default:
			resp.Diagnostics.AddError("Cannot look up table", err.Error())
			return
		}
	}

	tables, diags := tabularEntryList(ctx, entries)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	state.Tables = tables

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}
