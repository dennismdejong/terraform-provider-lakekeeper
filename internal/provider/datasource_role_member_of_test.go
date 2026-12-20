//go:build acceptance

package provider

import (
	"cmp"
	"context"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/lakekeeper/terraform-provider-lakekeeper/internal/provider/api"
	"github.com/lakekeeper/terraform-provider-lakekeeper/internal/provider/testutil"
)

func TestAccDataLakekeeperRoleMemberOf_basic(t *testing.T) {
	project := testutil.CreateProject(t)
	grandparent := testutil.CreateRole(t, project.ID)
	parent := testutil.CreateRole(t, project.ID)
	child := testutil.CreateRole(t, project.ID)

	ctx := context.Background()
	addRoleMember := func(roleID, memberID string) {
		t.Helper()
		if err := testutil.TestLakekeeperClient.AddRoleMember(ctx, project.ID, roleID, api.RoleMemberRef{
			Type: api.RoleMemberTypeRole,
			ID:   memberID,
		}); err != nil {
			t.Fatalf("could not seed role member %s on role %s: %v", memberID, roleID, err)
		}
		t.Cleanup(func() {
			if err := testutil.TestLakekeeperClient.RemoveRoleMember(context.Background(), project.ID, roleID, api.RoleMemberTypeRole, memberID); err != nil {
				t.Errorf("could not remove seeded role member %s from role %s: %v", memberID, roleID, err)
			}
		})
	}
	addRoleMember(grandparent.ID, parent.ID)
	addRoleMember(parent.ID, child.ID)

	directConfig := fmt.Sprintf(`
		data "lakekeeper_role_member_of" "direct" {
			project_id = %q
			role_id    = %q
		}
	`, project.ID, child.ID)
	transitiveConfig := fmt.Sprintf(`
		data "lakekeeper_role_member_of" "transitive" {
			project_id = %q
			role_id    = %q
			transitive = true
		}
	`, project.ID, child.ID)

	steps := []resource.TestStep{
		{
			Config: directConfig,
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr("data.lakekeeper_role_member_of.direct", "project_id", project.ID),
				resource.TestCheckResourceAttr("data.lakekeeper_role_member_of.direct", "role_id", child.ID),
				resource.TestCheckResourceAttr("data.lakekeeper_role_member_of.direct", "transitive", "false"),
				resource.TestCheckResourceAttr("data.lakekeeper_role_member_of.direct", "roles.#", "1"),
				resource.TestCheckResourceAttr("data.lakekeeper_role_member_of.direct", "roles.0.id", parent.ID),
				resource.TestCheckResourceAttr("data.lakekeeper_role_member_of.direct", "roles.0.ident", parent.Ident),
				resource.TestCheckResourceAttr("data.lakekeeper_role_member_of.direct", "roles.0.name", parent.Name),
			),
		},
	}

	// Transitive membership needs catalog-managed role assignments; OpenFGA
	// answers 501. Detect that at run time and assert the documented error on
	// such servers, or the transitive parent roles on servers that support it.
	_, probeErr := testutil.TestLakekeeperClient.ListRoleTransitiveMemberOf(ctx, project.ID, child.ID, api.RoleMembershipListOptions{})
	if api.StatusCode(probeErr) == http.StatusNotImplemented {
		steps = append(steps, resource.TestStep{
			Config:      transitiveConfig,
			ExpectError: regexp.MustCompile("transitive = false"),
		})
	} else {
		if probeErr != nil {
			t.Fatalf("could not probe transitive role member-of: %v", probeErr)
		}
		wantRoles := []*api.Role{parent, grandparent}
		slices.SortFunc(wantRoles, func(a, b *api.Role) int {
			return cmp.Or(cmp.Compare(a.Name, b.Name), cmp.Compare(a.ID, b.ID))
		})
		checks := []resource.TestCheckFunc{
			resource.TestCheckResourceAttr("data.lakekeeper_role_member_of.transitive", "transitive", "true"),
			resource.TestCheckResourceAttr("data.lakekeeper_role_member_of.transitive", "roles.#", "2"),
		}
		for i, role := range wantRoles {
			prefix := fmt.Sprintf("roles.%d.", i)
			checks = append(checks,
				resource.TestCheckResourceAttr("data.lakekeeper_role_member_of.transitive", prefix+"id", role.ID),
				resource.TestCheckResourceAttr("data.lakekeeper_role_member_of.transitive", prefix+"ident", role.Ident),
				resource.TestCheckResourceAttr("data.lakekeeper_role_member_of.transitive", prefix+"name", role.Name),
			)
		}
		steps = append(steps, resource.TestStep{
			Config: transitiveConfig,
			Check:  resource.ComposeAggregateTestCheckFunc(checks...),
		})
	}

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps:                    steps,
	})
}
