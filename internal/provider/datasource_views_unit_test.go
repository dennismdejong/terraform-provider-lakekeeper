package provider

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/lakekeeper/terraform-provider-lakekeeper/internal/provider/api"
)

const (
	viewsTestWarehouse     = "22222222-2222-4222-8222-222222222222"
	viewsTestNamespace     = "reference.instruments"
	viewsTestNamespaceJSON = `["reference","instruments"]`
	viewsTestIDOne         = "10000000-0000-4000-8000-000000000001"
	viewsTestIDTwo         = "10000000-0000-4000-8000-000000000002"
	viewsTestIDThree       = "10000000-0000-4000-8000-000000000003"
)

func viewsTestConfig(warehouse, namespace string, name types.String) lakekeeperViewsDataSourceModel {
	return lakekeeperViewsDataSourceModel{
		WarehouseID: types.StringValue(warehouse),
		Namespace:   types.StringValue(namespace),
		Name:        name,
		ViewID:      types.StringNull(),
		Views:       types.ListNull(tabularEntryObjectType()),
	}
}

// readViewsDataSource runs Read and returns both the resulting state and the
// raw diagnostics, so error tests can check diagnostic summaries.
func readViewsDataSource(t *testing.T, d datasource.DataSource, config lakekeeperViewsDataSourceModel) (lakekeeperViewsDataSourceModel, diag.Diagnostics) {
	t.Helper()
	var schemaResp datasource.SchemaResponse
	d.Schema(t.Context(), datasource.SchemaRequest{}, &schemaResp)
	state := tfsdk.State{Schema: schemaResp.Schema}
	if diags := state.Set(t.Context(), config); diags.HasError() {
		t.Fatal(diags)
	}
	resp := datasource.ReadResponse{State: state}
	d.Read(t.Context(), datasource.ReadRequest{Config: tfsdk.Config{Schema: schemaResp.Schema, Raw: state.Raw}}, &resp)
	var result lakekeeperViewsDataSourceModel
	if !resp.Diagnostics.HasError() {
		if diags := resp.State.Get(t.Context(), &result); diags.HasError() {
			t.Fatal(diags)
		}
	}
	return result, resp.Diagnostics
}

func viewsTestDiagnosticsText(diags diag.Diagnostics) string {
	parts := make([]string, 0, len(diags))
	for _, d := range diags {
		parts = append(parts, d.Summary()+": "+d.Detail())
	}
	return strings.Join(parts, "\n")
}

func viewsTestEntries(t *testing.T, result lakekeeperViewsDataSourceModel) []tabularEntryModel {
	t.Helper()
	if result.Views.IsNull() || result.Views.IsUnknown() {
		t.Fatalf("views = %v, want a known list", result.Views)
	}
	var entries []tabularEntryModel
	if diags := result.Views.ElementsAs(t.Context(), &entries, false); diags.HasError() {
		t.Fatal(diags)
	}
	return entries
}

func TestViewsDataSourceSchema(t *testing.T) {
	d := NewLakekeeperViewsDataSource()
	if _, ok := d.(datasource.DataSourceWithConfigure); !ok {
		t.Fatal("views data source does not implement datasource.DataSourceWithConfigure")
	}

	var meta datasource.MetadataResponse
	d.Metadata(t.Context(), datasource.MetadataRequest{ProviderTypeName: "lakekeeper"}, &meta)
	if meta.TypeName != "lakekeeper_views" {
		t.Fatalf("TypeName = %q, want lakekeeper_views", meta.TypeName)
	}

	var schemaResp datasource.SchemaResponse
	d.Schema(t.Context(), datasource.SchemaRequest{}, &schemaResp)
	if schemaResp.Diagnostics.HasError() {
		t.Fatalf("unexpected schema diagnostics: %v", schemaResp.Diagnostics)
	}
	s := schemaResp.Schema
	for _, want := range []string{"operation/listViews", "lakekeeper_view_protection", "lakekeeper_tabular", "no `lakekeeper_view` resource"} {
		if !strings.Contains(s.MarkdownDescription, want) {
			t.Errorf("description lacks %q:\n%s", want, s.MarkdownDescription)
		}
	}

	for _, name := range []string{"warehouse_id", "namespace"} {
		attr, ok := s.Attributes[name].(schema.StringAttribute)
		if !ok {
			t.Fatalf("%s is %T, want schema.StringAttribute", name, s.Attributes[name])
		}
		if !attr.IsRequired() || attr.IsOptional() || attr.IsComputed() {
			t.Errorf("%s must be required only", name)
		}
		if len(attr.Validators) == 0 {
			t.Errorf("%s has no validator", name)
		}
		if attr.MarkdownDescription == "" {
			t.Errorf("%s has no description", name)
		}
	}

	nameAttr, ok := s.Attributes["name"].(schema.StringAttribute)
	if !ok {
		t.Fatalf("name is %T, want schema.StringAttribute", s.Attributes["name"])
	}
	if !nameAttr.IsOptional() || nameAttr.IsRequired() || nameAttr.IsComputed() {
		t.Error("name must be optional only")
	}
	if len(nameAttr.Validators) == 0 {
		t.Error("name has no validator")
	}

	viewIDAttr, ok := s.Attributes["view_id"].(schema.StringAttribute)
	if !ok {
		t.Fatalf("view_id is %T, want schema.StringAttribute", s.Attributes["view_id"])
	}
	if !viewIDAttr.IsComputed() || viewIDAttr.IsOptional() || viewIDAttr.IsRequired() {
		t.Error("view_id must be computed only")
	}

	views, ok := s.Attributes["views"].(schema.ListNestedAttribute)
	if !ok {
		t.Fatalf("views is %T, want schema.ListNestedAttribute", s.Attributes["views"])
	}
	if !views.IsComputed() || views.IsOptional() || views.IsRequired() {
		t.Error("views must be computed only")
	}
	for _, name := range []string{"id", "type", "namespace", "name"} {
		attr, ok := views.NestedObject.Attributes[name]
		if !ok {
			t.Fatalf("views is missing nested attribute %q", name)
		}
		if !attr.IsComputed() {
			t.Errorf("views.%s is not computed", name)
		}
	}
}

func TestViewsDataSourceListByNamespace(t *testing.T) {
	calls := 0
	client := listTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		q := r.URL.Query()
		if r.Method != http.MethodGet {
			t.Errorf("method = %s, want GET", r.Method)
		}
		wantPath := "/catalog/v1/" + viewsTestWarehouse + "/namespaces/reference%1Finstruments/views"
		if got := r.URL.EscapedPath(); got != wantPath {
			t.Errorf("path = %q, want %q", got, wantPath)
		}
		if got := q.Get("returnUuids"); got != "true" {
			t.Errorf("returnUuids = %q, want true", got)
		}
		if got := q.Get("pageToken"); got != "" {
			t.Errorf("first request sent pageToken %q", got)
		}
		_, _ = fmt.Fprintf(w,
			`{"identifiers":[{"namespace":%s,"name":"zeta"},{"namespace":%s,"name":"alpha"},{"namespace":%s,"name":"beta"}],"table-uuids":[%q,%q,%q]}`,
			viewsTestNamespaceJSON, viewsTestNamespaceJSON, viewsTestNamespaceJSON,
			viewsTestIDOne, viewsTestIDTwo, viewsTestIDThree)
	})

	result, errText := readListDataSource(t, &lakekeeperViewsDataSource{client: client},
		viewsTestConfig(viewsTestWarehouse, viewsTestNamespace, types.StringNull()))
	if errText != "" {
		t.Fatal(errText)
	}
	if calls != 1 {
		t.Fatalf("requests = %d, want 1", calls)
	}
	if !result.ViewID.IsNull() {
		t.Errorf("view_id = %v, want null when name is unset", result.ViewID)
	}
	if result.WarehouseID.ValueString() != viewsTestWarehouse || result.Namespace.ValueString() != viewsTestNamespace {
		t.Errorf("inputs changed: warehouse_id=%q namespace=%q", result.WarehouseID, result.Namespace)
	}
	if !result.Name.IsNull() {
		t.Errorf("name = %v, want null", result.Name)
	}

	entries := viewsTestEntries(t, result)
	want := []struct {
		id, typ, namespace, name string
	}{
		{viewsTestIDTwo, api.TabularTypeView, viewsTestNamespace, "alpha"},
		{viewsTestIDThree, api.TabularTypeView, viewsTestNamespace, "beta"},
		{viewsTestIDOne, api.TabularTypeView, viewsTestNamespace, "zeta"},
	}
	if len(entries) != len(want) {
		t.Fatalf("views has %d entries, want %d: %+v", len(entries), len(want), entries)
	}
	for i, entry := range entries {
		if entry.ID.ValueString() != want[i].id ||
			entry.Type.ValueString() != want[i].typ ||
			entry.Namespace.ValueString() != want[i].namespace ||
			entry.Name.ValueString() != want[i].name {
			t.Errorf("views.%d = %+v, want %+v", i, entry, want[i])
		}
	}
}

func TestViewsDataSourceListEmpty(t *testing.T) {
	client := listTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"identifiers":[],"table-uuids":[]}`))
	})
	result, errText := readListDataSource(t, &lakekeeperViewsDataSource{client: client},
		viewsTestConfig(viewsTestWarehouse, viewsTestNamespace, types.StringNull()))
	if errText != "" {
		t.Fatal(errText)
	}
	if result.Views.IsNull() || result.Views.IsUnknown() {
		t.Fatalf("views = %v, want a known empty list", result.Views)
	}
	if len(result.Views.Elements()) != 0 {
		t.Fatalf("views has %d entries, want 0", len(result.Views.Elements()))
	}
	if !result.ViewID.IsNull() {
		t.Errorf("view_id = %v, want null", result.ViewID)
	}
}

func TestViewsDataSourcePagination(t *testing.T) {
	pages := []string{
		fmt.Sprintf(
			`{"identifiers":[{"namespace":%s,"name":"zeta"}],"table-uuids":[%q],"next-page-token":"next"}`,
			viewsTestNamespaceJSON, viewsTestIDOne),
		fmt.Sprintf(
			`{"identifiers":[{"namespace":%s,"name":"beta"},{"namespace":%s,"name":"alpha"}],"table-uuids":[%q,%q],"next-page-token":null}`,
			viewsTestNamespaceJSON, viewsTestNamespaceJSON, viewsTestIDTwo, viewsTestIDThree),
	}
	calls := 0
	client := listTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		wantPath := "/catalog/v1/" + viewsTestWarehouse + "/namespaces/reference%1Finstruments/views"
		if r.URL.EscapedPath() != wantPath {
			t.Errorf("path = %q, want %q", r.URL.EscapedPath(), wantPath)
		}
		if q.Get("returnUuids") != "true" {
			t.Errorf("returnUuids = %q, want true", q.Get("returnUuids"))
		}
		if (calls > 0) != (q.Get("pageToken") == "next") {
			t.Errorf("call %d sent pageToken %q", calls, q.Get("pageToken"))
		}
		if calls >= len(pages) {
			t.Error("unexpected extra page")
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		_, _ = w.Write([]byte(pages[calls]))
		calls++
	})

	result, errText := readListDataSource(t, &lakekeeperViewsDataSource{client: client},
		viewsTestConfig(viewsTestWarehouse, viewsTestNamespace, types.StringNull()))
	if errText != "" {
		t.Fatal(errText)
	}
	if calls != len(pages) {
		t.Fatalf("requests = %d, want %d", calls, len(pages))
	}
	entries := viewsTestEntries(t, result)
	if len(entries) != 3 {
		t.Fatalf("views has %d entries, want 3", len(entries))
	}
	if got := []string{
		entries[0].Name.ValueString(),
		entries[1].Name.ValueString(),
		entries[2].Name.ValueString(),
	}; strings.Join(got, ",") != "alpha,beta,zeta" {
		t.Errorf("names = %v, want sorted across pages", got)
	}
	if !result.ViewID.IsNull() {
		t.Errorf("view_id = %v, want null", result.ViewID)
	}
}

func TestViewsDataSourceLookupByName(t *testing.T) {
	client := listTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = fmt.Fprintf(w,
			`{"identifiers":[{"namespace":%s,"name":"zeta"},{"namespace":%s,"name":"alpha"},{"namespace":%s,"name":"beta"}],"table-uuids":[%q,%q,%q]}`,
			viewsTestNamespaceJSON, viewsTestNamespaceJSON, viewsTestNamespaceJSON,
			viewsTestIDOne, viewsTestIDTwo, viewsTestIDThree)
	})

	result, errText := readListDataSource(t, &lakekeeperViewsDataSource{client: client},
		viewsTestConfig(viewsTestWarehouse, viewsTestNamespace, types.StringValue("beta")))
	if errText != "" {
		t.Fatal(errText)
	}
	if result.ViewID.ValueString() != viewsTestIDThree {
		t.Fatalf("view_id = %v, want %s", result.ViewID, viewsTestIDThree)
	}
	if result.Name.ValueString() != "beta" {
		t.Errorf("name = %v, want beta", result.Name)
	}
	entries := viewsTestEntries(t, result)
	if len(entries) != 3 {
		t.Fatalf("views has %d entries, want the whole namespace (3) even when name is set", len(entries))
	}
	if entries[0].Name.ValueString() != "alpha" || entries[2].Name.ValueString() != "zeta" {
		t.Errorf("views = %+v, want sorted full namespace", entries)
	}
}

func TestViewsDataSourceLookupErrors(t *testing.T) {
	for _, tc := range []struct {
		name         string
		pages        string
		lookup       string
		wantSummary  string
		wantContents []string
	}{
		{
			name:         "not found",
			pages:        fmt.Sprintf(`{"identifiers":[{"namespace":%s,"name":"alpha"}],"table-uuids":[%q]}`, viewsTestNamespaceJSON, viewsTestIDOne),
			lookup:       "missing",
			wantSummary:  "View not found",
			wantContents: []string{`"missing"`, viewsTestNamespace},
		},
		{
			name: "ambiguous",
			pages: fmt.Sprintf(
				`{"identifiers":[{"namespace":%s,"name":"alpha"},{"namespace":%s,"name":"alpha"}],"table-uuids":[%q,%q]}`,
				viewsTestNamespaceJSON, viewsTestNamespaceJSON, viewsTestIDOne, viewsTestIDTwo),
			lookup:       "alpha",
			wantSummary:  "View name is ambiguous",
			wantContents: []string{`"alpha"`, viewsTestIDOne, viewsTestIDTwo, viewsTestNamespace},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client := listTestClient(t, func(w http.ResponseWriter, r *http.Request) {
				_, _ = w.Write([]byte(tc.pages))
			})
			_, diags := readViewsDataSource(t, &lakekeeperViewsDataSource{client: client},
				viewsTestConfig(viewsTestWarehouse, viewsTestNamespace, types.StringValue(tc.lookup)))
			if !diags.HasError() {
				t.Fatal("want an error diagnostic")
			}
			text := viewsTestDiagnosticsText(diags)
			if !strings.Contains(text, tc.wantSummary) {
				t.Errorf("diagnostics = %q, want summary %q", text, tc.wantSummary)
			}
			for _, want := range tc.wantContents {
				if !strings.Contains(text, want) {
					t.Errorf("diagnostics = %q, want %q", text, want)
				}
			}
		})
	}
}

func TestViewsDataSourceReadErrors(t *testing.T) {
	for _, tc := range []struct {
		name        string
		warehouse   string
		namespace   string
		status      int
		body        string
		wantSummary string
		wantContent []string
		wantCalls   int
	}{
		{
			name:        "invalid warehouse UUID",
			warehouse:   "not-a-uuid",
			namespace:   viewsTestNamespace,
			wantSummary: "Invalid warehouse_id",
			wantContent: []string{"warehouse_id must be a UUID"},
			wantCalls:   0,
		},
		{
			name:        "invalid namespace",
			warehouse:   viewsTestWarehouse,
			namespace:   "reference..instruments",
			wantSummary: "Invalid namespace",
			wantContent: []string{"empty level"},
			wantCalls:   0,
		},
		{
			name:        "empty namespace",
			warehouse:   viewsTestWarehouse,
			namespace:   "",
			wantSummary: "Invalid namespace",
			wantContent: []string{"namespace must not be empty"},
			wantCalls:   0,
		},
		{
			name:        "mismatched returned namespace",
			warehouse:   viewsTestWarehouse,
			namespace:   viewsTestNamespace,
			body:        fmt.Sprintf(`{"identifiers":[{"namespace":["other"],"name":"alpha"}],"table-uuids":[%q]}`, viewsTestIDOne),
			wantSummary: "Unexpected namespace",
			wantContent: []string{`"alpha"`, `"other"`, viewsTestNamespace},
			wantCalls:   1,
		},
		{
			name:        "invalid returned UUID",
			warehouse:   viewsTestWarehouse,
			namespace:   viewsTestNamespace,
			body:        fmt.Sprintf(`{"identifiers":[{"namespace":%s,"name":"alpha"}],"table-uuids":["not-a-uuid"]}`, viewsTestNamespaceJSON),
			wantSummary: "Invalid view UUID",
			wantContent: []string{"not-a-uuid", `"alpha"`},
			wantCalls:   1,
		},
		{
			name:        "API error",
			warehouse:   viewsTestWarehouse,
			namespace:   viewsTestNamespace,
			status:      http.StatusForbidden,
			body:        `{"error":{"code":403,"message":"denied","type":"Forbidden"}}`,
			wantSummary: "Cannot list views",
			wantContent: []string{"list views", "denied"},
			wantCalls:   1,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			client := listTestClient(t, func(w http.ResponseWriter, r *http.Request) {
				calls++
				if tc.status != 0 {
					w.WriteHeader(tc.status)
				}
				_, _ = w.Write([]byte(tc.body))
			})
			_, diags := readViewsDataSource(t, &lakekeeperViewsDataSource{client: client},
				viewsTestConfig(tc.warehouse, tc.namespace, types.StringNull()))
			if !diags.HasError() {
				t.Fatal("want an error diagnostic")
			}
			text := viewsTestDiagnosticsText(diags)
			if !strings.Contains(text, tc.wantSummary) {
				t.Errorf("diagnostics = %q, want summary %q", text, tc.wantSummary)
			}
			for _, want := range tc.wantContent {
				if !strings.Contains(text, want) {
					t.Errorf("diagnostics = %q, want %q", text, want)
				}
			}
			if calls != tc.wantCalls {
				t.Errorf("HTTP requests = %d, want %d", calls, tc.wantCalls)
			}
		})
	}
}
