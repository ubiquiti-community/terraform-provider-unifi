package unifi

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func wanDNSConfig(primary, tertiary, quaternary types.String) types.Object {
	return types.ObjectValueMust(dnsModel{}.AttributeTypes(), map[string]attr.Value{
		"primary":    primary,
		"secondary":  types.StringNull(),
		"tertiary":   tertiary,
		"quaternary": quaternary,
		"preference": types.StringNull(),
		"ipv6":       types.ObjectNull(dnsIPv6Model{}.AttributeTypes()),
	})
}

// The go-unifi WAN encoder sends wan_dns3 and wan_dns4 as pointers: nil is left off, "" clears.
func Test_wanDNSTertiaryQuaternary_serialized(t *testing.T) {
	r := &wanResource{}
	model := wanResourceModel{
		Name:   types.StringValue("Internet 1"),
		Type:   types.StringValue("dhcp"),
		TypeV6: types.StringNull(),
		DNS: wanDNSConfig(
			types.StringValue("198.51.100.1"),
			types.StringValue("198.51.100.3"),
			types.StringValue(""),
		),
	}
	model.Enabled = types.BoolValue(true)
	network, diags := r.modelToNetwork(t.Context(), &model)
	if diags.HasError() {
		t.Fatal(diags)
	}
	b, err := json.Marshal(network)
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatal(err)
	}
	for key, want := range map[string]any{
		"wan_dns1": "198.51.100.1",
		"wan_dns3": "198.51.100.3",
		"wan_dns4": "",
	} {
		if got[key] != want {
			t.Errorf("%s = %#v, want %#v in %s", key, got[key], want, b)
		}
	}

	model.DNS = wanDNSConfig(
		types.StringValue("198.51.100.1"), types.StringNull(), types.StringUnknown())
	network, diags = r.modelToNetwork(t.Context(), &model)
	if diags.HasError() {
		t.Fatal(diags)
	}
	if network.WANDNS3 != nil || network.WANDNS4 != nil {
		t.Errorf("null and unknown must stay nil: %v %v", network.WANDNS3, network.WANDNS4)
	}
	b, _ = json.Marshal(network)
	if strings.Contains(string(b), "wan_dns3") || strings.Contains(string(b), "wan_dns4") {
		t.Errorf("unset servers must be off the request: %s", b)
	}
}

func Test_wanResource_dnsTertiaryQuaternary(t *testing.T) {
	adopted := strings.Replace(wanTestDocument, `"wan_dns_preference": "auto",`,
		`"wan_dns_preference": "auto", "wan_dns1": "198.51.100.1", `+
			`"wan_dns3": "198.51.100.3", "wan_dns4": "198.51.100.4",`, 1)

	t.Run("an adopted WAN keeps its servers and plans nothing", func(t *testing.T) {
		h := newWANHarnessFrom(t, adopted)
		var dns dnsModel
		h.state.GetAttribute(h.ctx, path.Root("dns"), &dns)
		if dns.Tertiary.ValueString() != "198.51.100.3" ||
			dns.Quaternary.ValueString() != "198.51.100.4" {
			t.Fatalf("imported dns = %+v", dns)
		}
		// Configuring only the primary server must not plan the other two away.
		cfg := wanBaseConfig()
		cfg["dns"] = wanDNSConfig(
			types.StringValue("198.51.100.1"), types.StringNull(), types.StringNull())
		h.assertEqual("plan after import", h.state.Raw, h.plan(h.config(cfg)))
		assertBodies(t, h.apply(h.config(cfg)))
	})

	t.Run("setting and clearing the servers", func(t *testing.T) {
		h := newWANHarness(t)
		cfg := wanBaseConfig()
		cfg["dns"] = wanDNSConfig(
			types.StringValue("198.51.100.1"),
			types.StringValue("198.51.100.3"),
			types.StringValue("198.51.100.4"),
		)
		assertBodies(
			t,
			h.apply(h.config(cfg)),
			`{"wan_dns1":"198.51.100.1","wan_dns3":"198.51.100.3","wan_dns4":"198.51.100.4","wan_dns_preference":"auto"}`,
		)

		cfg["dns"] = wanDNSConfig(
			types.StringValue("198.51.100.1"),
			types.StringValue(""),
			types.StringValue("198.51.100.4"),
		)
		assertBodies(
			t,
			h.apply(h.config(cfg)),
			`{"wan_dns1":"198.51.100.1","wan_dns3":"","wan_dns4":"198.51.100.4","wan_dns_preference":"auto"}`,
		)
	})
}
