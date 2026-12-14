package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const serverInfoJSON = `{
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
}`

// requestAuthorization builds a client from cfg against a test server and
// returns the Authorization header of its first API request.
func requestAuthorization(t *testing.T, cfg Config) string {
	t.Helper()
	var got string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/management/v1/info" || r.Method != http.MethodGet {
			t.Errorf("unexpected request %s %s, want GET /management/v1/info", r.Method, r.URL.Path)
			http.NotFound(w, r)
			return
		}
		got = r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(serverInfoJSON))
	}))
	defer srv.Close()

	cfg.BaseURL = srv.URL
	cfg.InitialBootstrap = false
	client, err := cfg.NewLakekeeperClient(context.Background())
	if err != nil {
		t.Fatalf("NewLakekeeperClient() error = %v", err)
	}
	if _, err := client.GetServerInfo(context.Background()); err != nil {
		t.Fatalf("GetServerInfo() error = %v", err)
	}
	return got
}

func TestNewLakekeeperClientStaticToken(t *testing.T) {
	got := requestAuthorization(t, Config{AuthMethod: AuthMethodToken, Token: "static-token"})
	if want := "Bearer static-token"; got != want {
		t.Fatalf("Authorization = %q, want %q", got, want)
	}
}

func TestNewLakekeeperClientK8sServiceAccount(t *testing.T) {
	path := filepath.Join(t.TempDir(), "token")
	if err := os.WriteFile(path, []byte("k8s-token\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	got := requestAuthorization(t, Config{
		AuthMethod:                 AuthMethodKubernetes,
		K8sServiceAccountTokenPath: path,
	})
	if want := "Bearer k8s-token"; got != want {
		t.Fatalf("Authorization = %q, want %q", got, want)
	}
}

func TestNewLakekeeperClientOIDC(t *testing.T) {
	tokenSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.FormValue("grant_type") != "client_credentials" {
			t.Errorf("grant_type = %q, want client_credentials", r.FormValue("grant_type"))
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"access_token":"oidc-token","token_type":"Bearer","expires_in":3600}`))
	}))
	defer tokenSrv.Close()

	got := requestAuthorization(t, Config{
		OIDCClientConfig: OIDCClientConfig{
			AuthURL:      tokenSrv.URL,
			ClientID:     "id",
			ClientSecret: "secret",
			Scopes:       []string{"lakekeeper"},
		},
	})
	if want := "Bearer oidc-token"; got != want {
		t.Fatalf("Authorization = %q, want %q", got, want)
	}
}

func TestNewLakekeeperClientAuthErrors(t *testing.T) {
	tests := []struct {
		name      string
		cfg       Config
		wantErrIn string
	}{
		{
			name:      "unknown method",
			cfg:       Config{AuthMethod: "bogus"},
			wantErrIn: "unsupported auth_method",
		},
		{
			name:      "token method without token",
			cfg:       Config{AuthMethod: AuthMethodToken},
			wantErrIn: "token",
		},
		{
			name: "kubernetes method with unreadable token file",
			cfg: Config{
				AuthMethod:                 AuthMethodKubernetes,
				K8sServiceAccountTokenPath: filepath.Join(t.TempDir(), "missing"),
			},
			wantErrIn: "service account token",
		},
		{
			name:      "default method without auth_url",
			cfg:       Config{},
			wantErrIn: "auth_url",
		},
		{
			name: "oidc method with token set",
			cfg: Config{
				AuthMethod:       AuthMethodOIDC,
				OIDCClientConfig: OIDCClientConfig{AuthURL: "http://auth"},
				Token:            "token",
			},
			wantErrIn: "`token` or `LAKEKEEPER_TOKEN` is set but auth_method is \"oidc\"",
		},
		{
			name: "default oidc method with k8s token path set",
			cfg: Config{
				OIDCClientConfig:           OIDCClientConfig{AuthURL: "http://auth"},
				K8sServiceAccountTokenPath: "/path/token",
			},
			wantErrIn: "`k8s_service_account_token_path` or `LAKEKEEPER_K8S_SERVICE_ACCOUNT_TOKEN_PATH` is set but auth_method is \"oidc\"",
		},
		{
			name: "token method with k8s token path set",
			cfg: Config{
				AuthMethod:                 AuthMethodToken,
				Token:                      "token",
				K8sServiceAccountTokenPath: "/path/token",
			},
			wantErrIn: "`k8s_service_account_token_path` or `LAKEKEEPER_K8S_SERVICE_ACCOUNT_TOKEN_PATH` is set but auth_method is \"token\"",
		},
		{
			name: "kubernetes method with token set",
			cfg: Config{
				AuthMethod: AuthMethodKubernetes,
				Token:      "token",
			},
			wantErrIn: "`token` or `LAKEKEEPER_TOKEN` is set but auth_method is \"kubernetes\"",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.cfg.BaseURL = "http://localhost"
			_, err := tt.cfg.NewLakekeeperClient(context.Background())
			if err == nil {
				t.Fatal("NewLakekeeperClient() error = nil, want error")
			}
			if !strings.Contains(err.Error(), tt.wantErrIn) {
				t.Fatalf("error = %q, want it to contain %q", err, tt.wantErrIn)
			}
		})
	}
}
