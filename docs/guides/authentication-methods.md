---
page_title: "Authentication Methods"
subcategory: ""
description: |-

---

# Authentication Methods

This guide explains how to configure authentication for the lakekeeper provider in Terraform.

The provider supports three authentication methods, selected with `auth_method`:

* `oidc` (default): OAuth 2.0 client credentials against an OpenID Connect identity provider.
* `token`: a static bearer token.
* `kubernetes`: the service account token of the pod running Terraform.

Existing configurations that only set `auth_url`, `client_id` and `client_secret` keep using `oidc`. `token` and `k8s_service_account_token_path` set to a non-empty value in the provider block are rejected when they do not match the selected method. Values from `LAKEKEEPER_TOKEN` and `LAKEKEEPER_K8S_SERVICE_ACCOUNT_TOKEN_PATH` that do not match `auth_method` are ignored, so an environment shared with an older configuration keeps working. The OIDC settings (`auth_url`, `client_id`, `client_secret`, `scopes`) are only used when `auth_method` is `oidc`.

## OIDC client credentials

No prerequisite beyond access to a Lakekeeper API endpoint and a configured OIDC client with:

* `client_id`
* `client_secret`
* Token URL (`auth_url`)
* Required scope(s), e.g., `lakekeeper`

### Example Provider Configuration

```terraform
provider "lakekeeper" {
  endpoint      = "<lakekeeper_base_url>"
  auth_method   = "oidc"
  auth_url      = "<token_endpoint>"
  client_id     = "<client_id>"
  client_secret = var.client_secret
  scopes        = ["lakekeeper"]
}

variable "client_secret" {
  type      = string
  sensitive = true
}
```

You can then set Terraform variables like:
- If a variable does not have any value set, you will be prompted by Terraform to provide the value.
- Use Terraform VAR environment variables: `TF_VAR_client_secret="<secret>" terraform plan`
- Use Terraform flags: `terraform plan -var="client_secret=<secret>"`
- Use Lakekeeper Terraform Provider environment variables: `LAKEKEEPER_CLIENT_SECRET="<secret>" terraform plan`

If you prefer to set up the provider with environment variables, you can use:
- `LAKEKEEPER_ENDPOINT`
- `LAKEKEEPER_AUTH_METHOD` (optional, defaults to `oidc`)
- `LAKEKEEPER_AUTH_URL`
- `LAKEKEEPER_CLIENT_ID`
- `LAKEKEEPER_CLIENT_SECRET`

### Authentication Flow

When you run Terraform commands, the provider:

1. Sends a `POST` request to the `auth_url` with the OIDC client credentials.
2. Retrieves an access token (JWT).
3. Uses the token to authenticate requests to the Lakekeeper API.

## Static bearer token

Use a static access token when you already have a token that Lakekeeper accepts, for example one issued by the OIDC identity provider Lakekeeper is configured with. The token is sent as-is in the `Authorization: Bearer` header; the provider does not refresh it, so a long-running operation fails once the token expires.

```terraform
provider "lakekeeper" {
  endpoint    = "http://localhost:8181"
  auth_method = "token"
  token       = var.lakekeeper_token
}

variable "lakekeeper_token" {
  type      = string
  sensitive = true
}
```

Or with environment variables:

- `LAKEKEEPER_ENDPOINT`
- `LAKEKEEPER_AUTH_METHOD=token`
- `LAKEKEEPER_TOKEN`

Lakekeeper must be configured to accept the token's issuer, audience and signature as described in the [Lakekeeper authentication guide](https://docs.lakekeeper.io/docs/latest/authentication/).

## Kubernetes service account

Use the Kubernetes service account token when Terraform runs inside a Kubernetes pod. By default the provider reads the token from the standard projected service account volume and re-reads it on every request, so kubelet's token rotation is picked up without restarting Terraform.

```terraform
provider "lakekeeper" {
  endpoint    = "http://localhost:8181"
  auth_method = "kubernetes"

  # Optional: defaults to the projected service account token path below.
  k8s_service_account_token_path = "/var/run/secrets/kubernetes.io/serviceaccount/token"
}
```

Or with environment variables:

- `LAKEKEEPER_ENDPOINT`
- `LAKEKEEPER_AUTH_METHOD=kubernetes`
- `LAKEKEEPER_K8S_SERVICE_ACCOUNT_TOKEN_PATH` (optional, defaults to `/var/run/secrets/kubernetes.io/serviceaccount/token`)

Lakekeeper must be configured to accept Kubernetes service account tokens: set `LAKEKEEPER__ENABLE_KUBERNETES_AUTHENTICATION=true` and allow Lakekeeper to create `TokenReview` resources by granting its service account the `system:auth-delegator` ClusterRole. The [Lakekeeper Kubernetes authentication guide](https://docs.lakekeeper.io/docs/latest/authentication/#kubernetes) explains the required configuration. The service account running Terraform is automatically provisioned as a Lakekeeper user on its first request; grant it the permissions it needs in Lakekeeper.

### Parameter Details

| Parameter                        | Environment Variable                         | Description                                                                                             | Default Value                                                        |
| -------------------------------- | -------------------------------------------- | ------------------------------------------------------------------------------------------------------- | -------------------------------------------------------------------- |
| `endpoint`                       | `LAKEKEEPER_ENDPOINT`                        | The URL of the Lakekeeper API                                                                           |                                                                      |
| `auth_method`                    | `LAKEKEEPER_AUTH_METHOD`                     | Authentication method: `oidc`, `token` or `kubernetes`                                                  | `oidc`                                                               |
| `auth_url`                       | `LAKEKEEPER_AUTH_URL`                        | The OIDC token endpoint, used with `auth_method = "oidc"` (typically includes /realms/<realm>/protocol/openid-connect/token for Keycloak) |                                       |
| `client_id`                      | `LAKEKEEPER_CLIENT_ID`                       | The OIDC client ID configured in your identity provider, used with `auth_method = "oidc"`               |                                                                      |
| `client_secret`                  | `LAKEKEEPER_CLIENT_SECRET`                   | The corresponding secret for the client, used with `auth_method = "oidc"`                               |                                                                      |
| `scopes`                         | —                                            | A list of scopes to request, used with `auth_method = "oidc"`                                           | `["lakekeeper"]`                                                     |
| `token`                          | `LAKEKEEPER_TOKEN`                           | The static bearer token, used with `auth_method = "token"`                                              |                                                                      |
| `k8s_service_account_token_path` | `LAKEKEEPER_K8S_SERVICE_ACCOUNT_TOKEN_PATH`  | Path to the Kubernetes service account token file, used with `auth_method = "kubernetes"`               | `/var/run/secrets/kubernetes.io/serviceaccount/token`                |
| `cacert_file`                    | —                                            | CA certificate file used to verify the Lakekeeper instance                                              |                                                                      |
| `insecure`                       | —                                            | Disable SSL verification of the connection to Lakekeeper                                                | `false`                                                              |
| `initial_bootstrap`              | —                                            | Try to bootstrap the server first                                                                       | `true`                                                               |

These are all environment variables the provider reads; `scopes`, `cacert_file`, `insecure` and `initial_bootstrap` can only be set in the provider block.

## Security Tips

- Never commit your client_secret or token to version control.
- Use environment variables or secret management tools to inject secrets securely.
- Consider using Terraform Cloud Environment Variables or a tool like HashiCorp Vault.
- Prefer `kubernetes` or short-lived tokens over a static token where possible, because a static token is not refreshed and cannot be revoked by the provider.
