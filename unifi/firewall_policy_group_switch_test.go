package unifi

import (
	"context"
	"maps"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/ubiquiti-community/terraform-provider-unifi/unifi/util"
)

// firewallPolicyEndpointConfig returns an endpoint configuration with the
// given attributes set and every other one null.
func firewallPolicyEndpointConfig(t *testing.T, set map[string]attr.Value) attr.Value {
	t.Helper()
	ctx := context.Background()
	attrTypes := firewallPolicyEndpointModel{}.AttributeTypes()
	vals := map[string]attr.Value{}
	for name, typ := range attrTypes {
		null, err := typ.ValueFromTerraform(ctx, tftypes.NewValue(typ.TerraformType(ctx), nil))
		if err != nil {
			t.Fatalf("null %s: %v", name, err)
		}
		vals[name] = null
	}
	maps.Copy(vals, set)
	return types.ObjectValueMust(attrTypes, vals)
}

// TestFirewallPolicySwitchToGroupAndBack guards #840: the controller answers
// "ips": [] for an endpoint with a group and omits ips for ANY, so switching an
// existing policy either way must keep the planned null or [].
func TestFirewallPolicySwitchToGroupAndBack(t *testing.T) {
	const id = "650000000000000000000840"
	for _, endpoint := range []string{"source", "destination"} {
		t.Run(endpoint, func(t *testing.T) {
			h := newUpdateHarness(t, "unifi_firewall_policy", "unused", id, `{}`,
				func(*Client) harnessResource { return &firewallPolicyResource{} })
			client, fake := newV2FakeController(t)
			h.r = &firewallPolicyResource{client: client}
			fake.items["firewall-policies"] = []map[string]any{decodeJSONObject(t, `{
				"_id": "`+id+`", "name": "Guest printing", "action": "ALLOW", "enabled": true,
				"protocol": "all", "ip_version": "BOTH", "connection_state_type": "ALL",
				"connection_states": ["NEW"], "index": 10000, "schedule": {"mode": "ALWAYS"},
				"source": {"zone_id": "z1", "matching_target": "ANY",
					"port_matching_type": "ANY"},
				"destination": {"zone_id": "z2", "matching_target": "ANY",
					"port_matching_type": "ANY"}
			}`)}
			// As measured on UniFi Network 11.1.65.
			fake.onPut = func(body map[string]any) bool {
				for _, name := range []string{"source", "destination"} {
					ep, ok := body[name].(map[string]any)
					if !ok {
						return false
					}
					if mtt := ep["matching_target_type"]; mtt != nil && mtt != "SPECIFIC" &&
						mtt != "OBJECT" {
						return false
					}
					if ep["matching_target"] == "ANY" {
						delete(ep, "ip_group_id")
						delete(ep, "ips")
					} else if ep["ip_group_id"] != nil {
						ep["ips"] = []any{}
					}
				}
				return true
			}
			h.importAndRead()

			// configFor configures the endpoint under test; the other one is ANY.
			configFor := func(set map[string]attr.Value) tftypes.Value {
				t.Helper()
				cfg := map[string]attr.Value{
					"name":     types.StringValue("Guest printing"),
					"action":   types.StringValue("ALLOW"),
					"protocol": types.StringValue("all"),
				}
				for name, zone := range map[string]string{"source": "z1", "destination": "z2"} {
					ep := map[string]attr.Value{"matching_target": types.StringValue("ANY")}
					if name == endpoint {
						ep = maps.Clone(set)
					}
					ep["zone_id"] = types.StringValue(zone)
					cfg[name] = firewallPolicyEndpointConfig(t, ep)
				}
				return h.config(cfg)
			}

			// apply updates the endpoint under test and checks the result the way
			// Terraform does; it returns the endpoint sent in the PUT.
			apply := func(set map[string]attr.Value) map[string]any {
				t.Helper()
				config := configFor(set)
				planned := h.plan(config)
				if diags := h.update(planned, config); diags.HasError() {
					t.Fatalf("Update: %v", diags)
				}
				resolved, err := util.ResolveUnknowns(planned, h.state.Raw)
				if err != nil {
					t.Fatalf("resolving the plan from the new state: %v", err)
				}
				h.assertEqual("state after Update differs from the plan", resolved, h.state.Raw)
				h.state = h.read()
				h.assertEqual("second plan is not empty", h.state.Raw, h.plan(config))
				sent, ok := fake.bodies["PUT"][endpoint].(map[string]any)
				if !ok {
					t.Fatalf("PUT has no %s: %v", endpoint, fake.bodies["PUT"])
				}
				return sent
			}

			group := map[string]attr.Value{
				"matching_target":    types.StringValue("IP"),
				"ip_group_id":        types.StringValue("g1"),
				"port_matching_type": types.StringValue("OBJECT"),
				"port_group_id":      types.StringValue("g2"),
			}
			anyTarget := map[string]attr.Value{
				"matching_target":    types.StringValue("ANY"),
				"ip_group_id":        types.StringValue(""),
				"port_matching_type": types.StringValue("ANY"),
				"port_group_id":      types.StringValue(""),
			}
			if got := apply(group)["matching_target_type"]; got != "OBJECT" {
				t.Errorf("group: sent matching_target_type %v, want OBJECT", got)
			}
			if got, ok := apply(anyTarget)["matching_target_type"]; ok {
				t.Errorf("ANY: sent matching_target_type %v, want none", got)
			}

			// An explicit [] ends up in the state, and ANY then omits it.
			group["ips"] = types.ListValueMust(types.StringType, []attr.Value{})
			apply(group)
			apply(anyTarget)

			// Going back by deleting the lines must not send the old values.
			literal := map[string]attr.Value{
				"matching_target": types.StringValue("IP"),
				"ips": types.ListValueMust(types.StringType,
					[]attr.Value{types.StringValue("192.0.2.1")}),
				"port_matching_type": types.StringValue("SPECIFIC"),
				"port":               types.StringValue("443"),
			}
			bare := map[string]attr.Value{
				"matching_target":    types.StringValue("ANY"),
				"port_matching_type": types.StringValue("ANY"),
			}
			for _, from := range []map[string]attr.Value{group, literal} {
				apply(from)
				sent := apply(bare)
				for _, key := range []string{
					"ip_group_id", "ips", "matching_target_type", "port_group_id", "port",
				} {
					if got, ok := sent[key]; ok {
						t.Errorf("deleted lines: sent %s %v, want none", key, got)
					}
				}
			}

			// Between a group and literal ips, matching_target stays IP. The ports
			// switch between a group and a literal port along with it.
			delete(group, "ips")
			literalNoGroup := maps.Clone(literal)
			literalNoGroup["ip_group_id"] = types.StringValue("")
			for _, to := range []map[string]attr.Value{literal, literalNoGroup} {
				sent := apply(group)
				if got, ok := sent["ips"]; ok || sent["matching_target_type"] != "OBJECT" {
					t.Errorf("to group: sent ips %v, type %v", got, sent["matching_target_type"])
				}
				if got, ok := sent["port"]; ok {
					t.Errorf("to group: sent port %v, want none", got)
				}
				sent = apply(to)
				if got, ok := sent["ip_group_id"]; ok ||
					sent["matching_target_type"] != "SPECIFIC" {
					t.Errorf("to ips: sent group %v, type %v", got, sent["matching_target_type"])
				}
				if got, ok := sent["port_group_id"]; ok {
					t.Errorf("to port: sent port_group_id %v, want none", got)
				}
			}

			// A value not known at plan time may resolve to the prior one or to an
			// empty one, so what depends on it must be planned unknown.
			assertUnknown := func(from, set map[string]attr.Value, names ...string) {
				t.Helper()
				apply(from)
				var attrs map[string]tftypes.Value
				if err := h.plan(configFor(set)).As(&attrs); err != nil {
					t.Fatalf("planned as object: %v", err)
				}
				ep := plannedObject(t, attrs[endpoint], endpoint)
				for _, name := range names {
					assertPlannedUnknown(t, ep[name], endpoint+"."+name)
				}
			}
			assertUnknown(group, map[string]attr.Value{
				"matching_target": types.StringValue("IP"),
				"ips":             types.ListUnknown(types.StringType),
			}, "ip_group_id", "matching_target_type")
			assertUnknown(literal, map[string]attr.Value{
				"matching_target": types.StringValue("IP"),
				"ip_group_id":     types.StringUnknown(),
			}, "ips", "matching_target_type")
			assertUnknown(group, map[string]attr.Value{
				"matching_target":    types.StringUnknown(),
				"port_matching_type": types.StringUnknown(),
			}, "ip_group_id", "ips", "matching_target_type", "port_group_id", "port")
		})
	}
}
