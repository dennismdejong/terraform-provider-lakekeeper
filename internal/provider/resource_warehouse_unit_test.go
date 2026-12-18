package provider

import (
	"errors"
	"net/http"
	"testing"

	"github.com/lakekeeper/terraform-provider-lakekeeper/internal/provider/api"
)

func TestManagedByPrivilegeHint(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want string
	}{
		{"forbidden", api.NewError(http.StatusForbidden, errors.New("forbidden")), "setting or clearing managed_by requires instance-admin privilege"},
		{"conflict", api.NewError(http.StatusConflict, errors.New("conflict")), ""},
		{"plain", errors.New("boom"), ""},
		{"nil", nil, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := managedByPrivilegeHint(tt.err); got != tt.want {
				t.Errorf("managedByPrivilegeHint(%v) = %q, want %q", tt.err, got, tt.want)
			}
		})
	}
}
