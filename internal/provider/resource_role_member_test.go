//go:build acceptance

package provider

import (
	"context"
	"fmt"
	"net/http"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/lakekeeper/terraform-provider-lakekeeper/internal/provider/api"
	"github.com/lakekeeper/terraform-provider-lakekeeper/internal/provider/testutil"
)

func TestAccLakekeeperRoleMember_basic(t *testing.T) {
	project := testutil.CreateProject(t)
	user := testutil.CreateUser(t, fmt.Sprintf("oidc~%s", acctest.RandString(32)))
	otherUser := testutil.CreateUser(t, fmt.Sprintf("oidc~%s", acctest.RandString(32)))
	role := testutil.CreateRole(t, project.ID)

	config := func(memberID string) string {
		return fmt.Sprintf(`
			resource "lakekeeper_role_member" "test" {
				project_id  = "%s"
				role_id     = "%s"
				member_type = "user"
				member_id   = "%s"
			}
		`, project.ID, role.ID, memberID)
	}

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckLakekeeperRoleMemberDestroy,
		Steps: []resource.TestStep{
			{
				Config: config(user.ID),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("lakekeeper_role_member.test", "id", project.ID+"/"+role.ID+"/user/"+user.ID),
					resource.TestCheckResourceAttr("lakekeeper_role_member.test", "project_id", project.ID),
					resource.TestCheckResourceAttr("lakekeeper_role_member.test", "role_id", role.ID),
					resource.TestCheckResourceAttr("lakekeeper_role_member.test", "member_type", "user"),
					resource.TestCheckResourceAttr("lakekeeper_role_member.test", "member_id", user.ID),
				),
			},
			// Verify import
			{
				ResourceName:      "lakekeeper_role_member.test",
				ImportState:       true,
				ImportStateVerify: true,
			},
			// Changing the member replaces the membership.
			{
				Config: config(otherUser.ID),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("lakekeeper_role_member.test", plancheck.ResourceActionReplace),
					},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("lakekeeper_role_member.test", "id", project.ID+"/"+role.ID+"/user/"+otherUser.ID),
					resource.TestCheckResourceAttr("lakekeeper_role_member.test", "project_id", project.ID),
					resource.TestCheckResourceAttr("lakekeeper_role_member.test", "role_id", role.ID),
					resource.TestCheckResourceAttr("lakekeeper_role_member.test", "member_type", "user"),
					resource.TestCheckResourceAttr("lakekeeper_role_member.test", "member_id", otherUser.ID),
				),
			},
			// Verify import
			{
				ResourceName:      "lakekeeper_role_member.test",
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

// A user ID containing "/" must survive import parsing, the add request and
// the path-escaped remove request.
func TestAccLakekeeperRoleMember_userIDWithSlash(t *testing.T) {
	project := testutil.CreateProject(t)
	userID := fmt.Sprintf("oidc~%s/%s", acctest.RandString(8), acctest.RandString(8))
	user := testutil.CreateUser(t, userID)
	role := testutil.CreateRole(t, project.ID)

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckLakekeeperRoleMemberDestroy,
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(`
					resource "lakekeeper_role_member" "test" {
						project_id  = "%s"
						role_id     = "%s"
						member_type = "user"
						member_id   = "%s"
					}
				`, project.ID, role.ID, user.ID),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("lakekeeper_role_member.test", "id", project.ID+"/"+role.ID+"/user/"+user.ID),
					resource.TestCheckResourceAttr("lakekeeper_role_member.test", "member_id", user.ID),
				),
			},
			// Verify import
			{
				ResourceName:      "lakekeeper_role_member.test",
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

func TestAccLakekeeperRoleMember_roleMember(t *testing.T) {
	project := testutil.CreateProject(t)
	memberRole := testutil.CreateRole(t, project.ID)
	role := testutil.CreateRole(t, project.ID)

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckLakekeeperRoleMemberDestroy,
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(`
					resource "lakekeeper_role_member" "test" {
						project_id  = "%s"
						role_id     = "%s"
						member_type = "role"
						member_id   = "%s"
					}
				`, project.ID, role.ID, memberRole.ID),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("lakekeeper_role_member.test", "id", project.ID+"/"+role.ID+"/role/"+memberRole.ID),
					resource.TestCheckResourceAttr("lakekeeper_role_member.test", "project_id", project.ID),
					resource.TestCheckResourceAttr("lakekeeper_role_member.test", "role_id", role.ID),
					resource.TestCheckResourceAttr("lakekeeper_role_member.test", "member_type", "role"),
					resource.TestCheckResourceAttr("lakekeeper_role_member.test", "member_id", memberRole.ID),
				),
			},
			// Verify import
			{
				ResourceName:      "lakekeeper_role_member.test",
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

// Create refuses a membership the role already has; importing it first brings
// the membership under Terraform.
func TestAccLakekeeperRoleMember_refusesExisting(t *testing.T) {
	project := testutil.CreateProject(t)
	user := testutil.CreateUser(t, fmt.Sprintf("oidc~%s", acctest.RandString(32)))
	role := testutil.CreateRole(t, project.ID)

	if err := testutil.TestLakekeeperClient.AddRoleMember(context.Background(), project.ID, role.ID, api.RoleMemberRef{
		Type: api.RoleMemberTypeUser,
		ID:   user.ID,
	}); err != nil {
		t.Fatalf("could not seed role member: %v", err)
	}
	t.Cleanup(func() {
		if err := testutil.TestLakekeeperClient.RemoveRoleMember(context.Background(), project.ID, role.ID, api.RoleMemberTypeUser, user.ID); err != nil {
			t.Errorf("could not cleanup seeded role member: %v", err)
		}
	})

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckLakekeeperRoleMemberDestroy,
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(`
					resource "lakekeeper_role_member" "test" {
						project_id  = "%s"
						role_id     = "%s"
						member_type = "user"
						member_id   = "%s"
					}
				`, project.ID, role.ID, user.ID),
				ExpectError: regexp.MustCompile("already.*member|terraform import"),
			},
		},
	})
}

// Removing the membership outside Terraform removes it from state on refresh,
// so the next plan recreates it.
func TestAccLakekeeperRoleMember_disappears(t *testing.T) {
	project := testutil.CreateProject(t)
	user := testutil.CreateUser(t, fmt.Sprintf("oidc~%s", acctest.RandString(32)))
	role := testutil.CreateRole(t, project.ID)

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckLakekeeperRoleMemberDestroy,
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(`
					resource "lakekeeper_role_member" "test" {
						project_id  = "%s"
						role_id     = "%s"
						member_type = "user"
						member_id   = "%s"
					}
				`, project.ID, role.ID, user.ID),
				Check: testAccDeleteOutOfBand("lakekeeper_role_member.test", func(ctx context.Context, id string) error {
					projectID, roleID, memberType, memberID, err := parseRoleMemberID(id)
					if err != nil {
						return err
					}
					return testutil.TestLakekeeperClient.RemoveRoleMember(ctx, projectID, roleID, memberType, memberID)
				}),
				ExpectNonEmptyPlan: true,
				ConfigPlanChecks:   testAccExpectAfterRefresh(plancheck.ResourceActionCreate, "lakekeeper_role_member.test"),
			},
		},
	})
}

// Deleting the role outside Terraform removes both the role and its membership
// from state on refresh, so the next plan recreates both.
func TestAccLakekeeperRoleMember_scopeDisappears(t *testing.T) {
	project := testutil.CreateProject(t)
	user := testutil.CreateUser(t, fmt.Sprintf("oidc~%s", acctest.RandString(32)))
	rName := acctest.RandString(8)

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckLakekeeperRoleMemberDestroy,
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(`
					resource "lakekeeper_role" "scope" {
						name       = "%s"
						project_id = "%s"
					}
					resource "lakekeeper_role_member" "test" {
						project_id  = lakekeeper_role.scope.project_id
						role_id     = lakekeeper_role.scope.role_id
						member_type = "user"
						member_id   = "%s"
					}
				`, rName, project.ID, user.ID),
				Check: testAccDeleteOutOfBand("lakekeeper_role.scope", func(ctx context.Context, id string) error {
					projectID, roleID, err := splitInternalID(types.StringValue(id))
					if err != nil {
						return err
					}
					return testutil.TestLakekeeperClient.DeleteRole(ctx, projectID, roleID)
				}),
				ExpectNonEmptyPlan: true,
				ConfigPlanChecks:   testAccExpectAfterRefresh(plancheck.ResourceActionCreate, "lakekeeper_role.scope", "lakekeeper_role_member.test"),
			},
		},
	})
}

func testAccCheckLakekeeperRoleMemberDestroy(s *terraform.State) error {
	ctx := context.Background()
	for _, rs := range s.RootModule().Resources {
		if rs.Type != "lakekeeper_role_member" {
			continue
		}

		projectID, roleID, memberType, memberID, err := parseRoleMemberID(rs.Primary.ID)
		if err != nil {
			return err
		}

		page, err := testutil.TestLakekeeperClient.ListRoleMembers(ctx, projectID, roleID, api.RoleMemberListOptions{})
		if err != nil {
			// The role is gone, and its memberships with it. Under OpenFGA a
			// deleted role answers 403, so confirm with RoleExists.
			if api.IsNotFound(err) {
				continue
			}
			if api.StatusCode(err) == http.StatusForbidden {
				exists, checkErr := testutil.TestLakekeeperClient.RoleExists(ctx, roleID)
				if checkErr == nil && !exists {
					continue
				}
			}
			return fmt.Errorf("could not list role members to check destroy, %w", err)
		}

		for _, member := range page.Members {
			if member.Type == memberType && member.ID == memberID {
				return fmt.Errorf("role member %s %s still exists on role %s in project %s", memberType, memberID, roleID, projectID)
			}
		}
	}
	return nil
}
