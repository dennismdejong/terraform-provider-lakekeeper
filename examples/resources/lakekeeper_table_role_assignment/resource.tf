resource "lakekeeper_table_role_assignment" "readers" {
  warehouse_id = "a4653498-1dd9-4f12-a2e4-1cc7d4023226"
  table_id     = "0e5ad4b6-07a1-4e3c-a5b0-6d0c5e1d5a11"
  role_id      = "cb6ee351-68ff-4299-87f2-876964f6d8dd"
  assignments  = ["select"]
}
