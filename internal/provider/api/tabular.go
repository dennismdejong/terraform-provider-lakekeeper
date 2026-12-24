package api

import (
	"context"
	"fmt"

	managementv1 "github.com/lakekeeper/go-lakekeeper/pkg/apis/management/v1"
)

// Tabular is a tabular (table, view or generic table) returned by the
// Management API's search endpoint.
type Tabular struct {
	ID        string
	Type      string
	Namespace []string
	Name      string
}

// SearchTabular searches a warehouse's tabulars. It returns only the best
// matches, so a tabular missing from them may still exist: list the namespace
// to prove that a name is absent. The results keep the server's order.
func (c *Client) SearchTabular(ctx context.Context, warehouseID, search string) ([]Tabular, error) {
	const op = "search tabular"
	r, resp, err := c.sdk.WarehouseAPI.SearchTabular(ctx, warehouseID).
		SearchTabularRequest(*managementv1.NewSearchTabularRequest(search)).Execute()
	if err != nil {
		return nil, wrapGenErr(op, resp, err)
	}
	tabulars := r.GetTabulars()
	items := make([]Tabular, 0, len(tabulars))
	for i := range tabulars {
		item, err := tabularFromSDK(op, tabulars[i])
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, nil
}

func tabularFromSDK(op string, s managementv1.SearchTabular) (Tabular, error) {
	id := s.GetTabularId()
	t := Tabular{
		Namespace: s.GetNamespaceName(),
		Name:      s.GetTabularName(),
	}
	switch {
	case id.TabularIdentUuidTable != nil:
		t.Type = TabularTypeTable
		t.ID = id.TabularIdentUuidTable.GetId()
	case id.TabularIdentUuidView != nil:
		t.Type = TabularTypeView
		t.ID = id.TabularIdentUuidView.GetId()
	case id.TabularIdentUuidGenericTable != nil:
		t.Type = TabularTypeGenericTable
		t.ID = id.TabularIdentUuidGenericTable.GetId()
	default:
		return Tabular{}, &Error{err: fmt.Errorf("%s: unknown tabular id type for %q", op, s.GetTabularName())}
	}
	return t, nil
}
