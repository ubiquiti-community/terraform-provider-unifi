package unifi

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/ubiquiti-community/go-unifi/unifi"
)

// The controller keeps the order it was sent, so it is not sorted here.
var testFirewallPolicyMACs = []string{"aa:bb:cc:dd:ee:02", "aa:bb:cc:dd:ee:01"}

func firewallPolicyMACList(t *testing.T, macs ...string) types.List {
	t.Helper()
	l, diags := types.ListValueFrom(context.Background(), types.StringType, macs)
	if diags.HasError() {
		t.Fatalf("list: %v", diags)
	}
	return l
}

// The controller rejects an update of a MAC policy without its list
// (api.err.EmptyFirewallPolicySourceMacs), so the list has to survive the way
// from the API through the model and back.
func TestFirewallPolicyMACsRoundTrip(t *testing.T) {
	ctx := context.Background()
	var model firewallPolicyModel
	diags := firewallPolicyToModel(ctx, &unifi.FirewallPolicy{
		Name:   "macs",
		Action: "ALLOW",
		Source: &unifi.FirewallPolicySource{
			ZoneID:             "zone-internal",
			MatchingTarget:     "MAC",
			MatchingTargetType: "SPECIFIC",
			MACs:               testFirewallPolicyMACs,
		},
		Destination: &unifi.FirewallPolicyDestination{
			ZoneID:         "zone-external",
			MatchingTarget: "ANY",
		},
	}, &model)
	if diags.HasError() {
		t.Fatalf("to model: %v", diags)
	}
	for endpoint, want := range map[string]types.List{
		"source":      firewallPolicyMACList(t, testFirewallPolicyMACs...),
		"destination": types.ListNull(types.StringType),
	} {
		obj := map[string]types.Object{
			"source": model.Source, "destination": model.Destination,
		}[endpoint]
		if got := obj.Attributes()["macs"]; !got.Equal(want) {
			t.Errorf("%s.macs = %v, want %v", endpoint, got, want)
		}
	}

	model.Description = types.StringValue("changed")
	fp, diags := modelToFirewallPolicy(ctx, model)
	if diags.HasError() {
		t.Fatalf("to API: %v", diags)
	}
	if !reflect.DeepEqual(fp.Source.MACs, testFirewallPolicyMACs) {
		t.Errorf("sent macs = %v, want %v", fp.Source.MACs, testFirewallPolicyMACs)
	}
	if len(fp.Source.ClientMACs) != 0 || fp.Source.MAC != "" {
		t.Errorf("sent client_macs = %v, mac = %q, want none", fp.Source.ClientMACs, fp.Source.MAC)
	}
}

func TestFirewallPolicyMACsValidator(t *testing.T) {
	ctx := context.Background()
	macs := firewallPolicyMACList(t, testFirewallPolicyMACs...)
	tests := []struct {
		name    string
		source  bool
		target  string
		macs    types.List
		wantErr bool
	}{
		{"MAC source with macs", true, "MAC", macs, false},
		{"MAC source with unknown macs", true, "MAC", types.ListUnknown(types.StringType), false},
		// Left to the plan, which knows whether the policy exists.
		{"MAC source without macs", true, "MAC", types.ListNull(types.StringType), false},
		{"CLIENT source with macs", true, "CLIENT", macs, true},
		{"ANY source with macs", true, "ANY", macs, true},
		{"MAC destination with macs", false, "MAC", macs, true},
		{"ANY destination without macs", false, "ANY", types.ListNull(types.StringType), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := firewallPolicyIIDEndpoint()
			m.IID = types.StringNull()
			m.MatchOppositeIID = types.BoolNull()
			m.MatchingTarget = types.StringValue(tt.target)
			m.MACs = tt.macs
			obj, diags := types.ObjectValueFrom(ctx, m.AttributeTypes(), m)
			if diags.HasError() {
				t.Fatalf("object: %v", diags)
			}
			resp := &validator.ObjectResponse{}
			firewallPolicyEndpointValidator{source: tt.source}.ValidateObject(
				ctx,
				validator.ObjectRequest{Path: path.Root("source"), ConfigValue: obj},
				resp,
			)
			if got := resp.Diagnostics.HasError(); got != tt.wantErr {
				t.Errorf("error = %v, want %v (%v)", got, tt.wantErr, resp.Diagnostics)
			}
		})
	}
}

func firewallPolicyMACsLive(t *testing.T) map[string]attr.Value {
	return map[string]attr.Value{
		"source.matching_target":      types.StringValue("MAC"),
		"source.matching_target_type": types.StringValue("SPECIFIC"),
		"source.macs":                 firewallPolicyMACList(t, testFirewallPolicyMACs...),
		"destination.matching_target": types.StringValue("ANY"),
		"destination.macs":            types.ListNull(types.StringType),
	}
}

// A MAC policy that was imported before macs existed has no macs in its
// configuration. It must not start to fail or to plan a change.
func TestFirewallPolicyMACsAdopted(t *testing.T) {
	prior, planned := adoptedPlan(t, "unifi_firewall_policy", &firewallPolicyResource{},
		nil, firewallPolicyMACsLive(t), nil)
	assertNoPlannedChanges(t, prior, planned)
}

// The list belongs to the MAC target: carried over to another one it would be
// sent with a target that does not use it.
func TestFirewallPolicyMACsDroppedOnTargetChange(t *testing.T) {
	r := &firewallPolicyResource{}
	s, prior, cfg := adoptedInputs(t, r, nil, firewallPolicyMACsLive(t),
		map[string]attr.Value{"source.matching_target": types.StringValue("ANY")})
	_, proposed, _ := adoptedInputs(t, r, nil, firewallPolicyMACsLive(t), nil)
	proposed = setAtPath(t, proposed, strings.Split("source.matching_target", "."),
		tftypes.NewValue(tftypes.String, "ANY"))
	planned := planResourceChange(t, "unifi_firewall_policy", s, prior, proposed, cfg)

	var attrs map[string]tftypes.Value
	if err := planned.As(&attrs); err != nil {
		t.Fatalf("planned as object: %v", err)
	}
	if macs := plannedObject(t, attrs["source"], "source")["macs"]; !macs.IsNull() {
		t.Errorf("source.macs planned as %v, want null", macs)
	}
}

func TestFirewallPolicyMACsRequired(t *testing.T) {
	ctx := context.Background()
	r := &firewallPolicyResource{}
	macs := firewallPolicyMACList(t, testFirewallPolicyMACs...)
	tests := []struct {
		name string
		// prior is the matching_target in state, empty for a new policy.
		prior   string
		config  map[string]attr.Value
		wantErr bool
	}{
		{"new without macs", "", map[string]attr.Value{
			"source.matching_target": types.StringValue("MAC"),
		}, true},
		{"new with macs", "", map[string]attr.Value{
			"source.matching_target": types.StringValue("MAC"), "source.macs": macs,
		}, false},
		{"new with unknown macs", "", map[string]attr.Value{
			"source.matching_target": types.StringValue("MAC"),
			"source.macs":            types.ListUnknown(types.StringType),
		}, false},
		{"switched to MAC without macs", "ANY", map[string]attr.Value{
			"source.matching_target": types.StringValue("MAC"),
		}, true},
		{"already MAC without macs", "MAC", map[string]attr.Value{
			"source.matching_target": types.StringValue("MAC"),
		}, false},
		{"new with another target", "", map[string]attr.Value{
			"source.matching_target": types.StringValue("ANY"),
		}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, prior, cfg := adoptedInputs(t, r, nil, map[string]attr.Value{
				"source.matching_target": types.StringValue(tt.prior),
			}, tt.config)
			if tt.prior == "" {
				prior = tftypes.NewValue(s.Type().TerraformType(ctx), nil)
			}
			resp := &resource.ModifyPlanResponse{}
			firewallPolicyRequireMACs(ctx, resource.ModifyPlanRequest{
				Config: tfsdk.Config{Schema: s, Raw: cfg},
				Plan:   tfsdk.Plan{Schema: s, Raw: cfg},
				State:  tfsdk.State{Schema: s, Raw: prior},
			}, resp)
			if got := resp.Diagnostics.HasError(); got != tt.wantErr {
				t.Errorf("error = %v, want %v (%v)", got, tt.wantErr, resp.Diagnostics)
			}
		})
	}
}
