package unifi

import (
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// A destination that moves between web_domains and web_group_id, or away from
// WEB, must not keep the value it is leaving: the controller refuses both.
func TestFirewallPolicyWebTargetSwitch(t *testing.T) {
	domains := types.ListValueMust(types.StringType, []attr.Value{types.StringValue("example.com")})
	noDomains := types.ListValueMust(types.StringType, []attr.Value{})
	inline := map[string]attr.Value{
		"destination.matching_target":      types.StringValue("WEB"),
		"destination.matching_target_type": types.StringValue("SPECIFIC"),
		"destination.web_domains":          domains,
		"destination.web_group_id":         types.StringValue(""),
	}
	grouped := map[string]attr.Value{
		"destination.matching_target":      types.StringValue("WEB"),
		"destination.matching_target_type": types.StringValue("OBJECT"),
		"destination.web_domains":          noDomains,
		"destination.web_group_id":         types.StringValue("group-id"),
	}
	web := types.StringValue("WEB")

	for _, tc := range []struct {
		name    string
		live    map[string]attr.Value
		config  map[string]attr.Value
		unknown []string
		known   []string
	}{
		{
			name: "domains to group",
			live: inline,
			config: map[string]attr.Value{
				"destination.matching_target": web,
				"destination.web_group_id":    types.StringValue("group-id"),
			},
			unknown: []string{"web_domains", "matching_target_type"},
			known:   []string{"web_group_id"},
		},
		{
			name: "group to domains",
			live: grouped,
			config: map[string]attr.Value{
				"destination.matching_target": web,
				"destination.web_domains":     domains,
			},
			unknown: []string{"web_group_id", "matching_target_type"},
			known:   []string{"web_domains"},
		},
		{
			name: "group to any",
			live: grouped,
			config: map[string]attr.Value{
				"destination.matching_target": types.StringValue("ANY"),
			},
			unknown: []string{"web_group_id", "web_domains", "matching_target_type"},
		},
		{
			name: "any to group",
			live: map[string]attr.Value{
				"destination.matching_target":      types.StringValue("ANY"),
				"destination.matching_target_type": types.StringValue("ANY"),
				"destination.web_domains":          types.ListNull(types.StringType),
				"destination.web_group_id":         types.StringValue(""),
			},
			config: map[string]attr.Value{
				"destination.matching_target": web,
				"destination.web_group_id":    types.StringValue("group-id"),
			},
			unknown: []string{"web_domains"},
			known:   []string{"web_group_id"},
		},
		{
			name: "group unchanged",
			live: grouped,
			config: map[string]attr.Value{
				"destination.matching_target": web,
				"destination.web_group_id":    types.StringValue("group-id"),
			},
			known: []string{"web_group_id", "web_domains", "matching_target_type"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := &firewallPolicyResource{}
			s, prior, cfg := adoptedInputs(t, r, nil, tc.live, tc.config)
			// Terraform core proposes the configuration over the prior state.
			_, proposed, _ := adoptedInputs(t, r, nil, tc.live, nil)
			for p, v := range tc.config {
				tv, err := v.ToTerraformValue(t.Context())
				if err != nil {
					t.Fatal(err)
				}
				proposed = setAtPath(t, proposed, strings.Split(p, "."), tv)
			}
			planned := planResourceChange(t, "unifi_firewall_policy", s, prior, proposed, cfg)

			var attrs map[string]tftypes.Value
			if err := planned.As(&attrs); err != nil {
				t.Fatalf("planned as object: %v", err)
			}
			dst := plannedObject(t, attrs["destination"], "destination")
			for _, name := range tc.unknown {
				if dst[name].IsKnown() {
					t.Errorf("destination.%s = %v, want unknown", name, dst[name])
				}
			}
			for _, name := range tc.known {
				if !dst[name].IsKnown() {
					t.Errorf("destination.%s is unknown, want it kept", name)
				}
			}
		})
	}
}
