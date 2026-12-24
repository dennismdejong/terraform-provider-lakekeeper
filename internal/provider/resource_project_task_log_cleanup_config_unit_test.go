package provider

import (
	"net/http"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/lakekeeper/terraform-provider-lakekeeper/internal/provider/api"
)

func TestTaskLogCleanupConfigFromModel(t *testing.T) {
	got := taskLogCleanupConfigFromModel(projectTaskLogCleanupConfigResourceModel{
		ID:                           types.StringValue("p1"),
		ProjectID:                    types.StringValue("p1"),
		MaxSecondsSinceLastHeartbeat: types.Int64Null(),
		CleanupPeriod:                types.StringNull(),
		RetentionPeriod:              types.StringNull(),
	})
	if got.MaxSecondsSinceLastHeartbeat != nil || got.CleanupPeriod != nil || got.RetentionPeriod != nil {
		t.Errorf("all-unset config = %+v, want zero config", got)
	}

	got = taskLogCleanupConfigFromModel(projectTaskLogCleanupConfigResourceModel{
		ID:                           types.StringValue("p1"),
		ProjectID:                    types.StringValue("p1"),
		MaxSecondsSinceLastHeartbeat: types.Int64Value(60),
		CleanupPeriod:                types.StringValue("P1D"),
		RetentionPeriod:              types.StringValue("P90D"),
	})
	if got.MaxSecondsSinceLastHeartbeat == nil || *got.MaxSecondsSinceLastHeartbeat != 60 {
		t.Errorf("heartbeat = %v, want 60", got.MaxSecondsSinceLastHeartbeat)
	}
	if got.CleanupPeriod == nil || *got.CleanupPeriod != "P1D" {
		t.Errorf("cleanup period = %v, want P1D", got.CleanupPeriod)
	}
	if got.RetentionPeriod == nil || *got.RetentionPeriod != "P90D" {
		t.Errorf("retention period = %v, want P90D", got.RetentionPeriod)
	}
}

func TestProjectTaskLogCleanupConfigRead404(t *testing.T) {
	t.Run("QueueNotFound 404 keeps state and reports error", func(t *testing.T) {
		client := listTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"error":{"code":404,"message":"queue not registered","type":"QueueNotFound"}}`))
		})
		r, state := projectTaskLogCleanupConfigResourceAndState(t, client)
		resp := resource.ReadResponse{State: state}
		r.Read(t.Context(), resource.ReadRequest{State: state}, &resp)
		if !resp.Diagnostics.HasError() {
			t.Fatal("Read succeeded although the server does not run the queue")
		}
		if resp.State.Raw.IsNull() {
			t.Fatal("Read dropped the resource from state on QueueNotFound")
		}
		var got projectTaskLogCleanupConfigResourceModel
		if diags := resp.State.Get(t.Context(), &got); diags.HasError() {
			t.Fatalf("state get diagnostics = %v", diags)
		}
		if got.ID.ValueString() != "p1" || got.ProjectID.ValueString() != "p1" {
			t.Errorf("state = %+v, want the previous state", got)
		}
	})

	t.Run("project missing 404 removes from state", func(t *testing.T) {
		client := listTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"error":{"code":404,"message":"project not found","type":"ProjectNotFound"}}`))
		})
		r, state := projectTaskLogCleanupConfigResourceAndState(t, client)
		resp := resource.ReadResponse{State: state}
		r.Read(t.Context(), resource.ReadRequest{State: state}, &resp)
		if resp.Diagnostics.HasError() {
			t.Fatalf("Read diagnostics = %v", resp.Diagnostics)
		}
		if !resp.State.Raw.IsNull() {
			t.Error("Read kept a resource whose parent project is gone")
		}
	})

	t.Run("200 refreshes state", func(t *testing.T) {
		client := listTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			if got := r.Header.Get("x-project-id"); got != "p1" {
				t.Errorf("x-project-id = %q, want p1", got)
			}
			_, _ = w.Write([]byte(`{"max-seconds-since-last-heartbeat":60,"queue-config":{"cleanup-period":"P1D","retention-period":"P90D"}}`))
		})
		r, state := projectTaskLogCleanupConfigResourceAndState(t, client)
		resp := resource.ReadResponse{State: state}
		r.Read(t.Context(), resource.ReadRequest{State: state}, &resp)
		if resp.Diagnostics.HasError() {
			t.Fatalf("Read diagnostics = %v", resp.Diagnostics)
		}
		var got projectTaskLogCleanupConfigResourceModel
		if diags := resp.State.Get(t.Context(), &got); diags.HasError() {
			t.Fatalf("state get diagnostics = %v", diags)
		}
		if got.ID.ValueString() != "p1" || got.ProjectID.ValueString() != "p1" ||
			got.MaxSecondsSinceLastHeartbeat.ValueInt64() != 60 ||
			got.CleanupPeriod.ValueString() != "P1D" || got.RetentionPeriod.ValueString() != "P90D" {
			t.Errorf("state = %+v", got)
		}
	})

	t.Run("200 with no stored config keeps fields unset", func(t *testing.T) {
		client := listTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(`{"queue-config":{}}`))
		})
		r, state := projectTaskLogCleanupConfigResourceAndState(t, client)
		resp := resource.ReadResponse{State: state}
		r.Read(t.Context(), resource.ReadRequest{State: state}, &resp)
		if resp.Diagnostics.HasError() {
			t.Fatalf("Read diagnostics = %v", resp.Diagnostics)
		}
		var got projectTaskLogCleanupConfigResourceModel
		if diags := resp.State.Get(t.Context(), &got); diags.HasError() {
			t.Fatalf("state get diagnostics = %v", diags)
		}
		if got.ID.ValueString() != "p1" || !got.MaxSecondsSinceLastHeartbeat.IsNull() ||
			!got.CleanupPeriod.IsNull() || !got.RetentionPeriod.IsNull() {
			t.Errorf("state = %+v, want id p1 and unset config fields", got)
		}
	})
}

func projectTaskLogCleanupConfigResourceAndState(t *testing.T, client *api.Client) (*lakekeeperProjectTaskLogCleanupConfigResource, tfsdk.State) {
	t.Helper()
	res := NewLakekeeperProjectTaskLogCleanupConfigResource().(*lakekeeperProjectTaskLogCleanupConfigResource)
	res.client = client
	var schema resource.SchemaResponse
	res.Schema(t.Context(), resource.SchemaRequest{}, &schema)
	if schema.Diagnostics.HasError() {
		t.Fatalf("Schema diagnostics = %v", schema.Diagnostics)
	}
	state := tfsdk.State{Schema: schema.Schema}
	if diags := state.Set(t.Context(), projectTaskLogCleanupConfigResourceModel{
		ID:                           types.StringValue("p1"),
		ProjectID:                    types.StringValue("p1"),
		MaxSecondsSinceLastHeartbeat: types.Int64Null(),
		CleanupPeriod:                types.StringNull(),
		RetentionPeriod:              types.StringNull(),
	}); diags.HasError() {
		t.Fatalf("state set diagnostics = %v", diags)
	}
	return res, state
}
