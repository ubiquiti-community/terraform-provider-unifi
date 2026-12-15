package unifi

import (
	"fmt"
	"os"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestAccFirewallPolicyOrdering_basic(t *testing.T) {
	if os.Getenv("UNIFI_SKIP_CONTAINER") == "" || os.Getenv("UNIFI_API_KEY") == "" {
		t.Skip(
			"firewall policy ordering requires a real zone-based firewall controller and the " +
				"Integration API; set UNIFI_SKIP_CONTAINER and UNIFI_API_KEY to run",
		)
	}

	name := acctest.RandomWithPrefix("tf-acc-firewall-ordering")
	const resourceName = "unifi_firewall_policy_ordering.test"

	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			preCheck(t)
			testAccFirewallZonePreCheck(t)
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccFirewallPolicyCheckDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccFirewallPolicyOrderingConfig(name, "second", "first"),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrPair(
						resourceName, "before_system_defined.0",
						"unifi_firewall_policy.second", "id",
					),
					resource.TestCheckResourceAttrPair(
						resourceName, "after_system_defined.0",
						"unifi_firewall_policy.first", "id",
					),
				),
			},
			{
				Config: testAccFirewallPolicyOrderingConfig(name, "first", "second"),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrPair(
						resourceName, "before_system_defined.0",
						"unifi_firewall_policy.first", "id",
					),
					resource.TestCheckResourceAttrPair(
						resourceName, "after_system_defined.0",
						"unifi_firewall_policy.second", "id",
					),
				),
			},
			{
				Config:   testAccFirewallPolicyOrderingConfig(name, "first", "second"),
				PlanOnly: true,
			},
			{
				ResourceName:      resourceName,
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

func testAccFirewallPolicyOrderingConfig(name, before, after string) string {
	return fmt.Sprintf(`
resource "unifi_firewall_zone" "source" {
  name        = %[1]q
  network_ids = []
}

resource "unifi_firewall_zone" "destination" {
  name        = "%[1]s-destination"
  network_ids = []
}

resource "unifi_firewall_policy" "first" {
  name     = "%[1]s-first"
  action   = "BLOCK"
  protocol = "tcp"
  enabled  = false

  source = {
    zone_id         = unifi_firewall_zone.source.id
    matching_target = "ANY"
  }

  destination = {
    zone_id            = unifi_firewall_zone.destination.id
    matching_target    = "ANY"
    port               = "65534"
    port_matching_type = "SPECIFIC"
  }
}

resource "unifi_firewall_policy" "second" {
  name     = "%[1]s-second"
  action   = "BLOCK"
  protocol = "tcp"
  enabled  = false

  source = {
    zone_id         = unifi_firewall_zone.source.id
    matching_target = "ANY"
  }

  destination = {
    zone_id            = unifi_firewall_zone.destination.id
    matching_target    = "ANY"
    port               = "65535"
    port_matching_type = "SPECIFIC"
  }
}

resource "unifi_firewall_policy_ordering" "test" {
  source_firewall_zone_id      = unifi_firewall_zone.source.id
  destination_firewall_zone_id = unifi_firewall_zone.destination.id
  before_system_defined        = [unifi_firewall_policy.%[2]s.id]
  after_system_defined         = [unifi_firewall_policy.%[3]s.id]
}
`, name, before, after)
}
