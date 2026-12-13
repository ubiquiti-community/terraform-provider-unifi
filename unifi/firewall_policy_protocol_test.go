package unifi

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// TestFirewallPolicyProtocolValidator guards #818: the UniFi UI's Custom
// protocol list stores IGMP policies as protocol "igmp", and importing one
// failed at plan time with "Attribute protocol value must be one of".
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
