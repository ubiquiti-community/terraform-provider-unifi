package unifi

import (
	"context"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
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

// TestFirewallPolicyProtocolChangeResetsICMPType: an ICMP type held from state
// belongs to the old protocol, so a protocol change plans ANY for the types the
// configuration leaves unset. A configured type, or an unchanged protocol,
// keeps its value.
func TestFirewallPolicyProtocolChangeResetsICMPType(t *testing.T) {
	r := &firewallPolicyResource{}
	live := map[string]attr.Value{
		"protocol":         types.StringValue("icmp"),
		"icmp.typename":    types.StringValue("ECHO_REQUEST"),
		"icmp.v6_typename": types.StringValue("NEIGHBOR_SOLICITATION"),
	}

	cases := []struct {
		name         string
		protocol     string
		declare      []string
		config       map[string]attr.Value
		wantTypename string
		wantV6       string
	}{
		{"icmp to tcp, unset", "tcp", nil, nil, "ANY", "ANY"},
		{"icmp to icmpv6, unset", "icmpv6", nil, nil, "ANY", "ANY"},
		{
			"icmp to icmpv6, v6_typename set", "icmpv6", []string{"icmp"},
			map[string]attr.Value{"icmp.v6_typename": types.StringValue("ROUTER_SOLICITATION")},
			"ANY", "ROUTER_SOLICITATION",
		},
		{"protocol unchanged", "icmp", nil, nil, "ECHO_REQUEST", "NEIGHBOR_SOLICITATION"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			config := map[string]attr.Value{"protocol": types.StringValue(tc.protocol)}
			maps.Copy(config, tc.config)
			s, prior, cfg := adoptedInputs(t, r, tc.declare, live, config)
			// Terraform core proposes the configuration over the prior state.
			// setAtPath edits the nested value in place, so it works on a copy.
			_, proposed, _ := adoptedInputs(t, r, nil, live, nil)
			for p, v := range config {
				proposed = setAtPath(t, proposed, strings.Split(p, "."),
					tftypes.NewValue(tftypes.String, v.(types.String).ValueString()))
			}
			planned := planResourceChange(t, "unifi_firewall_policy", s, prior, proposed, cfg)

			var attrs map[string]tftypes.Value
			if err := planned.As(&attrs); err != nil {
				t.Fatalf("planned as object: %v", err)
			}
			icmp := plannedObject(t, attrs["icmp"], "icmp")
			assertPlanned(t, icmp["typename"], "icmp.typename", tc.wantTypename)
			assertPlanned(t, icmp["v6_typename"], "icmp.v6_typename", tc.wantV6)
		})
	}
}
