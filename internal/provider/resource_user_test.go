//go:build acceptance

package provider

import (
	"context"
	"fmt"
	"regexp"
	"testing"

	"github.com/lakekeeper/terraform-provider-lakekeeper/internal/provider/testutil"

	"github.com/hashicorp/terraform-plugin-testing/compare"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

func TestAccLakekeeperUser_basic(t *testing.T) {

	rID := acctest.RandomWithPrefix("oidc~")
	rName := acctest.RandString(8)
	rUpdatedName := acctest.RandString(12)

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckLakekeeperUserDestroy,
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(`				
				resource "lakekeeper_user" "foo" {
				  id = "%s"
				  name = "%s"
				  email = "%s@local.local"
				  user_type = "human"
				}
				`, rID, rName, rName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("lakekeeper_user.foo", "id", rID),
					resource.TestCheckResourceAttr("lakekeeper_user.foo", "name", rName),
					resource.TestCheckResourceAttr("lakekeeper_user.foo", "email", rName+"@local.local"),
					resource.TestCheckResourceAttr("lakekeeper_user.foo", "user_type", "human"),
					resource.TestCheckResourceAttr("lakekeeper_user.foo", "last_updated_with", "create-endpoint"),
					resource.TestCheckResourceAttrSet("lakekeeper_user.foo", "created_at"),
				),
			},
			// Verify import
			{
				ResourceName:      "lakekeeper_user.foo",
				ImportState:       true,
				ImportStateVerify: true,
			},
			// Update User in place, through the update endpoint.
			{
				Config: fmt.Sprintf(`				
				resource "lakekeeper_user" "foo" {
				  id = "%s"
				  name = "%s"
				  email = "%s@local.local"
				  user_type = "application"
				}
				`, rID, rUpdatedName, rUpdatedName),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("lakekeeper_user.foo", plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("lakekeeper_user.foo", "id", rID),
					resource.TestCheckResourceAttr("lakekeeper_user.foo", "name", rUpdatedName),
					resource.TestCheckResourceAttr("lakekeeper_user.foo", "email", rUpdatedName+"@local.local"),
					resource.TestCheckResourceAttr("lakekeeper_user.foo", "user_type", "application"),
					resource.TestCheckResourceAttr("lakekeeper_user.foo", "last_updated_with", "update-endpoint"),
					resource.TestCheckResourceAttrSet("lakekeeper_user.foo", "updated_at"),
					resource.TestCheckResourceAttrSet("lakekeeper_user.foo", "created_at"),
				),
			},
			// Verify import
			{
				ResourceName:      "lakekeeper_user.foo",
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

func TestAccLakekeeperUser_invalidID(t *testing.T) {

	rName := acctest.RandString(8)
	rID := acctest.RandString(12)

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			// Create user with wrong ID
			{
				Config: fmt.Sprintf(`				
				resource "lakekeeper_user" "failed" {
				  id = "%s"
				  name = "%s"
				  email = "%s@local.local"
				  user_type = "human"
				}
				`, rID, rName, rName),
				ExpectError: regexp.MustCompile("Invalid Attribute Value Match"),
			},
		},
	})
}

func TestAccLakekeeperUser_invalidType(t *testing.T) {

	rID := acctest.RandomWithPrefix("oidc~")
	rName := acctest.RandString(8)
	rType := acctest.RandString(8)

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			// Create user with wrong type
			{
				Config: fmt.Sprintf(`				
				resource "lakekeeper_user" "failed" {
				  id = "%s"
				  name = "%s"
				  email = "%s@local.local"
				  user_type = "%s"
				}
				`, rID, rName, rName, rType),
				ExpectError: regexp.MustCompile("Invalid Attribute Value Match"),
			},
			// Create user without type
			{
				Config: fmt.Sprintf(`			
				resource "lakekeeper_user" "failed" {
				  id = "%s"
				  name = "%s"
				  email = "%s@local.local"
				}
				`, rID, rName, rName),
				ExpectError: regexp.MustCompile("required"),
			},
		},
	})
}

// A user deleted outside Terraform leaves state on refresh, so the next plan
// recreates it instead of failing.
func TestAccLakekeeperUser_disappears(t *testing.T) {
	rID := acctest.RandomWithPrefix("oidc~")
	rName := acctest.RandString(8)

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckLakekeeperUserDestroy,
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(`
				resource "lakekeeper_user" "foo" {
				  id = "%s"
				  name = "%s"
				  user_type = "human"
				}
				`, rID, rName),
				Check: testAccDeleteOutOfBand("lakekeeper_user.foo", func(ctx context.Context, id string) error {
					return testutil.TestLakekeeperClient.DeleteUser(ctx, id)
				}),
				ExpectNonEmptyPlan: true,
				ConfigPlanChecks:   testAccExpectAfterRefresh(plancheck.ResourceActionCreate, "lakekeeper_user.foo"),
			},
		},
	})
}

// Changing a user's ID replaces it: the old user is deleted, not left behind
// next to a second one.
func TestAccLakekeeperUser_idChangeReplaces(t *testing.T) {
	rID := acctest.RandomWithPrefix("oidc~")
	rNewID := acctest.RandomWithPrefix("oidc~")
	rName := acctest.RandString(8)

	config := func(id string) string {
		return fmt.Sprintf(`
		resource "lakekeeper_user" "foo" {
		  id = "%s"
		  name = "%s"
		  user_type = "human"
		}
		`, id, rName)
	}

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckLakekeeperUserDestroy,
		Steps: []resource.TestStep{
			{
				Config: config(rID),
				Check:  resource.TestCheckResourceAttr("lakekeeper_user.foo", "id", rID),
			},
			{
				Config: config(rNewID),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("lakekeeper_user.foo", plancheck.ResourceActionReplace),
					},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("lakekeeper_user.foo", "id", rNewID),
					func(*terraform.State) error {
						if _, err := testutil.TestLakekeeperClient.GetUser(context.Background(), rID); err == nil {
							return fmt.Errorf("the user %s was left behind after its ID changed", rID)
						}
						return nil
					},
				),
			},
		},
	})
}

// Lakekeeper keeps a deleted user's row as a tombstone, so creating the same
// ID again answers 409 while Get answers 404. Applying after a delete must
// revive the user instead of failing.
func TestAccLakekeeperUser_recreateAfterDelete(t *testing.T) {
	rID := acctest.RandomWithPrefix("oidc~")
	rName := acctest.RandString(8)

	config := fmt.Sprintf(`
	resource "lakekeeper_user" "foo" {
	  id        = "%s"
	  name      = "%s"
	  user_type = "human"
	}
	`, rID, rName)

	// Reviving a tombstone keeps the original created_at.
	createdAt := statecheck.CompareValue(compare.ValuesSame())

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckLakekeeperUserDestroy,
		Steps: []resource.TestStep{
			{
				Config: config,
				ConfigStateChecks: []statecheck.StateCheck{
					createdAt.AddStateValue("lakekeeper_user.foo", tfjsonpath.New("created_at")),
				},
			},
			{
				PreConfig: func() {
					if err := testutil.TestLakekeeperClient.DeleteUser(context.Background(), rID); err != nil {
						t.Fatalf("deleting the user outside Terraform: %v", err)
					}
				},
				Config: config,
				Check:  resource.TestCheckResourceAttr("lakekeeper_user.foo", "id", rID),
				ConfigStateChecks: []statecheck.StateCheck{
					createdAt.AddStateValue("lakekeeper_user.foo", tfjsonpath.New("created_at")),
				},
			},
		},
	})
}

func testAccCheckLakekeeperUserDestroy(s *terraform.State) error {
	for _, rs := range s.RootModule().Resources {
		if rs.Type != "lakekeeper_user" {
			continue
		}

		_, err := testutil.TestLakekeeperClient.GetUser(context.Background(), rs.Primary.ID)
		if err == nil {
			return fmt.Errorf("User with id %s still exists", rs.Primary.ID)
		}
	}
	return nil
}
