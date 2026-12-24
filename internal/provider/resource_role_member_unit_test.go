package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/lakekeeper/terraform-provider-lakekeeper/internal/provider/api"
)

const (
	roleMemberTestProject    = "11111111-1111-4111-8111-111111111111"
	roleMemberTestRole       = "22222222-2222-4222-8222-222222222222"
	roleMemberTestRoleMember = "33333333-3333-4333-8333-333333333333"
)

func TestRoleMemberSchema(t *testing.T) {
	ctx := context.Background()
	r := NewLakekeeperRoleMemberResource().(*lakekeeperRoleMemberResource)
	meta := resource.MetadataResponse{}
	r.Metadata(ctx, resource.MetadataRequest{ProviderTypeName: "lakekeeper"}, &meta)
	if meta.TypeName != "lakekeeper_role_member" {
		t.Fatalf("type name = %q, want lakekeeper_role_member", meta.TypeName)
	}

	s := roleMemberTestSchema(t, r)
	description := s.MarkdownDescription
	for _, want := range []string{
		"Upstream API",
		"add_role_members",
		"remove_role_member",
		"list_role_members",
		"assignment",
		"membership",
		"direct",
		"project_id",
		"terraform import",
	} {
		if !strings.Contains(description, want) {
			t.Errorf("schema description lacks %q: %s", want, description)
		}
	}

	idAttr := s.Attributes["id"].(schema.StringAttribute)
	if !idAttr.Computed || idAttr.Required || idAttr.Optional {
		t.Errorf("id must be computed only, got computed=%v required=%v optional=%v", idAttr.Computed, idAttr.Required, idAttr.Optional)
	}
	if !roleMemberTestHasModifier(idAttr.PlanModifiers, reflect.TypeOf(stringplanmodifier.UseStateForUnknown())) {
		t.Error("id lacks UseStateForUnknown")
	}
	if desc := idAttr.GetMarkdownDescription(); !strings.Contains(desc, "{{project_id}}/{{role_id}}/{{member_type}}/{{member_id}}") {
		t.Errorf("id description lacks ID form: %q", desc)
	}

	requiresReplace := reflect.TypeOf(stringplanmodifier.RequiresReplace())
	for _, name := range []string{"project_id", "role_id", "member_type", "member_id"} {
		attr, ok := s.Attributes[name].(schema.StringAttribute)
		if !ok {
			t.Fatalf("%s is not a string attribute", name)
		}
		if !attr.Required || attr.Computed || attr.Optional {
			t.Errorf("%s must be required only, got required=%v computed=%v optional=%v", name, attr.Required, attr.Computed, attr.Optional)
		}
		if !roleMemberTestHasModifier(attr.PlanModifiers, requiresReplace) {
			t.Errorf("%s lacks RequiresReplace", name)
		}
		if attr.GetMarkdownDescription() == "" {
			t.Errorf("%s has no description", name)
		}
	}

	for _, name := range []string{"project_id", "role_id"} {
		attr := s.Attributes[name].(schema.StringAttribute)
		for _, good := range []string{roleMemberTestProject, roleMemberTestRole} {
			if roleMemberTestValidateString(attr, good).HasError() {
				t.Errorf("%s rejected UUID %q", name, good)
			}
		}
		for _, bad := range []string{"", "p", "not-a-uuid", "p/" + roleMemberTestRole} {
			if !roleMemberTestValidateString(attr, bad).HasError() {
				t.Errorf("%s accepted non-UUID %q", name, bad)
			}
		}
	}

	memberType := s.Attributes["member_type"].(schema.StringAttribute)
	for _, good := range []string{api.RoleMemberTypeUser, api.RoleMemberTypeRole} {
		if roleMemberTestValidateString(memberType, good).HasError() {
			t.Errorf("member_type rejected %q", good)
		}
	}
	if !roleMemberTestValidateString(memberType, "group").HasError() {
		t.Error(`member_type accepted "group"`)
	}

	memberID := s.Attributes["member_id"].(schema.StringAttribute)
	if !roleMemberTestValidateString(memberID, "").HasError() {
		t.Error("member_id accepted an empty string")
	}
	if roleMemberTestValidateString(memberID, "oidc~alice").HasError() {
		t.Error("member_id rejected a non-empty string")
	}
}

func TestRoleMemberValidateConfigSkipsUnknown(t *testing.T) {
	r := &lakekeeperRoleMemberResource{}
	for _, tc := range []struct {
		name       string
		memberType tftypes.Value
		memberID   tftypes.Value
		wantError  bool
	}{
		{"user", roleMemberTestString(api.RoleMemberTypeUser), roleMemberTestString("oidc~alice"), false},
		{"user with slash", roleMemberTestString(api.RoleMemberTypeUser), roleMemberTestString("oidc~a/b"), false},
		{"role", roleMemberTestString(api.RoleMemberTypeRole), roleMemberTestString(roleMemberTestRoleMember), false},
		{"invalid user id", roleMemberTestString(api.RoleMemberTypeUser), roleMemberTestString("alice"), true},
		{"invalid role id", roleMemberTestString(api.RoleMemberTypeRole), roleMemberTestString("not-a-uuid"), true},
		{"invalid type", roleMemberTestString("group"), roleMemberTestString("oidc~alice"), true},
		{"unknown type", roleMemberTestUnknown(), roleMemberTestString("oidc~alice"), false},
		{"unknown id", roleMemberTestString(api.RoleMemberTypeUser), roleMemberTestUnknown(), false},
		{"both unknown", roleMemberTestUnknown(), roleMemberTestUnknown(), false},
		{"null type", roleMemberTestNull(), roleMemberTestString("oidc~alice"), false},
		{"null id", roleMemberTestString(api.RoleMemberTypeUser), roleMemberTestNull(), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			resp := roleMemberTestValidateConfig(t, r, tc.memberType, tc.memberID)
			if tc.wantError {
				if !resp.Diagnostics.HasError() {
					t.Fatalf("validation passed, want an error")
				}
				found := false
				for _, d := range resp.Diagnostics.Errors() {
					withPath, ok := d.(diag.DiagnosticWithPath)
					if ok && withPath.Path().Equal(path.Root("member_id")) {
						found = true
					}
				}
				if !found {
					t.Errorf("diagnostics %v do not point at member_id", resp.Diagnostics)
				}
				return
			}
			if len(resp.Diagnostics) != 0 {
				t.Errorf("unexpected diagnostics: %v", resp.Diagnostics)
			}
		})
	}
}

func TestRoleMemberImport(t *testing.T) {
	r := &lakekeeperRoleMemberResource{}

	t.Run("user id with slash", func(t *testing.T) {
		raw := roleMemberTestProject + "/" + roleMemberTestRole + "/user/oidc~a/b"
		resp := roleMemberTestImport(t, r, raw)
		if resp.Diagnostics.HasError() {
			t.Fatal(resp.Diagnostics)
		}
		if resp.State.Raw.IsNull() {
			t.Fatal("state is null after import")
		}
		state := roleMemberTestModel(t, resp.State)
		if state.ID.ValueString() != raw ||
			state.ProjectID.ValueString() != roleMemberTestProject ||
			state.RoleID.ValueString() != roleMemberTestRole ||
			state.MemberType.ValueString() != api.RoleMemberTypeUser ||
			state.MemberID.ValueString() != "oidc~a/b" {
			t.Fatalf("unexpected imported state: %+v", state)
		}
	})

	t.Run("role member", func(t *testing.T) {
		raw := roleMemberTestProject + "/" + roleMemberTestRole + "/role/" + roleMemberTestRoleMember
		resp := roleMemberTestImport(t, r, raw)
		if resp.Diagnostics.HasError() {
			t.Fatal(resp.Diagnostics)
		}
		state := roleMemberTestModel(t, resp.State)
		if state.ID.ValueString() != raw ||
			state.ProjectID.ValueString() != roleMemberTestProject ||
			state.RoleID.ValueString() != roleMemberTestRole ||
			state.MemberType.ValueString() != api.RoleMemberTypeRole ||
			state.MemberID.ValueString() != roleMemberTestRoleMember {
			t.Fatalf("unexpected imported state: %+v", state)
		}
	})

	for _, bad := range []string{
		"",
		roleMemberTestProject + "/" + roleMemberTestRole + "/user",
		roleMemberTestProject + "/" + roleMemberTestRole + "/user/",
		"/" + roleMemberTestRole + "/user/oidc~a",
		roleMemberTestProject + "//user/oidc~a",
		"not-a-uuid/" + roleMemberTestRole + "/user/oidc~a",
		roleMemberTestProject + "/not-a-uuid/user/oidc~a",
		roleMemberTestProject + "/" + roleMemberTestRole + "/group/oidc~a",
		roleMemberTestProject + "/" + roleMemberTestRole + "/user/alice",
		roleMemberTestProject + "/" + roleMemberTestRole + "/user/oidc~",
		roleMemberTestProject + "/" + roleMemberTestRole + "/role/not-a-uuid",
	} {
		t.Run("invalid "+bad, func(t *testing.T) {
			resp := roleMemberTestImport(t, r, bad)
			if !resp.Diagnostics.HasError() {
				t.Fatalf("import %q succeeded, want an error", bad)
			}
			if got := fmt.Sprint(resp.Diagnostics); !strings.Contains(got, "Invalid import ID") {
				t.Errorf("import %q diagnostics lack Invalid import ID: %s", bad, got)
			}
			if !resp.State.Raw.IsNull() {
				t.Errorf("import %q wrote state", bad)
			}
		})
	}
}

func TestRoleMemberCreate(t *testing.T) {
	listPath := "/management/v1/role/" + roleMemberTestRole + "/members"
	wantBody := `{"members":[{"type":"user","id":"oidc~a/b"}]}`
	wantID := buildRoleMemberID(roleMemberTestProject, roleMemberTestRole, api.RoleMemberTypeUser, "oidc~a/b")

	t.Run("success", func(t *testing.T) {
		client, requests := newRoleMemberTestClient(t, func(w http.ResponseWriter, req roleMemberTestRequest) {
			switch {
			case req.Method == http.MethodGet && req.Path == listPath:
				_, _ = w.Write([]byte(roleMemberTestListJSON()))
			case req.Method == http.MethodPost && req.Path == listPath:
				_, _ = w.Write([]byte(wantBody))
			default:
				t.Errorf("unexpected request %s %s", req.Method, req.Path)
				w.WriteHeader(http.StatusInternalServerError)
			}
		})
		r := &lakekeeperRoleMemberResource{client: client}
		resp := roleMemberTestCreate(t, r, roleMemberTestProject, roleMemberTestRole, api.RoleMemberTypeUser, "oidc~a/b")
		if resp.Diagnostics.HasError() {
			t.Fatal(resp.Diagnostics)
		}
		if len(*requests) != 2 {
			t.Fatalf("got %d requests, want 2: %+v", len(*requests), *requests)
		}
		get, post := (*requests)[0], (*requests)[1]
		if get.Method != http.MethodGet || get.Path != listPath {
			t.Errorf("first request = %s %s, want GET %s", get.Method, get.Path, listPath)
		}
		if get.ProjectID != roleMemberTestProject {
			t.Errorf("GET x-project-id = %q, want %q", get.ProjectID, roleMemberTestProject)
		}
		if get.Query.Get("type") != api.RoleMemberTypeUser {
			t.Errorf("GET type filter = %q, want user", get.Query.Get("type"))
		}
		if post.Method != http.MethodPost || post.Path != listPath {
			t.Errorf("second request = %s %s, want POST %s", post.Method, post.Path, listPath)
		}
		if post.ProjectID != roleMemberTestProject {
			t.Errorf("POST x-project-id = %q, want %q", post.ProjectID, roleMemberTestProject)
		}
		roleMemberTestRequireJSON(t, post.Body, wantBody)

		if resp.State.Raw.IsNull() {
			t.Fatal("state is null after create")
		}
		state := roleMemberTestModel(t, resp.State)
		if state.ID.ValueString() != wantID ||
			state.ProjectID.ValueString() != roleMemberTestProject ||
			state.RoleID.ValueString() != roleMemberTestRole ||
			state.MemberType.ValueString() != api.RoleMemberTypeUser ||
			state.MemberID.ValueString() != "oidc~a/b" {
			t.Fatalf("unexpected state after create: %+v", state)
		}
	})

	t.Run("existing member is refused with import hint", func(t *testing.T) {
		client, requests := newRoleMemberTestClient(t, func(w http.ResponseWriter, req roleMemberTestRequest) {
			if req.Method != http.MethodGet || req.Path != listPath {
				t.Errorf("unexpected request %s %s", req.Method, req.Path)
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			_, _ = w.Write([]byte(roleMemberTestListJSON(roleMemberTestMemberJSON(api.RoleMemberTypeUser, "oidc~a/b"))))
		})
		r := &lakekeeperRoleMemberResource{client: client}
		resp := roleMemberTestCreate(t, r, roleMemberTestProject, roleMemberTestRole, api.RoleMemberTypeUser, "oidc~a/b")
		if !resp.Diagnostics.HasError() {
			t.Fatal("create succeeded, want an error")
		}
		text := fmt.Sprint(resp.Diagnostics)
		if !strings.Contains(text, "already") {
			t.Errorf("error does not say already: %s", text)
		}
		if !strings.Contains(text, "terraform import") {
			t.Errorf("error lacks terraform import hint: %s", text)
		}
		if !strings.Contains(text, fmt.Sprintf("%q", wantID)) {
			t.Errorf("error lacks quoted full ID %q: %s", wantID, text)
		}
		if len(*requests) != 1 || (*requests)[0].Method != http.MethodGet {
			t.Errorf("requests = %+v, want a single GET list and no POST", *requests)
		}
		if !resp.State.Raw.IsNull() {
			t.Error("state was written for an existing member")
		}
	})

	t.Run("server ignores type filter", func(t *testing.T) {
		client, requests := newRoleMemberTestClient(t, func(w http.ResponseWriter, req roleMemberTestRequest) {
			switch req.Method {
			case http.MethodGet:
				_, _ = w.Write([]byte(roleMemberTestListJSON(
					roleMemberTestMemberJSON(api.RoleMemberTypeRole, roleMemberTestRoleMember),
					roleMemberTestMemberJSON(api.RoleMemberTypeUser, "oidc~someone-else"),
				)))
			case http.MethodPost:
				_, _ = w.Write([]byte(wantBody))
			default:
				t.Errorf("unexpected request %s %s", req.Method, req.Path)
				w.WriteHeader(http.StatusInternalServerError)
			}
		})
		r := &lakekeeperRoleMemberResource{client: client}
		resp := roleMemberTestCreate(t, r, roleMemberTestProject, roleMemberTestRole, api.RoleMemberTypeUser, "oidc~a/b")
		if resp.Diagnostics.HasError() {
			t.Fatal(resp.Diagnostics)
		}
		if len(*requests) != 2 || (*requests)[1].Method != http.MethodPost {
			t.Fatalf("requests = %+v, want GET then POST", *requests)
		}
		if (*requests)[0].Query.Get("type") != api.RoleMemberTypeUser {
			t.Errorf("GET type filter = %q, want user", (*requests)[0].Query.Get("type"))
		}
	})

	t.Run("list error", func(t *testing.T) {
		client, requests := newRoleMemberTestClient(t, func(w http.ResponseWriter, req roleMemberTestRequest) {
			if req.Method != http.MethodGet {
				t.Errorf("unexpected request %s %s", req.Method, req.Path)
			}
			roleMemberTestWriteError(w, http.StatusInternalServerError)
		})
		r := &lakekeeperRoleMemberResource{client: client}
		resp := roleMemberTestCreate(t, r, roleMemberTestProject, roleMemberTestRole, api.RoleMemberTypeUser, "oidc~a/b")
		if !resp.Diagnostics.HasError() {
			t.Fatal("create succeeded, want an error")
		}
		roleMemberTestCheckAPIError(t, resp.Diagnostics, "list role members", roleMemberTestRole, roleMemberTestProject)
		if len(*requests) != 1 || (*requests)[0].Method != http.MethodGet {
			t.Errorf("requests = %+v, want one GET and no POST", *requests)
		}
		if !resp.State.Raw.IsNull() {
			t.Error("state was written after a failed list")
		}
	})

	t.Run("add error keeps pre-write state", func(t *testing.T) {
		client, requests := newRoleMemberTestClient(t, func(w http.ResponseWriter, req roleMemberTestRequest) {
			switch req.Method {
			case http.MethodGet:
				_, _ = w.Write([]byte(roleMemberTestListJSON()))
			case http.MethodPost:
				roleMemberTestWriteError(w, http.StatusInternalServerError)
			default:
				t.Errorf("unexpected request %s %s", req.Method, req.Path)
				w.WriteHeader(http.StatusInternalServerError)
			}
		})
		r := &lakekeeperRoleMemberResource{client: client}
		resp := roleMemberTestCreate(t, r, roleMemberTestProject, roleMemberTestRole, api.RoleMemberTypeUser, "oidc~a/b")
		if !resp.Diagnostics.HasError() {
			t.Fatal("create succeeded, want an error")
		}
		roleMemberTestCheckAPIError(t, resp.Diagnostics, "add role member", roleMemberTestRole, roleMemberTestProject)
		if len(*requests) != 2 || (*requests)[1].Method != http.MethodPost {
			t.Errorf("requests = %+v, want GET then POST", *requests)
		}
		if resp.State.Raw.IsNull() {
			t.Fatal("state is null after a failed add, want pre-write tracking")
		}
		state := roleMemberTestModel(t, resp.State)
		if state.ID.ValueString() != wantID ||
			state.ProjectID.ValueString() != roleMemberTestProject ||
			state.RoleID.ValueString() != roleMemberTestRole ||
			state.MemberType.ValueString() != api.RoleMemberTypeUser ||
			state.MemberID.ValueString() != "oidc~a/b" {
			t.Fatalf("unexpected pre-write state: %+v", state)
		}
	})

	t.Run("invalid resolved pair", func(t *testing.T) {
		client, requests := newRoleMemberTestClient(t, func(w http.ResponseWriter, req roleMemberTestRequest) {
			t.Errorf("unexpected request %s %s", req.Method, req.Path)
			w.WriteHeader(http.StatusInternalServerError)
		})
		r := &lakekeeperRoleMemberResource{client: client}
		resp := roleMemberTestCreate(t, r, roleMemberTestProject, roleMemberTestRole, api.RoleMemberTypeUser, "alice")
		if !resp.Diagnostics.HasError() {
			t.Fatal("create succeeded, want an error")
		}
		if len(*requests) != 0 {
			t.Errorf("sent %d requests, want 0: %+v", len(*requests), *requests)
		}
		if !resp.State.Raw.IsNull() {
			t.Error("state was written for an invalid member ID")
		}
	})
}

func TestRoleMemberCreateRevalidatesResolvedMember(t *testing.T) {
	for _, tc := range []struct {
		name       string
		memberType string
		memberID   string
	}{
		{"invalid user id", api.RoleMemberTypeUser, "alice"},
		{"invalid role id", api.RoleMemberTypeRole, "not-a-uuid"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client, requests := newRoleMemberTestClient(t, func(w http.ResponseWriter, req roleMemberTestRequest) {
				t.Errorf("unexpected request %s %s", req.Method, req.Path)
				w.WriteHeader(http.StatusInternalServerError)
			})
			r := &lakekeeperRoleMemberResource{client: client}
			resp := roleMemberTestCreate(t, r, roleMemberTestProject, roleMemberTestRole, tc.memberType, tc.memberID)
			if !resp.Diagnostics.HasError() {
				t.Fatal("create succeeded, want an error")
			}
			found := false
			for _, d := range resp.Diagnostics.Errors() {
				withPath, ok := d.(diag.DiagnosticWithPath)
				if ok && withPath.Path().Equal(path.Root("member_id")) {
					found = true
				}
			}
			if !found {
				t.Errorf("diagnostics %v do not point at member_id", resp.Diagnostics)
			}
			if len(*requests) != 0 {
				t.Errorf("sent %d requests, want 0: %+v", len(*requests), *requests)
			}
			if !resp.State.Raw.IsNull() {
				t.Error("state is not null after rejected member ID")
			}
		})
	}
}

func TestRoleMemberRead(t *testing.T) {
	const memberType = api.RoleMemberTypeUser
	const memberID = "oidc~alice"
	listPath := "/management/v1/role/" + roleMemberTestRole + "/members"
	metadataPath := "/management/v1/role/" + roleMemberTestRole + "/metadata"
	stateID := buildRoleMemberID(roleMemberTestProject, roleMemberTestRole, memberType, memberID)

	for _, tc := range []struct {
		name          string
		handle        func(t *testing.T, w http.ResponseWriter, req roleMemberTestRequest)
		wantRemoved   bool
		wantError     string
		wantErrorAlso []string
		forbidError   string
		wantRequests  int
		check         func(t *testing.T, reqs []roleMemberTestRequest)
	}{
		{
			name: "present keeps state",
			handle: func(t *testing.T, w http.ResponseWriter, req roleMemberTestRequest) {
				if req.Method != http.MethodGet || req.Path != listPath {
					t.Errorf("unexpected request %s %s", req.Method, req.Path)
				}
				if req.ProjectID != roleMemberTestProject {
					t.Errorf("x-project-id = %q, want %q", req.ProjectID, roleMemberTestProject)
				}
				if req.Query.Get("type") != memberType {
					t.Errorf("type filter = %q, want %q", req.Query.Get("type"), memberType)
				}
				_, _ = w.Write([]byte(roleMemberTestListJSON(
					roleMemberTestMemberJSON(api.RoleMemberTypeRole, roleMemberTestRoleMember),
					roleMemberTestMemberJSON(memberType, memberID),
				)))
			},
			wantRequests: 1,
		},
		{
			name: "absent removes state",
			handle: func(t *testing.T, w http.ResponseWriter, req roleMemberTestRequest) {
				if req.Path != listPath {
					t.Errorf("unexpected request %s %s", req.Method, req.Path)
				}
				_, _ = w.Write([]byte(roleMemberTestListJSON(
					roleMemberTestMemberJSON(api.RoleMemberTypeRole, roleMemberTestRoleMember),
					roleMemberTestMemberJSON(memberType, "oidc~someone-else"),
				)))
			},
			wantRemoved:  true,
			wantRequests: 1,
		},
		{
			name: "pagination finds member on page 2",
			handle: func(t *testing.T, w http.ResponseWriter, req roleMemberTestRequest) {
				if req.Path != listPath {
					t.Errorf("unexpected request %s %s", req.Method, req.Path)
				}
				if req.ProjectID != roleMemberTestProject {
					t.Errorf("x-project-id = %q, want %q", req.ProjectID, roleMemberTestProject)
				}
				if req.Query.Get("type") != memberType {
					t.Errorf("type filter = %q, want %q", req.Query.Get("type"), memberType)
				}
				if req.Query.Get("pageToken") == "" {
					_, _ = w.Write([]byte(`{"members":[],"next-page-token":"next"}`))
					return
				}
				if req.Query.Get("pageToken") != "next" {
					t.Errorf("unexpected pageToken %q", req.Query.Get("pageToken"))
				}
				_, _ = w.Write([]byte(roleMemberTestListJSON(roleMemberTestMemberJSON(memberType, memberID))))
			},
			wantRequests: 2,
			check: func(t *testing.T, reqs []roleMemberTestRequest) {
				if got := reqs[0].Query.Get("pageToken"); got != "" {
					t.Errorf("first page token = %q, want empty", got)
				}
				if got := reqs[1].Query.Get("pageToken"); got != "next" {
					t.Errorf("second page token = %q, want next", got)
				}
			},
		},
		{
			name: "repeated token keeps state with error",
			handle: func(t *testing.T, w http.ResponseWriter, req roleMemberTestRequest) {
				if req.Path != listPath {
					t.Errorf("unexpected request %s %s", req.Method, req.Path)
				}
				_, _ = w.Write([]byte(`{"members":[],"next-page-token":"next"}`))
			},
			wantError:    "repeated page token",
			forbidError:  "list role members: list role members:",
			wantRequests: 2,
		},
		{
			name: "404 removes state",
			handle: func(t *testing.T, w http.ResponseWriter, req roleMemberTestRequest) {
				if req.Path != listPath {
					t.Errorf("unexpected request %s %s", req.Method, req.Path)
				}
				roleMemberTestWriteError(w, http.StatusNotFound)
			},
			wantRemoved:  true,
			wantRequests: 1,
		},
		{
			name: "500 keeps state with error",
			handle: func(t *testing.T, w http.ResponseWriter, req roleMemberTestRequest) {
				if req.Path != listPath {
					t.Errorf("unexpected request %s %s", req.Method, req.Path)
				}
				roleMemberTestWriteError(w, http.StatusInternalServerError)
			},
			wantError:     "Unable to list role members",
			wantErrorAlso: []string{"test error 500"},
			forbidError:   "list role members: list role members: list role members:",
			wantRequests:  1,
		},
		{
			name: "403 with role absent removes state",
			handle: func(t *testing.T, w http.ResponseWriter, req roleMemberTestRequest) {
				switch req.Path {
				case listPath:
					if req.ProjectID != roleMemberTestProject {
						t.Errorf("list x-project-id = %q, want %q", req.ProjectID, roleMemberTestProject)
					}
					roleMemberTestWriteError(w, http.StatusForbidden)
				case metadataPath:
					if req.ProjectID != "" {
						t.Errorf("metadata x-project-id = %q, want none", req.ProjectID)
					}
					roleMemberTestWriteError(w, http.StatusNotFound)
				default:
					t.Errorf("unexpected request %s %s", req.Method, req.Path)
					w.WriteHeader(http.StatusInternalServerError)
				}
			},
			wantRemoved:  true,
			wantRequests: 2,
			check: func(t *testing.T, reqs []roleMemberTestRequest) {
				roleMemberTestCheckMetadataRequest(t, reqs)
			},
		},
		{
			name: "403 with role present keeps state with error",
			handle: func(t *testing.T, w http.ResponseWriter, req roleMemberTestRequest) {
				switch req.Path {
				case listPath:
					if req.ProjectID != roleMemberTestProject {
						t.Errorf("list x-project-id = %q, want %q", req.ProjectID, roleMemberTestProject)
					}
					roleMemberTestWriteError(w, http.StatusForbidden)
				case metadataPath:
					if req.ProjectID != "" {
						t.Errorf("metadata x-project-id = %q, want none", req.ProjectID)
					}
					_, _ = w.Write([]byte(roleMemberTestMetadataJSON()))
				default:
					t.Errorf("unexpected request %s %s", req.Method, req.Path)
					w.WriteHeader(http.StatusInternalServerError)
				}
			},
			wantError:     "Unable to list role members",
			wantErrorAlso: []string{"test error 403"},
			wantRequests:  2,
			check: func(t *testing.T, reqs []roleMemberTestRequest) {
				roleMemberTestCheckMetadataRequest(t, reqs)
			},
		},
		{
			name: "403 with role check error keeps state with error",
			handle: func(t *testing.T, w http.ResponseWriter, req roleMemberTestRequest) {
				switch req.Path {
				case listPath:
					if req.ProjectID != roleMemberTestProject {
						t.Errorf("list x-project-id = %q, want %q", req.ProjectID, roleMemberTestProject)
					}
					roleMemberTestWriteError(w, http.StatusForbidden)
				case metadataPath:
					if req.ProjectID != "" {
						t.Errorf("metadata x-project-id = %q, want none", req.ProjectID)
					}
					roleMemberTestWriteError(w, http.StatusInternalServerError)
				default:
					t.Errorf("unexpected request %s %s", req.Method, req.Path)
					w.WriteHeader(http.StatusInternalServerError)
				}
			},
			wantError:     "Unable to confirm role deletion",
			wantErrorAlso: []string{"test error 403", "test error 500", "role existence check failed"},
			wantRequests:  2,
			check: func(t *testing.T, reqs []roleMemberTestRequest) {
				roleMemberTestCheckMetadataRequest(t, reqs)
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client, requests := newRoleMemberTestClient(t, func(w http.ResponseWriter, req roleMemberTestRequest) {
				tc.handle(t, w, req)
			})
			r := &lakekeeperRoleMemberResource{client: client}
			state := roleMemberTestState(t, r, stateID, roleMemberTestProject, roleMemberTestRole, memberType, memberID)
			resp := &resource.ReadResponse{State: state}
			r.Read(context.Background(), resource.ReadRequest{State: state}, resp)

			if len(*requests) != tc.wantRequests {
				t.Errorf("requests = %d, want %d: %+v", len(*requests), tc.wantRequests, *requests)
			}
			if tc.check != nil {
				tc.check(t, *requests)
			}
			if removed := resp.State.Raw.IsNull(); removed != tc.wantRemoved {
				t.Errorf("removed from state = %v, want %v", removed, tc.wantRemoved)
			}
			if tc.wantError == "" {
				if resp.Diagnostics.HasError() {
					t.Errorf("unexpected error: %v", resp.Diagnostics)
				}
			} else {
				if !resp.Diagnostics.HasError() {
					t.Fatalf("want error containing %q, got none", tc.wantError)
				}
				got := fmt.Sprint(resp.Diagnostics)
				if !strings.Contains(got, tc.wantError) {
					t.Errorf("diagnostics %q lack %q", got, tc.wantError)
				}
				for _, want := range tc.wantErrorAlso {
					if !strings.Contains(got, want) {
						t.Errorf("diagnostics %q lack %q", got, want)
					}
				}
				if tc.forbidError != "" && strings.Contains(got, tc.forbidError) {
					t.Errorf("diagnostics %q contain forbidden %q", got, tc.forbidError)
				}
			}
			if !resp.State.Raw.IsNull() {
				state := roleMemberTestModel(t, resp.State)
				if state.ID.ValueString() != stateID ||
					state.ProjectID.ValueString() != roleMemberTestProject ||
					state.RoleID.ValueString() != roleMemberTestRole ||
					state.MemberType.ValueString() != memberType ||
					state.MemberID.ValueString() != memberID {
					t.Errorf("state changed: %+v", state)
				}
			}
		})
	}
}

func TestRoleMemberDelete(t *testing.T) {
	const memberType = api.RoleMemberTypeUser
	const memberID = "oidc~a/b"
	deletePath := "/management/v1/role/" + roleMemberTestRole + "/members/user/oidc~a%2Fb"
	metadataPath := "/management/v1/role/" + roleMemberTestRole + "/metadata"
	stateID := buildRoleMemberID(roleMemberTestProject, roleMemberTestRole, memberType, memberID)

	for _, tc := range []struct {
		name          string
		handle        func(t *testing.T, w http.ResponseWriter, req roleMemberTestRequest)
		wantRemoved   bool
		wantError     string
		wantErrorAlso []string
		wantRequests  int
		check         func(t *testing.T, reqs []roleMemberTestRequest)
	}{
		{
			name: "204 removes state",
			handle: func(t *testing.T, w http.ResponseWriter, req roleMemberTestRequest) {
				if req.Method != http.MethodDelete || req.Path != deletePath {
					t.Errorf("delete request = %s %s, want DELETE %s", req.Method, req.Path, deletePath)
				}
				if req.ProjectID != roleMemberTestProject {
					t.Errorf("delete x-project-id = %q, want %q", req.ProjectID, roleMemberTestProject)
				}
				w.WriteHeader(http.StatusNoContent)
			},
			wantRemoved:  true,
			wantRequests: 1,
		},
		{
			name: "404 removes state",
			handle: func(t *testing.T, w http.ResponseWriter, req roleMemberTestRequest) {
				if req.Method != http.MethodDelete || req.Path != deletePath {
					t.Errorf("delete request = %s %s, want DELETE %s", req.Method, req.Path, deletePath)
				}
				if req.ProjectID != roleMemberTestProject {
					t.Errorf("delete x-project-id = %q, want %q", req.ProjectID, roleMemberTestProject)
				}
				roleMemberTestWriteError(w, http.StatusNotFound)
			},
			wantRemoved:  true,
			wantRequests: 1,
		},
		{
			name: "403 with role absent removes state",
			handle: func(t *testing.T, w http.ResponseWriter, req roleMemberTestRequest) {
				switch {
				case req.Method == http.MethodDelete && req.Path == deletePath:
					if req.ProjectID != roleMemberTestProject {
						t.Errorf("delete x-project-id = %q, want %q", req.ProjectID, roleMemberTestProject)
					}
					roleMemberTestWriteError(w, http.StatusForbidden)
				case req.Method == http.MethodGet && req.Path == metadataPath:
					if req.ProjectID != "" {
						t.Errorf("metadata x-project-id = %q, want none", req.ProjectID)
					}
					roleMemberTestWriteError(w, http.StatusNotFound)
				default:
					t.Errorf("unexpected request %s %s", req.Method, req.Path)
					w.WriteHeader(http.StatusInternalServerError)
				}
			},
			wantRemoved:  true,
			wantRequests: 2,
			check: func(t *testing.T, reqs []roleMemberTestRequest) {
				roleMemberTestCheckMetadataRequest(t, reqs)
			},
		},
		{
			name: "403 with role present keeps state with error",
			handle: func(t *testing.T, w http.ResponseWriter, req roleMemberTestRequest) {
				switch {
				case req.Method == http.MethodDelete && req.Path == deletePath:
					if req.ProjectID != roleMemberTestProject {
						t.Errorf("delete x-project-id = %q, want %q", req.ProjectID, roleMemberTestProject)
					}
					roleMemberTestWriteError(w, http.StatusForbidden)
				case req.Method == http.MethodGet && req.Path == metadataPath:
					if req.ProjectID != "" {
						t.Errorf("metadata x-project-id = %q, want none", req.ProjectID)
					}
					_, _ = w.Write([]byte(roleMemberTestMetadataJSON()))
				default:
					t.Errorf("unexpected request %s %s", req.Method, req.Path)
					w.WriteHeader(http.StatusInternalServerError)
				}
			},
			wantError:     "Unable to remove role member",
			wantErrorAlso: []string{"test error 403"},
			wantRequests:  2,
			check: func(t *testing.T, reqs []roleMemberTestRequest) {
				roleMemberTestCheckMetadataRequest(t, reqs)
			},
		},
		{
			name: "403 with role check error keeps state with error",
			handle: func(t *testing.T, w http.ResponseWriter, req roleMemberTestRequest) {
				switch {
				case req.Method == http.MethodDelete && req.Path == deletePath:
					if req.ProjectID != roleMemberTestProject {
						t.Errorf("delete x-project-id = %q, want %q", req.ProjectID, roleMemberTestProject)
					}
					roleMemberTestWriteError(w, http.StatusForbidden)
				case req.Method == http.MethodGet && req.Path == metadataPath:
					if req.ProjectID != "" {
						t.Errorf("metadata x-project-id = %q, want none", req.ProjectID)
					}
					roleMemberTestWriteError(w, http.StatusInternalServerError)
				default:
					t.Errorf("unexpected request %s %s", req.Method, req.Path)
					w.WriteHeader(http.StatusInternalServerError)
				}
			},
			wantError:     "Unable to confirm role deletion",
			wantErrorAlso: []string{"test error 403", "test error 500", "role existence check failed"},
			wantRequests:  2,
			check: func(t *testing.T, reqs []roleMemberTestRequest) {
				roleMemberTestCheckMetadataRequest(t, reqs)
			},
		},
		{
			name: "500 keeps state with error",
			handle: func(t *testing.T, w http.ResponseWriter, req roleMemberTestRequest) {
				if req.Method != http.MethodDelete || req.Path != deletePath {
					t.Errorf("delete request = %s %s, want DELETE %s", req.Method, req.Path, deletePath)
				}
				if req.ProjectID != roleMemberTestProject {
					t.Errorf("delete x-project-id = %q, want %q", req.ProjectID, roleMemberTestProject)
				}
				roleMemberTestWriteError(w, http.StatusInternalServerError)
			},
			wantError:     "Unable to remove role member",
			wantErrorAlso: []string{"test error 500"},
			wantRequests:  1,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client, requests := newRoleMemberTestClient(t, func(w http.ResponseWriter, req roleMemberTestRequest) {
				tc.handle(t, w, req)
			})
			r := &lakekeeperRoleMemberResource{client: client}
			state := roleMemberTestState(t, r, stateID, roleMemberTestProject, roleMemberTestRole, memberType, memberID)
			resp := &resource.DeleteResponse{State: state}
			r.Delete(context.Background(), resource.DeleteRequest{State: state}, resp)

			if len(*requests) != tc.wantRequests {
				t.Errorf("requests = %d, want %d: %+v", len(*requests), tc.wantRequests, *requests)
			}
			if tc.check != nil {
				tc.check(t, *requests)
			}
			if removed := resp.State.Raw.IsNull(); removed != tc.wantRemoved {
				t.Errorf("removed from state = %v, want %v", removed, tc.wantRemoved)
			}
			if tc.wantError == "" {
				if resp.Diagnostics.HasError() {
					t.Errorf("unexpected error: %v", resp.Diagnostics)
				}
			} else {
				if !resp.Diagnostics.HasError() {
					t.Fatalf("want error containing %q, got none", tc.wantError)
				}
				got := fmt.Sprint(resp.Diagnostics)
				if !strings.Contains(got, tc.wantError) {
					t.Errorf("diagnostics %q lack %q", got, tc.wantError)
				}
				for _, want := range tc.wantErrorAlso {
					if !strings.Contains(got, want) {
						t.Errorf("diagnostics %q lack %q", got, want)
					}
				}
			}
		})
	}
}

func TestRoleMemberUpdateGuard(t *testing.T) {
	client, requests := newRoleMemberTestClient(t, func(w http.ResponseWriter, req roleMemberTestRequest) {
		t.Errorf("unexpected request %s %s", req.Method, req.Path)
		w.WriteHeader(http.StatusInternalServerError)
	})
	r := &lakekeeperRoleMemberResource{client: client}
	state := roleMemberTestState(t, r,
		buildRoleMemberID(roleMemberTestProject, roleMemberTestRole, api.RoleMemberTypeUser, "oidc~alice"),
		roleMemberTestProject, roleMemberTestRole, api.RoleMemberTypeUser, "oidc~alice")
	plan := roleMemberTestPlan(t, r, roleMemberTestProject, roleMemberTestRole, api.RoleMemberTypeUser, "oidc~bob")
	resp := &resource.UpdateResponse{State: state}
	r.Update(context.Background(), resource.UpdateRequest{Plan: plan, State: state}, resp)
	if !resp.Diagnostics.HasError() {
		t.Fatal("update succeeded, want an error")
	}
	if got := fmt.Sprint(resp.Diagnostics); !strings.Contains(got, "Role membership updates require replacement") {
		t.Errorf("diagnostics %q lack the replacement guard message", got)
	}
	if len(*requests) != 0 {
		t.Errorf("sent %d requests, want 0: %+v", len(*requests), *requests)
	}
}

// --- helpers ---

func roleMemberTestSchema(t *testing.T, r *lakekeeperRoleMemberResource) schema.Schema {
	t.Helper()
	var resp resource.SchemaResponse
	r.Schema(context.Background(), resource.SchemaRequest{}, &resp)
	if resp.Diagnostics.HasError() {
		t.Fatal(resp.Diagnostics)
	}
	return resp.Schema
}

func roleMemberTestString(v string) tftypes.Value {
	return tftypes.NewValue(tftypes.String, v)
}

func roleMemberTestUnknown() tftypes.Value {
	return tftypes.NewValue(tftypes.String, tftypes.UnknownValue)
}

func roleMemberTestNull() tftypes.Value {
	return tftypes.NewValue(tftypes.String, nil)
}

func roleMemberTestRaw(t *testing.T, s schema.Schema, id, projectID, roleID, memberType, memberID tftypes.Value) tftypes.Value {
	t.Helper()
	return tftypes.NewValue(s.Type().TerraformType(context.Background()), map[string]tftypes.Value{
		"id":          id,
		"project_id":  projectID,
		"role_id":     roleID,
		"member_type": memberType,
		"member_id":   memberID,
	})
}

func roleMemberTestPlan(t *testing.T, r *lakekeeperRoleMemberResource, projectID, roleID, memberType, memberID string) tfsdk.Plan {
	t.Helper()
	s := roleMemberTestSchema(t, r)
	return tfsdk.Plan{
		Schema: s,
		Raw: roleMemberTestRaw(t, s,
			roleMemberTestUnknown(),
			roleMemberTestString(projectID),
			roleMemberTestString(roleID),
			roleMemberTestString(memberType),
			roleMemberTestString(memberID),
		),
	}
}

func roleMemberTestState(t *testing.T, r *lakekeeperRoleMemberResource, id, projectID, roleID, memberType, memberID string) tfsdk.State {
	t.Helper()
	s := roleMemberTestSchema(t, r)
	return tfsdk.State{
		Schema: s,
		Raw: roleMemberTestRaw(t, s,
			roleMemberTestString(id),
			roleMemberTestString(projectID),
			roleMemberTestString(roleID),
			roleMemberTestString(memberType),
			roleMemberTestString(memberID),
		),
	}
}

func roleMemberTestNullState(t *testing.T, r *lakekeeperRoleMemberResource) tfsdk.State {
	t.Helper()
	s := roleMemberTestSchema(t, r)
	return tfsdk.State{Schema: s, Raw: tftypes.NewValue(s.Type().TerraformType(context.Background()), nil)}
}

func roleMemberTestCreate(t *testing.T, r *lakekeeperRoleMemberResource, projectID, roleID, memberType, memberID string) *resource.CreateResponse {
	t.Helper()
	plan := roleMemberTestPlan(t, r, projectID, roleID, memberType, memberID)
	resp := &resource.CreateResponse{State: roleMemberTestNullState(t, r)}
	r.Create(context.Background(), resource.CreateRequest{Plan: plan}, resp)
	return resp
}

func roleMemberTestImport(t *testing.T, r *lakekeeperRoleMemberResource, id string) *resource.ImportStateResponse {
	t.Helper()
	resp := &resource.ImportStateResponse{State: roleMemberTestNullState(t, r)}
	r.ImportState(context.Background(), resource.ImportStateRequest{ID: id}, resp)
	return resp
}

func roleMemberTestValidateConfig(t *testing.T, r *lakekeeperRoleMemberResource, memberType, memberID tftypes.Value) *resource.ValidateConfigResponse {
	t.Helper()
	s := roleMemberTestSchema(t, r)
	raw := roleMemberTestRaw(t, s,
		roleMemberTestNull(),
		roleMemberTestString(roleMemberTestProject),
		roleMemberTestString(roleMemberTestRole),
		memberType,
		memberID,
	)
	resp := &resource.ValidateConfigResponse{}
	r.ValidateConfig(context.Background(), resource.ValidateConfigRequest{Config: tfsdk.Config{Schema: s, Raw: raw}}, resp)
	return resp
}

func roleMemberTestModel(t *testing.T, state tfsdk.State) lakekeeperRoleMemberResourceModel {
	t.Helper()
	var model lakekeeperRoleMemberResourceModel
	if diags := state.Get(context.Background(), &model); diags.HasError() {
		t.Fatal(diags)
	}
	return model
}

func roleMemberTestHasModifier(mods []planmodifier.String, want reflect.Type) bool {
	for _, m := range mods {
		if reflect.TypeOf(m) == want {
			return true
		}
	}
	return false
}

func roleMemberTestValidateString(attr schema.StringAttribute, value string) diag.Diagnostics {
	resp := validator.StringResponse{}
	for _, v := range attr.Validators {
		v.ValidateString(context.Background(), validator.StringRequest{
			Path:        path.Root("test"),
			ConfigValue: types.StringValue(value),
		}, &resp)
	}
	return resp.Diagnostics
}

type roleMemberTestRequest struct {
	Method    string
	Path      string
	Query     url.Values
	ProjectID string
	Body      []byte
}

func newRoleMemberTestClient(t *testing.T, handle func(w http.ResponseWriter, req roleMemberTestRequest)) (*api.Client, *[]roleMemberTestRequest) {
	t.Helper()
	var requests []roleMemberTestRequest
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		rec := roleMemberTestRequest{
			Method:    r.Method,
			Path:      r.URL.EscapedPath(),
			Query:     r.URL.Query(),
			ProjectID: r.Header.Get("x-project-id"),
			Body:      body,
		}
		requests = append(requests, rec)
		w.Header().Set("Content-Type", "application/json")
		handle(w, rec)
	}))
	t.Cleanup(server.Close)
	client, err := api.NewStaticTokenClient(context.Background(), server.URL, "test")
	if err != nil {
		t.Fatal(err)
	}
	return client, &requests
}

func roleMemberTestListJSON(members ...string) string {
	return `{"members":[` + strings.Join(members, ",") + `]}`
}

func roleMemberTestMemberJSON(memberType, memberID string) string {
	if memberType == api.RoleMemberTypeRole {
		return fmt.Sprintf(`{"type":"role","id":%q,"ident":"lakekeeper~r","name":"role"}`, memberID)
	}
	return fmt.Sprintf(`{"type":"user","id":%q,"name":"user","email":"u@example.com","user-type":"human"}`, memberID)
}

func roleMemberTestMetadataJSON() string {
	return fmt.Sprintf(`{"id":%q,"ident":"lakekeeper~r","name":"role","project-id":%q,"provider-id":"lakekeeper","source-id":%q}`,
		roleMemberTestRole, roleMemberTestProject, roleMemberTestRole)
}

func roleMemberTestWriteError(w http.ResponseWriter, status int) {
	w.WriteHeader(status)
	_, _ = fmt.Fprintf(w, `{"error":{"code":%d,"type":"Test","message":"test error %d"}}`, status, status)
}

func roleMemberTestRequireJSON(t *testing.T, got []byte, want string) {
	t.Helper()
	var gotValue, wantValue any
	if err := json.Unmarshal(got, &gotValue); err != nil {
		t.Fatalf("response body is not JSON: %s (%v)", got, err)
	}
	if err := json.Unmarshal([]byte(want), &wantValue); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(gotValue, wantValue) {
		t.Errorf("JSON body = %s, want %s", got, want)
	}
}

func roleMemberTestCheckAPIError(t *testing.T, diags diag.Diagnostics, op, roleID, projectID string) {
	t.Helper()
	if !diags.HasError() {
		t.Fatal("want an API error, got none")
	}
	wantSummary := "Lakekeeper API error occurred"
	wantDetail := fmt.Sprintf("Unable to %s for role %s in project %s,", op, roleID, projectID)
	for _, d := range diags.Errors() {
		if d.Summary() == wantSummary && strings.Contains(d.Detail(), wantDetail) {
			return
		}
	}
	t.Errorf("diagnostics %v lack summary %q and detail prefix %q", diags, wantSummary, wantDetail)
}

func roleMemberTestCheckMetadataRequest(t *testing.T, reqs []roleMemberTestRequest) {
	t.Helper()
	if len(reqs) != 2 {
		return
	}
	meta := reqs[1]
	if meta.Method != http.MethodGet || meta.Path != "/management/v1/role/"+roleMemberTestRole+"/metadata" {
		t.Errorf("metadata request = %s %s", meta.Method, meta.Path)
	}
	if meta.ProjectID != "" {
		t.Errorf("metadata x-project-id = %q, want none", meta.ProjectID)
	}
	if reqs[0].ProjectID != roleMemberTestProject {
		t.Errorf("first request x-project-id = %q, want %q", reqs[0].ProjectID, roleMemberTestProject)
	}
}
