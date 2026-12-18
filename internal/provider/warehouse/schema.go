package warehouse

import (
	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/setvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	dschema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	rschema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/setplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/lakekeeper/terraform-provider-lakekeeper/internal/provider/api"
)

// ResourceSchema returns the lakekeeper_warehouse resource schema.
func ResourceSchema() rschema.Schema {
	return rschema.Schema{
		MarkdownDescription: `The ` + "`lakekeeper_warehouse`" + ` resource allows to manage the lifecycle of a lakekeeper warehouse.

**Upstream API**: [Lakekeeper REST API docs](https://docs.lakekeeper.io/docs/nightly/api/management/#tag/warehouse)`,
		Attributes: map[string]rschema.Attribute{
			"id": rschema.StringAttribute{
				MarkdownDescription: "The internal ID of this resource. In the form: `{{project_id}}/{{warehouse_id}}`",
				Computed:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"warehouse_id": rschema.StringAttribute{
				MarkdownDescription: "The ID of the warehouse.",
				Computed:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"name": rschema.StringAttribute{
				MarkdownDescription: `Name of the warehouse to create. Must be unique within a project and may not contain "/"`,
				Required:            true,
				Validators:          []validator.String{stringvalidator.LengthAtLeast(1)},
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"project_id": rschema.StringAttribute{
				MarkdownDescription: "The project ID to which the warehouse belongs.",
				Required:            true,
				Validators:          []validator.String{stringvalidator.LengthAtLeast(1)},
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"protected": rschema.BoolAttribute{
				MarkdownDescription: "Whether the warehouse is protected from being deleted. While it is `true`, destroying or replacing the warehouse fails: set it to `false` and apply first. Default is `false`.",
				Optional:            true,
				Computed:            true,
				Default:             booldefault.StaticBool(false),
				PlanModifiers: []planmodifier.Bool{
					boolplanmodifier.UseStateForUnknown(),
				},
			},
			"active": rschema.BoolAttribute{
				MarkdownDescription: "Whether the warehouse is active. Default is `true`.",
				Optional:            true,
				Computed:            true,
				Default:             booldefault.StaticBool(true),
				PlanModifiers: []planmodifier.Bool{
					boolplanmodifier.UseStateForUnknown(),
				},
			},
			"managed_access": rschema.BoolAttribute{
				MarkdownDescription: "Whether the managed access is configured on this warehouse. Default is `false`.",
				Computed:            true,
				Optional:            true,
				Default:             booldefault.StaticBool(false),
				PlanModifiers: []planmodifier.Bool{
					boolplanmodifier.UseStateForUnknown(),
				},
			},
			"allowed_format_versions": rschema.SetAttribute{
				ElementType:         types.Int64Type,
				Optional:            true,
				Computed:            true,
				MarkdownDescription: "Set of Iceberg table format versions that may be created in, or upgraded to, within this warehouse. Must be a non-empty subset of `[1, 2, 3]`. When omitted on create, the server allows all versions.",
				Validators: []validator.Set{
					setvalidator.SizeAtLeast(1),
					setvalidator.ValueInt64sAre(int64validator.OneOf(1, 2, 3)),
				},
				PlanModifiers: []planmodifier.Set{setplanmodifier.UseStateForUnknown()},
			},
			"default_format_version": rschema.Int64Attribute{
				Optional:            true,
				Computed:            true,
				MarkdownDescription: "Default Iceberg table format version applied when a create-table request does not specify one. Must be a member of `allowed_format_versions`. When omitted, the server resolves it to v2 if allowed, otherwise the highest allowed version.",
				Validators:          []validator.Int64{int64validator.OneOf(1, 2, 3)},
				PlanModifiers:       []planmodifier.Int64{int64planmodifier.UseStateForUnknown()},
			},
			"managed_by": rschema.StringAttribute{
				Optional:            true,
				Computed:            true,
				MarkdownDescription: "Who manages the warehouse's specification: `self-managed` leaves it mutable by the warehouse's owners; `instance-admin` restricts spec changes to instance administrators. Default is `self-managed`. Creating an `instance-admin` warehouse or setting or clearing this attribute requires instance-admin privilege.",
				Validators:          []validator.String{stringvalidator.OneOf(api.WarehouseManagedBySelfManaged, api.WarehouseManagedByInstanceAdmin)},
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"delete_profile":  deleteProfileResourceSchema(),
			"storage_profile": storageProfileResourceSchema(),
		},
	}
}

// DataSourceSchema returns the lakekeeper_warehouse data source schema.
func DataSourceSchema() dschema.Schema {
	return dschema.Schema{
		MarkdownDescription: `The ` + "`lakekeeper_warehouse`" + ` data source retrieves information about a warehouse.

**Upstream API**: [Lakekeeper REST API docs](https://docs.lakekeeper.io/docs/nightly/api/management/#tag/warehouse/operation/get_warehouse)`,

		Attributes: map[string]dschema.Attribute{
			"id": dschema.StringAttribute{
				MarkdownDescription: "The internal ID the warehouse. In the form: {{project_id}}/{{warehouse_id}}",
				Computed:            true,
			},
			"warehouse_id": dschema.StringAttribute{
				MarkdownDescription: "The ID the warehouse.",
				Required:            true,
			},
			"project_id": dschema.StringAttribute{
				MarkdownDescription: "The project ID to which the warehouse belongs.",
				Required:            true,
			},
			"name": dschema.StringAttribute{
				MarkdownDescription: "Name of the warehouse.",
				Computed:            true,
			},
			"protected": dschema.BoolAttribute{
				MarkdownDescription: "Whether the warehouse is protected from being deleted.",
				Computed:            true,
			},
			"active": dschema.BoolAttribute{
				MarkdownDescription: "Whether the warehouse is active.",
				Computed:            true,
			},
			"managed_access": dschema.BoolAttribute{
				MarkdownDescription: "Whether managed access is active for this warehouse.",
				Computed:            true,
			},
			"allowed_format_versions": dschema.SetAttribute{
				ElementType:         types.Int64Type,
				Computed:            true,
				MarkdownDescription: "Set of Iceberg table format versions that may be created in, or upgraded to, within this warehouse. Must be a non-empty subset of `[1, 2, 3]`. When omitted on create, the server allows all versions.",
			},
			"default_format_version": dschema.Int64Attribute{
				Computed:            true,
				MarkdownDescription: "Default Iceberg table format version applied when a create-table request does not specify one. Must be a member of `allowed_format_versions`. When omitted, the server resolves it to v2 if allowed, otherwise the highest allowed version.",
			},
			"managed_by": dschema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Who manages the warehouse's specification: `self-managed` leaves it mutable by the warehouse's owners; `instance-admin` restricts spec changes to instance administrators. Default is `self-managed`. Creating an `instance-admin` warehouse or setting or clearing this attribute requires instance-admin privilege.",
			},
			"storage_profile": storageProfileDataSourceSchema(),
			"delete_profile":  deleteProfileDataSourceSchema(),
		},
	}
}
