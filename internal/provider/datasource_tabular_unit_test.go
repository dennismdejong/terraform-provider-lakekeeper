package provider

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/lakekeeper/terraform-provider-lakekeeper/internal/provider/api"
)

const tabularTestWarehouse = "22222222-2222-4222-8222-222222222222"

func tabularTestConfig(search string) lakekeeperTabularDataSourceModel {
	return lakekeeperTabularDataSourceModel{
		WarehouseID: types.StringValue(tabularTestWarehouse),
		Search:      types.StringValue(search),
		Tabulars:    types.ListNull(tabularEntryObjectType()),
	}
}

func TestTabularDataSourceMetadataAndSchema(t *testing.T) {
	d := NewLakekeeperTabularDataSource()

	var meta datasource.MetadataResponse
	d.Metadata(t.Context(), datasource.MetadataRequest{ProviderTypeName: "lakekeeper"}, &meta)
	if meta.TypeName != "lakekeeper_tabular" {
		t.Fatalf("TypeName = %q, want lakekeeper_tabular", meta.TypeName)
	}

	var schemaResp datasource.SchemaResponse
	d.Schema(t.Context(), datasource.SchemaRequest{}, &schemaResp)
	if schemaResp.Diagnostics.HasError() {
		t.Fatalf("unexpected schema diagnostics: %v", schemaResp.Diagnostics)
	}

	attrs := schemaResp.Schema.Attributes
	for _, name := range []string{"warehouse_id", "search", "tabulars"} {
		if _, ok := attrs[name]; !ok {
			t.Fatalf("schema is missing attribute %q", name)
		}
	}

	for _, name := range []string{"warehouse_id", "search"} {
		attr, ok := attrs[name].(schema.StringAttribute)
		if !ok {
			t.Fatalf("%s is %T, want schema.StringAttribute", name, attrs[name])
		}
		if !attr.IsRequired() {
			t.Errorf("%s is not required", name)
		}
		if attr.IsComputed() || attr.IsOptional() {
			t.Errorf("%s must not be computed or optional", name)
		}
		if len(attr.Validators) == 0 {
			t.Errorf("%s has no validator", name)
		}
	}

	tabulars, ok := attrs["tabulars"].(schema.ListNestedAttribute)
	if !ok {
		t.Fatalf("tabulars is %T, want schema.ListNestedAttribute", attrs["tabulars"])
	}
	if !tabulars.IsComputed() {
		t.Error("tabulars is not computed")
	}
	for _, name := range []string{"id", "type", "namespace", "name"} {
		attr, ok := tabulars.NestedObject.Attributes[name]
		if !ok {
			t.Fatalf("tabulars is missing nested attribute %q", name)
		}
		if !attr.IsComputed() {
			t.Errorf("tabulars.%s is not computed", name)
		}
	}
}

func tabularTestServerSearch(t *testing.T, wantSearch, body string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/management/v1/warehouse/"+tabularTestWarehouse+"/search-tabular" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL)
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		var request struct {
			Search string `json:"search"`
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil || request.Search != wantSearch {
			t.Errorf("search request = %+v (err=%v), want search %q", request, err, wantSearch)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		_, _ = w.Write([]byte(body))
	}
}

func TestTabularDataSourceReadMultipleMatches(t *testing.T) {
	client := listTestClient(t, tabularTestServerSearch(t, "orders", `{"tabulars":[`+
		`{"tabular-id":{"type":"table","id":"11111111-1111-4111-8111-111111111111"},"namespace-name":["sales","eu"],"tabular-name":"orders","distance":0.1},`+
		`{"tabular-id":{"type":"view","id":"22222222-2222-4222-8222-222222222222"},"namespace-name":["sales"],"tabular-name":"recent_orders","distance":0.2},`+
		`{"tabular-id":{"type":"generic-table","id":"33333333-3333-4333-8333-333333333333"},"namespace-name":["raw"],"tabular-name":"orders_events","distance":0.3}`+
		`]}`))

	result, errText := readListDataSource(t, &lakekeeperTabularDataSource{client: client}, tabularTestConfig("orders"))
	if errText != "" {
		t.Fatal(errText)
	}
	if result.Tabulars.IsNull() || result.Tabulars.IsUnknown() {
		t.Fatalf("tabulars = %v, want a known list", result.Tabulars)
	}
	elements := result.Tabulars.Elements()
	if len(elements) != 3 {
		t.Fatalf("tabulars has %d elements, want 3", len(elements))
	}
	want := []map[string]string{
		{"id": "11111111-1111-4111-8111-111111111111", "type": api.TabularTypeTable, "namespace": "sales.eu", "name": "orders"},
		{"id": "22222222-2222-4222-8222-222222222222", "type": api.TabularTypeView, "namespace": "sales", "name": "recent_orders"},
		{"id": "33333333-3333-4333-8333-333333333333", "type": api.TabularTypeGenericTable, "namespace": "raw", "name": "orders_events"},
	}
	for i, element := range elements {
		obj, ok := element.(types.Object)
		if !ok {
			t.Fatalf("element %d is %T, want types.Object", i, element)
		}
		attrs := obj.Attributes()
		for key, value := range want[i] {
			if got := attrs[key].(types.String).ValueString(); got != value {
				t.Errorf("tabulars.%d.%s = %q, want %q", i, key, got, value)
			}
		}
	}
}

func TestTabularDataSourceReadEmpty(t *testing.T) {
	client := listTestClient(t, tabularTestServerSearch(t, "missing", `{"tabulars":[]}`))
	result, errText := readListDataSource(t, &lakekeeperTabularDataSource{client: client}, tabularTestConfig("missing"))
	if errText != "" {
		t.Fatal(errText)
	}
	if result.Tabulars.IsNull() || result.Tabulars.IsUnknown() || len(result.Tabulars.Elements()) != 0 {
		t.Fatalf("tabulars = %v, want a known empty list", result.Tabulars)
	}
}

func TestTabularDataSourceReadServerError(t *testing.T) {
	client := listTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"error":{"code":404,"message":"warehouse not found","type":"NotFound"}}`))
	})
	_, errText := readListDataSource(t, &lakekeeperTabularDataSource{client: client}, tabularTestConfig("orders"))
	if !strings.Contains(errText, "search tabular") {
		t.Fatalf("error = %q, want a failed search tabular", errText)
	}
}

func TestTabularDataSourceReadRejectsMalformedEntries(t *testing.T) {
	for _, tc := range []struct {
		name string
		body string
		want string
	}{
		{
			name: "invalid returned UUID",
			body: `{"tabulars":[{"tabular-id":{"type":"table","id":"not-a-uuid"},"namespace-name":["sales"],"tabular-name":"orders"}]}`,
			want: "invalid tabular UUID",
		},
		{
			name: "empty returned UUID",
			body: `{"tabulars":[{"tabular-id":{"type":"table","id":""},"namespace-name":["sales"],"tabular-name":"orders"}]}`,
			want: "invalid tabular UUID",
		},
		{
			name: "empty returned namespace",
			body: `{"tabulars":[{"tabular-id":{"type":"table","id":"11111111-1111-4111-8111-111111111111"},"namespace-name":[],"tabular-name":"orders"}]}`,
			want: "invalid namespace",
		},
		{
			name: "empty returned namespace level",
			body: `{"tabulars":[{"tabular-id":{"type":"table","id":"11111111-1111-4111-8111-111111111111"},"namespace-name":["sales",""],"tabular-name":"orders"}]}`,
			want: "invalid namespace",
		},
		{
			name: "empty returned name",
			body: `{"tabulars":[{"tabular-id":{"type":"table","id":"11111111-1111-4111-8111-111111111111"},"namespace-name":["sales"],"tabular-name":""}]}`,
			want: "empty name",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client := listTestClient(t, tabularTestServerSearch(t, "orders", tc.body))
			_, errText := readListDataSource(t, &lakekeeperTabularDataSource{client: client}, tabularTestConfig("orders"))
			if !strings.Contains(errText, tc.want) {
				t.Fatalf("error = %q, want it to contain %q", errText, tc.want)
			}
		})
	}
}

func TestTabularDataSourceReadInvalidWarehouseID(t *testing.T) {
	calls := 0
	client := listTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.WriteHeader(http.StatusInternalServerError)
	})
	config := tabularTestConfig("orders")
	config.WarehouseID = types.StringValue("not-a-uuid")
	_, errText := readListDataSource(t, &lakekeeperTabularDataSource{client: client}, config)
	if !strings.Contains(errText, "UUID") {
		t.Fatalf("error = %q, want an invalid UUID error", errText)
	}
	if calls != 0 {
		t.Fatalf("invalid warehouse_id sent %d HTTP requests, want 0", calls)
	}
}
