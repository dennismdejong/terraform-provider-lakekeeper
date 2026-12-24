package provider

import (
	"strings"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/lakekeeper/terraform-provider-lakekeeper/internal/provider/api"
)

func TestTaskFilterFromModel(t *testing.T) {
	filter, err := taskFilterFromModel(
		[]types.String{types.StringValue(api.TaskStatusSuccess), types.StringValue(api.TaskStatusFailed)},
		[]types.String{types.StringValue(api.QueueTabularPurge)},
		types.StringValue("2026-01-02T03:04:05Z"),
		types.StringValue("2026-01-03T03:04:05Z"),
		types.StringValue("parent"),
	)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{api.TaskStatusSuccess, api.TaskStatusFailed}; len(filter.Status) != 2 || filter.Status[0] != want[0] || filter.Status[1] != want[1] {
		t.Errorf("status = %v, want %v", filter.Status, want)
	}
	if len(filter.QueueNames) != 1 || filter.QueueNames[0] != api.QueueTabularPurge {
		t.Errorf("queue names = %v, want [%s]", filter.QueueNames, api.QueueTabularPurge)
	}
	if filter.CreatedAfter == nil || !filter.CreatedAfter.Equal(time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)) {
		t.Errorf("created after = %v", filter.CreatedAfter)
	}
	if filter.CreatedAfter != nil && filter.CreatedAfter.Location() != time.UTC {
		t.Errorf("created after location = %v, want UTC", filter.CreatedAfter.Location())
	}
	if filter.CreatedBefore == nil || !filter.CreatedBefore.Equal(time.Date(2026, 1, 3, 3, 4, 5, 0, time.UTC)) {
		t.Errorf("created before = %v", filter.CreatedBefore)
	}
	if filter.ParentTaskID == nil || *filter.ParentTaskID != "parent" {
		t.Errorf("parent task id = %v", filter.ParentTaskID)
	}

	empty, err := taskFilterFromModel(nil, nil, types.StringNull(), types.StringNull(), types.StringNull())
	if err != nil {
		t.Fatal(err)
	}
	if len(empty.Status) != 0 || len(empty.QueueNames) != 0 || empty.CreatedAfter != nil || empty.CreatedBefore != nil || empty.ParentTaskID != nil {
		t.Errorf("null filter = %+v, want zero values", empty)
	}

	if _, err := taskFilterFromModel([]types.String{types.StringValue("DONE")}, nil, types.StringNull(), types.StringNull(), types.StringNull()); err == nil {
		t.Error("expected an error for an invalid status")
	} else if !strings.Contains(err.Error(), "invalid status") {
		t.Errorf("error = %q, want invalid status", err)
	}

	if _, err := taskFilterFromModel(nil, nil, types.StringValue("yesterday"), types.StringNull(), types.StringNull()); err == nil {
		t.Error("expected an error for an invalid created_after")
	} else if !strings.Contains(err.Error(), "invalid created_after") {
		t.Errorf("error = %q, want invalid created_after", err)
	}

	if _, err := taskFilterFromModel(nil, nil, types.StringNull(), types.StringValue("yesterday"), types.StringNull()); err == nil {
		t.Error("expected an error for an invalid created_before")
	} else if !strings.Contains(err.Error(), "invalid created_before") {
		t.Errorf("error = %q, want invalid created_before", err)
	}
}

func TestTaskEntitiesFromModel(t *testing.T) {
	entities, err := taskEntitiesFromModel([]taskEntityFilterModel{
		{Type: types.StringValue(api.TaskEntityTypeTable), ID: types.StringValue("t1")},
		{Type: types.StringValue(api.TaskEntityTypeView), ID: types.StringValue("v1")},
		{Type: types.StringValue(api.TaskEntityTypeGenericTable), ID: types.StringValue("g1")},
		{Type: types.StringValue(api.TaskEntityTypeWarehouse), ID: types.StringNull()},
	})
	if err != nil {
		t.Fatal(err)
	}
	want := []api.TaskEntity{
		{Type: api.TaskEntityTypeTable, ID: "t1"},
		{Type: api.TaskEntityTypeView, ID: "v1"},
		{Type: api.TaskEntityTypeGenericTable, ID: "g1"},
		{Type: api.TaskEntityTypeWarehouse},
	}
	if len(entities) != len(want) {
		t.Fatalf("entities = %+v, want %+v", entities, want)
	}
	for i := range want {
		if entities[i] != want[i] {
			t.Errorf("entity %d = %+v, want %+v", i, entities[i], want[i])
		}
	}

	for _, tc := range []struct {
		name     string
		entities []taskEntityFilterModel
	}{
		{
			name: "warehouse with id",
			entities: []taskEntityFilterModel{
				{Type: types.StringValue(api.TaskEntityTypeWarehouse), ID: types.StringValue("w1")},
			},
		},
		{
			name: "table without id",
			entities: []taskEntityFilterModel{
				{Type: types.StringValue(api.TaskEntityTypeTable), ID: types.StringNull()},
			},
		},
		{
			name: "unknown type",
			entities: []taskEntityFilterModel{
				{Type: types.StringValue("unknown"), ID: types.StringValue("x")},
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := taskEntitiesFromModel(tc.entities); err == nil {
				t.Fatal("expected an error")
			}
		})
	}
}

func TestJSONObjectString(t *testing.T) {
	v, err := jsonObjectString(nil)
	if err != nil {
		t.Fatal(err)
	}
	if !v.IsNull() {
		t.Errorf("nil map = %v, want null", v)
	}

	v, err = jsonObjectString(map[string]any{"b": 2, "a": 1})
	if err != nil {
		t.Fatal(err)
	}
	if want := `{"a":1,"b":2}`; v.ValueString() != want {
		t.Errorf("value = %q, want %q", v.ValueString(), want)
	}
}
