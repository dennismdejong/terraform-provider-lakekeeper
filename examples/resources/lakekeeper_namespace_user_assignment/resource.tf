resource "lakekeeper_namespace_user_assignment" "readers" {
  project_id   = lakekeeper_project.example.id
  namespace_id = lakekeeper_namespace.example.namespace_id
  user_id      = "oidc~91d18c8-1da4-471e-89f1-6e43eb4dcb38"
  assignments  = ["select"]
}
