//go:build acceptance

package provider

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/lakekeeper/terraform-provider-lakekeeper/internal/provider/api"
	"github.com/lakekeeper/terraform-provider-lakekeeper/internal/provider/testutil"
)

func TestAccDataLakekeeperWarehouse_basic(t *testing.T) {

	project := testutil.CreateProject(t)

	keyPrefix := acctest.RandString(8)
	warehouse := testutil.CreateWarehouse(t, project.ID, keyPrefix, func(req *api.CreateWarehouseRequest) {
		req.AllowedFormatVersions = []int32{1, 2}
		req.DefaultFormatVersion = new(int32(1))
	})

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(`
				data "lakekeeper_warehouse" "default" {
					warehouse_id = "%s"
					project_id = "%s"
				}`, warehouse.ID, project.ID),
				Check: resource.ComposeAggregateTestCheckFunc(
					// warehouse in default project
					resource.TestCheckResourceAttr("data.lakekeeper_warehouse.default", "id", project.ID+"/"+warehouse.ID),
					resource.TestCheckResourceAttr("data.lakekeeper_warehouse.default", "warehouse_id", warehouse.ID),
					resource.TestCheckResourceAttr("data.lakekeeper_warehouse.default", "project_id", project.ID),
					resource.TestCheckResourceAttr("data.lakekeeper_warehouse.default", "name", warehouse.Name),
					resource.TestCheckResourceAttr("data.lakekeeper_warehouse.default", "storage_profile.s3.path_style_access", "true"),
					resource.TestCheckResourceAttr("data.lakekeeper_warehouse.default", "storage_profile.s3.endpoint", "http://objectstore:9000/"),
					resource.TestCheckResourceAttr("data.lakekeeper_warehouse.default", "storage_profile.s3.key_prefix", keyPrefix),
					resource.TestCheckResourceAttr("data.lakekeeper_warehouse.default", "delete_profile.type", "hard"),
					resource.TestCheckNoResourceAttr("data.lakekeeper_warehouse.default", "delete_profile.expiration_seconds"),
					resource.TestCheckResourceAttr("data.lakekeeper_warehouse.default", "managed_by", "self-managed"),
					resource.TestCheckResourceAttr("data.lakekeeper_warehouse.default", "default_format_version", "1"),
					resource.TestCheckResourceAttr("data.lakekeeper_warehouse.default", "allowed_format_versions.#", "2"),
					resource.TestCheckTypeSetElemAttr("data.lakekeeper_warehouse.default", "allowed_format_versions.*", "1"),
					resource.TestCheckTypeSetElemAttr("data.lakekeeper_warehouse.default", "allowed_format_versions.*", "2"),
				),
			},
		},
	})
}
