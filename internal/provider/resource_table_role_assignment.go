package provider

import (
	"github.com/lakekeeper/terraform-provider-lakekeeper/internal/provider/api"
)

func init() {
	registerResource(newAssignmentResource(tableRoleAssignment))
}

// tableRoleAssignment manages the direct grants of one role on a table.
var tableRoleAssignment = assignmentDescriptor{
	TypeName:     "table_role_assignment",
	ScopeNoun:    "table",
	ExtraIDParts: []assignmentAttribute{uuidAttribute(warehouseIDAttributeName, "The ID of the warehouse containing the table.")},
	Scope:        uuidAttribute(tableIDAttributeName, "The ID of the table."),
	AssigneeKind: roleAssignee,
	Assignee:     uuidAttribute("role_id", "The ID of the role."),
	GrantTypes:   tableGrantTypes,
	Notes: "Requires Lakekeeper's OpenFGA authorization backend. " +
		"A missing permissions endpoint is an error, including with allow-all.",
	NewAdapter: newTableScopeAdapter,
}

// tableGrantTypes lists the grant types at the table scope, shared by the
// table role and user assignment resources.
var tableGrantTypes = []string{
	api.TableAssignmentOwnership,
	api.TableAssignmentPassGrants,
	api.TableAssignmentManageGrants,
	api.TableAssignmentDescribe,
	api.TableAssignmentSelect,
	api.TableAssignmentWrite,
	api.TableAssignmentModify,
	api.TableAssignmentManageTags,
}
