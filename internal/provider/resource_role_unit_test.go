package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/lakekeeper/terraform-provider-lakekeeper/internal/provider/api"
)

const (
	roleTestProject          = "11111111-1111-4111-8111-111111111111"
	roleTestRole             = "22222222-2222-4222-8222-222222222222"
	roleTestID               = roleTestProject + "/" + roleTestRole
	roleTestPath             = "/management/v1/role/" + roleTestRole
	roleTestSourceSystemPath = roleTestPath + "/source-system"
)

func TestRoleResourceSchemaMetadata(t *testing.T) {
	ctx := context.Background()
	r := NewLakekeeperRoleResource().(*lakekeeperRoleResource)
	var resp resource.SchemaResponse
	r.Schema(ctx, resource.SchemaRequest{}, &resp)
	if resp.Diagnostics.HasError() {
		t.Fatal(resp.Diagnostics)
	}
	s := resp.Schema

	if !strings.Contains(s.MarkdownDescription, "Upstream API") {
		t.Errorf("resource description lacks Upstream API: %q", s.MarkdownDescription)
	}

	for _, name := range []string{"ident", "provider_id", "source_id"} {
		attr, ok := s.Attributes[name].(schema.StringAttribute)
		if !ok {
			t.Fatalf("%s is not a string attribute", name)
		}
		if !attr.Computed || attr.Optional || attr.Required {
			t.Errorf("%s must be computed only, got computed=%v optional=%v required=%v",
				name, attr.Computed, attr.Optional, attr.Required)
		}
		if len(attr.PlanModifiers) != 0 {
			t.Errorf("%s must have no plan modifiers (source-system updates change it in place), got %d",
				name, len(attr.PlanModifiers))
		}
		desc := attr.GetMarkdownDescription()
		for _, want := range []string{"server actual", "role metadata", "lakekeeper", "get_role_metadata"} {
			if !strings.Contains(desc, want) {
				t.Errorf("%s description lacks %q: %q", name, want, desc)
			}
		}
	}

	identDesc := s.Attributes["ident"].(schema.StringAttribute).GetMarkdownDescription()
	for _, want := range []string{"<provider>~<source_id>", "role ID"} {
		if !strings.Contains(identDesc, want) {
			t.Errorf("ident description lacks %q: %q", want, identDesc)
		}
	}
	sourceIDDesc := s.Attributes["source_id"].(schema.StringAttribute).GetMarkdownDescription()
	if !strings.Contains(sourceIDDesc, "role ID") {
		t.Errorf("source_id description lacks default role ID: %q", sourceIDDesc)
	}

	sourceSystem, ok := s.Attributes["source_system"].(schema.SingleNestedAttribute)
	if !ok {
		t.Fatal("source_system is not a single nested attribute")
	}
	if !sourceSystem.Optional || sourceSystem.Computed || sourceSystem.Required {
		t.Errorf("source_system must be optional only, got optional=%v computed=%v required=%v",
			sourceSystem.Optional, sourceSystem.Computed, sourceSystem.Required)
	}
	sourceDesc := sourceSystem.GetMarkdownDescription()
	for _, want := range []string{
		"manages both",
		"replaces both",
		"stops managing",
		"without resetting",
		"PUT is skipped when the block matches the server",
		"provider or system",
		"rejected",
		"computed actuals",
		"import",
		"block is null",
		"update_role_source_system",
		"get_role_metadata",
		"create_role",
		"update_role",
	} {
		if !strings.Contains(sourceDesc, want) {
			t.Errorf("source_system description lacks %q: %q", want, sourceDesc)
		}
	}

	for _, name := range []string{"provider_id", "source_id"} {
		attr, ok := sourceSystem.Attributes[name].(schema.StringAttribute)
		if !ok {
			t.Fatalf("source_system.%s is not a string attribute", name)
		}
		if !attr.Required || attr.Optional || attr.Computed {
			t.Errorf("source_system.%s must be required only, got required=%v optional=%v computed=%v",
				name, attr.Required, attr.Optional, attr.Computed)
		}
		if attr.GetMarkdownDescription() == "" {
			t.Errorf("source_system.%s has no description", name)
		}
		if !roleTestValidateString(attr, "").HasError() {
			t.Errorf("source_system.%s accepted an empty string", name)
		}
		if roleTestValidateString(attr, "lakekeeper").HasError() {
			t.Errorf("source_system.%s rejected a non-empty string", name)
		}
	}
}

func TestRoleResourceCreateMetadataAndSourceSystem(t *testing.T) {
	t.Run("with source system", func(t *testing.T) {
		const (
			providerID = "auth0"
			sourceID   = "sub-1"
		)
		client, requests := newRoleTestClient(t, func(w http.ResponseWriter, req roleTestRequest) {
			if req.Method != http.MethodPost || req.Path != "/management/v1/role" {
				t.Errorf("unexpected request %s %s", req.Method, req.Path)
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			if req.ProjectID != roleTestProject {
				t.Errorf("POST x-project-id = %q, want %q", req.ProjectID, roleTestProject)
			}
			_, _ = w.Write([]byte(roleTestRoleJSON("role-name", "role-description", "auth0~sub-1", providerID, sourceID)))
		})
		r := &lakekeeperRoleResource{client: client}
		planModel := LakekeeperRoleResourceModel{
			ID:          types.StringUnknown(),
			RoleID:      types.StringUnknown(),
			ProjectID:   types.StringValue(roleTestProject),
			Name:        types.StringValue("role-name"),
			Description: types.StringValue("role-description"),
			Ident:       types.StringUnknown(),
			ProviderID:  types.StringUnknown(),
			SourceID:    types.StringUnknown(),
			SourceSystem: &lakekeeperRoleSourceSystemModel{
				ProviderID: types.StringValue(providerID),
				SourceID:   types.StringValue(sourceID),
			},
			CreatedAt: types.StringUnknown(),
			UpdatedAt: types.StringUnknown(),
		}
		plan := roleTestPlan(t, r, planModel)
		resp := &resource.CreateResponse{State: roleTestNullState(t, r)}
		r.Create(context.Background(), resource.CreateRequest{Plan: plan}, resp)
		if resp.Diagnostics.HasError() {
			t.Fatal(resp.Diagnostics)
		}
		if len(*requests) != 1 {
			t.Fatalf("requests = %d, want 1: %+v", len(*requests), *requests)
		}
		roleTestRequireJSON(t, (*requests)[0].Body,
			`{"name":"role-name","description":"role-description","provider-id":"auth0","source-id":"sub-1"}`)

		state := roleTestModel(t, resp.State)
		if state.ID.ValueString() != roleTestID ||
			state.RoleID.ValueString() != roleTestRole ||
			state.ProjectID.ValueString() != roleTestProject ||
			state.Name.ValueString() != "role-name" ||
			state.Description.ValueString() != "role-description" ||
			state.CreatedAt.ValueString() != "2026-01-01T00:00:00Z" ||
			state.UpdatedAt.ValueString() != "2026-01-02T00:00:00Z" {
			t.Fatalf("unexpected role state after create: %+v", state)
		}
		if state.Ident.ValueString() != "auth0~sub-1" ||
			state.ProviderID.ValueString() != providerID ||
			state.SourceID.ValueString() != sourceID {
			t.Fatalf("computed metadata = ident %q provider %q source %q, want returned role's values",
				state.Ident.ValueString(), state.ProviderID.ValueString(), state.SourceID.ValueString())
		}
		if state.SourceSystem == nil ||
			state.SourceSystem.ProviderID.ValueString() != providerID ||
			state.SourceSystem.SourceID.ValueString() != sourceID {
			t.Fatalf("source_system = %+v, want configured values %s/%s", state.SourceSystem, providerID, sourceID)
		}
	})

	t.Run("without block", func(t *testing.T) {
		client, requests := newRoleTestClient(t, func(w http.ResponseWriter, req roleTestRequest) {
			if req.Method != http.MethodPost || req.Path != "/management/v1/role" {
				t.Errorf("unexpected request %s %s", req.Method, req.Path)
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			if req.ProjectID != roleTestProject {
				t.Errorf("POST x-project-id = %q, want %q", req.ProjectID, roleTestProject)
			}
			_, _ = fmt.Fprintf(w, `{"id":%q,"project-id":%q,"name":"role-name","created-at":"2026-01-01T00:00:00Z","ident":%q,"provider-id":"lakekeeper","source-id":%q}`,
				roleTestRole, roleTestProject, "lakekeeper~"+roleTestRole, roleTestRole)
		})
		r := &lakekeeperRoleResource{client: client}
		planModel := LakekeeperRoleResourceModel{
			ID:         types.StringUnknown(),
			RoleID:     types.StringUnknown(),
			ProjectID:  types.StringValue(roleTestProject),
			Name:       types.StringValue("role-name"),
			Ident:      types.StringUnknown(),
			ProviderID: types.StringUnknown(),
			SourceID:   types.StringUnknown(),
			CreatedAt:  types.StringUnknown(),
			UpdatedAt:  types.StringUnknown(),
		}
		plan := roleTestPlan(t, r, planModel)
		resp := &resource.CreateResponse{State: roleTestNullState(t, r)}
		r.Create(context.Background(), resource.CreateRequest{Plan: plan}, resp)
		if resp.Diagnostics.HasError() {
			t.Fatal(resp.Diagnostics)
		}
		if len(*requests) != 1 {
			t.Fatalf("requests = %d, want 1: %+v", len(*requests), *requests)
		}
		roleTestRequireJSON(t, (*requests)[0].Body, `{"name":"role-name","description":null}`)

		state := roleTestModel(t, resp.State)
		if state.SourceSystem != nil {
			t.Fatalf("source_system = %+v, want null", state.SourceSystem)
		}
		if state.Ident.ValueString() != "lakekeeper~"+roleTestRole ||
			state.ProviderID.ValueString() != "lakekeeper" ||
			state.SourceID.ValueString() != roleTestRole {
			t.Fatalf("computed metadata = ident %q provider %q source %q, want default source system values",
				state.Ident.ValueString(), state.ProviderID.ValueString(), state.SourceID.ValueString())
		}
		if !state.Description.IsNull() {
			t.Errorf("description = %q, want null", state.Description.ValueString())
		}
	})
}

func TestRoleResourceReadSourceSystem(t *testing.T) {
	roleJSON := roleTestRoleJSON("role-name", "role-description", "oidc~sub-1", "oidc", "sub-1")

	for _, tc := range []struct {
		name              string
		priorSourceSystem *lakekeeperRoleSourceSystemModel
		wantBlock         bool
	}{
		{
			name:              "prior block refreshes from server actuals",
			priorSourceSystem: roleTestBlock("old-provider", "old-source"),
			wantBlock:         true,
		},
		{
			name:              "prior null block stays null",
			priorSourceSystem: nil,
			wantBlock:         false,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client, requests := newRoleTestClient(t, func(w http.ResponseWriter, req roleTestRequest) {
				if req.Method != http.MethodGet || req.Path != roleTestPath {
					t.Errorf("unexpected request %s %s", req.Method, req.Path)
					w.WriteHeader(http.StatusInternalServerError)
					return
				}
				if req.ProjectID != roleTestProject {
					t.Errorf("GET x-project-id = %q, want %q", req.ProjectID, roleTestProject)
				}
				_, _ = w.Write([]byte(roleJSON))
			})
			r := &lakekeeperRoleResource{client: client}
			stateModel := roleTestConcreteModel("old-name", "old-description", "lakekeeper~old", "lakekeeper", "old")
			stateModel.SourceSystem = tc.priorSourceSystem
			state := roleTestState(t, r, stateModel)
			resp := &resource.ReadResponse{State: state}
			r.Read(context.Background(), resource.ReadRequest{State: state}, resp)
			if resp.Diagnostics.HasError() {
				t.Fatal(resp.Diagnostics)
			}
			if len(*requests) != 1 {
				t.Fatalf("requests = %d, want 1: %+v", len(*requests), *requests)
			}

			got := roleTestModel(t, resp.State)
			if got.ID.ValueString() != roleTestID ||
				got.RoleID.ValueString() != roleTestRole ||
				got.ProjectID.ValueString() != roleTestProject ||
				got.Name.ValueString() != "role-name" ||
				got.Description.ValueString() != "role-description" ||
				got.CreatedAt.ValueString() != "2026-01-01T00:00:00Z" ||
				got.UpdatedAt.ValueString() != "2026-01-02T00:00:00Z" {
				t.Fatalf("role fields did not refresh from server: %+v", got)
			}
			if got.Ident.ValueString() != "oidc~sub-1" ||
				got.ProviderID.ValueString() != "oidc" ||
				got.SourceID.ValueString() != "sub-1" {
				t.Fatalf("computed metadata = ident %q provider %q source %q, want server actuals",
					got.Ident.ValueString(), got.ProviderID.ValueString(), got.SourceID.ValueString())
			}
			if tc.wantBlock {
				if got.SourceSystem == nil ||
					got.SourceSystem.ProviderID.ValueString() != "oidc" ||
					got.SourceSystem.SourceID.ValueString() != "sub-1" {
					t.Fatalf("source_system = %+v, want server actuals oidc/sub-1", got.SourceSystem)
				}
			} else if got.SourceSystem != nil {
				t.Fatalf("source_system = %+v, want null", got.SourceSystem)
			}
		})
	}
}

func TestRoleResourceUpdateSourceSystem(t *testing.T) {
	t.Run("name change without block updates role only", func(t *testing.T) {
		prior := roleTestConcreteModel("old-name", "old-description", "lakekeeper~"+roleTestRole, "lakekeeper", roleTestRole)
		plan := roleTestUpdatePlan("new-name", "new-description", nil)
		resp, reqs := roleTestRunUpdate(t, prior, plan, func(w http.ResponseWriter, req roleTestRequest) {
			if req.Method != http.MethodPost || req.Path != roleTestPath {
				t.Errorf("unexpected request %s %s", req.Method, req.Path)
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			if req.ProjectID != roleTestProject {
				t.Errorf("POST x-project-id = %q, want %q", req.ProjectID, roleTestProject)
			}
			roleTestRequireJSON(t, req.Body, `{"name":"new-name","description":"new-description"}`)
			_, _ = w.Write([]byte(roleTestRoleJSON("new-name", "new-description", "lakekeeper~"+roleTestRole, "lakekeeper", roleTestRole)))
		})
		if resp.Diagnostics.HasError() {
			t.Fatal(resp.Diagnostics)
		}
		if len(reqs) != 1 {
			t.Fatalf("requests = %+v, want a single role update POST", reqs)
		}
		got := roleTestModel(t, resp.State)
		if got.Name.ValueString() != "new-name" ||
			got.Description.ValueString() != "new-description" ||
			got.SourceSystem != nil {
			t.Fatalf("unexpected state after role update: %+v", got)
		}
		if got.Ident.ValueString() != "lakekeeper~"+roleTestRole ||
			got.ProviderID.ValueString() != "lakekeeper" ||
			got.SourceID.ValueString() != roleTestRole {
			t.Fatalf("computed metadata not refreshed from returned role: %+v", got)
		}
	})

	t.Run("matching block without name change sends no request", func(t *testing.T) {
		prior := roleTestConcreteModel("role-name", "role-description", "oidc~sub-1", "oidc", "sub-1")
		prior.SourceSystem = roleTestBlock("oidc", "sub-1")
		plan := roleTestUpdatePlan("role-name", "role-description", roleTestBlock("oidc", "sub-1"))
		resp, reqs := roleTestRunUpdate(t, prior, plan, func(w http.ResponseWriter, req roleTestRequest) {
			t.Errorf("unexpected request %s %s", req.Method, req.Path)
			w.WriteHeader(http.StatusInternalServerError)
		})
		if resp.Diagnostics.HasError() {
			t.Fatal(resp.Diagnostics)
		}
		if len(reqs) != 0 {
			t.Fatalf("requests = %+v, want 0", reqs)
		}
		got := roleTestModel(t, resp.State)
		if !reflect.DeepEqual(got, prior) {
			t.Fatalf("state = %+v, want prior state %+v", got, prior)
		}
	})

	t.Run("differing block without name change updates source system", func(t *testing.T) {
		prior := roleTestConcreteModel("role-name", "role-description", "lakekeeper~"+roleTestRole, "lakekeeper", roleTestRole)
		prior.SourceSystem = roleTestBlock("lakekeeper", roleTestRole)
		plan := roleTestUpdatePlan("role-name", "role-description", roleTestBlock("oidc", "sub-2"))
		resp, reqs := roleTestRunUpdate(t, prior, plan, func(w http.ResponseWriter, req roleTestRequest) {
			if req.Method != http.MethodPut || req.Path != roleTestSourceSystemPath {
				t.Errorf("unexpected request %s %s", req.Method, req.Path)
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			if req.ProjectID != roleTestProject {
				t.Errorf("PUT x-project-id = %q, want %q", req.ProjectID, roleTestProject)
			}
			roleTestRequireJSON(t, req.Body, `{"provider-id":"oidc","source-id":"sub-2"}`)
			_, _ = w.Write([]byte(roleTestRoleJSON("role-name", "role-description", "oidc~sub-2", "oidc", "sub-2")))
		})
		if resp.Diagnostics.HasError() {
			t.Fatal(resp.Diagnostics)
		}
		if len(reqs) != 1 {
			t.Fatalf("requests = %+v, want a single source-system PUT", reqs)
		}
		got := roleTestModel(t, resp.State)
		if got.Ident.ValueString() != "oidc~sub-2" ||
			got.ProviderID.ValueString() != "oidc" ||
			got.SourceID.ValueString() != "sub-2" {
			t.Fatalf("computed metadata not refreshed from source-system response: %+v", got)
		}
		if got.SourceSystem == nil ||
			got.SourceSystem.ProviderID.ValueString() != "oidc" ||
			got.SourceSystem.SourceID.ValueString() != "sub-2" {
			t.Fatalf("source_system = %+v, want planned oidc/sub-2", got.SourceSystem)
		}
		if got.Name.ValueString() != "role-name" || got.Description.ValueString() != "role-description" {
			t.Fatalf("role fields changed on source-system update: %+v", got)
		}
	})

	t.Run("name change and differing block updates role then source system", func(t *testing.T) {
		prior := roleTestConcreteModel("old-name", "role-description", "lakekeeper~"+roleTestRole, "lakekeeper", roleTestRole)
		prior.SourceSystem = roleTestBlock("lakekeeper", roleTestRole)
		plan := roleTestUpdatePlan("new-name", "role-description", roleTestBlock("oidc", "sub-3"))
		step := 0
		resp, reqs := roleTestRunUpdate(t, prior, plan, func(w http.ResponseWriter, req roleTestRequest) {
			step++
			switch {
			case req.Method == http.MethodPost && req.Path == roleTestPath:
				if step != 1 {
					t.Errorf("role update was request %d, want first", step)
				}
				if req.ProjectID != roleTestProject {
					t.Errorf("POST x-project-id = %q, want %q", req.ProjectID, roleTestProject)
				}
				roleTestRequireJSON(t, req.Body, `{"name":"new-name","description":"role-description"}`)
				_, _ = w.Write([]byte(roleTestRoleJSON("new-name", "role-description", "lakekeeper~"+roleTestRole, "lakekeeper", roleTestRole)))
			case req.Method == http.MethodPut && req.Path == roleTestSourceSystemPath:
				if step != 2 {
					t.Errorf("source-system update was request %d, want second", step)
				}
				if req.ProjectID != roleTestProject {
					t.Errorf("PUT x-project-id = %q, want %q", req.ProjectID, roleTestProject)
				}
				roleTestRequireJSON(t, req.Body, `{"provider-id":"oidc","source-id":"sub-3"}`)
				_, _ = w.Write([]byte(roleTestRoleJSON("new-name", "role-description", "oidc~sub-3", "oidc", "sub-3")))
			default:
				t.Errorf("unexpected request %s %s", req.Method, req.Path)
				w.WriteHeader(http.StatusInternalServerError)
			}
		})
		if resp.Diagnostics.HasError() {
			t.Fatal(resp.Diagnostics)
		}
		if len(reqs) != 2 {
			t.Fatalf("requests = %+v, want role POST then source-system PUT", reqs)
		}
		got := roleTestModel(t, resp.State)
		if got.Name.ValueString() != "new-name" ||
			got.Ident.ValueString() != "oidc~sub-3" ||
			got.ProviderID.ValueString() != "oidc" ||
			got.SourceID.ValueString() != "sub-3" {
			t.Fatalf("unexpected state after role and source-system update: %+v", got)
		}
		if got.SourceSystem == nil ||
			got.SourceSystem.ProviderID.ValueString() != "oidc" ||
			got.SourceSystem.SourceID.ValueString() != "sub-3" {
			t.Fatalf("source_system = %+v, want planned oidc/sub-3", got.SourceSystem)
		}
	})

	t.Run("matching block after import skips PUT even for protected role", func(t *testing.T) {
		prior := roleTestConcreteModel("role-name", "role-description", "lakekeeper~protected-role", "lakekeeper", "protected-role")
		plan := roleTestUpdatePlan("role-name", "role-description", roleTestBlock("lakekeeper", "protected-role"))
		resp, reqs := roleTestRunUpdate(t, prior, plan, func(w http.ResponseWriter, req roleTestRequest) {
			// A protected role rejects a source-system PUT with 403. A matching
			// block must not reach that endpoint at all.
			if req.Method == http.MethodPut && req.Path == roleTestSourceSystemPath {
				w.WriteHeader(http.StatusForbidden)
				_, _ = w.Write([]byte(`{"error":{"code":403,"type":"Forbidden","message":"role is managed by the system"}}`))
				return
			}
			t.Errorf("unexpected request %s %s", req.Method, req.Path)
			w.WriteHeader(http.StatusInternalServerError)
		})
		if resp.Diagnostics.HasError() {
			t.Fatalf("matching block after import failed: %v", resp.Diagnostics)
		}
		if len(reqs) != 0 {
			t.Fatalf("requests = %+v, want 0", reqs)
		}
		got := roleTestModel(t, resp.State)
		if got.SourceSystem == nil ||
			got.SourceSystem.ProviderID.ValueString() != "lakekeeper" ||
			got.SourceSystem.SourceID.ValueString() != "protected-role" {
			t.Fatalf("source_system = %+v, want planned lakekeeper/protected-role", got.SourceSystem)
		}
		if got.Ident.ValueString() != "lakekeeper~protected-role" ||
			got.ProviderID.ValueString() != "lakekeeper" ||
			got.SourceID.ValueString() != "protected-role" {
			t.Fatalf("computed actuals changed: %+v", got)
		}
	})

	t.Run("removed block clears state without request and keeps actuals", func(t *testing.T) {
		prior := roleTestConcreteModel("role-name", "role-description", "oidc~sub-4", "oidc", "sub-4")
		prior.SourceSystem = roleTestBlock("oidc", "sub-4")
		plan := roleTestUpdatePlan("role-name", "role-description", nil)
		resp, reqs := roleTestRunUpdate(t, prior, plan, func(w http.ResponseWriter, req roleTestRequest) {
			t.Errorf("unexpected request %s %s", req.Method, req.Path)
			w.WriteHeader(http.StatusInternalServerError)
		})
		if resp.Diagnostics.HasError() {
			t.Fatal(resp.Diagnostics)
		}
		if len(reqs) != 0 {
			t.Fatalf("requests = %+v, want 0", reqs)
		}
		got := roleTestModel(t, resp.State)
		if got.SourceSystem != nil {
			t.Fatalf("source_system = %+v, want null", got.SourceSystem)
		}
		if got.Ident.ValueString() != "oidc~sub-4" ||
			got.ProviderID.ValueString() != "oidc" ||
			got.SourceID.ValueString() != "sub-4" {
			t.Fatalf("computed actuals were reset instead of kept: %+v", got)
		}
		if got.Name.ValueString() != "role-name" || got.Description.ValueString() != "role-description" {
			t.Fatalf("role fields changed on block removal: %+v", got)
		}
	})

	t.Run("protected role rejection reports error and keeps prior state", func(t *testing.T) {
		prior := roleTestConcreteModel("role-name", "role-description", "lakekeeper~"+roleTestRole, "lakekeeper", roleTestRole)
		prior.SourceSystem = roleTestBlock("lakekeeper", roleTestRole)
		plan := roleTestUpdatePlan("role-name", "role-description", roleTestBlock("oidc", "sub-5"))
		resp, reqs := roleTestRunUpdate(t, prior, plan, func(w http.ResponseWriter, req roleTestRequest) {
			if req.Method != http.MethodPut || req.Path != roleTestSourceSystemPath {
				t.Errorf("unexpected request %s %s", req.Method, req.Path)
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			if req.ProjectID != roleTestProject {
				t.Errorf("PUT x-project-id = %q, want %q", req.ProjectID, roleTestProject)
			}
			roleTestRequireJSON(t, req.Body, `{"provider-id":"oidc","source-id":"sub-5"}`)
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"error":{"code":403,"type":"Forbidden","message":"role is managed by its source provider"}}`))
		})
		if !resp.Diagnostics.HasError() {
			t.Fatal("protected-role rejection succeeded, want an error diagnostic")
		}
		if got := fmt.Sprint(resp.Diagnostics); !strings.Contains(got, "Lakekeeper API error occurred") ||
			!strings.Contains(got, "role is managed by its source provider") {
			t.Errorf("diagnostics %q lack the API error and rejection message", got)
		}
		if len(reqs) != 1 {
			t.Fatalf("requests = %+v, want a single source-system PUT", reqs)
		}
		got := roleTestModel(t, resp.State)
		if !reflect.DeepEqual(got, prior) {
			t.Fatalf("state = %+v, want prior state kept %+v", got, prior)
		}
	})

	t.Run("role update error reports diagnostic and skips source system", func(t *testing.T) {
		prior := roleTestConcreteModel("old-name", "role-description", "lakekeeper~"+roleTestRole, "lakekeeper", roleTestRole)
		prior.SourceSystem = roleTestBlock("lakekeeper", roleTestRole)
		plan := roleTestUpdatePlan("new-name", "role-description", roleTestBlock("oidc", "sub-6"))
		resp, reqs := roleTestRunUpdate(t, prior, plan, func(w http.ResponseWriter, req roleTestRequest) {
			switch {
			case req.Method == http.MethodPost && req.Path == roleTestPath:
				if req.ProjectID != roleTestProject {
					t.Errorf("POST x-project-id = %q, want %q", req.ProjectID, roleTestProject)
				}
				w.WriteHeader(http.StatusInternalServerError)
				_, _ = w.Write([]byte(`{"error":{"code":500,"type":"InternalServerError","message":"role update failed"}}`))
			case req.Method == http.MethodPut && req.Path == roleTestSourceSystemPath:
				t.Errorf("source-system PUT sent after role update failed")
				w.WriteHeader(http.StatusInternalServerError)
			default:
				t.Errorf("unexpected request %s %s", req.Method, req.Path)
				w.WriteHeader(http.StatusInternalServerError)
			}
		})
		if !resp.Diagnostics.HasError() {
			t.Fatal("failed role update succeeded, want an error diagnostic")
		}
		if got := fmt.Sprint(resp.Diagnostics); !strings.Contains(got, "Lakekeeper API error occurred") ||
			!strings.Contains(got, "Unable to update role") {
			t.Errorf("diagnostics %q lack the role update error", got)
		}
		if len(reqs) != 1 {
			t.Fatalf("requests = %+v, want only the role update POST", reqs)
		}
		got := roleTestModel(t, resp.State)
		if !reflect.DeepEqual(got, prior) {
			t.Fatalf("state = %+v, want prior state kept %+v", got, prior)
		}
	})
}

// --- helpers ---

func roleTestSchema(t *testing.T, r *lakekeeperRoleResource) schema.Schema {
	t.Helper()
	var resp resource.SchemaResponse
	r.Schema(context.Background(), resource.SchemaRequest{}, &resp)
	if resp.Diagnostics.HasError() {
		t.Fatal(resp.Diagnostics)
	}
	return resp.Schema
}

func roleTestNullState(t *testing.T, r *lakekeeperRoleResource) tfsdk.State {
	t.Helper()
	return tfsdk.State{Schema: roleTestSchema(t, r)}
}

func roleTestPlan(t *testing.T, r *lakekeeperRoleResource, model LakekeeperRoleResourceModel) tfsdk.Plan {
	t.Helper()
	p := tfsdk.Plan{Schema: roleTestSchema(t, r)}
	if diags := p.Set(context.Background(), model); diags.HasError() {
		t.Fatal(diags)
	}
	return p
}

func roleTestState(t *testing.T, r *lakekeeperRoleResource, model LakekeeperRoleResourceModel) tfsdk.State {
	t.Helper()
	s := tfsdk.State{Schema: roleTestSchema(t, r)}
	if diags := s.Set(context.Background(), model); diags.HasError() {
		t.Fatal(diags)
	}
	return s
}

func roleTestModel(t *testing.T, state tfsdk.State) LakekeeperRoleResourceModel {
	t.Helper()
	var model LakekeeperRoleResourceModel
	if diags := state.Get(context.Background(), &model); diags.HasError() {
		t.Fatal(diags)
	}
	return model
}

func roleTestConcreteModel(name, description, ident, providerID, sourceID string) LakekeeperRoleResourceModel {
	return LakekeeperRoleResourceModel{
		ID:          types.StringValue(roleTestID),
		RoleID:      types.StringValue(roleTestRole),
		ProjectID:   types.StringValue(roleTestProject),
		Name:        types.StringValue(name),
		Description: types.StringValue(description),
		Ident:       types.StringValue(ident),
		ProviderID:  types.StringValue(providerID),
		SourceID:    types.StringValue(sourceID),
		CreatedAt:   types.StringValue("2026-01-01T00:00:00Z"),
		UpdatedAt:   types.StringValue("2026-01-02T00:00:00Z"),
	}
}

func roleTestBlock(providerID, sourceID string) *lakekeeperRoleSourceSystemModel {
	return &lakekeeperRoleSourceSystemModel{
		ProviderID: types.StringValue(providerID),
		SourceID:   types.StringValue(sourceID),
	}
}

func roleTestUpdatePlan(name, description string, block *lakekeeperRoleSourceSystemModel) LakekeeperRoleResourceModel {
	return LakekeeperRoleResourceModel{
		ID:           types.StringUnknown(),
		RoleID:       types.StringUnknown(),
		ProjectID:    types.StringValue(roleTestProject),
		Name:         types.StringValue(name),
		Description:  types.StringValue(description),
		Ident:        types.StringUnknown(),
		ProviderID:   types.StringUnknown(),
		SourceID:     types.StringUnknown(),
		SourceSystem: block,
		CreatedAt:    types.StringUnknown(),
		UpdatedAt:    types.StringUnknown(),
	}
}

func roleTestRunUpdate(t *testing.T, prior, plan LakekeeperRoleResourceModel, handle func(w http.ResponseWriter, req roleTestRequest)) (*resource.UpdateResponse, []roleTestRequest) {
	t.Helper()
	client, requests := newRoleTestClient(t, handle)
	r := &lakekeeperRoleResource{client: client}
	state := roleTestState(t, r, prior)
	p := roleTestPlan(t, r, plan)
	resp := &resource.UpdateResponse{State: state}
	r.Update(context.Background(), resource.UpdateRequest{Plan: p, State: state}, resp)
	return resp, *requests
}

func roleTestRoleJSON(name, description, ident, providerID, sourceID string) string {
	return fmt.Sprintf(`{"id":%q,"project-id":%q,"name":%q,"description":%q,"created-at":"2026-01-01T00:00:00Z","updated-at":"2026-01-02T00:00:00Z","ident":%q,"provider-id":%q,"source-id":%q}`,
		roleTestRole, roleTestProject, name, description, ident, providerID, sourceID)
}

func roleTestValidateString(attr schema.StringAttribute, value string) diag.Diagnostics {
	resp := validator.StringResponse{}
	for _, v := range attr.Validators {
		v.ValidateString(context.Background(), validator.StringRequest{
			ConfigValue: types.StringValue(value),
		}, &resp)
	}
	return resp.Diagnostics
}

type roleTestRequest struct {
	Method    string
	Path      string
	ProjectID string
	Body      []byte
}

func newRoleTestClient(t *testing.T, handle func(w http.ResponseWriter, req roleTestRequest)) (*api.Client, *[]roleTestRequest) {
	t.Helper()
	var requests []roleTestRequest
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		rec := roleTestRequest{
			Method:    r.Method,
			Path:      r.URL.EscapedPath(),
			ProjectID: r.Header.Get("x-project-id"),
			Body:      body,
		}
		requests = append(requests, rec)
		w.Header().Set("Content-Type", "application/json")
		handle(w, rec)
	}))
	t.Cleanup(server.Close)
	client, err := api.NewStaticTokenClient(context.Background(), server.URL, "test")
	if err != nil {
		t.Fatal(err)
	}
	return client, &requests
}

func roleTestRequireJSON(t *testing.T, got []byte, want string) {
	t.Helper()
	var gotValue, wantValue any
	if err := json.Unmarshal(got, &gotValue); err != nil {
		t.Fatalf("request body is not JSON: %s (%v)", got, err)
	}
	if err := json.Unmarshal([]byte(want), &wantValue); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(gotValue, wantValue) {
		t.Errorf("JSON body = %s, want %s", got, want)
	}
}
