package unifi

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/ubiquiti-community/go-unifi/unifi"
)

const testWebGroupID = "6a1f2c3d4e5f60718293a4b5"

func webGroupEndpointModel() firewallPolicyEndpointModel {
	return firewallPolicyEndpointModel{
		ZoneID:             types.StringValue("z-external"),
		MatchingTarget:     types.StringValue("WEB"),
		MatchingTargetType: types.StringNull(),
		NetworkIDs:         types.ListNull(types.StringType),
		ClientMACs:         types.ListNull(types.StringType),
		IPs:                types.ListNull(types.StringType),
		WebDomains:         types.ListNull(types.StringType),
		AppIDs:             types.SetNull(types.Int64Type),
		AppCategoryIDs:     types.SetNull(types.Int64Type),
		Regions:            types.ListNull(types.StringType),
		Port:               types.StringNull(),
		PortGroupID:        types.StringNull(),
		IPGroupID:          types.StringNull(),
		WebGroupID:         types.StringValue(testWebGroupID),
		PortMatchingType:   types.StringValue("ANY"),
	}
}

func Test_firewallPolicyMatchingTargetType_webGroup(t *testing.T) {
	tests := []struct {
		name    string
		target  string
		current string
		ipGroup string
		webGrp  string
		want    string
	}{
		{"web group on empty type derives OBJECT", "WEB", "", "", testWebGroupID, "OBJECT"},
		{"web group overrides stale SPECIFIC", "WEB", "SPECIFIC", "", testWebGroupID, "OBJECT"},
		{"web group overrides stale ANY", "WEB", "ANY", "", testWebGroupID, "OBJECT"},
		{"controller OBJECT is kept", "WEB", "OBJECT", "", testWebGroupID, "OBJECT"},
		{"literal domains still derive SPECIFIC", "WEB", "", "", "", "SPECIFIC"},
		{"ip group still derives OBJECT", "IP", "", "grp", "", "OBJECT"},
		{"no target and no group is left alone", "ANY", "", "", "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := firewallPolicyMatchingTargetType(tt.target, tt.current, tt.ipGroup, tt.webGrp)
			if got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func Test_firewallPolicy_webGroupID_modelToAPI(t *testing.T) {
	ctx := context.Background()

	t.Run("destination", func(t *testing.T) {
		diags := &diag.Diagnostics{}
		got := endpointModelToDestination(ctx, webGroupEndpointModel(), diags)
		if diags.HasError() {
			t.Fatalf("unexpected diagnostics: %v", diags)
		}
		if got.WebGroupID != testWebGroupID {
			t.Errorf("WebGroupID = %q, want %q", got.WebGroupID, testWebGroupID)
		}
		if got.MatchingTargetType != "OBJECT" {
			t.Errorf("MatchingTargetType = %q, want OBJECT", got.MatchingTargetType)
		}
	})

	t.Run("source", func(t *testing.T) {
		diags := &diag.Diagnostics{}
		got := endpointModelToSource(ctx, webGroupEndpointModel(), diags)
		if diags.HasError() {
			t.Fatalf("unexpected diagnostics: %v", diags)
		}
		if got.WebGroupID != testWebGroupID {
			t.Errorf("WebGroupID = %q, want %q", got.WebGroupID, testWebGroupID)
		}
		if got.MatchingTargetType != "OBJECT" {
			t.Errorf("MatchingTargetType = %q, want OBJECT", got.MatchingTargetType)
		}
	})
}

func Test_firewallPolicy_webGroupID_apiToModel(t *testing.T) {
	ctx := context.Background()

	t.Run("destination", func(t *testing.T) {
		diags := &diag.Diagnostics{}
		got := apiDestinationToEndpointModel(ctx, &unifi.FirewallPolicyDestination{
			ZoneID:             "z-external",
			MatchingTarget:     "WEB",
			MatchingTargetType: "OBJECT",
			WebGroupID:         testWebGroupID,
		}, diags)
		if diags.HasError() {
			t.Fatalf("unexpected diagnostics: %v", diags)
		}
		if got.WebGroupID.ValueString() != testWebGroupID {
			t.Errorf("WebGroupID = %q, want %q", got.WebGroupID.ValueString(), testWebGroupID)
		}
	})

	t.Run("source", func(t *testing.T) {
		diags := &diag.Diagnostics{}
		got := apiSourceToEndpointModel(ctx, &unifi.FirewallPolicySource{
			ZoneID:             "z-external",
			MatchingTarget:     "WEB",
			MatchingTargetType: "OBJECT",
			WebGroupID:         testWebGroupID,
		}, diags)
		if diags.HasError() {
			t.Fatalf("unexpected diagnostics: %v", diags)
		}
		if got.WebGroupID.ValueString() != testWebGroupID {
			t.Errorf("WebGroupID = %q, want %q", got.WebGroupID.ValueString(), testWebGroupID)
		}
	})

	t.Run("unset reads back as an empty string, not null", func(t *testing.T) {
		diags := &diag.Diagnostics{}
		got := apiDestinationToEndpointModel(ctx, &unifi.FirewallPolicyDestination{
			ZoneID:         "z1",
			MatchingTarget: "ANY",
		}, diags)
		if got.WebGroupID.IsNull() || got.WebGroupID.ValueString() != "" {
			t.Errorf("WebGroupID = %v, want empty string", got.WebGroupID)
		}
	})
}
