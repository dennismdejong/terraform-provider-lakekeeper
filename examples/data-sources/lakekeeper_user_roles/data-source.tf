data "lakekeeper_user_roles" "john_doe" {
  project_id = "116d3ba8-1c38-4548-b39c-aaed6c325406"
  user_id    = "oidc~91d18c8-1da4-471e-89f1-6e43eb4dcb38"
}

data "lakekeeper_user_roles" "john_doe_effective" {
  project_id = "116d3ba8-1c38-4548-b39c-aaed6c325406"
  user_id    = "oidc~91d18c8-1da4-471e-89f1-6e43eb4dcb38"
  transitive = true
}
