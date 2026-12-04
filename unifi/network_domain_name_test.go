package unifi

import (
	"fmt"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/ubiquiti-community/terraform-provider-unifi/unifi/validators"
)

// A network created without a domain name is stored with domain_name "".
// Import reads it as null: generated configuration writes the imported value,
// and domain_name rejects "".
func TestNetworkImportDomainName(t *testing.T) {
	for _, tc := range []struct {
		stored string
		want   types.String
	}{
		{"", types.StringNull()},
		{"example.internal", types.StringValue("example.internal")},
	} {
		t.Run(fmt.Sprintf("stored %q", tc.stored), func(t *testing.T) {
			doc := strings.Replace(networkTestDocument, `"domain_name": "localdomain"`,
				`"domain_name": "`+tc.stored+`"`, 1)
			h := newNetworkHarness(t, doc)

			var got types.String
			h.state.GetAttribute(h.ctx, path.Root("domain_name"), &got)
			if !got.Equal(tc.want) {
				t.Fatalf("domain_name = %v, want %v", got, tc.want)
			}

			resp := &validator.StringResponse{}
			validators.DomainNameValidator().ValidateString(h.ctx,
				validator.StringRequest{Path: path.Root("domain_name"), ConfigValue: got}, resp)
			if resp.Diagnostics.HasError() {
				t.Errorf("imported domain_name fails validation: %s", diagDetails(resp.Diagnostics))
			}

			cfg := networkBaseConfig()
			cfg["domain_name"] = got
			h.assertEqual("plan after import", h.state.Raw, h.plan(h.config(cfg)))
		})
	}

	t.Run("an update leaves the empty domain name alone", func(t *testing.T) {
		doc := strings.Replace(networkTestDocument, `"domain_name": "localdomain"`,
			`"domain_name": ""`, 1)
		h := newNetworkHarness(t, doc)
		cfg := networkBaseConfig()
		cfg["igmp_snooping"] = types.BoolValue(true)
		assertBodies(t, h.apply(h.config(cfg)), `{"igmp_snooping":true}`)
	})

	// domain_name is Computed and keeps its prior value when unset, so
	// removing it from the configuration sends nothing and the controller
	// keeps the domain.
	t.Run("removing a configured domain name sends nothing", func(t *testing.T) {
		h := newNetworkHarness(t, networkTestDocument)
		cfg := networkBaseConfig()
		cfg["igmp_snooping"] = types.BoolValue(true)
		assertBodies(t, h.apply(h.config(cfg)), `{"igmp_snooping":true}`)
		if got := h.fake.stored("domain_name"); got != "localdomain" {
			t.Errorf("stored domain_name = %v, want localdomain", got)
		}
	})
}
