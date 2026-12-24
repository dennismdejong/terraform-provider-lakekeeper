package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
)

func TestSearchTabularRequestAndMapping(t *testing.T) {
	var method, path string
	var body map[string]any
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		method, path = r.Method, r.URL.EscapedPath()
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"tabulars":[` +
			`{"tabular-id":{"type":"table","id":"t1"},"namespace-name":["sales","bronze"],"tabular-name":"orders","distance":0.1},` +
			`{"tabular-id":{"type":"view","id":"v1"},"namespace-name":["sales"],"tabular-name":"summary"},` +
			`{"tabular-id":{"type":"generic-table","id":"g1"},"namespace-name":["raw"],"tabular-name":"events"}` +
			`]}`))
	}))
	defer s.Close()
	c, err := NewStaticTokenClient(t.Context(), s.URL, "test")
	if err != nil {
		t.Fatal(err)
	}

	got, err := c.SearchTabular(t.Context(), "w1", "orders")
	if err != nil {
		t.Fatal(err)
	}
	if method != http.MethodPost || path != "/management/v1/warehouse/w1/search-tabular" {
		t.Errorf("request %s %s", method, path)
	}
	if want := map[string]any{"search": "orders"}; !reflect.DeepEqual(body, want) {
		t.Errorf("body %v, want %v", body, want)
	}
	want := []Tabular{
		{ID: "t1", Type: TabularTypeTable, Namespace: []string{"sales", "bronze"}, Name: "orders"},
		{ID: "v1", Type: TabularTypeView, Namespace: []string{"sales"}, Name: "summary"},
		{ID: "g1", Type: TabularTypeGenericTable, Namespace: []string{"raw"}, Name: "events"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %#v\nwant %#v", got, want)
	}
}

func TestSearchTabularEmptyResultIsNonNil(t *testing.T) {
	c := cannedServer(t, http.StatusOK, `{"tabulars":[]}`)
	got, err := c.SearchTabular(t.Context(), "w1", "missing")
	if err != nil {
		t.Fatal(err)
	}
	if got == nil || len(got) != 0 {
		t.Fatalf("got %#v, want a non-nil empty slice", got)
	}
}

func TestSearchTabularNotFound(t *testing.T) {
	c := cannedServer(t, http.StatusNotFound, `{"error":{"code":404,"message":"warehouse not found","type":"NotFound"}}`)
	_, err := c.SearchTabular(t.Context(), "w1", "orders")
	if err == nil {
		t.Fatal("SearchTabular accepted a 404 response")
	}
	if _, ok := errors.AsType[*Error](err); !ok {
		t.Errorf("SearchTabular: %T is not an *Error", err)
	}
	if !IsNotFound(err) {
		t.Errorf("IsNotFound(%v) = false", err)
	}
}

func TestSearchTabularRejectsUnknownTabularType(t *testing.T) {
	for _, tc := range []struct {
		name string
		body string
	}{
		{"unknown discriminator", `{"tabulars":[{"tabular-id":{"type":"materialized-view","id":"mv1"},"namespace-name":["sales"],"tabular-name":"mv"}]}`},
		{"empty union", `{"tabulars":[{"tabular-id":{},"namespace-name":["sales"],"tabular-name":"none"}]}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := cannedServer(t, http.StatusOK, tc.body)
			_, err := c.SearchTabular(t.Context(), "w1", "x")
			if err == nil {
				t.Fatal("SearchTabular accepted an unknown tabular id")
			}
			if _, ok := errors.AsType[*Error](err); !ok {
				t.Errorf("SearchTabular: %T is not an *Error", err)
			}
			if !strings.Contains(err.Error(), "unknown tabular id type") {
				t.Errorf("error %q does not name the unknown tabular id type", err)
			}
		})
	}
}
