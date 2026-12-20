# Make an existing user a direct member of a role, so the user inherits the role's grants.
resource "lakekeeper_role_member" "user" {
  project_id  = "f892e96c-1070-45ba-a7b9-3319aaa3532e"
  role_id     = "7eec657a-9f86-4b64-b4f0-7e05e62e3c36"
  member_type = "user"
  member_id   = "oidc~d223d88c-85b6-4859-b5c5-27f3825e47f6"
}

# Make another role a direct member of the role, so its members also inherit the role's grants.
resource "lakekeeper_role_member" "role" {
  project_id  = "f892e96c-1070-45ba-a7b9-3319aaa3532e"
  role_id     = "7eec657a-9f86-4b64-b4f0-7e05e62e3c36"
  member_type = "role"
  member_id   = "9d8fd24b-55a7-473f-ad7f-66d4b8e8d6ae"
}
