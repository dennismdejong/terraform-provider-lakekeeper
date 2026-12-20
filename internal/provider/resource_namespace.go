package provider

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/mapplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
	"github.com/lakekeeper/terraform-provider-lakekeeper/internal/provider/api"

	"github.com/apache/iceberg-go/catalog"
)

// Ensure provider defined types fully satisfy framework interfaces
var (
	_ resource.Resource                = &lakekeeperNamespaceResource{}
	_ resource.ResourceWithConfigure   = &lakekeeperNamespaceResource{}
	_ resource.ResourceWithImportState = &lakekeeperNamespaceResource{}
)

func init() {
	registerResource(NewLakekeeperNamespaceResource)
}

// NewLakekeeperNamespaceResource is a helper function to simplify the provider implementation.
func NewLakekeeperNamespaceResource() resource.Resource {
	return &lakekeeperNamespaceResource{}
}

func (r *lakekeeperNamespaceResource) Metadata(ctx context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_namespace"
}

// lakekeeperNamespaceResource defines the resource implementation.
type lakekeeperNamespaceResource struct {
	client *api.Client
}

// lakekeeperNamespaceResourceModel describes the resource data model.
type lakekeeperNamespaceResourceModel struct {
	ID            types.String `tfsdk:"id"`
	NamespaceID   types.String `tfsdk:"namespace_id"`
	ManagedAccess types.Bool   `tfsdk:"managed_access"`
	Properties    types.Map    `tfsdk:"properties"`
	Comment       types.String `tfsdk:"comment"`
	Protected     types.Bool   `tfsdk:"protected"`
	ProjectID     types.String `tfsdk:"project_id"`
	WarehouseName types.String `tfsdk:"warehouse_name"`
	Name          types.String `tfsdk:"name"`
}

func (r *lakekeeperNamespaceResource) Schema(ctx context.Context, req resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: fmt.Sprintf(`The ` + "`lakekeeper_namespace`" + ` resource allows to manage the lifecycle of an Iceberg Namespace inside Lakekeeper.

**Upstream API**: [Lakekeeper REST API docs](https://docs.lakekeeper.io/docs/nightly/api/catalog/#tag/Catalog-API/operation/createNamespace)`),

		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				MarkdownDescription: "The ID the namespace. In the form `{{project_id}}/{{warehouse_name}}/{{name}}`",
				Computed:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"namespace_id":   schema.StringAttribute{Computed: true, MarkdownDescription: "Namespace UUID used by the permissions API."},
			"managed_access": schema.BoolAttribute{Optional: true, MarkdownDescription: "Centralize grants on descendants. Requires OpenFGA when set. Leaving this unset avoids the managed-access endpoint. Removing the setting preserves its remote value."},
			"properties": schema.MapAttribute{
				ElementType:         types.StringType,
				Optional:            true,
				Computed:            true,
				MarkdownDescription: "Arbitrary string properties stored on the namespace. The keys `namespace_id`, `comment` and `location` are reserved and cannot be set here: Lakekeeper manages `namespace_id` and `location`, and `comment` is set with the `comment` attribute. Omitting this attribute keeps the server's values; remove a key or set an empty map to remove properties on the server.",
				PlanModifiers: []planmodifier.Map{
					mapplanmodifier.UseStateForUnknown(),
				},
			},
			"comment": schema.StringAttribute{
				Optional:            true,
				Computed:            true,
				MarkdownDescription: "A comment for the namespace, stored in the `comment` property. Omitting it keeps the server's value; set it to an empty string to clear it.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"protected": schema.BoolAttribute{
				Optional:            true,
				Computed:            true,
				Default:             booldefault.StaticBool(false),
				MarkdownDescription: "Whether the namespace is protected from deletion. While it is `true`, destroying the namespace fails: set it to `false` and apply first. Default is `false`.",
				PlanModifiers: []planmodifier.Bool{
					boolplanmodifier.UseStateForUnknown(),
				},
			},
			"project_id": schema.StringAttribute{
				MarkdownDescription: "The internal ID of the project where the namespace is located. Changing it replaces the namespace.",
				Required:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"warehouse_name": schema.StringAttribute{
				MarkdownDescription: "The name of the warehouse where the namespace is located. Changing it replaces the namespace.",
				Required:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"name": schema.StringAttribute{
				MarkdownDescription: "The name of the namespace.",
				Required:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
		},
	}
}

// Configure adds the provider configured client to the resource.
func (r *lakekeeperNamespaceResource) Configure(ctx context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	// Prevent panic if the provider has not been configured.
	if req.ProviderData == nil {
		return
	}

	resourceData := req.ProviderData.(*LakekeeperResourceData)
	r.client = resourceData.Client
}

// Create creates a new upstream resources and adds it into the Terraform state.
func (r *lakekeeperNamespaceResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var state lakekeeperNamespaceResourceModel

	// Read Terraform plan data into the model
	resp.Diagnostics.Append(req.Plan.Get(ctx, &state)...)

	if resp.Diagnostics.HasError() {
		return
	}

	plannedProperties, err := userNamespaceProperties(ctx, state.Properties)
	if err != nil {
		resp.Diagnostics.AddAttributeError(path.Root("properties"), "Invalid namespace properties", err.Error())
		return
	}
	props := plannedProperties
	if comment := namespaceCommentFromModel(state.Comment); comment != "" {
		props[namespacePropertyComment] = comment
	}

	project_id := state.ProjectID.ValueString()
	warehouse_name := state.WarehouseName.ValueString()

	cat, err := r.client.Catalog(ctx, project_id, warehouse_name)
	if api.IsNotFound(err) {
		resp.Diagnostics.AddAttributeError(path.Root("warehouse_name"), "Warehouse not found", fmt.Sprintf("Warehouse %q does not exist in project %s", warehouse_name, project_id))
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Could not create the Iceberg Catalog client", fmt.Sprintf("Unable to initialize the client, %v", err.Error()))
		return
	}

	name := state.Name.ValueString()
	namespace := catalog.ToIdentifier(name)

	if err := cat.CreateNamespace(ctx, namespace, props); err != nil {
		resp.Diagnostics.AddError("REST Catalog API error occurred", fmt.Sprintf("Unable to create namespace %s, %v", name, err.Error()))
		return
	}

	state.ID = types.StringValue(fmt.Sprintf("%s/%s/%s", project_id, warehouse_name, name))

	// Save catalog identity before any optional authorization call.
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
	if err := r.refreshNamespace(ctx, &state); err != nil {
		resp.Diagnostics.AddError("Cannot read created namespace", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
	if state.Protected.ValueBool() {
		warehouseID, err := r.resolveWarehouseID(ctx, &state)
		if err != nil {
			resp.Diagnostics.AddError("Cannot resolve warehouse", err.Error())
			return
		}
		protected, err := r.client.SetNamespaceProtection(ctx, warehouseID, state.NamespaceID.ValueString(), true)
		if err != nil {
			resp.Diagnostics.AddError("Cannot set namespace protection", fmt.Sprintf("Unable to set protection for namespace %q, %v", state.Name.ValueString(), err))
			return
		}
		state.Protected = types.BoolValue(protected)
	} else {
		state.Protected = types.BoolValue(false)
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
	if err := r.setManagedAccess(ctx, &state); err != nil {
		resp.Diagnostics.AddError("Cannot set managed access", err.Error())
		return
	}

	// Log the creation of the resource
	tflog.Debug(ctx, "created a namespace", map[string]any{
		"id": state.ID.ValueString(),
	})

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// Read refreshes the Terraform state with the latest data.
func (r *lakekeeperNamespaceResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state lakekeeperNamespaceResourceModel

	// Read Terraform plan data into the model
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)

	if resp.Diagnostics.HasError() {
		return
	}

	if err := r.refreshNamespace(ctx, &state); err != nil {
		if errors.Is(err, catalog.ErrNoSuchNamespace) {
			r.removeIfDeleted(ctx, &state, resp)
			return
		}
		// The warehouse is gone: Lakekeeper only deletes an empty warehouse, so
		// its namespaces went first.
		if api.IsNotFound(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Cannot read namespace", err.Error())
		return
	}
	if err := r.refreshNamespaceProtection(ctx, &state); err != nil {
		resp.Diagnostics.AddError("Cannot read namespace protection", err.Error())
		return
	}
	if !state.ManagedAccess.IsNull() {
		managed, err := r.client.GetNamespaceManagedAccess(ctx, state.NamespaceID.ValueString())
		if err != nil {
			resp.Diagnostics.AddError("Cannot read managed access", err.Error())
			return
		}
		state.ManagedAccess = types.BoolValue(managed)
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// Updates updates the resource in-place.
func (r *lakekeeperNamespaceResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state lakekeeperNamespaceResourceModel

	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)

	if resp.Diagnostics.HasError() {
		return
	}

	plan.ID = state.ID
	plan.NamespaceID = state.NamespaceID

	plannedPropertiesInput := plan.Properties
	if plannedPropertiesInput.IsNull() || plannedPropertiesInput.IsUnknown() {
		plannedPropertiesInput = state.Properties
	}
	plannedProperties, err := userNamespaceProperties(ctx, plannedPropertiesInput)
	if err != nil {
		resp.Diagnostics.AddAttributeError(path.Root("properties"), "Invalid namespace properties", err.Error())
		return
	}
	currentProperties, err := userNamespaceProperties(ctx, state.Properties)
	if err != nil {
		resp.Diagnostics.AddError("Invalid namespace state", err.Error())
		return
	}
	plannedComment := namespaceCommentFromModel(plan.Comment)
	if plan.Comment.IsNull() || plan.Comment.IsUnknown() {
		plannedComment = namespaceCommentFromModel(state.Comment)
	}
	currentComment := namespaceCommentFromModel(state.Comment)

	updates, removals := namespacePropertyChanges(currentProperties, plannedProperties, currentComment, plannedComment)
	if len(updates) > 0 || len(removals) > 0 {
		cat, err := r.client.Catalog(ctx, state.ProjectID.ValueString(), state.WarehouseName.ValueString())
		if err != nil {
			resp.Diagnostics.AddError("Could not create the Iceberg Catalog client", fmt.Sprintf("Unable to initialize the client, %v", err.Error()))
			return
		}
		if _, err := cat.UpdateNamespaceProperties(ctx, catalog.ToIdentifier(state.Name.ValueString()), removals, updates); err != nil {
			resp.Diagnostics.AddError("Cannot update namespace properties", fmt.Sprintf("Unable to update properties of namespace %s, %v", state.Name.ValueString(), err))
			return
		}
	}

	propsValue, err := namespacePropertiesValue(ctx, plannedProperties)
	if err != nil {
		resp.Diagnostics.AddError("Cannot update namespace properties", fmt.Sprintf("Unable to update properties of namespace %s, %v", state.Name.ValueString(), err))
		return
	}
	plan.Properties = propsValue
	plan.Comment = types.StringValue(plannedComment)

	plannedProtected := false
	if !plan.Protected.IsNull() && !plan.Protected.IsUnknown() {
		plannedProtected = plan.Protected.ValueBool()
	}
	if plannedProtected != state.Protected.ValueBool() {
		warehouseID, err := r.resolveWarehouseID(ctx, &state)
		if err != nil {
			resp.Diagnostics.AddError("Cannot resolve warehouse", err.Error())
			return
		}
		protected, err := r.client.SetNamespaceProtection(ctx, warehouseID, state.NamespaceID.ValueString(), plannedProtected)
		if err != nil {
			resp.Diagnostics.AddError("Cannot set namespace protection", fmt.Sprintf("Unable to set protection for namespace %q, %v", state.Name.ValueString(), err))
			return
		}
		plan.Protected = types.BoolValue(protected)
	} else {
		plan.Protected = types.BoolValue(plannedProtected)
	}

	if err := r.setManagedAccess(ctx, &plan); err != nil {
		resp.Diagnostics.AddError("Cannot set managed access", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

// Deletes removes the resource.
func (r *lakekeeperNamespaceResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state lakekeeperNamespaceResourceModel

	// Read Terraform plan data into the model
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)

	if resp.Diagnostics.HasError() {
		return
	}

	project_id := state.ProjectID.ValueString()
	warehouse_name := state.WarehouseName.ValueString()

	cat, err := r.client.Catalog(ctx, project_id, warehouse_name)
	if api.IsNotFound(err) {
		// The warehouse is gone, and its namespaces with it.
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Could not create the Iceberg Catalog client", fmt.Sprintf("Unable to initialize the client, %v", err.Error()))
		return
	}

	name := state.Name.ValueString()

	warehouseID, err := r.resolveWarehouseID(ctx, &state)
	if err != nil {
		resp.Diagnostics.AddError("Cannot resolve warehouse", err.Error())
		return
	}
	protected, err := r.client.GetNamespaceProtection(ctx, warehouseID, state.NamespaceID.ValueString())
	if err != nil && !api.IsNotFound(err) {
		resp.Diagnostics.AddError("Cannot read namespace protection", err.Error())
		return
	}
	if err == nil && protected {
		resp.Diagnostics.AddError("Namespace is protected", fmt.Sprintf("Namespace %q is protected. Set protected = false in its configuration and apply, then destroy it again.", name))
		return
	}

	if err := cat.DropNamespace(ctx, catalog.ToIdentifier(name)); err != nil {
		if errors.Is(err, catalog.ErrNoSuchNamespace) {
			resp.State.RemoveResource(ctx)
			return
		}
		if namespaceDropConflict(err) {
			resp.Diagnostics.AddError("Cannot delete namespace", fmt.Sprintf("Lakekeeper refused to delete namespace %q. It may be protected or not empty. If it is protected, set protected = false and apply first; otherwise remove its tables, views and child namespaces. Server response: %v", name, err))
			return
		}
		resp.Diagnostics.AddError("REST Catalog API error occurred", fmt.Sprintf("Unable to delete namespace %s, %v", name, err.Error()))
		return
	}

	resp.State.RemoveResource(ctx)
}

// ImportState imports the resource into the Terraform state.
func (r *lakekeeperNamespaceResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	// Expected format: "project_id/warehouse_name/name"
	parts := strings.Split(req.ID, "/")
	if len(parts) != 3 {
		resp.Diagnostics.AddError(
			"Invalid import ID format",
			"Expected format: project_id/warehouse_name/name",
		)
		return
	}

	resp.State.SetAttribute(ctx, path.Root("project_id"), parts[0])
	resp.State.SetAttribute(ctx, path.Root("warehouse_name"), parts[1])
	resp.State.SetAttribute(ctx, path.Root("name"), parts[2])

	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

// removeIfDeleted handles a namespace load that answered "not found". Lakekeeper
// answers the same when the caller may not see the namespace, so a permission
// check confirms the namespace is gone before it leaves state.
func (r *lakekeeperNamespaceResource) removeIfDeleted(ctx context.Context, state *lakekeeperNamespaceResourceModel, resp *resource.ReadResponse) {
	name := state.Name.ValueString()
	exists, err := r.client.NamespaceExists(ctx, state.ProjectID.ValueString(), state.WarehouseName.ValueString(), state.NamespaceID.ValueString(), catalog.ToIdentifier(name))
	if err != nil {
		resp.Diagnostics.AddError("Cannot confirm that the namespace was deleted", fmt.Sprintf("Loading namespace %s answered not found, and checking whether it exists failed: %v", name, err))
		return
	}
	if !exists {
		resp.State.RemoveResource(ctx)
		return
	}
	resp.Diagnostics.AddError("Namespace exists but cannot be read", fmt.Sprintf("Loading namespace %s answered not found, but a permission check shows it exists. The provider's identity has probably lost access to it, for example through a missing authorization tuple. Terraform keeps it in state; restore the access and run Terraform again.", name))
}

func (r *lakekeeperNamespaceResource) resolveWarehouseID(ctx context.Context, state *lakekeeperNamespaceResourceModel) (string, error) {
	return r.client.LookupWarehouseID(ctx, state.ProjectID.ValueString(), state.WarehouseName.ValueString())
}

func (r *lakekeeperNamespaceResource) refreshNamespaceProtection(ctx context.Context, state *lakekeeperNamespaceResourceModel) error {
	warehouseID, err := r.resolveWarehouseID(ctx, state)
	if err != nil {
		return err
	}
	protected, err := r.client.GetNamespaceProtection(ctx, warehouseID, state.NamespaceID.ValueString())
	if err != nil {
		return err
	}
	state.Protected = types.BoolValue(protected)
	return nil
}

// namespaceDropConflict reports whether a namespace drop failed because the
// namespace is protected or not empty. iceberg-go maps HTTP 409 to
// catalog.ErrNamespaceNotEmpty and keeps the server error text, which names the
// protection or conflict.
func namespaceDropConflict(err error) bool {
	if errors.Is(err, catalog.ErrNamespaceNotEmpty) {
		return true
	}
	if err == nil {
		return false
	}
	message := strings.ToLower(err.Error())
	return strings.Contains(message, "conflict") || strings.Contains(message, "protected")
}

func (r *lakekeeperNamespaceResource) refreshNamespace(ctx context.Context, state *lakekeeperNamespaceResourceModel) error {
	cat, err := r.client.Catalog(ctx, state.ProjectID.ValueString(), state.WarehouseName.ValueString())
	if err != nil {
		return err
	}
	props, err := cat.LoadNamespaceProperties(ctx, catalog.ToIdentifier(state.Name.ValueString()))
	if err != nil {
		return err
	}
	id, userProperties, comment, err := namespaceMetadataFromProperties(props)
	if err != nil {
		return err
	}
	propertiesValue, err := namespacePropertiesValue(ctx, userProperties)
	if err != nil {
		return err
	}
	state.NamespaceID = types.StringValue(id)
	state.Properties = propertiesValue
	state.Comment = types.StringValue(comment)
	return nil
}
func (r *lakekeeperNamespaceResource) setManagedAccess(ctx context.Context, state *lakekeeperNamespaceResourceModel) error {
	if state.ManagedAccess.IsNull() {
		return nil
	}
	return r.client.SetNamespaceManagedAccess(ctx, state.NamespaceID.ValueString(), state.ManagedAccess.ValueBool())
}
