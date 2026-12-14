//go:build acceptance

package provider

import (
	"fmt"
	"strconv"
	"testing"

	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/lakekeeper/terraform-provider-lakekeeper/internal/provider/testutil"
)

func TestAccDataLakekeeperUsers_basic(t *testing.T) {
	user := testutil.CreateUser(t, fmt.Sprintf("oidc~%s", uuid.New().String()))

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(`
				data "lakekeeper_users" "all" {}

				data "lakekeeper_users" "foo" {
					name = "%s"
				}`, user.Name),
				Check: resource.ComposeAggregateTestCheckFunc(
					// The unfiltered list holds the user among the server's others.
					testAccListContains("data.lakekeeper_users.all", "users", map[string]string{
						"id":   user.ID,
						"name": user.Name,
					}),
					// The name filter matches the name column, so this user is the only result.
					resource.TestCheckResourceAttr("data.lakekeeper_users.foo", "users.#", "1"),
					resource.TestCheckResourceAttr("data.lakekeeper_users.foo", "users.0.id", user.ID),
					resource.TestCheckResourceAttr("data.lakekeeper_users.foo", "users.0.name", user.Name),
					resource.TestCheckResourceAttr("data.lakekeeper_users.foo", "users.0.email", *user.Email),
					resource.TestCheckResourceAttr("data.lakekeeper_users.foo", "users.0.user_type", string(user.UserType)),
					resource.TestCheckResourceAttr("data.lakekeeper_users.foo", "users.0.created_at", user.CreatedAt),
					resource.TestCheckResourceAttr("data.lakekeeper_users.foo", "users.0.last_updated_with", user.LastUpdatedWith),
				),
			},
		},
	})
}

// testAccListContains checks that a data source's list attribute holds one
// object with all the given attributes.
func testAccListContains(dataSource, listAttr string, want map[string]string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[dataSource]
		if !ok {
			return fmt.Errorf("data source %s not found", dataSource)
		}
		n, err := strconv.Atoi(rs.Primary.Attributes[listAttr+".#"])
		if err != nil {
			return fmt.Errorf("%s has no list %s: %w", dataSource, listAttr, err)
		}
		for i := range n {
			matches := true
			for k, v := range want {
				if rs.Primary.Attributes[fmt.Sprintf("%s.%d.%s", listAttr, i, k)] != v {
					matches = false
					break
				}
			}
			if matches {
				return nil
			}
		}
		return fmt.Errorf("%s does not hold %v among its %d entries", dataSource, want, n)
	}
}
