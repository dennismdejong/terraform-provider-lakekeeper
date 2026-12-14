package provider

import (
	"context"

	"github.com/lakekeeper/terraform-provider-lakekeeper/internal/provider/api"
)

// viewScopeAdapter is the scope adapter for views. It wraps the api client's
// view assignment methods and reads the warehouse from
// scope[warehouseIDAttributeName] and the view from scope[viewIDAttributeName].
type viewScopeAdapter struct{ client *api.Client }

func newViewScopeAdapter(client *api.Client) scopeAdapter {
	return viewScopeAdapter{client: client}
}

func (a viewScopeAdapter) ListGrants(ctx context.Context, scope assignmentScope) ([]assignmentGrant, error) {
	assignments, err := a.client.GetViewAssignments(ctx, scope[warehouseIDAttributeName], scope[viewIDAttributeName])
	if err != nil {
		return nil, err
	}
	return grantsFromAPI("view", assignments)
}

func (a viewScopeAdapter) ApplyGrants(ctx context.Context, scope assignmentScope, revokes, grants []assignmentGrant) error {
	return a.client.UpdateViewAssignments(ctx, scope[warehouseIDAttributeName], scope[viewIDAttributeName], grantsToAPI(grants), grantsToAPI(revokes))
}

// ScopeExists reports whether the view exists. View IDs are scoped to a
// warehouse, and GetViewProtection answers a missing view with 404 under every
// authorization backend.
func (a viewScopeAdapter) ScopeExists(ctx context.Context, scope assignmentScope) (bool, error) {
	_, err := a.client.GetViewProtection(ctx, scope[warehouseIDAttributeName], scope[viewIDAttributeName])
	if api.IsNotFound(err) {
		return false, nil
	}
	return err == nil, err
}
