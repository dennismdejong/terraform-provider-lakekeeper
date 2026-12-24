# Read hourly table and view count statistics for one warehouse.
data "lakekeeper_warehouse_statistics" "example" {
  warehouse_id = "a4653498-1dd9-4f12-a2e4-1cc7d4023226"
}
