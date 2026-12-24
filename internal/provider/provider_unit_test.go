package provider

import (
	"context"
	"reflect"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/provider/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/lakekeeper/terraform-provider-lakekeeper/internal/provider/api"
)

func emptyProviderModel() LakekeeperProviderModel {
	return LakekeeperProviderModel{
		Endpoint:                   types.StringNull(),
		AuthURL:                    types.StringNull(),
		ClientID:                   types.StringNull(),
		ClientSecret:               types.StringNull(),
		Scopes:                     types.ListNull(types.StringType),
		AuthMethod:                 types.StringNull(),
		Token:                      types.StringNull(),
		K8sServiceAccountTokenPath: types.StringNull(),
		CACertFile:                 types.StringNull(),
		Insecure:                   types.BoolNull(),
		InitialBootstrap:           types.BoolNull(),
	}
}

func clearProviderEnv(t *testing.T) {
	t.Helper()
	for _, name := range []string{
		"LAKEKEEPER_ENDPOINT",
		"LAKEKEEPER_AUTH_URL",
		"LAKEKEEPER_CLIENT_ID",
		"LAKEKEEPER_CLIENT_SECRET",
		"LAKEKEEPER_AUTH_METHOD",
		"LAKEKEEPER_TOKEN",
		"LAKEKEEPER_K8S_SERVICE_ACCOUNT_TOKEN_PATH",
	} {
		t.Setenv(name, "")
	}
}

func TestProviderConfigDefaults(t *testing.T) {
	clearProviderEnv(t)

	cfg, diags := providerConfig(context.Background(), emptyProviderModel())
	if diags.HasError() {
		t.Fatalf("providerConfig() diagnostics: %v", diags)
	}
	if cfg.AuthMethod != api.AuthMethodOIDC {
		t.Errorf("AuthMethod = %q, want %q", cfg.AuthMethod, api.AuthMethodOIDC)
	}
	if cfg.Token != "" || cfg.K8sServiceAccountTokenPath != "" {
		t.Errorf("Token = %q, K8sServiceAccountTokenPath = %q, want both empty", cfg.Token, cfg.K8sServiceAccountTokenPath)
	}
	if !reflect.DeepEqual(cfg.Scopes, []string{"lakekeeper"}) {
		t.Errorf("Scopes = %v, want [lakekeeper]", cfg.Scopes)
	}
	if !cfg.InitialBootstrap {
		t.Error("InitialBootstrap = false, want true")
	}
}

func TestProviderConfigAuthMethodAttributesOverrideEnv(t *testing.T) {
	clearProviderEnv(t)
	t.Setenv("LAKEKEEPER_ENDPOINT", "http://env")
	t.Setenv("LAKEKEEPER_AUTH_METHOD", api.AuthMethodOIDC)
	t.Setenv("LAKEKEEPER_TOKEN", "env-token")

	model := emptyProviderModel()
	model.Endpoint = types.StringValue("http://attr")
	model.AuthMethod = types.StringValue(api.AuthMethodToken)
	model.Token = types.StringValue("attr-token")

	cfg, diags := providerConfig(context.Background(), model)
	if diags.HasError() {
		t.Fatalf("providerConfig() diagnostics: %v", diags)
	}
	if cfg.BaseURL != "http://attr" {
		t.Errorf("BaseURL = %q, want http://attr", cfg.BaseURL)
	}
	if cfg.AuthMethod != api.AuthMethodToken {
		t.Errorf("AuthMethod = %q, want %q", cfg.AuthMethod, api.AuthMethodToken)
	}
	if cfg.Token != "attr-token" {
		t.Errorf("Token = %q, want attr-token", cfg.Token)
	}
}

func TestProviderConfigAuthMethodFromEnv(t *testing.T) {
	clearProviderEnv(t)
	t.Setenv("LAKEKEEPER_AUTH_METHOD", api.AuthMethodToken)
	t.Setenv("LAKEKEEPER_TOKEN", "env-token")

	cfg, diags := providerConfig(context.Background(), emptyProviderModel())
	if diags.HasError() {
		t.Fatalf("providerConfig() diagnostics: %v", diags)
	}
	if cfg.AuthMethod != api.AuthMethodToken {
		t.Errorf("AuthMethod = %q, want %q", cfg.AuthMethod, api.AuthMethodToken)
	}
	if cfg.Token != "env-token" {
		t.Errorf("Token = %q, want env-token", cfg.Token)
	}
}

func TestProviderConfigKubernetesPathFromEnv(t *testing.T) {
	clearProviderEnv(t)
	t.Setenv("LAKEKEEPER_AUTH_METHOD", api.AuthMethodKubernetes)
	t.Setenv("LAKEKEEPER_K8S_SERVICE_ACCOUNT_TOKEN_PATH", "/env/token")

	cfg, diags := providerConfig(context.Background(), emptyProviderModel())
	if diags.HasError() {
		t.Fatalf("providerConfig() diagnostics: %v", diags)
	}
	if cfg.AuthMethod != api.AuthMethodKubernetes {
		t.Errorf("AuthMethod = %q, want %q", cfg.AuthMethod, api.AuthMethodKubernetes)
	}
	if cfg.K8sServiceAccountTokenPath != "/env/token" {
		t.Errorf("K8sServiceAccountTokenPath = %q, want /env/token", cfg.K8sServiceAccountTokenPath)
	}
}

func TestProviderConfigIgnoresUnusedEnvAuthSettings(t *testing.T) {
	clearProviderEnv(t)
	t.Setenv("LAKEKEEPER_TOKEN", "env-token")
	t.Setenv("LAKEKEEPER_K8S_SERVICE_ACCOUNT_TOKEN_PATH", "/env/token")

	model := emptyProviderModel()
	model.AuthMethod = types.StringValue(api.AuthMethodOIDC)
	model.AuthURL = types.StringValue("http://auth")

	cfg, diags := providerConfig(context.Background(), model)
	if diags.HasError() {
		t.Fatalf("providerConfig() diagnostics: %v", diags)
	}
	if cfg.AuthMethod != api.AuthMethodOIDC {
		t.Errorf("AuthMethod = %q, want %q", cfg.AuthMethod, api.AuthMethodOIDC)
	}
}

func TestProviderConfigRejectsProviderBlockAuthMethodConflicts(t *testing.T) {
	tests := []struct {
		name        string
		model       func() LakekeeperProviderModel
		wantSummary string
	}{
		{
			name: "token with default oidc method",
			model: func() LakekeeperProviderModel {
				model := emptyProviderModel()
				model.Token = types.StringValue("token")
				return model
			},
			wantSummary: "Token does not match auth_method",
		},
		{
			name: "token with oidc method",
			model: func() LakekeeperProviderModel {
				model := emptyProviderModel()
				model.AuthMethod = types.StringValue(api.AuthMethodOIDC)
				model.Token = types.StringValue("token")
				return model
			},
			wantSummary: "Token does not match auth_method",
		},
		{
			name: "kubernetes path with token method",
			model: func() LakekeeperProviderModel {
				model := emptyProviderModel()
				model.AuthMethod = types.StringValue(api.AuthMethodToken)
				model.Token = types.StringValue("token")
				model.K8sServiceAccountTokenPath = types.StringValue("/path/token")
				return model
			},
			wantSummary: "Kubernetes token path does not match auth_method",
		},
		{
			name: "token with kubernetes method",
			model: func() LakekeeperProviderModel {
				model := emptyProviderModel()
				model.AuthMethod = types.StringValue(api.AuthMethodKubernetes)
				model.Token = types.StringValue("token")
				model.K8sServiceAccountTokenPath = types.StringValue("/path/token")
				return model
			},
			wantSummary: "Token does not match auth_method",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			clearProviderEnv(t)
			_, diags := providerConfig(context.Background(), tt.model())
			if !diags.HasError() {
				t.Fatal("providerConfig() diagnostics = nil, want an error")
			}
			if got := diags.Errors()[0].Summary(); got != tt.wantSummary {
				t.Errorf("error summary = %q, want %q", got, tt.wantSummary)
			}
		})
	}
}

func TestProviderConfigIgnoresEmptyProviderBlockAuthMethodValues(t *testing.T) {
	tests := []struct {
		name  string
		model func() LakekeeperProviderModel
	}{
		{
			name: "empty token with oidc method",
			model: func() LakekeeperProviderModel {
				model := emptyProviderModel()
				model.AuthMethod = types.StringValue(api.AuthMethodOIDC)
				model.Token = types.StringValue("")
				return model
			},
		},
		{
			name: "empty token with kubernetes method",
			model: func() LakekeeperProviderModel {
				model := emptyProviderModel()
				model.AuthMethod = types.StringValue(api.AuthMethodKubernetes)
				model.Token = types.StringValue("")
				return model
			},
		},
		{
			name: "empty kubernetes path with oidc method",
			model: func() LakekeeperProviderModel {
				model := emptyProviderModel()
				model.AuthMethod = types.StringValue(api.AuthMethodOIDC)
				model.K8sServiceAccountTokenPath = types.StringValue("")
				return model
			},
		},
		{
			name: "empty kubernetes path with token method",
			model: func() LakekeeperProviderModel {
				model := emptyProviderModel()
				model.AuthMethod = types.StringValue(api.AuthMethodToken)
				model.Token = types.StringValue("token")
				model.K8sServiceAccountTokenPath = types.StringValue("")
				return model
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			clearProviderEnv(t)
			_, diags := providerConfig(context.Background(), tt.model())
			if diags.HasError() {
				t.Fatalf("providerConfig() diagnostics = %v, want none", diags)
			}
		})
	}
}

func TestProviderConfigEmptyProviderBlockValuesDoNotOverrideEnv(t *testing.T) {
	t.Run("empty token keeps env token", func(t *testing.T) {
		clearProviderEnv(t)
		t.Setenv("LAKEKEEPER_AUTH_METHOD", api.AuthMethodToken)
		t.Setenv("LAKEKEEPER_TOKEN", "env-token")

		model := emptyProviderModel()
		model.AuthMethod = types.StringValue(api.AuthMethodToken)
		model.Token = types.StringValue("")

		cfg, diags := providerConfig(context.Background(), model)
		if diags.HasError() {
			t.Fatalf("providerConfig() diagnostics = %v, want none", diags)
		}
		if cfg.Token != "env-token" {
			t.Errorf("Token = %q, want env-token", cfg.Token)
		}
	})

	t.Run("empty kubernetes path keeps env path", func(t *testing.T) {
		clearProviderEnv(t)
		t.Setenv("LAKEKEEPER_AUTH_METHOD", api.AuthMethodKubernetes)
		t.Setenv("LAKEKEEPER_K8S_SERVICE_ACCOUNT_TOKEN_PATH", "/env/token")

		model := emptyProviderModel()
		model.AuthMethod = types.StringValue(api.AuthMethodKubernetes)
		model.K8sServiceAccountTokenPath = types.StringValue("")

		cfg, diags := providerConfig(context.Background(), model)
		if diags.HasError() {
			t.Fatalf("providerConfig() diagnostics = %v, want none", diags)
		}
		if cfg.K8sServiceAccountTokenPath != "/env/token" {
			t.Errorf("K8sServiceAccountTokenPath = %q, want /env/token", cfg.K8sServiceAccountTokenPath)
		}
	})
}

func TestProviderSchemaAuthMethodValidator(t *testing.T) {
	resp := &provider.SchemaResponse{}
	(&LakekeeperProvider{}).Schema(context.Background(), provider.SchemaRequest{}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("Schema() diagnostics: %v", resp.Diagnostics)
	}

	attr, ok := resp.Schema.Attributes["auth_method"].(schema.StringAttribute)
	if !ok {
		t.Fatalf("auth_method attribute = %T, want schema.StringAttribute", resp.Schema.Attributes["auth_method"])
	}
	if !attr.Optional {
		t.Error("auth_method must be optional")
	}
	if len(attr.Validators) == 0 {
		t.Fatal("auth_method has no validators")
	}

	for _, value := range []string{api.AuthMethodOIDC, api.AuthMethodToken, api.AuthMethodKubernetes, "bogus"} {
		t.Run(value, func(t *testing.T) {
			vresp := validator.StringResponse{}
			for _, v := range attr.Validators {
				v.ValidateString(context.Background(), validator.StringRequest{
					Path:        path.Root("auth_method"),
					ConfigValue: types.StringValue(value),
				}, &vresp)
			}
			wantError := value == "bogus"
			if got := vresp.Diagnostics.HasError(); got != wantError {
				t.Errorf("HasError() = %v, want %v (diagnostics: %v)", got, wantError, vresp.Diagnostics)
			}
		})
	}
}
