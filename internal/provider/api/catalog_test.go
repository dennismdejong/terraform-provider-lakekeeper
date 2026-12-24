package api

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"testing"
)

func TestListTablesPagination(t *testing.T) {
	var queries []url.Values
	pages := []string{
		`{"identifiers":[{"namespace":["sales","bronze"],"name":"orders"},{"namespace":["sales","bronze"],"name":"returns"}],"table-uuids":["id-1","id-2"],"next-page-token":"next"}`,
		`{"identifiers":[{"namespace":["sales","bronze"],"name":"customers"}],"table-uuids":["id-3"],"next-page-token":null}`,
	}
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.EscapedPath() != "/catalog/v1/w1/namespaces/sales%1Fbronze/tables" {
			t.Errorf("request %s %s", r.Method, r.URL.EscapedPath())
		}
		if got := r.Header.Get("x-project-id"); got != "" {
			t.Errorf("x-project-id = %q, want empty", got)
		}
		q := r.URL.Query()
		queries = append(queries, q)
		if q.Get("returnUuids") != "true" {
			t.Errorf("call %d returnUuids = %q, want true", len(queries)-1, q.Get("returnUuids"))
		}
		if _, ok := q["pageSize"]; ok {
			t.Errorf("call %d sent pageSize", len(queries)-1)
		}
		i := len(queries) - 1
		if i >= len(pages) {
			t.Error("unexpected extra page")
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(pages[i]))
	}))
	defer s.Close()
	c, err := NewStaticTokenClient(t.Context(), s.URL, "test")
	if err != nil {
		t.Fatal(err)
	}

	got, err := c.ListTables(t.Context(), "w1", []string{"sales", "bronze"})
	if err != nil {
		t.Fatal(err)
	}
	want := []TabularRef{
		{ID: "id-1", Namespace: []string{"sales", "bronze"}, Name: "orders"},
		{ID: "id-2", Namespace: []string{"sales", "bronze"}, Name: "returns"},
		{ID: "id-3", Namespace: []string{"sales", "bronze"}, Name: "customers"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %#v\nwant %#v", got, want)
	}
	if len(queries) != 2 {
		t.Fatalf("requests = %d, want 2", len(queries))
	}
	if got := queries[0].Get("pageToken"); got != "" {
		t.Errorf("first request sent pageToken %q", got)
	}
	if got := queries[1].Get("pageToken"); got != "next" {
		t.Errorf("second request sent pageToken %q, want next", got)
	}
}

func TestListViewsUsesViewsEndpoint(t *testing.T) {
	calls := 0
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.URL.EscapedPath() != "/catalog/v1/w1/namespaces/sales%1Fbronze/views" {
			t.Errorf("path = %q, want /catalog/v1/w1/namespaces/sales%%1Fbronze/views", r.URL.EscapedPath())
		}
		if got := r.URL.Query().Get("returnUuids"); got != "true" {
			t.Errorf("returnUuids = %q, want true", got)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"identifiers":[{"namespace":["sales","bronze"],"name":"v1"}],"table-uuids":["view-1"]}`))
	}))
	defer s.Close()
	c, err := NewStaticTokenClient(t.Context(), s.URL, "test")
	if err != nil {
		t.Fatal(err)
	}

	got, err := c.ListViews(t.Context(), "w1", []string{"sales", "bronze"})
	if err != nil {
		t.Fatal(err)
	}
	want := []TabularRef{{ID: "view-1", Namespace: []string{"sales", "bronze"}, Name: "v1"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %#v\nwant %#v", got, want)
	}
	if calls != 1 {
		t.Errorf("requests = %d, want 1", calls)
	}
}

func TestListTablesNestedNamespaceEncoding(t *testing.T) {
	var escapedPath string
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		escapedPath = r.URL.EscapedPath()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"identifiers":[],"table-uuids":[]}`))
	}))
	defer s.Close()
	c, err := NewStaticTokenClient(t.Context(), s.URL, "test")
	if err != nil {
		t.Fatal(err)
	}

	got, err := c.ListTables(t.Context(), "w1", []string{"a/b", "c d%"})
	if err != nil {
		t.Fatal(err)
	}
	if want := "/catalog/v1/w1/namespaces/a%2Fb%1Fc%20d%25/tables"; escapedPath != want {
		t.Errorf("path %q, want %q", escapedPath, want)
	}
	if got == nil || len(got) != 0 {
		t.Errorf("got %#v, want a non-nil empty slice", got)
	}
}

func TestListTabularsUUIDCountMismatch(t *testing.T) {
	for _, tc := range []struct {
		name string
		list func(*Client) ([]TabularRef, error)
	}{
		{"tables", func(c *Client) ([]TabularRef, error) { return c.ListTables(t.Context(), "w1", []string{"a"}) }},
		{"views", func(c *Client) ([]TabularRef, error) { return c.ListViews(t.Context(), "w1", []string{"a"}) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := cannedServer(t, http.StatusOK, `{"identifiers":[{"namespace":["a"],"name":"t"}],"table-uuids":[]}`)
			got, err := tc.list(c)
			if err == nil {
				t.Fatalf("accepted a mismatched response: %#v", got)
			}
			if _, ok := errors.AsType[*Error](err); !ok {
				t.Errorf("%T is not an *Error", err)
			}
			for _, want := range []string{"list " + tc.name, "0 table UUIDs", "1 identifiers"} {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("error %q does not contain %q", err, want)
				}
			}
		})
	}
}

func TestListTablesRepeatedPageToken(t *testing.T) {
	calls := 0
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"identifiers":[],"table-uuids":[],"next-page-token":"next"}`))
	}))
	defer s.Close()
	c, err := NewStaticTokenClient(t.Context(), s.URL, "test")
	if err != nil {
		t.Fatal(err)
	}

	_, err = c.ListTables(t.Context(), "w1", []string{"a"})
	if err == nil || !strings.Contains(err.Error(), "repeated page token") {
		t.Fatalf("error = %v, want a repeated page token error", err)
	}
	if _, ok := errors.AsType[*Error](err); !ok {
		t.Errorf("%T is not an *Error", err)
	}
	if calls != 2 {
		t.Errorf("requests = %d, want 2", calls)
	}
}

func TestListTabularsRejectsEmptyNamespaceBeforeRequest(t *testing.T) {
	calls := 0
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer s.Close()
	c, err := NewStaticTokenClient(t.Context(), s.URL, "test")
	if err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name string
		list func() ([]TabularRef, error)
	}{
		{"tables nil", func() ([]TabularRef, error) { return c.ListTables(t.Context(), "w1", nil) }},
		{"tables empty", func() ([]TabularRef, error) { return c.ListTables(t.Context(), "w1", []string{}) }},
		{"views nil", func() ([]TabularRef, error) { return c.ListViews(t.Context(), "w1", nil) }},
		{"views empty", func() ([]TabularRef, error) { return c.ListViews(t.Context(), "w1", []string{}) }},
		{"empty level", func() ([]TabularRef, error) { return c.ListTables(t.Context(), "w1", []string{"a", ""}) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := tc.list()
			if err == nil {
				t.Fatal("accepted an empty namespace")
			}
			if _, ok := errors.AsType[*Error](err); ok {
				t.Errorf("request-side error is an *Error: %v", err)
			}
		})
	}
	if calls != 0 {
		t.Errorf("sent %d requests, want 0", calls)
	}
}
