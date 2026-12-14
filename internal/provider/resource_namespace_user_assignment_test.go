//go:build acceptance

package provider

import (
	"context"
	"fmt"
	"math/rand"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/lakekeeper/terraform-provider-lakekeeper/internal/provider/api"
	"github.com/lakekeeper/terraform-provider-lakekeeper/internal/provider/testutil"
)

func TestAccLakekeeperNamespaceUserAssignment_basic(t *testing.T) {
	project := testutil.CreateProject(t)
	warehouse := testutil.CreateWarehouse(t, project.ID, fmt.Sprintf("key-prefix-%d", rand.Int()))
	user := testutil.CreateUser(t, fmt.Sprintf("oidc~%s", acctest.RandString(32)))
	name := acctest.RandString(8)
	address := "lakekeeper_namespace_user_assignment.test"

	namespace := fmt.Sprintf(`
		resource "lakekeeper_namespace" "test" {
			project_id     = "%s"
			warehouse_name = "%s"
			name           = "%s"
		}
	`, project.ID, warehouse.Name, name)
	config := func(userID, grants string) string {
		return namespace + fmt.Sprintf(`
			resource "lakekeeper_namespace_user_assignment" "test" {
				project_id   = "%s"
				namespace_id = lakekeeper_namespace.test.namespace_id
				user_id      = "%s"
				assignments  = [%s]
			}
		`, project.ID, userID, grants)
	}
	checkGrants := func(grants ...string) resource.TestCheckFunc {
		checks := []resource.TestCheckFunc{
			resource.TestCheckResourceAttr(address, "project_id", project.ID),
			resource.TestCheckResourceAttr(address, "user_id", user.ID),
			resource.TestCheckResourceAttrPair(address, "namespace_id", "lakekeeper_namespace.test", "namespace_id"),
			resource.TestMatchResourceAttr(address, "id", regexp.MustCompile("^"+project.ID+"/[0-9a-f-]{36}/oidc~")),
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
		Steps: []resource.TestStep{
			{Config: config(user.ID, `"select"`), Check: checkGrants("select")},
			importStep,
			// Revokes select and grants describe and modify in one request.
			{Config: config(user.ID, `"describe", "modify"`), Check: checkGrants("describe", "modify")},
			importStep,
			{Config: config("alice", `"describe"`), ExpectError: regexp.MustCompile("Attribute user_id must be")},
			{Config: config(user.ID, ``), Check: checkGrants()},
			importStep,
			// Removing the resource revokes its grants; the namespace stays so they can be listed.
			{Config: config(user.ID, `"select"`), Check: checkGrants("select")},
			{Config: namespace, Check: testAccCheckNamespaceUserGrantsRevoked(project.ID, user.ID)},
		},
	})
}

// Revoking the grants outside Terraform leaves the assignment in state with no
// grants, so the next plan grants them again.
//
// The namespace itself is not dropped here: under OpenFGA a deleted namespace
// answers 403 to its lookup by ID, so the provider cannot tell it from lost
// permissions and keeps the assignment in state (see namespaceScopeAdapter).
func TestAccLakekeeperNamespaceUserAssignment_revokedOutOfBand(t *testing.T) {
	project := testutil.CreateProject(t)
	warehouse := testutil.CreateWarehouse(t, project.ID, fmt.Sprintf("key-prefix-%d", rand.Int()))
	user := testutil.CreateUser(t, fmt.Sprintf("oidc~%s", acctest.RandString(32)))
	address := "lakekeeper_namespace_user_assignment.test"

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(`
					resource "lakekeeper_namespace" "test" {
						project_id     = "%s"
						warehouse_name = "%s"
						name           = "%s"
					}
					resource "lakekeeper_namespace_user_assignment" "test" {
						project_id   = "%s"
						namespace_id = lakekeeper_namespace.test.namespace_id
						user_id      = "%s"
						assignments  = ["select"]
					}
				`, project.ID, warehouse.Name, acctest.RandString(8), project.ID, user.ID),
				Check: func(s *terraform.State) error {
					namespaceID := s.RootModule().Resources[address].Primary.Attributes["namespace_id"]
					return testutil.TestLakekeeperClient.UpdateNamespaceAssignments(context.Background(), namespaceID, nil, []api.Assignment{
						{Assignee: api.UserAssignee(user.ID), Assignment: "select"},
					})
				},
				ExpectNonEmptyPlan: true,
				ConfigPlanChecks:   testAccExpectAfterRefresh(plancheck.ResourceActionUpdate, address),
			},
		},
	})
}

// testAccCheckNamespaceUserGrantsRevoked checks that the user holds no direct
// grant on the namespace in state.
func testAccCheckNamespaceUserGrantsRevoked(projectID, userID string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		ns, ok := s.RootModule().Resources["lakekeeper_namespace.test"]
		if !ok {
			return fmt.Errorf("namespace not in state")
		}
		scope := assignmentScope{"project_id": projectID, "namespace_id": ns.Primary.Attributes["namespace_id"]}
		grants, err := newNamespaceScopeAdapter(testutil.TestLakekeeperClient).ListGrants(context.Background(), scope)
		if err != nil {
			return fmt.Errorf("could not list namespace grants: %w", err)
		}
		for _, g := range grants {
			if g.AssigneeKind == userAssignee && g.AssigneeID == userID {
				return fmt.Errorf("namespace grant %q of the user still exists", g.Type)
			}
		}
		return nil
	}
}
