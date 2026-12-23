package unifi

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	fwresource "github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/ubiquiti-community/terraform-provider-unifi/unifi/util"
)

// The controller creates a network sent with setting_preference "auto" with
// DHCP DNS, NTP and WINS switched off, whatever the request says. go-unifi
// sends "auto" for an unset preference, so creating a network with one of them
// enabled failed with "inconsistent result after apply" (#814).
func TestNetworkCreateKeepsDHCPOptionsEnabled(t *testing.T) {
	for attrName, key := range map[string]string{
		"dns":  "dhcpd_dns_enabled",
		"ntp":  "dhcpd_ntp_enabled",
		"wins": "dhcpd_wins_enabled",
	} {
		t.Run(attrName, func(t *testing.T) {
			h := newUpdateHarness(t, "unifi_network", "networkconf", networkTestID, `{}`,
				func(c *Client) harnessResource { return &networkResource{client: c} })
			h.fake.onPost = func(body map[string]any) {
				if body["setting_preference"] == "auto" {
					body["dhcpd_dns_enabled"] = false
					body["dhcpd_ntp_enabled"] = false
					body["dhcpd_wins_enabled"] = false
				}
			}

			servers := types.ListValueMust(types.StringType,
				[]attr.Value{types.StringValue("198.51.100.53")})
			var option attr.Value = types.ObjectValueMust(
				dhcpServerOptionModel{}.AttributeTypes(),
				map[string]attr.Value{"enabled": types.BoolValue(true), "servers": servers},
			)
			if attrName == "wins" {
				option = types.ObjectValueMust(winsModel{}.AttributeTypes(),
					map[string]attr.Value{"enabled": types.BoolValue(true), "addresses": servers})
			}
			cfg := networkBaseConfig()
			cfg["dhcp_server"] = networkDHCPServer(map[string]attr.Value{
				"enabled": types.BoolValue(true),
				attrName:  option,
			})
			config := h.config(cfg)
			planned := h.plan(config)

			resp := &fwresource.CreateResponse{
				State: tfsdk.State{Schema: h.schema, Raw: h.state.Raw.Copy()},
				Identity: &tfsdk.ResourceIdentity{
					Schema: h.identity.Schema,
					Raw:    h.identity.Raw.Copy(),
				},
			}
			h.r.Create(h.ctx, fwresource.CreateRequest{
				Config: tfsdk.Config{Schema: h.schema, Raw: config},
				Plan:   tfsdk.Plan{Schema: h.schema, Raw: planned},
			}, resp)
			if resp.Diagnostics.HasError() {
				t.Fatalf("Create: %v", resp.Diagnostics)
			}

			resolved, err := util.ResolveUnknowns(planned, resp.State.Raw)
			if err != nil {
				t.Fatalf("resolving the plan from the new state: %v", err)
			}
			h.assertEqual("state after Create differs from the plan", resolved, resp.State.Raw)
			if got := h.fake.stored(key); got != true {
				t.Errorf("stored %s = %v, want true", key, got)
			}
		})
	}
}
