package unifi

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// validateFirewallPolicyICMPType rejects an ICMP type on a protocol it does not
// apply to: a non-ANY icmp.typename needs protocol icmp, a non-ANY
// icmp.v6_typename icmpv6. UniFi Network 11.1.61 stores either type on any
// protocol (tcp, all, the other ICMP version) without an error.
func validateFirewallPolicyICMPType(
	ctx context.Context,
	req resource.ValidateConfigRequest,
	resp *resource.ValidateConfigResponse,
) {
	var protocol types.String
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("protocol"), &protocol)...)
	if protocol.IsUnknown() {
		return
	}
	for _, c := range []struct{ attr, want string }{
		{"typename", "icmp"},
		{"v6_typename", "icmpv6"},
	} {
		attr, want := c.attr, c.want
		p := path.Root("icmp").AtName(attr)
		var typename types.String
		resp.Diagnostics.Append(req.Config.GetAttribute(ctx, p, &typename)...)
		if typename.IsNull() || typename.IsUnknown() || typename.ValueString() == "ANY" ||
			protocol.ValueString() == want {
			continue
		}
		resp.Diagnostics.AddAttributeError(
			p,
			"ICMP type not supported for this protocol",
			fmt.Sprintf(
				"icmp.%s = %q only applies with protocol = %q, got %q. Set protocol = %q, "+
					"or remove icmp.%s or set it to \"ANY\".",
				attr, typename.ValueString(), want, protocol.ValueString(), want, attr,
			),
		)
	}
}
