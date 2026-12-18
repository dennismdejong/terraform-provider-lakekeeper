package api

import (
	"context"
	"fmt"

	managementv1 "github.com/lakekeeper/go-lakekeeper/pkg/apis/management/v1"
	lakekeeper "github.com/lakekeeper/go-lakekeeper/pkg/client"
)

// Warehouse is a Lakekeeper warehouse.
type Warehouse struct {
	ID                    string
	ProjectID             string
	Name                  string
	Protected             bool
	Status                string // WarehouseStatus* constant
	AllowedFormatVersions []int32
	// DefaultFormatVersion is nil if the server returned no default.
	DefaultFormatVersion *int32
	ManagedBy            string // WarehouseManagedBy* constant
	// StorageProfile is nil if the server returned no storage profile.
	StorageProfile StorageProfile
	// DeleteProfile is nil if the server returned no delete profile.
	DeleteProfile *DeleteProfile
}

// IsActive reports whether the warehouse is active.
func (w *Warehouse) IsActive() bool { return w.Status == WarehouseStatusActive }

// CreateWarehouseRequest describes a warehouse to create.
type CreateWarehouseRequest struct {
	Name                  string
	StorageProfile        StorageProfile
	StorageCredential     StorageCredential
	DeleteProfile         *DeleteProfile // nil lets the server decide
	AllowedFormatVersions []int32
	DefaultFormatVersion  *int32
	ManagedBy             string // WarehouseManagedBy* constant; empty lets the server decide
}

// CreateWarehouse creates a warehouse in a project and returns its ID.
func (c *Client) CreateWarehouse(ctx context.Context, projectID string, req CreateWarehouseRequest) (string, error) {
	sp, err := storageProfileToSDK(req.StorageProfile)
	if err != nil {
		return "", err
	}
	sc, err := storageCredentialToSDK(req.StorageCredential)
	if err != nil {
		return "", err
	}
	body := managementv1.NewCreateWarehouseRequest(sp, req.Name)
	body.SetStorageCredential(sc)
	if req.DeleteProfile != nil {
		dp, err := deleteProfileToSDK(*req.DeleteProfile)
		if err != nil {
			return "", err
		}
		body.SetDeleteProfile(dp)
	}
	if len(req.AllowedFormatVersions) > 0 {
		body.SetAllowedFormatVersions(req.AllowedFormatVersions)
	}
	if req.DefaultFormatVersion != nil {
		body.SetDefaultFormatVersion(*req.DefaultFormatVersion)
	}
	if req.ManagedBy != "" {
		body.SetManagedBy(managementv1.ManagedBy(req.ManagedBy))
	}
	w, err := c.sdk.Warehouses.Create(ctx, body, lakekeeper.WithProject(projectID))
	if err != nil {
		return "", wrapErr(err)
	}
	return w.Id, nil
}

// GetWarehouse returns a warehouse. The warehouse ID is unique across
// projects, so no project ID is needed.
func (c *Client) GetWarehouse(ctx context.Context, warehouseID string) (*Warehouse, error) {
	w, err := c.sdk.Warehouses.Get(ctx, warehouseID)
	if err != nil {
		return nil, wrapErr(err)
	}
	sp, err := storageProfileFromSDK(w.StorageProfile)
	if err != nil {
		return nil, &Error{err: err}
	}
	dp, err := deleteProfileFromSDK(w.DeleteProfile)
	if err != nil {
		return nil, &Error{err: err}
	}
	managedBy, err := managedByFromSDK(w.ManagedBy)
	if err != nil {
		return nil, &Error{err: err}
	}
	var defaultFormatVersion *int32
	if v := w.DefaultFormatVersion.Get(); v != nil {
		defaultFormatVersion = new(*v)
	}
	return &Warehouse{
		ID:                    w.Id,
		ProjectID:             w.ProjectId,
		Name:                  w.Name,
		Protected:             w.Protected,
		Status:                string(w.Status),
		AllowedFormatVersions: w.AllowedFormatVersions,
		DefaultFormatVersion:  defaultFormatVersion,
		ManagedBy:             managedBy,
		StorageProfile:        sp,
		DeleteProfile:         dp,
	}, nil
}

// managedByFromSDK converts a warehouse's managed-by marker. An absent marker
// means the server manages the warehouse itself.
func managedByFromSDK(m *managementv1.ManagedBy) (string, error) {
	if m == nil {
		return WarehouseManagedBySelfManaged, nil
	}
	v := string(*m)
	switch v {
	case WarehouseManagedBySelfManaged, WarehouseManagedByInstanceAdmin:
		return v, nil
	default:
		return "", fmt.Errorf("incorrect managed_by: %s, valid: [%s,%s]", v, WarehouseManagedBySelfManaged, WarehouseManagedByInstanceAdmin)
	}
}

// LookupWarehouseID returns the ID of the active warehouse named name in
// projectID. The generic table data API addresses warehouses by UUID, while
// the Terraform resource names them.
func (c *Client) LookupWarehouseID(ctx context.Context, projectID, name string) (string, error) {
	r, err := c.sdk.Warehouses.List(ctx, nil, lakekeeper.WithProject(projectID))
	if err != nil {
		return "", wrapErr(err)
	}
	for _, w := range r.Warehouses {
		if w.Name == name && w.Status == managementv1.WAREHOUSESTATUS_ACTIVE {
			return w.Id, nil
		}
	}
	return "", fmt.Errorf("active warehouse %q not found in project %s", name, projectID)
}

// DeleteWarehouse deletes a warehouse. With force, the warehouse is deleted
// even if it is protected or not empty.
func (c *Client) DeleteWarehouse(ctx context.Context, warehouseID string, force bool) error {
	// The Warehouses façade has no force flag.
	resp, err := c.sdk.WarehouseAPI.DeleteWarehouse(ctx, warehouseID).Force(force).Execute()
	return wrapGenErr("delete warehouse", resp, err)
}

// ActivateWarehouse activates a warehouse.
func (c *Client) ActivateWarehouse(ctx context.Context, warehouseID string) error {
	return wrapErr(c.sdk.Warehouses.Activate(ctx, warehouseID))
}

// DeactivateWarehouse deactivates a warehouse.
func (c *Client) DeactivateWarehouse(ctx context.Context, warehouseID string) error {
	return wrapErr(c.sdk.Warehouses.Deactivate(ctx, warehouseID))
}

// RenameWarehouse renames a warehouse.
func (c *Client) RenameWarehouse(ctx context.Context, warehouseID, newName string) error {
	_, err := c.sdk.Warehouses.Rename(ctx, warehouseID, managementv1.NewRenameWarehouseRequest(newName))
	return wrapErr(err)
}

// SetWarehouseProtection sets the protection flag of a warehouse.
func (c *Client) SetWarehouseProtection(ctx context.Context, warehouseID string, protected bool) error {
	_, err := c.sdk.Warehouses.SetProtection(ctx, warehouseID, managementv1.NewSetProtectionRequest(protected))
	return wrapErr(err)
}

// UpdateWarehouseDeleteProfile replaces the delete profile of a warehouse.
func (c *Client) UpdateWarehouseDeleteProfile(ctx context.Context, warehouseID string, dp DeleteProfile) error {
	p, err := deleteProfileToSDK(dp)
	if err != nil {
		return err
	}
	_, resp, err := c.sdk.WarehouseAPI.UpdateWarehouseDeleteProfile(ctx, warehouseID).
		UpdateWarehouseDeleteProfileRequest(*managementv1.NewUpdateWarehouseDeleteProfileRequest(p)).Execute()
	return wrapGenErr("update warehouse delete profile", resp, err)
}

// UpdateWarehouseFormatVersionPolicy replaces the format-version policy of a warehouse.
func (c *Client) UpdateWarehouseFormatVersionPolicy(ctx context.Context, warehouseID string, allowedFormatVersions []int32, defaultFormatVersion *int32) error {
	body := managementv1.NewUpdateWarehouseFormatVersionPolicyRequest(allowedFormatVersions)
	if defaultFormatVersion != nil {
		body.SetDefaultFormatVersion(*defaultFormatVersion)
	}
	_, resp, err := c.sdk.WarehouseAPI.UpdateWarehouseFormatVersionPolicy(ctx, warehouseID).
		UpdateWarehouseFormatVersionPolicyRequest(*body).Execute()
	return wrapGenErr("update warehouse format version policy", resp, err)
}

// SetWarehouseManagedBy sets or clears the managed-by marker of a warehouse.
func (c *Client) SetWarehouseManagedBy(ctx context.Context, warehouseID string, managedBy string) error {
	body := managementv1.NewSetWarehouseManagedByRequest(managementv1.ManagedBy(managedBy))
	_, resp, err := c.sdk.WarehouseAPI.SetWarehouseManagedBy(ctx, warehouseID).
		SetWarehouseManagedByRequest(*body).Execute()
	return wrapGenErr("set warehouse managed by", resp, err)
}

// UpdateWarehouseStorage replaces the storage profile and storage credential
// of a warehouse.
func (c *Client) UpdateWarehouseStorage(ctx context.Context, warehouseID string, sp StorageProfile, sc StorageCredential) error {
	p, err := storageProfileToSDK(sp)
	if err != nil {
		return err
	}
	cred, err := storageCredentialToSDK(sc)
	if err != nil {
		return err
	}
	body := managementv1.NewUpdateWarehouseStorageRequest(p)
	body.SetStorageCredential(cred)
	_, resp, err := c.sdk.WarehouseAPI.UpdateStorageProfile(ctx, warehouseID).UpdateWarehouseStorageRequest(*body).Execute()
	return wrapGenErr("update warehouse storage", resp, err)
}

// WarehouseListItem is a warehouse as returned by the list endpoint.
type WarehouseListItem struct {
	ID        string
	ProjectID string
	Name      string
	Protected bool
}

// ListWarehouses lists warehouses in a project that the caller can see.
// Lakekeeper lists only active warehouses when no status filter is sent.
func (c *Client) ListWarehouses(ctx context.Context, projectID string) ([]WarehouseListItem, error) {
	list, err := c.sdk.Warehouses.List(ctx, nil, lakekeeper.WithProject(projectID))
	if err != nil {
		return nil, wrapErr(err)
	}
	warehouses := make([]WarehouseListItem, 0, len(list.Warehouses))
	for _, w := range list.Warehouses {
		warehouses = append(warehouses, WarehouseListItem{
			ID:        w.Id,
			ProjectID: w.ProjectId,
			Name:      w.Name,
			Protected: w.Protected,
		})
	}
	return warehouses, nil
}
