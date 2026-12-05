package warehouse

import (
	"encoding/json"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/lakekeeper/terraform-provider-lakekeeper/internal/provider/api"
)

type (
	storageCredential interface {
		toAPI() (api.StorageCredential, error)
		isEmpty() bool
		// withWriteOnly returns a copy of the credential with the write-only
		// values taken from config, which is the same credential type.
		withWriteOnly(config storageCredential) (storageCredential, error)
	}

	S3AccessKeyCredsModel struct {
		AccessKeyID         types.String `tfsdk:"access_key_id"`
		AccessKeyIDWO       types.String `tfsdk:"access_key_id_wo"`
		SecretAccessKey     types.String `tfsdk:"secret_access_key"`
		SecretAccessKeyWO   types.String `tfsdk:"secret_access_key_wo"`
		ExternalID          types.String `tfsdk:"external_id"`
		ExternalIDWO        types.String `tfsdk:"external_id_wo"`
		CredentialWOVersion types.Int64  `tfsdk:"credential_wo_version"`
	}

	AWSSystemIdentityCredsModel struct {
		ExternalID          types.String `tfsdk:"external_id"`
		ExternalIDWO        types.String `tfsdk:"external_id_wo"`
		CredentialWOVersion types.Int64  `tfsdk:"credential_wo_version"`
	}

	CloudflareR2CredsModel struct {
		AccessKeyID         types.String `tfsdk:"access_key_id"`
		AccessKeyIDWO       types.String `tfsdk:"access_key_id_wo"`
		SecretAccessKey     types.String `tfsdk:"secret_access_key"`
		SecretAccessKeyWO   types.String `tfsdk:"secret_access_key_wo"`
		AccountID           types.String `tfsdk:"account_id"`
		AccountIDWO         types.String `tfsdk:"account_id_wo"`
		Token               types.String `tfsdk:"token"`
		TokenWO             types.String `tfsdk:"token_wo"`
		CredentialWOVersion types.Int64  `tfsdk:"credential_wo_version"`
	}

	AZClientCredentialsCredsModel struct {
		ClientID            types.String `tfsdk:"client_id"`
		ClientIDWO          types.String `tfsdk:"client_id_wo"`
		ClientSecret        types.String `tfsdk:"client_secret"`
		ClientSecretWO      types.String `tfsdk:"client_secret_wo"`
		TenantID            types.String `tfsdk:"tenant_id"`
		TenantIDWO          types.String `tfsdk:"tenant_id_wo"`
		CredentialWOVersion types.Int64  `tfsdk:"credential_wo_version"`
	}

	AZSharedAccessKeyCredsModel struct {
		Key                 types.String `tfsdk:"key"`
		KeyWO               types.String `tfsdk:"key_wo"`
		CredentialWOVersion types.Int64  `tfsdk:"credential_wo_version"`
	}

	GCSServiceAccountKeyCredsModel struct {
		Key                 types.String `tfsdk:"key"`
		KeyWO               types.String `tfsdk:"key_wo"`
		CredentialWOVersion types.Int64  `tfsdk:"credential_wo_version"`
	}

	AzureSystemIdentityCredsModel struct {
		Enabled types.Bool `tfsdk:"enabled"`
	}
	GCPSystemIdentityCredsModel struct {
		Enabled types.Bool `tfsdk:"enabled"`
	}
)

var (
	_ storageCredential = (*S3AccessKeyCredsModel)(nil)
	_ storageCredential = (*CloudflareR2CredsModel)(nil)
	_ storageCredential = (*AWSSystemIdentityCredsModel)(nil)

	_ storageCredential = (*AZClientCredentialsCredsModel)(nil)
	_ storageCredential = (*AZSharedAccessKeyCredsModel)(nil)
	_ storageCredential = (*AzureSystemIdentityCredsModel)(nil)

	_ storageCredential = (*GCPSystemIdentityCredsModel)(nil)
	_ storageCredential = (*GCSServiceAccountKeyCredsModel)(nil)
)

func (m *S3AccessKeyCredsModel) toAPI() (api.StorageCredential, error) {
	accessKeyID, err := requiredSecret("access_key_id", m.AccessKeyID, m.AccessKeyIDWO)
	if err != nil {
		return nil, err
	}

	secretAccessKey, err := requiredSecret("secret_access_key", m.SecretAccessKey, m.SecretAccessKeyWO)
	if err != nil {
		return nil, err
	}

	externalID, err := optionalSecret("external_id", m.ExternalID, m.ExternalIDWO)
	if err != nil {
		return nil, err
	}

	return &api.S3AccessKeyCredential{
		AccessKeyID:     accessKeyID,
		SecretAccessKey: secretAccessKey,
		ExternalID:      externalID,
	}, nil
}

func (m *S3AccessKeyCredsModel) isEmpty() bool {
	return m == nil
}

func (m *S3AccessKeyCredsModel) withWriteOnly(config storageCredential) (storageCredential, error) {
	cfg, err := sameCredentialType[*S3AccessKeyCredsModel](config)
	if err != nil {
		return nil, err
	}

	merged := *m
	merged.AccessKeyIDWO = cfg.AccessKeyIDWO
	merged.SecretAccessKeyWO = cfg.SecretAccessKeyWO
	merged.ExternalIDWO = cfg.ExternalIDWO
	return &merged, nil
}

func (m *AWSSystemIdentityCredsModel) toAPI() (api.StorageCredential, error) {
	externalID, err := requiredSecret("external_id", m.ExternalID, m.ExternalIDWO)
	if err != nil {
		return nil, err
	}

	return &api.S3SystemIdentityCredential{ExternalID: externalID}, nil
}

func (m *AWSSystemIdentityCredsModel) isEmpty() bool {
	return m == nil
}

func (m *AWSSystemIdentityCredsModel) withWriteOnly(config storageCredential) (storageCredential, error) {
	cfg, err := sameCredentialType[*AWSSystemIdentityCredsModel](config)
	if err != nil {
		return nil, err
	}

	merged := *m
	merged.ExternalIDWO = cfg.ExternalIDWO
	return &merged, nil
}

func (m *CloudflareR2CredsModel) toAPI() (api.StorageCredential, error) {
	accessKeyID, err := requiredSecret("access_key_id", m.AccessKeyID, m.AccessKeyIDWO)
	if err != nil {
		return nil, err
	}

	secretAccessKey, err := requiredSecret("secret_access_key", m.SecretAccessKey, m.SecretAccessKeyWO)
	if err != nil {
		return nil, err
	}

	accountID, err := requiredSecret("account_id", m.AccountID, m.AccountIDWO)
	if err != nil {
		return nil, err
	}

	token, err := requiredSecret("token", m.Token, m.TokenWO)
	if err != nil {
		return nil, err
	}

	return &api.CloudflareR2Credential{
		AccessKeyID:     accessKeyID,
		SecretAccessKey: secretAccessKey,
		AccountID:       accountID,
		Token:           token,
	}, nil
}

func (m *CloudflareR2CredsModel) isEmpty() bool {
	return m == nil
}

func (m *CloudflareR2CredsModel) withWriteOnly(config storageCredential) (storageCredential, error) {
	cfg, err := sameCredentialType[*CloudflareR2CredsModel](config)
	if err != nil {
		return nil, err
	}

	merged := *m
	merged.AccessKeyIDWO = cfg.AccessKeyIDWO
	merged.SecretAccessKeyWO = cfg.SecretAccessKeyWO
	merged.AccountIDWO = cfg.AccountIDWO
	merged.TokenWO = cfg.TokenWO
	return &merged, nil
}

func (m *AZClientCredentialsCredsModel) toAPI() (api.StorageCredential, error) {
	clientID, err := requiredSecret("client_id", m.ClientID, m.ClientIDWO)
	if err != nil {
		return nil, err
	}

	clientSecret, err := requiredSecret("client_secret", m.ClientSecret, m.ClientSecretWO)
	if err != nil {
		return nil, err
	}

	tenantID, err := requiredSecret("tenant_id", m.TenantID, m.TenantIDWO)
	if err != nil {
		return nil, err
	}

	return &api.AzureClientCredentials{
		ClientID:     clientID,
		ClientSecret: clientSecret,
		TenantID:     tenantID,
	}, nil
}

func (m *AZClientCredentialsCredsModel) isEmpty() bool {
	return m == nil
}

func (m *AZClientCredentialsCredsModel) withWriteOnly(config storageCredential) (storageCredential, error) {
	cfg, err := sameCredentialType[*AZClientCredentialsCredsModel](config)
	if err != nil {
		return nil, err
	}

	merged := *m
	merged.ClientIDWO = cfg.ClientIDWO
	merged.ClientSecretWO = cfg.ClientSecretWO
	merged.TenantIDWO = cfg.TenantIDWO
	return &merged, nil
}

func (m *AZSharedAccessKeyCredsModel) toAPI() (api.StorageCredential, error) {
	key, err := requiredSecret("key", m.Key, m.KeyWO)
	if err != nil {
		return nil, err
	}

	return &api.AzureSharedAccessKeyCredential{Key: key}, nil
}

func (m *AZSharedAccessKeyCredsModel) isEmpty() bool {
	return m == nil
}

func (m *AZSharedAccessKeyCredsModel) withWriteOnly(config storageCredential) (storageCredential, error) {
	cfg, err := sameCredentialType[*AZSharedAccessKeyCredsModel](config)
	if err != nil {
		return nil, err
	}

	merged := *m
	merged.KeyWO = cfg.KeyWO
	return &merged, nil
}

func (m *AzureSystemIdentityCredsModel) toAPI() (api.StorageCredential, error) {
	return &api.AzureManagedIdentityCredential{}, nil
}

func (m *AzureSystemIdentityCredsModel) isEmpty() bool {
	return m == nil
}

func (m *AzureSystemIdentityCredsModel) withWriteOnly(config storageCredential) (storageCredential, error) {
	if _, err := sameCredentialType[*AzureSystemIdentityCredsModel](config); err != nil {
		return nil, err
	}

	return m, nil
}

func (m *GCSServiceAccountKeyCredsModel) toAPI() (api.StorageCredential, error) {
	encodedKey, err := requiredSecret("key", m.Key, m.KeyWO)
	if err != nil {
		return nil, err
	}

	key := api.GCSServiceKey{}

	if err := json.Unmarshal([]byte(encodedKey), &key); err != nil {
		return nil, err
	}

	return &api.GCSServiceAccountKeyCredential{Key: key}, nil
}

func (m *GCSServiceAccountKeyCredsModel) isEmpty() bool {
	return m == nil
}

func (m *GCSServiceAccountKeyCredsModel) withWriteOnly(config storageCredential) (storageCredential, error) {
	cfg, err := sameCredentialType[*GCSServiceAccountKeyCredsModel](config)
	if err != nil {
		return nil, err
	}

	merged := *m
	merged.KeyWO = cfg.KeyWO
	return &merged, nil
}

func (m *GCPSystemIdentityCredsModel) toAPI() (api.StorageCredential, error) {
	return &api.GCSSystemIdentityCredential{}, nil
}

func (m *GCPSystemIdentityCredsModel) isEmpty() bool {
	return m == nil
}

func (m *GCPSystemIdentityCredsModel) withWriteOnly(config storageCredential) (storageCredential, error) {
	if _, err := sameCredentialType[*GCPSystemIdentityCredsModel](config); err != nil {
		return nil, err
	}

	return m, nil
}

// sameCredentialType asserts that config has the credential type the plan
// holds.
func sameCredentialType[T storageCredential](config storageCredential) (T, error) {
	cfg, ok := config.(T)
	if !ok {
		var zero T
		return zero, fmt.Errorf("configuration has a different storage credential type than the plan: %T", config)
	}
	return cfg, nil
}

// requiredSecret returns a required credential value from its plain and
// write-only attributes. Exactly one must be known.
func requiredSecret(name string, plain, writeOnly types.String) (string, error) {
	plainSet := !plain.IsNull() && !plain.IsUnknown()
	writeOnlySet := !writeOnly.IsNull() && !writeOnly.IsUnknown()

	switch {
	case plainSet && writeOnlySet:
		return "", fmt.Errorf("only one of %s and %s_wo may be set", name, name)
	case plainSet:
		return plain.ValueString(), nil
	case writeOnlySet:
		return writeOnly.ValueString(), nil
	default:
		return "", fmt.Errorf("%s is required", name)
	}
}

// optionalSecret returns an optional credential value from its plain and
// write-only attributes. Neither set returns nil.
func optionalSecret(name string, plain, writeOnly types.String) (*string, error) {
	plainSet := !plain.IsNull() && !plain.IsUnknown()
	writeOnlySet := !writeOnly.IsNull() && !writeOnly.IsUnknown()

	switch {
	case plainSet && writeOnlySet:
		return nil, fmt.Errorf("only one of %s and %s_wo may be set", name, name)
	case plainSet:
		return new(plain.ValueString()), nil
	case writeOnlySet:
		return new(writeOnly.ValueString()), nil
	default:
		return nil, nil
	}
}

// onlyOneStorageCredential returns the only non-nil argument, or an error if 0 or >1 are non-nil.
func onlyOneStorageCredential(args ...storageCredential) (storageCredential, error) {
	count := 0
	var selected storageCredential

	for _, arg := range args {
		if !arg.isEmpty() {
			count++
			selected = arg
		}
	}

	if count != 1 {
		return nil, fmt.Errorf("you can set one and only one storage credential, got %d", count)
	}

	return selected, nil
}
