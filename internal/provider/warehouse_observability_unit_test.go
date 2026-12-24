package provider

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/lakekeeper/terraform-provider-lakekeeper/internal/provider/api"
)

func TestDeletedTabularModelFromAPI(t *testing.T) {
	model, diags := deletedTabularModelFromAPI(context.Background(), api.DeletedTabular{
		ID:             "t1",
		Name:           "tbl",
		Namespace:      []string{"ns"},
		Type:           api.TabularTypeTable,
		WarehouseID:    "w1",
		CreatedAt:      "2026-01-02T03:04:05Z",
		DeletedAt:      "2026-01-02T03:05:05Z",
		ExpirationDate: "2026-01-02T04:05:05Z",
	})
	if diags.HasError() {
		t.Fatal(diags)
	}
	if model.ID.ValueString() != "t1" || model.Name.ValueString() != "tbl" ||
		model.Type.ValueString() != api.TabularTypeTable || model.WarehouseID.ValueString() != "w1" ||
		model.CreatedAt.ValueString() != "2026-01-02T03:04:05Z" ||
		model.DeletedAt.ValueString() != "2026-01-02T03:05:05Z" ||
		model.ExpirationDate.ValueString() != "2026-01-02T04:05:05Z" {
		t.Errorf("model = %+v", model)
	}
	if !model.PurgePending.Equal(types.BoolValue(true)) {
		t.Errorf("purge_pending = %v, want true", model.PurgePending)
	}
	var namespaces []string
	if diags := model.Namespace.ElementsAs(context.Background(), &namespaces, false); diags.HasError() {
		t.Fatal(diags)
	}
	if len(namespaces) != 1 || namespaces[0] != "ns" {
		t.Errorf("namespace = %v, want [ns]", namespaces)
	}
}

func TestWarehouseStatisticsModelFromAPI(t *testing.T) {
	model := warehouseStatisticsModelFromAPI(&api.WarehouseStatistics{
		WarehouseIdent: "wh",
		Stats: []api.WarehouseStatisticsEntry{
			{
				NumberOfTables: 2,
				NumberOfViews:  1,
				Timestamp:      "2026-01-02T04:00:00Z",
				UpdatedAt:      "2026-01-02T03:04:05Z",
			},
		},
	}, types.StringValue("w1"))
	if model.WarehouseID.ValueString() != "w1" || model.WarehouseIdent.ValueString() != "wh" {
		t.Errorf("model identifiers = %+v", model)
	}
	if len(model.Stats) != 1 {
		t.Fatalf("stats = %d, want 1", len(model.Stats))
	}
	entry := model.Stats[0]
	if entry.NumberOfTables.ValueInt64() != 2 || entry.NumberOfViews.ValueInt64() != 1 ||
		entry.Timestamp.ValueString() != "2026-01-02T04:00:00Z" ||
		entry.UpdatedAt.ValueString() != "2026-01-02T03:04:05Z" {
		t.Errorf("stats entry = %+v", entry)
	}
}
