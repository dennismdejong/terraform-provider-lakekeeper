package api

import (
	"context"

	lakekeeper "github.com/lakekeeper/go-lakekeeper/pkg/client"
)

// WarehouseStatisticsEntry is one sample of a warehouse's usage statistics.
type WarehouseStatisticsEntry struct {
	NumberOfTables int64
	NumberOfViews  int64
	Timestamp      string
	UpdatedAt      string
}

// WarehouseStatistics is a warehouse's usage statistics.
type WarehouseStatistics struct {
	WarehouseIdent string
	Stats          []WarehouseStatisticsEntry
}

// GetWarehouseStatistics returns every statistics entry of a warehouse,
// following next-page-token to the end.
func (c *Client) GetWarehouseStatistics(ctx context.Context, warehouseID string) (*WarehouseStatistics, error) {
	ident := ""
	stats, err := followPages("get warehouse statistics", func(token string) ([]WarehouseStatisticsEntry, string, error) {
		page, err := c.sdk.Warehouses.Statistics(ctx, warehouseID, &lakekeeper.GetWarehouseStatisticsOptions{PageToken: token})
		if err != nil {
			return nil, "", wrapErr(err)
		}
		if ident == "" {
			ident = page.GetWarehouseIdent()
		}
		entries := make([]WarehouseStatisticsEntry, 0, len(page.GetStats()))
		for _, s := range page.GetStats() {
			entries = append(entries, WarehouseStatisticsEntry{
				NumberOfTables: s.NumberOfTables,
				NumberOfViews:  s.NumberOfViews,
				Timestamp:      formatTime(s.Timestamp),
				UpdatedAt:      formatTime(s.UpdatedAt),
			})
		}
		return entries, page.GetNextPageToken(), nil
	})
	if err != nil {
		return nil, err
	}
	return &WarehouseStatistics{WarehouseIdent: ident, Stats: stats}, nil
}
