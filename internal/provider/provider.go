package provider

import (
	"context"
	"fmt"
	"os"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/provider/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/lakekeeper/terraform-provider-lakekeeper/internal/provider/api"
)

// Ensure LakekeeperProvider satisfies various provider interfaces.
var _ provider.Provider = &LakekeeperProvider{}

// LakekeeperProvider defines the provider implementation.
type LakekeeperProvider struct {
	// version is set to the provider version on release, "dev" when the
	// provider is built and ran locally, and "test" when running acceptance
	// testing.
	version string
}

// LakekeeperProviderModel describes the provider data model.
type LakekeeperProviderModel struct {
	Endpoint                   types.String `tfsdk:"endpoint"`
	AuthURL                    types.String `tfsdk:"auth_url"`
	ClientID                   types.String `tfsdk:"client_id"`
	ClientSecret               types.String `tfsdk:"client_secret"`
	Scopes                     types.List   `tfsdk:"scopes"`
	AuthMethod                 types.String `tfsdk:"auth_method"`
	Token                      types.String `tfsdk:"token"`
	K8sServiceAccountTokenPath types.String `tfsdk:"k8s_service_account_token_path"`
	CACertFile                 types.String `tfsdk:"cacert_file"`
	Insecure                   types.Bool   `tfsdk:"insecure"`
	InitialBootstrap           types.Bool   `tfsdk:"initial_bootstrap"`
}

type (
	LakekeeperClientOptionApplyFunc = func(api.Config) api.Config
	LakekeeperClientFactory         = func(ctx context.Context, configFuncs ...LakekeeperClientOptionApplyFunc) (*api.Client, error)
)

// Attributes passed into Datasources from the Provider
type LakekeeperDatasourceData struct {
	Client *api.Client
}

// Attributes passed into Resources from the Provider
type LakekeeperResourceData struct {
	Client              *api.Client
	NewLakekeeperClient LakekeeperClientFactory
}

func (p *LakekeeperProvider) Metadata(ctx context.Context, req provider.MetadataRequest, resp *provider.MetadataResponse) {
	resp.TypeName = "lakekeeper"
	resp.Version = p.version
}

func (p *LakekeeperProvider) Schema(ctx context.Context, req provider.SchemaRequest, resp *provider.SchemaResponse) {
	resp.Schema = schema.Schema{
		Attributes: map[string]schema.Attribute{
			"endpoint": schema.StringAttribute{
				MarkdownDescription: "Lakekeeper endpoint. This is the base URL of the Lakekeeper instance, e.g. `https://lakekeeper.example.com`. It can also be set using the `LAKEKEEPER_ENDPOINT` environment variable.",
				Optional:            true,
			},
			"auth_url": schema.StringAttribute{
				MarkdownDescription: "OIDC Token endpoint, used when `auth_method` is `oidc`. This is the URL of the OIDC authentication endpoint, e.g. `https://auth.example.com/oauth2/token`. It can also be set using the `LAKEKEEPER_AUTH_URL` environment variable.",
				Optional:            true,
			},
			"client_id": schema.StringAttribute{
				MarkdownDescription: "OIDC Client ID, used when `auth_method` is `oidc`. This is the client ID used to authenticate with the OIDC provider, e.g. `my-client-id`. It can also be set using the `LAKEKEEPER_CLIENT_ID` environment variable.",
				Optional:            true,
			},
			"client_secret": schema.StringAttribute{
				MarkdownDescription: "OIDC Client Secret, used when `auth_method` is `oidc`. This is the client secret used to authenticate with the OIDC provider, e.g. `my-client-secret`. It can also be set using the `LAKEKEEPER_CLIENT_SECRET` environment variable.",
				Optional:            true,
				Sensitive:           true,
			},
			"scopes": schema.ListAttribute{
				MarkdownDescription: "OIDC Scope, used when `auth_method` is `oidc`. This is the scopes used to request the OIDC token, default `" + `["lakekeeper"]` + "`.",
				Optional:            true,
				ElementType:         types.StringType,
			},
			"auth_method": schema.StringAttribute{
				MarkdownDescription: "Authentication method: `oidc` (default, OAuth 2.0 client credentials), `token` (static bearer token) or `kubernetes` (Kubernetes service account token). It can also be set using the `LAKEKEEPER_AUTH_METHOD` environment variable.",
				Optional:            true,
				Validators: []validator.String{
					stringvalidator.OneOf(api.AuthMethodOIDC, api.AuthMethodToken, api.AuthMethodKubernetes),
				},
			},
			"token": schema.StringAttribute{
				MarkdownDescription: "Static bearer token used when `auth_method` is `token`. It can also be set using the `LAKEKEEPER_TOKEN` environment variable; a value from the environment that does not match `auth_method` is ignored, while setting a non-empty value in the provider block with another auth method is rejected.",
				Optional:            true,
				Sensitive:           true,
			},
			"k8s_service_account_token_path": schema.StringAttribute{
				MarkdownDescription: "Path to the Kubernetes service account token file used when `auth_method` is `kubernetes`, defaulting to `/var/run/secrets/kubernetes.io/serviceaccount/token`. It can also be set using the `LAKEKEEPER_K8S_SERVICE_ACCOUNT_TOKEN_PATH` environment variable; a value from the environment that does not match `auth_method` is ignored, while setting a non-empty value in the provider block with another auth method is rejected.",
				Optional:            true,
			},
			"cacert_file": schema.StringAttribute{
				MarkdownDescription: "This is a file containing the ca cert to verify the lakekeeper instance. This is available for use when working with a locally-issued or self-signed certificate chain.",
				Optional:            true,
			},
			"insecure": schema.BoolAttribute{
				MarkdownDescription: "When set to true this disables SSL verification of the connection to the Lakekeeper instance.",
				Optional:            true,
			},
			"initial_bootstrap": schema.BoolAttribute{
				MarkdownDescription: "When set to true, the provider will try to bootstrap the server first. default: `true`.",
				Optional:            true,
			},
		},
	}
}

func (p *LakekeeperProvider) Configure(ctx context.Context, req provider.ConfigureRequest, resp *provider.ConfigureResponse) {
	var config LakekeeperProviderModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Configuration values are now available.
	if config.Endpoint.IsUnknown() {
		resp.Diagnostics.AddAttributeError(
			path.Root("endpoint"),
			"Unknown Lakekeeper Base URL",
			"The provider cannot create the Lakekeeper API client as there is an unknown configuration value for the Lakekeeper Base URL. "+
				"Either apply the source of the value first, set the token attribute value statically in the configuration, or use the LAKEKEEPER_ENDPOINT environment variable.",
		)
	}

	if config.AuthURL.IsUnknown() {
		resp.Diagnostics.AddAttributeError(
			path.Root("auth_url"),
			"Unknown OIDC authenticate URL",
			"The provider cannot create the Lakekeeper API client as there is an unknown configuration value for the OIDC authenticate endpoint. "+
				"Either apply the source of the value first, set the auth_url attribute value statically in the configuration, or use the LAKEKEEPER_AUTH_URL environment variable.",
		)
	}

	if config.ClientID.IsUnknown() {
		resp.Diagnostics.AddAttributeError(
			path.Root("client_id"),
			"Unknown OIDC authenticate endpoint",
			"The provider cannot create the Lakekeeper API client as there is an unknown configuration value for the OIDC authenticate endpoint. "+
				"Either apply the source of the value first, set the client_id attribute value statically in the configuration, or use the LAKEKEEPER_CLIENT_ID environment variable.",
		)
	}

	if config.ClientSecret.IsUnknown() {
		resp.Diagnostics.AddAttributeError(
			path.Root("client_secret"),
			"Unknown OIDC authenticate endpoint",
			"The provider cannot create the Lakekeeper API client as there is an unknown configuration value for the OIDC authenticate endpoint. "+
				"Either apply the source of the value first, set the client_secret attribute value statically in the configuration, or use the LAKEKEEPER_CLIENT_SECRET environment variable.",
		)
	}

	if config.Scopes.IsUnknown() {
		resp.Diagnostics.AddAttributeError(
			path.Root("scope"),
			"Unknown OIDC authenticate endpoint",
			"The provider cannot create the Lakekeeper API client as there is an unknown configuration value for the OIDC authenticate endpoint. "+
				"Either apply the source of the value first, set the scope attribute value statically in the configuration.",
		)
	}

	if config.AuthMethod.IsUnknown() {
		resp.Diagnostics.AddAttributeError(
			path.Root("auth_method"),
			"Unknown authentication method",
			"The provider cannot create the Lakekeeper API client as there is an unknown configuration value for the authentication method. "+
				"Either apply the source of the value first, set the auth_method attribute value statically in the configuration, or use the LAKEKEEPER_AUTH_METHOD environment variable.",
		)
	}

	if config.Token.IsUnknown() {
		resp.Diagnostics.AddAttributeError(
			path.Root("token"),
			"Unknown bearer token",
			"The provider cannot create the Lakekeeper API client as there is an unknown configuration value for the bearer token. "+
				"Either apply the source of the value first, set the token attribute value statically in the configuration, or use the LAKEKEEPER_TOKEN environment variable.",
		)
	}

	if config.K8sServiceAccountTokenPath.IsUnknown() {
		resp.Diagnostics.AddAttributeError(
			path.Root("k8s_service_account_token_path"),
			"Unknown Kubernetes service account token path",
			"The provider cannot create the Lakekeeper API client as there is an unknown configuration value for the Kubernetes service account token path. "+
				"Either apply the source of the value first, set the k8s_service_account_token_path attribute value statically in the configuration, or use the LAKEKEEPER_K8S_SERVICE_ACCOUNT_TOKEN_PATH environment variable.",
		)
	}

	if resp.Diagnostics.HasError() {
		return
	}

	evaluatedConfig, diags := providerConfig(ctx, config)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	clientFactory := newLakekeeperClient(evaluatedConfig, req.TerraformVersion, p.version)
	lakekeeperClient, err := clientFactory(ctx)
	if err != nil {
		resp.Diagnostics.AddError("Failed to create Lakekeeper Client from provider configuration", err.Error())
		return
	}

	// Attach the client to the response so that it will be available for the Data Sources and Resources
	resp.DataSourceData = &LakekeeperDatasourceData{
		Client: lakekeeperClient,
	}
	resp.ResourceData = &LakekeeperResourceData{
		Client:              lakekeeperClient,
		NewLakekeeperClient: clientFactory,
	}
}

// providerConfig builds the API client configuration from the provider block,
// with environment variables as defaults for unset attributes.
func providerConfig(ctx context.Context, config LakekeeperProviderModel) (api.Config, diag.Diagnostics) {
	var diags diag.Diagnostics
	evaluatedConfig := api.Config{
		BaseURL:                    os.Getenv("LAKEKEEPER_ENDPOINT"),
		AuthMethod:                 os.Getenv("LAKEKEEPER_AUTH_METHOD"),
		Token:                      os.Getenv("LAKEKEEPER_TOKEN"),
		K8sServiceAccountTokenPath: os.Getenv("LAKEKEEPER_K8S_SERVICE_ACCOUNT_TOKEN_PATH"),
		OIDCClientConfig: api.OIDCClientConfig{
			AuthURL:      os.Getenv("LAKEKEEPER_AUTH_URL"),
			ClientID:     os.Getenv("LAKEKEEPER_CLIENT_ID"),
			ClientSecret: os.Getenv("LAKEKEEPER_CLIENT_SECRET"),
			Scopes:       []string{"lakekeeper"},
		},
		InitialBootstrap: true,
	}
	if evaluatedConfig.AuthMethod == "" {
		evaluatedConfig.AuthMethod = api.AuthMethodOIDC
	}

	if !config.Endpoint.IsNull() && !config.Endpoint.IsUnknown() {
		evaluatedConfig.BaseURL = config.Endpoint.ValueString()
	}

	if !config.AuthURL.IsNull() && !config.AuthURL.IsUnknown() {
		evaluatedConfig.AuthURL = config.AuthURL.ValueString()
	}

	if !config.ClientID.IsNull() && !config.ClientID.IsUnknown() {
		evaluatedConfig.ClientID = config.ClientID.ValueString()
	}

	if !config.ClientSecret.IsNull() && !config.ClientSecret.IsUnknown() {
		evaluatedConfig.ClientSecret = config.ClientSecret.ValueString()
	}

	if !config.Scopes.IsNull() && !config.Scopes.IsUnknown() {
		diags.Append(config.Scopes.ElementsAs(ctx, &evaluatedConfig.Scopes, false)...)
		if diags.HasError() {
			return evaluatedConfig, diags
		}
	}

	if !config.AuthMethod.IsNull() && !config.AuthMethod.IsUnknown() {
		evaluatedConfig.AuthMethod = config.AuthMethod.ValueString()
	}

	if !config.Token.IsNull() && !config.Token.IsUnknown() && config.Token.ValueString() != "" {
		evaluatedConfig.Token = config.Token.ValueString()
	}

	if !config.K8sServiceAccountTokenPath.IsNull() && !config.K8sServiceAccountTokenPath.IsUnknown() && config.K8sServiceAccountTokenPath.ValueString() != "" {
		evaluatedConfig.K8sServiceAccountTokenPath = config.K8sServiceAccountTokenPath.ValueString()
	}

	if !config.CACertFile.IsNull() && !config.CACertFile.IsUnknown() {
		evaluatedConfig.CACertFile = config.CACertFile.ValueString()
	}

	if !config.Insecure.IsNull() && !config.Insecure.IsUnknown() {
		evaluatedConfig.Insecure = config.Insecure.ValueBool()
	}

	if !config.InitialBootstrap.IsNull() && !config.InitialBootstrap.IsUnknown() {
		evaluatedConfig.InitialBootstrap = config.InitialBootstrap.ValueBool()
	}

	// Reject credentials from the provider block that do not match auth_method.
	// Environment variables are ignored instead: they may be shared with other
	// tools, and an OIDC setup must keep working when LAKEKEEPER_TOKEN or
	// LAKEKEEPER_K8S_SERVICE_ACCOUNT_TOKEN_PATH is still exported.
	if !config.Token.IsNull() && !config.Token.IsUnknown() && config.Token.ValueString() != "" && evaluatedConfig.AuthMethod != api.AuthMethodToken {
		diags.AddAttributeError(
			path.Root("token"),
			"Token does not match auth_method",
			fmt.Sprintf("The provider block sets token but auth_method is %q. Set auth_method = %q or remove token. "+
				"Values from LAKEKEEPER_TOKEN that do not match auth_method are ignored.", evaluatedConfig.AuthMethod, api.AuthMethodToken),
		)
	}

	if !config.K8sServiceAccountTokenPath.IsNull() && !config.K8sServiceAccountTokenPath.IsUnknown() && config.K8sServiceAccountTokenPath.ValueString() != "" && evaluatedConfig.AuthMethod != api.AuthMethodKubernetes {
		diags.AddAttributeError(
			path.Root("k8s_service_account_token_path"),
			"Kubernetes token path does not match auth_method",
			fmt.Sprintf("The provider block sets k8s_service_account_token_path but auth_method is %q. Set auth_method = %q or remove k8s_service_account_token_path. "+
				"Values from LAKEKEEPER_K8S_SERVICE_ACCOUNT_TOKEN_PATH that do not match auth_method are ignored.", evaluatedConfig.AuthMethod, api.AuthMethodKubernetes),
		)
	}

	return evaluatedConfig, diags
}

func (p *LakekeeperProvider) Resources(ctx context.Context) []func() resource.Resource {
	return allResources
}

func (p *LakekeeperProvider) DataSources(ctx context.Context) []func() datasource.DataSource {
	return allDataSources
}

func New(version string) func() provider.Provider {
	return func() provider.Provider {
		return &LakekeeperProvider{
			version: version,
		}
	}
}

func newLakekeeperClient(config api.Config, tfVersion, providerVersion string) LakekeeperClientFactory {
	return func(ctx context.Context, configFuncs ...LakekeeperClientOptionApplyFunc) (*api.Client, error) {
		for _, f := range configFuncs {
			config = f(config)
		}

		// NOTE: there is no helper function for this available yet in the terraform-plugin-framework,
		//       see https://github.com/hashicorp/terraform-plugin-framework/issues/280
		config.UserAgent = fmt.Sprintf("Terraform/%s (+https://www.terraform.io) Terraform-Plugin-Framework terraform-provider-lakekeeper/%s", tfVersion, providerVersion)

		client, err := config.NewLakekeeperClient(ctx)
		if err != nil {
			return nil, fmt.Errorf("the provider failed to create a new Lakekeeper Client from the given configuration: %w", err)
		}

		return client, nil
	}
}
