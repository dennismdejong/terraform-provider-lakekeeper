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

// The namespace user assignment runs on the shared assignment module. These
// tests drive its real descriptor with the in-memory scope adapter; the HTTP
// shape is covered by the namespace adapter's own test.

const testNSUsername = "oidc~team/alice"

var testNSUserIdentity = []string{testNSProject, testNSNamespace, testNSUsername}

// testNSUserOtherGrants are held by other assignees on the namespace and must never change.
func testNSUserOtherGrants() []assignmentGrant {
	return testOtherGrants(userAssignee, testNSUsername, "select")
}

func TestNamespaceUserAssignmentSchema(t *testing.T) {
	ctx := context.Background()
	r := newTestAssignmentResourceFor(namespaceUserAssignment, newMemoryScopeAdapter())

	meta := resource.MetadataResponse{}
	r.Metadata(ctx, resource.MetadataRequest{ProviderTypeName: "lakekeeper"}, &meta)
	if meta.TypeName != "lakekeeper_namespace_user_assignment" {
		t.Fatalf("type name %q", meta.TypeName)
	}

	s := testSchema(t, r)
	for _, want := range []string{"OpenFGA", "descendants", "allow-all"} {
		if !strings.Contains(s.MarkdownDescription, want) {
			t.Errorf("description lacks %q:\n%s", want, s.MarkdownDescription)
		}
	}
	if got := s.Attributes["id"].GetMarkdownDescription(); !strings.Contains(got, "{{project_id}}/{{namespace_id}}/{{user_id}}") {
		t.Errorf("id description %q", got)
	}

	for _, tc := range []struct {
		attr     string
		accepted []string
		rejected []string
	}{
		{"project_id", []string{testNSProject, "00000000-0000-0000-0000-000000000000"}, []string{"", "a/b", "a b"}},
		{"namespace_id", []string{testNSNamespace}, []string{"", "my.namespace", testNSProject + "/" + testNSNamespace}},
		{"user_id", []string{testNSUsername, "oidc~alice"}, []string{"", "alice", "~alice", "oidc~"}},
	} {
		attr := s.Attributes[tc.attr].(schema.StringAttribute)
		if !attr.Required {
			t.Errorf("%s must be required", tc.attr)
		}
		for _, v := range append(slices.Clone(tc.accepted), tc.rejected...) {
			resp := validator.StringResponse{}
			for _, val := range attr.Validators {
				val.ValidateString(ctx, validator.StringRequest{Path: path.Root(tc.attr), ConfigValue: types.StringValue(v)}, &resp)
			}
			if want := slices.Contains(tc.rejected, v); resp.Diagnostics.HasError() != want {
				t.Errorf("%s %q: rejected=%v, want %v", tc.attr, v, resp.Diagnostics.HasError(), want)
			}
		}
	}

	grantsAttr := s.Attributes["assignments"].(schema.SetAttribute)
	for _, tc := range []struct {
		grants []string
		ok     bool
	}{
		{[]string{"ownership", "pass_grants", "manage_grants", "describe", "select", "create", "write", "modify", "manage_tags"}, true},
		{[]string{}, true},
		{[]string{"select", "project_admin"}, false},
		{[]string{"drop"}, false},
	} {
		set, _ := types.SetValueFrom(ctx, types.StringType, tc.grants)
		resp := validator.SetResponse{}
		for _, v := range grantsAttr.Validators {
			v.ValidateSet(ctx, validator.SetRequest{Path: path.Root("assignments"), ConfigValue: set}, &resp)
		}
		if resp.Diagnostics.HasError() == tc.ok {
			t.Errorf("grants %v: want ok=%v, got %v", tc.grants, tc.ok, resp.Diagnostics)
		}
	}
}

func TestNamespaceUserAssignmentCreate(t *testing.T) {
	t.Run("grants on the namespace scope and keeps other principals", func(t *testing.T) {
		m := newMemoryScopeAdapter(testNSUserOtherGrants()...)
		r := newTestAssignmentResourceFor(namespaceUserAssignment, m)
		resp := testCreateFor(t, r, testNSUserIdentity, "select", "describe")
		if resp.Diagnostics.HasError() {
			t.Fatal(resp.Diagnostics)
		}
		if len(m.applies) != 1 {
			t.Fatalf("want one write request, got %d", len(m.applies))
		}
		if want := (assignmentScope{"project_id": testNSProject, "namespace_id": testNSNamespace}); !reflect.DeepEqual(m.applies[0].scope, want) {
			t.Fatalf("scope %v, want %v", m.applies[0].scope, want)
		}
		if got := m.grantsOf(userAssignee, testNSUsername); !reflect.DeepEqual(got, []string{"describe", "select"}) {
			t.Fatalf("server grants %v", got)
		}
		assertOtherGrantsUntouched(t, m, testNSUserOtherGrants(), userAssignee, testNSUsername)
		assertStateFor(t, r, resp.State, testNSUserIdentity, "describe", "select")
	})

	t.Run("refuses existing grants", func(t *testing.T) {
		m := newMemoryScopeAdapter(append(testNSUserOtherGrants(), user(testNSUsername, "ownership"))...)
		r := newTestAssignmentResourceFor(namespaceUserAssignment, m)
		resp := testCreateFor(t, r, testNSUserIdentity, "select")
		if !resp.Diagnostics.HasError() || len(m.applies) != 0 || !resp.State.Raw.IsNull() {
			t.Fatalf("diags %v, writes %d, state %v", resp.Diagnostics, len(m.applies), resp.State.Raw)
		}
	})
}

func TestNamespaceUserAssignmentReconcile(t *testing.T) {
	m := newMemoryScopeAdapter(append(testNSUserOtherGrants(), user(testNSUsername, "ownership"))...)
	r := newTestAssignmentResourceFor(namespaceUserAssignment, m)
	state := testStateFor(t, r, testNSUserIdentity, "ownership")

	resp := testUpdateFor(t, r, state, testNSUserIdentity, "select")
	if resp.Diagnostics.HasError() || len(m.applies) != 1 {
		t.Fatalf("diags %v, writes %d", resp.Diagnostics, len(m.applies))
	}
	if got := m.grantsOf(userAssignee, testNSUsername); !slices.Equal(got, []string{"select"}) {
		t.Fatalf("server grants %v", got)
	}
	assertOtherGrantsUntouched(t, m, testNSUserOtherGrants(), userAssignee, testNSUsername)
	assertStateFor(t, r, resp.State, testNSUserIdentity, "select")
}

func TestNamespaceUserAssignmentImport(t *testing.T) {
	r := newTestAssignmentResourceFor(namespaceUserAssignment, newMemoryScopeAdapter())
	id := testNSProject + "/" + testNSNamespace + "/" + testNSUsername
	resp := testImport(t, r, id)
	if resp.Diagnostics.HasError() {
		t.Fatal(resp.Diagnostics)
	}
	s := testStateValuesOf(t, r, resp.State)
	want := map[string]string{"project_id": testNSProject, "namespace_id": testNSNamespace, "user_id": testNSUsername}
	if s.id != id || !reflect.DeepEqual(s.identity, want) {
		t.Fatalf("state %+v", s)
	}
	for _, bad := range []string{testNSNamespace + "/" + testNSUsername, testNSProject + "//" + testNSUsername, "", testNSProject + "/not-a-uuid/" + testNSUsername, "p.x/" + testNSNamespace + "/" + testNSUsername, testNSProject + "/" + testNSNamespace + "/alice"} {
		if resp := testImport(t, r, bad); !resp.Diagnostics.HasError() {
			t.Errorf("import %q accepted", bad)
		}
	}
}

// Ensure the user assignment shares the namespace grant types list with the
// role assignment, so both accept the same values.
func TestNamespaceAssignmentsShareGrantTypes(t *testing.T) {
	if !reflect.DeepEqual(namespaceRoleAssignment.GrantTypes, namespaceUserAssignment.GrantTypes) {
		t.Fatalf("role grant types %v, user grant types %v", namespaceRoleAssignment.GrantTypes, namespaceUserAssignment.GrantTypes)
	}
}
