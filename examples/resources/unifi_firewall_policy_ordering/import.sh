# The ordering of a zone pair can be imported using the source and destination zone IDs.
terraform import unifi_firewall_policy_ordering.lan_to_dmz 6512a1f04ee8cb0f1f4a0001:6512a1f04ee8cb0f1f4a0002

# For a non-default site, prefix the ID with the site name and a colon.
terraform import unifi_firewall_policy_ordering.lan_to_dmz default:6512a1f04ee8cb0f1f4a0001:6512a1f04ee8cb0f1f4a0002
