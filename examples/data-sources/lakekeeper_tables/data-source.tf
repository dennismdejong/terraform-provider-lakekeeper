# List every table in a namespace.
data "lakekeeper_tables" "sales" {
  warehouse_id = "22222222-2222-4222-8222-222222222222"
  namespace    = "sales.bronze"
}

# Look up one table by its exact name and protect it.
data "lakekeeper_tables" "orders" {
  warehouse_id = "22222222-2222-4222-8222-222222222222"
  namespace    = "sales.bronze"
  name         = "orders"
}

resource "lakekeeper_table_protection" "orders" {
  warehouse_id = data.lakekeeper_tables.orders.warehouse_id
  table_id     = data.lakekeeper_tables.orders.table_id
  protected    = true
}
