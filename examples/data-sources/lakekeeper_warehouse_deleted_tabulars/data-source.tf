# List soft-deleted tabulars in one warehouse.
data "lakekeeper_warehouse_deleted_tabulars" "example" {
  warehouse_id = "a4653498-1dd9-4f12-a2e4-1cc7d4023226"
}

# Undrop is out of scope for this provider; undrop tabulars directly through the Lakekeeper API.
