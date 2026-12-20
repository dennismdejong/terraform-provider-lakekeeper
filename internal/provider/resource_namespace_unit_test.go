package provider

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/lakekeeper/terraform-provider-lakekeeper/internal/provider/api"
)

func stringMapValue(props map[string]string) types.Map {
	elems := make(map[string]attr.Value, len(props))
	for key, value := range props {
		elems[key] = types.StringValue(value)
	}
	return types.MapValueMust(types.StringType, elems)
}

// A namespace load answers 404 both for a deleted namespace and for one the
// caller may not see. Read removes the namespace from state only when the
// existence check also answers 404.
func TestNamespaceReadNotFound(t *testing.T) {
	const project = "11111111-1111-4111-8111-111111111111"
	const warehouse = "22222222-2222-4222-8222-222222222222"
	const namespace = "33333333-3333-4333-8333-333333333333"
	for _, tc := range []struct {
		name          string
		warehouseGone bool
		checkStatus   int
		wantRemoved   bool
		wantError     string
	}{
		{"deleted", false, http.StatusNotFound, true, ""},
		{"warehouse not listed", true, 0, false, "Cannot confirm that the namespace was deleted"},
		{"hidden", false, http.StatusOK, false, "exists but cannot be read"},
		{"check fails", false, http.StatusServiceUnavailable, false, "Cannot confirm that the namespace was deleted"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checks := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				switch r.Method + " " + r.URL.Path {
				case "GET /catalog/v1/config":
					_, _ = w.Write([]byte(`{"defaults":{},"overrides":{"prefix":"` + warehouse + `"}}`))
				case "GET /catalog/v1/" + warehouse + "/namespaces/sales":
					w.WriteHeader(http.StatusNotFound)
					_, _ = w.Write([]byte(`{"error":{"code":404,"type":"NoSuchNamespaceException","message":"Namespace not found or access denied"}}`))
				case "GET /management/v1/warehouse":
					if tc.warehouseGone {
						_, _ = w.Write([]byte(`{"warehouses":[]}`))
						return
					}
					_, _ = w.Write([]byte(`{"warehouses":[{"id":"` + warehouse + `","warehouse-id":"` + warehouse + `","project-id":"` + project + `","name":"wh","status":"active","protected":false,` +
						`"allowed-format-versions":[1,2],"delete-profile":{"type":"hard"},"storage-profile":{"type":"gcs","bucket":"b"}}]}`))
				case "POST /management/v1/action/batch-check":
					checks++
					body, _ := io.ReadAll(r.Body)
					if !strings.Contains(string(body), `"namespace-id":"`+namespace+`"`) || !strings.Contains(string(body), `"error-on-not-found":true`) {
						t.Errorf("unexpected check request: %s", body)
					}
					w.WriteHeader(tc.checkStatus)
					if tc.checkStatus == http.StatusOK {
						_, _ = w.Write([]byte(`{"results":[{"allowed":false}]}`))
						return
					}
					_, _ = fmt.Fprintf(w, `{"error":{"code":%d,"type":"Test","message":"check"}}`, tc.checkStatus)
				default:
					t.Errorf("unexpected request: %s %s", r.Method, r.URL)
					w.WriteHeader(http.StatusInternalServerError)
				}
			}))
			defer server.Close()
			ctx := context.Background()
			client, err := api.NewStaticTokenClient(ctx, server.URL, "test")
			if err != nil {
				t.Fatal(err)
			}
			r := &lakekeeperNamespaceResource{client: client}
			var schema resource.SchemaResponse
			r.Schema(ctx, resource.SchemaRequest{}, &schema)
			state := tfsdk.State{Schema: schema.Schema}
			if diags := state.Set(ctx, lakekeeperNamespaceResourceModel{
				ID:            types.StringValue(project + "/wh/sales"),
				NamespaceID:   types.StringValue(namespace),
				ManagedAccess: types.BoolNull(),
				Properties:    types.MapNull(types.StringType),
				Comment:       types.StringNull(),
				Protected:     types.BoolNull(),
				ProjectID:     types.StringValue(project),
				WarehouseName: types.StringValue("wh"),
				Name:          types.StringValue("sales"),
			}); diags.HasError() {
				t.Fatal(diags)
			}
			resp := resource.ReadResponse{State: state}
			r.Read(ctx, resource.ReadRequest{State: state}, &resp)

			wantChecks := 1
			if tc.warehouseGone {
				wantChecks = 0
			}
			if checks != wantChecks {
				t.Errorf("existence checks = %d, want %d", checks, wantChecks)
			}
			if removed := resp.State.Raw.IsNull(); removed != tc.wantRemoved {
				t.Errorf("removed from state = %t, want %t", removed, tc.wantRemoved)
			}
			if tc.wantError == "" {
				if resp.Diagnostics.HasError() {
					t.Errorf("unexpected error: %v", resp.Diagnostics)
				}
				return
			}
			if !resp.Diagnostics.HasError() || !strings.Contains(resp.Diagnostics[0].Summary(), tc.wantError) {
				t.Errorf("diagnostics = %v, want an error %q", resp.Diagnostics, tc.wantError)
			}
		})
	}
}

func TestNamespaceReadProperties(t *testing.T) {
	const project = "11111111-1111-4111-8111-111111111111"
	const warehouse = "22222222-2222-4222-8222-222222222222"
	const namespace = "33333333-3333-4333-8333-333333333333"
	for _, tc := range []struct {
		name             string
		properties       string
		protectionStatus int
		protectionBody   string
		wantProps        map[string]string
		wantComment      string
		wantProtected    bool
		wantError        string
	}{
		{
			name:             "comment and user properties",
			properties:       `{"namespace":["sales"],"properties":{"namespace_id":"` + namespace + `","comment":"hello","location":"s3://bucket/prefix","owner":"me"}}`,
			protectionStatus: http.StatusOK,
			protectionBody:   `{"protected":true}`,
			wantProps:        map[string]string{"owner": "me"},
			wantComment:      "hello",
			wantProtected:    true,
		},
		{
			name:             "only server managed properties",
			properties:       `{"namespace":["sales"],"properties":{"namespace_id":"` + namespace + `","comment":"hello","location":"s3://bucket/prefix"}}`,
			protectionStatus: http.StatusOK,
			protectionBody:   `{"protected":true}`,
			wantProps:        map[string]string{},
			wantComment:      "hello",
			wantProtected:    true,
		},
		{
			name:             "only namespace id",
			properties:       `{"namespace":["sales"],"properties":{"namespace_id":"` + namespace + `"}}`,
			protectionStatus: http.StatusOK,
			protectionBody:   `{"protected":true}`,
			wantProps:        map[string]string{},
			wantComment:      "",
			wantProtected:    true,
		},
		{
			name:             "protection read fails",
			properties:       `{"namespace":["sales"],"properties":{"namespace_id":"` + namespace + `"}}`,
			protectionStatus: http.StatusInternalServerError,
			protectionBody:   `{"error":{"code":500,"type":"Test","message":"fail"}}`,
			wantError:        "Cannot read namespace protection",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				switch r.Method + " " + r.URL.Path {
				case "GET /catalog/v1/config":
					_, _ = w.Write([]byte(`{"defaults":{},"overrides":{"prefix":"` + warehouse + `"}}`))
				case "GET /catalog/v1/" + warehouse + "/namespaces/sales":
					_, _ = w.Write([]byte(tc.properties))
				case "GET /management/v1/warehouse":
					_, _ = w.Write([]byte(`{"warehouses":[{"id":"` + warehouse + `","warehouse-id":"` + warehouse + `","project-id":"` + project + `","name":"wh","status":"active","protected":false,` +
						`"allowed-format-versions":[1,2],"delete-profile":{"type":"hard"},"storage-profile":{"type":"gcs","bucket":"b"}}]}`))
				case "GET /management/v1/warehouse/" + warehouse + "/namespace/" + namespace + "/protection":
					w.WriteHeader(tc.protectionStatus)
					_, _ = w.Write([]byte(tc.protectionBody))
				default:
					t.Errorf("unexpected request: %s %s", r.Method, r.URL)
					w.WriteHeader(http.StatusInternalServerError)
				}
			}))
			defer server.Close()
			ctx := context.Background()
			client, err := api.NewStaticTokenClient(ctx, server.URL, "test")
			if err != nil {
				t.Fatal(err)
			}
			r := &lakekeeperNamespaceResource{client: client}
			var schema resource.SchemaResponse
			r.Schema(ctx, resource.SchemaRequest{}, &schema)
			state := tfsdk.State{Schema: schema.Schema}
			if diags := state.Set(ctx, lakekeeperNamespaceResourceModel{
				ProjectID:     types.StringValue(project),
				WarehouseName: types.StringValue("wh"),
				Name:          types.StringValue("sales"),
				ManagedAccess: types.BoolNull(),
				Properties:    types.MapNull(types.StringType),
				Comment:       types.StringNull(),
			}); diags.HasError() {
				t.Fatal(diags)
			}
			resp := resource.ReadResponse{State: state}
			r.Read(ctx, resource.ReadRequest{State: state}, &resp)
			if tc.wantError != "" {
				if !resp.Diagnostics.HasError() || resp.Diagnostics[0].Summary() != tc.wantError {
					t.Errorf("diagnostics = %v, want an error %q", resp.Diagnostics, tc.wantError)
				}
				if resp.State.Raw.IsNull() {
					t.Error("state was removed after a protection read error")
				}
				return
			}
			if resp.Diagnostics.HasError() {
				t.Fatalf("unexpected error: %v", resp.Diagnostics)
			}
			var got lakekeeperNamespaceResourceModel
			if diags := resp.State.Get(ctx, &got); diags.HasError() {
				t.Fatal(diags)
			}
			if got.NamespaceID.ValueString() != namespace {
				t.Errorf("NamespaceID = %q, want %q", got.NamespaceID.ValueString(), namespace)
			}
			if got.Comment.ValueString() != tc.wantComment {
				t.Errorf("Comment = %q, want %q", got.Comment.ValueString(), tc.wantComment)
			}
			if got.Protected.ValueBool() != tc.wantProtected {
				t.Errorf("Protected = %v, want %v", got.Protected, tc.wantProtected)
			}
			if got.Properties.IsNull() {
				t.Fatal("Properties is null, want a non-null map")
			}
			var gotProps map[string]string
			if diags := got.Properties.ElementsAs(ctx, &gotProps, false); diags.HasError() {
				t.Fatal(diags)
			}
			if len(gotProps) != len(tc.wantProps) {
				t.Errorf("Properties = %v, want %v", gotProps, tc.wantProps)
			}
			for key, want := range tc.wantProps {
				if gotProps[key] != want {
					t.Errorf("Properties[%q] = %q, want %q", key, gotProps[key], want)
				}
			}
		})
	}
}

func TestNamespaceUpdateProperties(t *testing.T) {
	const project = "11111111-1111-4111-8111-111111111111"
	const warehouse = "22222222-2222-4222-8222-222222222222"
	const namespace = "33333333-3333-4333-8333-333333333333"
	var body string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.Method + " " + r.URL.Path {
		case "GET /catalog/v1/config":
			_, _ = w.Write([]byte(`{"defaults":{},"overrides":{"prefix":"` + warehouse + `"}}`))
		case "POST /catalog/v1/" + warehouse + "/namespaces/sales/properties":
			raw, _ := io.ReadAll(r.Body)
			body = string(raw)
			_, _ = w.Write([]byte(`{"removed":["comment","tier"],"updated":["owner"],"missing":[]}`))
		default:
			t.Errorf("unexpected request: %s %s", r.Method, r.URL)
			w.WriteHeader(http.StatusInternalServerError)
		}
	}))
	defer server.Close()
	ctx := context.Background()
	client, err := api.NewStaticTokenClient(ctx, server.URL, "test")
	if err != nil {
		t.Fatal(err)
	}
	r := &lakekeeperNamespaceResource{client: client}
	var schema resource.SchemaResponse
	r.Schema(ctx, resource.SchemaRequest{}, &schema)
	stateModel := lakekeeperNamespaceResourceModel{
		ID:            types.StringValue(project + "/wh/sales"),
		NamespaceID:   types.StringValue(namespace),
		ProjectID:     types.StringValue(project),
		WarehouseName: types.StringValue("wh"),
		Name:          types.StringValue("sales"),
		ManagedAccess: types.BoolNull(),
		Properties:    stringMapValue(map[string]string{"owner": "old", "tier": "gold"}),
		Comment:       types.StringValue("old comment"),
	}
	planModel := stateModel
	planModel.Properties = stringMapValue(map[string]string{"owner": "new"})
	planModel.Comment = types.StringValue("")
	state := tfsdk.State{Schema: schema.Schema}
	if diags := state.Set(ctx, stateModel); diags.HasError() {
		t.Fatal(diags)
	}
	plan := tfsdk.Plan{Schema: schema.Schema}
	if diags := plan.Set(ctx, planModel); diags.HasError() {
		t.Fatal(diags)
	}
	resp := resource.UpdateResponse{State: state}
	r.Update(ctx, resource.UpdateRequest{Plan: plan, State: state}, &resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected error: %v", resp.Diagnostics)
	}
	if !strings.Contains(body, `"removals":["comment","tier"]`) {
		t.Errorf("request body = %s, want removals [comment tier]", body)
	}
	if !strings.Contains(body, `"updates":{"owner":"new"}`) {
		t.Errorf("request body = %s, want updates {owner:new}", body)
	}
	var got lakekeeperNamespaceResourceModel
	if diags := resp.State.Get(ctx, &got); diags.HasError() {
		t.Fatal(diags)
	}
	var gotProps map[string]string
	if diags := got.Properties.ElementsAs(ctx, &gotProps, false); diags.HasError() {
		t.Fatal(diags)
	}
	if len(gotProps) != 1 || gotProps["owner"] != "new" {
		t.Errorf("Properties = %v, want map[owner:new]", gotProps)
	}
	if got.Comment.ValueString() != "" {
		t.Errorf("Comment = %q, want empty string", got.Comment.ValueString())
	}
	if got.ID.ValueString() != project+"/wh/sales" {
		t.Errorf("ID = %q, want %q", got.ID.ValueString(), project+"/wh/sales")
	}
	if got.NamespaceID.ValueString() != namespace {
		t.Errorf("NamespaceID = %q, want %q", got.NamespaceID.ValueString(), namespace)
	}
}

func TestNamespaceRejectsReservedProperties(t *testing.T) {
	const project = "11111111-1111-4111-8111-111111111111"
	const namespace = "33333333-3333-4333-8333-333333333333"
	for _, tc := range []struct {
		operation  string
		key        string
		wantDetail string
	}{
		{"create", "namespace_id", `property "namespace_id" is reserved for Lakekeeper; remove it from properties`},
		{"create", "comment", `property "comment" is reserved; set the comment attribute instead`},
		{"create", "location", `property "location" is reserved for Lakekeeper; remove it from properties`},
		{"update", "namespace_id", `property "namespace_id" is reserved for Lakekeeper; remove it from properties`},
		{"update", "comment", `property "comment" is reserved; set the comment attribute instead`},
		{"update", "location", `property "location" is reserved for Lakekeeper; remove it from properties`},
	} {
		t.Run(tc.operation+" "+tc.key, func(t *testing.T) {
			requests := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				requests++
				t.Errorf("unexpected request: %s %s", r.Method, r.URL)
				w.WriteHeader(http.StatusInternalServerError)
			}))
			defer server.Close()
			ctx := context.Background()
			client, err := api.NewStaticTokenClient(ctx, server.URL, "test")
			if err != nil {
				t.Fatal(err)
			}
			r := &lakekeeperNamespaceResource{client: client}
			var schema resource.SchemaResponse
			r.Schema(ctx, resource.SchemaRequest{}, &schema)
			validIdentity := lakekeeperNamespaceResourceModel{
				ID:            types.StringValue(project + "/wh/sales"),
				NamespaceID:   types.StringValue(namespace),
				ProjectID:     types.StringValue(project),
				WarehouseName: types.StringValue("wh"),
				Name:          types.StringValue("sales"),
				ManagedAccess: types.BoolNull(),
				Properties:    stringMapValue(map[string]string{"owner": "me"}),
				Comment:       types.StringNull(),
			}
			var diags diag.Diagnostics
			switch tc.operation {
			case "create":
				planModel := validIdentity
				planModel.ID = types.StringNull()
				planModel.NamespaceID = types.StringNull()
				planModel.Properties = stringMapValue(map[string]string{tc.key: "x", "owner": "me"})
				plan := tfsdk.Plan{Schema: schema.Schema}
				diags = plan.Set(ctx, planModel)
				if diags.HasError() {
					t.Fatal(diags)
				}
				resp := resource.CreateResponse{State: tfsdk.State{Schema: schema.Schema}}
				r.Create(ctx, resource.CreateRequest{Plan: plan}, &resp)
				diags = resp.Diagnostics
			case "update":
				state := tfsdk.State{Schema: schema.Schema}
				if diags := state.Set(ctx, validIdentity); diags.HasError() {
					t.Fatal(diags)
				}
				planModel := validIdentity
				planModel.Properties = stringMapValue(map[string]string{tc.key: "x"})
				plan := tfsdk.Plan{Schema: schema.Schema}
				if diags := plan.Set(ctx, planModel); diags.HasError() {
					t.Fatal(diags)
				}
				resp := resource.UpdateResponse{State: state}
				r.Update(ctx, resource.UpdateRequest{Plan: plan, State: state}, &resp)
				diags = resp.Diagnostics
			}
			if !diags.HasError() {
				t.Fatal("expected an error diagnostic")
			}
			if diags[0].Summary() != "Invalid namespace properties" {
				t.Errorf("diagnostic summary = %q, want %q", diags[0].Summary(), "Invalid namespace properties")
			}
			if !strings.Contains(diags[0].Detail(), tc.wantDetail) {
				t.Errorf("diagnostic detail = %q, want it to contain %q", diags[0].Detail(), tc.wantDetail)
			}
			if requests != 0 {
				t.Errorf("requests = %d, want 0", requests)
			}
		})
	}
}

func TestNamespaceDelete(t *testing.T) {
	const project = "11111111-1111-4111-8111-111111111111"
	const warehouse = "22222222-2222-4222-8222-222222222222"
	const namespace = "33333333-3333-4333-8333-333333333333"
	for _, tc := range []struct {
		name              string
		protectionStatus  int
		protectionBody    string
		deleteStatus      int
		deleteBody        string
		wantDeleteCalls   int
		wantRemoved       bool
		wantSummary       string
		wantDetailContain string
	}{
		{
			name:              "protected",
			protectionStatus:  http.StatusOK,
			protectionBody:    `{"protected":true}`,
			wantDeleteCalls:   0,
			wantRemoved:       false,
			wantSummary:       "Namespace is protected",
			wantDetailContain: "protected = false",
		},
		{
			name:             "unprotected",
			protectionStatus: http.StatusOK,
			protectionBody:   `{"protected":false}`,
			deleteStatus:     http.StatusNoContent,
			wantDeleteCalls:  1,
			wantRemoved:      true,
		},
		{
			name:             "protection check fails",
			protectionStatus: http.StatusInternalServerError,
			protectionBody:   `{"error":{"code":500,"type":"Test","message":"fail"}}`,
			wantDeleteCalls:  0,
			wantRemoved:      false,
			wantSummary:      "Cannot read namespace protection",
		},
		{
			name:              "drop conflict",
			protectionStatus:  http.StatusOK,
			protectionBody:    `{"protected":false}`,
			deleteStatus:      http.StatusConflict,
			deleteBody:        `{"error":{"code":409,"type":"ProtectedNamespaceException","message":"Namespace is protected"}}`,
			wantDeleteCalls:   1,
			wantRemoved:       false,
			wantSummary:       "Cannot delete namespace",
			wantDetailContain: "protected = false",
		},
		{
			name:             "namespace gone",
			protectionStatus: http.StatusNotFound,
			protectionBody:   `{"error":{"code":404,"type":"NoSuchNamespaceException","message":"missing"}}`,
			deleteStatus:     http.StatusNotFound,
			deleteBody:       `{"error":{"code":404,"type":"NoSuchNamespaceException","message":"missing"}}`,
			wantDeleteCalls:  1,
			wantRemoved:      true,
			wantSummary:      "",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			deleteCalls := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				switch r.Method + " " + r.URL.Path {
				case "GET /catalog/v1/config":
					_, _ = w.Write([]byte(`{"defaults":{},"overrides":{"prefix":"` + warehouse + `"}}`))
				case "GET /management/v1/warehouse":
					_, _ = w.Write([]byte(`{"warehouses":[{"id":"` + warehouse + `","warehouse-id":"` + warehouse + `","project-id":"` + project + `","name":"wh","status":"active","protected":false,` +
						`"allowed-format-versions":[1,2],"delete-profile":{"type":"hard"},"storage-profile":{"type":"gcs","bucket":"b"}}]}`))
				case "GET /management/v1/warehouse/" + warehouse + "/namespace/" + namespace + "/protection":
					w.WriteHeader(tc.protectionStatus)
					_, _ = w.Write([]byte(tc.protectionBody))
				case "DELETE /catalog/v1/" + warehouse + "/namespaces/sales":
					deleteCalls++
					w.WriteHeader(tc.deleteStatus)
					if tc.deleteBody != "" {
						_, _ = w.Write([]byte(tc.deleteBody))
					}
				default:
					t.Errorf("unexpected request: %s %s", r.Method, r.URL)
					w.WriteHeader(http.StatusInternalServerError)
				}
			}))
			defer server.Close()
			ctx := context.Background()
			client, err := api.NewStaticTokenClient(ctx, server.URL, "test")
			if err != nil {
				t.Fatal(err)
			}
			r := &lakekeeperNamespaceResource{client: client}
			var schema resource.SchemaResponse
			r.Schema(ctx, resource.SchemaRequest{}, &schema)
			state := tfsdk.State{Schema: schema.Schema}
			if diags := state.Set(ctx, lakekeeperNamespaceResourceModel{
				ID:            types.StringValue(project + "/wh/sales"),
				NamespaceID:   types.StringValue(namespace),
				ProjectID:     types.StringValue(project),
				WarehouseName: types.StringValue("wh"),
				Name:          types.StringValue("sales"),
				ManagedAccess: types.BoolNull(),
				Properties:    stringMapValue(map[string]string{}),
				Comment:       types.StringValue(""),
				Protected:     types.BoolNull(),
			}); diags.HasError() {
				t.Fatal(diags)
			}
			resp := resource.DeleteResponse{State: state}
			r.Delete(ctx, resource.DeleteRequest{State: state}, &resp)

			if deleteCalls != tc.wantDeleteCalls {
				t.Errorf("delete calls = %d, want %d", deleteCalls, tc.wantDeleteCalls)
			}
			if removed := resp.State.Raw.IsNull(); removed != tc.wantRemoved {
				t.Errorf("removed from state = %t, want %t", removed, tc.wantRemoved)
			}
			if tc.wantSummary == "" {
				if resp.Diagnostics.HasError() {
					t.Errorf("unexpected error: %v", resp.Diagnostics)
				}
				return
			}
			if !resp.Diagnostics.HasError() || resp.Diagnostics[0].Summary() != tc.wantSummary {
				t.Fatalf("diagnostics = %v, want an error %q", resp.Diagnostics, tc.wantSummary)
			}
			if tc.wantDetailContain != "" && !strings.Contains(resp.Diagnostics[0].Detail(), tc.wantDetailContain) {
				t.Errorf("diagnostic detail = %q, want it to contain %q", resp.Diagnostics[0].Detail(), tc.wantDetailContain)
			}
		})
	}
}

func TestNamespaceUpdateProtection(t *testing.T) {
	const project = "11111111-1111-4111-8111-111111111111"
	const warehouse = "22222222-2222-4222-8222-222222222222"
	const namespace = "33333333-3333-4333-8333-333333333333"
	var body string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.Method + " " + r.URL.Path {
		case "GET /management/v1/warehouse":
			_, _ = w.Write([]byte(`{"warehouses":[{"id":"` + warehouse + `","warehouse-id":"` + warehouse + `","project-id":"` + project + `","name":"wh","status":"active","protected":false,` +
				`"allowed-format-versions":[1,2],"delete-profile":{"type":"hard"},"storage-profile":{"type":"gcs","bucket":"b"}}]}`))
		case "POST /management/v1/warehouse/" + warehouse + "/namespace/" + namespace + "/protection":
			raw, _ := io.ReadAll(r.Body)
			body = string(raw)
			_, _ = w.Write([]byte(`{"protected":true}`))
		default:
			t.Errorf("unexpected request: %s %s", r.Method, r.URL)
			w.WriteHeader(http.StatusInternalServerError)
		}
	}))
	defer server.Close()
	ctx := context.Background()
	client, err := api.NewStaticTokenClient(ctx, server.URL, "test")
	if err != nil {
		t.Fatal(err)
	}
	r := &lakekeeperNamespaceResource{client: client}
	var schema resource.SchemaResponse
	r.Schema(ctx, resource.SchemaRequest{}, &schema)
	stateModel := lakekeeperNamespaceResourceModel{
		ID:            types.StringValue(project + "/wh/sales"),
		NamespaceID:   types.StringValue(namespace),
		ProjectID:     types.StringValue(project),
		WarehouseName: types.StringValue("wh"),
		Name:          types.StringValue("sales"),
		ManagedAccess: types.BoolNull(),
		Properties:    stringMapValue(map[string]string{}),
		Comment:       types.StringValue(""),
		Protected:     types.BoolValue(false),
	}
	planModel := stateModel
	planModel.Protected = types.BoolValue(true)
	state := tfsdk.State{Schema: schema.Schema}
	if diags := state.Set(ctx, stateModel); diags.HasError() {
		t.Fatal(diags)
	}
	plan := tfsdk.Plan{Schema: schema.Schema}
	if diags := plan.Set(ctx, planModel); diags.HasError() {
		t.Fatal(diags)
	}
	resp := resource.UpdateResponse{State: state}
	r.Update(ctx, resource.UpdateRequest{Plan: plan, State: state}, &resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected error: %v", resp.Diagnostics)
	}
	if strings.TrimSpace(body) != `{"protected":true}` {
		t.Errorf("request body = %s, want {\"protected\":true}", body)
	}
	var got lakekeeperNamespaceResourceModel
	if diags := resp.State.Get(ctx, &got); diags.HasError() {
		t.Fatal(diags)
	}
	if !got.Protected.ValueBool() {
		t.Errorf("Protected = %v, want true", got.Protected)
	}
}
