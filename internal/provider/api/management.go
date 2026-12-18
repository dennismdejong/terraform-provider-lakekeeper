package api

import (
	"context"
	"fmt"
	"time"

	managementv1 "github.com/lakekeeper/go-lakekeeper/pkg/apis/management/v1"
	lakekeeper "github.com/lakekeeper/go-lakekeeper/pkg/client"
)

// formatTime renders a server timestamp as RFC 3339, the format Lakekeeper
// sends.
func formatTime(t time.Time) string { return t.Format(time.RFC3339Nano) }

func formatNullableTime(t managementv1.NullableTime) *string {
	if v := t.Get(); v != nil {
		return new(formatTime(*v))
	}
	return nil
}

// ---------------------------------------------------------------------------
// Server

// ServerInfo describes the Lakekeeper server.
type ServerInfo struct {
	AuthzBackend                 string
	Bootstrapped                 bool
	DefaultProjectID             string
	AWSSystemIdentitiesEnabled   bool
	AzureSystemIdentitiesEnabled bool
	GCPSystemIdentitiesEnabled   bool
	ServerID                     string
	Version                      string
	Queues                       []string
}

// GetServerInfo returns information about the server.
func (c *Client) GetServerInfo(ctx context.Context) (*ServerInfo, error) {
	info, err := c.sdk.Server.Info(ctx)
	if err != nil {
		return nil, wrapErr(err)
	}
	return &ServerInfo{
		AuthzBackend:                 info.AuthzBackend,
		Bootstrapped:                 info.Bootstrapped,
		DefaultProjectID:             info.GetDefaultProjectId(),
		AWSSystemIdentitiesEnabled:   info.AwsSystemIdentitiesEnabled,
		AzureSystemIdentitiesEnabled: info.AzureSystemIdentitiesEnabled,
		GCPSystemIdentitiesEnabled:   info.GcpSystemIdentitiesEnabled,
		ServerID:                     info.ServerId,
		Version:                      info.Version,
		Queues:                       info.Queues,
	}, nil
}

// ---------------------------------------------------------------------------
// Projects

// Project is a Lakekeeper project.
type Project struct {
	ID   string
	Name string
}

// CreateProject creates a project and returns its ID.
func (c *Client) CreateProject(ctx context.Context, name string) (string, error) {
	p, err := c.sdk.Projects.Create(ctx, managementv1.NewCreateProjectRequest(name))
	if err != nil {
		return "", wrapErr(err)
	}
	return p.ProjectId, nil
}

// GetProject returns a project. The nil UUID selects the default project.
func (c *Client) GetProject(ctx context.Context, id string) (*Project, error) {
	p, err := c.sdk.Projects.Get(ctx, lakekeeper.WithProject(id))
	if err != nil {
		return nil, wrapErr(err)
	}
	return &Project{ID: p.ProjectId, Name: p.ProjectName}, nil
}

// RenameProject renames a project.
func (c *Client) RenameProject(ctx context.Context, id, newName string) error {
	return wrapErr(c.sdk.Projects.Rename(ctx, managementv1.NewRenameProjectRequest(newName), lakekeeper.WithProject(id)))
}

// DeleteProject deletes a project.
func (c *Client) DeleteProject(ctx context.Context, id string) error {
	return wrapErr(c.sdk.Projects.Delete(ctx, lakekeeper.WithProject(id)))
}

// ListProjects lists all projects the caller can see.
func (c *Client) ListProjects(ctx context.Context) ([]Project, error) {
	list, err := c.sdk.Projects.List(ctx)
	if err != nil {
		return nil, wrapErr(err)
	}
	projects := make([]Project, len(list.Projects))
	for i, p := range list.Projects {
		projects[i] = Project{ID: p.ProjectId, Name: p.ProjectName}
	}
	return projects, nil
}

// ---------------------------------------------------------------------------
// Roles

// Role is a Lakekeeper role. Roles belong to a project.
type Role struct {
	ID          string
	ProjectID   string
	Name        string
	Description *string
	CreatedAt   string
	UpdatedAt   *string
	Ident       string
	ProviderID  string
	SourceID    string
}

// RoleRequest holds the writable fields of a role. ProviderID and SourceID
// must be set together; nil leaves the role in the server's default source
// system.
type RoleRequest struct {
	Name        string
	Description *string
	ProviderID  *string
	SourceID    *string
}

func roleFromSDK(r *managementv1.Role) *Role {
	return &Role{
		ID:          r.Id,
		ProjectID:   r.ProjectId,
		Name:        r.Name,
		Description: r.Description.Get(),
		CreatedAt:   formatTime(r.CreatedAt),
		UpdatedAt:   formatNullableTime(r.UpdatedAt),
		Ident:       r.Ident,
		ProviderID:  r.ProviderId,
		SourceID:    r.SourceId,
	}
}

// CreateRole creates a role in a project.
func (c *Client) CreateRole(ctx context.Context, projectID string, req RoleRequest) (*Role, error) {
	if (req.ProviderID == nil) != (req.SourceID == nil) {
		return nil, fmt.Errorf("create role: provider id and source id must be set together")
	}
	body := managementv1.NewCreateRoleRequest(req.Name)
	// An unset description is sent as null, as before.
	body.Description = *managementv1.NewNullableString(req.Description)
	if req.ProviderID != nil {
		body.SetProviderId(*req.ProviderID)
		body.SetSourceId(*req.SourceID)
	}
	r, err := c.sdk.Roles.Create(ctx, body, lakekeeper.WithProject(projectID))
	if err != nil {
		return nil, wrapErr(err)
	}
	return roleFromSDK(r), nil
}

// GetRole returns a role.
func (c *Client) GetRole(ctx context.Context, projectID, roleID string) (*Role, error) {
	r, err := c.sdk.Roles.Get(ctx, roleID, lakekeeper.WithProject(projectID))
	if err != nil {
		return nil, wrapErr(err)
	}
	return roleFromSDK(r), nil
}

// RoleMetadata is a role's cross-project metadata.
type RoleMetadata struct {
	ID         string
	Ident      string
	Name       string
	ProjectID  string
	ProviderID string
	SourceID   string
}

// RoleSourceSystemRequest is the provider and source ID a role should have.
type RoleSourceSystemRequest struct {
	ProviderID string
	SourceID   string
}

// GetRoleMetadata returns a role's metadata, in any project. The metadata
// endpoint is addressed by role ID alone and takes no project header.
func (c *Client) GetRoleMetadata(ctx context.Context, roleID string) (*RoleMetadata, error) {
	r, resp, err := c.sdk.RoleAPI.GetRoleMetadata(ctx, roleID).Execute()
	if err := wrapGenErr("get role metadata", resp, err); err != nil {
		return nil, err
	}
	return &RoleMetadata{
		ID:         r.Id,
		Ident:      r.Ident,
		Name:       r.Name,
		ProjectID:  r.ProjectId,
		ProviderID: r.ProviderId,
		SourceID:   r.SourceId,
	}, nil
}

// RoleExists reports whether a role exists, in any project. It reads the
// role's metadata, which is addressed by role ID alone and answers a missing
// role with 404 under every authorization backend. GetRole cannot answer this
// without the role's project: without one it looks in the default project.
func (c *Client) RoleExists(ctx context.Context, roleID string) (bool, error) {
	if _, err := c.GetRoleMetadata(ctx, roleID); err != nil {
		if IsNotFound(err) {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

// UpdateRole replaces the writable fields of a role.
func (c *Client) UpdateRole(ctx context.Context, projectID, roleID string, req RoleRequest) (*Role, error) {
	body := managementv1.NewUpdateRoleRequest(req.Name)
	body.Description = *managementv1.NewNullableString(req.Description)
	r, err := c.sdk.Roles.Update(ctx, roleID, body, lakekeeper.WithProject(projectID))
	if err != nil {
		return nil, wrapErr(err)
	}
	return roleFromSDK(r), nil
}

// UpdateRoleSourceSystem changes the provider and source ID of a role in a
// project.
func (c *Client) UpdateRoleSourceSystem(ctx context.Context, projectID, roleID string, req RoleSourceSystemRequest) (*Role, error) {
	if projectID == "" {
		return nil, fmt.Errorf("update role source system: project id is empty")
	}
	if req.ProviderID == "" {
		return nil, fmt.Errorf("update role source system: provider id is empty")
	}
	if req.SourceID == "" {
		return nil, fmt.Errorf("update role source system: source id is empty")
	}
	r, resp, err := c.sdk.RoleAPI.UpdateRoleSourceSystem(ctx, roleID).
		XProjectId(projectID).
		UpdateRoleSourceSystemRequest(*managementv1.NewUpdateRoleSourceSystemRequest(req.ProviderID, req.SourceID)).
		Execute()
	if err := wrapGenErr("update role source system", resp, err); err != nil {
		return nil, err
	}
	return roleFromSDK(r), nil
}

// DeleteRole deletes a role.
func (c *Client) DeleteRole(ctx context.Context, projectID, roleID string) error {
	return wrapErr(c.sdk.Roles.Delete(ctx, roleID, lakekeeper.WithProject(projectID)))
}

// SearchRoles runs Lakekeeper's fuzzy role search in a project. It returns only
// the best matches (currently 10), so a role missing from them may still exist:
// page through ListRoles to prove that a name is absent.
func (c *Client) SearchRoles(ctx context.Context, projectID, search string) ([]*Role, error) {
	page, err := c.sdk.Roles.Search(ctx, managementv1.NewSearchRoleRequest(search), lakekeeper.WithProject(projectID))
	if err != nil {
		return nil, wrapErr(err)
	}
	roles := make([]*Role, len(page.GetRoles()))
	for i := range page.GetRoles() {
		r := page.GetRoles()[i]
		roles[i] = roleFromSDK(&r)
	}
	return roles, nil
}

// RoleListResult holds one page of roles and an optional continuation token.
type RoleListResult struct {
	Roles         []*Role
	NextPageToken *string
}

// ListRoles returns one page of roles in a project.
// Pass nextPageToken to fetch the next page.
func (c *Client) ListRoles(ctx context.Context, projectID string, nextPageToken *string) (*RoleListResult, error) {
	var opts *lakekeeper.ListRolesOptions
	if nextPageToken != nil {
		opts = &lakekeeper.ListRolesOptions{PageToken: *nextPageToken}
	}
	page, err := c.sdk.Roles.List(ctx, opts, lakekeeper.WithProject(projectID))
	if err != nil {
		return nil, wrapErr(err)
	}
	roles := make([]*Role, len(page.GetRoles()))
	for i := range page.GetRoles() {
		r := page.GetRoles()[i]
		roles[i] = roleFromSDK(&r)
	}
	var token *string
	if page.HasNextPageToken() && page.GetNextPageToken() != "" {
		t := page.GetNextPageToken()
		token = &t
	}
	return &RoleListResult{Roles: roles, NextPageToken: token}, nil
}

// ---------------------------------------------------------------------------
// Users

// User is a Lakekeeper user.
type User struct {
	ID              string
	Name            string
	Email           *string
	UserType        string
	CreatedAt       string
	UpdatedAt       *string
	LastUpdatedWith string
}

// UserRequest holds the writable fields of a user.
type UserRequest struct {
	Name     string
	Email    *string // nil clears the email.
	UserType string  // UserType* constant.
}

// UserRole is a role a user holds. Ident is the role's stable external handle,
// in the form "{provider}/{source-id}".
type UserRole struct {
	ID    string
	Ident string
	Name  string
}

// ProvisionUserRequest describes a user to create or update.
type ProvisionUserRequest struct {
	ID       *string
	Name     *string
	Email    *string
	UserType *string // UserType* constant; nil lets the server decide.
	// UpdateIfExists updates an existing user instead of failing.
	UpdateIfExists bool
}

func userFromSDK(u *managementv1.User) *User {
	return &User{
		ID:              u.Id,
		Name:            u.Name,
		Email:           u.Email.Get(),
		UserType:        string(u.UserType),
		CreatedAt:       formatTime(u.CreatedAt),
		UpdatedAt:       formatNullableTime(u.UpdatedAt),
		LastUpdatedWith: string(u.LastUpdatedWith),
	}
}

// ProvisionUser creates a user, or updates it if req.UpdateIfExists is set.
func (c *Client) ProvisionUser(ctx context.Context, req ProvisionUserRequest) (*User, error) {
	body := managementv1.NewCreateUserRequest()
	if req.ID != nil {
		body.SetId(*req.ID)
	}
	if req.Name != nil {
		body.SetName(*req.Name)
	}
	if req.Email != nil {
		body.SetEmail(*req.Email)
	}
	if req.UserType != nil {
		body.SetUserType(managementv1.UserType(*req.UserType))
	}
	body.SetUpdateIfExists(req.UpdateIfExists)
	u, err := c.sdk.Users.Create(ctx, body)
	if err != nil {
		return nil, wrapErr(err)
	}
	return userFromSDK(u), nil
}

// GetUser returns a user. The ID may contain "/".
func (c *Client) GetUser(ctx context.Context, id string) (*User, error) {
	u, err := c.sdk.Users.Get(ctx, id) // the SDK path-escapes the ID
	if err != nil {
		return nil, wrapErr(err)
	}
	return userFromSDK(u), nil
}

// UpdateUser replaces the writable fields of a user. The ID may contain "/".
// Updating a user deleted outside Terraform answers 404: Lakekeeper hides the
// tombstone it keeps, so only Create can bring the user back.
func (c *Client) UpdateUser(ctx context.Context, id string, req UserRequest) error {
	body := managementv1.NewUpdateUserRequest(req.Name, managementv1.UserType(req.UserType))
	body.Email = *managementv1.NewNullableString(req.Email)
	return wrapErr(c.sdk.Users.Update(ctx, id, body))
}

// ListUsers returns every user, following next-page-token to the end. An empty
// name lists all users; otherwise the server keeps the users whose name
// contains it, ignoring case, across all pages.
func (c *Client) ListUsers(ctx context.Context, name string) ([]User, error) {
	return followPages("list users", func(token string) ([]User, string, error) {
		page, err := c.sdk.Users.List(ctx, &lakekeeper.ListUserOptions{Name: name, PageToken: token})
		if err != nil {
			return nil, "", wrapErr(err)
		}
		users := make([]User, 0, len(page.Users))
		for i := range page.Users {
			users = append(users, *userFromSDK(&page.Users[i]))
		}
		return users, page.GetNextPageToken(), nil
	})
}

// GetUserRoles returns every role the user holds in a project, following
// next-page-token to the end. With transitive set it also returns the roles the
// user holds through role membership; servers that manage assignments with an
// authorizer such as OpenFGA answer 501 for that. The user ID may contain "/".
func (c *Client) GetUserRoles(ctx context.Context, projectID, userID string, transitive bool) ([]UserRole, error) {
	return followPages("list user roles", func(token string) ([]UserRole, string, error) {
		list := c.sdk.Users.Roles
		if transitive {
			list = c.sdk.Users.TransitiveRoles
		}
		page, err := list(ctx, userID, &lakekeeper.ListUserRolesOptions{PageToken: token}, lakekeeper.WithProject(projectID))
		if err != nil {
			return nil, "", wrapErr(err)
		}
		roles := make([]UserRole, 0, len(page.Roles))
		for _, r := range page.Roles {
			roles = append(roles, UserRole{ID: r.Id, Ident: r.Ident, Name: r.Name})
		}
		return roles, page.GetNextPageToken(), nil
	})
}

// Whoami returns the user the client is authenticated as. It maps its own
// fields: the SDK returns a WhoamiResponse, which has one more field than
// managementv1.User, so userFromSDK cannot take it.
func (c *Client) Whoami(ctx context.Context) (*User, error) {
	u, err := c.sdk.Users.Whoami(ctx)
	if err != nil {
		return nil, wrapErr(err)
	}
	return &User{
		ID:              u.Id,
		Name:            u.Name,
		Email:           u.Email.Get(),
		UserType:        string(u.UserType),
		CreatedAt:       formatTime(u.CreatedAt),
		UpdatedAt:       formatNullableTime(u.UpdatedAt),
		LastUpdatedWith: string(u.LastUpdatedWith),
	}, nil
}

// DeleteUser deletes a user. The ID may contain "/".
func (c *Client) DeleteUser(ctx context.Context, id string) error {
	return wrapErr(c.sdk.Users.Delete(ctx, id))
}
