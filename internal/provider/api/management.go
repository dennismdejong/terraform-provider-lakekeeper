package api

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode"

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
// Role membership

// RoleMember is a direct member of a role: a user or another role. Type is
// RoleMemberTypeUser or RoleMemberTypeRole. Users may carry Name, Email and
// UserType and never Ident; roles carry Name and Ident and never Email or
// UserType.
type RoleMember struct {
	Type     string
	ID       string
	Name     *string
	Email    *string
	UserType *string
	Ident    *string
}

// RoleMemberRef identifies the member a request adds or removes. Type is
// RoleMemberTypeUser or RoleMemberTypeRole.
type RoleMemberRef struct {
	Type string
	ID   string
}

// RoleMemberListOptions filters and paginates a role member listing. Type is
// an optional member kind filter (RoleMemberTypeUser or RoleMemberTypeRole).
type RoleMemberListOptions struct {
	Type      *string
	PageToken *string
}

// RoleMemberListResult holds one page of a role's members and an optional
// continuation token.
type RoleMemberListResult struct {
	Members       []RoleMember
	NextPageToken *string
}

// RoleMembership is a role summary returned by a role's member-of listing.
type RoleMembership struct {
	ID    string
	Ident string
	Name  string
}

// RoleMembershipListOptions paginates a role member-of listing.
type RoleMembershipListOptions struct {
	PageToken *string
}

// RoleMembershipListResult holds one page of the roles a role is a member of
// and an optional continuation token.
type RoleMembershipListResult struct {
	Roles         []RoleMembership
	NextPageToken *string
}

const roleMemberSubjectMaxBytes = 127

var roleMemberUUID = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// validateRoleMemberInput applies Lakekeeper's member input rules: the type
// must be user or role; a role ID must be a UUID; a user ID must be
// <idp>~<subject>, split at the first '~', with non-empty sides, at most 127
// bytes in the subject and no control characters.
func validateRoleMemberInput(memberType, memberID string) error {
	switch memberType {
	case RoleMemberTypeUser:
		idp, subject, found := strings.Cut(memberID, "~")
		if !found || idp == "" || subject == "" {
			return fmt.Errorf("user member id %q must be in the form <idp>~<subject>", memberID)
		}
		if len(subject) > roleMemberSubjectMaxBytes {
			return fmt.Errorf("user member id %q must have at most %d bytes after '~'", memberID, roleMemberSubjectMaxBytes)
		}
		if strings.ContainsFunc(memberID, unicode.IsControl) {
			return fmt.Errorf("user member id %q must not contain control characters", memberID)
		}
		return nil
	case RoleMemberTypeRole:
		if !roleMemberUUID.MatchString(memberID) {
			return fmt.Errorf("role member id %q must be a UUID", memberID)
		}
		return nil
	default:
		return fmt.Errorf("member type %q must be %q or %q", memberType, RoleMemberTypeUser, RoleMemberTypeRole)
	}
}

// roleMembersFromSDK converts SDK role member unions. A nil input means the
// response had no members list, which is an error: an empty list must not be
// mistaken for "no members". So is a member that is neither user nor role.
func roleMembersFromSDK(members []managementv1.RoleMember) ([]RoleMember, error) {
	if members == nil {
		return nil, &Error{err: fmt.Errorf("role members response has no members list")}
	}
	out := make([]RoleMember, len(members))
	for i, m := range members {
		switch {
		case m.RoleMemberUser != nil && m.RoleMemberRole == nil:
			u := m.RoleMemberUser
			out[i] = RoleMember{
				Type:     RoleMemberTypeUser,
				ID:       u.Id,
				Name:     u.Name.Get(),
				Email:    u.Email.Get(),
				UserType: nullableUserTypeString(u.UserType.Get()),
			}
		case m.RoleMemberRole != nil && m.RoleMemberUser == nil:
			r := m.RoleMemberRole
			out[i] = RoleMember{
				Type:  RoleMemberTypeRole,
				ID:    r.Id,
				Name:  new(r.Name),
				Ident: new(r.Ident),
			}
		default:
			return nil, &Error{err: fmt.Errorf("role members response has a member without exactly one user or role")}
		}
	}
	return out, nil
}

func nullableUserTypeString(t *managementv1.UserType) *string {
	if t == nil {
		return nil
	}
	s := string(*t)
	return &s
}

// roleMembershipsFromSDK converts the role summaries of a member-of response.
// A nil input means the response had no roles list, which is an error: an
// empty list must not be mistaken for "no parent roles".
func roleMembershipsFromSDK(roles []managementv1.RoleMembership) ([]RoleMembership, error) {
	if roles == nil {
		return nil, &Error{err: fmt.Errorf("role member-of response has no roles list")}
	}
	out := make([]RoleMembership, len(roles))
	for i, r := range roles {
		out[i] = RoleMembership{ID: r.Id, Ident: r.Ident, Name: r.Name}
	}
	return out, nil
}

// nonEmptyToken maps an unset or empty next-page token to nil, which ends a
// listing.
func nonEmptyToken(token *string) *string {
	if token == nil || *token == "" {
		return nil
	}
	return new(*token)
}

// ListRoleMembers returns one page of the direct members (users and roles) of
// a role in a project.
func (c *Client) ListRoleMembers(ctx context.Context, projectID, roleID string, opts RoleMemberListOptions) (*RoleMemberListResult, error) {
	if projectID == "" {
		return nil, fmt.Errorf("list role members: project id is empty")
	}
	req := c.sdk.RoleAPI.ListRoleMembers(ctx, roleID).XProjectId(projectID)
	if opts.Type != nil {
		req = req.Type_(managementv1.RoleMemberType(*opts.Type))
	}
	if opts.PageToken != nil && *opts.PageToken != "" {
		req = req.PageToken(*opts.PageToken)
	}
	page, resp, err := req.Execute()
	if err := wrapGenErr("list role members", resp, err); err != nil {
		return nil, err
	}
	members, err := roleMembersFromSDK(page.GetMembers())
	if err != nil {
		return nil, err
	}
	var next *string
	if token, ok := page.GetNextPageTokenOk(); ok {
		next = nonEmptyToken(token)
	}
	return &RoleMemberListResult{Members: members, NextPageToken: next}, nil
}

// ListRoleTransitiveMembers returns one page of the transitive members of a
// role in a project.
func (c *Client) ListRoleTransitiveMembers(ctx context.Context, projectID, roleID string, opts RoleMemberListOptions) (*RoleMemberListResult, error) {
	if projectID == "" {
		return nil, fmt.Errorf("list transitive role members: project id is empty")
	}
	req := c.sdk.RoleAPI.ListRoleTransitiveMembers(ctx, roleID).XProjectId(projectID)
	if opts.Type != nil {
		req = req.Type_(managementv1.RoleMemberType(*opts.Type))
	}
	if opts.PageToken != nil && *opts.PageToken != "" {
		req = req.PageToken(*opts.PageToken)
	}
	page, resp, err := req.Execute()
	if err := wrapGenErr("list transitive role members", resp, err); err != nil {
		return nil, err
	}
	members, err := roleMembersFromSDK(page.GetMembers())
	if err != nil {
		return nil, err
	}
	var next *string
	if token, ok := page.GetNextPageTokenOk(); ok {
		next = nonEmptyToken(token)
	}
	return &RoleMemberListResult{Members: members, NextPageToken: next}, nil
}

// AddRoleMember adds one user or role as a direct member of a role in a
// project.
func (c *Client) AddRoleMember(ctx context.Context, projectID, roleID string, member RoleMemberRef) error {
	if projectID == "" {
		return fmt.Errorf("add role member: project id is empty")
	}
	if err := validateRoleMemberInput(member.Type, member.ID); err != nil {
		return fmt.Errorf("add role member: %w", err)
	}
	var ref managementv1.RoleMemberRef
	switch member.Type {
	case RoleMemberTypeUser:
		ref = managementv1.RoleMemberRefUserAsRoleMemberRef(managementv1.NewRoleMemberRefUser(member.ID, member.Type))
	case RoleMemberTypeRole:
		ref = managementv1.RoleMemberRefRoleAsRoleMemberRef(managementv1.NewRoleMemberRefRole(member.ID, member.Type))
	}
	body := managementv1.AddRoleMembersRequest{Members: []managementv1.RoleMemberRef{ref}}
	_, resp, err := c.sdk.RoleAPI.AddRoleMembers(ctx, roleID).
		XProjectId(projectID).
		AddRoleMembersRequest(body).
		Execute()
	return wrapGenErr("add role member", resp, err)
}

// RemoveRoleMember removes one user or role member from a role in a project.
func (c *Client) RemoveRoleMember(ctx context.Context, projectID, roleID, memberType, memberID string) error {
	if projectID == "" {
		return fmt.Errorf("remove role member: project id is empty")
	}
	if err := validateRoleMemberInput(memberType, memberID); err != nil {
		return fmt.Errorf("remove role member: %w", err)
	}
	resp, err := c.sdk.RoleAPI.RemoveRoleMember(ctx, roleID, managementv1.RoleMemberType(memberType), memberID).
		XProjectId(projectID).
		Execute()
	return wrapGenErr("remove role member", resp, err)
}

// ListRoleMemberOf returns one page of the roles a role is a direct member of
// in a project.
func (c *Client) ListRoleMemberOf(ctx context.Context, projectID, roleID string, opts RoleMembershipListOptions) (*RoleMembershipListResult, error) {
	if projectID == "" {
		return nil, fmt.Errorf("list role member-of: project id is empty")
	}
	req := c.sdk.RoleAPI.ListRoleMemberOf(ctx, roleID).XProjectId(projectID)
	if opts.PageToken != nil && *opts.PageToken != "" {
		req = req.PageToken(*opts.PageToken)
	}
	page, resp, err := req.Execute()
	if err := wrapGenErr("list role member-of", resp, err); err != nil {
		return nil, err
	}
	roles, err := roleMembershipsFromSDK(page.GetRoles())
	if err != nil {
		return nil, err
	}
	var next *string
	if token, ok := page.GetNextPageTokenOk(); ok {
		next = nonEmptyToken(token)
	}
	return &RoleMembershipListResult{Roles: roles, NextPageToken: next}, nil
}

// ListRoleTransitiveMemberOf returns one page of the roles a role is
// transitively a member of in a project.
func (c *Client) ListRoleTransitiveMemberOf(ctx context.Context, projectID, roleID string, opts RoleMembershipListOptions) (*RoleMembershipListResult, error) {
	if projectID == "" {
		return nil, fmt.Errorf("list transitive role member-of: project id is empty")
	}
	req := c.sdk.RoleAPI.ListRoleTransitiveMemberOf(ctx, roleID).XProjectId(projectID)
	if opts.PageToken != nil && *opts.PageToken != "" {
		req = req.PageToken(*opts.PageToken)
	}
	page, resp, err := req.Execute()
	if err := wrapGenErr("list transitive role member-of", resp, err); err != nil {
		return nil, err
	}
	roles, err := roleMembershipsFromSDK(page.GetRoles())
	if err != nil {
		return nil, err
	}
	var next *string
	if token, ok := page.GetNextPageTokenOk(); ok {
		next = nonEmptyToken(token)
	}
	return &RoleMembershipListResult{Roles: roles, NextPageToken: next}, nil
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
