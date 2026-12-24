# Find a table or view by name and output the UUIDs of the matches.
data "lakekeeper_tabular" "orders" {
  warehouse_id = "22222222-2222-4222-8222-222222222222"
  search       = "orders"
}

output "orders_tabular_ids" {
  value = [for tabular in data.lakekeeper_tabular.orders.tabulars : tabular.id]
}
