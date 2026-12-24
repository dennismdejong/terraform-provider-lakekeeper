# Destroying this resource only removes it from Terraform state; the warehouse
# keeps its soft_deletion task queue configuration on the server.
resource "lakekeeper_warehouse_soft_deletion_config" "example" {
  warehouse_id                     = "a4653498-1dd9-4f12-a2e4-1cc7d4023226"
  max_seconds_since_last_heartbeat = 60
}
