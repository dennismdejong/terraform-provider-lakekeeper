package provider

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/lakekeeper/terraform-provider-lakekeeper/internal/provider/api"
)

func TestRoleMemberIDBuildAndParse(t *testing.T) {
	const (
		projectID = "11111111-1111-1111-1111-111111111111"
		roleID    = "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee"
		// roleMemberID is the ID of another role member, which must be a UUID.
		roleMemberID = "22222222-3333-4444-5555-666666666666"
	)

	// A user ID containing "/" must survive splitting: SplitN keeps the rest
	// of the ID after the member type intact.
	raw := buildRoleMemberID(projectID, roleID, api.RoleMemberTypeUser, "oidc~a/b")
	want := projectID + "/" + roleID + "/user/oidc~a/b"
	if raw != want {
		t.Fatalf("buildRoleMemberID = %q, want %q", raw, want)
	}
	gotProject, gotRole, gotType, gotMember, err := parseRoleMemberID(raw)
	if err != nil {
		t.Fatalf("parseRoleMemberID(%q) error: %v", raw, err)
	}
	if gotProject != projectID || gotRole != roleID || gotType != api.RoleMemberTypeUser || gotMember != "oidc~a/b" {
		t.Fatalf("parseRoleMemberID(%q) = (%q, %q, %q, %q), want (%q, %q, %q, %q)",
			raw, gotProject, gotRole, gotType, gotMember, projectID, roleID, api.RoleMemberTypeUser, "oidc~a/b")
	}

	roleRaw := buildRoleMemberID(projectID, roleID, api.RoleMemberTypeRole, roleMemberID)
	want = projectID + "/" + roleID + "/role/" + roleMemberID
	if roleRaw != want {
		t.Fatalf("buildRoleMemberID role = %q, want %q", roleRaw, want)
	}
	gotProject, gotRole, gotType, gotMember, err = parseRoleMemberID(roleRaw)
	if err != nil {
		t.Fatalf("parseRoleMemberID(%q) error: %v", roleRaw, err)
	}
	if gotProject != projectID || gotRole != roleID || gotType != api.RoleMemberTypeRole || gotMember != roleMemberID {
		t.Fatalf("parseRoleMemberID(%q) = (%q, %q, %q, %q), want (%q, %q, %q, %q)",
			roleRaw, gotProject, gotRole, gotType, gotMember, projectID, roleID, api.RoleMemberTypeRole, roleMemberID)
	}

	// project_id and role_id must both be hyphenated UUIDs, so a human-readable
	// "p/r/user/oidc~a/b" is malformed.
	for _, bad := range []string{
		"",
		"p/r/user",
		"p/r/user/",
		"p//user/x",
		"p/r/user/oidc~a/b",
		projectID + "/not-a-uuid/user/oidc~a",
		"not-a-uuid/" + roleID + "/user/oidc~a",
		projectID + "/" + roleID + "/group/x",
		projectID + "/" + roleID + "/user/alice",
		projectID + "/" + roleID + "/role/not-a-uuid",
	} {
		if _, _, _, _, err := parseRoleMemberID(bad); err == nil {
			t.Errorf("parseRoleMemberID(%q) succeeded, want error", bad)
		} else if !strings.Contains(err.Error(), "expected an ID in the form {{project_id}}/{{role_id}}/{{member_type}}/{{member_id}}, got") {
			t.Errorf("parseRoleMemberID(%q) error = %q, want the expected-form message", bad, err)
		}
	}
}

func TestValidateRoleMemberID(t *testing.T) {
	const roleID = "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee"
	for _, id := range []string{"oidc~alice", "oidc~a/b", "oidc~" + strings.Repeat("a", 127)} {
		if err := validateRoleMemberID(api.RoleMemberTypeUser, id); err != nil {
			t.Errorf("validateRoleMemberID(user, %q) = %v, want nil", id, err)
		}
	}
	for _, id := range []string{
		"",
		"alice",
		"~alice",
		"oidc~",
		"oidc~" + strings.Repeat("a", 128),
		"oidc~a\x00b",
		"\x1fidp~a",
	} {
		if err := validateRoleMemberID(api.RoleMemberTypeUser, id); err == nil {
			t.Errorf("validateRoleMemberID(user, %q) succeeded, want error", id)
		}
	}
	for _, id := range []string{roleID, strings.ToUpper(roleID)} {
		if err := validateRoleMemberID(api.RoleMemberTypeRole, id); err != nil {
			t.Errorf("validateRoleMemberID(role, %q) = %v, want nil", id, err)
		}
	}
	for _, id := range []string{"", "r1", "not-a-uuid"} {
		if err := validateRoleMemberID(api.RoleMemberTypeRole, id); err == nil {
			t.Errorf("validateRoleMemberID(role, %q) succeeded, want error", id)
		}
	}
	err := validateRoleMemberID("group", "oidc~alice")
	if err == nil {
		t.Fatal("validateRoleMemberID(group, ...) succeeded, want error")
	}
	if !strings.Contains(err.Error(), "user") || !strings.Contains(err.Error(), "role") {
		t.Errorf("unknown type error = %q, want it to name user and role", err)
	}
}

func TestCollectPages(t *testing.T) {
	t.Run("collects all pages until a nil token", func(t *testing.T) {
		pages := []struct {
			items []string
			next  *string
		}{
			{items: []string{"a", "b"}, next: new("p2")},
			{items: []string{"c"}, next: new("p3")},
			{items: []string{"d"}, next: nil},
		}
		var tokens []string
		got, err := collectPages("list things", func(pageToken *string) ([]string, *string, error) {
			if pageToken == nil {
				tokens = append(tokens, "<nil>")
			} else {
				tokens = append(tokens, *pageToken)
			}
			page := pages[len(tokens)-1]
			return page.items, page.next, nil
		})
		if err != nil {
			t.Fatalf("collectPages error: %v", err)
		}
		if want := []string{"a", "b", "c", "d"}; !slices.Equal(got, want) {
			t.Errorf("collectPages = %v, want %v", got, want)
		}
		if want := []string{"<nil>", "p2", "p3"}; !slices.Equal(tokens, want) {
			t.Errorf("page tokens = %v, want %v", tokens, want)
		}
	})

	t.Run("stops on an empty token", func(t *testing.T) {
		calls := 0
		got, err := collectPages("list things", func(pageToken *string) ([]string, *string, error) {
			calls++
			if calls == 1 {
				return []string{"a"}, new("p2"), nil
			}
			return []string{"b"}, new(""), nil
		})
		if err != nil {
			t.Fatalf("collectPages error: %v", err)
		}
		if want := []string{"a", "b"}; !slices.Equal(got, want) {
			t.Errorf("collectPages = %v, want %v", got, want)
		}
		if calls != 2 {
			t.Errorf("fetch called %d times, want 2", calls)
		}
	})

	t.Run("rejects a repeated token", func(t *testing.T) {
		calls := 0
		got, err := collectPages("list things", func(pageToken *string) ([]string, *string, error) {
			calls++
			switch calls {
			case 1:
				return []string{"a"}, new("t1"), nil
			case 2:
				return []string{"b"}, new("t2"), nil
			case 3:
				return []string{"c"}, new("t1"), nil
			default:
				t.Fatalf("fetch called again after repeated token")
				return nil, nil, nil
			}
		})
		if err == nil {
			t.Fatal("collectPages succeeded, want repeated-token error")
		}
		gotMsg := err.Error()
		if gotMsg != `list things: repeated page token "t1"` {
			t.Errorf("collectPages error = %q, want %q", gotMsg, `list things: repeated page token "t1"`)
		}
		if got != nil {
			t.Errorf("collectPages items = %v, want nil on error", got)
		}
	})

	t.Run("propagates a fetch error", func(t *testing.T) {
		boom := errors.New("boom")
		got, err := collectPages("list things", func(pageToken *string) ([]string, *string, error) {
			if pageToken != nil {
				t.Fatalf("page token = %q, want nil", *pageToken)
			}
			return nil, nil, boom
		})
		if !errors.Is(err, boom) {
			t.Errorf("collectPages error = %v, want it to wrap %v", err, boom)
		}
		if err != nil && !strings.Contains(err.Error(), "list things") {
			t.Errorf("collectPages error = %q, want operation context", err)
		}
		if got != nil {
			t.Errorf("collectPages items = %v, want nil on error", got)
		}
	})

	t.Run("does not repeat an operation-prefixed fetch error", func(t *testing.T) {
		prefixed := errors.New("list things: boom")
		got, err := collectPages("list things", func(pageToken *string) ([]string, *string, error) {
			return nil, nil, prefixed
		})
		if !errors.Is(err, prefixed) {
			t.Errorf("collectPages error = %v, want it to wrap %v", err, prefixed)
		}
		if err != nil && err.Error() != prefixed.Error() {
			t.Errorf("collectPages error = %q, want %q unchanged", err, prefixed)
		}
		if got != nil {
			t.Errorf("collectPages items = %v, want nil on error", got)
		}
	})
}

func TestRoleGone(t *testing.T) {
	const roleID = "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee"
	const metadataPath = "/management/v1/role/" + roleID + "/metadata"
	const metadataJSON = `{"id":"` + roleID + `","ident":"lakekeeper~r","name":"role","project-id":"p1","provider-id":"lakekeeper","source-id":"r"}`

	t.Run("404 is gone without a metadata request", func(t *testing.T) {
		requests := 0
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			requests++
		}))
		defer server.Close()
		client, err := api.NewStaticTokenClient(context.Background(), server.URL, "test")
		if err != nil {
			t.Fatal(err)
		}
		gone, checkErr := roleGone(context.Background(), client, roleID, api.NewError(http.StatusNotFound, errors.New("not found")))
		if !gone || checkErr != nil {
			t.Fatalf("roleGone(404) = (%v, %v), want (true, nil)", gone, checkErr)
		}
		if requests != 0 {
			t.Errorf("sent %d metadata requests, want 0", requests)
		}
	})

	t.Run("other statuses are not gone without a metadata request", func(t *testing.T) {
		requests := 0
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			requests++
		}))
		defer server.Close()
		client, err := api.NewStaticTokenClient(context.Background(), server.URL, "test")
		if err != nil {
			t.Fatal(err)
		}
		gone, checkErr := roleGone(context.Background(), client, roleID, api.NewError(http.StatusInternalServerError, errors.New("boom")))
		if gone || checkErr != nil {
			t.Fatalf("roleGone(500) = (%v, %v), want (false, nil)", gone, checkErr)
		}
		if requests != 0 {
			t.Errorf("sent %d metadata requests, want 0", requests)
		}
	})

	for name, tc := range map[string]struct {
		metadataStatus int
		wantGone       bool
		wantCheckErr   bool
	}{
		"403 with role absent":    {metadataStatus: http.StatusNotFound, wantGone: true},
		"403 with role present":   {metadataStatus: http.StatusOK, wantGone: false},
		"403 with metadata error": {metadataStatus: http.StatusInternalServerError, wantGone: false, wantCheckErr: true},
	} {
		t.Run(name, func(t *testing.T) {
			var gotMethod, gotPath, gotProject string
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				gotMethod, gotPath, gotProject = r.Method, r.URL.Path, r.Header.Get("x-project-id")
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(tc.metadataStatus)
				if tc.metadataStatus == http.StatusOK {
					_, _ = w.Write([]byte(metadataJSON))
				} else {
					_, _ = w.Write([]byte(`{"error":{"message":"m","type":"T"}}`))
				}
			}))
			defer server.Close()
			client, err := api.NewStaticTokenClient(context.Background(), server.URL, "test")
			if err != nil {
				t.Fatal(err)
			}
			gone, checkErr := roleGone(context.Background(), client, roleID, api.NewError(http.StatusForbidden, errors.New("forbidden")))
			if gone != tc.wantGone || (checkErr != nil) != tc.wantCheckErr {
				t.Fatalf("roleGone(403) = (%v, %v), want gone %v, check error %v", gone, checkErr, tc.wantGone, tc.wantCheckErr)
			}
			if gotMethod != http.MethodGet || gotPath != metadataPath {
				t.Errorf("metadata request = %s %s, want GET %s", gotMethod, gotPath, metadataPath)
			}
			if gotProject != "" {
				t.Errorf("metadata request x-project-id = %q, want none", gotProject)
			}
		})
	}
}

func TestTransitiveUnsupportedDiagnostic(t *testing.T) {
	serverErr := api.NewError(http.StatusNotImplemented, errors.New("transitive membership not implemented"))

	var diags diag.Diagnostics
	if !addTransitiveUnsupportedError(&diags, serverErr, true) {
		t.Fatal("addTransitiveUnsupportedError(501, true) = false, want true")
	}
	if len(diags) != 1 {
		t.Fatalf("got %d diagnostics, want 1", len(diags))
	}
	if diags[0].Severity() != diag.SeverityError {
		t.Errorf("severity = %v, want error", diags[0].Severity())
	}
	detail := diags[0].Detail()
	for _, want := range []string{
		"catalog-managed role assignments",
		"OpenFGA",
		"501",
		"transitive = false",
		"transitive membership not implemented",
	} {
		if !strings.Contains(detail, want) {
			t.Errorf("detail = %q, want it to contain %q", detail, want)
		}
	}

	var directDiags diag.Diagnostics
	if addTransitiveUnsupportedError(&directDiags, serverErr, false) {
		t.Error("addTransitiveUnsupportedError(501, false) = true, want false")
	}
	if len(directDiags) != 0 {
		t.Errorf("direct diagnostics = %v, want none", directDiags)
	}

	var notFoundDiags diag.Diagnostics
	notFound := api.NewError(http.StatusNotFound, errors.New("missing"))
	if addTransitiveUnsupportedError(&notFoundDiags, notFound, true) {
		t.Error("addTransitiveUnsupportedError(404, true) = true, want false")
	}
	if len(notFoundDiags) != 0 {
		t.Errorf("not-found diagnostics = %v, want none", notFoundDiags)
	}
}
