# List the warehouse's tasks in the tabular_purge queue that are running or failed.
data "lakekeeper_warehouse_tasks" "purge" {
  warehouse_id = "a4653498-1dd9-4f12-a2e4-1cc7d4023226"
  queue_name   = ["tabular_purge"]
  status       = ["RUNNING", "FAILED"]
}

# Task control (cancel, stop, run now) is out of scope for this provider; use the Lakekeeper API directly.
