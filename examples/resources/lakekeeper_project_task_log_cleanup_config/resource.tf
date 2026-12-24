# Destroying this resource only removes it from Terraform state; the project
# keeps its task_log_cleanup task queue configuration on the server.
resource "lakekeeper_project_task_log_cleanup_config" "example" {
  project_id                       = "891d18c8-1da4-471e-89f1-6e43eb4dcb38"
  max_seconds_since_last_heartbeat = 60
  cleanup_period                   = "P1D"
  retention_period                 = "P90D"
}
