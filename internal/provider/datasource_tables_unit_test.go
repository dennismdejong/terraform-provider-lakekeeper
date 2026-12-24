package provider

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	datasourceschema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const (
	tablesTestTableA = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
	tablesTestTableB = "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
	tablesTestTableC = "cccccccc-cccc-4ccc-8ccc-cccccccccccc"
)

type tablesTestIdentifier struct {
	Namespace []string `json:"namespace"`
	Name      string   `json:"name"`
}

type tablesTestPage struct {
	Identifiers   []tablesTestIdentifier `json:"identifiers"`
	TableUUIDs    []string               `json:"table-uuids"`
	NextPageToken *string                `json:"next-page-token,omitempty"`
}

func readTablesDataSource(t *testing.T, d datasource.DataSource, config lakekeeperTablesDataSourceModel) (lakekeeperTablesDataSourceModel, diag.Diagnostics) {
	t.Helper()
	config.TableID = types.StringNull()
	config.Tables = types.ListNull(tabularEntryObjectType())
	var schemaResp datasource.SchemaResponse
	d.Schema(t.Context(), datasource.SchemaRequest{}, &schemaResp)
	state := tfsdk.State{Schema: schemaResp.Schema}
	if diags := state.Set(t.Context(), config); diags.HasError() {
		t.Fatal(diags)
	}
	resp := datasource.ReadResponse{State: state}
	d.Read(t.Context(), datasource.ReadRequest{Config: tfsdk.Config{Schema: schemaResp.Schema, Raw: state.Raw}}, &resp)
	var result lakekeeperTablesDataSourceModel
	if resp.Diagnostics.HasError() {
		return result, resp.Diagnostics
	}
	if diags := resp.State.Get(t.Context(), &result); diags.HasError() {
		t.Fatal(diags)
	}
	return result, resp.Diagnostics
}

func tablesFirstError(t *testing.T, diags diag.Diagnostics) (string, string) {
	t.Helper()
	if !diags.HasError() {
		t.Fatal("expected an error diagnostic")
	}
	err := diags.Errors()[0]
	return err.Summary(), err.Detail()
}

func TestTablesDataSourceMetadata(t *testing.T) {
	d := NewLakekeeperTablesDataSource()

	var metadata datasource.MetadataResponse
	d.Metadata(t.Context(), datasource.MetadataRequest{ProviderTypeName: "lakekeeper"}, &metadata)
	if metadata.TypeName != "lakekeeper_tables" {
		t.Fatalf("type name = %q, want lakekeeper_tables", metadata.TypeName)
	}

	var schemaResp datasource.SchemaResponse
	d.Schema(t.Context(), datasource.SchemaRequest{}, &schemaResp)
	attrs := schemaResp.Schema.Attributes
	for _, name := range []string{"warehouse_id", "namespace", "name", "table_id", "tables"} {
		attr, ok := attrs[name]
		if !ok {
			t.Errorf("missing attribute %q", name)
			continue
		}
		if attr.GetMarkdownDescription() == "" {
			t.Errorf("attribute %q has no description", name)
		}
	}
	if !attrs["warehouse_id"].IsRequired() || !attrs["namespace"].IsRequired() {
		t.Error("warehouse_id and namespace must be required")
	}
	if !attrs["name"].IsOptional() {
		t.Error("name must be optional")
	}
	if !attrs["table_id"].IsComputed() || !attrs["tables"].IsComputed() {
		t.Error("table_id and tables must be computed")
	}
	tablesAttr, ok := attrs["tables"].(datasourceschema.ListNestedAttribute)
	if !ok {
		t.Fatalf("tables attribute is %T, want ListNestedAttribute", attrs["tables"])
	}
	for _, name := range []string{"id", "type", "namespace", "name"} {
		if _, ok := tablesAttr.NestedObject.Attributes[name]; !ok {
			t.Errorf("tables entry missing attribute %q", name)
		}
	}
}

func TestTablesDataSourceList(t *testing.T) {
	calls := 0
	client := listTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		q := r.URL.Query()
		if r.Method != http.MethodGet {
			t.Errorf("method = %q, want GET", r.Method)
		}
		if want := "/catalog/v1/" + listTestWarehouse + "/namespaces/sales%1Fbronze/tables"; r.URL.EscapedPath() != want {
			t.Errorf("path = %q, want %q", r.URL.EscapedPath(), want)
		}
		if q.Get("returnUuids") != "true" {
			t.Errorf("returnUuids = %q, want true", q.Get("returnUuids"))
		}
		if _, ok := q["pageToken"]; ok {
			t.Errorf("first request sent pageToken %q", q.Get("pageToken"))
		}
		_ = json.NewEncoder(w).Encode(tablesTestPage{
			Identifiers: []tablesTestIdentifier{
				{Namespace: []string{"sales", "bronze"}, Name: "returns"},
				{Namespace: []string{"sales", "bronze"}, Name: "customers"},
				{Namespace: []string{"sales", "bronze"}, Name: "orders"},
			},
			TableUUIDs: []string{tablesTestTableC, tablesTestTableB, tablesTestTableA},
		})
	})

	result, diags := readTablesDataSource(t, &lakekeeperTablesDataSource{client: client}, lakekeeperTablesDataSourceModel{
		WarehouseID: types.StringValue(listTestWarehouse),
		Namespace:   types.StringValue("sales.bronze"),
		Name:        types.StringNull(),
	})
	if diags.HasError() {
		t.Fatalf("unexpected diagnostics: %v", diags)
	}
	if calls != 1 {
		t.Errorf("requests = %d, want 1", calls)
	}
	if !result.Name.IsNull() {
		t.Errorf("name = %v, want null", result.Name)
	}
	if !result.TableID.IsNull() {
		t.Errorf("table_id = %v, want null when name is unset", result.TableID)
	}

	want := []struct {
		name string
		id   string
	}{
		{"customers", tablesTestTableB},
		{"orders", tablesTestTableA},
		{"returns", tablesTestTableC},
	}
	elements := result.Tables.Elements()
	if len(elements) != len(want) {
		t.Fatalf("tables has %d elements, want %d", len(elements), len(want))
	}
	for i, w := range want {
		obj, ok := elements[i].(types.Object)
		if !ok {
			t.Fatalf("table %d is %T, want types.Object", i, elements[i])
		}
		attrs := obj.Attributes()
		if attrs["name"] != types.StringValue(w.name) {
			t.Errorf("table %d name = %v, want %q", i, attrs["name"], w.name)
		}
		if attrs["id"] != types.StringValue(w.id) {
			t.Errorf("table %d id = %v, want %q", i, attrs["id"], w.id)
		}
		if attrs["type"] != types.StringValue("table") {
			t.Errorf("table %d type = %v, want table", i, attrs["type"])
		}
		if attrs["namespace"] != types.StringValue("sales.bronze") {
			t.Errorf("table %d namespace = %v, want sales.bronze", i, attrs["namespace"])
		}
	}
}

func TestTablesDataSourceEmptyList(t *testing.T) {
	client := listTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.EscapedPath() != "/catalog/v1/"+listTestWarehouse+"/namespaces/empty/tables" {
			t.Errorf("unexpected path %q", r.URL.EscapedPath())
		}
		_ = json.NewEncoder(w).Encode(tablesTestPage{
			Identifiers: []tablesTestIdentifier{},
			TableUUIDs:  []string{},
		})
	})

	result, diags := readTablesDataSource(t, &lakekeeperTablesDataSource{client: client}, lakekeeperTablesDataSourceModel{
		WarehouseID: types.StringValue(listTestWarehouse),
		Namespace:   types.StringValue("empty"),
		Name:        types.StringNull(),
	})
	if diags.HasError() {
		t.Fatalf("unexpected diagnostics: %v", diags)
	}
	if result.Tables.IsNull() || result.Tables.IsUnknown() {
		t.Fatalf("tables = %v, want a non-null empty list", result.Tables)
	}
	if len(result.Tables.Elements()) != 0 {
		t.Fatalf("tables has %d elements, want 0", len(result.Tables.Elements()))
	}
}

func TestTablesDataSourcePagination(t *testing.T) {
	next := "next"
	pages := []tablesTestPage{
		{
			Identifiers:   []tablesTestIdentifier{{Namespace: []string{"sales"}, Name: "zeta"}},
			TableUUIDs:    []string{tablesTestTableC},
			NextPageToken: &next,
		},
		{
			Identifiers: []tablesTestIdentifier{
				{Namespace: []string{"sales"}, Name: "beta"},
				{Namespace: []string{"sales"}, Name: "alpha"},
			},
			TableUUIDs: []string{tablesTestTableB, tablesTestTableA},
		},
	}
	calls := 0
	client := listTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if r.URL.EscapedPath() != "/catalog/v1/"+listTestWarehouse+"/namespaces/sales/tables" {
			t.Errorf("unexpected path %q", r.URL.EscapedPath())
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
		page := pages[calls]
		calls++
		_ = json.NewEncoder(w).Encode(page)
	})

	result, diags := readTablesDataSource(t, &lakekeeperTablesDataSource{client: client}, lakekeeperTablesDataSourceModel{
		WarehouseID: types.StringValue(listTestWarehouse),
		Namespace:   types.StringValue("sales"),
		Name:        types.StringNull(),
	})
	if diags.HasError() {
		t.Fatalf("unexpected diagnostics: %v", diags)
	}
	if calls != len(pages) {
		t.Fatalf("requests = %d, want %d", calls, len(pages))
	}
	elements := result.Tables.Elements()
	if len(elements) != 3 {
		t.Fatalf("tables has %d elements, want 3", len(elements))
	}
	for i, want := range []string{"alpha", "beta", "zeta"} {
		obj, ok := elements[i].(types.Object)
		if !ok {
			t.Fatalf("table %d is %T, want types.Object", i, elements[i])
		}
		if got := obj.Attributes()["name"]; got != types.StringValue(want) {
			t.Errorf("table %d name = %v, want %q", i, got, want)
		}
	}
}

func TestTablesDataSourceLookupByName(t *testing.T) {
	client := listTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(tablesTestPage{
			Identifiers: []tablesTestIdentifier{
				{Namespace: []string{"sales", "bronze"}, Name: "returns"},
				{Namespace: []string{"sales", "bronze"}, Name: "orders"},
			},
			TableUUIDs: []string{tablesTestTableB, tablesTestTableA},
		})
	})

	result, diags := readTablesDataSource(t, &lakekeeperTablesDataSource{client: client}, lakekeeperTablesDataSourceModel{
		WarehouseID: types.StringValue(listTestWarehouse),
		Namespace:   types.StringValue("sales.bronze"),
		Name:        types.StringValue("returns"),
	})
	if diags.HasError() {
		t.Fatalf("unexpected diagnostics: %v", diags)
	}
	if !result.Name.Equal(types.StringValue("returns")) {
		t.Errorf("name = %v, want returns", result.Name)
	}
	if !result.TableID.Equal(types.StringValue(tablesTestTableB)) {
		t.Errorf("table_id = %v, want %s", result.TableID, tablesTestTableB)
	}
	elements := result.Tables.Elements()
	if len(elements) != 2 {
		t.Fatalf("tables has %d elements, want 2", len(elements))
	}
	selected, ok := elements[1].(types.Object)
	if !ok {
		t.Fatalf("table 1 is %T, want types.Object", elements[1])
	}
	if !result.TableID.Equal(selected.Attributes()["id"]) {
		t.Errorf("table_id = %v, want the list entry's id %v", result.TableID, selected.Attributes()["id"])
	}
}

func TestTablesDataSourceErrors(t *testing.T) {
	for _, tc := range []struct {
		name          string
		warehouse     string
		namespace     string
		tableName     string
		page          *tablesTestPage
		apiStatus     int
		expectRequest bool
		wantSummary   string
		wantDetail    []string
	}{
		{
			name:          "invalid warehouse UUID",
			warehouse:     "not-a-uuid",
			namespace:     "sales",
			expectRequest: false,
			wantSummary:   "Invalid warehouse_id",
			wantDetail:    []string{"warehouse_id must be a UUID"},
		},
		{
			name:          "empty namespace",
			warehouse:     listTestWarehouse,
			namespace:     "",
			expectRequest: false,
			wantSummary:   "Invalid namespace",
			wantDetail:    []string{"must not be empty"},
		},
		{
			name:          "namespace with empty level",
			warehouse:     listTestWarehouse,
			namespace:     "sales..bronze",
			expectRequest: false,
			wantSummary:   "Invalid namespace",
			wantDetail:    []string{"has an empty level"},
		},
		{
			name:          "namespace with slash",
			warehouse:     listTestWarehouse,
			namespace:     "sales/bronze",
			expectRequest: false,
			wantSummary:   "Invalid namespace",
			wantDetail:    []string{"must not contain"},
		},
		{
			name:      "returned namespace mismatch",
			warehouse: listTestWarehouse,
			namespace: "sales.bronze",
			page: &tablesTestPage{
				Identifiers: []tablesTestIdentifier{{Namespace: []string{"sales", "silver"}, Name: "orders"}},
				TableUUIDs:  []string{tablesTestTableA},
			},
			expectRequest: true,
			wantSummary:   "Unexpected table namespace",
			wantDetail:    []string{"sales.silver", "sales.bronze"},
		},
		{
			name:      "invalid returned UUID",
			warehouse: listTestWarehouse,
			namespace: "sales.bronze",
			page: &tablesTestPage{
				Identifiers: []tablesTestIdentifier{{Namespace: []string{"sales", "bronze"}, Name: "orders"}},
				TableUUIDs:  []string{"not-a-uuid"},
			},
			expectRequest: true,
			wantSummary:   "Invalid table UUID",
			wantDetail:    []string{"not-a-uuid", "orders"},
		},
		{
			name:          "API error",
			warehouse:     listTestWarehouse,
			namespace:     "sales.bronze",
			apiStatus:     http.StatusForbidden,
			expectRequest: true,
			wantSummary:   "Cannot list tables",
		},
		{
			name:      "UUID count mismatch",
			warehouse: listTestWarehouse,
			namespace: "sales.bronze",
			page: &tablesTestPage{
				Identifiers: []tablesTestIdentifier{{Namespace: []string{"sales", "bronze"}, Name: "orders"}},
				TableUUIDs:  []string{},
			},
			expectRequest: true,
			wantSummary:   "Cannot list tables",
			wantDetail:    []string{"0 table UUIDs", "1 identifiers"},
		},
		{
			name:      "table not found",
			warehouse: listTestWarehouse,
			namespace: "sales.bronze",
			tableName: "missing",
			page: &tablesTestPage{
				Identifiers: []tablesTestIdentifier{
					{Namespace: []string{"sales", "bronze"}, Name: "orders"},
					{Namespace: []string{"sales", "bronze"}, Name: "returns"},
				},
				TableUUIDs: []string{tablesTestTableA, tablesTestTableB},
			},
			expectRequest: true,
			wantSummary:   "Table not found",
			wantDetail:    []string{`"missing"`, "sales.bronze"},
		},
		{
			name:      "ambiguous table name",
			warehouse: listTestWarehouse,
			namespace: "sales.bronze",
			tableName: "orders",
			page: &tablesTestPage{
				Identifiers: []tablesTestIdentifier{
					{Namespace: []string{"sales", "bronze"}, Name: "orders"},
					{Namespace: []string{"sales", "bronze"}, Name: "orders"},
				},
				TableUUIDs: []string{tablesTestTableA, tablesTestTableB},
			},
			expectRequest: true,
			wantSummary:   "Table name is ambiguous",
			wantDetail:    []string{`"orders"`, tablesTestTableA, tablesTestTableB},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			client := listTestClient(t, func(w http.ResponseWriter, r *http.Request) {
				calls++
				if !tc.expectRequest {
					t.Errorf("unexpected request %s %s", r.Method, r.URL)
					w.WriteHeader(http.StatusInternalServerError)
					return
				}
				if tc.apiStatus != 0 {
					w.WriteHeader(tc.apiStatus)
					_, _ = w.Write([]byte(`{"error":{"message":"denied","type":"Forbidden","code":403}}`))
					return
				}
				if tc.page == nil {
					t.Error("test case has no page response")
					w.WriteHeader(http.StatusInternalServerError)
					return
				}
				_ = json.NewEncoder(w).Encode(*tc.page)
			})

			config := lakekeeperTablesDataSourceModel{
				WarehouseID: types.StringValue(tc.warehouse),
				Namespace:   types.StringValue(tc.namespace),
				Name:        types.StringNull(),
			}
			if tc.tableName != "" {
				config.Name = types.StringValue(tc.tableName)
			}
			_, diags := readTablesDataSource(t, &lakekeeperTablesDataSource{client: client}, config)
			summary, detail := tablesFirstError(t, diags)
			if summary != tc.wantSummary {
				t.Errorf("summary = %q, want %q", summary, tc.wantSummary)
			}
			for _, want := range tc.wantDetail {
				if !strings.Contains(detail, want) {
					t.Errorf("detail %q does not contain %q", detail, want)
				}
			}
			if tc.expectRequest {
				if calls != 1 {
					t.Errorf("requests = %d, want 1", calls)
				}
				if tc.apiStatus != 0 && detail == "" {
					t.Error("API error diagnostic has an empty detail")
				}
			} else if calls != 0 {
				t.Errorf("requests = %d, want 0 before validation fails", calls)
			}
		})
	}
}
