package api

import (
	"context"
	"slices"
)

// DeletedTabular is a soft-deleted table, view or generic table.
type DeletedTabular struct {
	ID             string
	Name           string
	Namespace      []string
	Type           string // TabularType* constant
	WarehouseID    string
	CreatedAt      string
	DeletedAt      string
	ExpirationDate string
}

// ListDeletedTabulars returns every soft-deleted tabular of a warehouse,
// following next-page-token to the end. A non-empty namespaceID restricts the
// listing to that namespace.
func (c *Client) ListDeletedTabulars(ctx context.Context, warehouseID, namespaceID string) ([]DeletedTabular, error) {
	return followPages("list deleted tabulars", func(token string) ([]DeletedTabular, string, error) {
		req := c.sdk.WarehouseAPI.ListDeletedTabulars(ctx, warehouseID)
		if namespaceID != "" {
			req = req.NamespaceId(namespaceID)
		}
		if token != "" {
			req = req.PageToken(token)
		}
		page, resp, err := req.Execute()
		if err != nil {
			return nil, "", wrapGenErr("list deleted tabulars", resp, err)
		}
		out := make([]DeletedTabular, 0, len(page.GetTabulars()))
		for _, t := range page.GetTabulars() {
			out = append(out, DeletedTabular{
				ID:             t.Id,
				Name:           t.Name,
				Namespace:      slices.Clone(t.Namespace),
				Type:           string(t.Typ),
				WarehouseID:    t.WarehouseId,
				CreatedAt:      formatTime(t.CreatedAt),
				DeletedAt:      formatTime(t.DeletedAt),
				ExpirationDate: formatTime(t.ExpirationDate),
			})
		}
		return out, page.GetNextPageToken(), nil
	})
}
