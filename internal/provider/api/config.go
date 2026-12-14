package api

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net/http"
	"os"
	"time"

	managementv1 "github.com/lakekeeper/go-lakekeeper/pkg/apis/management/v1"
	lakekeeper "github.com/lakekeeper/go-lakekeeper/pkg/client"
	"github.com/lakekeeper/go-lakekeeper/pkg/core"
	"golang.org/x/oauth2"
	"golang.org/x/oauth2/clientcredentials"
)

// Authentication methods accepted by Config.AuthMethod.
const (
	AuthMethodOIDC       = "oidc"
	AuthMethodToken      = "token"
	AuthMethodKubernetes = "kubernetes"
)

type Config struct {
	BaseURL          string
	Insecure         bool
	CACertFile       string
	ClientTimeout    int
	UserAgent        string
	InitialBootstrap bool

	// AuthMethod selects how the client authenticates. An empty value means
	// AuthMethodOIDC.
	AuthMethod string
	// Token is the static bearer token used by AuthMethodToken.
	Token string
	// K8sServiceAccountTokenPath is the token file used by
	// AuthMethodKubernetes. Empty uses the SDK's default path.
	K8sServiceAccountTokenPath string

	OIDCClientConfig
}

type OIDCClientConfig struct {
	AuthURL      string
	ClientID     string
	ClientSecret string
	Scopes       []string
}

func (c *Config) NewLakekeeperClient(ctx context.Context) (*Client, error) {
	authSource, err := c.authSource()
	if err != nil {
		return nil, err
	}

	// Configure TLS/SSL
	tlsConfig := &tls.Config{}

	// If a CACertFile has been specified, use that for cert validation
	if c.CACertFile != "" {
		caCert, err := os.ReadFile(c.CACertFile)
		if err != nil {
			return nil, err
		}

		caCertPool := x509.NewCertPool()
		caCertPool.AppendCertsFromPEM(caCert)
		tlsConfig.RootCAs = caCertPool
	}

	// If configured as insecure, turn off SSL verification
	if c.Insecure {
		tlsConfig.InsecureSkipVerify = true
	}

	t := http.DefaultTransport.(*http.Transport).Clone()
	t.TLSClientConfig = tlsConfig
	t.MaxIdleConnsPerHost = 100

	opts := []lakekeeper.Option{
		lakekeeper.WithHTTPClient(
			&http.Client{
				Transport: t,
			},
		),
	}

	if c.InitialBootstrap {
		opts = append(opts, lakekeeper.WithInitialBootstrap(
			true, true, new(managementv1.USERTYPE_APPLICATION),
		))
	}

	if c.UserAgent != "" {
		opts = append(opts, lakekeeper.WithUserAgent(c.UserAgent))
	}

	client, err := lakekeeper.NewWithAuthSource(ctx, c.BaseURL, authSource, opts...)
	if err != nil {
		return nil, err
	}

	return &Client{sdk: client}, nil
}

func (c *Config) authSource() (core.AuthSource, error) {
	method := c.AuthMethod
	if method == "" {
		method = AuthMethodOIDC
	}
	switch method {
	case AuthMethodOIDC, AuthMethodToken, AuthMethodKubernetes:
	default:
		return nil, fmt.Errorf("unsupported auth_method %q: expected %q, %q or %q", method, AuthMethodOIDC, AuthMethodToken, AuthMethodKubernetes)
	}

	if method != AuthMethodToken && c.Token != "" {
		return nil, fmt.Errorf("`token` or `LAKEKEEPER_TOKEN` is set but auth_method is %q; set auth_method = %q or unset it", method, AuthMethodToken)
	}
	if method != AuthMethodKubernetes && c.K8sServiceAccountTokenPath != "" {
		return nil, fmt.Errorf("`k8s_service_account_token_path` or `LAKEKEEPER_K8S_SERVICE_ACCOUNT_TOKEN_PATH` is set but auth_method is %q; set auth_method = %q or unset it", method, AuthMethodKubernetes)
	}

	switch method {
	case AuthMethodOIDC:
		if c.AuthURL == "" {
			return nil, errors.New("no OIDC token endpoint configured, either set the `auth_url` provider argument or the `LAKEKEEPER_AUTH_URL` environment variable")
		}
		oauthConfig := &clientcredentials.Config{
			ClientID:     c.ClientID,
			ClientSecret: c.ClientSecret,
			TokenURL:     c.AuthURL,
			Scopes:       c.Scopes,
		}

		// configure context for OAuth client
		oauthCtx := context.Background()
		httpClient := &http.Client{Timeout: 2 * time.Second}
		oauthCtx = context.WithValue(oauthCtx, oauth2.HTTPClient, httpClient)

		return &core.TokenSourceAuthSource{
			TokenSource: oauthConfig.TokenSource(oauthCtx),
		}, nil
	case AuthMethodToken:
		if c.Token == "" {
			return nil, errors.New("no token configured for auth_method `token`, either set the `token` provider argument or the `LAKEKEEPER_TOKEN` environment variable")
		}
		return &core.AccessTokenAuthSource{Token: c.Token}, nil
	case AuthMethodKubernetes:
		source := &core.K8sServiceAccountAuthSource{}
		if c.K8sServiceAccountTokenPath != "" {
			path := c.K8sServiceAccountTokenPath
			source.ServiceAccountTokenPath = &path
		}
		return source, nil
	default:
		// The method was validated above.
		return nil, fmt.Errorf("unsupported auth_method %q", method)
	}
}
