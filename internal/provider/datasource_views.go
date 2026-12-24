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
	_ datasource.DataSource              = &lakekeeperViewsDataSource{}
	_ datasource.DataSourceWithConfigure = &lakekeeperViewsDataSource{}
)

func init() { registerDataSource(NewLakekeeperViewsDataSource) }

// NewLakekeeperViewsDataSource lists the views in a namespace and can look one
// up by exact name.
func NewLakekeeperViewsDataSource() datasource.DataSource {
	return &lakekeeperViewsDataSource{}
}

type lakekeeperViewsDataSource struct {
	client *api.Client
}

type lakekeeperViewsDataSourceModel struct {
	WarehouseID types.String `tfsdk:"warehouse_id"`
	Namespace   types.String `tfsdk:"namespace"`
	Name        types.String `tfsdk:"name"`
	ViewID      types.String `tfsdk:"view_id"`
	Views       types.List   `tfsdk:"views"`
}

func (d *lakekeeperViewsDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_views"
}

func (d *lakekeeperViewsDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: `The ` + "`lakekeeper_views`" + ` data source lists the Iceberg views in one namespace of a warehouse, sorted by name, and can look up one view by exact name. It follows every page of the catalog listing. With an authorizer such as OpenFGA, Lakekeeper filters the list by the caller's permissions.

Set ` + "`name`" + ` to select one view: ` + "`view_id`" + ` then holds its Lakekeeper UUID, ready for ` + "`lakekeeper_view_protection`" + ` and permission assignment resources, while ` + "`views`" + ` still lists the whole namespace.

This provider intentionally has no ` + "`lakekeeper_view`" + ` resource: Iceberg views are data-plane objects owned by query engines, while Terraform manages catalog infrastructure. The provider only reads existing view UUIDs so management resources can reference them. Use ` + "`lakekeeper_tabular`" + ` to look a tabular up by name across the whole warehouse.

**Upstream API**: [Lakekeeper REST API docs](https://docs.lakekeeper.io/docs/nightly/api/catalog/#tag/Catalog-API/operation/listViews)`,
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
				MarkdownDescription: "Dotted namespace path containing the views, including all parent levels. A level can itself contain `.`, which makes the dotted path ambiguous; such a namespace cannot be addressed by this path.",
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
				},
			},
			"name": schema.StringAttribute{
				Optional:            true,
				MarkdownDescription: "Exact view name. When set, `view_id` is the UUID of that view and the read fails if it is missing.",
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
				},
			},
			"view_id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "UUID of the view named by `name`. Null when `name` is not set.",
			},
			"views": schema.ListNestedAttribute{
				Computed:            true,
				MarkdownDescription: "All views in the namespace, sorted by name. When `name` is set, `view_id` selects that view from the list.",
				NestedObject:        schema.NestedAttributeObject{Attributes: tabularEntryAttributes()},
			},
		},
	}
}

func (d *lakekeeperViewsDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, _ *datasource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	datasource := req.ProviderData.(*LakekeeperDatasourceData)
	d.client = datasource.Client
}

func (d *lakekeeperViewsDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var state lakekeeperViewsDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if _, err := uuid.Parse(state.WarehouseID.ValueString()); err != nil {
		resp.Diagnostics.AddError("Invalid warehouse_id", "warehouse_id must be a UUID")
		return
	}
	namespace, err := splitNamespacePath(state.Namespace.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Invalid namespace", err.Error())
		return
	}

	refs, err := d.client.ListViews(ctx, state.WarehouseID.ValueString(), namespace)
	if err != nil {
		resp.Diagnostics.AddError("Cannot list views", err.Error())
		return
	}

	entries := make([]tabularEntryModel, 0, len(refs))
	for _, ref := range refs {
		if !slices.Equal(ref.Namespace, namespace) {
			resp.Diagnostics.AddError("Unexpected namespace", fmt.Sprintf(
				"Catalog returned view %q in namespace %q instead of the requested namespace %q",
				ref.Name, joinNamespacePath(ref.Namespace), joinNamespacePath(namespace)))
			return
		}
		if _, err := uuid.Parse(ref.ID); err != nil {
			resp.Diagnostics.AddError("Invalid view UUID", fmt.Sprintf(
				"Catalog returned invalid view UUID %q for view %q", ref.ID, ref.Name))
			return
		}
		entries = append(entries, tabularEntryModel{
			ID:        types.StringValue(ref.ID),
			Type:      types.StringValue(api.TabularTypeView),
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

	state.ViewID = types.StringNull()
	if !state.Name.IsNull() && !state.Name.IsUnknown() {
		name := state.Name.ValueString()
		id, err := findTabularByName(entries, name)
		var lookupErr *tabularLookupError
		switch {
		case err == nil:
			state.ViewID = id
		case errors.Is(err, errTabularNotFound):
			resp.Diagnostics.AddError("View not found", fmt.Sprintf(
				"No view named %q exists in namespace %q", name, joinNamespacePath(namespace)))
			return
		case errors.As(err, &lookupErr):
			resp.Diagnostics.AddError("View name is ambiguous", fmt.Sprintf(
				"Multiple views named %q exist in namespace %q: %s",
				name, joinNamespacePath(namespace), strings.Join(lookupErr.ids, ", ")))
			return
		default:
			resp.Diagnostics.AddError("Cannot look up view", err.Error())
			return
		}
	}

	views, diags := tabularEntryList(ctx, entries)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	state.Views = views
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}
