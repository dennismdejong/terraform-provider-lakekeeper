# List the tasks of one project. Project tasks carry no warehouse ID or entity.
data "lakekeeper_project_tasks" "cleanup" {
  project_id = "891d18c8-1da4-471e-89f1-6e43eb4dcb38"
  queue_name = ["task_log_cleanup"]
}

# Task control (cancel, stop, run now) is out of scope for this provider; use the Lakekeeper API directly.
