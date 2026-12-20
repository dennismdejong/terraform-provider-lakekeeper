# Direct members of a role.
data "lakekeeper_role_members" "direct" {
  project_id = "f892e96c-1070-45ba-a7b9-3319aaa3532e"
  role_id    = "7eec657a-9f86-4b64-b4f0-7e05e62e3c36"
}

# Direct and inherited members (requires catalog-managed role assignments).
data "lakekeeper_role_members" "transitive" {
  project_id = "f892e96c-1070-45ba-a7b9-3319aaa3532e"
  role_id    = "7eec657a-9f86-4b64-b4f0-7e05e62e3c36"
  transitive = true
}

# Only user members of a role.
data "lakekeeper_role_members" "users" {
  project_id  = "f892e96c-1070-45ba-a7b9-3319aaa3532e"
  role_id     = "7eec657a-9f86-4b64-b4f0-7e05e62e3c36"
  member_type = "user"
}
