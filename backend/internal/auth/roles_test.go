package auth_test

import (
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/auth"
)

func TestRoleCapabilities(t *testing.T) {
	tests := map[string]struct {
		role auth.Role
		want []auth.Capability
	}{
		"a viewer reads everything and controls nothing": {
			role: auth.RoleViewer,
			want: []auth.Capability{
				"read:sensor", "read:relay", "read:thermocouple", "read:fan_speed", "read:events", "read:device_status",
			},
		},
		"an operator reads and controls everything": {
			role: auth.RoleOperator,
			want: []auth.Capability{
				"read:sensor", "read:relay", "read:thermocouple", "read:fan_speed", "read:events", "read:device_status",
				"write:relay", "write:fan_speed", "write:thresholds", "write:reset",
			},
		},
		"an unknown role can do nothing": {
			role: "admin",
			want: nil,
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			if diff := cmp.Diff(tc.want, tc.role.Capabilities()); diff != "" {
				t.Fatalf("capabilities mismatch (-want +got):\n%s", diff)
			}
		})
	}
}
