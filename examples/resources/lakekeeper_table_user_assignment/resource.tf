resource "lakekeeper_table_user_assignment" "readers" {
  warehouse_id = "a4653498-1dd9-4f12-a2e4-1cc7d4023226"
  table_id     = "0e5ad4b6-07a1-4e3c-a5b0-6d0c5e1d5a11"
  user_id      = "oidc~91d18c8-1da4-471e-89f1-6e43eb4dcb38"
  assignments  = ["select"]
}
