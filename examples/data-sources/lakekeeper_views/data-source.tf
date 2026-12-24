# Every view in a nested namespace.
data "lakekeeper_views" "revenue" {
  warehouse_id = "a4653498-1dd9-4f12-a2e4-1cc7d4023226"
  namespace    = "analytics.revenue"
}

# Look one view up by exact name and protect it. The view itself is created
# with an Iceberg client; Terraform only reads its UUID.
data "lakekeeper_views" "revenue_daily" {
  warehouse_id = "a4653498-1dd9-4f12-a2e4-1cc7d4023226"
  namespace    = "analytics.revenue"
  name         = "daily_summary"
}

resource "lakekeeper_view_protection" "revenue_daily" {
  warehouse_id = data.lakekeeper_views.revenue_daily.warehouse_id
  view_id      = data.lakekeeper_views.revenue_daily.view_id
  protected    = true
}
