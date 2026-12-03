package unifi

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework-nettypes/cidrtypes"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/ubiquiti-community/go-unifi/unifi"
)

// upnp_lan_enabled is the per-network UPnP opt-in. A known value is sent; an
// unknown or null one sends false, which on update is diffed away against the
// controller's value because the attribute uses the prior state when unset.
func TestModelToNetworkUPnPLanEnabled(t *testing.T) {
	ctx := context.Background()
	r := &networkResource{}

	for _, tc := range []struct {
		name string
		in   types.Bool
		want bool
	}{
		{"true", types.BoolValue(true), true},
		{"false", types.BoolValue(false), false},
		{"null", types.BoolNull(), false},
		{"unknown", types.BoolUnknown(), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			model := networkResourceModel{
				Name:           types.StringValue("gaming"),
				Subnet:         cidrtypes.NewIPv4PrefixValue("192.168.45.1/24"),
				UPnPLanEnabled: tc.in,
			}
			api, diags := r.modelToNetwork(ctx, &model)
			if diags.HasError() {
				t.Fatalf("modelToNetwork: %v", diags)
			}
			if api.UPnPLanEnabled != tc.want {
				t.Errorf("UPnPLanEnabled = %t, want %t", api.UPnPLanEnabled, tc.want)
			}
		})
	}
}

// The controller's upnp_lan_enabled is read back, so an adopted network shows
// it and a change made in the UI is visible as drift.
func TestNetworkToModelUPnPLanEnabled(t *testing.T) {
	ctx := context.Background()
	r := &networkResource{}

	for _, want := range []bool{true, false} {
		network := &unifi.Network{
			ID:             "n1",
			Name:           new("gaming"),
			Purpose:        unifi.PurposeCorporate,
			IPSubnet:       new("192.168.45.1/24"),
			UPnPLanEnabled: want,
		}
		var model networkResourceModel
		if d := r.networkToModel(ctx, network, &model, "default", nil); d.HasError() {
			t.Fatalf("networkToModel: %v", d)
		}
		if got := model.UPnPLanEnabled; got.IsNull() || got.ValueBool() != want {
			t.Errorf("UPnPLanEnabled = %v, want %t", got, want)
		}
	}
}

// Corporate and guest networks serialize upnp_lan_enabled on create, false
// included, as does vlan-only, the third purpose unifi_network manages.
func TestNetworkCreateJSONUPnPLanEnabled(t *testing.T) {
	for _, tc := range []struct {
		purpose string
		upnp    bool
		want    string
	}{
		{unifi.PurposeCorporate, true, `"upnp_lan_enabled":true`},
		{unifi.PurposeCorporate, false, `"upnp_lan_enabled":false`},
		{unifi.PurposeGuest, true, `"upnp_lan_enabled":true`},
		{unifi.PurposeGuest, false, `"upnp_lan_enabled":false`},
		{unifi.PurposeVLANOnly, true, `"upnp_lan_enabled":true`},
		{unifi.PurposeVLANOnly, false, `"upnp_lan_enabled":false`},
	} {
		t.Run(tc.purpose+"/"+tc.want, func(t *testing.T) {
			n := unifi.Network{
				Name:           new("gaming"),
				Purpose:        tc.purpose,
				IPSubnet:       new("192.168.45.1/24"),
				UPnPLanEnabled: tc.upnp,
			}
			b, err := json.Marshal(n)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(b), tc.want) {
				t.Errorf("%s not in %s", tc.want, b)
			}
		})
	}
}

// An update patch carries upnp_lan_enabled only when it changes, and a value
// the controller holds is kept when the configuration is silent.
func TestNetworkUpdateUPnPLanEnabled(t *testing.T) {
	doc := strings.Replace(networkTestDocument, `"igmp_snooping": false,`,
		`"igmp_snooping": false, "upnp_lan_enabled": true,`, 1)

	t.Run("silent configuration plans nothing and keeps true", func(t *testing.T) {
		h := newNetworkHarness(t, doc)
		h.assertEqual("plan after import", h.state.Raw, h.plan(h.config(networkBaseConfig())))

		cfg := networkBaseConfig()
		cfg["igmp_snooping"] = types.BoolValue(true)
		assertBodies(t, h.apply(h.config(cfg)), `{"igmp_snooping":true}`)
		if got := h.fake.stored("upnp_lan_enabled"); got != true {
			t.Errorf("stored upnp_lan_enabled = %v, want true", got)
		}
	})

	t.Run("an explicit false is sent", func(t *testing.T) {
		h := newNetworkHarness(t, doc)
		cfg := networkBaseConfig()
		cfg["upnp_lan_enabled"] = types.BoolValue(false)
		assertBodies(t, h.apply(h.config(cfg)), `{"upnp_lan_enabled":false}`)
	})

	t.Run("the configured value plans nothing", func(t *testing.T) {
		h := newNetworkHarness(t, doc)
		cfg := networkBaseConfig()
		cfg["upnp_lan_enabled"] = types.BoolValue(true)
		h.assertEqual("plan", h.state.Raw, h.plan(h.config(cfg)))
	})
}
