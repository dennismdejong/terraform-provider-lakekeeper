package provider

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	errTabularNotFound  = errors.New("tabular not found")
	errTabularAmbiguous = errors.New("tabular name is ambiguous")
)

// tabularEntryModel is one tabular (table, view or generic table) entry in the
// tables, views and tabular lookup data sources.
type tabularEntryModel struct {
	ID        types.String `tfsdk:"id"`
	Type      types.String `tfsdk:"type"`
	Namespace types.String `tfsdk:"namespace"`
	Name      types.String `tfsdk:"name"`
}

// tabularEntryAttributes returns the schema attributes shared by the nested
// tabular entries. The type values are literal strings so this helper does not
// depend on the API types package.
func tabularEntryAttributes() map[string]schema.Attribute {
	return map[string]schema.Attribute{
		"id":        schema.StringAttribute{Computed: true, MarkdownDescription: "Lakekeeper UUID of the tabular. Use it wherever a management endpoint addresses a tabular by ID."},
		"type":      schema.StringAttribute{Computed: true, MarkdownDescription: "Tabular type: `table`, `view` or `generic-table`."},
		"namespace": schema.StringAttribute{Computed: true, MarkdownDescription: "Dotted namespace path, including all parent levels. A level can itself contain `.`, so this dotted form is ambiguous and may not round-trip through inputs that split on `.`, such as `lakekeeper_tables`, `lakekeeper_views` or `lakekeeper_namespace`."},
		"name":      schema.StringAttribute{Computed: true, MarkdownDescription: "Tabular name within the namespace."},
	}
}

// tabularEntryObjectType returns the object type that matches
// tabularEntryAttributes for use in nested list attributes and values.
func tabularEntryObjectType() types.ObjectType {
	attrs := tabularEntryAttributes()
	attrTypes := make(map[string]attr.Type, len(attrs))
	for name, attribute := range attrs {
		attrTypes[name] = attribute.GetType()
	}
	return types.ObjectType{AttrTypes: attrTypes}
}

// tabularEntryList builds a nested list value matching tabularEntryObjectType.
// An empty entries slice produces an empty list rather than a null list.
func tabularEntryList(ctx context.Context, entries []tabularEntryModel) (types.List, diag.Diagnostics) {
	objType := tabularEntryObjectType()
	if len(entries) == 0 {
		return types.ListValueMust(objType, []attr.Value{}), nil
	}
	return types.ListValueFrom(ctx, objType, entries)
}

// tabularLookupError explains a failed name lookup and wraps a sentinel error so
// callers can tell a missing name from an ambiguous one.
type tabularLookupError struct {
	sentinel error
	name     string
	ids      []string
}

func (e *tabularLookupError) Error() string {
	if e.sentinel == errTabularAmbiguous {
		return fmt.Sprintf("multiple tabulars with name %q: %s", e.name, strings.Join(e.ids, ", "))
	}
	return fmt.Sprintf("no tabular with name %q", e.name)
}

func (e *tabularLookupError) Unwrap() error { return e.sentinel }

// findTabularByName returns the ID of the single entry whose name matches name
// exactly. It is an error when name is empty, when no entry matches (wrapping
// errTabularNotFound), or when more than one entry matches (wrapping
// errTabularAmbiguous and carrying the matched IDs). Callers pass the entries of
// a single namespace, where names identify a tabular uniquely.
func findTabularByName(entries []tabularEntryModel, name string) (types.String, error) {
	if name == "" {
		return types.StringNull(), fmt.Errorf("tabular name must not be empty")
	}
	matches := make([]tabularEntryModel, 0, 1)
	for _, entry := range entries {
		if entry.Name.ValueString() == name {
			matches = append(matches, entry)
		}
	}
	switch len(matches) {
	case 0:
		return types.StringNull(), &tabularLookupError{sentinel: errTabularNotFound, name: name}
	case 1:
		return matches[0].ID, nil
	default:
		ids := make([]string, 0, len(matches))
		for _, match := range matches {
			ids = append(ids, match.ID.ValueString())
		}
		return types.StringNull(), &tabularLookupError{sentinel: errTabularAmbiguous, name: name, ids: ids}
	}
}
