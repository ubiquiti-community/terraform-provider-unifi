# Order the user-defined policies of the LAN -> DMZ zone pair (see the
# unifi_firewall_policy example). Every user-defined policy of the pair must be
# listed, in one of the two lists. Requires provider `api_key` authentication.
resource "unifi_firewall_policy_ordering" "lan_to_dmz" {
  source_firewall_zone_id      = unifi_firewall_zone.lan.id
  destination_firewall_zone_id = unifi_firewall_zone.dmz.id

  # Evaluated first, in this order, before the system-defined policies.
  before_system_defined = [
    unifi_firewall_policy.lan_dmz_ping.id,
    unifi_firewall_policy.lan_to_dmz_https.id,
  ]

  # Evaluated after the system-defined policies.
  after_system_defined = []
}
