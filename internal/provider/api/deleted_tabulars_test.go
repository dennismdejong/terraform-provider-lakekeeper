package api

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"testing"
)

func TestListDeletedTabularsFollowsPages(t *testing.T) {
	var paths []string
	var queries []url.Values
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.Path)
		queries = append(queries, r.URL.Query())
		w.Header().Set("Content-Type", "application/json")
		if len(queries) == 1 {
			_, _ = w.Write([]byte(`{"next-page-token":"next","tabulars":[{"created-at":"2026-01-02T03:04:05Z","deleted-at":"2026-01-02T03:05:05Z","expiration-date":"2026-01-02T04:05:05Z","id":"t1","name":"gt","namespace":["ns"],"typ":"generic-table","warehouse-id":"w1"}]}`))
			return
		}
		_, _ = w.Write([]byte(`{"next-page-token":null,"tabulars":[{"created-at":"2026-01-03T03:04:05Z","deleted-at":"2026-01-03T03:05:05Z","expiration-date":"2026-01-03T04:05:05Z","id":"v1","name":"vw","namespace":["ns","sub"],"typ":"view","warehouse-id":"w1"}]}`))
	}))
	defer s.Close()
	c, err := NewStaticTokenClient(t.Context(), s.URL, "test")
	if err != nil {
		t.Fatal(err)
	}

	tabulars, err := c.ListDeletedTabulars(t.Context(), "w1", "n1")
	if err != nil {
		t.Fatal(err)
	}
	if len(tabulars) != 2 {
		t.Fatalf("tabulars = %d, want 2", len(tabulars))
	}
	first := tabulars[0]
	if first.ID != "t1" || first.Name != "gt" || first.Type != TabularTypeGenericTable || first.WarehouseID != "w1" ||
		first.CreatedAt != "2026-01-02T03:04:05Z" || first.DeletedAt != "2026-01-02T03:05:05Z" || first.ExpirationDate != "2026-01-02T04:05:05Z" ||
		!reflect.DeepEqual(first.Namespace, []string{"ns"}) {
		t.Errorf("first tabular = %+v", first)
	}
	second := tabulars[1]
	if second.ID != "v1" || second.Name != "vw" || second.Type != TabularTypeView || second.WarehouseID != "w1" ||
		!reflect.DeepEqual(second.Namespace, []string{"ns", "sub"}) {
		t.Errorf("second tabular = %+v", second)
	}
	if len(paths) != 2 {
		t.Fatalf("requests = %d, want 2", len(paths))
	}
	for i, p := range paths {
		if p != "/management/v1/warehouse/w1/deleted-tabulars" {
			t.Errorf("request %d path = %q", i, p)
		}
	}
	for i, q := range queries {
		if got := q.Get("namespaceId"); got != "n1" {
			t.Errorf("request %d namespaceId = %q, want n1", i, got)
		}
	}
	if got := queries[0].Get("pageToken"); got != "" {
		t.Errorf("first request pageToken = %q, want empty", got)
	}
	if got := queries[1].Get("pageToken"); got != "next" {
		t.Errorf("second request pageToken = %q, want next", got)
	}

	t.Run("no namespace filter", func(t *testing.T) {
		var query url.Values
		empty := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			query = r.URL.Query()
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"next-page-token":null,"tabulars":[]}`))
		}))
		defer empty.Close()
		c, err := NewStaticTokenClient(t.Context(), empty.URL, "test")
		if err != nil {
			t.Fatal(err)
		}
		tabulars, err := c.ListDeletedTabulars(t.Context(), "w1", "")
		if err != nil {
			t.Fatal(err)
		}
		if len(tabulars) != 0 {
			t.Errorf("tabulars = %+v, want none", tabulars)
		}
		if _, ok := query["namespaceId"]; ok {
			t.Errorf("namespaceId query sent: %v", query)
		}
	})
}
