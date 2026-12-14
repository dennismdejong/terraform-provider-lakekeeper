package provider

import (
	"github.com/lakekeeper/terraform-provider-lakekeeper/internal/provider/api"
)

func init() {
	registerResource(newAssignmentResource(viewRoleAssignment))
}

// viewRoleAssignment manages the direct grants of one role on a view.
var viewRoleAssignment = assignmentDescriptor{
	TypeName:     "view_role_assignment",
	ScopeNoun:    "view",
	ExtraIDParts: []assignmentAttribute{uuidAttribute(warehouseIDAttributeName, "The ID of the warehouse containing the view.")},
	Scope:        uuidAttribute(viewIDAttributeName, "The ID of the view."),
	AssigneeKind: roleAssignee,
	Assignee:     uuidAttribute("role_id", "The ID of the role."),
	GrantTypes:   viewGrantTypes,
	Notes: "Requires Lakekeeper's OpenFGA authorization backend. " +
		"A missing permissions endpoint is an error, including with allow-all.",
	NewAdapter: newViewScopeAdapter,
}

// viewGrantTypes lists the grant types at the view scope, shared by the view
// role and user assignment resources.
var viewGrantTypes = []string{
	api.ViewAssignmentOwnership,
	api.ViewAssignmentPassGrants,
	api.ViewAssignmentManageGrants,
	api.ViewAssignmentDescribe,
	api.ViewAssignmentSelect,
	api.ViewAssignmentWrite,
	api.ViewAssignmentModify,
	api.ViewAssignmentManageTags,
}
