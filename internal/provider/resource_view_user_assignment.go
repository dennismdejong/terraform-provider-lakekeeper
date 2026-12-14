package provider

func init() {
	registerResource(newAssignmentResource(viewUserAssignment))
}

// viewUserAssignment manages the direct grants of one user on a view.
var viewUserAssignment = assignmentDescriptor{
	TypeName:     "view_user_assignment",
	ScopeNoun:    "view",
	ExtraIDParts: []assignmentAttribute{uuidAttribute(warehouseIDAttributeName, "The ID of the warehouse containing the view.")},
	Scope:        uuidAttribute(viewIDAttributeName, "The ID of the view."),
	AssigneeKind: userAssignee,
	Assignee:     userIDAttribute("user_id", "The ID of the user, in the form `<idp>~<subject>`."),
	GrantTypes:   viewGrantTypes,
	Notes: "Requires Lakekeeper's OpenFGA authorization backend. " +
		"A missing permissions endpoint is an error, including with allow-all.",
	NewAdapter: newViewScopeAdapter,
}
