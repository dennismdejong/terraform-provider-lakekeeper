//go:build acceptance

package provider

import (
	"context"
	"fmt"
	"net/http"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/lakekeeper/terraform-provider-lakekeeper/internal/provider/api"
	"github.com/lakekeeper/terraform-provider-lakekeeper/internal/provider/testutil"
)

func TestAccDataLakekeeperRoleMembers_basic(t *testing.T) {
	project := testutil.CreateProject(t)
	outer := testutil.CreateRole(t, project.ID)
	inner := testutil.CreateRole(t, project.ID)
	user := testutil.CreateUser(t, fmt.Sprintf("oidc~%s", acctest.RandString(32)))

	ctx := context.Background()
	addMember := func(roleID, memberType, memberID string) {
		t.Helper()
		if err := testutil.TestLakekeeperClient.AddRoleMember(ctx, project.ID, roleID, api.RoleMemberRef{
			Type: memberType,
			ID:   memberID,
		}); err != nil {
			t.Fatalf("could not seed %s member %s on role %s: %v", memberType, memberID, roleID, err)
		}
		t.Cleanup(func() {
			if err := testutil.TestLakekeeperClient.RemoveRoleMember(context.Background(), project.ID, roleID, memberType, memberID); err != nil {
				t.Errorf("could not remove seeded %s member %s from role %s: %v", memberType, memberID, roleID, err)
			}
		})
	}
	addMember(outer.ID, api.RoleMemberTypeRole, inner.ID)
	addMember(inner.ID, api.RoleMemberTypeUser, user.ID)

	directConfig := fmt.Sprintf(`
		data "lakekeeper_role_members" "direct" {
			project_id = %q
			role_id    = %q
		}
	`, project.ID, outer.ID)
	filterConfig := fmt.Sprintf(`
		data "lakekeeper_role_members" "direct" {
			project_id = %q
			role_id    = %q
		}
		data "lakekeeper_role_members" "users" {
			project_id  = %q
			role_id     = %q
			member_type = "user"
		}
	`, project.ID, outer.ID, project.ID, inner.ID)
	transitiveConfig := fmt.Sprintf(`
		data "lakekeeper_role_members" "transitive" {
			project_id = %q
			role_id    = %q
			transitive = true
		}
	`, project.ID, outer.ID)

	steps := []resource.TestStep{
		{
			Config: directConfig,
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr("data.lakekeeper_role_members.direct", "project_id", project.ID),
				resource.TestCheckResourceAttr("data.lakekeeper_role_members.direct", "role_id", outer.ID),
				resource.TestCheckResourceAttr("data.lakekeeper_role_members.direct", "transitive", "false"),
				resource.TestCheckResourceAttr("data.lakekeeper_role_members.direct", "members.#", "1"),
				resource.TestCheckResourceAttr("data.lakekeeper_role_members.direct", "members.0.type", api.RoleMemberTypeRole),
				resource.TestCheckResourceAttr("data.lakekeeper_role_members.direct", "members.0.id", inner.ID),
				resource.TestCheckResourceAttr("data.lakekeeper_role_members.direct", "members.0.name", inner.Name),
				resource.TestCheckResourceAttr("data.lakekeeper_role_members.direct", "members.0.ident", inner.Ident),
			),
		},
		{
			Config: filterConfig,
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr("data.lakekeeper_role_members.users", "members.#", "1"),
				resource.TestCheckResourceAttr("data.lakekeeper_role_members.users", "members.0.type", api.RoleMemberTypeUser),
				resource.TestCheckResourceAttr("data.lakekeeper_role_members.users", "members.0.id", user.ID),
				resource.TestCheckResourceAttr("data.lakekeeper_role_members.users", "members.0.name", user.Name),
				resource.TestCheckResourceAttr("data.lakekeeper_role_members.users", "members.0.email", *user.Email),
				resource.TestCheckResourceAttr("data.lakekeeper_role_members.users", "members.0.user_type", api.UserTypeHuman),
			),
		},
	}

	// Transitive membership needs catalog-managed role assignments; OpenFGA
	// answers 501. Detect that at run time and assert the documented error on
	// such servers, or the transitive members on servers that support it.
	_, probeErr := testutil.TestLakekeeperClient.ListRoleTransitiveMembers(ctx, project.ID, outer.ID, api.RoleMemberListOptions{})
	if api.StatusCode(probeErr) == http.StatusNotImplemented {
		steps = append(steps, resource.TestStep{
			Config:      transitiveConfig,
			ExpectError: regexp.MustCompile("transitive = false"),
		})
	} else {
		if probeErr != nil {
			t.Fatalf("could not probe transitive role members: %v", probeErr)
		}
		steps = append(steps, resource.TestStep{
			Config: transitiveConfig,
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr("data.lakekeeper_role_members.transitive", "transitive", "true"),
				resource.TestCheckResourceAttr("data.lakekeeper_role_members.transitive", "members.#", "2"),
				resource.TestCheckResourceAttr("data.lakekeeper_role_members.transitive", "members.0.type", api.RoleMemberTypeRole),
				resource.TestCheckResourceAttr("data.lakekeeper_role_members.transitive", "members.0.id", inner.ID),
				resource.TestCheckResourceAttr("data.lakekeeper_role_members.transitive", "members.0.name", inner.Name),
				resource.TestCheckResourceAttr("data.lakekeeper_role_members.transitive", "members.1.type", api.RoleMemberTypeUser),
				resource.TestCheckResourceAttr("data.lakekeeper_role_members.transitive", "members.1.id", user.ID),
				resource.TestCheckResourceAttr("data.lakekeeper_role_members.transitive", "members.1.name", user.Name),
			),
		})
	}

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps:                    steps,
	})
}
