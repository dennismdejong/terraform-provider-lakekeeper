package provider

func init() {
	registerResource(newAssignmentResource(tableUserAssignment))
}

// tableUserAssignment manages the direct grants of one user on a table.
var tableUserAssignment = assignmentDescriptor{
	TypeName:     "table_user_assignment",
	ScopeNoun:    "table",
	ExtraIDParts: []assignmentAttribute{uuidAttribute(warehouseIDAttributeName, "The ID of the warehouse containing the table.")},
	Scope:        uuidAttribute(tableIDAttributeName, "The ID of the table."),
	AssigneeKind: userAssignee,
	Assignee:     userIDAttribute("user_id", "The ID of the user, in the form `<idp>~<subject>`."),
	GrantTypes:   tableGrantTypes,
	Notes: "Requires Lakekeeper's OpenFGA authorization backend. " +
		"A missing permissions endpoint is an error, including with allow-all.",
	NewAdapter: newTableScopeAdapter,
}
