# Destroying this resource only removes it from Terraform state; the warehouse
# keeps its tabular_purge task queue configuration on the server.
resource "lakekeeper_warehouse_tabular_purge_config" "example" {
  warehouse_id                     = "a4653498-1dd9-4f12-a2e4-1cc7d4023226"
  max_seconds_since_last_heartbeat = 60
}
