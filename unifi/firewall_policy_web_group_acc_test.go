package unifi

import (
	"fmt"
	"os"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

// A policy that matches a domain group on its destination. The controller
// accepts WEB matching only on the External zone, so the test looks that zone
// up. Updating such a policy used to fail with
// api.err.MissingFirewallDestinationWebGroupId because the id was dropped.
func TestAccFirewallPolicy_webGroup(t *testing.T) {
	if os.Getenv("UNIFI_SKIP_CONTAINER") == "" {
		t.Skip(
			"firewall policies need a real zone-based firewall controller; " +
				"set UNIFI_SKIP_CONTAINER to run",
		)
	}

	name := acctest.RandomWithPrefix("tfacc-web-group")
	const (
		policy = "unifi_firewall_policy.test"
		group  = "unifi_firewall_group.test"
	)

	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			preCheck(t)
			testAccFirewallZonePreCheck(t)
			testAccFirewallGroupDomainPreCheck(t)
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccFirewallPolicyCheckDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccFirewallPolicyWebGroupConfig(
					name, "before", `"example.com", "cdn.example.com"`,
				),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrPair(
						policy, "destination.web_group_id", group, "id",
					),
					resource.TestCheckResourceAttr(policy, "destination.matching_target", "WEB"),
					resource.TestCheckResourceAttr(
						policy, "destination.matching_target_type", "OBJECT",
					),
				),
			},
			{
				// Change the policy and the group in place: the id must
				// survive the read-modify-write.
				Config: testAccFirewallPolicyWebGroupConfig(
					name, "after", `"example.com", "updates.example.org"`,
				),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(policy, "description", "after"),
					resource.TestCheckResourceAttrPair(
						policy, "destination.web_group_id", group, "id",
					),
				),
			},
			{
				// Away from the group to literal domains, and back: the
				// value being left must not be sent with the new one.
				Config: testAccFirewallPolicyWebTargetConfig(
					name, "after", `"example.com"`, "WEB",
					`web_domains = ["example.net"]`,
				),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(policy, "destination.web_domains.#", "1"),
					resource.TestCheckResourceAttr(policy, "destination.web_group_id", ""),
					resource.TestCheckResourceAttr(
						policy, "destination.matching_target_type", "SPECIFIC",
					),
				),
			},
			{
				Config: testAccFirewallPolicyWebGroupConfig(name, "after", `"example.com"`),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrPair(
						policy, "destination.web_group_id", group, "id",
					),
					resource.TestCheckResourceAttr(
						policy, "destination.matching_target_type", "OBJECT",
					),
				),
			},
			{
				// Leaving WEB altogether drops the group.
				Config: testAccFirewallPolicyWebTargetConfig(
					name, "after", `"example.com"`, "ANY", "",
				),
				Check: resource.TestCheckResourceAttr(policy, "destination.web_group_id", ""),
			},
			{
				Config: testAccFirewallPolicyWebGroupConfig(name, "after", `"example.com"`),
			},
			{
				ResourceName:      policy,
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

func testAccFirewallPolicyWebGroupConfig(name, description, members string) string {
	return testAccFirewallPolicyWebTargetConfig(
		name, description, members, "WEB",
		"web_group_id = unifi_firewall_group.test.id",
	)
}

func testAccFirewallPolicyWebTargetConfig(
	name, description, members, target, value string,
) string {
	return fmt.Sprintf(`
data "unifi_firewall_zone" "internal" {
  name = "Internal"
}

data "unifi_firewall_zone" "external" {
  name = "External"
}

resource "unifi_firewall_group" "test" {
  name    = %[1]q
  type    = "domain-group"
  members = [%[3]s]
}

resource "unifi_firewall_policy" "test" {
  name        = %[1]q
  action      = "BLOCK"
  protocol    = "all"
  description = %[2]q
  enabled     = false

  source = {
    zone_id         = data.unifi_firewall_zone.internal.id
    matching_target = "ANY"
  }

  destination = {
    zone_id         = data.unifi_firewall_zone.external.id
    matching_target = %[4]q
    %[5]s
  }
}
`, name, description, members, target, value)
}
