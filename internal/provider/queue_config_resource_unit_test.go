package provider

import (
	"context"
	"net/http"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/lakekeeper/terraform-provider-lakekeeper/internal/provider/api"
)

var testKind = warehouseQueueConfigKind{
	typeName:          "warehouse_soft_deletion_config",
	queueName:         api.QueueSoftDeletion,
	upstreamOperation: "set_task_queue_config_soft_deletion",
	get: func(ctx context.Context, client *api.Client, warehouseID string) (*api.WarehouseQueueConfig, error) {
		return client.GetSoftDeletionConfig(ctx, warehouseID)
	},
	set: func(ctx context.Context, client *api.Client, warehouseID string, cfg api.WarehouseQueueConfig) error {
		return client.SetSoftDeletionConfig(ctx, warehouseID, cfg)
	},
}

func TestWarehouseQueueConfigFromModel(t *testing.T) {
	got := warehouseQueueConfigFromModel(warehouseQueueConfigResourceModel{
		ID:                           types.StringValue("w1"),
		WarehouseID:                  types.StringValue("w1"),
		MaxSecondsSinceLastHeartbeat: types.Int64Null(),
	})
	if got.MaxSecondsSinceLastHeartbeat != nil {
		t.Errorf("unset heartbeat = %d, want nil", *got.MaxSecondsSinceLastHeartbeat)
	}

	got = warehouseQueueConfigFromModel(warehouseQueueConfigResourceModel{
		ID:                           types.StringValue("w1"),
		WarehouseID:                  types.StringValue("w1"),
		MaxSecondsSinceLastHeartbeat: types.Int64Value(60),
	})
	if got.MaxSecondsSinceLastHeartbeat == nil || *got.MaxSecondsSinceLastHeartbeat != 60 {
		t.Errorf("heartbeat = %v, want 60", got.MaxSecondsSinceLastHeartbeat)
	}
}

func TestWarehouseQueueConfigReadRemovesOn404(t *testing.T) {
	t.Run("404 removes from state", func(t *testing.T) {
		client := listTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"error":{"code":404,"message":"queue not configured","type":"QueueNotFound"}}`))
		})
		r, state := warehouseQueueConfigResourceAndState(t, client)
		resp := resource.ReadResponse{State: state}
		r.Read(t.Context(), resource.ReadRequest{State: state}, &resp)
		if resp.Diagnostics.HasError() {
			t.Fatalf("Read diagnostics = %v", resp.Diagnostics)
		}
		if !resp.State.Raw.IsNull() {
			t.Error("Read kept a resource the server reports as not configured")
		}
	})

	t.Run("200 refreshes state", func(t *testing.T) {
		client := listTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(`{"max-seconds-since-last-heartbeat":60,"queue-config":{"queue-name":"soft_deletion"}}`))
		})
		r, state := warehouseQueueConfigResourceAndState(t, client)
		resp := resource.ReadResponse{State: state}
		r.Read(t.Context(), resource.ReadRequest{State: state}, &resp)
		if resp.Diagnostics.HasError() {
			t.Fatalf("Read diagnostics = %v", resp.Diagnostics)
		}
		var got warehouseQueueConfigResourceModel
		if diags := resp.State.Get(t.Context(), &got); diags.HasError() {
			t.Fatalf("state get diagnostics = %v", diags)
		}
		if got.ID.ValueString() != "w1" || got.WarehouseID.ValueString() != "w1" || got.MaxSecondsSinceLastHeartbeat.ValueInt64() != 60 {
			t.Errorf("state = %+v", got)
		}
	})
}

func warehouseQueueConfigResourceAndState(t *testing.T, client *api.Client) (*warehouseQueueConfigResource, tfsdk.State) {
	t.Helper()
	res := newWarehouseQueueConfigResource(testKind).(*warehouseQueueConfigResource)
	res.client = client
	var schema resource.SchemaResponse
	res.Schema(t.Context(), resource.SchemaRequest{}, &schema)
	if schema.Diagnostics.HasError() {
		t.Fatalf("Schema diagnostics = %v", schema.Diagnostics)
	}
	state := tfsdk.State{Schema: schema.Schema}
	if diags := state.Set(t.Context(), warehouseQueueConfigResourceModel{
		ID:                           types.StringValue("w1"),
		WarehouseID:                  types.StringValue("w1"),
		MaxSecondsSinceLastHeartbeat: types.Int64Null(),
	}); diags.HasError() {
		t.Fatalf("state set diagnostics = %v", diags)
	}
	return res, state
}
