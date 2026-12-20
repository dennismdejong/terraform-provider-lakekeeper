package provider

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/lakekeeper/terraform-provider-lakekeeper/internal/provider/api"
)

var (
	_ datasource.DataSource              = &lakekeeperNamespaceDataSource{}
	_ datasource.DataSourceWithConfigure = &lakekeeperNamespaceDataSource{}
)

func init() { registerDataSource(NewLakekeeperNamespaceDataSource) }

// NewLakekeeperNamespaceDataSource reads a namespace without managing its lifecycle.
func NewLakekeeperNamespaceDataSource() datasource.DataSource {
	return &lakekeeperNamespaceDataSource{}
}

type lakekeeperNamespaceDataSource struct{ client *api.Client }
type lakekeeperNamespaceDataSourceModel struct {
	ID            types.String `tfsdk:"id"`
	ProjectID     types.String `tfsdk:"project_id"`
	WarehouseID   types.String `tfsdk:"warehouse_id"`
	Name          types.String `tfsdk:"name"`
	NamespaceID   types.String `tfsdk:"namespace_id"`
	ManagedAccess types.Bool   `tfsdk:"managed_access"`
	Protected     types.Bool   `tfsdk:"protected"`
	Properties    types.Map    `tfsdk:"properties"`
	Comment       types.String `tfsdk:"comment"`
}

func (d *lakekeeperNamespaceDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_namespace"
}
func (d *lakekeeperNamespaceDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Read an existing namespace by its project, warehouse UUID and dotted path. Returns its user properties, comment and protection flag. Verifies the warehouse belongs to the project. Requires OpenFGA to read managed access. No resources or permissions are changed.",
		Attributes: map[string]schema.Attribute{
			"id":             schema.StringAttribute{Computed: true, MarkdownDescription: "Composite project/warehouse/namespace UUID identity."},
			"project_id":     schema.StringAttribute{Required: true, MarkdownDescription: "Expected project UUID."},
			"warehouse_id":   schema.StringAttribute{Required: true, MarkdownDescription: "Exact warehouse UUID; names are not used to select warehouses."},
			"name":           schema.StringAttribute{Required: true, MarkdownDescription: "Dotted namespace path, including all parent levels."},
			"namespace_id":   schema.StringAttribute{Computed: true, MarkdownDescription: "Namespace UUID for permission assignments."},
			"managed_access": schema.BoolAttribute{Computed: true, MarkdownDescription: "Whether managed access is enabled directly on this namespace."},
			"protected":      schema.BoolAttribute{Computed: true, MarkdownDescription: "Whether the namespace is protected from deletion."},
			"properties": schema.MapAttribute{
				Computed:            true,
				ElementType:         types.StringType,
				MarkdownDescription: "User properties stored on the namespace, excluding `namespace_id`, `comment` and `location`.",
			},
			"comment": schema.StringAttribute{Computed: true, MarkdownDescription: "The namespace comment, or an empty string when it has none."},
		},
	}
}
func (d *lakekeeperNamespaceDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, _ *datasource.ConfigureResponse) {
	if req.ProviderData != nil {
		d.client = req.ProviderData.(*LakekeeperDatasourceData).Client
	}
}
func (d *lakekeeperNamespaceDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var state lakekeeperNamespaceDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	result, err := readExistingNamespace(ctx, d.client, state.ProjectID.ValueString(), state.WarehouseID.ValueString(), state.Name.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Cannot read namespace", err.Error())
		return
	}
	properties, err := namespacePropertiesValue(ctx, result.Properties)
	if err != nil {
		resp.Diagnostics.AddError("Cannot read namespace", err.Error())
		return
	}
	state.NamespaceID = types.StringValue(result.NamespaceID)
	state.ManagedAccess = types.BoolValue(result.Managed)
	state.Protected = types.BoolValue(result.Protected)
	state.Comment = types.StringValue(result.Comment)
	state.Properties = properties
	state.ID = types.StringValue(state.ProjectID.ValueString() + "/" + state.WarehouseID.ValueString() + "/" + result.NamespaceID)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

type namespaceReadResult struct {
	NamespaceID string
	Protected   bool
	Properties  map[string]string
	Comment     string
	Managed     bool
}

func readExistingNamespace(ctx context.Context, client *api.Client, project, warehouse, name string) (*namespaceReadResult, error) {
	for _, id := range []string{project, warehouse} {
		if _, err := uuid.Parse(id); err != nil {
			return nil, fmt.Errorf("project and warehouse must be UUIDs")
		}
	}
	parts := strings.Split(name, ".")
	if _, err := api.EncodeNamespacePath(parts); err != nil {
		return nil, err
	}
	w, err := client.GetWarehouse(ctx, warehouse)
	if err != nil {
		return nil, err
	}
	if w.ID != warehouse || w.ProjectID != project || !w.IsActive() {
		return nil, fmt.Errorf("warehouse is inactive or does not belong to the expected project")
	}
	// Use the verified UUID directly, including for nested namespaces. A warehouse
	// rename or a replacement with the same name cannot redirect this lookup.
	result, err := client.LoadNamespace(ctx, project, warehouse, parts)
	if err != nil {
		return nil, err
	}
	if !slices.Equal(result.Path, parts) {
		return nil, fmt.Errorf("catalog returned a different namespace path")
	}
	namespaceID, properties, comment, err := namespaceMetadataFromProperties(result.Properties)
	if err != nil {
		return nil, err
	}
	managed, err := client.GetNamespaceManagedAccess(ctx, namespaceID)
	if err != nil {
		return nil, err
	}
	protected, err := client.GetNamespaceProtection(ctx, warehouse, namespaceID)
	if err != nil {
		return nil, err
	}
	return &namespaceReadResult{
		NamespaceID: namespaceID,
		Protected:   protected,
		Properties:  properties,
		Comment:     comment,
		Managed:     managed,
	}, nil
}
