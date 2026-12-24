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

func TestWarehouseQueueConfigRead404(t *testing.T) {
	t.Run("QueueNotFound 404 keeps state and reports error", func(t *testing.T) {
		client := listTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"error":{"code":404,"message":"queue not registered","type":"QueueNotFound"}}`))
		})
		r, state := warehouseQueueConfigResourceAndState(t, client)
		resp := resource.ReadResponse{State: state}
		r.Read(t.Context(), resource.ReadRequest{State: state}, &resp)
		if !resp.Diagnostics.HasError() {
			t.Fatal("Read succeeded although the server does not run the queue")
		}
		if resp.State.Raw.IsNull() {
			t.Fatal("Read dropped the resource from state on QueueNotFound")
		}
		var got warehouseQueueConfigResourceModel
		if diags := resp.State.Get(t.Context(), &got); diags.HasError() {
			t.Fatalf("state get diagnostics = %v", diags)
		}
		if got.ID.ValueString() != "w1" || got.WarehouseID.ValueString() != "w1" {
			t.Errorf("state = %+v, want the previous state", got)
		}
	})

	t.Run("warehouse missing 404 removes from state", func(t *testing.T) {
		client := listTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"error":{"code":404,"message":"warehouse not found","type":"WarehouseNotFound"}}`))
		})
		r, state := warehouseQueueConfigResourceAndState(t, client)
		resp := resource.ReadResponse{State: state}
		r.Read(t.Context(), resource.ReadRequest{State: state}, &resp)
		if resp.Diagnostics.HasError() {
			t.Fatalf("Read diagnostics = %v", resp.Diagnostics)
		}
		if !resp.State.Raw.IsNull() {
			t.Error("Read kept a resource whose parent warehouse is gone")
		}
	})

	t.Run("200 with stored config refreshes state", func(t *testing.T) {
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

	t.Run("200 with no stored config keeps heartbeat unset", func(t *testing.T) {
		client := listTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(`{"queue-config":{"queue-name":"soft_deletion"}}`))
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
		if got.ID.ValueString() != "w1" || !got.MaxSecondsSinceLastHeartbeat.IsNull() {
			t.Errorf("state = %+v, want id w1 and null heartbeat", got)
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
