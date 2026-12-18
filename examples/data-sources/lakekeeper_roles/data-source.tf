# List a project's roles, sorted by name and then role_id.
data "lakekeeper_roles" "example" {
  project_id = "f892e96c-1070-45ba-a7b9-3319aaa3532e"
}
