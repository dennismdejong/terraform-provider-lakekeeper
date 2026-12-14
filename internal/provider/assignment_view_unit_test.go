package provider

import (
	"context"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// The view role and user assignments run on the shared assignment module.
// These tests drive their real descriptors with the in-memory scope adapter;
// the HTTP shape is covered by the view adapter's own test.

const (
	testViewWarehouse = "6f1d2c3b-4a59-4e6f-8a7b-9c0d1e2f3a4b"
	testViewScope     = "0e5ad4b6-07a1-4e3c-a5b0-6d0c5e1d5a11"
	testViewRole      = "cb6ee351-68ff-4299-87f2-876964f6d8dd"
	testViewUser      = "oidc~team/alice"
)

// testViewAssignment is one view assignment resource under test.
type testViewAssignment struct {
	desc     assignmentDescriptor
	typeName string
	assignee assignmentGrant // kind and ID of the managed assignee; Type unused
	// assigneeAttr, accepted and rejected values for the assignee attribute.
	assigneeAttr       string
	accepted, rejected []string
}

func testViewAssignments() []testViewAssignment {
	return []testViewAssignment{
		{
			desc: viewRoleAssignment, typeName: "lakekeeper_view_role_assignment",
			assignee: role(testViewRole, ""), assigneeAttr: "role_id",
			accepted: []string{testViewRole},
			rejected: []string{"", "readers", "p/" + testViewRole},
		},
		{
			desc: viewUserAssignment, typeName: "lakekeeper_view_user_assignment",
			assignee: user(testViewUser, ""), assigneeAttr: "user_id",
			accepted: []string{testViewUser, "oidc~alice", "kubernetes~a~b"},
			rejected: []string{"", "alice", "~alice", "oidc~"},
		},
	}
}

func (tc testViewAssignment) identity() []string {
	return []string{testViewWarehouse, testViewScope, tc.assignee.AssigneeID}
}

func (tc testViewAssignment) grant(t string) assignmentGrant {
	g := tc.assignee
	g.Type = t
	return g
}

func TestViewAssignmentSchema(t *testing.T) {
	ctx := context.Background()
	for _, tc := range testViewAssignments() {
		t.Run(tc.typeName, func(t *testing.T) {
			r := newTestAssignmentResourceFor(tc.desc, newMemoryScopeAdapter())

			meta := resource.MetadataResponse{}
			r.Metadata(ctx, resource.MetadataRequest{ProviderTypeName: "lakekeeper"}, &meta)
			if meta.TypeName != tc.typeName {
				t.Fatalf("type name %q", meta.TypeName)
			}

			s := testSchema(t, r)
			if got := s.Attributes["id"].GetMarkdownDescription(); !strings.Contains(got, "{{warehouse_id}}/{{view_id}}/{{"+tc.assigneeAttr+"}}") {
				t.Errorf("id description %q", got)
			}
			if !strings.Contains(s.MarkdownDescription, "update_view_assignments") {
				t.Errorf("description lacks the upstream API link:\n%s", s.MarkdownDescription)
			}

			for _, attrCase := range []struct {
				attr               string
				accepted, rejected []string
			}{
				{"warehouse_id", []string{testViewWarehouse}, []string{"", "my-warehouse", "p/" + testViewWarehouse}},
				{"view_id", []string{testViewScope}, []string{"", "my.view", testViewWarehouse + "/" + testViewScope}},
				{tc.assigneeAttr, tc.accepted, tc.rejected},
			} {
				attr := s.Attributes[attrCase.attr].(schema.StringAttribute)
				if !attr.Required {
					t.Errorf("%s must be required", attrCase.attr)
				}
				for _, v := range append(slices.Clone(attrCase.accepted), attrCase.rejected...) {
					resp := validator.StringResponse{}
					for _, val := range attr.Validators {
						val.ValidateString(ctx, validator.StringRequest{Path: path.Root(attrCase.attr), ConfigValue: types.StringValue(v)}, &resp)
					}
					if want := slices.Contains(attrCase.rejected, v); resp.Diagnostics.HasError() != want {
						t.Errorf("%s %q: rejected=%v, want %v", attrCase.attr, v, resp.Diagnostics.HasError(), want)
					}
				}
			}

			grantsAttr := s.Attributes["assignments"].(schema.SetAttribute)
			for _, g := range []struct {
				grants []string
				ok     bool
			}{
				{[]string{"ownership", "pass_grants", "manage_grants", "describe", "select", "write", "modify", "manage_tags"}, true},
				{[]string{}, true},
				{[]string{"select", "create"}, false},
				{[]string{"select", "project_admin"}, false},
			} {
				set, _ := types.SetValueFrom(ctx, types.StringType, g.grants)
				resp := validator.SetResponse{}
				for _, v := range grantsAttr.Validators {
					v.ValidateSet(ctx, validator.SetRequest{Path: path.Root("assignments"), ConfigValue: set}, &resp)
				}
				if resp.Diagnostics.HasError() == g.ok {
					t.Errorf("grants %v: want ok=%v, got %v", g.grants, g.ok, resp.Diagnostics)
				}
			}
		})
	}
}

func TestViewAssignmentLifecycle(t *testing.T) {
	for _, tc := range testViewAssignments() {
		others := testOtherGrants(tc.assignee.AssigneeKind, tc.assignee.AssigneeID, "select")
		t.Run(tc.typeName, func(t *testing.T) {
			t.Run("create grants on the view scope", func(t *testing.T) {
				m := newMemoryScopeAdapter(others...)
				r := newTestAssignmentResourceFor(tc.desc, m)
				resp := testCreateFor(t, r, tc.identity(), "ownership", "select")
				if resp.Diagnostics.HasError() {
					t.Fatal(resp.Diagnostics)
				}
				if len(m.applies) != 1 {
					t.Fatalf("want one write request, got %d", len(m.applies))
				}
				if want := (assignmentScope{"warehouse_id": testViewWarehouse, "view_id": testViewScope}); !reflect.DeepEqual(m.applies[0].scope, want) {
					t.Fatalf("scope %v, want %v", m.applies[0].scope, want)
				}
				if got := m.grantsOf(tc.assignee.AssigneeKind, tc.assignee.AssigneeID); !reflect.DeepEqual(got, []string{"ownership", "select"}) {
					t.Fatalf("server grants %v", got)
				}
				assertOtherGrantsUntouched(t, m, others, tc.assignee.AssigneeKind, tc.assignee.AssigneeID)
				assertStateFor(t, r, resp.State, tc.identity(), "ownership", "select")
			})

			t.Run("create refuses existing grants", func(t *testing.T) {
				m := newMemoryScopeAdapter(append(others, tc.grant("describe"))...)
				r := newTestAssignmentResourceFor(tc.desc, m)
				resp := testCreateFor(t, r, tc.identity(), "select")
				if !resp.Diagnostics.HasError() || len(m.applies) != 0 || !resp.State.Raw.IsNull() {
					t.Fatalf("diags %v, writes %d, state %v", resp.Diagnostics, len(m.applies), resp.State.Raw)
				}
			})

			t.Run("update reconciles in one request", func(t *testing.T) {
				m := newMemoryScopeAdapter(append(others, tc.grant("ownership"))...)
				r := newTestAssignmentResourceFor(tc.desc, m)
				resp := testUpdateFor(t, r, testStateFor(t, r, tc.identity(), "ownership"), tc.identity(), "select", "modify")
				if resp.Diagnostics.HasError() || len(m.applies) != 1 {
					t.Fatalf("diags %v, writes %d", resp.Diagnostics, len(m.applies))
				}
				if got := m.grantsOf(tc.assignee.AssigneeKind, tc.assignee.AssigneeID); !reflect.DeepEqual(got, []string{"modify", "select"}) {
					t.Fatalf("server grants %v", got)
				}
				assertOtherGrantsUntouched(t, m, others, tc.assignee.AssigneeKind, tc.assignee.AssigneeID)
				assertStateFor(t, r, resp.State, tc.identity(), "modify", "select")
			})

			for _, fail := range []bool{false, true} {
				name := "delete removes state"
				if fail {
					name = "failed delete keeps state"
				}
				t.Run(name, func(t *testing.T) {
					m := newMemoryScopeAdapter(append(others, tc.grant("select"))...)
					if fail {
						m.applyErr = errTestWrite
					}
					r := newTestAssignmentResourceFor(tc.desc, m)
					resp := testDelete(t, r, testStateFor(t, r, tc.identity(), "select"))
					if resp.Diagnostics.HasError() != fail || resp.State.Raw.IsNull() == fail {
						t.Fatalf("diags %v, state %v", resp.Diagnostics, resp.State.Raw)
					}
					if !fail && len(m.grantsOf(tc.assignee.AssigneeKind, tc.assignee.AssigneeID)) != 0 {
						t.Fatal("grants left after delete")
					}
					assertOtherGrantsUntouched(t, m, others, tc.assignee.AssigneeKind, tc.assignee.AssigneeID)
				})
			}
		})
	}
}

func TestViewAssignmentImport(t *testing.T) {
	for _, tc := range testViewAssignments() {
		t.Run(tc.typeName, func(t *testing.T) {
			r := newTestAssignmentResourceFor(tc.desc, newMemoryScopeAdapter())
			id := testViewWarehouse + "/" + testViewScope + "/" + tc.assignee.AssigneeID
			resp := testImport(t, r, id)
			if resp.Diagnostics.HasError() {
				t.Fatal(resp.Diagnostics)
			}
			s := testStateValuesOf(t, r, resp.State)
			want := map[string]string{"warehouse_id": testViewWarehouse, "view_id": testViewScope, tc.assigneeAttr: tc.assignee.AssigneeID}
			if s.id != id || !reflect.DeepEqual(s.identity, want) {
				t.Fatalf("state %+v", s)
			}
			for _, bad := range []string{"", testViewWarehouse + "/" + testViewScope, testViewWarehouse + "//" + tc.assignee.AssigneeID, "/" + testViewScope + "/" + tc.assignee.AssigneeID} {
				if resp := testImport(t, r, bad); !resp.Diagnostics.HasError() {
					t.Errorf("import %q accepted", bad)
				}
			}
		})
	}
}
