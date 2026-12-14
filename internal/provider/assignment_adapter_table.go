package provider

import (
	"context"

	"github.com/lakekeeper/terraform-provider-lakekeeper/internal/provider/api"
)

// tableScopeAdapter is the scope adapter for Iceberg tables. It wraps the api
// client's table assignment methods and reads the warehouse from
// scope[warehouseIDAttributeName] and the table from scope[tableIDAttributeName].
type tableScopeAdapter struct{ client *api.Client }

func newTableScopeAdapter(client *api.Client) scopeAdapter {
	return tableScopeAdapter{client: client}
}

func (a tableScopeAdapter) ListGrants(ctx context.Context, scope assignmentScope) ([]assignmentGrant, error) {
	assignments, err := a.client.GetTableAssignments(ctx, scope[warehouseIDAttributeName], scope[tableIDAttributeName])
	if err != nil {
		return nil, err
	}
	return grantsFromAPI("table", assignments)
}

func (a tableScopeAdapter) ApplyGrants(ctx context.Context, scope assignmentScope, revokes, grants []assignmentGrant) error {
	return a.client.UpdateTableAssignments(ctx, scope[warehouseIDAttributeName], scope[tableIDAttributeName], grantsToAPI(grants), grantsToAPI(revokes))
}

// ScopeExists reports whether the table exists. Table IDs are scoped to a
// warehouse, and GetTableProtection answers a missing table with 404 under
// every authorization backend.
func (a tableScopeAdapter) ScopeExists(ctx context.Context, scope assignmentScope) (bool, error) {
	_, err := a.client.GetTableProtection(ctx, scope[warehouseIDAttributeName], scope[tableIDAttributeName])
	if api.IsNotFound(err) {
		return false, nil
	}
	return err == nil, err
}
