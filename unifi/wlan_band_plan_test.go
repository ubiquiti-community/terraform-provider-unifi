package unifi

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// TestPlanWLANBandFollowsWLANBands covers #841: with wlan_band unset in the
// configuration, a change to wlan_bands must re-plan wlan_band to the value
// the update derives (or unknown), not carry the prior value into a plan the
// apply then contradicts.
func TestPlanWLANBandFollowsWLANBands(t *testing.T) {
	bandsType := tftypes.Set{ElementType: tftypes.String}
	unknownBands := tftypes.NewValue(bandsType, tftypes.UnknownValue)
	nullBands := tftypes.NewValue(bandsType, nil)
	bandSet := func(bands ...string) tftypes.Value {
		vals := make([]tftypes.Value, len(bands))
		for i, b := range bands {
			vals[i] = tftypes.NewValue(tftypes.String, b)
		}
		return tftypes.NewValue(bandsType, vals)
	}
	str := func(s string) tftypes.Value { return tftypes.NewValue(tftypes.String, s) }
	nullStr := tftypes.NewValue(tftypes.String, nil)
	unknownStr := tftypes.NewValue(tftypes.String, tftypes.UnknownValue)

	cases := []struct {
		name        string
		priorBand   string
		priorBands  []string
		configBands tftypes.Value
		configBand  tftypes.Value
		want        tftypes.Value
	}{
		{"5g to 2g+5g", "5g", []string{"5g"}, bandSet("2g", "5g"), nullStr, str("both")},
		{"2g+5g to 5g", "both", []string{"2g", "5g"}, bandSet("5g"), nullStr, str("5g")},
		{"2g+5g to 2g", "both", []string{"2g", "5g"}, bandSet("2g"), nullStr, str("2g")},
		{"unchanged bands", "5g", []string{"5g"}, bandSet("5g"), nullStr, str("5g")},
		{"unchanged keeps prior", "both", []string{"5g"}, bandSet("5g"), nullStr, str("both")},
		{"bands omitted", "5g", []string{"5g"}, nullBands, nullStr, str("5g")},
		{"unknown bands", "5g", []string{"5g"}, unknownBands, nullStr, unknownStr},
		{"6g only", "5g", []string{"5g"}, bandSet("6g"), nullStr, unknownStr},
		{"5g to 5g+6g", "5g", []string{"5g"}, bandSet("5g", "6g"), nullStr, str("5g")},
		{"configured band", "5g", []string{"5g"}, bandSet("2g", "5g"), str("2g"), str("2g")},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			r := &wlanFrameworkResource{}
			var schemaResp resource.SchemaResponse
			r.Schema(ctx, resource.SchemaRequest{}, &schemaResp)
			if schemaResp.Diagnostics.HasError() {
				t.Fatalf("schema: %v", schemaResp.Diagnostics)
			}
			s := schemaResp.Schema

			priorBands := make([]attr.Value, len(tc.priorBands))
			for i, b := range tc.priorBands {
				priorBands[i] = types.StringValue(b)
			}
			f := planFixture{ctx: ctx, t: t, overrides: map[string]attr.Value{
				"wlan_band":  types.StringValue(tc.priorBand),
				"wlan_bands": types.SetValueMust(types.StringType, priorBands),
			}}
			prior, config := f.object(s, "")

			with := func(obj tftypes.Value, vals map[string]tftypes.Value) tftypes.Value {
				var src map[string]tftypes.Value
				if err := obj.As(&src); err != nil {
					t.Fatalf("as object: %v", err)
				}
				// As shares the object's map; copy it so prior stays intact.
				attrs := make(map[string]tftypes.Value, len(src))
				for k, v := range src {
					attrs[k] = v
				}
				for k, v := range vals {
					attrs[k] = v
				}
				return tftypes.NewValue(obj.Type(), attrs)
			}
			config = with(config, map[string]tftypes.Value{
				"wlan_band":  tc.configBand,
				"wlan_bands": tc.configBands,
			})
			// Terraform core proposes the configured value, or the prior one
			// for a null Optional+Computed attribute.
			proposed := map[string]tftypes.Value{}
			if !tc.configBand.IsNull() {
				proposed["wlan_band"] = tc.configBand
			}
			if !tc.configBands.IsNull() {
				proposed["wlan_bands"] = tc.configBands
			}
			planned := planResourceChange(t, "unifi_wlan", s, prior, with(prior, proposed), config)

			var attrs map[string]tftypes.Value
			if err := planned.As(&attrs); err != nil {
				t.Fatalf("as object: %v", err)
			}
			if got := attrs["wlan_band"]; !got.Equal(tc.want) {
				t.Errorf("wlan_band planned as %v, want %v", got, tc.want)
			}
		})
	}
}

func TestWLANBandFromBands(t *testing.T) {
	cases := []struct {
		bands []string
		want  string
	}{
		{nil, ""},
		{[]string{"2g", "5g"}, "both"},
		{[]string{"5g", "2g", "6g"}, "both"},
		{[]string{"2g"}, "2g"},
		{[]string{"5g"}, "5g"},
		{[]string{"2g", "6g"}, "2g"},
		{[]string{"6g"}, ""},
	}
	for _, tc := range cases {
		if got := wlanBandFromBands(tc.bands); got != tc.want {
			t.Errorf("wlanBandFromBands(%v) = %q, want %q", tc.bands, got, tc.want)
		}
	}
}
