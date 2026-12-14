package provider

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/lakekeeper/terraform-provider-lakekeeper/internal/provider/api"
)

const softDeletedUserID = "oidc~soft-deleted"

func userResponse(id, name string) string {
	return `{"id":"` + id + `","name":"` + name + `","email":"` + name + `@example.com",` +
		`"user-type":"human","last-updated-with":"create-endpoint","created-at":"2026-01-02T03:04:05Z"}`
}

func userConflictResponse(id string) string {
	return `{"error":{"code":409,"message":"User with id ` + id + ` already exists.","type":"UserAlreadyExists"}}`
}

func userNotFoundResponse(id string) string {
	return `{"error":{"code":404,"message":"User with id ` + id + ` not found.","type":"UserNotFound"}}`
}

func newUserResourceFor(t *testing.T, handler http.HandlerFunc) *lakekeeperUserResource {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	client, err := api.NewStaticTokenClient(context.Background(), server.URL, "test")
	if err != nil {
		t.Fatal(err)
	}
	return &lakekeeperUserResource{client: client}
}

// requireUserPath keeps a handler from answering a request aimed at another
// endpoint, which would let the test pass without exercising the user API.
func requireUserPath(t *testing.T, r *http.Request, method string) {
	t.Helper()
	want := "/management/v1/user"
	if method == http.MethodGet {
		want += "/" + softDeletedUserID
	}
	if r.URL.Path != want {
		t.Errorf("%s request path %q, want %q", method, r.URL.Path, want)
	}
}

func provisionRequest() api.ProvisionUserRequest {
	id, name, email, userType := softDeletedUserID, "revived", "revived@example.com", api.UserTypeHuman
	return api.ProvisionUserRequest{ID: &id, Name: &name, Email: &email, UserType: &userType}
}

// Lakekeeper deletes users softly: the row stays behind, so provisioning the
// same ID answers 409 while Get answers 404. Create must revive the user
// instead of reporting the conflict.
func TestUserProvisionRevivesSoftDeletedUser(t *testing.T) {
	var updateIfExists []bool
	gets := 0
	r := newUserResourceFor(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		requireUserPath(t, r, r.Method)
		switch r.Method {
		case http.MethodGet:
			gets++
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(userNotFoundResponse(softDeletedUserID)))
		case http.MethodPost:
			var body struct {
				UpdateIfExists bool `json:"update-if-exists"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Error(err)
			}
			updateIfExists = append(updateIfExists, body.UpdateIfExists)
			if len(updateIfExists) == 1 {
				w.WriteHeader(http.StatusConflict)
				_, _ = w.Write([]byte(userConflictResponse(softDeletedUserID)))
				return
			}
			_, _ = w.Write([]byte(userResponse(softDeletedUserID, "revived")))
		}
	})

	user, err := r.provisionUser(context.Background(), provisionRequest())
	if err != nil {
		t.Fatalf("provisionUser: %v", err)
	}
	if user == nil || user.ID != softDeletedUserID {
		t.Fatalf("got %+v, want the revived user", user)
	}
	if gets != 1 {
		t.Errorf("want one Get to tell the tombstone from a live user, got %d", gets)
	}
	if want := []bool{false, true}; len(updateIfExists) != len(want) || updateIfExists[0] != want[0] || updateIfExists[1] != want[1] {
		t.Errorf("want update-if-exists %v, got %v", want, updateIfExists)
	}
}

// A 409 can also mean a live user that Terraform does not manage. Get finds
// that user, and Create must keep reporting the conflict rather than adopt it.
func TestUserProvisionKeepsConflictForLiveUser(t *testing.T) {
	posts := 0
	r := newUserResourceFor(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		requireUserPath(t, r, r.Method)
		switch r.Method {
		case http.MethodGet:
			_, _ = w.Write([]byte(userResponse(softDeletedUserID, "someone-else")))
		case http.MethodPost:
			posts++
			w.WriteHeader(http.StatusConflict)
			_, _ = w.Write([]byte(userConflictResponse(softDeletedUserID)))
		}
	})

	user, err := r.provisionUser(context.Background(), provisionRequest())
	if user != nil {
		t.Errorf("got %+v, want no user", user)
	}
	if status := api.StatusCode(err); status != http.StatusConflict {
		t.Errorf("want the 409 conflict, got %v", err)
	}
	if posts != 1 {
		t.Errorf("want one create attempt, got %d", posts)
	}
}

// When Get fails for another reason, Create cannot tell a tombstone from a
// live user, so it reports the conflict it received.
func TestUserProvisionKeepsConflictWhenGetFails(t *testing.T) {
	posts := 0
	r := newUserResourceFor(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		requireUserPath(t, r, r.Method)
		switch r.Method {
		case http.MethodGet:
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte(`{"error":{"code":500,"message":"database is down","type":"InternalError"}}`))
		case http.MethodPost:
			posts++
			w.WriteHeader(http.StatusConflict)
			_, _ = w.Write([]byte(userConflictResponse(softDeletedUserID)))
		}
	})

	_, err := r.provisionUser(context.Background(), provisionRequest())
	if status := api.StatusCode(err); status != http.StatusConflict {
		t.Errorf("want the 409 conflict, got %v", err)
	}
	if err == nil || !strings.Contains(err.Error(), "database is down") {
		t.Errorf("want the failed probe in the error, got %v", err)
	}
	if posts != 1 {
		t.Errorf("want one create attempt, got %d", posts)
	}
}
