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

func TestAccLakekeeperTableUserAssignment_basic(t *testing.T) {
	project := testutil.CreateProject(t)
	warehouse := testutil.CreateWarehouse(t, project.ID, fmt.Sprintf("key-prefix-%d", rand.Int()))
	namespace := acctest.RandString(8)
	testutil.CreateNamespace(t, project.ID, warehouse, namespace)
	tableID := testutil.CreateTable(t, project.ID, warehouse, namespace, acctest.RandString(8))
	user := testutil.CreateUser(t, fmt.Sprintf("oidc~%s", acctest.RandString(32)))
	address := "lakekeeper_table_user_assignment.test"

	config := func(grants string) string {
		return fmt.Sprintf(`
			resource "lakekeeper_table_user_assignment" "test" {
				warehouse_id = "%s"
				table_id     = "%s"
				user_id      = "%s"
				assignments  = [%s]
			}
		`, warehouse.ID, tableID, user.ID, grants)
	}
	checkGrants := func(grants ...string) resource.TestCheckFunc {
		checks := []resource.TestCheckFunc{
			resource.TestCheckResourceAttr(address, "id", warehouse.ID+"/"+tableID+"/"+user.ID),
			resource.TestCheckResourceAttr(address, "warehouse_id", warehouse.ID),
			resource.TestCheckResourceAttr(address, "table_id", tableID),
			resource.TestCheckResourceAttr(address, "user_id", user.ID),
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
		CheckDestroy:             testAccCheckLakekeeperTableUserAssignmentDestroy,
		Steps: []resource.TestStep{
			{Config: config(`"select"`), Check: checkGrants("select")},
			importStep,
			// Revokes select and grants describe and modify in one request.
			{Config: config(`"describe", "modify"`), Check: checkGrants("describe", "modify")},
			importStep,
			{
				Config: fmt.Sprintf(`
					resource "lakekeeper_table_user_assignment" "test" {
						warehouse_id = "%s"
						table_id     = "%s"
						user_id      = "alice"
						assignments  = ["select"]
					}
				`, warehouse.ID, tableID),
				ExpectError: regexp.MustCompile("Attribute user_id must be in the form"),
			},
			{Config: config(``), Check: checkGrants()},
			importStep,
		},
	})
}

// When the table is dropped outside Terraform, its grants go with it: the
// assignment leaves state on refresh instead of failing every plan.
func TestAccLakekeeperTableUserAssignment_scopeDisappears(t *testing.T) {
	project := testutil.CreateProject(t)
	warehouse := testutil.CreateWarehouse(t, project.ID, fmt.Sprintf("key-prefix-%d", rand.Int()))
	namespace := acctest.RandString(8)
	testutil.CreateNamespace(t, project.ID, warehouse, namespace)
	tableName := acctest.RandString(8)
	tableID := testutil.CreateTable(t, project.ID, warehouse, namespace, tableName)
	user := testutil.CreateUser(t, fmt.Sprintf("oidc~%s", acctest.RandString(32)))
	address := "lakekeeper_table_user_assignment.test"

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckLakekeeperTableUserAssignmentDestroy,
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(`
					resource "lakekeeper_table_user_assignment" "test" {
						warehouse_id = "%s"
						table_id     = "%s"
						user_id      = "%s"
						assignments  = ["select"]
					}
				`, warehouse.ID, tableID, user.ID),
			},
			{
				PreConfig: func() {
					ctx := context.Background()
					cat, err := testutil.TestLakekeeperClient.Catalog(ctx, project.ID, warehouse.Name)
					if err != nil {
						t.Fatalf("could not create catalog client: %v", err)
					}
					if err := cat.DropTable(ctx, catalog.ToIdentifier(namespace, tableName)); err != nil {
						t.Fatalf("could not drop table outside Terraform: %v", err)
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
						return fmt.Errorf("%s is still in state after its table was dropped outside Terraform", address)
					}
					return nil
				},
			},
		},
	})
}

func testAccCheckLakekeeperTableUserAssignmentDestroy(s *terraform.State) error {
	for _, rs := range s.RootModule().Resources {
		if rs.Type != "lakekeeper_table_user_assignment" {
			continue
		}
		parts, err := tableUserAssignment.parseID(rs.Primary.ID)
		if err != nil {
			return err
		}
		warehouseID, tableID, userID := parts[0], parts[1], parts[2]
		assignments, err := testutil.TestLakekeeperClient.GetTableAssignments(context.Background(), warehouseID, tableID)
		if err != nil {
			if _, perr := testutil.TestLakekeeperClient.GetTableProtection(context.Background(), warehouseID, tableID); api.IsNotFound(perr) {
				continue
			}
		}
		if err != nil {
			return fmt.Errorf("could not list table assignments to check destroy, %w", err)
		}
		for _, v := range assignments {
			if v.Assignee.ID == userID && v.Assignee.Type == api.AssigneeTypeUser {
				return fmt.Errorf("table assignment still exists")
			}
		}
	}
	return nil
}
