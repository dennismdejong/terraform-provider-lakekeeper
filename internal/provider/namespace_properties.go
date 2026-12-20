package provider

import (
	"context"
	"fmt"
	"slices"

	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const (
	namespacePropertyNamespaceID = "namespace_id"
	namespacePropertyComment     = "comment"
	namespacePropertyLocation    = "location"
)

// userNamespaceProperties extracts user-managed properties from the Terraform
// map, treating null and unknown maps as empty and rejecting reserved keys.
func userNamespaceProperties(ctx context.Context, props types.Map) (map[string]string, error) {
	if props.IsNull() || props.IsUnknown() {
		return map[string]string{}, nil
	}
	var raw map[string]string
	if diags := props.ElementsAs(ctx, &raw, false); diags.HasError() {
		return nil, fmt.Errorf("could not read namespace properties: %s", diags.Errors()[0].Detail())
	}
	if _, ok := raw[namespacePropertyNamespaceID]; ok {
		return nil, fmt.Errorf(`property %q is reserved for Lakekeeper; remove it from properties`, namespacePropertyNamespaceID)
	}
	if _, ok := raw[namespacePropertyComment]; ok {
		return nil, fmt.Errorf(`property %q is reserved; set the comment attribute instead`, namespacePropertyComment)
	}
	if _, ok := raw[namespacePropertyLocation]; ok {
		return nil, fmt.Errorf(`property %q is reserved for Lakekeeper; remove it from properties`, namespacePropertyLocation)
	}
	if raw == nil {
		raw = map[string]string{}
	}
	return raw, nil
}

// namespaceCommentFromModel returns the comment value, treating null and
// unknown as an empty string.
func namespaceCommentFromModel(comment types.String) string {
	if comment.IsNull() || comment.IsUnknown() {
		return ""
	}
	return comment.ValueString()
}

// namespaceMetadataFromProperties splits the catalog properties into the
// namespace UUID, user-managed properties and comment. Lakekeeper manages the
// namespace_id and location properties itself: it derives location from the
// warehouse storage on create and refuses to update or remove it, so neither
// belongs in user properties.
func namespaceMetadataFromProperties(props map[string]string) (namespaceID string, userProperties map[string]string, comment string, err error) {
	namespaceID = props[namespacePropertyNamespaceID]
	if _, parseErr := uuid.Parse(namespaceID); parseErr != nil {
		return "", nil, "", fmt.Errorf("catalog returned an invalid namespace_id")
	}
	userProperties = make(map[string]string, len(props))
	for key, value := range props {
		if key == namespacePropertyNamespaceID || key == namespacePropertyComment || key == namespacePropertyLocation {
			continue
		}
		userProperties[key] = value
	}
	return namespaceID, userProperties, props[namespacePropertyComment], nil
}

// namespacePropertiesValue converts user properties to a Terraform map,
// returning an empty non-null map for an empty input.
func namespacePropertiesValue(ctx context.Context, props map[string]string) (types.Map, error) {
	if len(props) == 0 {
		return types.MapValueMust(types.StringType, map[string]attr.Value{}), nil
	}
	value, diags := types.MapValueFrom(ctx, types.StringType, props)
	if diags.HasError() {
		return types.MapNull(types.StringType), fmt.Errorf("could not convert namespace properties: %s", diags.Errors()[0].Detail())
	}
	return value, nil
}

// namespacePropertyChanges diffs the current and planned user properties and
// comment, returning only changed or added values and the keys to remove.
func namespacePropertyChanges(current, planned map[string]string, currentComment, plannedComment string) (updates map[string]string, removals []string) {
	updates = map[string]string{}
	for key, value := range planned {
		if currentValue, ok := current[key]; !ok || currentValue != value {
			updates[key] = value
		}
	}
	for key := range current {
		if _, ok := planned[key]; !ok {
			removals = append(removals, key)
		}
	}
	if plannedComment != currentComment {
		if plannedComment != "" {
			updates[namespacePropertyComment] = plannedComment
		} else {
			removals = append(removals, namespacePropertyComment)
		}
	}
	slices.Sort(removals)
	return updates, removals
}
