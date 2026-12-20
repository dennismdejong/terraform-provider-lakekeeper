# Direct parent roles of a role.
data "lakekeeper_role_member_of" "direct" {
  project_id = "f892e96c-1070-45ba-a7b9-3319aaa3532e"
  role_id    = "7eec657a-9f86-4b64-b4f0-7e05e62e3c36"
}

# Direct and transitive parent roles (requires catalog-managed role assignments).
data "lakekeeper_role_member_of" "transitive" {
  project_id = "f892e96c-1070-45ba-a7b9-3319aaa3532e"
  role_id    = "7eec657a-9f86-4b64-b4f0-7e05e62e3c36"
  transitive = true
}
