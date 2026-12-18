package provider

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/lakekeeper/terraform-provider-lakekeeper/internal/provider/api"
)

const (
	listTestProject   = "11111111-1111-4111-8111-111111111111"
	listTestWarehouse = "22222222-2222-4222-8222-222222222222"
)

// listTestWarehouseJSON is one warehouse list item with every field the SDK requires.
func listTestWarehouseJSON(id, project, name string, protected bool) string {
	return fmt.Sprintf(`{"id":%q,"warehouse-id":%q,"project-id":%q,"name":%q,"protected":%t,"status":"active","allowed-format-versions":[1,2],"delete-profile":{"type":"hard"},"storage-profile":{"type":"gcs","bucket":"b"}}`, id, id, project, name, protected)
}

func listTestClient(t *testing.T, handler http.HandlerFunc) *api.Client {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		handler(w, r)
	}))
	t.Cleanup(server.Close)
	client, err := api.NewStaticTokenClient(t.Context(), server.URL, "test")
	if err != nil {
		t.Fatal(err)
	}
	return client
}

// readListDataSource runs Read with config as input and decodes the resulting state.
func readListDataSource[M any](t *testing.T, d datasource.DataSource, config M) (M, string) {
	t.Helper()
	var schema datasource.SchemaResponse
	d.Schema(t.Context(), datasource.SchemaRequest{}, &schema)
	state := tfsdk.State{Schema: schema.Schema}
	if diags := state.Set(t.Context(), config); diags.HasError() {
		t.Fatal(diags)
	}
	resp := datasource.ReadResponse{State: state}
	d.Read(t.Context(), datasource.ReadRequest{Config: tfsdk.Config{Schema: schema.Schema, Raw: state.Raw}}, &resp)
	var result M
	if resp.Diagnostics.HasError() {
		return result, resp.Diagnostics[0].Detail()
	}
	if diags := resp.State.Get(t.Context(), &result); diags.HasError() {
		t.Fatal(diags)
	}
	return result, ""
}

func TestProjectsListSortedByName(t *testing.T) {
	client := listTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/management/v1/project-list" {
			t.Errorf("unexpected request %s", r.URL)
		}
		_, _ = w.Write([]byte(`{"projects":[{"project-id":"b","project-name":"zeta"},{"project-id":"a","project-name":"alpha"}]}`))
	})
	result, err := readListDataSource(t, &lakekeeperProjectsDataSource{client: client}, lakekeeperProjectsDataSourceModel{})
	if err != "" || len(result.Projects) != 2 || result.Projects[0].Name.ValueString() != "alpha" || result.Projects[1].ID.ValueString() != "b" {
		t.Fatalf("projects=%+v err=%s", result.Projects, err)
	}
}

func TestWarehousesList(t *testing.T) {
	for _, tc := range []struct {
		name, body, wantError string
	}{
		{"sorted", `{"warehouses":[` + listTestWarehouseJSON("w2", listTestProject, "zeta", false) + `,` + listTestWarehouseJSON("w1", listTestProject, "alpha", true) + `]}`, ""},
		{"other project", `{"warehouses":[` + listTestWarehouseJSON("w1", "other", "alpha", false) + `]}`, "from project other"},
		{"invalid project UUID", `{}`, "UUID"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client := listTestClient(t, func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/management/v1/warehouse" || r.URL.Query().Has("warehouseStatus[]") {
					t.Errorf("unexpected request %s", r.URL)
				}
				_, _ = w.Write([]byte(tc.body))
			})
			pid := listTestProject
			if tc.name == "invalid project UUID" {
				pid = "not-a-uuid"
			}
			result, err := readListDataSource(t, &lakekeeperWarehousesDataSource{client: client}, lakekeeperWarehousesDataSourceModel{ProjectID: types.StringValue(pid)})
			if tc.wantError != "" {
				if !strings.Contains(err, tc.wantError) {
					t.Fatalf("wanted %q, got %q", tc.wantError, err)
				}
				return
			}
			got := result.Warehouses
			if err != "" || len(got) != 2 || got[0].Name.ValueString() != "alpha" || !got[0].Protected.ValueBool() {
				t.Fatalf("warehouses=%+v err=%s", got, err)
			}
		})
	}
}

func TestNamespacesList(t *testing.T) {
	for _, tc := range []struct {
		name, warehouse string
		parent          []string
		pages           []string
		wantNames       []string
		wantError       string
	}{
		{"top level across pages", listTestWarehouse, nil, []string{
			`{"namespaces":[["instrument"]],"namespace-uuids":["22222222-2222-4222-8222-222222222222"],"next-page-token":"next"}`,
			`{"namespaces":[["analyzer"]],"namespace-uuids":["11111111-1111-4111-8111-111111111111"],"next-page-token":null}`,
		}, []string{"analyzer", "instrument"}, ""},
		{"children of a nested parent", listTestWarehouse, []string{"reference", "instruments"}, []string{
			`{"namespaces":[["reference","instruments","xrd"]],"namespace-uuids":["33333333-3333-4333-8333-333333333333"]}`,
		}, []string{"reference.instruments.xrd"}, ""},
		{"parent with dot in level name", listTestWarehouse, []string{"a.b"}, []string{
			`{"namespaces":[["a.b","child"]],"namespace-uuids":["44444444-4444-4444-8444-444444444444"]}`,
		}, []string{"a.b.child"}, ""},
		{"empty", listTestWarehouse, nil, []string{`{"namespaces":[]}`}, []string{}, ""},
		{"uuid count mismatch", listTestWarehouse, nil, []string{`{"namespaces":[["a"]],"namespace-uuids":[]}`}, nil, "1 namespaces"},
		{"outside the parent", listTestWarehouse, []string{"reference"}, []string{`{"namespaces":[["other","x"]],"namespace-uuids":["55555555-5555-4555-8555-555555555555"]}`}, nil, "outside the requested parent"},
		{"repeated token", listTestWarehouse, nil, []string{
			`{"namespaces":[],"next-page-token":"next"}`, `{"namespaces":[],"next-page-token":"next"}`,
		}, nil, "repeated"},
		{"later page fails", listTestWarehouse, nil, []string{`{"namespaces":[],"next-page-token":"next"}`, "error"}, nil, "list namespaces"},
		{"warehouse is not a UUID", "../x", nil, nil, nil, "UUID"},
		{"empty parent level", listTestWarehouse, []string{"a", ""}, nil, nil, "non-empty"},
		{"invalid namespace UUID", listTestWarehouse, nil, []string{`{"namespaces":[["a"]],"namespace-uuids":["not-a-uuid"]}`}, nil, "invalid namespace UUID"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			client := listTestClient(t, func(w http.ResponseWriter, r *http.Request) {
				q := r.URL.Query()
				if r.Method != http.MethodGet || r.URL.Path != "/catalog/v1/"+listTestWarehouse+"/namespaces" || q.Get("returnUuids") != "true" {
					t.Errorf("unexpected request %s %s", r.Method, r.URL)
				}
				if want := strings.Join(tc.parent, "\x1f"); q.Get("parent") != want {
					t.Errorf("parent=%q, want %q", q.Get("parent"), want)
				}
				if (calls > 0) != (q.Get("pageToken") == "next") {
					t.Errorf("call %d sent pageToken %q", calls, q.Get("pageToken"))
				}
				if calls >= len(tc.pages) {
					t.Error("unexpected extra page")
					w.WriteHeader(500)
					return
				}
				page := tc.pages[calls]
				calls++
				if page == "error" {
					w.WriteHeader(403)
					_, _ = w.Write([]byte(`{"error":{"message":"denied","type":"Forbidden","code":403}}`))
					return
				}
				_, _ = w.Write([]byte(page))
			})
			config := lakekeeperNamespacesDataSourceModel{WarehouseID: types.StringValue(tc.warehouse), Parent: tc.parent}
			result, err := readListDataSource(t, &lakekeeperNamespacesDataSource{client: client}, config)
			if tc.wantError != "" {
				if !strings.Contains(err, tc.wantError) {
					t.Fatalf("wanted %q, got %q", tc.wantError, err)
				}
				return
			}
			names := []string{}
			for _, ns := range result.Namespaces {
				names = append(names, strings.Join(ns.Parts, "."))
				if ns.ID.ValueString() == "" || len(ns.Parts) == 0 {
					t.Errorf("incomplete namespace %+v", ns)
				}
			}
			if err != "" || strings.Join(names, ",") != strings.Join(tc.wantNames, ",") {
				t.Fatalf("names=%v err=%s", names, err)
			}
		})
	}
}

func listTestUserJSON(id, name string) string {
	return fmt.Sprintf(`{"id":%q,"name":%q,"user-type":"human","last-updated-with":"create-endpoint","created-at":"2026-01-02T03:04:05Z"}`, id, name)
}

func TestUsersList(t *testing.T) {
	pages := []string{
		`{"users":[` + listTestUserJSON("u2", "zeta") + `,` + listTestUserJSON("u1", "alpha") + `],"next-page-token":"next"}`,
		`{"users":[` + listTestUserJSON("u3", "beta") + `],"next-page-token":null}`,
	}
	calls := 0
	client := listTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if r.Method != http.MethodGet || r.URL.Path != "/management/v1/user" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL)
		}
		if got := q.Get("name"); got != "alice" {
			t.Errorf("name filter %q, want alice", got)
		}
		if (calls > 0) != (q.Get("pageToken") == "next") {
			t.Errorf("call %d sent pageToken %q", calls, q.Get("pageToken"))
		}
		if calls >= len(pages) {
			t.Error("unexpected extra page")
			w.WriteHeader(500)
			return
		}
		page := pages[calls]
		calls++
		_, _ = w.Write([]byte(page))
	})

	result, errText := readListDataSource(t, &lakekeeperUsersDataSource{client: client}, lakekeeperUsersDataSourceModel{Name: types.StringValue("alice")})
	if errText != "" {
		t.Fatal(errText)
	}
	names := make([]string, 0, len(result.Users))
	for _, u := range result.Users {
		names = append(names, u.Name.ValueString())
		if u.ID.ValueString() == "" || u.UserType.ValueString() != "human" || u.CreatedAt.ValueString() == "" {
			t.Errorf("incomplete user %+v", u)
		}
	}
	if want := []string{"alpha", "beta", "zeta"}; !slices.Equal(names, want) {
		t.Errorf("names %v, want %v", names, want)
	}
	if !result.Name.Equal(types.StringValue("alice")) {
		t.Errorf("name = %v, want the configured filter", result.Name)
	}
}

func TestUsersListError(t *testing.T) {
	client := listTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"error":{"code":403,"message":"denied","type":"Forbidden"}}`))
	})
	_, errText := readListDataSource(t, &lakekeeperUsersDataSource{client: client}, lakekeeperUsersDataSourceModel{})
	if !strings.Contains(errText, "list users") {
		t.Errorf("error %q, want the failed listing", errText)
	}
}

func TestUserRolesList(t *testing.T) {
	for _, tc := range []struct {
		name       string
		transitive bool
		path       string
		pages      []string
		wantNames  []string
		wantError  string
	}{
		{
			name: "direct", path: "/management/v1/user/oidc~a%2Fb/roles",
			pages: []string{
				`{"roles":[{"id":"r2","ident":"lakekeeper/r2","name":"zeta"},{"id":"r1","ident":"lakekeeper/r1","name":"alpha"}],"next-page-token":"next"}`,
				`{"roles":[{"id":"r3","ident":"lakekeeper/r3","name":"beta"}],"next-page-token":null}`,
			},
			wantNames: []string{"alpha", "beta", "zeta"},
		},
		{
			name: "transitive", transitive: true, path: "/management/v1/user/oidc~a%2Fb/roles/transitive",
			pages:     []string{`{"roles":[{"id":"r1","ident":"lakekeeper/r1","name":"alpha"}]}`},
			wantNames: []string{"alpha"},
		},
		{
			name: "transitive unsupported", transitive: true, path: "/management/v1/user/oidc~a%2Fb/roles/transitive",
			pages:     []string{`{"error":{"code":501,"message":"not supported","type":"NotImplemented"}}`},
			wantError: "does not list transitive roles",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			client := listTestClient(t, func(w http.ResponseWriter, r *http.Request) {
				q := r.URL.Query()
				if r.URL.EscapedPath() != tc.path {
					t.Errorf("path %q, want %q", r.URL.EscapedPath(), tc.path)
				}
				if got := r.Header.Get("x-project-id"); got != "p1" {
					t.Errorf("x-project-id %q, want p1", got)
				}
				if (calls > 0) != (q.Get("pageToken") == "next") {
					t.Errorf("call %d sent pageToken %q", calls, q.Get("pageToken"))
				}
				if calls >= len(tc.pages) {
					t.Error("unexpected extra page")
					w.WriteHeader(500)
					return
				}
				page := tc.pages[calls]
				calls++
				if tc.wantError != "" {
					w.WriteHeader(http.StatusNotImplemented)
				}
				_, _ = w.Write([]byte(page))
			})

			config := lakekeeperUserRolesDataSourceModel{
				ProjectID:  types.StringValue("p1"),
				UserID:     types.StringValue("oidc~a/b"),
				Transitive: types.BoolValue(tc.transitive),
			}
			result, errText := readListDataSource(t, &lakekeeperUserRolesDataSource{client: client}, config)
			if tc.wantError != "" {
				if !strings.Contains(errText, tc.wantError) {
					t.Fatalf("wanted %q, got %q", tc.wantError, errText)
				}
				return
			}
			if errText != "" {
				t.Fatal(errText)
			}
			names := make([]string, 0, len(result.Roles))
			for _, r := range result.Roles {
				names = append(names, r.Name.ValueString())
				if r.ID.ValueString() == "" || r.Ident.ValueString() == "" {
					t.Errorf("incomplete role %+v", r)
				}
			}
			if !slices.Equal(names, tc.wantNames) {
				t.Errorf("names %v, want %v", names, tc.wantNames)
			}
		})
	}
}

// listTestRoleJSON is one role list item with every field the SDK requires.
func listTestRoleJSON(id, project, name, description string) string {
	return fmt.Sprintf(`{"id":%q,"ident":"lakekeeper~%s","provider-id":"lakekeeper","source-id":%q,"project-id":%q,"name":%q,"description":%q,"created-at":"2025-01-02T03:04:05Z","updated-at":"2025-02-03T04:05:06Z"}`,
		id, id, id, project, name, description)
}

func TestRolesListAllPages(t *testing.T) {
	pages := []string{
		`{"roles":[` + listTestRoleJSON("r-zeta", listTestProject, "zeta", "zeta desc") + `,` +
			listTestRoleJSON("r-beta", listTestProject, "beta", "beta desc") + `],"next-page-token":"next"}`,
		`{"roles":[],"next-page-token":"third"}`,
		`{"roles":[` + listTestRoleJSON("r-alpha", listTestProject, "alpha", "alpha desc") + `]}`,
	}
	wantTokens := []string{"", "next", "third"}
	calls := 0
	client := listTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/management/v1/role" || r.Header.Get("x-project-id") != listTestProject {
			t.Errorf("unexpected request %s %s x-project-id=%q", r.Method, r.URL, r.Header.Get("x-project-id"))
		}
		if calls >= len(pages) {
			t.Error("unexpected extra page")
			w.WriteHeader(500)
			return
		}
		if got := r.URL.Query().Get("pageToken"); got != wantTokens[calls] {
			t.Errorf("pageToken=%q, want %q", got, wantTokens[calls])
		}
		_, _ = w.Write([]byte(pages[calls]))
		calls++
	})
	result, err := readListDataSource(t, &lakekeeperRolesDataSource{client: client}, lakekeeperRolesDataSourceModel{ProjectID: types.StringValue(listTestProject)})
	if err != "" || calls != 3 || len(result.Roles) != 3 {
		t.Fatalf("calls=%d roles=%+v err=%s", calls, result.Roles, err)
	}
	for i, name := range []string{"alpha", "beta", "zeta"} {
		got := result.Roles[i]
		if got.ID.ValueString() != listTestProject+"/r-"+name ||
			got.RoleID.ValueString() != "r-"+name ||
			got.Name.ValueString() != name ||
			got.Description.ValueString() != name+" desc" ||
			got.CreatedAt.ValueString() != "2025-01-02T03:04:05Z" ||
			got.UpdatedAt.ValueString() != "2025-02-03T04:05:06Z" {
			t.Errorf("role %d = %+v, want %s", i, got, name)
		}
	}
}

func TestRolesListCases(t *testing.T) {
	for _, tc := range []struct {
		name, project string
		pages         []string
		wantCalls     int
		wantNames     []string
		wantRoleIDs   []string
		wantError     string
	}{
		{"empty project", listTestProject, []string{`{"roles":[]}`}, 1, nil, nil, ""},
		{"same name sorted by role_id", listTestProject, []string{
			`{"roles":[` + listTestRoleJSON("r-b", listTestProject, "same", "b") + `,` + listTestRoleJSON("r-a", listTestProject, "same", "a") + `]}`,
		}, 1, []string{"same", "same"}, []string{"r-a", "r-b"}, ""},
		{"role from another project", listTestProject, []string{
			`{"roles":[` + listTestRoleJSON("r1", "other", "alpha", "desc") + `]}`,
		}, 1, nil, nil, "from project other"},
		{"repeated token", listTestProject, []string{
			`{"roles":[],"next-page-token":"next"}`,
			`{"roles":[],"next-page-token":"next"}`,
		}, 2, nil, nil, "repeated"},
		{"later page fails", listTestProject, []string{
			`{"roles":[],"next-page-token":"next"}`,
			"error",
		}, 2, nil, nil, "Unable to list roles"},
		{"invalid project UUID", "not-a-uuid", nil, 0, nil, nil, "UUID"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			client := listTestClient(t, func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodGet || r.URL.Path != "/management/v1/role" || r.Header.Get("x-project-id") != tc.project {
					t.Errorf("unexpected request %s %s x-project-id=%q", r.Method, r.URL, r.Header.Get("x-project-id"))
				}
				if calls >= len(tc.pages) {
					t.Error("unexpected extra page")
					w.WriteHeader(500)
					return
				}
				page := tc.pages[calls]
				calls++
				if page == "error" {
					w.WriteHeader(403)
					_, _ = w.Write([]byte(`{"error":{"message":"denied","type":"Forbidden","code":403}}`))
					return
				}
				_, _ = w.Write([]byte(page))
			})
			result, err := readListDataSource(t, &lakekeeperRolesDataSource{client: client}, lakekeeperRolesDataSourceModel{ProjectID: types.StringValue(tc.project)})
			if calls != tc.wantCalls {
				t.Errorf("calls=%d, want %d", calls, tc.wantCalls)
			}
			if tc.wantError != "" {
				if !strings.Contains(err, tc.wantError) {
					t.Fatalf("wanted %q, got %q", tc.wantError, err)
				}
				return
			}
			gotNames, gotIDs := []string{}, []string{}
			for _, role := range result.Roles {
				gotNames = append(gotNames, role.Name.ValueString())
				gotIDs = append(gotIDs, role.RoleID.ValueString())
			}
			if err != "" || strings.Join(gotNames, ",") != strings.Join(tc.wantNames, ",") || strings.Join(gotIDs, ",") != strings.Join(tc.wantRoleIDs, ",") {
				t.Fatalf("names=%v roleIDs=%v err=%s", gotNames, gotIDs, err)
			}
		})
	}
}

func TestRolesListOptionalFieldsNull(t *testing.T) {
	body := fmt.Sprintf(`{"roles":[{"id":"r1","ident":"lakekeeper~r1","provider-id":"lakekeeper","source-id":"r1","project-id":%q,"name":"alpha","created-at":"2025-01-02T03:04:05Z"}]}`, listTestProject)
	client := listTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/management/v1/role" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL)
		}
		_, _ = w.Write([]byte(body))
	})
	result, err := readListDataSource(t, &lakekeeperRolesDataSource{client: client}, lakekeeperRolesDataSourceModel{ProjectID: types.StringValue(listTestProject)})
	if err != "" || len(result.Roles) != 1 {
		t.Fatalf("roles=%+v err=%s", result.Roles, err)
	}
	if !result.Roles[0].Description.IsNull() || !result.Roles[0].UpdatedAt.IsNull() {
		t.Fatalf("optional fields = %+v, want null", result.Roles[0])
	}
}
