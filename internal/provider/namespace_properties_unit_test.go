package provider

import (
	"context"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestUserNamespaceProperties(t *testing.T) {
	ctx := context.Background()
	tests := []struct {
		name    string
		props   types.Map
		want    map[string]string
		wantErr string
	}{
		{
			name:  "null",
			props: types.MapNull(types.StringType),
			want:  map[string]string{},
		},
		{
			name:  "unknown",
			props: types.MapUnknown(types.StringType),
			want:  map[string]string{},
		},
		{
			name: "user property",
			props: types.MapValueMust(types.StringType, map[string]attr.Value{
				"owner": types.StringValue("data"),
			}),
			want: map[string]string{"owner": "data"},
		},
		{
			name: "reserved namespace_id",
			props: types.MapValueMust(types.StringType, map[string]attr.Value{
				"namespace_id": types.StringValue("x"),
			}),
			wantErr: `property "namespace_id" is reserved for Lakekeeper; remove it from properties`,
		},
		{
			name: "reserved comment",
			props: types.MapValueMust(types.StringType, map[string]attr.Value{
				"comment": types.StringValue("x"),
			}),
			wantErr: `property "comment" is reserved; set the comment attribute instead`,
		},
		{
			name: "reserved location",
			props: types.MapValueMust(types.StringType, map[string]attr.Value{
				"location": types.StringValue("s3://bucket/prefix"),
			}),
			wantErr: `property "location" is reserved for Lakekeeper; remove it from properties`,
		},
		{
			name: "both reserved keys prefers namespace_id",
			props: types.MapValueMust(types.StringType, map[string]attr.Value{
				"namespace_id": types.StringValue("x"),
				"comment":      types.StringValue("x"),
			}),
			wantErr: `property "namespace_id" is reserved for Lakekeeper; remove it from properties`,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := userNamespaceProperties(ctx, tc.props)
			if tc.wantErr != "" {
				if err == nil {
					t.Fatalf("expected error %q, got nil", tc.wantErr)
				}
				if err.Error() != tc.wantErr {
					t.Fatalf("error = %q, want %q", err.Error(), tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got == nil {
				t.Fatal("expected non-nil map")
			}
			if !maps.Equal(got, tc.want) {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}

func TestNamespaceMetadataFromProperties(t *testing.T) {
	const id = "33333333-3333-4333-8333-333333333333"
	tests := []struct {
		name            string
		props           map[string]string
		wantNamespaceID string
		wantProperties  map[string]string
		wantComment     string
		wantErr         string
	}{
		{
			name: "full properties",
			props: map[string]string{
				"namespace_id": id,
				"comment":      "hello",
				"location":     "s3://bucket/prefix",
				"owner":        "me",
			},
			wantNamespaceID: id,
			wantProperties:  map[string]string{"owner": "me"},
			wantComment:     "hello",
		},
		{
			name: "only server-managed properties",
			props: map[string]string{
				"namespace_id": id,
				"comment":      "hello",
				"location":     "s3://bucket/prefix",
			},
			wantNamespaceID: id,
			wantProperties:  map[string]string{},
			wantComment:     "hello",
		},
		{
			name:            "only namespace_id",
			props:           map[string]string{"namespace_id": id},
			wantNamespaceID: id,
			wantProperties:  map[string]string{},
		},
		{
			name:    "missing namespace_id",
			props:   map[string]string{"owner": "me"},
			wantErr: "catalog returned an invalid namespace_id",
		},
		{
			name:    "invalid namespace_id",
			props:   map[string]string{"namespace_id": "not-a-uuid"},
			wantErr: "catalog returned an invalid namespace_id",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			gotID, gotProperties, gotComment, err := namespaceMetadataFromProperties(tc.props)
			if tc.wantErr != "" {
				if err == nil {
					t.Fatalf("expected error containing %q, got nil", tc.wantErr)
				}
				if !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("error = %q, want it to contain %q", err.Error(), tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if gotID != tc.wantNamespaceID {
				t.Errorf("namespace id = %q, want %q", gotID, tc.wantNamespaceID)
			}
			if gotProperties == nil {
				t.Error("expected non-nil user properties map")
			}
			if !maps.Equal(gotProperties, tc.wantProperties) {
				t.Errorf("user properties = %v, want %v", gotProperties, tc.wantProperties)
			}
			if gotComment != tc.wantComment {
				t.Errorf("comment = %q, want %q", gotComment, tc.wantComment)
			}
		})
	}
}

func TestNamespaceCommentFromModel(t *testing.T) {
	tests := []struct {
		name    string
		comment types.String
		want    string
	}{
		{name: "null", comment: types.StringNull(), want: ""},
		{name: "unknown", comment: types.StringUnknown(), want: ""},
		{name: "value", comment: types.StringValue("hello"), want: "hello"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := namespaceCommentFromModel(tc.comment); got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestNamespacePropertiesValue(t *testing.T) {
	ctx := context.Background()
	tests := []struct {
		name  string
		props map[string]string
		want  map[string]string
	}{
		{name: "empty", props: map[string]string{}, want: map[string]string{}},
		{name: "values", props: map[string]string{"owner": "me"}, want: map[string]string{"owner": "me"}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := namespacePropertiesValue(ctx, tc.props)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got.IsNull() {
				t.Fatal("expected non-null map")
			}
			if got.IsUnknown() {
				t.Fatal("expected known map")
			}
			var gotElements map[string]string
			if diags := got.ElementsAs(ctx, &gotElements, false); diags.HasError() {
				t.Fatalf("unexpected diagnostics: %v", diags)
			}
			if !maps.Equal(gotElements, tc.want) {
				t.Fatalf("got %v, want %v", gotElements, tc.want)
			}
		})
	}
}

func TestNamespacePropertyChanges(t *testing.T) {
	tests := []struct {
		name           string
		current        map[string]string
		planned        map[string]string
		currentComment string
		plannedComment string
		wantUpdates    map[string]string
		wantRemovals   []string
	}{
		{
			name:        "add property",
			current:     nil,
			planned:     map[string]string{"owner": "me"},
			wantUpdates: map[string]string{"owner": "me"},
		},
		{
			name:        "change value",
			current:     map[string]string{"owner": "me"},
			planned:     map[string]string{"owner": "you"},
			wantUpdates: map[string]string{"owner": "you"},
		},
		{
			name:         "remove key",
			current:      map[string]string{"owner": "me", "tier": "gold"},
			planned:      map[string]string{"owner": "me"},
			wantUpdates:  map[string]string{},
			wantRemovals: []string{"tier"},
		},
		{
			name:         "clear map",
			current:      map[string]string{"owner": "me", "tier": "gold"},
			planned:      map[string]string{},
			wantUpdates:  map[string]string{},
			wantRemovals: []string{"owner", "tier"},
		},
		{
			name:        "no-op",
			current:     map[string]string{"owner": "me"},
			planned:     map[string]string{"owner": "me"},
			wantUpdates: map[string]string{},
		},
		{
			name:           "set comment",
			current:        map[string]string{"owner": "me"},
			planned:        map[string]string{"owner": "me"},
			currentComment: "",
			plannedComment: "hello",
			wantUpdates:    map[string]string{"comment": "hello"},
		},
		{
			name:           "change comment",
			current:        map[string]string{"owner": "me"},
			planned:        map[string]string{"owner": "me"},
			currentComment: "old",
			plannedComment: "new",
			wantUpdates:    map[string]string{"comment": "new"},
		},
		{
			name:           "clear comment",
			current:        map[string]string{"owner": "me"},
			planned:        map[string]string{"owner": "me"},
			currentComment: "hello",
			plannedComment: "",
			wantUpdates:    map[string]string{},
			wantRemovals:   []string{"comment"},
		},
		{
			name:           "property and comment removal sorted",
			current:        map[string]string{"owner": "me", "tier": "gold"},
			planned:        map[string]string{"owner": "me"},
			currentComment: "hello",
			plannedComment: "",
			wantUpdates:    map[string]string{},
			wantRemovals:   []string{"comment", "tier"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			updates, removals := namespacePropertyChanges(tc.current, tc.planned, tc.currentComment, tc.plannedComment)
			if updates == nil {
				t.Fatal("expected non-nil updates map")
			}
			if !maps.Equal(updates, tc.wantUpdates) {
				t.Errorf("updates = %v, want %v", updates, tc.wantUpdates)
			}
			if !slices.Equal(removals, tc.wantRemovals) {
				t.Errorf("removals = %v, want %v", removals, tc.wantRemovals)
			}
		})
	}
}
