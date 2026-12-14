//go:build acceptance

package provider

import (
	"context"
	"fmt"
	"math/rand"
	"regexp"
	"testing"

	"github.com/apache/iceberg-go/catalog"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/lakekeeper/terraform-provider-lakekeeper/internal/provider/api"
	"github.com/lakekeeper/terraform-provider-lakekeeper/internal/provider/testutil"
)

func TestAccLakekeeperViewRoleAssignment_basic(t *testing.T) {
	project := testutil.CreateProject(t)
	warehouse := testutil.CreateWarehouse(t, project.ID, fmt.Sprintf("key-prefix-%d", rand.Int()))
	namespace := acctest.RandString(8)
	testutil.CreateNamespace(t, project.ID, warehouse, namespace)
	viewID := testutil.CreateView(t, project.ID, warehouse, namespace, acctest.RandString(8))
	role := testutil.CreateRole(t, project.ID)
	address := "lakekeeper_view_role_assignment.test"

	config := func(grants string) string {
		return fmt.Sprintf(`
			resource "lakekeeper_view_role_assignment" "test" {
				warehouse_id = "%s"
				view_id      = "%s"
				role_id      = "%s"
				assignments  = [%s]
			}
		`, warehouse.ID, viewID, role.ID, grants)
	}
	checkGrants := func(grants ...string) resource.TestCheckFunc {
		checks := []resource.TestCheckFunc{
			resource.TestCheckResourceAttr(address, "id", warehouse.ID+"/"+viewID+"/"+role.ID),
			resource.TestCheckResourceAttr(address, "warehouse_id", warehouse.ID),
			resource.TestCheckResourceAttr(address, "view_id", viewID),
			resource.TestCheckResourceAttr(address, "role_id", role.ID),
			resource.TestCheckResourceAttr(address, "assignments.#", fmt.Sprint(len(grants))),
		}
		for _, g := range grants {
			checks = append(checks, resource.TestCheckTypeSetElemAttr(address, "assignments.*", g))
		}
		return resource.ComposeAggregateTestCheckFunc(checks...)
	}
	importStep := resource.TestStep{ResourceName: address, ImportState: true, ImportStateVerify: true}

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckLakekeeperViewRoleAssignmentDestroy,
		Steps: []resource.TestStep{
			{Config: config(`"select"`), Check: checkGrants("select")},
			importStep,
			// Revokes select and grants describe and modify in one request.
			{Config: config(`"describe", "modify"`), Check: checkGrants("describe", "modify")},
			importStep,
			{
				Config: fmt.Sprintf(`
					resource "lakekeeper_view_role_assignment" "test" {
						warehouse_id = "%s"
						view_id      = "not-a-uuid"
						role_id      = "%s"
						assignments  = ["select"]
					}
				`, warehouse.ID, role.ID),
				ExpectError: regexp.MustCompile("Attribute view_id must be a UUID"),
			},
			{Config: config(``), Check: checkGrants()},
			importStep,
		},
	})
}

// When the view is dropped outside Terraform, its grants go with it: the
// assignment leaves state on refresh instead of failing every plan.
func TestAccLakekeeperViewRoleAssignment_scopeDisappears(t *testing.T) {
	project := testutil.CreateProject(t)
	warehouse := testutil.CreateWarehouse(t, project.ID, fmt.Sprintf("key-prefix-%d", rand.Int()))
	namespace := acctest.RandString(8)
	testutil.CreateNamespace(t, project.ID, warehouse, namespace)
	viewName := acctest.RandString(8)
	viewID := testutil.CreateView(t, project.ID, warehouse, namespace, viewName)
	role := testutil.CreateRole(t, project.ID)
	address := "lakekeeper_view_role_assignment.test"

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckLakekeeperViewRoleAssignmentDestroy,
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(`
					resource "lakekeeper_view_role_assignment" "test" {
						warehouse_id = "%s"
						view_id      = "%s"
						role_id      = "%s"
						assignments  = ["select"]
					}
				`, warehouse.ID, viewID, role.ID),
			},
			{
				PreConfig: func() {
					ctx := context.Background()
					cat, err := testutil.TestLakekeeperClient.Catalog(ctx, project.ID, warehouse.Name)
					if err != nil {
						t.Fatalf("could not create catalog client: %v", err)
					}
					if err := cat.DropView(ctx, catalog.ToIdentifier(namespace, viewName)); err != nil {
						t.Fatalf("could not drop view outside Terraform: %v", err)
					}
				},
				RefreshState:       true,
				ExpectNonEmptyPlan: true,
				RefreshPlanChecks: resource.RefreshPlanChecks{
					PostRefresh: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(address, plancheck.ResourceActionCreate),
					},
				},
				Check: func(s *terraform.State) error {
					if _, ok := s.RootModule().Resources[address]; ok {
						return fmt.Errorf("%s is still in state after its view was dropped outside Terraform", address)
					}
					return nil
				},
			},
		},
	})
}

func testAccCheckLakekeeperViewRoleAssignmentDestroy(s *terraform.State) error {
	for _, rs := range s.RootModule().Resources {
		if rs.Type != "lakekeeper_view_role_assignment" {
			continue
		}
		parts, err := viewRoleAssignment.parseID(rs.Primary.ID)
		if err != nil {
			return err
		}
		warehouseID, viewID, roleID := parts[0], parts[1], parts[2]
		assignments, err := testutil.TestLakekeeperClient.GetViewAssignments(context.Background(), warehouseID, viewID)
		if err != nil {
			if _, perr := testutil.TestLakekeeperClient.GetViewProtection(context.Background(), warehouseID, viewID); api.IsNotFound(perr) {
				continue
			}
		}
		if err != nil {
			return fmt.Errorf("could not list view assignments to check destroy, %w", err)
		}
		for _, v := range assignments {
			if v.Assignee.ID == roleID && v.Assignee.Type == api.AssigneeTypeRole {
				return fmt.Errorf("view assignment still exists")
			}
		}
	}
	return nil
}
