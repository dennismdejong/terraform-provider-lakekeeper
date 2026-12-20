//go:build acceptance

package provider

import (
	"context"
	"fmt"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/lakekeeper/terraform-provider-lakekeeper/internal/provider/testutil"
)

func TestAccLakekeeperWarehouse_basic(t *testing.T) {

	rName := acctest.RandString(8)

	project := testutil.CreateProject(t)

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckLakekeeperWarehouseDestroy,
		Steps: []resource.TestStep{
			// Create a warehouse with S3 storage profile
			{
				Config: fmt.Sprintf(`
				resource "lakekeeper_warehouse" "s3" {
					name = "%s"
					project_id = "%s"
					storage_profile = {
						s3 = {
							bucket = "testacc"
							endpoint = "http://objectstore:9000/"
							region = "eu-west-1"
							sts_enabled = false
							remote_signing_url_style = "path"
							credential = {
								access_key = {
									access_key_id = "testacc-access-key"
									secret_access_key = "testacc-secret-key"
								}
							}
						}
					}	
				}
				`, rName, project.ID),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet("lakekeeper_warehouse.s3", "id"),
					resource.TestCheckResourceAttrSet("lakekeeper_warehouse.s3", "warehouse_id"),
					resource.TestCheckResourceAttr("lakekeeper_warehouse.s3", "project_id", project.ID),
					resource.TestCheckResourceAttr("lakekeeper_warehouse.s3", "name", rName),
					resource.TestCheckResourceAttr("lakekeeper_warehouse.s3", "protected", "false"),
					resource.TestCheckResourceAttr("lakekeeper_warehouse.s3", "active", "true"),
					resource.TestCheckResourceAttr("lakekeeper_warehouse.s3", "managed_access", "false"),
					resource.TestCheckResourceAttr("lakekeeper_warehouse.s3", "storage_profile.s3.bucket", "testacc"),
					resource.TestCheckResourceAttr("lakekeeper_warehouse.s3", "storage_profile.s3.endpoint", "http://objectstore:9000/"),
					resource.TestCheckResourceAttr("lakekeeper_warehouse.s3", "storage_profile.s3.region", "eu-west-1"),
					resource.TestCheckResourceAttr("lakekeeper_warehouse.s3", "storage_profile.s3.sts_enabled", "false"),
					resource.TestCheckResourceAttr("lakekeeper_warehouse.s3", "storage_profile.s3.remote_signing_url_style", "path"),
					resource.TestCheckResourceAttr("lakekeeper_warehouse.s3", "storage_profile.s3.credential.access_key.access_key_id", "testacc-access-key"),
					resource.TestCheckResourceAttr("lakekeeper_warehouse.s3", "storage_profile.s3.credential.access_key.secret_access_key", "testacc-secret-key"),
					resource.TestCheckNoResourceAttr("lakekeeper_warehouse.s3", "storage_profile.s3.credential.aws_system_identity"),
					resource.TestCheckNoResourceAttr("lakekeeper_warehouse.s3", "storage_profile.s3.credential.cloudflare_r2"),
					resource.TestCheckResourceAttr("lakekeeper_warehouse.s3", "delete_profile.type", "hard"),
					resource.TestCheckNoResourceAttr("lakekeeper_warehouse.s3", "storage_profile.adls"),
					resource.TestCheckNoResourceAttr("lakekeeper_warehouse.s3", "storage_profile.gcs"),
				),
			},
			{
				ResourceName:            "lakekeeper_warehouse.s3",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"storage_profile.s3.credential"},
			},
			{
				Config: fmt.Sprintf(`		
				resource "lakekeeper_warehouse" "s3" {
					name = "%s"
					project_id = "%s"
					managed_access = true
					storage_profile = {
						s3 = {
							bucket = "testacc"
							endpoint = "http://objectstore:9000/"
							region = "eu-west-1"
							sts_enabled = true
							remote_signing_url_style = "virtual_host"
							assume_role_arn = "arn:aws:iam::123456789012:role/AssumeRole"
							credential = {
								access_key = {
									access_key_id = "testacc-access-key"
									secret_access_key = "testacc-secret-key-1"
								}
							}	
						}
					}
				}
				`, rName, project.ID),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet("lakekeeper_warehouse.s3", "id"),
					resource.TestCheckResourceAttrSet("lakekeeper_warehouse.s3", "warehouse_id"),
					resource.TestCheckResourceAttr("lakekeeper_warehouse.s3", "project_id", project.ID),
					resource.TestCheckResourceAttr("lakekeeper_warehouse.s3", "name", rName),
					resource.TestCheckResourceAttr("lakekeeper_warehouse.s3", "protected", "false"),
					resource.TestCheckResourceAttr("lakekeeper_warehouse.s3", "active", "true"),
					resource.TestCheckResourceAttr("lakekeeper_warehouse.s3", "managed_access", "true"),
					resource.TestCheckResourceAttr("lakekeeper_warehouse.s3", "storage_profile.s3.bucket", "testacc"),
					resource.TestCheckResourceAttr("lakekeeper_warehouse.s3", "storage_profile.s3.endpoint", "http://objectstore:9000/"),
					resource.TestCheckResourceAttr("lakekeeper_warehouse.s3", "storage_profile.s3.region", "eu-west-1"),
					resource.TestCheckResourceAttr("lakekeeper_warehouse.s3", "storage_profile.s3.sts_enabled", "true"),
					resource.TestCheckResourceAttr("lakekeeper_warehouse.s3", "storage_profile.s3.remote_signing_url_style", "virtual_host"),
					resource.TestCheckResourceAttr("lakekeeper_warehouse.s3", "storage_profile.s3.credential.access_key.access_key_id", "testacc-access-key"),
					resource.TestCheckResourceAttr("lakekeeper_warehouse.s3", "storage_profile.s3.credential.access_key.secret_access_key", "testacc-secret-key-1"),
					resource.TestCheckNoResourceAttr("lakekeeper_warehouse.s3", "storage_profile.s3.credential.aws_system_identity"),
					resource.TestCheckNoResourceAttr("lakekeeper_warehouse.s3", "storage_profile.s3.credential.cloudflare_r2"),
					resource.TestCheckNoResourceAttr("lakekeeper_warehouse.s3", "storage_profile.adls"),
					resource.TestCheckNoResourceAttr("lakekeeper_warehouse.s3", "storage_profile.gcs"),
				),
			},
		},
	})
}

func TestAccLakekeeperWarehouse_GCS_SystemIdentity(t *testing.T) {

	rName := acctest.RandString(8)
	rPrefix := acctest.RandString(8)
	rBucket := acctest.RandString(8)

	project := testutil.CreateProject(t)

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckLakekeeperWarehouseDestroy,
		Steps: []resource.TestStep{
			// Create a warehouse with S3 storage profile
			{
				Config: fmt.Sprintf(`		
				resource "lakekeeper_warehouse" "gcs_system_identity" {
					name = "%s"
					project_id = "%s"
					storage_profile = {
						gcs  = {
							bucket = "%s"
							key_prefix = "%s"
							credential = {
								gcp_system_identity = {}
							}
						}
					}
				}
				`, rName, project.ID, rBucket, rPrefix),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet("lakekeeper_warehouse.gcs_system_identity", "id"),
					resource.TestCheckResourceAttrSet("lakekeeper_warehouse.gcs_system_identity", "warehouse_id"),
					resource.TestCheckResourceAttr("lakekeeper_warehouse.gcs_system_identity", "project_id", project.ID),
					resource.TestCheckResourceAttr("lakekeeper_warehouse.gcs_system_identity", "name", rName),
					resource.TestCheckResourceAttr("lakekeeper_warehouse.gcs_system_identity", "protected", "false"),
					resource.TestCheckResourceAttr("lakekeeper_warehouse.gcs_system_identity", "active", "true"),
					resource.TestCheckResourceAttr("lakekeeper_warehouse.gcs_system_identity", "managed_access", "false"),
					resource.TestCheckResourceAttr("lakekeeper_warehouse.gcs_system_identity", "storage_profile.gcs.bucket", rBucket),
					resource.TestCheckResourceAttr("lakekeeper_warehouse.gcs_system_identity", "storage_profile.gcs.key_prefix", rPrefix),
					resource.TestCheckResourceAttr("lakekeeper_warehouse.gcs_system_identity", "storage_profile.gcs.credential.gcp_system_identity.enabled", "true"),
					resource.TestCheckNoResourceAttr("lakekeeper_warehouse.gcs_system_identity", "storage_profile.gcs.credential.service_account_key"),
					resource.TestCheckNoResourceAttr("lakekeeper_warehouse.gcs_system_identity", "storage_profile.adls"),
					resource.TestCheckNoResourceAttr("lakekeeper_warehouse.gcs_system_identity", "storage_profile.s3"),
				),
			},
			{
				ResourceName:            "lakekeeper_warehouse.gcs_system_identity",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"storage_profile.gcs.credential"},
			},
		},
	})
}

func TestAccLakekeeperWarehouse_GCS_ServiceAccountKey(t *testing.T) {

	rName := acctest.RandString(8)
	rPrefix := acctest.RandString(8)
	rBucket := acctest.RandString(8)

	key := `{"type":"service_account","project_id":"project-id","private_key_id":"some_key_id","private_key":"-----BEGIN PRIVATE KEY-----\nPRIVATE KEY DATA\n-----END PRIVATE KEY-----\n","client_email":"my-service-account@project-id.iam.gserviceaccount.com","client_id":"123456789012345678901","auth_uri":"https://accounts.google.com/o/oauth2/auth","token_uri":"https://oauth2.googleapis.com/token","auth_provider_x509_cert_url":"https://www.googleapis.com/oauth2/v1/certs","client_x509_cert_url":"https://www.googleapis.com/robot/v1/metadata/x509/my-service-account%40project-id.iam.gserviceaccount.com"}`

	project := testutil.CreateProject(t)

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckLakekeeperWarehouseDestroy,
		Steps: []resource.TestStep{
			// Create a warehouse with S3 storage profile
			{
				Config: fmt.Sprintf(`		
					resource "lakekeeper_warehouse" "gcs_service_account_key" {
						name = "%s"
						project_id = "%s"
						storage_profile = {
							gcs  = {
								bucket = "%s"
								key_prefix = "%s"
								credential = {
									service_account_key = {
										key = file("testdata/key.json")
									}
								}
							}
						}
					}
				`, rName, project.ID, rBucket, rPrefix),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet("lakekeeper_warehouse.gcs_service_account_key", "id"),
					resource.TestCheckResourceAttrSet("lakekeeper_warehouse.gcs_service_account_key", "warehouse_id"),
					resource.TestCheckResourceAttr("lakekeeper_warehouse.gcs_service_account_key", "project_id", project.ID),
					resource.TestCheckResourceAttr("lakekeeper_warehouse.gcs_service_account_key", "name", rName),
					resource.TestCheckResourceAttr("lakekeeper_warehouse.gcs_service_account_key", "protected", "false"),
					resource.TestCheckResourceAttr("lakekeeper_warehouse.gcs_service_account_key", "active", "true"),
					resource.TestCheckResourceAttr("lakekeeper_warehouse.gcs_service_account_key", "managed_access", "false"),
					resource.TestCheckResourceAttr("lakekeeper_warehouse.gcs_service_account_key", "storage_profile.gcs.bucket", rBucket),
					resource.TestCheckResourceAttr("lakekeeper_warehouse.gcs_service_account_key", "storage_profile.gcs.key_prefix", rPrefix),
					resource.TestCheckResourceAttr("lakekeeper_warehouse.gcs_service_account_key", "storage_profile.gcs.credential.service_account_key.key", key),
					resource.TestCheckNoResourceAttr("lakekeeper_warehouse.gcs_service_account_key", "storage_profile.gcs.credential.gcp_system_identity"),
					resource.TestCheckNoResourceAttr("lakekeeper_warehouse.gcs_service_account_key", "storage_profile.adls"),
					resource.TestCheckNoResourceAttr("lakekeeper_warehouse.gcs_service_account_key", "storage_profile.s3"),
				),
			},
			{
				ResourceName:            "lakekeeper_warehouse.gcs_service_account_key",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"storage_profile.gcs.credential"},
			},
		},
	})
}

func TestAccLakekeeperWarehouse_ADLS_SharedAccessKey(t *testing.T) {

	rName := acctest.RandString(8)

	project := testutil.CreateProject(t)

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckLakekeeperWarehouseDestroy,
		Steps: []resource.TestStep{
			// Create a warehouse with S3 storage profile
			{
				Config: fmt.Sprintf(`		
				resource "lakekeeper_warehouse" "adls" {
					name = "%s"
					project_id = "%s"
					storage_profile = {
						adls = {
							account_name = "testacc"
							filesystem = "testfs"
							credential = {
								shared_access_key = {
									key = "test-key"
								}						
							}
						}
					}	
				}
				`, rName, project.ID),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet("lakekeeper_warehouse.adls", "id"),
					resource.TestCheckResourceAttrSet("lakekeeper_warehouse.adls", "warehouse_id"),
					resource.TestCheckResourceAttr("lakekeeper_warehouse.adls", "project_id", project.ID),
					resource.TestCheckResourceAttr("lakekeeper_warehouse.adls", "name", rName),
					resource.TestCheckResourceAttr("lakekeeper_warehouse.adls", "protected", "false"),
					resource.TestCheckResourceAttr("lakekeeper_warehouse.adls", "active", "true"),
					resource.TestCheckResourceAttr("lakekeeper_warehouse.adls", "managed_access", "false"),
					resource.TestCheckResourceAttr("lakekeeper_warehouse.adls", "storage_profile.adls.account_name", "testacc"),
					resource.TestCheckResourceAttr("lakekeeper_warehouse.adls", "storage_profile.adls.filesystem", "testfs"),
					resource.TestCheckResourceAttr("lakekeeper_warehouse.adls", "storage_profile.adls.credential.shared_access_key.key", "test-key"),
					resource.TestCheckNoResourceAttr("lakekeeper_warehouse.adls", "storage_profile.adls.credential.client_credentials"),
					resource.TestCheckNoResourceAttr("lakekeeper_warehouse.adls", "storage_profile.adls.credential.azure_system_identity"),
					resource.TestCheckNoResourceAttr("lakekeeper_warehouse.adls", "storage_profile.s3"),
					resource.TestCheckNoResourceAttr("lakekeeper_warehouse.adls", "storage_profile.gcs"),
				),
			},
			{
				ResourceName:            "lakekeeper_warehouse.adls",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"storage_profile.adls.credential"},
			},
		},
	})
}

func TestAccLakekeeperWarehouse_ADLS_ClientCredentials(t *testing.T) {

	rName := acctest.RandString(8)

	project := testutil.CreateProject(t)

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckLakekeeperWarehouseDestroy,
		Steps: []resource.TestStep{
			// Create a warehouse with S3 storage profile
			{
				Config: fmt.Sprintf(`		
				resource "lakekeeper_warehouse" "adls" {
					name = "%s"
					project_id = "%s"
					storage_profile = {
						adls = {
							account_name = "testacc"
							filesystem = "testfs"
							credential = {
								client_credentials = {
									client_id = "test-client-id"
									client_secret = "test-client-secret"
									tenant_id = "test-tenant-id"
								}
							}
						}
					}
				}
				`, rName, project.ID),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet("lakekeeper_warehouse.adls", "id"),
					resource.TestCheckResourceAttrSet("lakekeeper_warehouse.adls", "warehouse_id"),
					resource.TestCheckResourceAttr("lakekeeper_warehouse.adls", "project_id", project.ID),
					resource.TestCheckResourceAttr("lakekeeper_warehouse.adls", "name", rName),
					resource.TestCheckResourceAttr("lakekeeper_warehouse.adls", "protected", "false"),
					resource.TestCheckResourceAttr("lakekeeper_warehouse.adls", "active", "true"),
					resource.TestCheckResourceAttr("lakekeeper_warehouse.adls", "managed_access", "false"),
					resource.TestCheckResourceAttr("lakekeeper_warehouse.adls", "storage_profile.adls.account_name", "testacc"),
					resource.TestCheckResourceAttr("lakekeeper_warehouse.adls", "storage_profile.adls.filesystem", "testfs"),
					resource.TestCheckResourceAttr("lakekeeper_warehouse.adls", "storage_profile.adls.credential.client_credentials.client_id", "test-client-id"),
					resource.TestCheckResourceAttr("lakekeeper_warehouse.adls", "storage_profile.adls.credential.client_credentials.client_secret", "test-client-secret"),
					resource.TestCheckResourceAttr("lakekeeper_warehouse.adls", "storage_profile.adls.credential.client_credentials.tenant_id", "test-tenant-id"),
					resource.TestCheckNoResourceAttr("lakekeeper_warehouse.adls", "storage_profile.adls.credential.shared_access_key"),
					resource.TestCheckNoResourceAttr("lakekeeper_warehouse.adls", "storage_profile.adls.credential.azure_system_identity"),
					resource.TestCheckNoResourceAttr("lakekeeper_warehouse.adls", "storage_profile.s3"),
					resource.TestCheckNoResourceAttr("lakekeeper_warehouse.adls", "storage_profile.gcs"),
				),
			},
			{
				ResourceName:            "lakekeeper_warehouse.adls",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"storage_profile.adls.credential"},
			},
		},
	})
}

func TestAccLakekeeperWarehouse_ADLS_SystemIdentity(t *testing.T) {

	rName := acctest.RandString(8)

	project := testutil.CreateProject(t)

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckLakekeeperWarehouseDestroy,
		Steps: []resource.TestStep{
			// Create a warehouse with S3 storage profile
			{
				Config: fmt.Sprintf(`		
				resource "lakekeeper_warehouse" "adls" {
					name = "%s"
					project_id = "%s"
					storage_profile = {
						adls = {
							account_name = "testacc"
							filesystem = "testfs"
							credential = {
								azure_system_identity = {}
							}
						}
					}
				}
				`, rName, project.ID),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet("lakekeeper_warehouse.adls", "id"),
					resource.TestCheckResourceAttrSet("lakekeeper_warehouse.adls", "warehouse_id"),
					resource.TestCheckResourceAttr("lakekeeper_warehouse.adls", "project_id", project.ID),
					resource.TestCheckResourceAttr("lakekeeper_warehouse.adls", "name", rName),
					resource.TestCheckResourceAttr("lakekeeper_warehouse.adls", "protected", "false"),
					resource.TestCheckResourceAttr("lakekeeper_warehouse.adls", "active", "true"),
					resource.TestCheckResourceAttr("lakekeeper_warehouse.adls", "managed_access", "false"),
					resource.TestCheckResourceAttr("lakekeeper_warehouse.adls", "storage_profile.adls.account_name", "testacc"),
					resource.TestCheckResourceAttr("lakekeeper_warehouse.adls", "storage_profile.adls.filesystem", "testfs"),
					resource.TestCheckResourceAttr("lakekeeper_warehouse.adls", "storage_profile.adls.credential.azure_system_identity.enabled", "true"),
					resource.TestCheckNoResourceAttr("lakekeeper_warehouse.adls", "storage_profile.adls.credential.shared_access_key"),
					resource.TestCheckNoResourceAttr("lakekeeper_warehouse.adls", "storage_profile.adls.credential.client_credentials"),
					resource.TestCheckNoResourceAttr("lakekeeper_warehouse.adls", "storage_profile.s3"),
					resource.TestCheckNoResourceAttr("lakekeeper_warehouse.adls", "storage_profile.gcs"),
				),
			},
			{
				ResourceName:            "lakekeeper_warehouse.adls",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"storage_profile.adls.credential"},
			},
		},
	})
}

func TestAccLakekeeperWarehouse_MultipleStorage(t *testing.T) {
	rName := acctest.RandString(8)

	project := testutil.CreateProject(t)

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckLakekeeperWarehouseDestroy,
		Steps: []resource.TestStep{
			// Create a warehouse with S3 storage profile
			{
				Config: fmt.Sprintf(`		
				resource "lakekeeper_warehouse" "adls" {
					name = "%s"
					project_id = "%s"
					storage_profile = {
						adls = {
							account_name = "testacc"
							filesystem = "testfs"
							credential = {
								azure_system_identity = {}
							}
						}
						s3 = {
							bucket = "testacc"
							endpoint = "http://objectstore:9000/"
							region = "eu-west-1"
							sts_enabled = false
							credential = {
								access_key = {
									access_key_id = "testacc-access-key"
									secret_access_key = "testacc-secret-key"
								}
							}
						}
					}
				}
				`, rName, project.ID),
				ExpectError: regexp.MustCompile("Incorrect Warehouse creation request"),
			},
		},
	})
}

func TestAccLakekeeperWarehouse_MultipleCreds(t *testing.T) {
	rName := acctest.RandString(8)

	project := testutil.CreateProject(t)

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckLakekeeperWarehouseDestroy,
		Steps: []resource.TestStep{
			// Create a warehouse with S3 storage profile
			{
				Config: fmt.Sprintf(`		
				resource "lakekeeper_warehouse" "adls" {
					name = "%s"
					project_id = "%s"
					storage_profile = {
						s3 = {
							bucket = "testacc"
							endpoint = "http://objectstore:9000/"
							region = "eu-west-1"
							sts_enabled = false
							credential = {
								access_key = {
									access_key_id = "testacc-access-key"
									secret_access_key = "testacc-secret-key"
								}
								aws_system_identity = {
									external_id = "test"
								}
							}
						}
					}
				}
				`, rName, project.ID),
				ExpectError: regexp.MustCompile("Incorrect Warehouse creation request"),
			},
		},
	})
}

func TestAccLakekeeperWarehouse_IncorrectStorageFamily(t *testing.T) {
	rName := acctest.RandString(8)

	project := testutil.CreateProject(t)

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckLakekeeperWarehouseDestroy,
		Steps: []resource.TestStep{
			// Create a warehouse with S3 storage profile
			{
				Config: fmt.Sprintf(`		
				resource "lakekeeper_warehouse" "adls" {
					name = "%s"
					project_id = "%s"
					storage_profile = {
						s3 = {
							bucket = "testacc"
							endpoint = "http://objectstore:9000/"
							region = "eu-west-1"
							sts_enabled = false
							credential = {
								azure_system_identity = {}
							}
						}
					}
				}
				`, rName, project.ID),
				ExpectError: regexp.MustCompile("Incorrect Warehouse creation request"),
			},
		},
	})
}

func TestAccLakekeeperWarehouse_NoStorageProfile(t *testing.T) {
	rName := acctest.RandString(8)

	project := testutil.CreateProject(t)

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckLakekeeperWarehouseDestroy,
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(`		
				resource "lakekeeper_warehouse" "no_profile" {
					name = "%s"
					project_id = "%s"
				}
				`, rName, project.ID),
				ExpectError: regexp.MustCompile("Missing required argument"),
			},
			{
				Config: fmt.Sprintf(`		
				resource "lakekeeper_warehouse" "no_profile_inside" {
					name = "%s"
					project_id = "%s"
					storage_profile = {}
				}
				`, rName, project.ID),
				ExpectError: regexp.MustCompile("Incorrect Warehouse creation request"),
			},
		},
	})
}

func TestAccLakekeeperWarehouse_NoCreds(t *testing.T) {
	rName := acctest.RandString(8)

	project := testutil.CreateProject(t)

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckLakekeeperWarehouseDestroy,
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(`		
				resource "lakekeeper_warehouse" "s3_no_creds" {
					name = "%s"
					project_id = "%s"
					storage_profile = {
						s3 = {
							bucket = "testacc"
							region = "eu-west-1"
							sts_enabled = false
						}
					}
				}
				`, rName, project.ID),
				ExpectError: regexp.MustCompile("Incorrect attribute value type"),
			},
			{
				Config: fmt.Sprintf(`		
				resource "lakekeeper_warehouse" "s3_no_creds_inside" {
					name = "%s"
					project_id = "%s"
					storage_profile = {
						s3 = {
							bucket = "testacc"
							region = "eu-west-1"
							sts_enabled = false
							credential = {}
						}
					}
				}
				`, rName, project.ID),
				ExpectError: regexp.MustCompile("Incorrect Warehouse creation request"),
			},
		},
	})
}

// Removing a soft delete_profile from the configuration while updating the
// warehouse must apply cleanly (VAK-813): no panic and an empty next plan.
// delete_profile is Optional+Computed without an object default, so the
// absent block keeps the delete profile from state.
func TestAccLakekeeperWarehouse_DeleteProfileRemoved(t *testing.T) {
	rName := acctest.RandString(8)

	project := testutil.CreateProject(t)

	config := func(managedAccess bool, deleteProfile string) string {
		return fmt.Sprintf(`
		resource "lakekeeper_warehouse" "dp" {
			name = "%s"
			project_id = "%s"
			managed_access = %t
			storage_profile = {
				s3 = {
					bucket = "testacc"
					endpoint = "http://objectstore:9000/"
					region = "eu-west-1"
					sts_enabled = false
					credential = {
						access_key = {
							access_key_id = "testacc-access-key"
							secret_access_key = "testacc-secret-key"
						}
					}
				}
			}
			%s
		}
		`, rName, project.ID, managedAccess, deleteProfile)
	}

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckLakekeeperWarehouseDestroy,
		Steps: []resource.TestStep{
			{
				Config: config(false, `delete_profile = {
					type = "soft"
					expiration_seconds = 600
				}`),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("lakekeeper_warehouse.dp", "delete_profile.type", "soft"),
					resource.TestCheckResourceAttr("lakekeeper_warehouse.dp", "delete_profile.expiration_seconds", "600"),
				),
			},
			{
				Config: config(true, ""),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("lakekeeper_warehouse.dp", plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("lakekeeper_warehouse.dp", "managed_access", "true"),
					resource.TestCheckResourceAttr("lakekeeper_warehouse.dp", "delete_profile.type", "soft"),
					resource.TestCheckResourceAttr("lakekeeper_warehouse.dp", "delete_profile.expiration_seconds", "600"),
				),
			},
		},
	})
}

// testAccWarehouseMinIOProfile returns the S3 storage profile for a warehouse
// backed by the local stack's MinIO.
func testAccWarehouseMinIOProfile(keyPrefix string) string {
	return fmt.Sprintf(`
		storage_profile = {
			s3 = {
				bucket = "testacc"
				endpoint = "http://minio:9000/"
				region = "eu-west-1"
				sts_enabled = false
				remote_signing_url_style = "path"
				key_prefix = "%s"
				credential = {
					access_key = {
						access_key_id = "minio-root-user"
						secret_access_key = "minio-root-password"
					}
				}
			}
		}
	`, keyPrefix)
}

// testAccWarehouseConfig is a minimal S3 warehouse on the local stack's MinIO.
func testAccWarehouseConfig(name, projectID string, protected bool) string {
	return fmt.Sprintf(`
	resource "lakekeeper_warehouse" "this" {
		name = "%s"
		project_id = "%s"
		protected = %t
		%s
	}
	`, name, projectID, protected, testAccWarehouseMinIOProfile(name))
}

// testAccWarehousePolicyConfig is a minimal S3 warehouse with extra
// format-version-policy/managed_by settings inserted into the resource block.
func testAccWarehousePolicyConfig(name, projectID, policy string) string {
	return fmt.Sprintf(`
	resource "lakekeeper_warehouse" "policy" {
		name       = "%s"
		project_id = "%s"
		%s
		%s
	}
	`, name, projectID, policy, testAccWarehouseMinIOProfile(name))
}

// A warehouse deleted outside Terraform leaves state on refresh, so the next
// plan recreates it instead of failing.
func TestAccLakekeeperWarehouse_disappears(t *testing.T) {
	rName := acctest.RandString(8)
	project := testutil.CreateProject(t)

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckLakekeeperWarehouseDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccWarehouseConfig(rName, project.ID, false),
				Check: testAccDeleteOutOfBand("lakekeeper_warehouse.this", func(ctx context.Context, id string) error {
					_, warehouseID, err := splitInternalID(types.StringValue(id))
					if err != nil {
						return err
					}
					return testutil.TestLakekeeperClient.DeleteWarehouse(ctx, warehouseID, false)
				}),
				ExpectNonEmptyPlan: true,
				ConfigPlanChecks:   testAccExpectAfterRefresh(plancheck.ResourceActionCreate, "lakekeeper_warehouse.this"),
			},
		},
	})
}

// A protected warehouse cannot be destroyed: protection has to be lifted with
// an apply first.
func TestAccLakekeeperWarehouse_protectedBlocksDestroy(t *testing.T) {
	rName := acctest.RandString(8)
	project := testutil.CreateProject(t)

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckLakekeeperWarehouseDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccWarehouseConfig(rName, project.ID, true),
				Check:  resource.TestCheckResourceAttr("lakekeeper_warehouse.this", "protected", "true"),
			},
			{
				Config:      testAccWarehouseConfig(rName, project.ID, true),
				Destroy:     true,
				ExpectError: regexp.MustCompile(`Unable to delete warehouse`),
			},
			// Lift the protection so the test's final destroy succeeds.
			{
				Config: testAccWarehouseConfig(rName, project.ID, false),
				Check:  resource.TestCheckResourceAttr("lakekeeper_warehouse.this", "protected", "false"),
			},
		},
	})
}

func TestAccLakekeeperWarehouse_writeOnlyCredentials(t *testing.T) {
	rName := acctest.RandString(8)

	project := testutil.CreateProject(t)

	config := func(name, secret string, version int, protected bool) string {
		return fmt.Sprintf(`
		resource "lakekeeper_warehouse" "wo" {
			name       = "%s"
			project_id = "%s"
			protected  = %t
			storage_profile = {
				s3 = {
					bucket   = "testacc"
					endpoint = "http://objectstore:9000/"
					region   = "eu-west-1"
					sts_enabled = false
					remote_signing_url_style = "path"
					key_prefix = "%s"
					credential = {
						access_key = {
							access_key_id_wo     = "testacc-access-key"
							secret_access_key_wo = "%s"
							credential_wo_version = %d
						}
					}
				}
			}
		}
		`, name, project.ID, protected, name, secret, version)
	}

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckLakekeeperWarehouseDestroy,
		Steps: []resource.TestStep{
			{
				Config: config(rName, "testacc-secret-key", 1, false),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet("lakekeeper_warehouse.wo", "id"),
					resource.TestCheckResourceAttr("lakekeeper_warehouse.wo", "storage_profile.s3.credential.access_key.credential_wo_version", "1"),
					// Write-only values are never stored in the plan or state.
					resource.TestCheckNoResourceAttr("lakekeeper_warehouse.wo", "storage_profile.s3.credential.access_key.access_key_id_wo"),
					resource.TestCheckNoResourceAttr("lakekeeper_warehouse.wo", "storage_profile.s3.credential.access_key.secret_access_key_wo"),
					resource.TestCheckNoResourceAttr("lakekeeper_warehouse.wo", "storage_profile.s3.credential.access_key.access_key_id"),
					resource.TestCheckNoResourceAttr("lakekeeper_warehouse.wo", "storage_profile.s3.credential.access_key.secret_access_key"),
				),
			},
			{
				// An update that changes another field still reads the
				// write-only secret from config; otherwise WarehouseRequest
				// would return "access_key_id is required".
				Config: config(rName, "testacc-secret-key", 1, true),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("lakekeeper_warehouse.wo", plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("lakekeeper_warehouse.wo", "protected", "true"),
					resource.TestCheckResourceAttr("lakekeeper_warehouse.wo", "storage_profile.s3.credential.access_key.credential_wo_version", "1"),
				),
			},
			{
				Config:      config(rName, "testacc-secret-key", 0, true),
				ExpectError: regexp.MustCompile(`at least 1`),
			},
			{
				ResourceName:            "lakekeeper_warehouse.wo",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"storage_profile.s3.credential"},
			},
			{
				// The local stack sets LAKEKEEPER__SKIP_STORAGE_VALIDATION, so
				// this step proves that a version bump triggers an Update; it
				// does not prove the provider sent a new credential.
				// TestResourceModel_WithWriteOnlyMergesConfig covers the request
				// payload.
				Config: config(rName, "testacc-secret-key-1", 2, false),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("lakekeeper_warehouse.wo", plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("lakekeeper_warehouse.wo", "protected", "false"),
					resource.TestCheckResourceAttr("lakekeeper_warehouse.wo", "storage_profile.s3.credential.access_key.credential_wo_version", "2"),
					resource.TestCheckNoResourceAttr("lakekeeper_warehouse.wo", "storage_profile.s3.credential.access_key.secret_access_key_wo"),
				),
			},
		},
	})
}

func TestAccLakekeeperWarehouse_formatVersionPolicyAndManagedBy(t *testing.T) {
	rName := acctest.RandString(8)
	project := testutil.CreateProject(t)

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckLakekeeperWarehouseDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccWarehousePolicyConfig(rName, project.ID, "allowed_format_versions = [1, 2]\n\t\tdefault_format_version  = 1"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("lakekeeper_warehouse.policy", "allowed_format_versions.#", "2"),
					resource.TestCheckTypeSetElemAttr("lakekeeper_warehouse.policy", "allowed_format_versions.*", "1"),
					resource.TestCheckTypeSetElemAttr("lakekeeper_warehouse.policy", "allowed_format_versions.*", "2"),
					resource.TestCheckResourceAttr("lakekeeper_warehouse.policy", "default_format_version", "1"),
					resource.TestCheckResourceAttr("lakekeeper_warehouse.policy", "managed_by", "self-managed"),
				),
			},
			{
				Config: testAccWarehousePolicyConfig(rName, project.ID, "allowed_format_versions = [1, 2]\n\t\tdefault_format_version  = 2"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("lakekeeper_warehouse.policy", plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("lakekeeper_warehouse.policy", "default_format_version", "2"),
					resource.TestCheckResourceAttr("lakekeeper_warehouse.policy", "allowed_format_versions.#", "2"),
				),
			},
			{
				Config: testAccWarehousePolicyConfig(rName, project.ID, "allowed_format_versions = [2, 3]\n\t\tdefault_format_version  = 2"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("lakekeeper_warehouse.policy", plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("lakekeeper_warehouse.policy", "allowed_format_versions.#", "2"),
					resource.TestCheckTypeSetElemAttr("lakekeeper_warehouse.policy", "allowed_format_versions.*", "2"),
					resource.TestCheckTypeSetElemAttr("lakekeeper_warehouse.policy", "allowed_format_versions.*", "3"),
					resource.TestCheckResourceAttr("lakekeeper_warehouse.policy", "default_format_version", "2"),
					resource.TestCheckResourceAttr("lakekeeper_warehouse.policy", "managed_by", "self-managed"),
				),
			},
			{
				ResourceName:            "lakekeeper_warehouse.policy",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"storage_profile.s3.credential"},
			},
			{
				Config: testAccWarehousePolicyConfig(rName, project.ID, ""),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("lakekeeper_warehouse.policy", "allowed_format_versions.#", "2"),
					resource.TestCheckTypeSetElemAttr("lakekeeper_warehouse.policy", "allowed_format_versions.*", "2"),
					resource.TestCheckTypeSetElemAttr("lakekeeper_warehouse.policy", "allowed_format_versions.*", "3"),
					resource.TestCheckResourceAttr("lakekeeper_warehouse.policy", "default_format_version", "2"),
					resource.TestCheckResourceAttr("lakekeeper_warehouse.policy", "managed_by", "self-managed"),
				),
			},
		},
	})
}

func TestAccLakekeeperWarehouse_formatVersionPolicyDefaultMustBeAllowed(t *testing.T) {
	rName := acctest.RandString(8)
	project := testutil.CreateProject(t)

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckLakekeeperWarehouseDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccWarehousePolicyConfig(rName, project.ID, "allowed_format_versions = [1, 2]\n\t\tdefault_format_version  = 2"),
				Check:  resource.TestCheckResourceAttr("lakekeeper_warehouse.policy", "default_format_version", "2"),
			},
			{
				Config:      testAccWarehousePolicyConfig(rName, project.ID, "allowed_format_versions = [1]\n\t\tdefault_format_version  = 2"),
				ExpectError: regexp.MustCompile(`default_format_version 2 must be in allowed_format_versions \[1\]`),
			},
		},
	})
}

func TestAccLakekeeperWarehouse_formatVersionPolicyDrift(t *testing.T) {
	rName := acctest.RandString(8)
	project := testutil.CreateProject(t)
	policy := "allowed_format_versions = [1, 2]\n\t\tdefault_format_version  = 1"

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckLakekeeperWarehouseDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccWarehousePolicyConfig(rName, project.ID, policy),
				// The Check function changes the policy out of band, so the
				// post-apply refresh plan must be non-empty: that is the drift
				// this test detects and repairs in the next step.
				ExpectNonEmptyPlan: true,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("lakekeeper_warehouse.policy", "default_format_version", "1"),
					func(s *terraform.State) error {
						rs, ok := s.RootModule().Resources["lakekeeper_warehouse.policy"]
						if !ok {
							return fmt.Errorf("lakekeeper_warehouse.policy not found in state")
						}
						_, warehouseID, err := splitInternalID(types.StringValue(rs.Primary.ID))
						if err != nil {
							return err
						}
						return testutil.TestLakekeeperClient.UpdateWarehouseFormatVersionPolicy(context.Background(), warehouseID, []int32{1, 2, 3}, new(int32(3)))
					},
				),
			},
			{
				Config: testAccWarehousePolicyConfig(rName, project.ID, policy),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("lakekeeper_warehouse.policy", plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("lakekeeper_warehouse.policy", "default_format_version", "1"),
					resource.TestCheckResourceAttr("lakekeeper_warehouse.policy", "allowed_format_versions.#", "2"),
				),
			},
		},
	})
}

func TestAccLakekeeperWarehouse_managedByRequiresInstanceAdmin(t *testing.T) {
	rName := acctest.RandString(8)
	project := testutil.CreateProject(t)

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckLakekeeperWarehouseDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccWarehousePolicyConfig(rName, project.ID, ""),
				Check:  resource.TestCheckResourceAttr("lakekeeper_warehouse.policy", "managed_by", "self-managed"),
			},
			{
				Config:      testAccWarehousePolicyConfig(rName, project.ID, `managed_by = "instance-admin"`),
				ExpectError: regexp.MustCompile(`instance-admin privilege`),
			},
		},
	})
}

func TestAccLakekeeperWarehouse_managedByCreateRequiresInstanceAdmin(t *testing.T) {
	rName := acctest.RandString(8)
	project := testutil.CreateProject(t)

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckLakekeeperWarehouseDestroy,
		Steps: []resource.TestStep{
			{
				Config:      testAccWarehousePolicyConfig(rName, project.ID, `managed_by = "instance-admin"`),
				ExpectError: regexp.MustCompile(`instance-admin privilege`),
			},
		},
	})
}

func testAccCheckLakekeeperWarehouseDestroy(s *terraform.State) error {
	for _, rs := range s.RootModule().Resources {
		if rs.Type != "lakekeeper_warehouse" {
			continue
		}

		_, warehouseID, err := splitInternalID(types.StringValue(rs.Primary.ID))
		if err != nil {
			return err
		}
		if _, err := testutil.TestLakekeeperClient.GetWarehouse(context.Background(), warehouseID); err == nil {
			return fmt.Errorf("Warehouse with id %s still exists", rs.Primary.ID)
		}
		return nil
	}
	return nil
}
