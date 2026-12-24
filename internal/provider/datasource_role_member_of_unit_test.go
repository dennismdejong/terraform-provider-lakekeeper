package provider

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/lakekeeper/terraform-provider-lakekeeper/internal/provider/api"
)

const (
	roleMemberOfTestProject = "11111111-1111-4111-8111-111111111111"
	roleMemberOfTestRole    = "22222222-2222-4222-8222-222222222222"
	roleMemberOfTestParentA = "33333333-3333-4333-8333-333333333333"
	roleMemberOfTestParentB = "44444444-4444-4444-8444-444444444444"
	roleMemberOfTestParentC = "55555555-5555-4555-8555-555555555555"
)

func roleMemberOfTestSchema(t *testing.T, d *lakekeeperRoleMemberOfDataSource) schema.Schema {
	t.Helper()
	var resp datasource.SchemaResponse
	d.Schema(context.Background(), datasource.SchemaRequest{}, &resp)
	if resp.Diagnostics.HasError() {
		t.Fatal(resp.Diagnostics)
	}
	return resp.Schema
}

func roleMemberOfTestValidateString(attr schema.StringAttribute, value string) diag.Diagnostics {
	resp := validator.StringResponse{}
	for _, v := range attr.Validators {
		v.ValidateString(context.Background(), validator.StringRequest{
			Path:        path.Root("test"),
			ConfigValue: types.StringValue(value),
		}, &resp)
	}
	return resp.Diagnostics
}

type roleMemberOfTestRequest struct {
	Method    string
	Path      string
	Query     string
	ProjectID string
}

// roleMemberOfTestClient returns a client that records every request and passes
// it to respond, which receives the zero-based call index.
func roleMemberOfTestClient(t *testing.T, respond func(w http.ResponseWriter, r *http.Request, call int)) (*api.Client, *[]roleMemberOfTestRequest) {
	t.Helper()
	var requests []roleMemberOfTestRequest
	client := listTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		requests = append(requests, roleMemberOfTestRequest{
			Method:    r.Method,
			Path:      r.URL.EscapedPath(),
			Query:     r.URL.RawQuery,
			ProjectID: r.Header.Get("x-project-id"),
		})
		respond(w, r, len(requests)-1)
	})
	return client, &requests
}

func roleMemberOfTestExpectRequest(t *testing.T, req roleMemberOfTestRequest, path, query string) {
	t.Helper()
	if req.Method != http.MethodGet {
		t.Errorf("method = %q, want GET", req.Method)
	}
	if req.Path != path {
		t.Errorf("path = %q, want %q", req.Path, path)
	}
	if req.Query != query {
		t.Errorf("query = %q, want %q", req.Query, query)
	}
	if req.ProjectID != roleMemberOfTestProject {
		t.Errorf("x-project-id = %q, want %q", req.ProjectID, roleMemberOfTestProject)
	}
}

func roleMemberOfTestRoleJSON(id, name string) string {
	return fmt.Sprintf(`{"id":%q,"ident":"lakekeeper~%s","name":%q}`, id, id, name)
}

func roleMemberOfTestJSON(roles ...string) string {
	return `{"roles":[` + strings.Join(roles, ",") + `]}`
}

func roleMemberOfTestWriteError(w http.ResponseWriter, status int) {
	w.WriteHeader(status)
	_, _ = fmt.Fprintf(w, `{"error":{"code":%d,"message":"server error","type":"Error"}}`, status)
}

func roleMemberOfTestDiagText(diags diag.Diagnostics) string {
	var b strings.Builder
	for _, d := range diags {
		b.WriteString(d.Summary())
		b.WriteString(": ")
		b.WriteString(d.Detail())
		b.WriteString("\n")
	}
	return b.String()
}

// roleMemberOfTestRead runs Read with config as input and decodes the resulting
// state, even when Read reported diagnostics (so tests can assert that a failed
// read did not write state).
func roleMemberOfTestRead(t *testing.T, d *lakekeeperRoleMemberOfDataSource, config lakekeeperRoleMemberOfDataSourceModel) (lakekeeperRoleMemberOfDataSourceModel, *datasource.ReadResponse) {
	t.Helper()
	s := roleMemberOfTestSchema(t, d)
	state := tfsdk.State{Schema: s}
	if diags := state.Set(context.Background(), config); diags.HasError() {
		t.Fatal(diags)
	}
	resp := &datasource.ReadResponse{State: state}
	d.Read(context.Background(), datasource.ReadRequest{Config: tfsdk.Config{Schema: s, Raw: state.Raw}}, resp)
	var result lakekeeperRoleMemberOfDataSourceModel
	if diags := resp.State.Get(context.Background(), &result); diags.HasError() {
		t.Fatal(diags)
	}
	return result, resp
}

func TestRoleMemberOfDataSourceSchema(t *testing.T) {
	ctx := context.Background()
	d := NewLakekeeperRoleMemberOfDataSource().(*lakekeeperRoleMemberOfDataSource)

	meta := datasource.MetadataResponse{}
	d.Metadata(ctx, datasource.MetadataRequest{ProviderTypeName: "lakekeeper"}, &meta)
	if meta.TypeName != "lakekeeper_role_member_of" {
		t.Fatalf("type name = %q, want lakekeeper_role_member_of", meta.TypeName)
	}

	s := roleMemberOfTestSchema(t, d)
	description := s.MarkdownDescription
	for _, want := range []string{
		"Upstream API",
		"list_role_member_of",
		"list_role_transitive_member_of",
		"parent roles",
		"direct",
		"transitive",
		"sorted by `name` then `id`",
		"role_id",
		"role-scoped",
		"user",
		"501",
		"OpenFGA",
		"project_id",
		"null",
	} {
		if !strings.Contains(description, want) {
			t.Errorf("schema description lacks %q:\n%s", want, description)
		}
	}

	if len(s.Attributes) != 4 {
		t.Errorf("attributes = %d, want 4 (project_id, role_id, transitive, roles)", len(s.Attributes))
	}
	for _, name := range []string{"member_type", "type"} {
		if _, ok := s.Attributes[name]; ok {
			t.Errorf("unexpected input attribute %q: the member-of API has no member kind", name)
		}
	}

	for _, name := range []string{"project_id", "role_id"} {
		attr, ok := s.Attributes[name].(schema.StringAttribute)
		if !ok {
			t.Fatalf("%s is not a string attribute", name)
		}
		if !attr.Required || attr.Optional || attr.Computed {
			t.Errorf("%s must be required only, got required=%v optional=%v computed=%v", name, attr.Required, attr.Optional, attr.Computed)
		}
		if attr.GetMarkdownDescription() == "" {
			t.Errorf("%s has no description", name)
		}
		for _, good := range []string{roleMemberOfTestProject, roleMemberOfTestRole} {
			if roleMemberOfTestValidateString(attr, good).HasError() {
				t.Errorf("%s rejected UUID %q", name, good)
			}
		}
		for _, bad := range []string{"", "p", "not-a-uuid", "p/" + roleMemberOfTestRole} {
			if !roleMemberOfTestValidateString(attr, bad).HasError() {
				t.Errorf("%s accepted non-UUID %q", name, bad)
			}
		}
	}

	transitive, ok := s.Attributes["transitive"].(schema.BoolAttribute)
	if !ok {
		t.Fatal("transitive is not a bool attribute")
	}
	if !transitive.Optional || !transitive.Computed || transitive.Required {
		t.Errorf("transitive must be optional and computed, got optional=%v computed=%v required=%v", transitive.Optional, transitive.Computed, transitive.Required)
	}
	if desc := transitive.GetMarkdownDescription(); !strings.Contains(desc, "false") {
		t.Errorf("transitive description lacks the false default: %q", desc)
	}

	roles, ok := s.Attributes["roles"].(schema.ListNestedAttribute)
	if !ok {
		t.Fatal("roles is not a list nested attribute")
	}
	if !roles.Computed || roles.Optional || roles.Required {
		t.Errorf("roles must be computed only, got computed=%v optional=%v required=%v", roles.Computed, roles.Optional, roles.Required)
	}
	rolesDesc := roles.GetMarkdownDescription()
	if rolesDesc == "" {
		t.Error("roles has no description")
	}
	if !strings.Contains(rolesDesc, "sorted by `name` then `id`") {
		t.Errorf("roles description lacks the sort order: %q", rolesDesc)
	}
	if !strings.Contains(rolesDesc, "null") {
		t.Errorf("roles description lacks nullability: %q", rolesDesc)
	}
	wantFields := []string{"id", "ident", "name"}
	nested := roles.NestedObject.Attributes
	if len(nested) != len(wantFields) {
		t.Errorf("roles nested attributes = %d, want %d", len(nested), len(wantFields))
	}
	for _, name := range wantFields {
		attr, ok := nested[name].(schema.StringAttribute)
		if !ok {
			t.Fatalf("roles.%s is not a string attribute", name)
		}
		if !attr.Computed || attr.Optional || attr.Required {
			t.Errorf("roles.%s must be computed only, got computed=%v optional=%v required=%v", name, attr.Computed, attr.Optional, attr.Required)
		}
		if attr.GetMarkdownDescription() == "" {
			t.Errorf("roles.%s has no description", name)
		}
	}
}

func TestRoleMemberOfDataSourceRead(t *testing.T) {
	directPath := "/management/v1/role/" + roleMemberOfTestRole + "/member-of"
	transitivePath := directPath + "/transitive"

	parentA := roleMemberOfTestRoleJSON(roleMemberOfTestParentA, "Alpha")
	parentB := roleMemberOfTestRoleJSON(roleMemberOfTestParentB, "Alpha")
	parentC := roleMemberOfTestRoleJSON(roleMemberOfTestParentC, "Zeta")

	checkRole := func(t *testing.T, idx int, got lakekeeperRoleMemberOfItemModel, id, name string) {
		t.Helper()
		wantIdent := "lakekeeper~" + id
		if got.ID.IsNull() || got.ID.IsUnknown() || got.ID.ValueString() != id {
			t.Errorf("roles[%d].id = %v, want %q", idx, got.ID, id)
		}
		if got.Ident.IsNull() || got.Ident.IsUnknown() || got.Ident.ValueString() != wantIdent {
			t.Errorf("roles[%d].ident = %v, want %q", idx, got.Ident, wantIdent)
		}
		if got.Name.IsNull() || got.Name.IsUnknown() || got.Name.ValueString() != name {
			t.Errorf("roles[%d].name = %v, want %q", idx, got.Name, name)
		}
	}

	t.Run("direct roles sorted by name then id", func(t *testing.T) {
		client, requests := roleMemberOfTestClient(t, func(w http.ResponseWriter, r *http.Request, _ int) {
			if r.Method != http.MethodGet || r.URL.EscapedPath() != directPath {
				t.Errorf("unexpected request %s %s", r.Method, r.URL.EscapedPath())
			}
			_, _ = w.Write([]byte(roleMemberOfTestJSON(parentC, parentB, parentA)))
		})
		result, resp := roleMemberOfTestRead(t, &lakekeeperRoleMemberOfDataSource{client: client}, lakekeeperRoleMemberOfDataSourceModel{
			ProjectID:  types.StringValue(roleMemberOfTestProject),
			RoleID:     types.StringValue(roleMemberOfTestRole),
			Transitive: types.BoolNull(),
		})
		if resp.Diagnostics.HasError() {
			t.Fatal(resp.Diagnostics)
		}
		if len(*requests) != 1 {
			t.Fatalf("requests = %d, want 1", len(*requests))
		}
		roleMemberOfTestExpectRequest(t, (*requests)[0], directPath, "")
		if result.Transitive.IsNull() || result.Transitive.IsUnknown() || result.Transitive.ValueBool() {
			t.Errorf("transitive = %v, want false", result.Transitive)
		}
		if len(result.Roles) != 3 {
			t.Fatalf("roles = %+v, want 3", result.Roles)
		}
		// Sorted by name, then by id: the two "Alpha" roles put the lower id first.
		checkRole(t, 0, result.Roles[0], roleMemberOfTestParentA, "Alpha")
		checkRole(t, 1, result.Roles[1], roleMemberOfTestParentB, "Alpha")
		checkRole(t, 2, result.Roles[2], roleMemberOfTestParentC, "Zeta")
	})

	t.Run("empty roles is an empty non-null list", func(t *testing.T) {
		client, requests := roleMemberOfTestClient(t, func(w http.ResponseWriter, r *http.Request, _ int) {
			if r.Method != http.MethodGet || r.URL.EscapedPath() != directPath {
				t.Errorf("unexpected request %s %s", r.Method, r.URL.EscapedPath())
			}
			_, _ = w.Write([]byte(`{"roles":[]}`))
		})
		result, resp := roleMemberOfTestRead(t, &lakekeeperRoleMemberOfDataSource{client: client}, lakekeeperRoleMemberOfDataSourceModel{
			ProjectID:  types.StringValue(roleMemberOfTestProject),
			RoleID:     types.StringValue(roleMemberOfTestRole),
			Transitive: types.BoolNull(),
		})
		if resp.Diagnostics.HasError() {
			t.Fatal(resp.Diagnostics)
		}
		roleMemberOfTestExpectRequest(t, (*requests)[0], directPath, "")
		if result.Roles == nil {
			t.Error("roles is null, want an empty list")
		}
		if len(result.Roles) != 0 {
			t.Errorf("roles = %+v, want empty", result.Roles)
		}
	})

	t.Run("transitive true lists transitive parent roles", func(t *testing.T) {
		client, requests := roleMemberOfTestClient(t, func(w http.ResponseWriter, r *http.Request, _ int) {
			if r.Method != http.MethodGet || r.URL.EscapedPath() != transitivePath {
				t.Errorf("unexpected request %s %s", r.Method, r.URL.EscapedPath())
			}
			_, _ = w.Write([]byte(roleMemberOfTestJSON(parentC, parentA)))
		})
		result, resp := roleMemberOfTestRead(t, &lakekeeperRoleMemberOfDataSource{client: client}, lakekeeperRoleMemberOfDataSourceModel{
			ProjectID:  types.StringValue(roleMemberOfTestProject),
			RoleID:     types.StringValue(roleMemberOfTestRole),
			Transitive: types.BoolValue(true),
		})
		if resp.Diagnostics.HasError() {
			t.Fatal(resp.Diagnostics)
		}
		if len(*requests) != 1 {
			t.Fatalf("requests = %d, want 1", len(*requests))
		}
		roleMemberOfTestExpectRequest(t, (*requests)[0], transitivePath, "")
		if result.Transitive.IsNull() || result.Transitive.IsUnknown() || !result.Transitive.ValueBool() {
			t.Errorf("transitive = %v, want true", result.Transitive)
		}
		if len(result.Roles) != 2 {
			t.Fatalf("roles = %+v, want 2", result.Roles)
		}
		checkRole(t, 0, result.Roles[0], roleMemberOfTestParentA, "Alpha")
		checkRole(t, 1, result.Roles[1], roleMemberOfTestParentC, "Zeta")
	})

	t.Run("omitted transitive is direct", func(t *testing.T) {
		client, requests := roleMemberOfTestClient(t, func(w http.ResponseWriter, r *http.Request, _ int) {
			if r.Method != http.MethodGet || r.URL.EscapedPath() != directPath {
				t.Errorf("unexpected request %s %s", r.Method, r.URL.EscapedPath())
			}
			_, _ = w.Write([]byte(`{"roles":[]}`))
		})
		result, resp := roleMemberOfTestRead(t, &lakekeeperRoleMemberOfDataSource{client: client}, lakekeeperRoleMemberOfDataSourceModel{
			ProjectID:  types.StringValue(roleMemberOfTestProject),
			RoleID:     types.StringValue(roleMemberOfTestRole),
			Transitive: types.BoolNull(),
		})
		if resp.Diagnostics.HasError() {
			t.Fatal(resp.Diagnostics)
		}
		roleMemberOfTestExpectRequest(t, (*requests)[0], directPath, "")
		if result.Transitive.IsNull() || result.Transitive.IsUnknown() || result.Transitive.ValueBool() {
			t.Errorf("transitive = %v, want false", result.Transitive)
		}
	})

	t.Run("unknown transitive is direct", func(t *testing.T) {
		client, requests := roleMemberOfTestClient(t, func(w http.ResponseWriter, r *http.Request, _ int) {
			if r.Method != http.MethodGet || r.URL.EscapedPath() != directPath {
				t.Errorf("unexpected request %s %s", r.Method, r.URL.EscapedPath())
			}
			_, _ = w.Write([]byte(`{"roles":[]}`))
		})
		result, resp := roleMemberOfTestRead(t, &lakekeeperRoleMemberOfDataSource{client: client}, lakekeeperRoleMemberOfDataSourceModel{
			ProjectID:  types.StringValue(roleMemberOfTestProject),
			RoleID:     types.StringValue(roleMemberOfTestRole),
			Transitive: types.BoolUnknown(),
		})
		if resp.Diagnostics.HasError() {
			t.Fatal(resp.Diagnostics)
		}
		roleMemberOfTestExpectRequest(t, (*requests)[0], directPath, "")
		if result.Transitive.IsNull() || result.Transitive.IsUnknown() || result.Transitive.ValueBool() {
			t.Errorf("transitive = %v, want false", result.Transitive)
		}
	})

	t.Run("pagination across pages", func(t *testing.T) {
		client, requests := roleMemberOfTestClient(t, func(w http.ResponseWriter, r *http.Request, call int) {
			if r.Method != http.MethodGet || r.URL.EscapedPath() != directPath {
				t.Errorf("unexpected request %s %s", r.Method, r.URL.EscapedPath())
			}
			switch call {
			case 0:
				_, _ = w.Write([]byte(`{"roles":[` + parentC + `],"next-page-token":"next"}`))
			case 1:
				_, _ = w.Write([]byte(roleMemberOfTestJSON(parentB, parentA)))
			default:
				_, _ = w.Write([]byte(`{"roles":[]}`))
			}
		})
		result, resp := roleMemberOfTestRead(t, &lakekeeperRoleMemberOfDataSource{client: client}, lakekeeperRoleMemberOfDataSourceModel{
			ProjectID:  types.StringValue(roleMemberOfTestProject),
			RoleID:     types.StringValue(roleMemberOfTestRole),
			Transitive: types.BoolNull(),
		})
		if resp.Diagnostics.HasError() {
			t.Fatal(resp.Diagnostics)
		}
		if len(*requests) != 2 {
			t.Fatalf("requests = %d, want 2", len(*requests))
		}
		roleMemberOfTestExpectRequest(t, (*requests)[0], directPath, "")
		roleMemberOfTestExpectRequest(t, (*requests)[1], directPath, "pageToken=next")
		if len(result.Roles) != 3 {
			t.Fatalf("roles = %+v, want 3", result.Roles)
		}
		checkRole(t, 0, result.Roles[0], roleMemberOfTestParentA, "Alpha")
		checkRole(t, 1, result.Roles[1], roleMemberOfTestParentB, "Alpha")
		checkRole(t, 2, result.Roles[2], roleMemberOfTestParentC, "Zeta")
	})

	t.Run("repeated page token is a diagnostic", func(t *testing.T) {
		client, requests := roleMemberOfTestClient(t, func(w http.ResponseWriter, r *http.Request, _ int) {
			if r.Method != http.MethodGet || r.URL.EscapedPath() != directPath {
				t.Errorf("unexpected request %s %s", r.Method, r.URL.EscapedPath())
			}
			_, _ = w.Write([]byte(`{"roles":[],"next-page-token":"next"}`))
		})
		_, resp := roleMemberOfTestRead(t, &lakekeeperRoleMemberOfDataSource{client: client}, lakekeeperRoleMemberOfDataSourceModel{
			ProjectID:  types.StringValue(roleMemberOfTestProject),
			RoleID:     types.StringValue(roleMemberOfTestRole),
			Transitive: types.BoolNull(),
		})
		if !resp.Diagnostics.HasError() {
			t.Fatal("expected a repeated-token diagnostic")
		}
		text := roleMemberOfTestDiagText(resp.Diagnostics)
		if !strings.Contains(text, "repeated") {
			t.Errorf("diagnostics = %s, want a repeated token error", text)
		}
		if !strings.Contains(text, "list role member-of") {
			t.Errorf("diagnostics = %s, want the operation context", text)
		}
		if len(*requests) != 2 {
			t.Errorf("requests = %d, want 2", len(*requests))
		}
	})

	t.Run("transitive 501 has a dedicated diagnostic and no empty-list state", func(t *testing.T) {
		client, requests := roleMemberOfTestClient(t, func(w http.ResponseWriter, r *http.Request, _ int) {
			if r.Method != http.MethodGet || r.URL.EscapedPath() != transitivePath {
				t.Errorf("unexpected request %s %s", r.Method, r.URL.EscapedPath())
			}
			roleMemberOfTestWriteError(w, http.StatusNotImplemented)
		})
		result, resp := roleMemberOfTestRead(t, &lakekeeperRoleMemberOfDataSource{client: client}, lakekeeperRoleMemberOfDataSourceModel{
			ProjectID:  types.StringValue(roleMemberOfTestProject),
			RoleID:     types.StringValue(roleMemberOfTestRole),
			Transitive: types.BoolValue(true),
		})
		if !resp.Diagnostics.HasError() {
			t.Fatal("expected a diagnostic")
		}
		roleMemberOfTestExpectRequest(t, (*requests)[0], transitivePath, "")
		text := roleMemberOfTestDiagText(resp.Diagnostics)
		for _, want := range []string{"transitive = false", "OpenFGA", "501"} {
			if !strings.Contains(text, want) {
				t.Errorf("diagnostics = %s, want %q", text, want)
			}
		}
		if result.Roles != nil {
			t.Errorf("roles state = %+v, want null (not an empty list)", result.Roles)
		}
	})

	t.Run("direct 501 is a plain API error", func(t *testing.T) {
		client, requests := roleMemberOfTestClient(t, func(w http.ResponseWriter, r *http.Request, _ int) {
			if r.Method != http.MethodGet || r.URL.EscapedPath() != directPath {
				t.Errorf("unexpected request %s %s", r.Method, r.URL.EscapedPath())
			}
			roleMemberOfTestWriteError(w, http.StatusNotImplemented)
		})
		_, resp := roleMemberOfTestRead(t, &lakekeeperRoleMemberOfDataSource{client: client}, lakekeeperRoleMemberOfDataSourceModel{
			ProjectID:  types.StringValue(roleMemberOfTestProject),
			RoleID:     types.StringValue(roleMemberOfTestRole),
			Transitive: types.BoolNull(),
		})
		if !resp.Diagnostics.HasError() {
			t.Fatal("expected a diagnostic")
		}
		roleMemberOfTestExpectRequest(t, (*requests)[0], directPath, "")
		text := roleMemberOfTestDiagText(resp.Diagnostics)
		if !strings.Contains(text, "Unable to list") {
			t.Errorf("diagnostics = %s, want the API error context", text)
		}
		if strings.Contains(text, "transitive = false") || strings.Contains(text, "OpenFGA") {
			t.Errorf("direct 501 used the transitive diagnostic: %s", text)
		}
	})

	t.Run("500 is an API error diagnostic without a duplicated operation prefix", func(t *testing.T) {
		client, requests := roleMemberOfTestClient(t, func(w http.ResponseWriter, r *http.Request, _ int) {
			if r.Method != http.MethodGet || r.URL.EscapedPath() != directPath {
				t.Errorf("unexpected request %s %s", r.Method, r.URL.EscapedPath())
			}
			roleMemberOfTestWriteError(w, http.StatusInternalServerError)
		})
		_, resp := roleMemberOfTestRead(t, &lakekeeperRoleMemberOfDataSource{client: client}, lakekeeperRoleMemberOfDataSourceModel{
			ProjectID:  types.StringValue(roleMemberOfTestProject),
			RoleID:     types.StringValue(roleMemberOfTestRole),
			Transitive: types.BoolNull(),
		})
		if !resp.Diagnostics.HasError() {
			t.Fatal("expected a diagnostic")
		}
		roleMemberOfTestExpectRequest(t, (*requests)[0], directPath, "")
		text := roleMemberOfTestDiagText(resp.Diagnostics)
		if !strings.Contains(text, "Unable to list") || !strings.Contains(text, "500") {
			t.Errorf("diagnostics = %s, want the API error context", text)
		}
		if strings.Contains(text, "list role member-of: list role member-of:") {
			t.Errorf("diagnostics = %s, want the operation prefix once", text)
		}
	})

	for _, tc := range []struct {
		name string
		body string
		code int
		want string
	}{
		{"404 is an API error diagnostic", "", http.StatusNotFound, "Unable to list"},
		{"invalid JSON is a diagnostic", "{not json", http.StatusOK, "Unable to list"},
		{"missing roles list is a diagnostic", "{}", http.StatusOK, "required property roles"},
		{"null roles list is a diagnostic", `{"roles":null}`, http.StatusOK, "no roles list"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client, requests := roleMemberOfTestClient(t, func(w http.ResponseWriter, r *http.Request, _ int) {
				if r.Method != http.MethodGet || r.URL.EscapedPath() != directPath {
					t.Errorf("unexpected request %s %s", r.Method, r.URL.EscapedPath())
				}
				if tc.code == http.StatusOK {
					_, _ = w.Write([]byte(tc.body))
					return
				}
				roleMemberOfTestWriteError(w, tc.code)
			})
			_, resp := roleMemberOfTestRead(t, &lakekeeperRoleMemberOfDataSource{client: client}, lakekeeperRoleMemberOfDataSourceModel{
				ProjectID:  types.StringValue(roleMemberOfTestProject),
				RoleID:     types.StringValue(roleMemberOfTestRole),
				Transitive: types.BoolNull(),
			})
			if !resp.Diagnostics.HasError() {
				t.Fatal("expected a diagnostic")
			}
			roleMemberOfTestExpectRequest(t, (*requests)[0], directPath, "")
			text := roleMemberOfTestDiagText(resp.Diagnostics)
			if !strings.Contains(text, tc.want) {
				t.Errorf("diagnostics = %s, want %q", text, tc.want)
			}
			if !strings.Contains(text, roleMemberOfTestRole) || !strings.Contains(text, roleMemberOfTestProject) {
				t.Errorf("diagnostics = %s, want role and project context", text)
			}
		})
	}

	for _, tc := range []struct {
		name, projectID, roleID, wantSummary string
	}{
		{"invalid project_id", "not-a-uuid", roleMemberOfTestRole, "Invalid project_id"},
		{"invalid role_id", roleMemberOfTestProject, "not-a-uuid", "Invalid role_id"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client, requests := roleMemberOfTestClient(t, func(w http.ResponseWriter, r *http.Request, _ int) {
				t.Errorf("unexpected request %s %s", r.Method, r.URL.EscapedPath())
				_, _ = w.Write([]byte(`{"roles":[]}`))
			})
			_, resp := roleMemberOfTestRead(t, &lakekeeperRoleMemberOfDataSource{client: client}, lakekeeperRoleMemberOfDataSourceModel{
				ProjectID:  types.StringValue(tc.projectID),
				RoleID:     types.StringValue(tc.roleID),
				Transitive: types.BoolNull(),
			})
			if !resp.Diagnostics.HasError() {
				t.Fatal("expected a diagnostic")
			}
			text := roleMemberOfTestDiagText(resp.Diagnostics)
			if !strings.Contains(text, tc.wantSummary) {
				t.Errorf("diagnostics = %s, want %q", text, tc.wantSummary)
			}
			if len(*requests) != 0 {
				t.Errorf("requests = %d, want 0 before validation succeeds", len(*requests))
			}
		})
	}
}
