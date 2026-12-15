package unifi

import (
	"context"
	"slices"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"
)

// TestFirewallPolicyICMPTypeValidateConfig: the controller stores an ICMP type
// on any protocol, so a non-ANY type on the wrong protocol fails at plan time.
func TestFirewallPolicyICMPTypeValidateConfig(t *testing.T) {
	r := &firewallPolicyResource{}
	s := resourceSchema(t, r)
	endpoint := map[string]any{"zone_id": "zone", "matching_target": "ANY"}
	const (
		v4 = "icmp.typename"
		v6 = "icmp.v6_typename"
	)

	cases := []struct {
		name      string
		protocol  any
		typename  any
		v6        any
		wantPaths []string
	}{
		{"icmp typename", "icmp", "ECHO_REQUEST", nil, nil},
		{"icmpv6 v6_typename", "icmpv6", nil, "NEIGHBOR_SOLICITATION", nil},
		{"icmp both", "icmp", "ECHO_REQUEST", "NEIGHBOR_SOLICITATION", []string{v6}},
		{"icmpv6 both", "icmpv6", "ECHO_REQUEST", "NEIGHBOR_SOLICITATION", []string{v4}},
		{"tcp typename", "tcp", "ECHO_REQUEST", nil, []string{v4}},
		{"tcp v6_typename", "tcp", nil, "NEIGHBOR_SOLICITATION", []string{v6}},
		{"all both", "all", "ECHO_REQUEST", "NEIGHBOR_SOLICITATION", []string{v4, v6}},
		{"unset protocol", nil, nil, "NEIGHBOR_SOLICITATION", []string{v6}},
		{"tcp any", "tcp", "ANY", "ANY", nil},
		{"tcp unset", "tcp", nil, nil, nil},
		{"tcp unknown type", "tcp", tfUnknown, tfUnknown, nil},
		{"unknown protocol", tfUnknown, "ECHO_REQUEST", "NEIGHBOR_SOLICITATION", nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := resource.ValidateConfigRequest{
				Config: tfConfig(t, s, map[string]any{
					"name":        "p",
					"action":      "ALLOW",
					"protocol":    tc.protocol,
					"icmp":        map[string]any{"typename": tc.typename, "v6_typename": tc.v6},
					"source":      endpoint,
					"destination": endpoint,
				}),
			}
			var resp resource.ValidateConfigResponse
			r.ValidateConfig(context.Background(), req, &resp)

			var got []string
			for _, d := range resp.Diagnostics.Errors() {
				wp, ok := d.(diag.DiagnosticWithPath)
				if !ok {
					t.Fatalf("unexpected diagnostic without path: %v", d)
				}
				got = append(got, wp.Path().String())
			}
			if !slices.Equal(got, tc.wantPaths) {
				t.Errorf("errors at %v, want %v", got, tc.wantPaths)
			}
		})
	}
}
