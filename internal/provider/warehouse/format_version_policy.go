package warehouse

import (
	"fmt"
	"slices"
	"sort"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const (
	minFormatVersion = 1
	maxFormatVersion = 3
)

// FormatVersionPolicy converts the resource model's format-version policy into
// its api form. Omitted (null or unknown) values stay omitted: a nil allowed
// list and a nil default let the server choose on create.
func (m ResourceModel) FormatVersionPolicy() (allowed []int32, defaultFormatVersion *int32, err error) {
	return formatVersionPolicy(m.AllowedFormatVersions, m.DefaultFormatVersion, false)
}

// FormatVersionPolicyUpdate converts the resource model's format-version
// policy for the dedicated update endpoint. There allowed_format_versions is
// required because the endpoint replaces the whole policy.
func (m ResourceModel) FormatVersionPolicyUpdate() (allowed []int32, defaultFormatVersion *int32, err error) {
	return formatVersionPolicy(m.AllowedFormatVersions, m.DefaultFormatVersion, true)
}

// formatVersionPolicy parses the model's allowed and default format versions
// and checks that an explicit default is one of the allowed versions. Allowed
// versions are returned sorted ascending.
func formatVersionPolicy(allowedSet types.Set, defaultVersion types.Int64, requireAllowed bool) (allowed []int32, defaultFormatVersion *int32, err error) {
	if allowedSet.IsNull() || allowedSet.IsUnknown() {
		if requireAllowed {
			return nil, nil, fmt.Errorf("allowed_format_versions is required to update the warehouse format-version policy")
		}
	} else {
		elems := allowedSet.Elements()
		if len(elems) == 0 {
			return nil, nil, fmt.Errorf("allowed_format_versions must contain at least one version")
		}

		allowed = make([]int32, 0, len(elems))
		for _, elem := range elems {
			v := elem.(types.Int64).ValueInt64()
			if v < minFormatVersion || v > maxFormatVersion {
				return nil, nil, fmt.Errorf("allowed_format_versions must be a non-empty subset of [1, 2, 3], got %d", v)
			}
			allowed = append(allowed, int32(v))
		}
		sort.Slice(allowed, func(i, j int) bool { return allowed[i] < allowed[j] })
	}

	if !defaultVersion.IsNull() && !defaultVersion.IsUnknown() {
		v := defaultVersion.ValueInt64()
		if v < minFormatVersion || v > maxFormatVersion {
			return nil, nil, fmt.Errorf("default_format_version must be one of [1, 2, 3], got %d", v)
		}
		d := int32(v)
		defaultFormatVersion = &d
	}

	if allowed != nil && defaultFormatVersion != nil && !slices.Contains(allowed, *defaultFormatVersion) {
		return nil, nil, fmt.Errorf("default_format_version %d must be in allowed_format_versions %v", *defaultFormatVersion, allowed)
	}

	return allowed, defaultFormatVersion, nil
}

// formatVersionSet builds the Terraform set for a server's allowed versions.
func formatVersionSet(versions []int32) types.Set {
	elems := make([]attr.Value, len(versions))
	for i, v := range versions {
		elems[i] = types.Int64Value(int64(v))
	}
	return types.SetValueMust(types.Int64Type, elems)
}
