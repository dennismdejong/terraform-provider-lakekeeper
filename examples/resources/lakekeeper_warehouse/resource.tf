resource "lakekeeper_project" "bi" {
  name = "bi"
}

# create a warehouse: S3 storage with Access Key
resource "lakekeeper_warehouse" "aws" {
  allowed_format_versions = [1, 2, 3]
  default_format_version  = 2
  managed_by              = "self-managed"
  project_id              = lakekeeper_project.bi.id
  name                    = "aws"
  protected               = false
  active                  = true
  managed_access          = true
  storage_profile = {
    s3 = {
      region = "us-east-1"
      bucket = "mybucket"
      credential = {
        access_key = {
          access_key_id     = "AKIAEXAMPLE1234567890"
          secret_access_key = "wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEY"
        }
      }
    }
  }
  delete_profile = {
    type               = "soft"
    expiration_seconds = 3600
  }
}

# Create a warehouse whose S3 credentials stay out of Terraform state.
# Write-only attributes require Terraform 1.11 or later and accept values from
# ephemeral resources. Increment credential_wo_version whenever a write-only
# secret changes, so Terraform sends the new value to Lakekeeper.
ephemeral "vault_kv_secret_v2" "s3_creds" {
  mount = "secret"
  name  = "lakekeeper/s3"
}

resource "lakekeeper_warehouse" "aws_ephemeral" {
  project_id = lakekeeper_project.bi.id
  name       = "aws-ephemeral"
  storage_profile = {
    s3 = {
      region = "us-east-1"
      bucket = "mybucket"
      credential = {
        access_key = {
          access_key_id_wo      = ephemeral.vault_kv_secret_v2.s3_creds.data["access_key_id"]
          secret_access_key_wo  = ephemeral.vault_kv_secret_v2.s3_creds.data["secret_access_key"]
          credential_wo_version = 1
        }
      }
    }
  }
}

# Create a warehouse: GCS with Service Account Key
resource "lakekeeper_warehouse" "gcs" {
  project_id     = lakekeeper_project.bi.id
  name           = "gcs"
  protected      = false
  active         = true
  managed_access = false
  storage_profile = {
    gcs = {
      bucket = "mybucket"
      credential = {
        service_account_key = {
          key = file("key.json")
        }
      }
    }
  }
  delete_profile = {
    type               = "soft"
    expiration_seconds = 3600
  }
}

# Create a warehouse: ADLS with Azure System Identity
resource "lakekeeper_warehouse" "adls" {
  project_id     = lakekeeper_project.bi.id
  name           = "adls"
  protected      = false
  active         = true
  managed_access = false
  storage_profile = {
    adls = {
      account_name = "myaccount"
      filesystem   = "myfilesystem"
      credential = {
        azure_system_identity = {}
      }
    }
  }
}
