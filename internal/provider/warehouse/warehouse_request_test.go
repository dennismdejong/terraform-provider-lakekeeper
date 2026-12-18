package warehouse_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/lakekeeper/terraform-provider-lakekeeper/internal/provider/api"
	"github.com/lakekeeper/terraform-provider-lakekeeper/internal/provider/warehouse"
)

const gcsKeyJSON = `{"type":"service_account","project_id":"p","client_email":"e@p.iam.gserviceaccount.com"}`

func s3Profile(cred *warehouse.S3CredentialWrapper) *warehouse.StorageProfileModel {
	return &warehouse.StorageProfileModel{S3: &warehouse.S3StorageProfileModel{
		Bucket:                    types.StringValue("bucket"),
		Region:                    types.StringValue("eu-central-1"),
		STSEnabled:                types.BoolValue(true),
		KeyPrefix:                 types.StringValue("prefix"),
		AllowAlternativeProtocols: types.BoolUnknown(),
		Endpoint:                  types.StringNull(),
		Flavor:                    types.StringValue(api.S3FlavorS3Compat),
		PathStyleAccess:           types.BoolValue(true),
		STSTokenValiditySeconds:   types.Int64Value(60),
		Credential:                cred,
	}}
}

func adlsProfile(cred *warehouse.ADLSCredentialWrapper) *warehouse.StorageProfileModel {
	return &warehouse.StorageProfileModel{ADLS: &warehouse.ADLSStorageProfileModel{
		AccountName: types.StringValue("account"),
		Filesystem:  types.StringValue("fs"),
		Host:        types.StringUnknown(),
		KeyPrefix:   types.StringValue("prefix"),
		Credential:  cred,
	}}
}

func gcsProfile(cred *warehouse.GCSCredentialWrapper) *warehouse.StorageProfileModel {
	return &warehouse.StorageProfileModel{GCS: &warehouse.GCSStorageProfileModel{
		Bucket:     types.StringValue("bucket"),
		KeyPrefix:  types.StringNull(),
		Credential: cred,
	}}
}

func int64Set(values ...int64) types.Set {
	elems := make([]attr.Value, len(values))
	for i, v := range values {
		elems[i] = types.Int64Value(v)
	}
	return types.SetValueMust(types.Int64Type, elems)
}

var (
	wantS3Profile = &api.S3StorageProfile{
		Bucket:                  "bucket",
		Region:                  "eu-central-1",
		STSEnabled:              true,
		KeyPrefix:               new("prefix"),
		Flavor:                  new(api.S3FlavorS3Compat),
		PathStyleAccess:         new(true),
		STSTokenValiditySeconds: new(int64(60)),
	}
	wantADLSProfile = &api.ADLSStorageProfile{
		AccountName: "account",
		Filesystem:  "fs",
		KeyPrefix:   new("prefix"),
	}
	wantGCSProfile = &api.GCSStorageProfile{Bucket: "bucket"}
)

func TestWarehouseRequest_StorageProfileAndCredential(t *testing.T) {
	tests := []struct {
		name        string
		profile     *warehouse.StorageProfileModel
		wantProfile api.StorageProfile
		wantCred    api.StorageCredential
	}{
		{
			name: "s3 access key",
			profile: s3Profile(&warehouse.S3CredentialWrapper{AccessKey: &warehouse.S3AccessKeyCredsModel{
				AccessKeyID:     types.StringValue("id"),
				SecretAccessKey: types.StringValue("secret"),
				ExternalID:      types.StringValue("ext"),
			}}),
			wantProfile: wantS3Profile,
			wantCred:    &api.S3AccessKeyCredential{AccessKeyID: "id", SecretAccessKey: "secret", ExternalID: new("ext")},
		},
		{
			name: "s3 cloudflare r2",
			profile: s3Profile(&warehouse.S3CredentialWrapper{CloudflareR2: &warehouse.CloudflareR2CredsModel{
				AccessKeyID:     types.StringValue("id"),
				SecretAccessKey: types.StringValue("secret"),
				AccountID:       types.StringValue("account"),
				Token:           types.StringValue("token"),
			}}),
			wantProfile: wantS3Profile,
			wantCred:    &api.CloudflareR2Credential{AccessKeyID: "id", SecretAccessKey: "secret", AccountID: "account", Token: "token"},
		},
		{
			name: "s3 aws system identity",
			profile: s3Profile(&warehouse.S3CredentialWrapper{AWSSystemIdentity: &warehouse.AWSSystemIdentityCredsModel{
				ExternalID: types.StringValue("ext"),
			}}),
			wantProfile: wantS3Profile,
			wantCred:    &api.S3SystemIdentityCredential{ExternalID: "ext"},
		},
		{
			name: "adls shared access key",
			profile: adlsProfile(&warehouse.ADLSCredentialWrapper{SharedAccessKey: &warehouse.AZSharedAccessKeyCredsModel{
				Key: types.StringValue("key"),
			}}),
			wantProfile: wantADLSProfile,
			wantCred:    &api.AzureSharedAccessKeyCredential{Key: "key"},
		},
		{
			name: "adls client credentials",
			profile: adlsProfile(&warehouse.ADLSCredentialWrapper{ClientCredentials: &warehouse.AZClientCredentialsCredsModel{
				ClientID:     types.StringValue("client"),
				ClientSecret: types.StringValue("secret"),
				TenantID:     types.StringValue("tenant"),
			}}),
			wantProfile: wantADLSProfile,
			wantCred:    &api.AzureClientCredentials{ClientID: "client", ClientSecret: "secret", TenantID: "tenant"},
		},
		{
			name: "adls azure system identity",
			profile: adlsProfile(&warehouse.ADLSCredentialWrapper{SystemIdentity: &warehouse.AzureSystemIdentityCredsModel{
				Enabled: types.BoolValue(true),
			}}),
			wantProfile: wantADLSProfile,
			wantCred:    &api.AzureManagedIdentityCredential{},
		},
		{
			name: "gcs service account key",
			profile: gcsProfile(&warehouse.GCSCredentialWrapper{ServiceAccountKey: &warehouse.GCSServiceAccountKeyCredsModel{
				Key: types.StringValue(gcsKeyJSON),
			}}),
			wantProfile: wantGCSProfile,
			wantCred: &api.GCSServiceAccountKeyCredential{Key: api.GCSServiceKey{
				Type: "service_account", ProjectID: "p", ClientEmail: "e@p.iam.gserviceaccount.com",
			}},
		},
		{
			name: "gcs gcp system identity",
			profile: gcsProfile(&warehouse.GCSCredentialWrapper{SystemIdentity: &warehouse.GCPSystemIdentityCredsModel{
				Enabled: types.BoolValue(true),
			}}),
			wantProfile: wantGCSProfile,
			wantCred:    &api.GCSSystemIdentityCredential{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := warehouse.ResourceModel{Name: types.StringValue("wh"), StorageProfile: tt.profile}

			got, err := m.WarehouseRequest()
			if err != nil {
				t.Fatalf("WarehouseRequest: %v", err)
			}

			want := &api.CreateWarehouseRequest{
				Name:              "wh",
				StorageProfile:    tt.wantProfile,
				StorageCredential: tt.wantCred,
				DeleteProfile:     &api.DeleteProfile{Type: api.DeleteProfileTypeHard},
			}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("got  %#v\nwant %#v", got, want)
			}
		})
	}
}

func TestWarehouseRequest_WriteOnlyCredentials(t *testing.T) {
	tests := []struct {
		name        string
		profile     *warehouse.StorageProfileModel
		wantProfile api.StorageProfile
		wantCred    api.StorageCredential
	}{
		{
			name: "s3 access key",
			profile: s3Profile(&warehouse.S3CredentialWrapper{AccessKey: &warehouse.S3AccessKeyCredsModel{
				AccessKeyIDWO:       types.StringValue("id"),
				SecretAccessKeyWO:   types.StringValue("secret"),
				ExternalIDWO:        types.StringValue("ext"),
				CredentialWOVersion: types.Int64Value(2),
			}}),
			wantProfile: wantS3Profile,
			wantCred:    &api.S3AccessKeyCredential{AccessKeyID: "id", SecretAccessKey: "secret", ExternalID: new("ext")},
		},
		{
			name: "s3 cloudflare r2",
			profile: s3Profile(&warehouse.S3CredentialWrapper{CloudflareR2: &warehouse.CloudflareR2CredsModel{
				AccessKeyIDWO:     types.StringValue("id"),
				SecretAccessKeyWO: types.StringValue("secret"),
				AccountIDWO:       types.StringValue("account"),
				TokenWO:           types.StringValue("token"),
			}}),
			wantProfile: wantS3Profile,
			wantCred:    &api.CloudflareR2Credential{AccessKeyID: "id", SecretAccessKey: "secret", AccountID: "account", Token: "token"},
		},
		{
			name: "s3 aws system identity",
			profile: s3Profile(&warehouse.S3CredentialWrapper{AWSSystemIdentity: &warehouse.AWSSystemIdentityCredsModel{
				ExternalIDWO: types.StringValue("ext"),
			}}),
			wantProfile: wantS3Profile,
			wantCred:    &api.S3SystemIdentityCredential{ExternalID: "ext"},
		},
		{
			name: "adls shared access key",
			profile: adlsProfile(&warehouse.ADLSCredentialWrapper{SharedAccessKey: &warehouse.AZSharedAccessKeyCredsModel{
				KeyWO: types.StringValue("key"),
			}}),
			wantProfile: wantADLSProfile,
			wantCred:    &api.AzureSharedAccessKeyCredential{Key: "key"},
		},
		{
			name: "adls client credentials",
			profile: adlsProfile(&warehouse.ADLSCredentialWrapper{ClientCredentials: &warehouse.AZClientCredentialsCredsModel{
				ClientIDWO:     types.StringValue("client"),
				ClientSecretWO: types.StringValue("secret"),
				TenantIDWO:     types.StringValue("tenant"),
			}}),
			wantProfile: wantADLSProfile,
			wantCred:    &api.AzureClientCredentials{ClientID: "client", ClientSecret: "secret", TenantID: "tenant"},
		},
		{
			name: "gcs service account key",
			profile: gcsProfile(&warehouse.GCSCredentialWrapper{ServiceAccountKey: &warehouse.GCSServiceAccountKeyCredsModel{
				KeyWO: types.StringValue(gcsKeyJSON),
			}}),
			wantProfile: wantGCSProfile,
			wantCred: &api.GCSServiceAccountKeyCredential{Key: api.GCSServiceKey{
				Type: "service_account", ProjectID: "p", ClientEmail: "e@p.iam.gserviceaccount.com",
			}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := warehouse.ResourceModel{Name: types.StringValue("wh"), StorageProfile: tt.profile}

			got, err := m.WarehouseRequest()
			if err != nil {
				t.Fatalf("WarehouseRequest: %v", err)
			}

			want := &api.CreateWarehouseRequest{
				Name:              "wh",
				StorageProfile:    tt.wantProfile,
				StorageCredential: tt.wantCred,
				DeleteProfile:     &api.DeleteProfile{Type: api.DeleteProfileTypeHard},
			}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("got  %#v\nwant %#v", got, want)
			}
		})
	}
}

func TestWarehouseRequest_WriteOnlyConflicts(t *testing.T) {
	tests := []struct {
		name    string
		profile *warehouse.StorageProfileModel
		wantErr string
	}{
		{
			name: "required secret in both forms",
			profile: s3Profile(&warehouse.S3CredentialWrapper{AccessKey: &warehouse.S3AccessKeyCredsModel{
				AccessKeyID: types.StringValue("id"), AccessKeyIDWO: types.StringValue("id-wo"),
				SecretAccessKey: types.StringValue("secret"),
			}}),
			wantErr: "only one of access_key_id and access_key_id_wo may be set",
		},
		{
			name: "optional secret in both forms",
			profile: s3Profile(&warehouse.S3CredentialWrapper{AccessKey: &warehouse.S3AccessKeyCredsModel{
				AccessKeyID: types.StringValue("id"), SecretAccessKey: types.StringValue("secret"),
				ExternalID: types.StringValue("ext"), ExternalIDWO: types.StringValue("ext-wo"),
			}}),
			wantErr: "only one of external_id and external_id_wo may be set",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := warehouse.ResourceModel{Name: types.StringValue("wh"), StorageProfile: tt.profile}

			_, err := m.WarehouseRequest()
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("error %v does not contain %q", err, tt.wantErr)
			}
		})
	}
}

func TestResourceModel_WithWriteOnlyMergesConfig(t *testing.T) {
	plan := warehouse.ResourceModel{
		Name: types.StringValue("wh"),
		StorageProfile: s3Profile(&warehouse.S3CredentialWrapper{AccessKey: &warehouse.S3AccessKeyCredsModel{
			AccessKeyID:     types.StringNull(),
			SecretAccessKey: types.StringNull(),
			ExternalID:      types.StringNull(),
		}}),
	}
	config := warehouse.ResourceModel{
		StorageProfile: s3Profile(&warehouse.S3CredentialWrapper{AccessKey: &warehouse.S3AccessKeyCredsModel{
			AccessKeyIDWO:       types.StringValue("wo-id"),
			SecretAccessKeyWO:   types.StringValue("wo-secret"),
			ExternalIDWO:        types.StringValue("wo-ext"),
			CredentialWOVersion: types.Int64Value(2),
		}}),
	}

	merged, err := plan.WithWriteOnly(config)
	if err != nil {
		t.Fatalf("WithWriteOnly: %v", err)
	}

	got, err := merged.WarehouseRequest()
	if err != nil {
		t.Fatalf("WarehouseRequest: %v", err)
	}

	wantCredential := &api.S3AccessKeyCredential{
		AccessKeyID:     "wo-id",
		SecretAccessKey: "wo-secret",
		ExternalID:      new("wo-ext"),
	}
	if !reflect.DeepEqual(got.StorageCredential, wantCredential) {
		t.Errorf("credential: got %#v, want %#v", got.StorageCredential, wantCredential)
	}

	// The plan is left untouched: write-only values must never reach state.
	plain := plan.StorageProfile.S3.Credential.AccessKey
	if !plain.SecretAccessKeyWO.IsNull() || !plain.ExternalIDWO.IsNull() {
		t.Errorf("plan was modified: %#v", plain)
	}
}

func TestResourceModel_WithWriteOnlyRejectsConflict(t *testing.T) {
	plan := warehouse.ResourceModel{
		Name: types.StringValue("wh"),
		StorageProfile: s3Profile(&warehouse.S3CredentialWrapper{AccessKey: &warehouse.S3AccessKeyCredsModel{
			AccessKeyID:     types.StringValue("plan-id"),
			SecretAccessKey: types.StringValue("plan-secret"),
		}}),
	}
	config := warehouse.ResourceModel{
		StorageProfile: s3Profile(&warehouse.S3CredentialWrapper{AccessKey: &warehouse.S3AccessKeyCredsModel{
			AccessKeyIDWO:     types.StringValue("wo-id"),
			SecretAccessKeyWO: types.StringValue("wo-secret"),
		}}),
	}

	merged, err := plan.WithWriteOnly(config)
	if err != nil {
		t.Fatalf("WithWriteOnly: %v", err)
	}
	if _, err := merged.WarehouseRequest(); err == nil || !strings.Contains(err.Error(), "only one of access_key_id and access_key_id_wo") {
		t.Fatalf("error %v does not report the plain/write-only conflict", err)
	}
}

func TestWarehouseRequest_DeleteProfile(t *testing.T) {
	tests := []struct {
		name  string
		model *warehouse.DeleteProfileModel
		want  *api.DeleteProfile
	}{
		{
			name:  "soft",
			model: &warehouse.DeleteProfileModel{Type: types.StringValue("soft"), ExpirationSeconds: types.Int32Value(600)},
			want:  &api.DeleteProfile{Type: api.DeleteProfileTypeSoft, ExpirationSeconds: 600},
		},
		{
			name:  "hard",
			model: &warehouse.DeleteProfileModel{Type: types.StringValue("hard"), ExpirationSeconds: types.Int32Null()},
			want:  &api.DeleteProfile{Type: api.DeleteProfileTypeHard},
		},
		{
			name:  "unknown type means hard",
			model: &warehouse.DeleteProfileModel{Type: types.StringUnknown(), ExpirationSeconds: types.Int32Unknown()},
			want:  &api.DeleteProfile{Type: api.DeleteProfileTypeHard},
		},
		{
			name:  "absent means hard",
			model: nil,
			want:  &api.DeleteProfile{Type: api.DeleteProfileTypeHard},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := warehouse.ResourceModel{
				Name:           types.StringValue("wh"),
				StorageProfile: gcsProfile(&warehouse.GCSCredentialWrapper{SystemIdentity: &warehouse.GCPSystemIdentityCredsModel{}}),
				DeleteProfile:  tt.model,
			}

			got, err := m.WarehouseRequest()
			if err != nil {
				t.Fatalf("WarehouseRequest: %v", err)
			}
			if !reflect.DeepEqual(got.DeleteProfile, tt.want) {
				t.Errorf("delete profile: got %#v, want %#v", got.DeleteProfile, tt.want)
			}
		})
	}
}

func TestWarehouseRequest_Errors(t *testing.T) {
	accessKey := &warehouse.S3CredentialWrapper{AccessKey: &warehouse.S3AccessKeyCredsModel{
		AccessKeyID: types.StringValue("id"), SecretAccessKey: types.StringValue("secret"),
	}}
	systemIdentity := &warehouse.GCSCredentialWrapper{SystemIdentity: &warehouse.GCPSystemIdentityCredsModel{}}

	tests := []struct {
		name    string
		model   warehouse.ResourceModel
		wantErr string
	}{
		{
			name:    "no storage profile",
			model:   warehouse.ResourceModel{},
			wantErr: "storage profile is required",
		},
		{
			name:    "empty storage profile",
			model:   warehouse.ResourceModel{StorageProfile: &warehouse.StorageProfileModel{}},
			wantErr: "you can set one and only one storage profile, got 0",
		},
		{
			name: "two storage profiles",
			model: warehouse.ResourceModel{StorageProfile: &warehouse.StorageProfileModel{
				S3:  s3Profile(accessKey).S3,
				GCS: gcsProfile(systemIdentity).GCS,
			}},
			wantErr: "you can set one and only one storage profile, got 2",
		},
		{
			name: "s3 without bucket",
			model: func() warehouse.ResourceModel {
				sp := s3Profile(accessKey)
				sp.S3.Bucket = types.StringNull()
				return warehouse.ResourceModel{StorageProfile: sp}
			}(),
			wantErr: "bucket is required",
		},
		{
			name: "s3 without region",
			model: func() warehouse.ResourceModel {
				sp := s3Profile(accessKey)
				sp.S3.Region = types.StringUnknown()
				return warehouse.ResourceModel{StorageProfile: sp}
			}(),
			wantErr: "region is required",
		},
		{
			name: "adls without filesystem",
			model: func() warehouse.ResourceModel {
				sp := adlsProfile(&warehouse.ADLSCredentialWrapper{SystemIdentity: &warehouse.AzureSystemIdentityCredsModel{}})
				sp.ADLS.Filesystem = types.StringNull()
				return warehouse.ResourceModel{StorageProfile: sp}
			}(),
			wantErr: "filesystem is required",
		},
		{
			name:    "no storage credential",
			model:   warehouse.ResourceModel{StorageProfile: gcsProfile(nil)},
			wantErr: "credential is required",
		},
		{
			name:    "empty storage credential",
			model:   warehouse.ResourceModel{StorageProfile: s3Profile(&warehouse.S3CredentialWrapper{})},
			wantErr: "you can set one and only one storage credential, got 0",
		},
		{
			name: "s3 access key without secret",
			model: warehouse.ResourceModel{StorageProfile: s3Profile(&warehouse.S3CredentialWrapper{AccessKey: &warehouse.S3AccessKeyCredsModel{
				AccessKeyID: types.StringValue("id"), SecretAccessKey: types.StringNull(),
			}})},
			wantErr: "secret_access_key is required",
		},
		{
			name: "cloudflare r2 without token",
			model: warehouse.ResourceModel{StorageProfile: s3Profile(&warehouse.S3CredentialWrapper{CloudflareR2: &warehouse.CloudflareR2CredsModel{
				AccessKeyID: types.StringValue("id"), SecretAccessKey: types.StringValue("s"), AccountID: types.StringValue("a"), Token: types.StringNull(),
			}})},
			wantErr: "token is required",
		},
		{
			name: "adls client credentials without tenant",
			model: warehouse.ResourceModel{StorageProfile: adlsProfile(&warehouse.ADLSCredentialWrapper{ClientCredentials: &warehouse.AZClientCredentialsCredsModel{
				ClientID: types.StringValue("c"), ClientSecret: types.StringValue("s"), TenantID: types.StringNull(),
			}})},
			wantErr: "tenant_id is required",
		},
		{
			name: "gcs service account key that is not JSON",
			model: warehouse.ResourceModel{StorageProfile: gcsProfile(&warehouse.GCSCredentialWrapper{ServiceAccountKey: &warehouse.GCSServiceAccountKeyCredsModel{
				Key: types.StringValue("not json"),
			}})},
			wantErr: "invalid character",
		},
		{
			name: "invalid delete profile type",
			model: warehouse.ResourceModel{
				StorageProfile: gcsProfile(systemIdentity),
				DeleteProfile:  &warehouse.DeleteProfileModel{Type: types.StringValue("later")},
			},
			wantErr: "incorrect delete profile definition, type must be [soft,hard]",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := tt.model.WarehouseRequest()
			if err == nil {
				t.Fatalf("expected error containing %q, got request %#v", tt.wantErr, got)
			}
			if !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("error %q does not contain %q", err, tt.wantErr)
			}
		})
	}
}

func TestWarehouseRequest_FormatVersionPolicyAndManagedBy(t *testing.T) {
	profile := func() *warehouse.StorageProfileModel {
		return gcsProfile(&warehouse.GCSCredentialWrapper{SystemIdentity: &warehouse.GCPSystemIdentityCredsModel{}})
	}

	tests := []struct {
		name           string
		allowed        types.Set
		defaultVersion types.Int64
		managedBy      types.String
		wantAllowed    []int32
		wantDefault    *int32
		wantManagedBy  string
	}{
		{
			name:           "omitted null",
			allowed:        types.SetNull(types.Int64Type),
			defaultVersion: types.Int64Null(),
			managedBy:      types.StringNull(),
			wantAllowed:    nil,
			wantDefault:    nil,
			wantManagedBy:  "",
		},
		{
			name:           "omitted unknown",
			allowed:        types.SetUnknown(types.Int64Type),
			defaultVersion: types.Int64Unknown(),
			managedBy:      types.StringUnknown(),
			wantAllowed:    nil,
			wantDefault:    nil,
			wantManagedBy:  "",
		},
		{
			name:           "allowed and default",
			allowed:        int64Set(1, 3),
			defaultVersion: types.Int64Value(3),
			managedBy:      types.StringValue(api.WarehouseManagedBySelfManaged),
			wantAllowed:    []int32{1, 3},
			wantDefault:    new(int32(3)),
			wantManagedBy:  api.WarehouseManagedBySelfManaged,
		},
		{
			name:           "default only with allowed unknown",
			allowed:        types.SetUnknown(types.Int64Type),
			defaultVersion: types.Int64Value(2),
			managedBy:      types.StringValue(api.WarehouseManagedByInstanceAdmin),
			wantAllowed:    nil,
			wantDefault:    new(int32(2)),
			wantManagedBy:  api.WarehouseManagedByInstanceAdmin,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := warehouse.ResourceModel{
				Name:                  types.StringValue("wh"),
				StorageProfile:        profile(),
				AllowedFormatVersions: tt.allowed,
				DefaultFormatVersion:  tt.defaultVersion,
				ManagedBy:             tt.managedBy,
			}

			got, err := m.WarehouseRequest()
			if err != nil {
				t.Fatalf("WarehouseRequest: %v", err)
			}

			if !reflect.DeepEqual(got.AllowedFormatVersions, tt.wantAllowed) {
				t.Errorf("allowed format versions: got %v, want %v", got.AllowedFormatVersions, tt.wantAllowed)
			}
			if !reflect.DeepEqual(got.DefaultFormatVersion, tt.wantDefault) {
				t.Errorf("default format version: got %v, want %v", got.DefaultFormatVersion, tt.wantDefault)
			}
			if !reflect.DeepEqual(got.ManagedBy, tt.wantManagedBy) {
				t.Errorf("managed_by: got %q, want %q", got.ManagedBy, tt.wantManagedBy)
			}
		})
	}
}

func TestWarehouseRequest_FormatVersionPolicyErrors(t *testing.T) {
	profile := func() *warehouse.StorageProfileModel {
		return gcsProfile(&warehouse.GCSCredentialWrapper{SystemIdentity: &warehouse.GCPSystemIdentityCredsModel{}})
	}

	tests := []struct {
		name           string
		allowed        types.Set
		defaultVersion types.Int64
		managedBy      types.String
		wantErr        string
	}{
		{
			name:           "empty allowed set",
			allowed:        int64Set(),
			defaultVersion: types.Int64Null(),
			managedBy:      types.StringNull(),
			wantErr:        "allowed_format_versions must contain at least one version",
		},
		{
			name:           "allowed contains version outside 1 to 3",
			allowed:        int64Set(1, 4),
			defaultVersion: types.Int64Null(),
			managedBy:      types.StringNull(),
			wantErr:        "allowed_format_versions must be a non-empty subset of [1, 2, 3], got 4",
		},
		{
			name:           "default outside 1 to 3",
			allowed:        int64Set(1, 2),
			defaultVersion: types.Int64Value(4),
			managedBy:      types.StringNull(),
			wantErr:        "default_format_version must be one of [1, 2, 3], got 4",
		},
		{
			name:           "default not in allowed",
			allowed:        int64Set(1, 2),
			defaultVersion: types.Int64Value(3),
			managedBy:      types.StringNull(),
			wantErr:        "default_format_version 3 must be in allowed_format_versions [1 2]",
		},
		{
			name:           "invalid managed_by",
			allowed:        int64Set(1, 2),
			defaultVersion: types.Int64Value(2),
			managedBy:      types.StringValue("other"),
			wantErr:        "incorrect managed_by: other, valid: [self-managed,instance-admin]",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := warehouse.ResourceModel{
				Name:                  types.StringValue("wh"),
				StorageProfile:        profile(),
				AllowedFormatVersions: tt.allowed,
				DefaultFormatVersion:  tt.defaultVersion,
				ManagedBy:             tt.managedBy,
			}

			_, err := m.WarehouseRequest()
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("error %v does not contain %q", err, tt.wantErr)
			}
		})
	}
}

func TestResourceModel_FormatVersionPolicyUpdate(t *testing.T) {
	tests := []struct {
		name           string
		allowed        types.Set
		defaultVersion types.Int64
		wantAllowed    []int32
		wantDefault    *int32
		wantErr        string
	}{
		{
			name:           "default null",
			allowed:        int64Set(2, 3),
			defaultVersion: types.Int64Null(),
			wantAllowed:    []int32{2, 3},
			wantDefault:    nil,
		},
		{
			name:           "default unknown",
			allowed:        int64Set(1, 2),
			defaultVersion: types.Int64Unknown(),
			wantAllowed:    []int32{1, 2},
			wantDefault:    nil,
		},
		{
			name:           "default set",
			allowed:        int64Set(1, 2),
			defaultVersion: types.Int64Value(2),
			wantAllowed:    []int32{1, 2},
			wantDefault:    new(int32(2)),
		},
		{
			name:           "allowed null",
			allowed:        types.SetNull(types.Int64Type),
			defaultVersion: types.Int64Null(),
			wantErr:        "allowed_format_versions is required to update the warehouse format-version policy",
		},
		{
			name:           "allowed unknown",
			allowed:        types.SetUnknown(types.Int64Type),
			defaultVersion: types.Int64Null(),
			wantErr:        "allowed_format_versions is required to update the warehouse format-version policy",
		},
		{
			name:           "allowed empty",
			allowed:        int64Set(),
			defaultVersion: types.Int64Null(),
			wantErr:        "allowed_format_versions must contain at least one version",
		},
		{
			name:           "default not allowed",
			allowed:        int64Set(1),
			defaultVersion: types.Int64Value(2),
			wantErr:        "default_format_version 2 must be in allowed_format_versions [1]",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := warehouse.ResourceModel{
				AllowedFormatVersions: tt.allowed,
				DefaultFormatVersion:  tt.defaultVersion,
			}

			gotAllowed, gotDefault, err := m.FormatVersionPolicyUpdate()
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("error %v does not contain %q", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("FormatVersionPolicyUpdate: %v", err)
			}
			if !reflect.DeepEqual(gotAllowed, tt.wantAllowed) {
				t.Errorf("allowed format versions: got %v, want %v", gotAllowed, tt.wantAllowed)
			}
			if !reflect.DeepEqual(gotDefault, tt.wantDefault) {
				t.Errorf("default format version: got %v, want %v", gotDefault, tt.wantDefault)
			}
		})
	}
}
