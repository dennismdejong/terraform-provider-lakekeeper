package provider

import (
	"context"
	"reflect"
	"testing"
)

const (
	testTableAdapterWarehouse = "6f1d2c3b-4a59-4e6f-8a7b-9c0d1e2f3a4b"
	testTableAdapterTable     = "0e5ad4b6-07a1-4e3c-a5b0-6d0c5e1d5a11"
	testTableAdapterPath      = "/management/v1/permissions/warehouse/" + testTableAdapterWarehouse + "/table/" + testTableAdapterTable + "/assignments"
)

func TestTableScopeAdapterListGrants(t *testing.T) {
	ctx := context.Background()
	scope := assignmentScope{"warehouse_id": testTableAdapterWarehouse, "table_id": testTableAdapterTable}

	client, requests := testAdapterServer(t, 200, `{"assignments":[{"type":"select","role":"r1"},{"type":"ownership","user":"oidc~a/b"}]}`)
	grants, err := newTableScopeAdapter(client).ListGrants(ctx, scope)
	if err != nil {
		t.Fatal(err)
	}
	want := []assignmentGrant{{AssigneeKind: "role", AssigneeID: "r1", Type: "select"}, {AssigneeKind: "user", AssigneeID: "oidc~a/b", Type: "ownership"}}
	if !reflect.DeepEqual(grants, want) {
		t.Fatalf("grants %+v", grants)
	}
	if len(*requests) != 1 {
		t.Fatalf("want one request, got %d", len(*requests))
	}
	if r := (*requests)[0]; r.method != "GET" || r.path != testTableAdapterPath {
		t.Fatalf("request %s %s", r.method, r.path)
	}

	client, _ = testAdapterServer(t, 200, `{"assignments":[]}`)
	if grants, err := newTableScopeAdapter(client).ListGrants(ctx, scope); err != nil || len(grants) != 0 {
		t.Fatalf("empty list: grants %+v, err %v", grants, err)
	}

	for _, tc := range []struct {
		name   string
		status int
		body   string
	}{
		{"forbidden", 403, `{"error":{"code":403,"message":"forbidden","type":"Forbidden"}}`},
		{"not found", 404, `{"error":{"code":404,"message":"not found","type":"NotFound"}}`},
		{"server error", 500, `{"error":{"code":500,"message":"boom","type":"Internal"}}`},
		{"no assignments list", 200, `{}`},
		{"null assignments list", 200, `{"assignments":null}`},
		{"grant without assignee", 200, `{"assignments":[{"type":"select"}]}`},
		{"role and user", 200, `{"assignments":[{"type":"select","role":"r1","user":"oidc~a"}]}`},
		{"grant without type", 200, `{"assignments":[{"role":"r1"}]}`},
		{"grant with empty type", 200, `{"assignments":[{"type":"","role":"r1"}]}`},
		{"grant with empty assignee", 200, `{"assignments":[{"type":"select","role":""}]}`},
		{"not JSON", 200, `oops`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client, _ := testAdapterServer(t, tc.status, tc.body)
			if grants, err := newTableScopeAdapter(client).ListGrants(ctx, scope); err == nil {
				t.Fatalf("accepted %s: %+v", tc.name, grants)
			}
		})
	}
}

func TestTableScopeAdapterApplyGrants(t *testing.T) {
	ctx := context.Background()
	scope := assignmentScope{"warehouse_id": testTableAdapterWarehouse, "table_id": testTableAdapterTable}
	revokes := []assignmentGrant{{AssigneeKind: "role", AssigneeID: "r1", Type: "select"}, {AssigneeKind: "role", AssigneeID: "r1", Type: "describe"}}
	grants := []assignmentGrant{{AssigneeKind: "user", AssigneeID: "oidc~a/b", Type: "modify"}}

	client, requests := testAdapterServer(t, 204, ``)
	if err := newTableScopeAdapter(client).ApplyGrants(ctx, scope, revokes, grants); err != nil {
		t.Fatal(err)
	}
	if len(*requests) != 1 {
		t.Fatalf("revokes and grants must go out in one request, got %d", len(*requests))
	}
	r := (*requests)[0]
	if r.method != "POST" || r.path != testTableAdapterPath {
		t.Fatalf("request %s %s", r.method, r.path)
	}
	wantBody := map[string]any{
		"deletes": []any{map[string]any{"type": "select", "role": "r1"}, map[string]any{"type": "describe", "role": "r1"}},
		"writes":  []any{map[string]any{"type": "modify", "user": "oidc~a/b"}},
	}
	if !reflect.DeepEqual(r.body, wantBody) {
		t.Fatalf("body %v", r.body)
	}

	for _, status := range []int{403, 404, 409, 500} {
		client, _ := testAdapterServer(t, status, `{"error":{"code":409,"message":"conflict","type":"Conflict"}}`)
		if err := newTableScopeAdapter(client).ApplyGrants(ctx, scope, revokes, grants); err == nil {
			t.Fatalf("status %d accepted", status)
		}
	}
}

func TestTableScopeAdapterScopeExists(t *testing.T) {
	ctx := context.Background()
	scope := assignmentScope{"warehouse_id": testTableAdapterWarehouse, "table_id": testTableAdapterTable}
	wantPath := "/management/v1/warehouse/" + testTableAdapterWarehouse + "/table/" + testTableAdapterTable + "/protection"

	client, requests := testAdapterServer(t, 200, `{"protected":true}`)
	checker := newTableScopeAdapter(client).(scopeExistenceChecker)
	exists, err := checker.ScopeExists(ctx, scope)
	if err != nil || !exists {
		t.Fatalf("exists=%v err=%v", exists, err)
	}
	if r := (*requests)[0]; r.method != "GET" || r.path != wantPath {
		t.Fatalf("request %s %s", r.method, r.path)
	}

	client, _ = testAdapterServer(t, 404, `{"error":{"code":404,"message":"not found","type":"NotFound"}}`)
	checker = newTableScopeAdapter(client).(scopeExistenceChecker)
	if exists, err := checker.ScopeExists(ctx, scope); err != nil || exists {
		t.Fatalf("missing table: exists=%v err=%v", exists, err)
	}

	for _, status := range []int{403, 500} {
		client, _ := testAdapterServer(t, status, `{"error":{"code":500,"message":"boom","type":"Internal"}}`)
		checker := newTableScopeAdapter(client).(scopeExistenceChecker)
		if _, err := checker.ScopeExists(ctx, scope); err == nil {
			t.Fatalf("status %d accepted", status)
		}
	}
}
