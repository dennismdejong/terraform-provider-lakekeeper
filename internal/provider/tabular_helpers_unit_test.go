package provider

import (
	"errors"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/types"
)

func tabularTestEntry(id, typ, namespace, name string) tabularEntryModel {
	return tabularEntryModel{
		ID:        types.StringValue(id),
		Type:      types.StringValue(typ),
		Namespace: types.StringValue(namespace),
		Name:      types.StringValue(name),
	}
}

func TestTabularEntryList(t *testing.T) {
	ctx := t.Context()

	empty, diags := tabularEntryList(ctx, nil)
	if diags.HasError() {
		t.Fatalf("unexpected diagnostics: %v", diags)
	}
	if empty.IsNull() || empty.IsUnknown() || len(empty.Elements()) != 0 {
		t.Fatalf("empty list = %v, want a non-null empty list", empty)
	}

	entries := []tabularEntryModel{
		tabularTestEntry("11111111-1111-4111-8111-111111111111", "table", "a.b", "orders"),
		tabularTestEntry("22222222-2222-4222-8222-222222222222", "view", "a.b", "recent_orders"),
	}
	list, diags := tabularEntryList(ctx, entries)
	if diags.HasError() {
		t.Fatalf("unexpected diagnostics: %v", diags)
	}
	if len(list.Elements()) != len(entries) {
		t.Fatalf("list has %d elements, want %d", len(list.Elements()), len(entries))
	}
	first, ok := list.Elements()[0].(types.Object)
	if !ok {
		t.Fatalf("first element is %T, want types.Object", list.Elements()[0])
	}
	attrs := first.Attributes()
	if attrs["id"] != types.StringValue(entries[0].ID.ValueString()) ||
		attrs["type"] != types.StringValue("table") ||
		attrs["namespace"] != types.StringValue("a.b") ||
		attrs["name"] != types.StringValue("orders") {
		t.Fatalf("first element = %v, want %+v", attrs, entries[0])
	}
}

func TestTabularFindByName(t *testing.T) {
	entries := []tabularEntryModel{
		tabularTestEntry("11111111-1111-4111-8111-111111111111", "table", "a.b", "orders"),
		tabularTestEntry("22222222-2222-4222-8222-222222222222", "view", "a.b", "recent_orders"),
	}

	id, err := findTabularByName(entries, "recent_orders")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if id != entries[1].ID {
		t.Fatalf("id = %v, want %v", id, entries[1].ID)
	}

	for _, tc := range []struct {
		name      string
		nameQuery string
		entries   []tabularEntryModel
		wantErr   error
		want      string
	}{
		{"not found", "missing", entries, errTabularNotFound, "no tabular with name"},
		{"partial name does not match", "orders_", entries, errTabularNotFound, "no tabular with name"},
		{"empty name", "", entries, nil, "must not be empty"},
		{"empty entries", "orders", nil, errTabularNotFound, "no tabular with name"},
		{"ambiguous", "orders", append(entries, tabularTestEntry("33333333-3333-4333-8333-333333333333", "table", "a.b", "orders")), errTabularAmbiguous, "multiple tabulars with name"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := findTabularByName(tc.entries, tc.nameQuery)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error = %v, want it to contain %q", err, tc.want)
			}
			if tc.wantErr != nil && !errors.Is(err, tc.wantErr) {
				t.Fatalf("error = %v, want it to wrap %v", err, tc.wantErr)
			}
			if !got.IsNull() {
				t.Fatalf("id = %v, want null on error", got)
			}
		})
	}
}
