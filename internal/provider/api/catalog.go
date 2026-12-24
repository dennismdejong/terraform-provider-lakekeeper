package api

import (
	"context"
	"fmt"
	"net/url"
)

// TabularRef identifies a table or view in a catalog namespace.
type TabularRef struct {
	ID        string
	Namespace []string
	Name      string
}

// ListTables lists all tables in a namespace, following the listing's page
// tokens. The namespace must not be empty.
func (c *Client) ListTables(ctx context.Context, warehouseID string, namespace []string) ([]TabularRef, error) {
	return c.listTabulars(ctx, warehouseID, namespace, "tables")
}

// ListViews lists all views in a namespace, following the listing's page
// tokens. The namespace must not be empty.
func (c *Client) ListViews(ctx context.Context, warehouseID string, namespace []string) ([]TabularRef, error) {
	return c.listTabulars(ctx, warehouseID, namespace, "views")
}

func (c *Client) listTabulars(ctx context.Context, warehouseID string, namespace []string, kind string) ([]TabularRef, error) {
	op := "list " + kind
	if len(namespace) == 0 {
		return nil, fmt.Errorf("%s: namespace must not be empty", op)
	}
	encoded, err := EncodeNamespacePath(namespace)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", op, err)
	}
	path := "/namespaces/" + encoded + "/" + kind

	q := url.Values{}
	q.Set("returnUuids", "true")
	return followPages(op, func(token string) ([]TabularRef, string, error) {
		if token != "" {
			q.Set("pageToken", token)
		}
		var page struct {
			Identifiers []struct {
				Namespace []string `json:"namespace"`
				Name      string   `json:"name"`
			} `json:"identifiers"`
			TableUUIDs    []string `json:"table-uuids"`
			NextPageToken *string  `json:"next-page-token"`
		}
		if err := c.catalogGet(ctx, op, "", warehouseID, path, q, &page); err != nil {
			return nil, "", err
		}
		if len(page.TableUUIDs) != len(page.Identifiers) {
			return nil, "", &Error{err: fmt.Errorf("%s: catalog returned %d table UUIDs for %d identifiers", op, len(page.TableUUIDs), len(page.Identifiers))}
		}
		items := make([]TabularRef, 0, len(page.Identifiers))
		for i, ident := range page.Identifiers {
			items = append(items, TabularRef{
				ID:        page.TableUUIDs[i],
				Namespace: ident.Namespace,
				Name:      ident.Name,
			})
		}
		next := ""
		if page.NextPageToken != nil {
			next = *page.NextPageToken
		}
		return items, next, nil
	})
}
