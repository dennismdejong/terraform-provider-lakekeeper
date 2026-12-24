//go:build acceptance

package provider

import (
	"context"
	"fmt"
	"regexp"
	"testing"

	"github.com/lakekeeper/terraform-provider-lakekeeper/internal/provider/api"
	"github.com/lakekeeper/terraform-provider-lakekeeper/internal/provider/testutil"

	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

func TestAccLakekeeperRole_basic(t *testing.T) {

	rName := acctest.RandString(8)
	rDescription := acctest.RandString(32)

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckLakekeeperRoleDestroy,
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(`
				data "lakekeeper_default_project" "default" {}			
				resource "lakekeeper_role" "foo" {
				  name = "%s"
				  project_id = data.lakekeeper_default_project.default.id
				}
				`, rName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("lakekeeper_role.foo", "name", rName),
					resource.TestCheckResourceAttr("lakekeeper_role.foo", "project_id", "00000000-0000-0000-0000-000000000000"),
					resource.TestCheckNoResourceAttr("lakekeeper_role.foo", "description"),
					resource.TestCheckResourceAttrSet("lakekeeper_role.foo", "id"),
					resource.TestCheckResourceAttrSet("lakekeeper_role.foo", "role_id"),
					resource.TestCheckResourceAttrSet("lakekeeper_role.foo", "created_at"),
					resource.TestCheckResourceAttr("lakekeeper_role.foo", "provider_id", "lakekeeper"),
					resource.TestCheckResourceAttrPair("lakekeeper_role.foo", "source_id", "lakekeeper_role.foo", "role_id"),
					resource.TestMatchResourceAttr("lakekeeper_role.foo", "ident", regexp.MustCompile(`^lakekeeper~`)),
				),
			},
			// Verify import
			{
				ResourceName:      "lakekeeper_role.foo",
				ImportState:       true,
				ImportStateVerify: true,
			},
			// Update resource
			{
				Config: fmt.Sprintf(`
				data "lakekeeper_default_project" "default" {}		
				resource "lakekeeper_role" "foo" {
				  name = "%s"
				  project_id = data.lakekeeper_default_project.default.id
				  description = "%s"
				}
				`, rName, rDescription),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("lakekeeper_role.foo", "name", rName),
					resource.TestCheckResourceAttr("lakekeeper_role.foo", "description", rDescription),
					resource.TestCheckResourceAttr("lakekeeper_role.foo", "project_id", "00000000-0000-0000-0000-000000000000"),
					resource.TestCheckResourceAttrSet("lakekeeper_role.foo", "id"),
					resource.TestCheckResourceAttrSet("lakekeeper_role.foo", "role_id"),
					resource.TestCheckResourceAttrSet("lakekeeper_role.foo", "created_at"),
					resource.TestCheckResourceAttrSet("lakekeeper_role.foo", "updated_at"),
				),
			},
			// Verify import
			{
				ResourceName:      "lakekeeper_role.foo",
				ImportState:       true,
				ImportStateVerify: true,
			},
			// Rename resource
			{
				Config: fmt.Sprintf(`
				data "lakekeeper_default_project" "default" {}		
				resource "lakekeeper_role" "foo" {
				  name = "new-name"
				  project_id = data.lakekeeper_default_project.default.id
				  description = "%s"
				}
				`, rDescription),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("lakekeeper_role.foo", "name", "new-name"),
					resource.TestCheckResourceAttr("lakekeeper_role.foo", "description", rDescription),
					resource.TestCheckResourceAttr("lakekeeper_role.foo", "project_id", "00000000-0000-0000-0000-000000000000"),
					resource.TestCheckResourceAttrSet("lakekeeper_role.foo", "id"),
					resource.TestCheckResourceAttrSet("lakekeeper_role.foo", "role_id"),
					resource.TestCheckResourceAttrSet("lakekeeper_role.foo", "created_at"),
					resource.TestCheckResourceAttrSet("lakekeeper_role.foo", "updated_at"),
				),
			},
			// Verify import
			{
				ResourceName:      "lakekeeper_role.foo",
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

func TestAccLakekeeperRole_duplicate(t *testing.T) {

	rName := acctest.RandString(8)

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckLakekeeperRoleDestroy,
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(`	
				data "lakekeeper_default_project" "default" {}				
				resource "lakekeeper_role" "foo" {
				  project_id = data.lakekeeper_default_project.default.id
				  name = "%s"
				}				
				resource "lakekeeper_role" "toto" {
				  project_id = data.lakekeeper_default_project.default.id
				  name = "%s"
				}
				`, rName, rName),
				ExpectError: regexp.MustCompile("Role(Name)?AlreadyExists"),
			},
		},
	})
}

func TestAccLakekeeperRole_project(t *testing.T) {

	rName := acctest.RandString(8)
	project := testutil.CreateProject(t)

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckLakekeeperRoleDestroy,
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(`	
				data "lakekeeper_default_project" "default" {}				
				resource "lakekeeper_role" "foo" {
				  name = "%s"
				  project_id = data.lakekeeper_default_project.default.id
				}				
				resource "lakekeeper_role" "toto" {
				  name = "%s"
				  project_id = "%s"
				}
				`, rName, rName, project.ID),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("lakekeeper_role.foo", "name", rName),
					resource.TestCheckResourceAttr("lakekeeper_role.foo", "project_id", "00000000-0000-0000-0000-000000000000"),
					resource.TestCheckNoResourceAttr("lakekeeper_role.foo", "description"),
					resource.TestCheckResourceAttrSet("lakekeeper_role.foo", "id"),
					resource.TestCheckResourceAttrSet("lakekeeper_role.foo", "role_id"),
					resource.TestCheckResourceAttrSet("lakekeeper_role.foo", "created_at"),
					resource.TestCheckResourceAttr("lakekeeper_role.toto", "name", rName),
					resource.TestCheckResourceAttr("lakekeeper_role.toto", "project_id", project.ID),
					resource.TestCheckNoResourceAttr("lakekeeper_role.toto", "description"),
					resource.TestCheckResourceAttrSet("lakekeeper_role.toto", "id"),
					resource.TestCheckResourceAttrSet("lakekeeper_role.toto", "role_id"),
					resource.TestCheckResourceAttrSet("lakekeeper_role.toto", "project_id"),
					resource.TestCheckResourceAttrSet("lakekeeper_role.toto", "created_at"),
				),
			},
			// Verify import
			{
				ResourceName:      "lakekeeper_role.foo",
				ImportState:       true,
				ImportStateVerify: true,
			},
			// Verify import
			{
				ResourceName:      "lakekeeper_role.toto",
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

// A role deleted outside Terraform leaves state on refresh, so the next plan
// recreates it instead of failing.
func TestAccLakekeeperRole_disappears(t *testing.T) {
	rName := acctest.RandString(8)

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckLakekeeperRoleDestroy,
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(`
				data "lakekeeper_default_project" "default" {}
				resource "lakekeeper_role" "foo" {
				  name = "%s"
				  project_id = data.lakekeeper_default_project.default.id
				}
				`, rName),
				Check: testAccDeleteOutOfBand("lakekeeper_role.foo", func(ctx context.Context, id string) error {
					projectID, roleID, err := splitInternalID(types.StringValue(id))
					if err != nil {
						return err
					}
					return testutil.TestLakekeeperClient.DeleteRole(ctx, projectID, roleID)
				}),
				ExpectNonEmptyPlan: true,
				ConfigPlanChecks:   testAccExpectAfterRefresh(plancheck.ResourceActionCreate, "lakekeeper_role.foo"),
			},
		},
	})
}

// Moving a role to another project replaces it: the API cannot move a role.
func TestAccLakekeeperRole_projectChangeReplaces(t *testing.T) {
	rName := acctest.RandString(8)
	project := testutil.CreateProject(t)

	config := func(projectID string) string {
		return fmt.Sprintf(`
		resource "lakekeeper_role" "foo" {
		  name = "%s"
		  project_id = "%s"
		}
		`, rName, projectID)
	}

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckLakekeeperRoleDestroy,
		Steps: []resource.TestStep{
			{
				Config: config("00000000-0000-0000-0000-000000000000"),
				Check:  resource.TestCheckResourceAttr("lakekeeper_role.foo", "project_id", "00000000-0000-0000-0000-000000000000"),
			},
			{
				Config: config(project.ID),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("lakekeeper_role.foo", plancheck.ResourceActionReplace),
					},
				},
				Check: resource.TestCheckResourceAttr("lakekeeper_role.foo", "project_id", project.ID),
			},
		},
	})
}

// Managing source_system: create sends the pair, a differing block updates in
// place, and removing the block stops management without resetting the server
// values.
func TestAccLakekeeperRole_sourceSystem(t *testing.T) {
	rName := acctest.RandomWithPrefix("role")
	project := testutil.CreateProject(t)
	source1 := acctest.RandString(12)
	source2 := acctest.RandString(12)

	config := func(sourceID string, withBlock bool) string {
		if !withBlock {
			return fmt.Sprintf(`
			resource "lakekeeper_role" "foo" {
			  name = %q
			  project_id = %q
			}
			`, rName, project.ID)
		}
		return fmt.Sprintf(`
		resource "lakekeeper_role" "foo" {
		  name = %q
		  project_id = %q
		  source_system = {
		    provider_id = "lakekeeper"
		    source_id = %q
		  }
		}
		`, rName, project.ID, sourceID)
	}

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckLakekeeperRoleDestroy,
		Steps: []resource.TestStep{
			// Create with a source system on a non-default project.
			{
				Config: config(source1, true),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("lakekeeper_role.foo", "name", rName),
					resource.TestCheckResourceAttr("lakekeeper_role.foo", "project_id", project.ID),
					resource.TestCheckResourceAttr("lakekeeper_role.foo", "provider_id", "lakekeeper"),
					resource.TestCheckResourceAttr("lakekeeper_role.foo", "source_id", source1),
					resource.TestCheckResourceAttr("lakekeeper_role.foo", "ident", "lakekeeper~"+source1),
					resource.TestCheckResourceAttr("lakekeeper_role.foo", "source_system.provider_id", "lakekeeper"),
					resource.TestCheckResourceAttr("lakekeeper_role.foo", "source_system.source_id", source1),
					resource.TestCheckResourceAttrSet("lakekeeper_role.foo", "role_id"),
				),
			},
			// Import fills computed metadata and leaves source_system null.
			{
				ResourceName:            "lakekeeper_role.foo",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"source_system"},
			},
			// A differing block updates the server source system in place.
			{
				Config: config(source2, true),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("lakekeeper_role.foo", plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("lakekeeper_role.foo", "provider_id", "lakekeeper"),
					resource.TestCheckResourceAttr("lakekeeper_role.foo", "source_id", source2),
					resource.TestCheckResourceAttr("lakekeeper_role.foo", "ident", "lakekeeper~"+source2),
					resource.TestCheckResourceAttr("lakekeeper_role.foo", "source_system.provider_id", "lakekeeper"),
					resource.TestCheckResourceAttr("lakekeeper_role.foo", "source_system.source_id", source2),
				),
			},
			// Removing the block stops management without resetting the server.
			{
				Config: config("", false),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("lakekeeper_role.foo", plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckNoResourceAttr("lakekeeper_role.foo", "source_system"),
					resource.TestCheckResourceAttr("lakekeeper_role.foo", "provider_id", "lakekeeper"),
					resource.TestCheckResourceAttr("lakekeeper_role.foo", "source_id", source2),
					resource.TestCheckResourceAttr("lakekeeper_role.foo", "ident", "lakekeeper~"+source2),
					resource.TestCheckResourceAttr("lakekeeper_role.foo", "name", rName),
					resource.TestCheckResourceAttr("lakekeeper_role.foo", "project_id", project.ID),
				),
			},
		},
	})
}

// A matching source_system block added after import applies without an API
// write, even though import leaves the block null.
func TestAccLakekeeperRole_sourceSystemAfterImport(t *testing.T) {
	project := testutil.CreateProject(t)

	role, err := testutil.TestLakekeeperClient.CreateRole(t.Context(), project.ID, api.RoleRequest{
		Name: acctest.RandomWithPrefix("role"),
	})
	if err != nil {
		t.Fatalf("could not create test role: %v", err)
	}
	t.Cleanup(func() {
		if err := testutil.TestLakekeeperClient.DeleteRole(context.Background(), project.ID, role.ID); err != nil && !api.IsNotFound(err) {
			t.Fatalf("could not cleanup test role: %v", err)
		}
	})

	config := fmt.Sprintf(`
	resource "lakekeeper_role" "foo" {
	  name = %q
	  project_id = %q
	  source_system = {
	    provider_id = %q
	    source_id = %q
	  }
	}
	`, role.Name, role.ProjectID, role.ProviderID, role.SourceID)

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckLakekeeperRoleDestroy,
		Steps: []resource.TestStep{
			// Import the pre-existing role. Import leaves source_system null,
			// so the persisted state lacks the block.
			{
				Config:             config,
				ResourceName:       "lakekeeper_role.foo",
				ImportState:        true,
				ImportStateId:      role.ProjectID + "/" + role.ID,
				ImportStatePersist: true,
				ImportStateCheck: func(states []*terraform.InstanceState) error {
					if len(states) != 1 {
						return fmt.Errorf("imported %d states, want 1", len(states))
					}
					attrs := states[0].Attributes
					if attrs["provider_id"] != role.ProviderID || attrs["source_id"] != role.SourceID || attrs["ident"] != role.Ident {
						return fmt.Errorf("imported metadata provider_id=%q source_id=%q ident=%q, want %q, %q, %q",
							attrs["provider_id"], attrs["source_id"], attrs["ident"], role.ProviderID, role.SourceID, role.Ident)
					}
					if count := attrs["source_system.#"]; count != "" && count != "0" {
						return fmt.Errorf("imported source_system.# = %q, want none", count)
					}
					return nil
				},
			},
			// Re-applying the matching block restores it in state without
			// changing the server's source system (no PUT, so no error even on
			// a role the server would refuse to change).
			{
				Config: config,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("lakekeeper_role.foo", plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("lakekeeper_role.foo", "provider_id", role.ProviderID),
					resource.TestCheckResourceAttr("lakekeeper_role.foo", "source_id", role.SourceID),
					resource.TestCheckResourceAttr("lakekeeper_role.foo", "ident", role.Ident),
					resource.TestCheckResourceAttr("lakekeeper_role.foo", "source_system.provider_id", role.ProviderID),
					resource.TestCheckResourceAttr("lakekeeper_role.foo", "source_system.source_id", role.SourceID),
				),
			},
		},
	})
}

func testAccCheckLakekeeperRoleDestroy(s *terraform.State) error {
	for _, rs := range s.RootModule().Resources {
		if rs.Type != "lakekeeper_role" {
			continue
		}

		projectID, roleID, err := splitInternalID(types.StringValue(rs.Primary.ID))
		if err != nil {
			return err
		}

		_, err = testutil.TestLakekeeperClient.GetRole(context.Background(), projectID, roleID)
		if err == nil {
			return fmt.Errorf("Role with id %s still exists", rs.Primary.ID)
		}
		return nil
	}
	return nil
}
