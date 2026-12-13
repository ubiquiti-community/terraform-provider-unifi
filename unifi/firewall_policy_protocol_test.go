package unifi

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/ubiquiti-community/go-unifi/unifi"
)

// TestFirewallPolicyProtocolValidator: the UniFi UI's Custom protocol list
// stores IGMP policies as protocol "igmp", and importing one failed at plan
// time with "Attribute protocol value must be one of".
func TestFirewallPolicyProtocolValidator(t *testing.T) {
	ctx := context.Background()
	var resp resource.SchemaResponse
	(&firewallPolicyResource{}).Schema(ctx, resource.SchemaRequest{}, &resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("schema diagnostics: %v", resp.Diagnostics)
	}
	protocol, ok := resp.Schema.Attributes["protocol"].(schema.StringAttribute)
	if !ok {
		t.Fatalf("protocol is not a string attribute")
	}

	for value, accepted := range map[string]bool{
		"all": true, "tcp": true, "udp": true, "tcp_udp": true,
		"icmp": true, "icmpv6": true, "igmp": true, "BOGUS": false,
	} {
		r := &validator.StringResponse{}
		for _, v := range protocol.Validators {
			v.ValidateString(ctx, validator.StringRequest{
				Path:        path.Root("protocol"),
				ConfigValue: types.StringValue(value),
			}, r)
		}
		if got := !r.Diagnostics.HasError(); got != accepted {
			t.Errorf("protocol %q accepted = %v, want %v", value, got, accepted)
		}
	}
}

func TestFirewallPolicyIGMPProtocolRoundTrip(t *testing.T) {
	ctx := context.Background()
	fp := &unifi.FirewallPolicy{
		ID:       "p-igmp",
		Name:     "allow-igmp-from-iot",
		Action:   "ALLOW",
		Protocol: "igmp",
		Source: &unifi.FirewallPolicySource{
			ZoneID:           "z1",
			MatchingTarget:   "NETWORK",
			PortMatchingType: "ANY",
		},
		Destination: &unifi.FirewallPolicyDestination{
			ZoneID:           "z2",
			MatchingTarget:   "ANY",
			PortMatchingType: "ANY",
		},
	}

	var model firewallPolicyModel
	if d := firewallPolicyToModel(ctx, fp, &model); d.HasError() {
		t.Fatalf("firewallPolicyToModel: %v", d)
	}
	if model.Protocol.ValueString() != "igmp" {
		t.Errorf("read Protocol = %q, want igmp", model.Protocol.ValueString())
	}
	out, d := modelToFirewallPolicy(ctx, model)
	if d.HasError() {
		t.Fatalf("modelToFirewallPolicy: %v", d)
	}
	if out.Protocol != "igmp" {
		t.Errorf("PUT Protocol = %q, want igmp", out.Protocol)
	}
}
