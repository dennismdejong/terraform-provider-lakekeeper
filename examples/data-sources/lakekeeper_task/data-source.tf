# Read one warehouse task's details, attempts and task data.
data "lakekeeper_task" "this" {
  warehouse_id = "a4653498-1dd9-4f12-a2e4-1cc7d4023226"
  task_id      = "0e5a9b5c-6c9c-4f0b-9c5e-1f0f4b4d3a11"
}

# Task control (cancel, stop, run now) is out of scope for this provider; use the Lakekeeper API directly.
