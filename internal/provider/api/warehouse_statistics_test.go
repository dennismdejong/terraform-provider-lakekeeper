package api

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
)

func TestGetWarehouseStatisticsFollowsPages(t *testing.T) {
	var paths []string
	var queries []url.Values
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.Path)
		queries = append(queries, r.URL.Query())
		w.Header().Set("Content-Type", "application/json")
		if len(queries) == 1 {
			_, _ = w.Write([]byte(`{"next-page-token":"next","stats":[{"number-of-tables":2,"number-of-views":1,"timestamp":"2026-01-02T04:00:00Z","updated-at":"2026-01-02T03:04:05Z"}],"warehouse-ident":"wh"}`))
			return
		}
		_, _ = w.Write([]byte(`{"next-page-token":null,"stats":[{"number-of-tables":3,"number-of-views":2,"timestamp":"2026-01-02T05:00:00Z","updated-at":"2026-01-02T04:04:05Z"}],"warehouse-ident":"wh"}`))
	}))
	defer s.Close()
	c, err := NewStaticTokenClient(t.Context(), s.URL, "test")
	if err != nil {
		t.Fatal(err)
	}

	stats, err := c.GetWarehouseStatistics(t.Context(), "w1")
	if err != nil {
		t.Fatal(err)
	}
	if stats.WarehouseIdent != "wh" {
		t.Errorf("WarehouseIdent = %q, want wh", stats.WarehouseIdent)
	}
	if len(stats.Stats) != 2 {
		t.Fatalf("stats = %d, want 2", len(stats.Stats))
	}
	wantFirst := WarehouseStatisticsEntry{NumberOfTables: 2, NumberOfViews: 1, Timestamp: "2026-01-02T04:00:00Z", UpdatedAt: "2026-01-02T03:04:05Z"}
	if stats.Stats[0] != wantFirst {
		t.Errorf("first stat = %+v, want %+v", stats.Stats[0], wantFirst)
	}
	if stats.Stats[1].NumberOfTables != 3 || stats.Stats[1].NumberOfViews != 2 || stats.Stats[1].Timestamp != "2026-01-02T05:00:00Z" || stats.Stats[1].UpdatedAt != "2026-01-02T04:04:05Z" {
		t.Errorf("second stat = %+v", stats.Stats[1])
	}
	if len(paths) != 2 {
		t.Fatalf("requests = %d, want 2", len(paths))
	}
	for _, p := range paths {
		if p != "/management/v1/warehouse/w1/statistics" {
			t.Errorf("path = %q", p)
		}
	}
	if got := queries[0].Get("page_token"); got != "" {
		t.Errorf("first request page_token = %q, want empty", got)
	}
	if got := queries[1].Get("page_token"); got != "next" {
		t.Errorf("second request page_token = %q, want next", got)
	}
}
