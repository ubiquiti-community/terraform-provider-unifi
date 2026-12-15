package unifi

import (
	"context"
	"strings"
	"testing"

	fwresource "github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// coreProposed builds the proposed new state as Terraform core does: a
// section the configuration leaves out keeps its prior value only when the
// schema computes it, and is proposed null otherwise.
func coreProposed(t *testing.T, s schema.Schema, prior, config tftypes.Value) tftypes.Value {
	t.Helper()
	var p, c map[string]tftypes.Value
	if err := prior.As(&p); err != nil {
		t.Fatalf("prior as object: %v", err)
	}
	if err := config.As(&c); err != nil {
		t.Fatalf("config as object: %v", err)
	}
	out := make(map[string]tftypes.Value, len(c))
	for name, cv := range c {
		a, isAttr := s.Attributes[name]
		switch {
		case !cv.IsNull():
			out[name] = proposedFromConfig(p[name], cv)
		case isAttr && a.IsComputed():
			out[name] = p[name]
		default:
			out[name] = cv
		}
	}
	return tftypes.NewValue(config.Type(), out)
}

// mdns, radio_ai and etherlighting are read on import like the other
// sections, on Network 11 too, where the mdns setting mirrors the network
// selection kept in the global network settings. A configuration that repeats
// the imported values plans no change. One that leaves them out plans no
// change either, and an update of another section does not write them.
func TestSettingImportReadsMdnsRadioAiEtherlighting(t *testing.T) {
	ctx := context.Background()
	sections := []string{"mdns", "radio_ai", "etherlighting"}

	for name, global := range map[string]func() *fakeGlobalNetwork{
		"before Network 11":         nil,
		"Network 11, some networks": func() *fakeGlobalNetwork { return network11Global("some", "net-a", "net-b") },
		"Network 11, all networks":  func() *fakeGlobalNetwork { return network11Global("all", "net-a") },
	} {
		t.Run(name, func(t *testing.T) {
			stored := append(storedRadioAi(), map[string]any{
				"key": "ether_lighting",
				"network_overrides": []any{
					map[string]any{"key": "net-a", "raw_color_hex": "00ff00"},
				},
				"speed_overrides": []any{
					map[string]any{"key": "GbE", "raw_color_hex": "0000ff"},
				},
			}, map[string]any{
				"key": "ntp", "ntp_server_1": "time.example.com", "ntp_server_2": "",
				"ntp_server_3": "", "ntp_server_4": "", "setting_preference": "manual",
			})
			var network11 []*fakeGlobalNetwork
			if global == nil {
				stored = append(stored, storedMdns()...)
			} else {
				stored = append(stored, network11StoredMdns()...)
				network11 = append(network11, global())
			}
			r, puts := newSettingsFakeController(t, stored, network11...)
			s := resourceSchema(t, r)

			imp := importSettings(ctx, t, r, false)
			if imp.Diagnostics.HasError() {
				t.Fatalf("ImportState: %v", imp.Diagnostics)
			}
			prior := imp.State.Raw
			var priorAttrs map[string]tftypes.Value
			if err := prior.As(&priorAttrs); err != nil {
				t.Fatalf("prior as object: %v", err)
			}
			for _, section := range sections {
				if v := priorAttrs[section]; !v.IsKnown() || v.IsNull() {
					t.Errorf("%s imported as %v, want the controller's setting", section, v)
				}
			}
			if t.Failed() {
				return
			}
			if global != nil {
				want := network11[0].Stored["mdns_enabled_for"]
				got := plannedObject(t, priorAttrs["mdns"], "mdns")["enabled_for"]
				if !got.Equal(tftypes.NewValue(tftypes.String, want)) {
					t.Errorf("mdns.enabled_for imported as %v, want %v", got, want)
				}
			}

			config := func(set map[string]tftypes.Value) tftypes.Value {
				attrs := make(map[string]tftypes.Value, len(priorAttrs))
				for k, v := range priorAttrs {
					attrs[k] = tftypes.NewValue(v.Type(), nil)
					if sv, ok := set[k]; ok {
						attrs[k] = sv
					}
				}
				return tftypes.NewValue(prior.Type(), attrs)
			}

			// A configuration repeating the imported values plans no change.
			mirror := config(map[string]tftypes.Value{
				"mdns":          priorAttrs["mdns"],
				"radio_ai":      priorAttrs["radio_ai"],
				"etherlighting": priorAttrs["etherlighting"],
			})
			planned := planResourceChange(t, "unifi_setting", s, prior,
				coreProposed(t, s, prior, mirror), mirror)
			if diffs, err := prior.Diff(planned); err != nil || len(diffs) != 0 {
				t.Errorf(
					"a configuration repeating the import planned changes: %v (%v)",
					diffs,
					err,
				)
			}

			// A configuration that leaves them out and changes ntp plans them
			// unchanged, and the update writes ntp alone.
			other := config(map[string]tftypes.Value{
				"ntp": setLeaf(t, priorAttrs["ntp"],
					tftypes.NewValue(tftypes.String, "time2.example.com"), "ntp_server_2"),
			})
			planned = planResourceChange(t, "unifi_setting", s, prior,
				coreProposed(t, s, prior, other), other)
			plannedAttrs := plannedObject(t, planned, "planned")
			for _, section := range sections {
				if !plannedAttrs[section].Equal(priorAttrs[section]) {
					t.Errorf("omitted %s planned %v, want the imported %v",
						section, plannedAttrs[section], priorAttrs[section])
				}
			}

			upd := &fwresource.UpdateResponse{State: imp.State, Identity: imp.Identity}
			r.Update(ctx, fwresource.UpdateRequest{
				State:    imp.State,
				Plan:     tfsdk.Plan{Raw: planned, Schema: s},
				Config:   tfsdk.Config{Raw: other, Schema: s},
				Identity: imp.Identity,
			}, upd)
			if upd.Diagnostics.HasError() {
				t.Fatalf("Update: %v", upd.Diagnostics)
			}
			written := puts()
			if _, ok := written["ntp"]; !ok || len(written) != 1 {
				t.Errorf("update wrote %v, want only the configured ntp", written)
			}
			if global != nil && len(network11[0].Puts) != 0 {
				t.Errorf("update wrote the global network settings: %v", network11[0].Puts)
			}
			if bad := inconsistentLeaves(planned, upd.State.Raw, "", nil); len(bad) != 0 {
				t.Errorf(
					"Update returned a value other than the plan:\n%s",
					strings.Join(bad, "\n"),
				)
			}

			// Even a plan whose omitted sections differ from state writes none
			// of them: only configured sections are written.
			changed := setLeaf(
				t,
				planned,
				tftypes.NewValue(tftypes.String, "custom"),
				"mdns",
				"mode",
			)
			changed = setLeaf(t, changed, tftypes.NewValue(tftypes.String, "0 5 * * *"),
				"radio_ai", "cron_expr")
			r.Update(ctx, fwresource.UpdateRequest{
				State:    upd.State,
				Plan:     tfsdk.Plan{Raw: changed, Schema: s},
				Config:   tfsdk.Config{Raw: other, Schema: s},
				Identity: upd.Identity,
			}, &fwresource.UpdateResponse{State: upd.State, Identity: upd.Identity})
			if written := puts(); len(written) != 0 {
				t.Errorf("update of unconfigured sections wrote %v, want nothing", written)
			}
		})
	}
}
