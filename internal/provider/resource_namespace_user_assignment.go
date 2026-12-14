package provider

func init() {
	registerResource(newAssignmentResource(namespaceUserAssignment))
}

// namespaceUserAssignment manages the direct grants of one user on a namespace.
var namespaceUserAssignment = assignmentDescriptor{
	TypeName:     "namespace_user_assignment",
	ScopeNoun:    "namespace",
	ExtraIDParts: []assignmentAttribute{projectIDAttribute("The ID of the project containing both the namespace and the user.")},
	Scope:        uuidAttribute(namespaceIDAttributeName, "The ID of the namespace, available as `lakekeeper_namespace.<name>.namespace_id`."),
	AssigneeKind: userAssignee,
	Assignee:     userIDAttribute("user_id", "The ID of the user, in the form `<idp>~<subject>`."),
	GrantTypes:   namespaceGrantTypes,
	Notes: "Requires Lakekeeper's OpenFGA authorization backend. " +
		"Namespace grants apply to descendants according to Lakekeeper's authorization model. " +
		"A missing permissions endpoint is an error, including with allow-all.",
	NewAdapter: newNamespaceScopeAdapter,
}
