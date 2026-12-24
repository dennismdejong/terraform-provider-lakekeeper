package provider

import (
	"context"
	"fmt"
	"net/http"
	"regexp"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/lakekeeper/terraform-provider-lakekeeper/internal/provider/api"
)

// Shared helper functions for role membership resources and data sources.

// uuidShape matches the hyphenated UUID shape accepted by uuidValidator.
var uuidShape = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// isUUID reports whether value has the hyphenated UUID shape.
func isUUID(value string) bool {
	return uuidShape.MatchString(value)
}

// validateRoleMemberID applies Lakekeeper's role member ID rules, mirroring
// the API client layer's request-side validation: a user ID is <idp>~<subject>
// (as userIDValidator checks); a role member ID is a UUID. The member type must
// be user or role.
func validateRoleMemberID(memberType, memberID string) error {
	switch memberType {
	case api.RoleMemberTypeUser:
		if !userIDValidator.valid(memberID) {
			return fmt.Errorf("user member id %q %s", memberID, userIDValidator.description)
		}
		return nil
	case api.RoleMemberTypeRole:
		if !isUUID(memberID) {
			return fmt.Errorf("role member id %q must be a UUID", memberID)
		}
		return nil
	default:
		return fmt.Errorf("member type %q must be %q or %q", memberType, api.RoleMemberTypeUser, api.RoleMemberTypeRole)
	}
}

// buildRoleMemberID builds a role member's internal and import ID:
// {{project_id}}/{{role_id}}/{{member_type}}/{{member_id}}. User member IDs
// may contain "/".
func buildRoleMemberID(projectID, roleID, memberType, memberID string) string {
	return strings.Join([]string{projectID, roleID, memberType, memberID}, "/")
}

// roleMemberIDForm is the parseRoleMemberID error message.
const roleMemberIDForm = "expected an ID in the form {{project_id}}/{{role_id}}/{{member_type}}/{{member_id}}, got %q"

// parseRoleMemberID parses a role member internal/import ID. It splits at most
// four parts so a "/" in a user member ID stays part of the member ID. Both
// project_id and role_id must be UUIDs, the member type must be user or role,
// and member_id must be valid for its type.
func parseRoleMemberID(raw string) (projectID, roleID, memberType, memberID string, err error) {
	parts := strings.SplitN(raw, "/", 4)
	if len(parts) != 4 || parts[0] == "" || parts[1] == "" || parts[2] == "" || parts[3] == "" {
		return "", "", "", "", fmt.Errorf(roleMemberIDForm, raw)
	}
	base := fmt.Sprintf(roleMemberIDForm, raw)
	if !isUUID(parts[0]) {
		return "", "", "", "", fmt.Errorf("%s: project_id %q must be a UUID", base, parts[0])
	}
	if !isUUID(parts[1]) {
		return "", "", "", "", fmt.Errorf("%s: role_id %q must be a UUID", base, parts[1])
	}
	if err := validateRoleMemberID(parts[2], parts[3]); err != nil {
		return "", "", "", "", fmt.Errorf("%s: %w", base, err)
	}
	return parts[0], parts[1], parts[2], parts[3], nil
}

// collectPages calls fetch for every page of a paginated listing and returns
// all items. The first call receives a nil page token; later calls receive the
// previous page's non-empty next token. A nil or empty next token ends the
// listing. A repeated non-empty token is an error naming op, so a server that
// loops can never hang the provider. Fetch errors already prefixed with op are
// returned unchanged so the operation is not repeated; other fetch errors are
// wrapped with op context.
func collectPages[T any](op string, fetch func(pageToken *string) (items []T, nextPageToken *string, err error)) ([]T, error) {
	var all []T
	var token string
	seen := map[string]bool{}
	for {
		var pageToken *string
		if token != "" {
			pageToken = &token
		}
		items, next, err := fetch(pageToken)
		if err != nil {
			if strings.HasPrefix(err.Error(), op+": ") {
				return nil, err
			}
			return nil, fmt.Errorf("%s: %w", op, err)
		}
		all = append(all, items...)
		if next == nil || *next == "" {
			return all, nil
		}
		token = *next
		if seen[token] {
			return nil, fmt.Errorf("%s: repeated page token %q", op, token)
		}
		seen[token] = true
	}
}

// roleGone classifies an error from a project-scoped role membership or
// member-of call as "the role is gone" (404), or as a 403 that is confirmed
// gone when RoleExists reports the role absent. A 403 with the role still
// present is a permission error, not a deleted role, and a failed existence
// check is returned as checkErr so the caller keeps state and reports it.
// Other errors (including nil) are not role-gone.
func roleGone(ctx context.Context, client *api.Client, roleID string, err error) (gone bool, checkErr error) {
	switch api.StatusCode(err) {
	case http.StatusNotFound:
		return true, nil
	case http.StatusForbidden:
		exists, err := client.RoleExists(ctx, roleID)
		if err != nil {
			return false, err
		}
		return !exists, nil
	default:
		return false, nil
	}
}

// addTransitiveUnsupportedError appends a diagnostic when a transitive
// membership query failed with HTTP 501, explaining that transitive
// membership needs catalog-managed role assignments (which OpenFGA lacks) and
// that the caller can retry with transitive = false. It reports whether it
// appended a diagnostic. Non-transitive and non-501 errors are left alone.
func addTransitiveUnsupportedError(diags *diag.Diagnostics, err error, transitive bool) bool {
	if !transitive || api.StatusCode(err) != http.StatusNotImplemented {
		return false
	}
	diags.AddError(
		fmt.Sprintf("Transitive role membership is not supported (HTTP %d)", http.StatusNotImplemented),
		fmt.Sprintf("Transitive role membership requires catalog-managed role assignments; OpenFGA does not support it (HTTP %d). Retry with transitive = false. Server error: %v", http.StatusNotImplemented, err),
	)
	return true
}
