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
	roleMembersTestProject   = "11111111-1111-4111-8111-111111111111"
	roleMembersTestRole      = "22222222-2222-4222-8222-222222222222"
	roleMembersTestInnerRole = "33333333-3333-4333-8333-333333333333"
)

func roleMembersTestSchema(t *testing.T, d *lakekeeperRoleMembersDataSource) schema.Schema {
	t.Helper()
	var resp datasource.SchemaResponse
	d.Schema(context.Background(), datasource.SchemaRequest{}, &resp)
	if resp.Diagnostics.HasError() {
		t.Fatal(resp.Diagnostics)
	}
	return resp.Schema
}

func roleMembersTestValidateString(attr schema.StringAttribute, value string) diag.Diagnostics {
	resp := validator.StringResponse{}
	for _, v := range attr.Validators {
		v.ValidateString(context.Background(), validator.StringRequest{
			Path:        path.Root("test"),
			ConfigValue: types.StringValue(value),
		}, &resp)
	}
	return resp.Diagnostics
}

type roleMembersTestRequest struct {
	Method    string
	Path      string
	Query     string
	ProjectID string
}

// roleMembersTestClient returns a client that records every request and passes
// it to respond, which receives the zero-based call index.
func roleMembersTestClient(t *testing.T, respond func(w http.ResponseWriter, r *http.Request, call int)) (*api.Client, *[]roleMembersTestRequest) {
	t.Helper()
	var requests []roleMembersTestRequest
	client := listTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		requests = append(requests, roleMembersTestRequest{
			Method:    r.Method,
			Path:      r.URL.EscapedPath(),
			Query:     r.URL.RawQuery,
			ProjectID: r.Header.Get("x-project-id"),
		})
		respond(w, r, len(requests)-1)
	})
	return client, &requests
}

func roleMembersTestExpectRequest(t *testing.T, req roleMembersTestRequest, path, query string) {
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
	if req.ProjectID != roleMembersTestProject {
		t.Errorf("x-project-id = %q, want %q", req.ProjectID, roleMembersTestProject)
	}
}

func roleMembersTestJSON(members ...string) string {
	return `{"members":[` + strings.Join(members, ",") + `]}`
}

func roleMembersTestWriteError(w http.ResponseWriter, status int) {
	w.WriteHeader(status)
	_, _ = fmt.Fprintf(w, `{"error":{"code":%d,"message":"server error","type":"Error"}}`, status)
}

func roleMembersTestDiagText(diags diag.Diagnostics) string {
	var b strings.Builder
	for _, d := range diags {
		b.WriteString(d.Summary())
		b.WriteString(": ")
		b.WriteString(d.Detail())
		b.WriteString("\n")
	}
	return b.String()
}

// roleMembersTestRead runs Read with config as input and decodes the resulting
// state, even when Read reported diagnostics (so tests can assert that a failed
// read did not write state).
func roleMembersTestRead(t *testing.T, d *lakekeeperRoleMembersDataSource, config lakekeeperRoleMembersDataSourceModel) (lakekeeperRoleMembersDataSourceModel, *datasource.ReadResponse) {
	t.Helper()
	s := roleMembersTestSchema(t, d)
	state := tfsdk.State{Schema: s}
	if diags := state.Set(context.Background(), config); diags.HasError() {
		t.Fatal(diags)
	}
	resp := &datasource.ReadResponse{State: state}
	d.Read(context.Background(), datasource.ReadRequest{Config: tfsdk.Config{Schema: s, Raw: state.Raw}}, resp)
	var result lakekeeperRoleMembersDataSourceModel
	if diags := resp.State.Get(context.Background(), &result); diags.HasError() {
		t.Fatal(diags)
	}
	return result, resp
}

func TestRoleMembersDataSourceSchema(t *testing.T) {
	ctx := context.Background()
	d := NewLakekeeperRoleMembersDataSource().(*lakekeeperRoleMembersDataSource)

	meta := datasource.MetadataResponse{}
	d.Metadata(ctx, datasource.MetadataRequest{ProviderTypeName: "lakekeeper"}, &meta)
	if meta.TypeName != "lakekeeper_role_members" {
		t.Fatalf("type name = %q, want lakekeeper_role_members", meta.TypeName)
	}

	s := roleMembersTestSchema(t, d)
	description := s.MarkdownDescription
	for _, want := range []string{
		"Upstream API",
		"list_role_members",
		"list_role_transitive_members",
		"transitive = true",
		"direct",
		"member_type",
		"assignment",
		"membership",
		"inherits",
		"sorted by `type` then `id`",
		"501",
		"OpenFGA",
		"project_id",
		"null",
	} {
		if !strings.Contains(description, want) {
			t.Errorf("schema description lacks %q:\n%s", want, description)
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
		for _, good := range []string{roleMembersTestProject, roleMembersTestRole} {
			if roleMembersTestValidateString(attr, good).HasError() {
				t.Errorf("%s rejected UUID %q", name, good)
			}
		}
		for _, bad := range []string{"", "p", "not-a-uuid", "p/" + roleMembersTestRole} {
			if !roleMembersTestValidateString(attr, bad).HasError() {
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

	memberType, ok := s.Attributes["member_type"].(schema.StringAttribute)
	if !ok {
		t.Fatal("member_type is not a string attribute")
	}
	if !memberType.Optional || memberType.Required || memberType.Computed {
		t.Errorf("member_type must be optional only, got optional=%v required=%v computed=%v", memberType.Optional, memberType.Required, memberType.Computed)
	}
	if memberType.GetMarkdownDescription() == "" {
		t.Error("member_type has no description")
	}
	for _, good := range []string{api.RoleMemberTypeUser, api.RoleMemberTypeRole} {
		if roleMembersTestValidateString(memberType, good).HasError() {
			t.Errorf("member_type rejected %q", good)
		}
	}
	for _, bad := range []string{"", "group"} {
		if !roleMembersTestValidateString(memberType, bad).HasError() {
			t.Errorf("member_type accepted %q", bad)
		}
	}

	members, ok := s.Attributes["members"].(schema.ListNestedAttribute)
	if !ok {
		t.Fatal("members is not a list nested attribute")
	}
	if !members.Computed || members.Optional || members.Required {
		t.Errorf("members must be computed only, got computed=%v optional=%v required=%v", members.Computed, members.Optional, members.Required)
	}
	membersDesc := members.GetMarkdownDescription()
	if membersDesc == "" {
		t.Error("members has no description")
	}
	if !strings.Contains(membersDesc, "null") {
		t.Errorf("members description lacks nullability: %q", membersDesc)
	}
	if !strings.Contains(membersDesc, "sorted by `type` then `id`") {
		t.Errorf("members description lacks the sort order: %q", membersDesc)
	}
	wantFields := []string{"type", "id", "name", "email", "user_type", "ident"}
	nested := members.NestedObject.Attributes
	if len(nested) != len(wantFields) {
		t.Errorf("members nested attributes = %d, want %d", len(nested), len(wantFields))
	}
	for _, name := range wantFields {
		attr, ok := nested[name].(schema.StringAttribute)
		if !ok {
			t.Fatalf("members.%s is not a string attribute", name)
		}
		if !attr.Computed || attr.Optional || attr.Required {
			t.Errorf("members.%s must be computed only, got computed=%v optional=%v required=%v", name, attr.Computed, attr.Optional, attr.Required)
		}
		if attr.GetMarkdownDescription() == "" {
			t.Errorf("members.%s has no description", name)
		}
	}
	for _, name := range []string{"name", "email", "user_type", "ident"} {
		if !strings.Contains(nested[name].(schema.StringAttribute).GetMarkdownDescription(), "null") {
			t.Errorf("members.%s description lacks nullability", name)
		}
	}
}

func TestRoleMembersDataSourceRead(t *testing.T) {
	directPath := "/management/v1/role/" + roleMembersTestRole + "/members"
	transitivePath := directPath + "/transitive"

	userAliceJSON := `{"type":"user","id":"oidc~alice","name":"Alice","email":"alice@example.com","user-type":"human"}`
	userBobJSON := `{"type":"user","id":"oidc~bob","name":"","email":"","user-type":null}`
	roleInnerJSON := `{"type":"role","id":"` + roleMembersTestInnerRole + `","name":"Inner","ident":"lakekeeper~` + roleMembersTestInnerRole + `"}`

	checkString := func(t *testing.T, name string, got types.String, wantNull bool, want string) {
		t.Helper()
		if wantNull {
			if !got.IsNull() {
				t.Errorf("%s = %q, want null", name, got.ValueString())
			}
			return
		}
		if got.IsNull() || got.IsUnknown() || got.ValueString() != want {
			t.Errorf("%s = %v, want %q", name, got, want)
		}
	}

	t.Run("direct sorted members with nullable optionals", func(t *testing.T) {
		client, requests := roleMembersTestClient(t, func(w http.ResponseWriter, r *http.Request, _ int) {
			_, _ = w.Write([]byte(roleMembersTestJSON(userAliceJSON, roleInnerJSON, userBobJSON)))
		})
		result, resp := roleMembersTestRead(t, &lakekeeperRoleMembersDataSource{client: client}, lakekeeperRoleMembersDataSourceModel{
			ProjectID:  types.StringValue(roleMembersTestProject),
			RoleID:     types.StringValue(roleMembersTestRole),
			Transitive: types.BoolNull(),
			MemberType: types.StringNull(),
		})
		if resp.Diagnostics.HasError() {
			t.Fatal(resp.Diagnostics)
		}
		if len(*requests) != 1 {
			t.Fatalf("requests = %d, want 1", len(*requests))
		}
		roleMembersTestExpectRequest(t, (*requests)[0], directPath, "")

		if result.Transitive.IsNull() || result.Transitive.IsUnknown() || result.Transitive.ValueBool() {
			t.Errorf("transitive = %v, want false", result.Transitive)
		}
		if len(result.Members) != 3 {
			t.Fatalf("members = %+v, want 3", result.Members)
		}
		// Sorted by type ("role" < "user"), then by id.
		roleItem := result.Members[0]
		if roleItem.Type.ValueString() != api.RoleMemberTypeRole || roleItem.ID.ValueString() != roleMembersTestInnerRole {
			t.Errorf("members[0] = %+v, want inner role", roleItem)
		}
		checkString(t, "role.name", roleItem.Name, false, "Inner")
		checkString(t, "role.email", roleItem.Email, true, "")
		checkString(t, "role.user_type", roleItem.UserType, true, "")
		checkString(t, "role.ident", roleItem.Ident, false, "lakekeeper~"+roleMembersTestInnerRole)

		alice := result.Members[1]
		if alice.Type.ValueString() != api.RoleMemberTypeUser || alice.ID.ValueString() != "oidc~alice" {
			t.Errorf("members[1] = %+v, want user alice", alice)
		}
		checkString(t, "alice.name", alice.Name, false, "Alice")
		checkString(t, "alice.email", alice.Email, false, "alice@example.com")
		checkString(t, "alice.user_type", alice.UserType, false, api.UserTypeHuman)
		checkString(t, "alice.ident", alice.Ident, true, "")

		bob := result.Members[2]
		if bob.Type.ValueString() != api.RoleMemberTypeUser || bob.ID.ValueString() != "oidc~bob" {
			t.Errorf("members[2] = %+v, want user bob", bob)
		}
		checkString(t, "bob.name", bob.Name, true, "")
		checkString(t, "bob.email", bob.Email, true, "")
		checkString(t, "bob.user_type", bob.UserType, true, "")
		checkString(t, "bob.ident", bob.Ident, true, "")
	})

	t.Run("empty members is an empty non-null list", func(t *testing.T) {
		client, requests := roleMembersTestClient(t, func(w http.ResponseWriter, r *http.Request, _ int) {
			_, _ = w.Write([]byte(`{"members":[]}`))
		})
		result, resp := roleMembersTestRead(t, &lakekeeperRoleMembersDataSource{client: client}, lakekeeperRoleMembersDataSourceModel{
			ProjectID:  types.StringValue(roleMembersTestProject),
			RoleID:     types.StringValue(roleMembersTestRole),
			Transitive: types.BoolNull(),
			MemberType: types.StringNull(),
		})
		if resp.Diagnostics.HasError() {
			t.Fatal(resp.Diagnostics)
		}
		roleMembersTestExpectRequest(t, (*requests)[0], directPath, "")
		if result.Members == nil {
			t.Error("members is null, want an empty list")
		}
		if len(result.Members) != 0 {
			t.Errorf("members = %+v, want empty", result.Members)
		}
	})

	t.Run("transitive true lists transitive members", func(t *testing.T) {
		client, requests := roleMembersTestClient(t, func(w http.ResponseWriter, r *http.Request, _ int) {
			_, _ = w.Write([]byte(roleMembersTestJSON(userAliceJSON)))
		})
		result, resp := roleMembersTestRead(t, &lakekeeperRoleMembersDataSource{client: client}, lakekeeperRoleMembersDataSourceModel{
			ProjectID:  types.StringValue(roleMembersTestProject),
			RoleID:     types.StringValue(roleMembersTestRole),
			Transitive: types.BoolValue(true),
			MemberType: types.StringNull(),
		})
		if resp.Diagnostics.HasError() {
			t.Fatal(resp.Diagnostics)
		}
		if len(*requests) != 1 {
			t.Fatalf("requests = %d, want 1", len(*requests))
		}
		roleMembersTestExpectRequest(t, (*requests)[0], transitivePath, "")
		if result.Transitive.IsNull() || result.Transitive.IsUnknown() || !result.Transitive.ValueBool() {
			t.Errorf("transitive = %v, want true", result.Transitive)
		}
		if len(result.Members) != 1 || result.Members[0].ID.ValueString() != "oidc~alice" {
			t.Fatalf("members = %+v, want user alice", result.Members)
		}
	})

	t.Run("omitted transitive is direct", func(t *testing.T) {
		client, requests := roleMembersTestClient(t, func(w http.ResponseWriter, r *http.Request, _ int) {
			_, _ = w.Write([]byte(`{"members":[]}`))
		})
		result, resp := roleMembersTestRead(t, &lakekeeperRoleMembersDataSource{client: client}, lakekeeperRoleMembersDataSourceModel{
			ProjectID:  types.StringValue(roleMembersTestProject),
			RoleID:     types.StringValue(roleMembersTestRole),
			Transitive: types.BoolNull(),
			MemberType: types.StringNull(),
		})
		if resp.Diagnostics.HasError() {
			t.Fatal(resp.Diagnostics)
		}
		roleMembersTestExpectRequest(t, (*requests)[0], directPath, "")
		if result.Transitive.IsNull() || result.Transitive.IsUnknown() || result.Transitive.ValueBool() {
			t.Errorf("transitive = %v, want false", result.Transitive)
		}
	})

	t.Run("unknown transitive is direct", func(t *testing.T) {
		client, requests := roleMembersTestClient(t, func(w http.ResponseWriter, r *http.Request, _ int) {
			_, _ = w.Write([]byte(`{"members":[]}`))
		})
		result, resp := roleMembersTestRead(t, &lakekeeperRoleMembersDataSource{client: client}, lakekeeperRoleMembersDataSourceModel{
			ProjectID:  types.StringValue(roleMembersTestProject),
			RoleID:     types.StringValue(roleMembersTestRole),
			Transitive: types.BoolUnknown(),
			MemberType: types.StringNull(),
		})
		if resp.Diagnostics.HasError() {
			t.Fatal(resp.Diagnostics)
		}
		roleMembersTestExpectRequest(t, (*requests)[0], directPath, "")
		if result.Transitive.IsNull() || result.Transitive.IsUnknown() || result.Transitive.ValueBool() {
			t.Errorf("transitive = %v, want false", result.Transitive)
		}
	})

	for _, filter := range []string{api.RoleMemberTypeUser, api.RoleMemberTypeRole} {
		t.Run("member_type filter drops other kinds "+filter, func(t *testing.T) {
			client, requests := roleMembersTestClient(t, func(w http.ResponseWriter, r *http.Request, _ int) {
				// The server ignores the filter and returns both kinds.
				_, _ = w.Write([]byte(roleMembersTestJSON(userAliceJSON, roleInnerJSON, userBobJSON)))
			})
			result, resp := roleMembersTestRead(t, &lakekeeperRoleMembersDataSource{client: client}, lakekeeperRoleMembersDataSourceModel{
				ProjectID:  types.StringValue(roleMembersTestProject),
				RoleID:     types.StringValue(roleMembersTestRole),
				Transitive: types.BoolNull(),
				MemberType: types.StringValue(filter),
			})
			if resp.Diagnostics.HasError() {
				t.Fatal(resp.Diagnostics)
			}
			if len(*requests) != 1 {
				t.Fatalf("requests = %d, want 1", len(*requests))
			}
			roleMembersTestExpectRequest(t, (*requests)[0], directPath, "type="+filter)
			wantCount := 2
			if filter == api.RoleMemberTypeRole {
				wantCount = 1
			}
			if len(result.Members) != wantCount {
				t.Fatalf("members = %+v, want %d", result.Members, wantCount)
			}
			for _, m := range result.Members {
				if m.Type.ValueString() != filter {
					t.Errorf("member type = %q, want %q", m.Type.ValueString(), filter)
				}
			}
		})
	}

	t.Run("pagination across pages", func(t *testing.T) {
		client, requests := roleMembersTestClient(t, func(w http.ResponseWriter, r *http.Request, call int) {
			switch call {
			case 0:
				_, _ = w.Write([]byte(`{"members":[` + userBobJSON + `],"next-page-token":"next"}`))
			case 1:
				_, _ = w.Write([]byte(roleMembersTestJSON(userAliceJSON, roleInnerJSON)))
			default:
				_, _ = w.Write([]byte(`{"members":[]}`))
			}
		})
		result, resp := roleMembersTestRead(t, &lakekeeperRoleMembersDataSource{client: client}, lakekeeperRoleMembersDataSourceModel{
			ProjectID:  types.StringValue(roleMembersTestProject),
			RoleID:     types.StringValue(roleMembersTestRole),
			Transitive: types.BoolNull(),
			MemberType: types.StringNull(),
		})
		if resp.Diagnostics.HasError() {
			t.Fatal(resp.Diagnostics)
		}
		if len(*requests) != 2 {
			t.Fatalf("requests = %d, want 2", len(*requests))
		}
		roleMembersTestExpectRequest(t, (*requests)[0], directPath, "")
		roleMembersTestExpectRequest(t, (*requests)[1], directPath, "pageToken=next")
		if len(result.Members) != 3 {
			t.Fatalf("members = %+v, want 3", result.Members)
		}
		if result.Members[0].Type.ValueString() != api.RoleMemberTypeRole ||
			result.Members[1].ID.ValueString() != "oidc~alice" ||
			result.Members[2].ID.ValueString() != "oidc~bob" {
			t.Errorf("members = %+v, want sorted role, alice, bob", result.Members)
		}
	})

	t.Run("repeated page token is a diagnostic", func(t *testing.T) {
		client, requests := roleMembersTestClient(t, func(w http.ResponseWriter, r *http.Request, _ int) {
			_, _ = w.Write([]byte(`{"members":[],"next-page-token":"next"}`))
		})
		_, resp := roleMembersTestRead(t, &lakekeeperRoleMembersDataSource{client: client}, lakekeeperRoleMembersDataSourceModel{
			ProjectID:  types.StringValue(roleMembersTestProject),
			RoleID:     types.StringValue(roleMembersTestRole),
			Transitive: types.BoolNull(),
			MemberType: types.StringNull(),
		})
		if !resp.Diagnostics.HasError() {
			t.Fatal("expected a repeated-token diagnostic")
		}
		text := roleMembersTestDiagText(resp.Diagnostics)
		if !strings.Contains(text, "repeated") {
			t.Errorf("diagnostics = %s, want a repeated token error", text)
		}
		if len(*requests) != 2 {
			t.Errorf("requests = %d, want 2", len(*requests))
		}
	})

	for _, tc := range []struct {
		name, body, want string
	}{
		{"missing members list", `{}`, "required property members"},
		{"null members list", `{"members":null}`, "no members list"},
		{"unknown member union", `{"members":[{"type":"group","id":"x"}]}`, "without exactly one user or role"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client, _ := roleMembersTestClient(t, func(w http.ResponseWriter, r *http.Request, _ int) {
				_, _ = w.Write([]byte(tc.body))
			})
			_, resp := roleMembersTestRead(t, &lakekeeperRoleMembersDataSource{client: client}, lakekeeperRoleMembersDataSourceModel{
				ProjectID:  types.StringValue(roleMembersTestProject),
				RoleID:     types.StringValue(roleMembersTestRole),
				Transitive: types.BoolNull(),
				MemberType: types.StringNull(),
			})
			if !resp.Diagnostics.HasError() {
				t.Fatal("expected a diagnostic")
			}
			text := roleMembersTestDiagText(resp.Diagnostics)
			if !strings.Contains(text, tc.want) {
				t.Errorf("diagnostics = %s, want %q", text, tc.want)
			}
			if !strings.Contains(text, "Unable to list members of role") {
				t.Errorf("diagnostics = %s, want the API error context", text)
			}
		})
	}

	t.Run("transitive 501 has a dedicated diagnostic and no empty-list state", func(t *testing.T) {
		client, requests := roleMembersTestClient(t, func(w http.ResponseWriter, r *http.Request, _ int) {
			roleMembersTestWriteError(w, http.StatusNotImplemented)
		})
		result, resp := roleMembersTestRead(t, &lakekeeperRoleMembersDataSource{client: client}, lakekeeperRoleMembersDataSourceModel{
			ProjectID:  types.StringValue(roleMembersTestProject),
			RoleID:     types.StringValue(roleMembersTestRole),
			Transitive: types.BoolValue(true),
			MemberType: types.StringNull(),
		})
		if !resp.Diagnostics.HasError() {
			t.Fatal("expected a diagnostic")
		}
		roleMembersTestExpectRequest(t, (*requests)[0], transitivePath, "")
		text := roleMembersTestDiagText(resp.Diagnostics)
		for _, want := range []string{"transitive = false", "OpenFGA", "501"} {
			if !strings.Contains(text, want) {
				t.Errorf("diagnostics = %s, want %q", text, want)
			}
		}
		if result.Members != nil {
			t.Errorf("members state = %+v, want null (not an empty list)", result.Members)
		}
	})

	t.Run("direct 501 is a plain API error", func(t *testing.T) {
		client, requests := roleMembersTestClient(t, func(w http.ResponseWriter, r *http.Request, _ int) {
			roleMembersTestWriteError(w, http.StatusNotImplemented)
		})
		_, resp := roleMembersTestRead(t, &lakekeeperRoleMembersDataSource{client: client}, lakekeeperRoleMembersDataSourceModel{
			ProjectID:  types.StringValue(roleMembersTestProject),
			RoleID:     types.StringValue(roleMembersTestRole),
			Transitive: types.BoolNull(),
			MemberType: types.StringNull(),
		})
		if !resp.Diagnostics.HasError() {
			t.Fatal("expected a diagnostic")
		}
		roleMembersTestExpectRequest(t, (*requests)[0], directPath, "")
		text := roleMembersTestDiagText(resp.Diagnostics)
		if !strings.Contains(text, "Unable to list members of role") {
			t.Errorf("diagnostics = %s, want the API error context", text)
		}
		if strings.Contains(text, "transitive = false") || strings.Contains(text, "OpenFGA") {
			t.Errorf("direct 501 used the transitive diagnostic: %s", text)
		}
	})

	t.Run("404 is an API error diagnostic", func(t *testing.T) {
		client, requests := roleMembersTestClient(t, func(w http.ResponseWriter, r *http.Request, _ int) {
			roleMembersTestWriteError(w, http.StatusNotFound)
		})
		_, resp := roleMembersTestRead(t, &lakekeeperRoleMembersDataSource{client: client}, lakekeeperRoleMembersDataSourceModel{
			ProjectID:  types.StringValue(roleMembersTestProject),
			RoleID:     types.StringValue(roleMembersTestRole),
			Transitive: types.BoolNull(),
			MemberType: types.StringNull(),
		})
		if !resp.Diagnostics.HasError() {
			t.Fatal("expected a diagnostic")
		}
		roleMembersTestExpectRequest(t, (*requests)[0], directPath, "")
		text := roleMembersTestDiagText(resp.Diagnostics)
		if !strings.Contains(text, "Unable to list members of role") {
			t.Errorf("diagnostics = %s, want the API error context", text)
		}
		if !strings.Contains(text, roleMembersTestRole) || !strings.Contains(text, roleMembersTestProject) {
			t.Errorf("diagnostics = %s, want role and project context", text)
		}
	})

	t.Run("500 is an API error diagnostic without a duplicated operation prefix", func(t *testing.T) {
		client, requests := roleMembersTestClient(t, func(w http.ResponseWriter, r *http.Request, _ int) {
			roleMembersTestWriteError(w, http.StatusInternalServerError)
		})
		_, resp := roleMembersTestRead(t, &lakekeeperRoleMembersDataSource{client: client}, lakekeeperRoleMembersDataSourceModel{
			ProjectID:  types.StringValue(roleMembersTestProject),
			RoleID:     types.StringValue(roleMembersTestRole),
			Transitive: types.BoolNull(),
			MemberType: types.StringNull(),
		})
		if !resp.Diagnostics.HasError() {
			t.Fatal("expected a diagnostic")
		}
		roleMembersTestExpectRequest(t, (*requests)[0], directPath, "")
		text := roleMembersTestDiagText(resp.Diagnostics)
		if !strings.Contains(text, "Unable to list members of role") || !strings.Contains(text, "500") {
			t.Errorf("diagnostics = %s, want the API error context", text)
		}
		if strings.Contains(text, "list role members: list role members:") {
			t.Errorf("diagnostics = %s, want the operation prefix once", text)
		}
	})

	for _, tc := range []struct {
		name, projectID, roleID, wantSummary string
	}{
		{"invalid project_id", "not-a-uuid", roleMembersTestRole, "Invalid project_id"},
		{"invalid role_id", roleMembersTestProject, "not-a-uuid", "Invalid role_id"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client, requests := roleMembersTestClient(t, func(w http.ResponseWriter, r *http.Request, _ int) {
				_, _ = w.Write([]byte(`{"members":[]}`))
			})
			_, resp := roleMembersTestRead(t, &lakekeeperRoleMembersDataSource{client: client}, lakekeeperRoleMembersDataSourceModel{
				ProjectID:  types.StringValue(tc.projectID),
				RoleID:     types.StringValue(tc.roleID),
				Transitive: types.BoolNull(),
				MemberType: types.StringNull(),
			})
			if !resp.Diagnostics.HasError() {
				t.Fatal("expected a diagnostic")
			}
			text := roleMembersTestDiagText(resp.Diagnostics)
			if !strings.Contains(text, tc.wantSummary) {
				t.Errorf("diagnostics = %s, want %q", text, tc.wantSummary)
			}
			if len(*requests) != 0 {
				t.Errorf("requests = %d, want 0 before validation succeeds", len(*requests))
			}
		})
	}
}
