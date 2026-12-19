package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"testing"
)

// wire marshals an SDK value and decodes it into a generic map, so tests can
// assert on the JSON sent to Lakekeeper independently of the SDK's types.
func wire(t *testing.T, v any) map[string]any {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	return m
}

func TestStorageProfileToSDK_S3UnsetFieldsUseDefaults(t *testing.T) {
	sp, err := storageProfileToSDK(&S3StorageProfile{Bucket: "b", Region: "r"})
	if err != nil {
		t.Fatal(err)
	}
	got := wire(t, sp)
	want := map[string]any{
		"type":                       "s3",
		"bucket":                     "b",
		"region":                     "r",
		"sts-enabled":                false,
		"flavor":                     "aws",
		"sts-token-validity-seconds": float64(3600),
		"push-s3-delete-disabled":    true,
		"remote-signing-url-style":   "auto",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v\nwant %v", got, want)
	}
}

func TestStorageProfileToSDK_S3ZeroValuesAreNotSent(t *testing.T) {
	// Empty strings, false and 0 count as "not set", as they did before the
	// client layer existed.
	sp, err := storageProfileToSDK(&S3StorageProfile{
		Bucket: "b", Region: "r",
		KeyPrefix: new(""), Endpoint: new(""), PathStyleAccess: new(false), STSTokenValiditySeconds: new(int64(0)),
	})
	if err != nil {
		t.Fatal(err)
	}
	got := wire(t, sp)
	for _, k := range []string{"key-prefix", "endpoint", "path-style-access"} {
		if _, ok := got[k]; ok {
			t.Errorf("%s sent: %v", k, got)
		}
	}
	if got["sts-token-validity-seconds"] != float64(3600) {
		t.Errorf("sts-token-validity-seconds = %v, want default 3600", got["sts-token-validity-seconds"])
	}
}

func TestStorageProfileToSDK_ADLSOmitsUnsetOptionalFields(t *testing.T) {
	sp, err := storageProfileToSDK(&ADLSStorageProfile{AccountName: "a", Filesystem: "f"})
	if err != nil {
		t.Fatal(err)
	}
	got := wire(t, sp)
	for _, k := range []string{"host", "authority-host", "sas-token-validity-seconds"} {
		if _, ok := got[k]; ok {
			t.Errorf("%s must be omitted when unset, got %v", k, got)
		}
	}

	sp, err = storageProfileToSDK(&ADLSStorageProfile{
		AccountName: "a", Filesystem: "f",
		Host: new("h"), AuthorityHost: new("ah"), SASTokenValiditySeconds: new(int64(60)),
	})
	if err != nil {
		t.Fatal(err)
	}
	got = wire(t, sp)
	if got["host"] != "h" || got["authority-host"] != "ah" || got["sas-token-validity-seconds"] != float64(60) {
		t.Errorf("explicit values not sent: %v", got)
	}
}

func TestStorageProfileRoundTrip(t *testing.T) {
	for _, in := range []StorageProfile{
		&S3StorageProfile{
			Bucket: "b", Region: "r", STSEnabled: true,
			KeyPrefix: new("p"), AllowAlternativeProtocols: new(true), AssumeRoleARN: new("arn:a"),
			AWSKMSKeyARN: new("arn:k"), Endpoint: new("http://e"), Flavor: new(S3FlavorS3Compat),
			PathStyleAccess: new(true), PushS3DeleteDisabled: new(true),
			RemoteSigningURLStyle: new(RemoteSigningURLStylePath), STSRoleARN: new("arn:s"),
			STSTokenValiditySeconds: new(int64(60)),
		},
		&ADLSStorageProfile{
			AccountName: "a", Filesystem: "f", Host: new("h"), AuthorityHost: new("ah"),
			KeyPrefix: new("p"), SASTokenValiditySeconds: new(int64(60)), AllowAlternativeProtocols: new(true),
		},
		&GCSStorageProfile{Bucket: "b", KeyPrefix: new("p")},
	} {
		sp, err := storageProfileToSDK(in)
		if err != nil {
			t.Fatal(err)
		}
		out, err := storageProfileFromSDK(sp)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(in, out) {
			t.Errorf("round trip changed %T:\n in %+v\nout %+v", in, in, out)
		}
	}
}

func TestDeleteProfileRoundTrip(t *testing.T) {
	for _, in := range []DeleteProfile{
		{Type: DeleteProfileTypeHard},
		{Type: DeleteProfileTypeSoft, ExpirationSeconds: 60},
	} {
		dp, err := deleteProfileToSDK(in)
		if err != nil {
			t.Fatal(err)
		}
		out, err := deleteProfileFromSDK(dp)
		if err != nil {
			t.Fatal(err)
		}
		if *out != in {
			t.Errorf("got %+v, want %+v", *out, in)
		}
	}
	if _, err := deleteProfileToSDK(DeleteProfile{Type: "bogus"}); err == nil {
		t.Error("unknown delete profile type accepted")
	}
}

func TestErrorsCarryStatusCode(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"error":{"code":404,"message":"no authz backend","type":"NotFound"}}`))
	}))
	defer s.Close()
	ctx := context.Background()
	c, err := NewStaticTokenClient(ctx, s.URL, "test")
	if err != nil {
		t.Fatal(err)
	}

	// Typed SDK method.
	err = c.SetWarehouseManagedAccess(ctx, "w", true)
	if !IsNotFound(err) {
		t.Fatalf("SetWarehouseManagedAccess: IsNotFound(%v) = false", err)
	}
	if want := `set warehouse managed access: 404 Not Found: {"error":{"code":404,"message":"no authz backend","type":"NotFound"}}`; err.Error() != want {
		t.Errorf("message changed: %q, want %q", err.Error(), want)
	}

	// Generated client.
	if _, err := c.GetNamespaceManagedAccess(ctx, "n"); !IsNotFound(err) {
		t.Fatalf("GetNamespaceManagedAccess: IsNotFound(%v) = false", err)
	}

	// Raw Iceberg REST request.
	if _, err := c.LoadNamespace(ctx, "p", "w", []string{"n"}); !IsNotFound(err) {
		t.Fatalf("LoadNamespace: IsNotFound(%v) = false", err)
	}

	// Iceberg catalog client, whose config request finds no warehouse.
	if _, err := c.Catalog(ctx, "p", "w"); !IsNotFound(err) {
		t.Fatalf("Catalog: IsNotFound(%v) = false", err)
	}

	if IsNotFound(nil) || IsNotImplemented(nil) || StatusCode(context.Canceled) != 0 {
		t.Error("non-API errors must not report a status code")
	}
}

func TestCatalogDecodeErrorCarriesStatusCode(t *testing.T) {
	c := cannedServer(t, http.StatusOK, `not json`)
	_, err := c.LoadNamespace(t.Context(), "p", "w", []string{"n"})
	if err == nil {
		t.Fatal("LoadNamespace accepted a body that is not JSON")
	}
	if got := StatusCode(err); got != http.StatusOK {
		t.Errorf("StatusCode(%v) = %d, want %d", err, got, http.StatusOK)
	}
}

// cannedServer answers every request with status and body, and returns a
// client for it.
func cannedServer(t *testing.T, status int, body string) *Client {
	t.Helper()
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(s.Close)
	c, err := NewStaticTokenClient(t.Context(), s.URL, "test")
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestGetAssignmentsRejectsMalformedResponses(t *testing.T) {
	for _, tc := range []struct{ name, body string }{
		{"no assignments list", `{"project-id":"p"}`},
		{"null assignments list", `{"assignments":null}`},
		{"neither role nor user", `{"assignments":[{"type":"select"}]}`},
		{"role and user", `{"assignments":[{"type":"select","role":"r1","user":"oidc~a"}]}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := cannedServer(t, http.StatusOK, tc.body)
			if got, err := c.GetProjectAssignments(t.Context(), "p"); err == nil {
				t.Errorf("GetProjectAssignments accepted it: %+v", got)
			} else if _, ok := errors.AsType[*Error](err); !ok {
				t.Errorf("GetProjectAssignments: %T is not an *Error", err)
			}
			if got, err := c.GetNamespaceAssignments(t.Context(), "n"); err == nil {
				t.Errorf("GetNamespaceAssignments accepted it: %+v", got)
			} else if _, ok := errors.AsType[*Error](err); !ok {
				t.Errorf("GetNamespaceAssignments: %T is not an *Error", err)
			}
		})
	}

	c := cannedServer(t, http.StatusOK, `{"project-id":"p","assignments":[]}`)
	if got, err := c.GetProjectAssignments(t.Context(), "p"); err != nil || got == nil || len(got) != 0 {
		t.Errorf("GetProjectAssignments with an empty list: %+v, %v", got, err)
	}
	if got, err := c.GetNamespaceAssignments(t.Context(), "n"); err != nil || got == nil || len(got) != 0 {
		t.Errorf("GetNamespaceAssignments with an empty list: %+v, %v", got, err)
	}
}

// Each namespace level is percent-encoded on its own and the levels are joined
// with %1F, so a "/" inside a level never splits the path.
func TestNamespaceLevelsArePathEscaped(t *testing.T) {
	var path string
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.EscapedPath()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"namespace":["a/b","c d%"],"properties":{}}`))
	}))
	defer s.Close()
	ctx := t.Context()
	c, err := NewStaticTokenClient(ctx, s.URL, "test")
	if err != nil {
		t.Fatal(err)
	}

	ns, err := c.LoadNamespace(ctx, "p", "w", []string{"a/b", "c d%"})
	if err != nil {
		t.Fatal(err)
	}
	if want := "/catalog/v1/w/namespaces/a%2Fb%1Fc%20d%25"; path != want {
		t.Errorf("path %q, want %q", path, want)
	}
	if !reflect.DeepEqual(ns.Path, []string{"a/b", "c d%"}) {
		t.Errorf("namespace path %q", ns.Path)
	}
}

func TestRoleExists(t *testing.T) {
	for name, tc := range map[string]struct {
		status     int
		wantExists bool
		wantErr    bool
	}{
		"found":     {status: http.StatusOK, wantExists: true},
		"missing":   {status: http.StatusNotFound},
		"forbidden": {status: http.StatusForbidden, wantErr: true},
	} {
		t.Run(name, func(t *testing.T) {
			var gotPath, gotProject string
			s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				gotPath, gotProject = r.URL.Path, r.Header.Get("x-project-id")
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(tc.status)
				if tc.status == http.StatusOK {
					_, _ = w.Write([]byte(`{"id":"r","ident":"lakekeeper~r","provider-id":"lakekeeper","source-id":"r","name":"n","project-id":"p","created-at":"2026-01-01T00:00:00Z"}`))
					return
				}
				_, _ = w.Write([]byte(`{"error":{"message":"m","type":"T"}}`))
			}))
			defer s.Close()
			c, err := NewStaticTokenClient(context.Background(), s.URL, "test")
			if err != nil {
				t.Fatal(err)
			}
			exists, err := c.RoleExists(context.Background(), "r")
			if (err != nil) != tc.wantErr || exists != tc.wantExists {
				t.Fatalf("RoleExists = %v, %v; want exists %v, error %v", exists, err, tc.wantExists, tc.wantErr)
			}
			// The lookup must not depend on a project: roles live in any project.
			if gotPath != "/management/v1/role/r/metadata" || gotProject != "" {
				t.Errorf("request to %q with project %q", gotPath, gotProject)
			}
		})
	}
}

// recordedRequest is one request seen by recordingServer.
type recordedRequest struct {
	Method string
	Path   string
	Query  string
	Header http.Header
	Body   map[string]any
}

// recordingServer answers every request with status and body, and records each
// request. The returned function reports the requests received so far.
func recordingServer(t *testing.T, status int, body string) (*Client, func() []recordedRequest) {
	t.Helper()
	var requests []recordedRequest
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		var decoded map[string]any
		if len(b) > 0 {
			if err := json.Unmarshal(b, &decoded); err != nil {
				t.Errorf("request body is not JSON: %s", b)
			}
		}
		requests = append(requests, recordedRequest{
			Method: r.Method,
			Path:   r.URL.EscapedPath(),
			Query:  r.URL.RawQuery,
			Header: r.Header.Clone(),
			Body:   decoded,
		})
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(s.Close)
	c, err := NewStaticTokenClient(t.Context(), s.URL, "test")
	if err != nil {
		t.Fatal(err)
	}
	return c, func() []recordedRequest { return requests }
}

func TestCreateRoleSourceSystemPair(t *testing.T) {
	t.Run("neither set", func(t *testing.T) {
		c, requests := recordingServer(t, http.StatusOK, roleJSON)
		got, err := c.CreateRole(t.Context(), "p1", RoleRequest{Name: "role"})
		if err != nil {
			t.Fatal(err)
		}
		reqs := requests()
		if len(reqs) != 1 {
			t.Fatalf("got %d requests, want 1", len(reqs))
		}
		if reqs[0].Method != http.MethodPost || reqs[0].Path != "/management/v1/role" {
			t.Errorf("request = %s %s", reqs[0].Method, reqs[0].Path)
		}
		if got := reqs[0].Header.Get("x-project-id"); got != "p1" {
			t.Errorf("x-project-id = %q, want p1", got)
		}
		for _, k := range []string{"provider-id", "source-id"} {
			if _, ok := reqs[0].Body[k]; ok {
				t.Errorf("body sent %s: %v", k, reqs[0].Body)
			}
		}
		if got.Ident != "role" || got.ProviderID != "lakekeeper" || got.SourceID != "r1" {
			t.Errorf("role metadata not mapped: %+v", got)
		}
	})

	t.Run("both set", func(t *testing.T) {
		c, requests := recordingServer(t, http.StatusOK, sourceRoleJSON)
		got, err := c.CreateRole(t.Context(), "p1", RoleRequest{
			Name: "role", ProviderID: new("oidc"), SourceID: new("sub"),
		})
		if err != nil {
			t.Fatal(err)
		}
		reqs := requests()
		if len(reqs) != 1 {
			t.Fatalf("got %d requests, want 1", len(reqs))
		}
		if got := reqs[0].Header.Get("x-project-id"); got != "p1" {
			t.Errorf("x-project-id = %q, want p1", got)
		}
		if got, want := reqs[0].Body, map[string]any{
			"name": "role", "description": nil, "provider-id": "oidc", "source-id": "sub",
		}; !reflect.DeepEqual(got, want) {
			t.Errorf("body = %v, want %v", got, want)
		}
		if got.Ident != "oidc~sub" || got.ProviderID != "oidc" || got.SourceID != "sub" {
			t.Errorf("role metadata not mapped: %+v", got)
		}
	})

	for name, req := range map[string]RoleRequest{
		"provider only": {Name: "role", ProviderID: new("oidc")},
		"source only":   {Name: "role", SourceID: new("sub")},
	} {
		t.Run(name, func(t *testing.T) {
			c, requests := recordingServer(t, http.StatusOK, sourceRoleJSON)
			_, err := c.CreateRole(t.Context(), "p1", req)
			if err == nil || !strings.Contains(err.Error(), "together") {
				t.Fatalf("CreateRole error = %v, want one mentioning together", err)
			}
			if n := len(requests()); n != 0 {
				t.Errorf("sent %d requests, want 0", n)
			}
		})
	}
}

func TestGetRoleMetadataHeadersAndFields(t *testing.T) {
	c, requests := recordingServer(t, http.StatusOK, roleMetadataJSON)
	got, err := c.GetRoleMetadata(t.Context(), "r1")
	if err != nil {
		t.Fatal(err)
	}
	want := &RoleMetadata{
		ID: "r1", Ident: "lakekeeper~r1", Name: "role", ProjectID: "p1",
		ProviderID: "lakekeeper", SourceID: "r1",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("GetRoleMetadata = %+v, want %+v", got, want)
	}
	reqs := requests()
	if len(reqs) != 1 {
		t.Fatalf("got %d requests, want 1", len(reqs))
	}
	if reqs[0].Method != http.MethodGet || reqs[0].Path != "/management/v1/role/r1/metadata" {
		t.Errorf("request = %s %s", reqs[0].Method, reqs[0].Path)
	}
	if got := reqs[0].Header.Get("x-project-id"); got != "" {
		t.Errorf("x-project-id = %q, want none", got)
	}

	missing := cannedServer(t, http.StatusNotFound, `{"error":{"message":"not found","type":"NotFound"}}`)
	if _, err := missing.GetRoleMetadata(t.Context(), "r1"); !IsNotFound(err) {
		t.Errorf("GetRoleMetadata on 404: err = %v, want not found", err)
	}
}

func TestUpdateRoleSourceSystemHeadersAndValidation(t *testing.T) {
	for name, tc := range map[string]struct{ projectID, providerID, sourceID string }{
		"empty project":  {projectID: "", providerID: "oidc", sourceID: "sub"},
		"empty provider": {projectID: "p1", providerID: "", sourceID: "sub"},
		"empty source":   {projectID: "p1", providerID: "oidc", sourceID: ""},
	} {
		t.Run(name, func(t *testing.T) {
			c, requests := recordingServer(t, http.StatusOK, sourceRoleJSON)
			_, err := c.UpdateRoleSourceSystem(t.Context(), tc.projectID, "r1", RoleSourceSystemRequest{
				ProviderID: tc.providerID, SourceID: tc.sourceID,
			})
			if err == nil {
				t.Fatal("UpdateRoleSourceSystem accepted an empty field")
			}
			if _, ok := errors.AsType[*Error](err); ok {
				t.Errorf("request-side error is an *Error: %v", err)
			}
			if n := len(requests()); n != 0 {
				t.Errorf("sent %d requests, want 0", n)
			}
		})
	}

	t.Run("update", func(t *testing.T) {
		c, requests := recordingServer(t, http.StatusOK, sourceRoleJSON)
		got, err := c.UpdateRoleSourceSystem(t.Context(), "p1", "r1", RoleSourceSystemRequest{
			ProviderID: "oidc", SourceID: "sub",
		})
		if err != nil {
			t.Fatal(err)
		}
		reqs := requests()
		if len(reqs) != 1 {
			t.Fatalf("got %d requests, want 1", len(reqs))
		}
		if reqs[0].Method != http.MethodPut || reqs[0].Path != "/management/v1/role/r1/source-system" {
			t.Errorf("request = %s %s", reqs[0].Method, reqs[0].Path)
		}
		if got := reqs[0].Header.Get("x-project-id"); got != "p1" {
			t.Errorf("x-project-id = %q, want p1", got)
		}
		if got, want := reqs[0].Body, map[string]any{"provider-id": "oidc", "source-id": "sub"}; !reflect.DeepEqual(got, want) {
			t.Errorf("body = %v, want %v", got, want)
		}
		if got.Ident != "oidc~sub" || got.ProviderID != "oidc" || got.SourceID != "sub" {
			t.Errorf("role metadata not mapped: %+v", got)
		}
	})

	for _, status := range []int{http.StatusNotFound, http.StatusForbidden} {
		c := cannedServer(t, status, `{"error":{"message":"m","type":"T"}}`)
		_, err := c.UpdateRoleSourceSystem(t.Context(), "p1", "r1", RoleSourceSystemRequest{
			ProviderID: "oidc", SourceID: "sub",
		})
		if got := StatusCode(err); got != status {
			t.Errorf("StatusCode(%v) = %d, want %d", err, got, status)
		}
	}
}

// A missing managed-access flag must fail, not read as false.
func TestGetManagedAccessRejectsMissingFlag(t *testing.T) {
	c := cannedServer(t, http.StatusOK, `{"managed-access-inherited":false}`)
	if got, err := c.GetNamespaceManagedAccess(t.Context(), "n"); err == nil {
		t.Errorf("GetNamespaceManagedAccess accepted it: %v", got)
	}
	if got, err := c.GetWarehouseManagedAccess(t.Context(), "w"); err == nil {
		t.Errorf("GetWarehouseManagedAccess accepted it: %v", got)
	}
}

// testUserJSON is a user response with every field the Management API spec
// marks as required.
func testUserJSON(id, name string) string {
	return fmt.Sprintf(`{"id":%q,"name":%q,"user-type":"human","last-updated-with":"create-endpoint","created-at":"2026-01-02T03:04:05Z"}`, id, name)
}

// UpdateUser sends a PUT with the profile fields, which is the dedicated
// update endpoint rather than the create endpoint.
func TestUpdateUserSendsProfile(t *testing.T) {
	var method, path string
	var body map[string]any
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		method, path = r.Method, r.URL.EscapedPath()
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		w.Header().Set("Content-Type", "application/json")
	}))
	defer s.Close()
	c, err := NewStaticTokenClient(t.Context(), s.URL, "test")
	if err != nil {
		t.Fatal(err)
	}

	if err := c.UpdateUser(t.Context(), "oidc~a/b", UserRequest{Name: "Alice", Email: new("alice@example.com"), UserType: UserTypeHuman}); err != nil {
		t.Fatal(err)
	}
	if method != http.MethodPut || path != "/management/v1/user/oidc~a%2Fb" {
		t.Errorf("request %s %s", method, path)
	}
	if want := map[string]any{"name": "Alice", "email": "alice@example.com", "user-type": "human"}; !reflect.DeepEqual(body, want) {
		t.Errorf("body %v, want %v", body, want)
	}
}

// An empty email is sent as an explicit null, because the update replaces the
// profile and nil means "clear it".
func TestUpdateUserClearsEmail(t *testing.T) {
	var body map[string]any
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
	}))
	defer s.Close()
	c, err := NewStaticTokenClient(t.Context(), s.URL, "test")
	if err != nil {
		t.Fatal(err)
	}

	if err := c.UpdateUser(t.Context(), "oidc~a", UserRequest{Name: "Alice", UserType: UserTypeApplication}); err != nil {
		t.Fatal(err)
	}
	email, ok := body["email"]
	if !ok || email != nil {
		t.Errorf("body %v, want an explicit null email", body)
	}
	if body["user-type"] != "application" {
		t.Errorf("body %v, want the application user type", body)
	}
}

// ListUsers follows next-page-token to the end and keeps the name filter on
// every page.
func TestListUsersFollowsPages(t *testing.T) {
	var queries []url.Values
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		queries = append(queries, r.URL.Query())
		w.Header().Set("Content-Type", "application/json")
		if len(queries) == 1 {
			_, _ = w.Write([]byte(`{"users":[` + testUserJSON("oidc~a", "alice") + `],"next-page-token":"next"}`))
			return
		}
		_, _ = w.Write([]byte(`{"users":[` + testUserJSON("oidc~b", "alice b") + `],"next-page-token":null}`))
	}))
	defer s.Close()
	c, err := NewStaticTokenClient(t.Context(), s.URL, "test")
	if err != nil {
		t.Fatal(err)
	}

	users, err := c.ListUsers(t.Context(), "alice")
	if err != nil {
		t.Fatal(err)
	}
	if len(users) != 2 || users[0].ID != "oidc~a" || users[1].ID != "oidc~b" {
		t.Fatalf("users = %+v", users)
	}
	if len(queries) != 2 {
		t.Fatalf("requests = %d, want 2", len(queries))
	}
	for i, q := range queries {
		if got := q.Get("name"); got != "alice" {
			t.Errorf("request %d sent name %q, want alice", i, got)
		}
	}
	if got := queries[0].Get("pageToken"); got != "" {
		t.Errorf("first request sent pageToken %q", got)
	}
	if got := queries[1].Get("pageToken"); got != "next" {
		t.Errorf("second request sent pageToken %q, want next", got)
	}
}

func TestListUsersRejectsRepeatedPageToken(t *testing.T) {
	c := cannedServer(t, http.StatusOK, `{"users":[],"next-page-token":"next"}`)
	_, err := c.ListUsers(t.Context(), "")
	if err == nil || !strings.Contains(err.Error(), "repeated page token") {
		t.Fatalf("ListUsers = %v, want a repeated page token error", err)
	}
	if _, ok := errors.AsType[*Error](err); !ok {
		t.Errorf("ListUsers: %T is not an *Error", err)
	}
}

// GetUserRoles follows every page of the role listing, sends the project, and
// escapes a user ID that contains "/".
func TestGetUserRolesFollowsPages(t *testing.T) {
	for _, tc := range []struct {
		name       string
		transitive bool
		path       string
	}{
		{"direct", false, "/management/v1/user/oidc~a%2Fb/roles"},
		{"transitive", true, "/management/v1/user/oidc~a%2Fb/roles/transitive"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var paths []string
			var project string
			s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				paths = append(paths, r.URL.EscapedPath())
				project = r.Header.Get("x-project-id")
				w.Header().Set("Content-Type", "application/json")
				if len(paths) == 1 {
					_, _ = w.Write([]byte(`{"roles":[{"id":"r1","ident":"lakekeeper/r1","name":"one"}],"next-page-token":"next"}`))
					return
				}
				_, _ = w.Write([]byte(`{"roles":[{"id":"r2","ident":"lakekeeper/r2","name":"two"}],"next-page-token":null}`))
			}))
			defer s.Close()
			c, err := NewStaticTokenClient(t.Context(), s.URL, "test")
			if err != nil {
				t.Fatal(err)
			}

			roles, err := c.GetUserRoles(t.Context(), "p1", "oidc~a/b", tc.transitive)
			if err != nil {
				t.Fatal(err)
			}
			if len(roles) != 2 || roles[0].ID != "r1" || roles[1].Ident != "lakekeeper/r2" {
				t.Fatalf("roles = %+v", roles)
			}
			if len(paths) != 2 || paths[0] != tc.path || paths[1] != tc.path {
				t.Errorf("paths = %v, want two requests to %s", paths, tc.path)
			}
			if project != "p1" {
				t.Errorf("x-project-id = %q, want p1", project)
			}
		})
	}
}

// Transitive roles answer 501 when an authorizer manages the assignments; the
// status must survive the wrapping so callers can explain it.
func TestGetUserRolesTransitiveUnsupported(t *testing.T) {
	c := cannedServer(t, http.StatusNotImplemented, `{"error":{"code":501,"message":"not supported","type":"NotImplemented"}}`)
	_, err := c.GetUserRoles(t.Context(), "p1", "u", true)
	if got := StatusCode(err); got != http.StatusNotImplemented {
		t.Errorf("StatusCode(%v) = %d, want %d", err, got, http.StatusNotImplemented)
	}
	if !IsNotImplemented(err) || IsNotFound(err) {
		t.Errorf("IsNotImplemented(%v) or IsNotFound(%v) wrong", err, err)
	}
}

func TestRoleMembershipRequestsAndHeaders(t *testing.T) {
	const projectID = "11111111-1111-4111-8111-111111111111"
	const roleMemberID = "22222222-2222-4222-8222-222222222222"

	cases := []struct {
		name   string
		status int
		body   string
		method string
		path   string
		query  string
		call   func(context.Context, *Client) error
	}{
		{
			name: "ListRoleMembers", status: http.StatusOK, body: membersJSON,
			method: http.MethodGet, path: "/management/v1/role/r1/members", query: "type=user",
			call: func(ctx context.Context, c *Client) error {
				_, err := c.ListRoleMembers(ctx, projectID, "r1", RoleMemberListOptions{Type: new(RoleMemberTypeUser)})
				return err
			},
		},
		{
			name: "ListRoleMembers with token", status: http.StatusOK, body: membersJSON,
			method: http.MethodGet, path: "/management/v1/role/r1/members", query: "pageToken=next&type=user",
			call: func(ctx context.Context, c *Client) error {
				_, err := c.ListRoleMembers(ctx, projectID, "r1", RoleMemberListOptions{Type: new(RoleMemberTypeUser), PageToken: new("next")})
				return err
			},
		},
		{
			name: "ListRoleTransitiveMembers", status: http.StatusOK, body: membersJSON,
			method: http.MethodGet, path: "/management/v1/role/r1/members/transitive", query: "pageToken=next&type=role",
			call: func(ctx context.Context, c *Client) error {
				_, err := c.ListRoleTransitiveMembers(ctx, projectID, "r1", RoleMemberListOptions{Type: new(RoleMemberTypeRole), PageToken: new("next")})
				return err
			},
		},
		{
			name: "AddRoleMember", status: http.StatusOK, body: `{"members":[{"type":"user","id":"oidc~a/b"}]}`,
			method: http.MethodPost, path: "/management/v1/role/r1/members",
			call: func(ctx context.Context, c *Client) error {
				return c.AddRoleMember(ctx, projectID, "r1", RoleMemberRef{Type: RoleMemberTypeUser, ID: "oidc~a/b"})
			},
		},
		{
			name: "AddRoleMember role", status: http.StatusOK, body: `{"members":[{"type":"role","id":"` + roleMemberID + `"}]}`,
			method: http.MethodPost, path: "/management/v1/role/r1/members",
			call: func(ctx context.Context, c *Client) error {
				return c.AddRoleMember(ctx, projectID, "r1", RoleMemberRef{Type: RoleMemberTypeRole, ID: roleMemberID})
			},
		},
		{
			name: "RemoveRoleMember", status: http.StatusNoContent, body: "",
			method: http.MethodDelete, path: "/management/v1/role/r1/members/user/oidc~a%2Fb",
			call: func(ctx context.Context, c *Client) error {
				return c.RemoveRoleMember(ctx, projectID, "r1", RoleMemberTypeUser, "oidc~a/b")
			},
		},
		{
			name: "ListRoleMemberOf", status: http.StatusOK, body: membershipsJSON,
			method: http.MethodGet, path: "/management/v1/role/r1/member-of",
			call: func(ctx context.Context, c *Client) error {
				_, err := c.ListRoleMemberOf(ctx, projectID, "r1", RoleMembershipListOptions{})
				return err
			},
		},
		{
			name: "ListRoleMemberOf with token", status: http.StatusOK, body: membershipsJSON,
			method: http.MethodGet, path: "/management/v1/role/r1/member-of", query: "pageToken=next",
			call: func(ctx context.Context, c *Client) error {
				_, err := c.ListRoleMemberOf(ctx, projectID, "r1", RoleMembershipListOptions{PageToken: new("next")})
				return err
			},
		},
		{
			name: "ListRoleTransitiveMemberOf with token", status: http.StatusOK, body: membershipsJSON,
			method: http.MethodGet, path: "/management/v1/role/r1/member-of/transitive", query: "pageToken=next",
			call: func(ctx context.Context, c *Client) error {
				_, err := c.ListRoleTransitiveMemberOf(ctx, projectID, "r1", RoleMembershipListOptions{PageToken: new("next")})
				return err
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c, requests := recordingServer(t, tc.status, tc.body)
			if err := tc.call(t.Context(), c); err != nil {
				t.Fatal(err)
			}
			reqs := requests()
			if len(reqs) != 1 {
				t.Fatalf("got %d requests, want 1", len(reqs))
			}
			r := reqs[0]
			if r.Method != tc.method || r.Path != tc.path || r.Query != tc.query {
				t.Errorf("request = %s %s (query %q), want %s %s (query %q)", r.Method, r.Path, r.Query, tc.method, tc.path, tc.query)
			}
			if got := r.Header.Get("x-project-id"); got != projectID {
				t.Errorf("x-project-id = %q, want %q", got, projectID)
			}
		})
	}

	t.Run("empty project id rejected", func(t *testing.T) {
		c, requests := recordingServer(t, http.StatusOK, membersJSON)
		ctx := t.Context()
		calls := map[string]func() error{
			"ListRoleMembers": func() error {
				_, err := c.ListRoleMembers(ctx, "", "r1", RoleMemberListOptions{})
				return err
			},
			"ListRoleTransitiveMembers": func() error {
				_, err := c.ListRoleTransitiveMembers(ctx, "", "r1", RoleMemberListOptions{})
				return err
			},
			"AddRoleMember": func() error {
				return c.AddRoleMember(ctx, "", "r1", RoleMemberRef{Type: RoleMemberTypeUser, ID: "oidc~a"})
			},
			"RemoveRoleMember": func() error {
				return c.RemoveRoleMember(ctx, "", "r1", RoleMemberTypeUser, "oidc~a")
			},
			"ListRoleMemberOf": func() error {
				_, err := c.ListRoleMemberOf(ctx, "", "r1", RoleMembershipListOptions{})
				return err
			},
			"ListRoleTransitiveMemberOf": func() error {
				_, err := c.ListRoleTransitiveMemberOf(ctx, "", "r1", RoleMembershipListOptions{})
				return err
			},
		}
		for name, call := range calls {
			err := call()
			if err == nil {
				t.Errorf("%s accepted an empty project id", name)
				continue
			}
			if _, ok := errors.AsType[*Error](err); ok {
				t.Errorf("%s request-side error is an *Error: %v", name, err)
			}
		}
		if n := len(requests()); n != 0 {
			t.Errorf("sent %d requests, want 0", n)
		}
	})
}

func TestRoleMemberListsMapNullableFieldsAndTokens(t *testing.T) {
	const projectID = "11111111-1111-4111-8111-111111111111"

	t.Run("user with only id has nil optional fields", func(t *testing.T) {
		c := cannedServer(t, http.StatusOK, `{"members":[{"type":"user","id":"oidc~a/b"}],"next-page-token":""}`)
		got, err := c.ListRoleMembers(t.Context(), projectID, "r1", RoleMemberListOptions{})
		if err != nil {
			t.Fatal(err)
		}
		want := &RoleMemberListResult{Members: []RoleMember{{Type: RoleMemberTypeUser, ID: "oidc~a/b"}}}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("ListRoleMembers = %+v, want %+v", got, want)
		}
	})

	t.Run("user optional fields mapped", func(t *testing.T) {
		c := cannedServer(t, http.StatusOK, `{"members":[{"type":"user","id":"oidc~u","name":"User","email":"u@example.com","user-type":"application"}]}`)
		got, err := c.ListRoleMembers(t.Context(), projectID, "r1", RoleMemberListOptions{})
		if err != nil {
			t.Fatal(err)
		}
		want := &RoleMemberListResult{Members: []RoleMember{{
			Type: RoleMemberTypeUser, ID: "oidc~u",
			Name: new("User"), Email: new("u@example.com"), UserType: new(UserTypeApplication),
		}}}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("ListRoleMembers = %+v, want %+v", got, want)
		}
	})

	t.Run("role member maps name and ident", func(t *testing.T) {
		const roleID = "22222222-2222-4222-8222-222222222222"
		c := cannedServer(t, http.StatusOK, `{"members":[{"type":"role","id":"`+roleID+`","ident":"lakekeeper~member","name":"member"}]}`)
		got, err := c.ListRoleTransitiveMembers(t.Context(), projectID, "r1", RoleMemberListOptions{})
		if err != nil {
			t.Fatal(err)
		}
		want := &RoleMemberListResult{Members: []RoleMember{{
			Type: RoleMemberTypeRole, ID: roleID,
			Name: new("member"), Ident: new("lakekeeper~member"),
		}}}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("ListRoleTransitiveMembers = %+v, want %+v", got, want)
		}
	})

	t.Run("next token mapped", func(t *testing.T) {
		c := cannedServer(t, http.StatusOK, membersJSON)
		got, err := c.ListRoleMembers(t.Context(), projectID, "r1", RoleMemberListOptions{})
		if err != nil {
			t.Fatal(err)
		}
		if got.NextPageToken == nil || *got.NextPageToken != "next" {
			t.Errorf("NextPageToken = %v, want next", got.NextPageToken)
		}
	})

	t.Run("member-of summaries map id ident name", func(t *testing.T) {
		c := cannedServer(t, http.StatusOK, `{"roles":[{"id":"r0","ident":"lakekeeper~r0","name":"parent"}],"next-page-token":""}`)
		got, err := c.ListRoleMemberOf(t.Context(), projectID, "r1", RoleMembershipListOptions{})
		if err != nil {
			t.Fatal(err)
		}
		want := &RoleMembershipListResult{Roles: []RoleMembership{{ID: "r0", Ident: "lakekeeper~r0", Name: "parent"}}}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("ListRoleMemberOf = %+v, want %+v", got, want)
		}
		got, err = c.ListRoleTransitiveMemberOf(t.Context(), projectID, "r1", RoleMembershipListOptions{})
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("ListRoleTransitiveMemberOf = %+v, want %+v", got, want)
		}
	})

	t.Run("malformed responses rejected as API errors", func(t *testing.T) {
		for name, tc := range map[string]struct {
			body string
			call func(*Client) error
		}{
			"list missing members": {
				body: `{}`,
				call: func(c *Client) error {
					_, err := c.ListRoleMembers(t.Context(), projectID, "r1", RoleMemberListOptions{})
					return err
				},
			},
			"list null members": {
				body: `{"members":null}`,
				call: func(c *Client) error {
					_, err := c.ListRoleMembers(t.Context(), projectID, "r1", RoleMemberListOptions{})
					return err
				},
			},
			"transitive list null members": {
				body: `{"members":null}`,
				call: func(c *Client) error {
					_, err := c.ListRoleTransitiveMembers(t.Context(), projectID, "r1", RoleMemberListOptions{})
					return err
				},
			},
			"list unknown union": {
				body: `{"members":[{"type":"group","id":"g"}]}`,
				call: func(c *Client) error {
					_, err := c.ListRoleMembers(t.Context(), projectID, "r1", RoleMemberListOptions{})
					return err
				},
			},
			"transitive list unknown union": {
				body: `{"members":[{"type":"group","id":"g"}]}`,
				call: func(c *Client) error {
					_, err := c.ListRoleTransitiveMembers(t.Context(), projectID, "r1", RoleMemberListOptions{})
					return err
				},
			},
			"member-of missing roles": {
				body: `{}`,
				call: func(c *Client) error {
					_, err := c.ListRoleMemberOf(t.Context(), projectID, "r1", RoleMembershipListOptions{})
					return err
				},
			},
			"member-of null roles": {
				body: `{"roles":null}`,
				call: func(c *Client) error {
					_, err := c.ListRoleMemberOf(t.Context(), projectID, "r1", RoleMembershipListOptions{})
					return err
				},
			},
			"transitive member-of null roles": {
				body: `{"roles":null}`,
				call: func(c *Client) error {
					_, err := c.ListRoleTransitiveMemberOf(t.Context(), projectID, "r1", RoleMembershipListOptions{})
					return err
				},
			},
		} {
			t.Run(name, func(t *testing.T) {
				c := cannedServer(t, http.StatusOK, tc.body)
				err := tc.call(c)
				if err == nil {
					t.Fatal("malformed response accepted")
				}
				if _, ok := errors.AsType[*Error](err); !ok {
					t.Errorf("error %T is not an *Error: %v", err, err)
				}
			})
		}
	})
}

func TestRoleMemberRequestValidationAndEscaping(t *testing.T) {
	const projectID = "11111111-1111-4111-8111-111111111111"
	const roleMemberID = "22222222-2222-4222-8222-222222222222"

	invalid := []struct {
		name       string
		memberType string
		memberID   string
	}{
		{"empty type", "", "oidc~a"},
		{"unknown type", "group", "g"},
		{"user empty id", RoleMemberTypeUser, ""},
		{"role empty id", RoleMemberTypeRole, ""},
		{"user without separator", RoleMemberTypeUser, "alice"},
		{"user empty idp", RoleMemberTypeUser, "~alice"},
		{"user empty subject", RoleMemberTypeUser, "oidc~"},
		{"user subject over 127 bytes", RoleMemberTypeUser, "oidc~" + strings.Repeat("a", 128)},
		{"user control character", RoleMemberTypeUser, "oidc~a\x00b"},
		{"role not a uuid", RoleMemberTypeRole, "not-a-uuid"},
	}
	for _, tc := range invalid {
		t.Run(tc.name+" rejected", func(t *testing.T) {
			c, requests := recordingServer(t, http.StatusOK, `{"members":[]}`)
			addErr := c.AddRoleMember(t.Context(), projectID, "r1", RoleMemberRef{Type: tc.memberType, ID: tc.memberID})
			removeErr := c.RemoveRoleMember(t.Context(), projectID, "r1", tc.memberType, tc.memberID)
			if addErr == nil || removeErr == nil {
				t.Fatalf("Add error = %v, Remove error = %v; want both non-nil", addErr, removeErr)
			}
			for _, err := range []error{addErr, removeErr} {
				if _, ok := errors.AsType[*Error](err); ok {
					t.Errorf("request-side error is an *Error: %v", err)
				}
			}
			if n := len(requests()); n != 0 {
				t.Errorf("sent %d requests, want 0", n)
			}
		})
	}

	t.Run("valid user with slash accepted", func(t *testing.T) {
		c, requests := recordingServer(t, http.StatusOK, `{"members":[{"type":"user","id":"oidc~a/b"}]}`)
		if err := c.AddRoleMember(t.Context(), projectID, "r1", RoleMemberRef{Type: RoleMemberTypeUser, ID: "oidc~a/b"}); err != nil {
			t.Fatal(err)
		}
		if err := c.RemoveRoleMember(t.Context(), projectID, "r1", RoleMemberTypeUser, "oidc~a/b"); err != nil {
			t.Fatal(err)
		}
		reqs := requests()
		if len(reqs) != 2 {
			t.Fatalf("got %d requests, want 2", len(reqs))
		}
		if reqs[0].Method != http.MethodPost || reqs[0].Path != "/management/v1/role/r1/members" {
			t.Errorf("add request = %s %s", reqs[0].Method, reqs[0].Path)
		}
		wantBody := map[string]any{
			"members": []any{map[string]any{"type": "user", "id": "oidc~a/b"}},
		}
		if !reflect.DeepEqual(reqs[0].Body, wantBody) {
			t.Errorf("add body = %v, want %v", reqs[0].Body, wantBody)
		}
		if reqs[1].Method != http.MethodDelete || reqs[1].Path != "/management/v1/role/r1/members/user/oidc~a%2Fb" {
			t.Errorf("remove request = %s %s", reqs[1].Method, reqs[1].Path)
		}
	})

	t.Run("valid role uuid and 127-byte subject accepted", func(t *testing.T) {
		c, requests := recordingServer(t, http.StatusOK, `{"members":[{"type":"role","id":"`+roleMemberID+`"}]}`)
		if err := c.AddRoleMember(t.Context(), projectID, "r1", RoleMemberRef{Type: RoleMemberTypeRole, ID: roleMemberID}); err != nil {
			t.Fatal(err)
		}
		if err := c.RemoveRoleMember(t.Context(), projectID, "r1", RoleMemberTypeRole, roleMemberID); err != nil {
			t.Fatal(err)
		}
		subject := strings.Repeat("a", 127)
		if err := c.AddRoleMember(t.Context(), projectID, "r1", RoleMemberRef{Type: RoleMemberTypeUser, ID: "oidc~" + subject}); err != nil {
			t.Fatal(err)
		}
		reqs := requests()
		if len(reqs) != 3 {
			t.Fatalf("got %d requests, want 3", len(reqs))
		}
		wantBody := map[string]any{
			"members": []any{map[string]any{"type": "role", "id": roleMemberID}},
		}
		if !reflect.DeepEqual(reqs[0].Body, wantBody) {
			t.Errorf("add role body = %v, want %v", reqs[0].Body, wantBody)
		}
		if reqs[1].Path != "/management/v1/role/r1/members/role/"+roleMemberID {
			t.Errorf("remove role path = %q", reqs[1].Path)
		}
	})
}

func TestRoleMemberRemoveEscapesSlash(t *testing.T) {
	const projectID = "11111111-1111-4111-8111-111111111111"
	c, requests := recordingServer(t, http.StatusNoContent, "")
	if err := c.RemoveRoleMember(t.Context(), projectID, "r1", RoleMemberTypeUser, "oidc~a/b"); err != nil {
		t.Fatal(err)
	}
	reqs := requests()
	if len(reqs) != 1 {
		t.Fatalf("got %d requests, want 1", len(reqs))
	}
	const want = "/management/v1/role/r1/members/user/oidc~a%2Fb"
	if reqs[0].Method != http.MethodDelete || reqs[0].Path != want {
		t.Errorf("request = %s %s, want DELETE %s", reqs[0].Method, reqs[0].Path, want)
	}
	if strings.Contains(reqs[0].Path, "%252F") {
		t.Errorf("path double-escaped: %q", reqs[0].Path)
	}
}

func TestRoleMembershipStatusPropagation(t *testing.T) {
	const projectID = "11111111-1111-4111-8111-111111111111"
	const roleMemberID = "22222222-2222-4222-8222-222222222222"

	ops := []struct {
		name string
		op   string
		call func(context.Context, *Client) error
	}{
		{
			name: "ListRoleMembers", op: "list role members",
			call: func(ctx context.Context, c *Client) error {
				_, err := c.ListRoleMembers(ctx, projectID, "r1", RoleMemberListOptions{})
				return err
			},
		},
		{
			name: "ListRoleTransitiveMembers", op: "list transitive role members",
			call: func(ctx context.Context, c *Client) error {
				_, err := c.ListRoleTransitiveMembers(ctx, projectID, "r1", RoleMemberListOptions{})
				return err
			},
		},
		{
			name: "AddRoleMember", op: "add role member",
			call: func(ctx context.Context, c *Client) error {
				return c.AddRoleMember(ctx, projectID, "r1", RoleMemberRef{Type: RoleMemberTypeRole, ID: roleMemberID})
			},
		},
		{
			name: "RemoveRoleMember", op: "remove role member",
			call: func(ctx context.Context, c *Client) error {
				return c.RemoveRoleMember(ctx, projectID, "r1", RoleMemberTypeUser, "oidc~a/b")
			},
		},
		{
			name: "ListRoleMemberOf", op: "list role member-of",
			call: func(ctx context.Context, c *Client) error {
				_, err := c.ListRoleMemberOf(ctx, projectID, "r1", RoleMembershipListOptions{})
				return err
			},
		},
		{
			name: "ListRoleTransitiveMemberOf", op: "list transitive role member-of",
			call: func(ctx context.Context, c *Client) error {
				_, err := c.ListRoleTransitiveMemberOf(ctx, projectID, "r1", RoleMembershipListOptions{})
				return err
			},
		},
	}

	for _, status := range []int{http.StatusNotFound, http.StatusForbidden, http.StatusNotImplemented, http.StatusInternalServerError} {
		for _, op := range ops {
			t.Run(fmt.Sprintf("%s %d", op.name, status), func(t *testing.T) {
				c := cannedServer(t, status, fmt.Sprintf(`{"error":{"code":%d,"message":"m","type":"T"}}`, status))
				err := op.call(t.Context(), c)
				if err == nil {
					t.Fatal("call succeeded, want error")
				}
				if got := StatusCode(err); got != status {
					t.Errorf("StatusCode(%v) = %d, want %d", err, got, status)
				}
				if got, want := IsNotFound(err), status == http.StatusNotFound; got != want {
					t.Errorf("IsNotFound(%v) = %v, want %v", err, got, want)
				}
				if !strings.HasPrefix(err.Error(), op.op+":") {
					t.Errorf("error message %q does not start with operation %q", err.Error(), op.op)
				}
			})
		}
	}
}
