//go:build acceptance

package provider

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

var (
	// testAccProtoV6ProviderFactories is used to instantiate a provider during acceptance testing.
	// The factory function is called for each Terraform CLI command to create a provider
	// server that the CLI can connect to and interact with.
	testAccProtoV6ProviderFactories = map[string]func() (tfprotov6.ProviderServer, error){
		"lakekeeper": providerserver.NewProtocol6WithError(New("acctest")()),
	}
)

func TestProvider_OIDCAuth(t *testing.T) {
	loginCall := false
	bootstrapCall := false
	serverInfoCall := false
	mockLakekeeperServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/management/v1/bootstrap" && r.Method == "POST" {
			bootstrapCall = true
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusNoContent)
		}
		if r.URL.Path == "/management/v1/info" && r.Method == "GET" {
			serverInfoCall = true
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			// nolint - don't need to err check writing the response in the test
			w.Write([]byte(`{
				"version":"0.15.0",
				"lakekeeper-version":"0.15.0",
				"bootstrapped":false,
				"server-id":"00000000-0000-0000-0000-000000000000",
				"default-project-id":"00000000-0000-0000-0000-000000000000",
				"authz-backend":"allow-all",
				"aws-system-identities-enabled":false,
				"azure-system-identities-enabled":false,
				"gcp-system-identities-enabled":false,
				"queues":["tabular_expiration","tabular_purge"],
				"managed-role-providers":[],
				"license-status":{"license-type":"Apache-2.0","valid":true}
			}`)) // nolint - don't need to err check writing the response in the test
		}
		if r.URL.Path == "/token" && r.Method == "POST" {
			loginCall = true

			if r.Header.Get("Content-Type") != "application/x-www-form-urlencoded" {
				t.Fatalf("header content-type error, expected application/x-www-form-urlencoded, got %s", r.Header.Get("Content-Type"))
			}

			if r.FormValue("grant_type") != "client_credentials" {
				t.Fatalf("grant_type error, expected client_credentials, got %s", r.FormValue("grant_type"))
			}

			if r.FormValue("scope") != "lakekeeper test-scope" {
				t.Fatalf("scope error, expected lakekeeper test-scope, got %s", r.FormValue("scope"))
			}

			// base64 client_id:client_secret
			if r.Header.Get("Authorization") != "Basic dGVzdC1pZDp0ZXN0LXNlY3JldA==" {
				t.Fatalf("authorization error, expected Basic dGVzdC1pZDp0ZXN0LXNlY3JldA==, got %s", r.Header.Get("Authorization"))
			}

			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			// nolint - don't need to err check writing the response in the test
			w.Write([]byte(`{
				"access_token": "SlAV32hkKG",
				"token_type": "Bearer",
				"expires_in": 3600
			}`)) // nolint - don't need to err check writing the response in the test
		}
	}))
	defer mockLakekeeperServer.Close()

	//lintignore:AT001 // Providers don't need check destroy in their tests
	resource.ParallelTest(t, resource.TestCase{
		Steps: []resource.TestStep{
			{
				ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
				//lintignore:AT004 // Explicitly testing a provider configuration
				Config: fmt.Sprintf(`
					provider "lakekeeper" {
						endpoint = "%s"
						auth_url = "%s/token"
						client_id = "test-id"
						client_secret = "test-secret"
						scopes = ["lakekeeper", "test-scope"]
						initial_bootstrap = true
					}

					data "lakekeeper_server_info" "test" {}
					`, mockLakekeeperServer.URL, mockLakekeeperServer.URL),
				Check: func(*terraform.State) error {
					if !loginCall {
						return fmt.Errorf("expected a fetch token request")
					}
					if !bootstrapCall {
						return fmt.Errorf("expected a bootstrap request")
					}
					if !serverInfoCall {
						return fmt.Errorf("expected a server info request")
					}
					return nil
				},
			},
		},
	})

}

// testAccBearerProviderAuth starts a mock Lakekeeper server, configures the
// provider with providerConfig, reads lakekeeper_server_info, and checks that
// every request carried the expected Authorization header.
func testAccBearerProviderAuth(t *testing.T, providerConfig, wantAuth string) {
	t.Helper()
	var mu sync.Mutex
	var authHeaders []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		authHeaders = append(authHeaders, r.Header.Get("Authorization"))
		mu.Unlock()
		if r.URL.Path == "/management/v1/info" && r.Method == http.MethodGet {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{
				"version":"0.15.0",
				"lakekeeper-version":"0.15.0",
				"bootstrapped":true,
				"server-id":"00000000-0000-0000-0000-000000000000",
				"default-project-id":"00000000-0000-0000-0000-000000000000",
				"authz-backend":"allow-all",
				"aws-system-identities-enabled":false,
				"azure-system-identities-enabled":false,
				"gcp-system-identities-enabled":false,
				"queues":["tabular_expiration","tabular_purge"],
				"managed-role-providers":[],
				"license-status":{"license-type":"Apache-2.0","valid":true}
			}`))
			return
		}
		http.NotFound(w, r)
	}))
	defer server.Close()

	//lintignore:AT001 // Providers don't need check destroy in their tests
	resource.ParallelTest(t, resource.TestCase{
		Steps: []resource.TestStep{
			{
				ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
				//lintignore:AT004 // Explicitly testing a provider configuration
				Config: fmt.Sprintf(`
					provider "lakekeeper" {
						endpoint = %q
						%s
						initial_bootstrap = false
					}

					data "lakekeeper_server_info" "test" {}
					`, server.URL, providerConfig),
				Check: func(*terraform.State) error {
					mu.Lock()
					defer mu.Unlock()
					if len(authHeaders) == 0 {
						return fmt.Errorf("expected at least one request")
					}
					for _, got := range authHeaders {
						if got != wantAuth {
							return fmt.Errorf("Authorization = %q, want %q", got, wantAuth)
						}
					}
					return nil
				},
			},
		},
	})
}

func TestProvider_StaticTokenAuth(t *testing.T) {
	testAccBearerProviderAuth(t, `
		auth_method = "token"
		token = "test-token"
	`, "Bearer test-token")
}

func TestProvider_KubernetesAuth(t *testing.T) {
	path := filepath.Join(t.TempDir(), "token")
	if err := os.WriteFile(path, []byte("k8s-test-token\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	testAccBearerProviderAuth(t, fmt.Sprintf(`
		auth_method = "kubernetes"
		k8s_service_account_token_path = %q
	`, path), "Bearer k8s-test-token")
}
