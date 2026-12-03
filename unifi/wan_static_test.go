package unifi

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func wanStaticConfig(ip, netmask, gateway types.String) types.Object {
	return types.ObjectValueMust(wanStaticModel{}.AttributeTypes(), map[string]attr.Value{
		"ip":      ip,
		"netmask": netmask,
		"gateway": gateway,
	})
}

// The go-unifi WAN encoder sends wan_ip, wan_netmask and wan_gateway as pointers: nil is left off.
func Test_wanStatic_serialized(t *testing.T) {
	r := &wanResource{}
	model := wanResourceModel{
		Name:   types.StringValue("Internet 1"),
		Type:   types.StringValue("static"),
		TypeV6: types.StringNull(),
		Static: wanStaticConfig(
			types.StringValue("203.0.113.10"),
			types.StringValue("255.255.255.0"),
			types.StringValue("203.0.113.1"),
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
		"wan_ip":      "203.0.113.10",
		"wan_netmask": "255.255.255.0",
		"wan_gateway": "203.0.113.1",
	} {
		if got[key] != want {
			t.Errorf("%s = %#v, want %#v in %s", key, got[key], want, b)
		}
	}

	model.Static = wanStaticConfig(types.StringNull(), types.StringUnknown(), types.StringNull())
	network, diags = r.modelToNetwork(t.Context(), &model)
	if diags.HasError() {
		t.Fatal(diags)
	}
	b, _ = json.Marshal(network)
	got = map[string]any{}
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"wan_ip", "wan_netmask", "wan_gateway"} {
		if _, ok := got[key]; ok {
			t.Errorf("%s must be off the request when unset: %s", key, b)
		}
	}
}

func Test_wanResource_static(t *testing.T) {
	adopted := strings.Replace(wanTestDocument, `"wan_type": "pppoe",`,
		`"wan_type": "static", "wan_ip": "203.0.113.10", "wan_netmask": "255.255.255.0", `+
			`"wan_gateway": "203.0.113.1",`, 1)

	t.Run("an adopted static WAN keeps its address and plans nothing", func(t *testing.T) {
		h := newWANHarnessFrom(t, adopted)
		var static wanStaticModel
		h.state.GetAttribute(h.ctx, path.Root("static"), &static)
		if static.IP.ValueString() != "203.0.113.10" ||
			static.Netmask.ValueString() != "255.255.255.0" ||
			static.Gateway.ValueString() != "203.0.113.1" {
			t.Fatalf("imported static = %+v", static)
		}
		cfg := wanBaseConfig()
		cfg["type"] = types.StringValue("static")
		h.assertEqual("plan after import", h.state.Raw, h.plan(h.config(cfg)))
		assertBodies(t, h.apply(h.config(cfg)))
	})

	t.Run("a WAN without an address reads null", func(t *testing.T) {
		h := newWANHarness(t)
		var static wanStaticModel
		h.state.GetAttribute(h.ctx, path.Root("static"), &static)
		if !static.IP.IsNull() || !static.Netmask.IsNull() || !static.Gateway.IsNull() {
			t.Fatalf("static = %+v, want null leaves", static)
		}
		h.assertEqual("plan", h.state.Raw, h.plan(h.config(wanBaseConfig())))
	})

	t.Run("changing one leaf sends the three together", func(t *testing.T) {
		h := newWANHarnessFrom(t, adopted)
		cfg := wanBaseConfig()
		cfg["type"] = types.StringValue("static")
		cfg["static"] = wanStaticConfig(
			types.StringValue("203.0.113.20"),
			types.StringNull(),
			types.StringNull(),
		)
		assertBodies(t, h.apply(h.config(cfg)),
			`{"wan_gateway":"203.0.113.1","wan_ip":"203.0.113.20","wan_netmask":"255.255.255.0"}`)
	})
}
