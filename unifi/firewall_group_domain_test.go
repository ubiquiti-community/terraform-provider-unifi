package unifi

import (
	"context"
	"os"
	"reflect"
	"testing"

	fwresource "github.com/hashicorp/terraform-plugin-framework/resource"
	fwschema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/ubiquiti-community/go-unifi/unifi"
)

// The controller stores a domain group in the same firewall group collection
// as address and port groups, with group_type "domain-group".
func Test_firewallGroupResource_typeValidator(t *testing.T) {
	ctx := context.Background()
	resp := &fwresource.SchemaResponse{}
	(&firewallGroupResource{}).Schema(ctx, fwresource.SchemaRequest{}, resp)
	attr, ok := resp.Schema.Attributes["type"].(fwschema.StringAttribute)
	if !ok {
		t.Fatalf("type attribute is not a string attribute")
	}

	tests := []struct {
		value   string
		wantErr bool
	}{
		{"address-group", false},
		{"port-group", false},
		{"ipv6-address-group", false},
		{"domain-group", false},
		{"web-group", true},
		{"", true},
	}
	for _, tt := range tests {
		t.Run(tt.value, func(t *testing.T) {
			req := validator.StringRequest{ConfigValue: types.StringValue(tt.value)}
			var errs int
			for _, v := range attr.Validators {
				r := &validator.StringResponse{}
				v.ValidateString(ctx, req, r)
				if r.Diagnostics.HasError() {
					errs++
				}
			}
			if (errs > 0) != tt.wantErr {
				t.Errorf("type %q: got %d validator errors, wantErr=%v", tt.value, errs, tt.wantErr)
			}
		})
	}
}

func Test_firewallGroupResource_domainGroupRoundTrip(t *testing.T) {
	ctx := context.Background()
	members, _ := types.SetValueFrom(
		ctx,
		types.StringType,
		[]string{"example.com", "cdn.example.com"},
	)
	r := &firewallGroupResource{}

	api, err := r.modelToAPIFirewallGroup(ctx, &firewallGroupResourceModel{
		Name:    types.StringValue("Example domains"),
		Type:    types.StringValue("domain-group"),
		Members: members,
	})
	if err != nil {
		t.Fatalf("modelToAPIFirewallGroup: %v", err)
	}
	want := &unifi.FirewallGroup{
		Name:         "Example domains",
		GroupType:    "domain-group",
		GroupMembers: []string{"example.com", "cdn.example.com"},
	}
	if !reflect.DeepEqual(api, want) {
		t.Errorf("got %+v, want %+v", api, want)
	}
}

// testAccFirewallGroupDomainPreCheck skips the test on controllers that do not
// know domain groups (the dockerized demo controller, Network 10.0.x, rejects
// group_type "domain-group"). It probes by creating and deleting one.
func testAccFirewallGroupDomainPreCheck(t *testing.T) {
	t.Helper()
	ctx := context.Background()
	client, err := unifi.New(ctx, &unifi.Config{
		BaseURL:       os.Getenv("UNIFI_API"),
		Username:      os.Getenv("UNIFI_USERNAME"),
		Password:      os.Getenv("UNIFI_PASSWORD"),
		AllowInsecure: true,
	})
	if err != nil {
		t.Skipf("cannot probe domain group support: %s", err)
	}
	probe, err := client.CreateFirewallGroup(ctx, "default", &unifi.FirewallGroup{
		Name:         acctest.RandomWithPrefix("tfacc-domain-probe"),
		GroupType:    "domain-group",
		GroupMembers: []string{"example.com"},
	})
	if err != nil {
		t.Skipf("domain groups not supported by this controller: %s", err)
	}
	_ = client.DeleteFirewallGroup(ctx, "default", probe.ID)
}

func TestAccFirewallGroupFramework_domainGroup(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			preCheck(t)
			testAccFirewallGroupDomainPreCheck(t)
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: testAccFirewallGroupFrameworkConfig_domainGroup(
					`"example.com", "cdn.example.com"`,
				),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrSet("unifi_firewall_group.test", "id"),
					resource.TestCheckResourceAttr(
						"unifi_firewall_group.test",
						"type",
						"domain-group",
					),
					resource.TestCheckResourceAttr("unifi_firewall_group.test", "members.#", "2"),
					resource.TestCheckTypeSetElemAttr(
						"unifi_firewall_group.test",
						"members.*",
						"example.com",
					),
				),
			},
			{
				// Update the members in place: the id must not change.
				Config: testAccFirewallGroupFrameworkConfig_domainGroup(
					`"example.com", "updates.example.org", "ota.example.net"`,
				),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("unifi_firewall_group.test", "members.#", "3"),
					resource.TestCheckTypeSetElemAttr(
						"unifi_firewall_group.test",
						"members.*",
						"ota.example.net",
					),
				),
			},
			{
				ResourceName:      "unifi_firewall_group.test",
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

func testAccFirewallGroupFrameworkConfig_domainGroup(members string) string {
	return `
resource "unifi_firewall_group" "test" {
	name    = "Test Domain Group"
	type    = "domain-group"
	members = [` + members + `]
}
`
}
