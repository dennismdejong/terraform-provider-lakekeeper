provider "lakekeeper" {
  endpoint    = "http://localhost:8181"
  auth_method = "kubernetes"

  # Optional: defaults to the projected service account token path below.
  k8s_service_account_token_path = "/var/run/secrets/kubernetes.io/serviceaccount/token"
}
