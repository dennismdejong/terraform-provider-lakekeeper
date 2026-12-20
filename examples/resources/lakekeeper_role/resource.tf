resource "lakekeeper_project" "awesome" {
  name = "awesome"
}

resource "lakekeeper_role" "editors" {
  project_id  = lakekeeper_project.awesome.id
  name        = "editors"
  description = "Here I can describe the role."
}

# Optionally manage the role's owning source system. Omit source_system to leave
# the server's current values alone.
resource "lakekeeper_role" "platform_admins" {
  project_id  = lakekeeper_project.awesome.id
  name        = "platform-admins"
  description = "Role owned by the OIDC source system."

  source_system = {
    provider_id = "oidc"
    source_id   = "platform-admins"
  }
}
