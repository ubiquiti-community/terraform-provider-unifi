# Changelog

All notable changes to this project will be documented in this file.

## [v0.70.2] - 2026-12-15

### 🐛 Bug Fixes

- **`unifi_port_forward` creates a new rule enabled when `enabled` is not set, and `enabled` is no longer deprecated.** Since v0.62 a rule declared without `enabled` was created disabled, so a working rule needed the deprecated attribute (#553). A new rule is now created enabled, as in the UniFi UI. An existing or imported rule still keeps the controller's value, so a rule disabled on the controller is never re-enabled by a plan that does not mention it.

## [v0.70.1] - 2026-12-03

### 🐛 Bug Fixes

- **`unifi_dns_record` adopts round-robin records after the UniFi Network 11 re-key.** Two records with the same name and type but different values were left unmatched, so the next plan created them again as duplicates. Adoption now tells them apart by value, and still matches by name and type when the value alone changed.

## [v0.70.0] - 2026-12-03

This release is mostly about UniFi Network 11. The controller re-keys existing
objects from ObjectIDs to UUIDs: sites, firewall zones and policies, AP groups,
power supervisors and DNS records are now found again instead of being dropped
from the state and recreated, and `unifi_site` and `unifi_bgp` can be imported
by UUID. Objects deleted on the controller are removed from the state on
refresh instead of failing it, and mDNS network selection works again on
Network 11. On the feature side: a new `unifi_wan_sla` resource, more of
`unifi_wan` (third and fourth DNS server, static address), the switch port
settings of the UI on `unifi_port_profile`, `unifi_device` `port_override` and
`unifi_device_port` (BPDU Guard, STP edge and uplink, EEE, flow control, QoS
profiles and more), application targets on `unifi_firewall_policy`, the local
networks of a site-to-site VPN, and firmware update channels, Teleport, Site
Magic and ad blocking in `unifi_setting`. go-unifi moves to v1.44.0.

The version jumps from v0.65.0 to v0.70.0; there is no v0.66 to v0.69.

**Upgrade notes:**

- `unifi_device`, `unifi_device_port`: `tagged_networkconf_ids` now limits the
  tagged networks as documented. Until now the controller ignored the list and
  a `custom` port tagged every network, so the first apply after upgrading
  removes the networks that are not listed from such ports. Review the plan of
  trunk ports before applying.
- `unifi_network`, `unifi_wan`, `unifi_wlan`, `unifi_vpn_client`,
  `unifi_vpn_server`: an object that no longer exists on the controller is now
  planned for creation instead of failing the refresh.
- `unifi_vpn_client`: `wireguard.peer.public_key` is no longer sensitive and
  shows in plans and outputs.
- Several new attributes were not run against a hardware gateway before the
  release: `unifi_site_to_site_vpn` `local_subnets_mode`, `unifi_wan` `static`
  and `dns.tertiary`/`dns.quaternary`, `unifi_firewall_policy`
  `app_category_ids`, and a change of the mDNS selection in `unifi_setting`.
  Check the result in the UniFi UI after the first apply that uses them.

### ✨ Features

- **`unifi_vpn_server`: `client_address` sets the "Alternate Address for Clients".** Client configurations the controller generates then use this host name or IP address as the endpoint instead of the WAN address, e.g. a DNS name for a server behind a fixed or dynamic address; it must be an IPv4 address, IPv6 address or fully qualified domain name. go-unifi already modelled the fields, but the provider rebuilds the whole network on update and always sent the override as disabled, so a value set in the UI was reset by the next change to the server. Leaving it unset keeps that behaviour (the override is off) (#702 by @jigfox)
- **`unifi_network`: new `upnp_lan_enabled`.** Manages the per-network UPnP opt-in, so UPnP can be limited to the networks that need it (for example a gaming VLAN). Read from the controller when not set (#788 by @rossmckelvie)
- **`unifi_client`: new `dev_id_override`.** Manages the device type a client is shown as (**Change Device Type** in the UI), set through the fingerprint endpoint; `0` clears it. Read from the controller when not set, and also exposed on the `unifi_client` data source (#786 by @rossmckelvie)
- **`unifi_setting`: new `ips.ad_blocking_network_ids`.** Manages ad blocking (Settings > Security > Ad Blocking): a non-empty list turns it on for exactly those networks, `[]` turns it off. Read from the controller when not set, and populated on import (#787 by @rossmckelvie)
- **`unifi_setting`: new `firmware_update` block.** Manages the release channels in Settings > Control Plane > Updates: `firmware_channel` for adopted device firmware and `controller_channel` for a self-hosted Network application. Only the configured channels are written, on top of the stored `super_fwupdate` setting. Read from the controller when not set, and populated on import.
- **`unifi_dynamic_dns`, `unifi_port_forward` and `unifi_site_to_site_vpn`: `wan3` through `wan9` are accepted as an interface.** The controller names WAN interfaces `wan` and `wan2` through `wan9` (`wan[2-9]?` in its field specs), and a gateway with three WAN ports has a `wan3`. `unifi_dynamic_dns.interface`, `unifi_port_forward.wan.interface`, `destination_ips[].interface` and `unifi_site_to_site_vpn.interface` took `wan` and `wan2` only, so an entry on the third port failed validation. They now use the pattern `unifi_vpn_server` and `unifi_vpn_client` already validated against
- **`unifi_setting`: new `teleport` and `magic_site_to_site_vpn` sections.** They manage the gateway's Teleport switch (and its client subnet) and its Site Magic switch, so turning either on in the UI shows up as drift. Only the configured keys are written; the WireGuard key pair stored next to the Site Magic switch is never sent. A controller that stores neither setting reads them as unset (from #722)
- **New `unifi_wan_sla` resource and `unifi_wan.sla_id`: manage Network 11 WAN SLA profiles.** A profile's verification servers (ICMP or DNS) and their packet loss, latency and jitter thresholds decide whether a WAN is usable; an unusable WAN is taken out of load balancing or failover. (#752, from go-unifi#132 by @mmrk)
- **`unifi_port_profile`: BPDU Guard, STP edge and uplink, multicast router mode, EEE, flow control, link debounce, stable port, PTP and QoS profiles.** New attributes, each taken from the controller when not set:
  - `stp_bpdu_guard_enabled`, `stp_edge_state`, `stp_uplink`
  - `multicast_router_mode` (with the existing `multicast_router_networkconf_ids`)
  - `eee_enabled`, `flow_control_enabled`, `stable_port_enabled`, `precision_time_protocol_enabled`
  - `link_debounce = { auto, delay }`
  - `qos_profile = { mode, policies }`: the Pro AV presets, or `custom` with match/mark policies; `qos_profile = {}` removes it
(#755, builds on #746, by @mmrk)
- **`unifi_device` `port_override` and `unifi_device_port`: the same port settings.** `stp_bpdu_guard_enabled`, `stp_uplink`, `multicast_router_mode`, `eee_enabled`, `link_debounce`, `stable_port_enabled`, `precision_time_protocol_enabled` and `qos_profile` (which also takes `smpte_st2110`), each only managed when set: a port that leaves one out keeps the controller's value. They were carried from the controller before but could not be set (#756, builds on #755, by @mmrk)
- **`unifi_site_to_site_vpn`: choose which local networks the tunnel exposes.** New `local_subnets_mode` (`all`, `selected_networks`, `custom`), `local_network_ids` and `local_subnets` map the controller's `local_vpn_subnets_mode`, `local_vpn_networkconf_ids` and `local_vpn_subnets`. An adopted tunnel keeps the selection stored on the controller when the attributes are not set. A controller that does not return the mode after a write of `selected_networks` or `custom` gets a warning, since the tunnel may then still expose every local network (#784 and #792, from #757 by @tooming)
- **`unifi_client`: new `fixed_ip_network_id` attribute for the network of the fixed IP reservation.** The controller stores a `network_id` on the client next to `use_fixedip` and `fixed_ip`, separate from `virtual_network_override_id`, which is what `unifi_client.network_id` maps to. The new attribute is optional and computed, sent only when set, and also exposed by the `unifi_client` data source. The controller API omits an empty value, so once set the ID can be changed but not cleared (#773, from #720 by @broots144)
- **`unifi_firewall_policy`: match a destination by DPI application or application category.** `destination.matching_target` accepts `APP` and `APP_CATEGORY`, with the new `app_ids` and `app_category_ids` sets of numbers (the same attributes as `unifi_qos_rule`). They are destination only, required with their own target and rejected with any other, and read back as null when unset. The `APP` shape comes from a policy created in the UI; the `APP_CATEGORY` shape is assumed by analogy with QoS rules and has not been captured from the controller (#785, from #714 by @skylerwshaw)
- **`unifi_wan`: `dns.tertiary` and `dns.quaternary` set the third and fourth IPv4 DNS server.** Both are optional and read from the controller when not set, so an existing WAN plans no change; set one to `""` to clear it. They are sent with the other DNS servers when any of them changes (#790, from #768 by @Josh-Archer)
- **`unifi_wan`: new `static` object (`ip`, `netmask`, `gateway`) sets the address of a `static` WAN.** All three are IPv4 addresses, optional and read from the controller when not set, so an existing static WAN plans no change. The three are sent together when one of them changes (#791, from #721 by @broots144)

### 🐛 Bug Fixes

- **`unifi_setting`: an omitted `global_switch` no longer plans an update on every run.** A controller that never stored `acl_device_isolation` imports it as null, and the plan marked that null as `(known after apply)` even with `global_switch` left out of the configuration, so a plan never came out clean. The fields are now only planned unknown when the block is configured; an omitted block keeps the state's values. Nothing was written: an omitted block is never sent (#703).
- **`unifi_port_profile`: allow unchanged imported customize profiles with an untagged native network.** Skip the write-oriented compatibility check only when plan and refreshed state are identical. Creates and updates retain the existing protection against controller rewrites.
- **`unifi_port_profile`, `unifi_device`: no more "Duplicate Set Element" when the controller stores a network ID twice.** Creating a network appends it to every Custom-tagged port profile and port override; an update in the same apply that already lists the new ID adds it again, and every later plan failed until the profile was re-saved in the UI. `excluded_networkconf_ids` and `multicast_router_networkconf_ids` are now read through `stringSetFromAPI`, which drops duplicates (#707 by @StlTenny)
- **`unifi_setting`: `mdns.enabled_for = "some"` now applies on Network 11, and `mdns.enabled_for_network_ids` chooses the networks.** Network 11 keeps the mDNS network selection in the v2 global network settings. The `mdns` setting and each network's `mdns_enabled` flag only mirror it there and the controller ignores writes to them, so the selection was never applied and read back as `all`. The provider now writes `enabled_for` and the network list to that object and sends its other keys back unchanged. `enabled_for_network_ids` is now Optional: left unset, the current selection is kept. Earlier controllers derive the list from `multicast_dns`, so there a list that differs from it is rejected before anything is written (#727 by @scottsuch, from #726)
- **`unifi_device`: upgrading a schema version 0 state no longer removes and re-adds every `port_override`, or plans LAG ports as `switch`.** Up to v0.41 a Read copied every flag of a declared port from the controller, so a state of schema version 0 can hold `false` for each one the configuration never mentions. The flags that became nested groups in v0.60.0 upgraded to objects (`lldpmed = { enabled = false, … }`) where the configuration has null, so no element was paired with its block: every plan replaced every override with its computed attributes unknown and the apply ended in `Provider returned invalid result object after apply`. The remaining flat flags made the planned element differ from its block, and the framework then applied the default of `op_mode` over a configured `aggregate`. The version 0 upgrader now drops the `false` flags, as later versions keep an unset flag null; a flag the configuration does set to `false` shows as a change in the first plan and is sent again
- **`unifi_device`: a `port_override` block that sets `op_mode` no longer fails the apply with `Provider returned invalid result object after apply`.** Create and Update stored the planned `port_override` set as it was. The framework marks the unset Optional+Computed attributes unknown in every element that equals its block, which is the case for a block that sets `op_mode` (a LAG or a mirror port, or an explicit `switch`). The write went through, the apply then failed on 11 unknown attributes per such port, and a device that was being created was left tainted. The attributes the plan left unknown are now stored as null, which is what Read keeps for an unset attribute
- **`unifi_device`: a LAG port is written back with its `lag_idx`.** The controller numbers the link aggregation groups of a switch and reports the number as `lag_idx` on the lead port (`op_mode = "aggregate"`). go-unifi did not model the field, so a change to any port of a switch, which sends the whole `port_overrides` array, sent every LAG port without its number. It is now carried from the controller like the other fields the schema does not expose. (#783, from #731 by @teemow; go-unifi#130)
- **`unifi_network`: the first update of an imported network stored without `setting_preference` no longer fails.** The controller writes `manual` when it next saves such a network (the built-in Default LAN on some installs), but the plan copied the null from state, so the apply failed with "inconsistent result after apply". A null prior value is now left unknown in the plan (from #723)
- **`unifi_setting`: `ips` changes now apply while IPS is off on the controller.** The controller ignores `ips_mode`, `enabled_categories` and `enabled_networks` while `advanced_filtering_preference` is `disabled`, so the apply failed with an inconsistent result on `enabled_networks`. When `ips_mode` is enabled and `advanced_filtering_preference` is not configured, the provider now sends `manual` (#709)
- **`unifi_network`: the built-in Default LAN no longer plans `dhcp_server.leasetime = "24h0m0s"` on every run.** Some controllers store the Default LAN without `dhcpd_leasetime`, before and after an update, so the 24h create default read back as null and every apply failed with "inconsistent result after apply", even with `ignore_changes`. A network stored without a lease time now keeps none; a new network, and a network whose `dhcp_server` is added now, still get 24h (from #718)
- **`unifi_wan`: an update of a WAN stored without `ipv6_setting_preference` no longer fails.** Network 11 stores `manual` when it next saves such a WAN (a secondary WAN, or the primary WAN after a factory reset), but the plan copied the null from state, so the apply failed with "inconsistent result after apply". A null prior value is now left unknown in the plan, as #732 does for `unifi_network`'s `setting_preference` (from #717)
- **`unifi_network`, `unifi_wan`, `unifi_wlan`, `unifi_vpn_client`, `unifi_vpn_server`: an object deleted on the controller is dropped from the state instead of failing the refresh.** Their Read reported the controller''s empty answer as an error, so after a factory reset (or a deletion in the UI) every plan failed until each resource was removed from the state by hand. They now remove the resource, as `unifi_firewall_zone`, `unifi_static_route` and the others already do, and the next plan creates it again (from #736)
- **`unifi_setting`: a section whose setting the site does not store reads as unset instead of failing the refresh.** A factory-reset site has no `radius` or `snmp` setting until it is first saved, so a configuration that sets either failed every plan with `Error Reading … Setting: not found`. The section now reads as null and the next apply writes it, as writes already treated a missing setting as empty (from #736)
- **`unifi_device_port`, `unifi_device`: `tagged_networkconf_ids` now limits the tagged networks.** The controller (checked on UniFi Network 9.5.21, 10.0.162 and 11.0.103) drops the tagged list from a port override and keeps only `excluded_networkconf_ids`, and a `tagged_vlan_mgmt = "custom"` port tags every network that is not excluded. So the port tagged every network of the site, and `unifi_device_port` failed with "planned set element ... does not correlate with any element in actual". The provider now also writes the site's other LAN networks, except the port's native one, as excluded, and reads the tagged networks back from that list when the controller returns none; a network added to the site later shows up as drift. Setting both `tagged_networkconf_ids` and `excluded_networkconf_ids` on a port is now rejected at plan time (#737, from #735)
- **`unifi_nat`, `unifi_qos_rule`, `unifi_content_filter`, `unifi_traffic_matching_list`: a rule missing on the controller no longer fails the plan with "Missing Resource Identity After Read".** Their Read removed the resource without returning an identity, which the framework rejects when the state stores none (Terraform < 1.12, OpenTofu). After Network 11 gave NAT rules new IDs, every `unifi_nat` refresh failed that way. They now use `removeResourceOnRead` like the other resources, so the rule is dropped from the state and planned again; adopting it under its new ID is not covered (from #743)
- **`unifi_port_profile`: an update no longer switches off settings the resource does not manage.** The update body was built from the configuration only, so every change sent `flow_control_enabled`, `link_debounce_auto`, `precision_time_protocol_enabled`, `eee_enabled`, `ld_status`, `stable_port_enabled`, `stp_bpdu_guard_enabled` and `stp_uplink` as `false`, overwriting what was set in the UniFi UI. They are now kept from the controller (from #741)
- **`unifi_network`, `unifi_wan`, `unifi_wlan`, `unifi_vpn_client` and `unifi_vpn_server`: importing by a UniFi Network 11 UUID imports by ID.** Only a 24-hex ObjectID counted as an ID, so a UUID was looked up as a name and the import failed with "not found". Both forms are now accepted (from #715)
- **`unifi_client` `groups` and `unifi_firewall_zone` `network_ids`: a reorder by the controller is no longer a change.** The controller returns both lists in its own order, so a client failed to create with "inconsistent result after apply" and the External zone planned a reorder on every run, which Network 11 then rejected with `api.err.ZoneCouldNotBeModified`. State keeps the configured order when the elements are the same, and a zone update that only reorders `network_ids` sends nothing (from #719 and #717)
- **`unifi_dns_record`, `unifi_firewall_zone`, `unifi_firewall_policy`, `unifi_ap_group` and `unifi_power_supervisor`: an object UniFi Network 11 re-keyed to a UUID is adopted instead of dropped.** These resources are read from v2 lists that hold only the new UUIDs, so after the upgrade every refresh dropped them from state and the next apply created a duplicate (a duplicate firewall zone takes networks from the original) or failed with "already exists". When the stored ObjectID is gone, Read now adopts the single object with a UUID and the same natural key (DNS key and record type, zone name and key, policy name, AP group name, supervised device MAC). Controllers before Network 11 are unaffected (from #742 and #716)
- **`unifi_vpn_client`: `wireguard.peer.public_key` is no longer sensitive.** It is a public key shared with the peer; marking it sensitive hid changes from plan output and made `-generate-config-out` write `public_key = null`, which failed validation. `private_key` and `preshared_key` stay sensitive.
- **`unifi_site`: a site UniFi Network 11 re-keyed to a UUID is found again by its name instead of dropped.** The upgrade gives every site a new UUID ID, and the old ObjectID in state no longer matched any site, so the refresh removed the site and the next apply created a second one. When the stored ObjectID is gone, Read now takes the site with the same short name if it has a UUID. Controllers before Network 11 are unaffected (from #716)
- **`unifi_vpn_server`: an update no longer switches a server's "Advanced" settings from Auto to Manual.** Every write sent `setting_preference = "manual"`, so the first Terraform update of a server created in the UI moved it to Manual, and the plan did not show it. An update now sends it only when it changes what that section holds (`subnet`, `subnet_ipv6`, `dns`, `wan`) or the server's type, which the UI sets in Manual only; otherwise the controller keeps Auto or Manual as it is. A create still makes a Manual server (#769)
- **`unifi_site`, `unifi_bgp`: import now accepts the UUID IDs of UniFi Network 11.** The import ID was only recognised as an ID when it was 24-hex, so a UUID was looked up as a site name and the import failed. Both resources now treat a 24-hex id or a UUID as an ID (#775, from #771 by @GurliGebis)
- **`unifi_device_port` and `unifi_device`: an update no longer sends `egress_rate_limit_kbps: 0` when `egress_rate_limit.kbps` is not set.** The attribute is computed, so it is unknown in the plan when left out of the configuration, and it was written as a literal `0`, which the controller rejects with `api.err.InvalidPayload` (400) even though the limit is disabled. An unknown value is now left off the request (#778, from #763 by @KoenR3)
- **`unifi_setting`: an empty `mgmt.ssh.keys` or `mgmt.ssh.username` no longer fails an apply with "inconsistent values for sensitive attribute".** A configured `keys = []` or `username = ""` was read back as null when the controller holds no key or no username, so the value after the update differed from the plan, also when the update only changed another section such as `ips` or `usg`. Both now read back as configured (#777, from #724 by @TriplEight)
- **`unifi_setting`: turning on `ips.ips_mode` in an imported setting now also sets `advanced_filtering_preference` to `manual`.** After an import the state holds `advanced_filtering_preference = "disabled"`, and with the preference left out of the configuration the plan kept that value, so the write sent "disabled" and the controller ignored `ips_mode`. The plan now sets "manual" in that case, as it already did for a setting without the preference in state (#709, follow-up to #734, reported by @michformanek)

### 🔧 Dependency Updates

- go-unifi v1.43.2 → v1.44.0: `wan_dns3` and `wan_dns4` in the WAN payload (go-unifi#134 by @Josh-Archer), the static address of a WAN (go-unifi#136), WAN SLA profiles (go-unifi#132 by @mmrk), the global network settings of UniFi Network 11 (go-unifi#129 by @scottsuch), `lag_idx` on port overrides (go-unifi#130 by @teemow), the client address override flag of a VPN server (go-unifi#135 by @teemow), the local networks of a site-to-site VPN (go-unifi#138), app and app category targets on firewall policies (go-unifi#137), a numeric SSH key date in the mgmt setting, as UniFi Network 11 returns it (go-unifi#133 by @teemow), `upnp_lan_enabled` for corporate and guest networks, ad blocking in the IPS setting and `dev_id_override` on clients (go-unifi#126, go-unifi#125, go-unifi#124 by @rossmckelvie), and firewall policy ordering through the Integration API (go-unifi#121) (#783)

## [v0.65.0] - 2026-11-01

This release adds the `unifi_device_port` resource, which manages and imports a
single switch port. `unifi_network` can now manage static IPv6 addressing end to
end through `ipv6.setting_preference` and `ipv6.aliases`. go-unifi is now
v1.43.2: v1.43.1 decodes the numeric `port_table` fields, which v1.43.0 always
left at 0, and v1.43.2 sends `ipv6_aliases` for corporate and guest networks.

### ✨ Features

- **`unifi_device`: `port_override.stp_edge_state` sets the STP edge port mode.** `enabled` is the UI's Edge port mode: the port forwards as soon as its link comes up and its link changes send no topology change, so a flapping end device no longer flushes MAC tables across the network. `disabled` and `auto` (RSTP auto-edge) are accepted too. go-unifi already modelled the field and the provider only carried the controller's value, so it could be set in the UI but not declared. Like `tagged_networkconf_ids` it is only managed when set: leaving it unset keeps the port's current value
- **New resource `unifi_device_port` manages one switch port on its own.** It takes the same settings as a `port_override` block of `unifi_device`, keyed by `device_mac` and `index`, and can be imported directly with `<device_mac>/<index>`, which a `port_override` block has no equivalent of. A write reads the device, replaces that port's entry in `port_overrides` and writes the device back, leaving the other ports as the controller has them; the writers of one device (`unifi_device`, `unifi_device_port`, the port action) are now serialised within a provider process so several ports of one switch can be applied in parallel. Do not declare the same port in both places. Based on #503 by Massimiliano Donini.
- **`unifi_network`: `ipv6.setting_preference` and `ipv6.aliases` can be managed (#699).** `setting_preference` (`auto` or `manual`) is new, and `aliases` was rejected at plan time since go-unifi could not send it (#413); go-unifi v1.43.2 now does. This makes static IPv6 addressing such as a ULA prefix manageable end to end: the UI requires `manual` before aliases can be set. Both are taken from the controller when unset, so an adopted network plans no change; `aliases = []` clears the aliases. When `setting_preference` changes, the IPv6 values the controller computes and the configuration leaves unset plan as `(known after apply)`, since switching to `auto` lets the controller rewrite them. `data.unifi_network` reads both.

### 🐛 Bug Fixes

- **`unifi_port_forward`: a rule created without `protocol` is created as `tcp_udp` again.** v0.62.0 dropped the static `tcp_udp` default so that an adopted `tcp`-only rule is not widened to UDP, but left nothing for create: `proto` was omitted from the request and the controller stored the rule without a protocol, which read back as `""`. `protocol` now follows the create-only pattern of the other #544 fixes: `tcp_udp` on create when unset, the controller's value on an existing rule.

## [v0.64.0] - 2026-10-31

Static defaults no longer overwrite the controller's values (#544). Every
resource that planned a schema constant over a value the controller already
held now takes that value from the controller when the attribute is not set,
so importing or adopting an existing object plans no change. Values a new
object needs are still applied, on create only, so new objects are created
exactly as before. go-unifi is now v1.43.0 (UniFi Network 10.6.109).

**Upgrade notes:**

- Attributes that used to plan a static default now show `(known after apply)`
  or keep the value already in state when they are not set. If a
  configuration relied on a default to *change* a live value (for example to
  turn a disabled rule back on), set that attribute explicitly.
- Numeric fields the controller stores as an empty value read as null instead
  of `0` since go-unifi v1.42.0. This affects data sources such as
  `data.unifi_network` (`vlan`, `wan.egress_qos`).
- Changelog entries are now changelog fragments (changie): contributors add a
  file under `.changes/unreleased/` with `go tool changie new` instead of
  editing `CHANGELOG.md`. See `CONTRIBUTING.md`.

### 🐛 Bug Fixes

- **`unifi_wlan` no longer resets an imported SSID's AP group, enabled/guest state or remaining toggles to the schema defaults.** The last static defaults on `unifi_wlan` are gone: 14 attributes (`is_guest`, `vlan_enabled`, `l2_isolation`, `proxy_arp`, `uapsd`, `fast_roaming_enabled`, `multicast_enhance`, `mlo_enabled`, `hotspot2conf_enabled`, `private_preshared_keys_enabled`, `nas_identifier_type`, `mac_filter.enabled`, `wpa3.fast_roaming`, `wpa3.enhanced_192`) now take the controller's value when unset, and `enabled`, `ap_group`, `mac_filter.policy`, `minrate_setting_preference`, `wpa.mode` and `dtim_mode` keep their defaults for a newly created WLAN only. Before, importing an SSID without declaring `ap_group` planned clearing its `ap_group_ids`, and a partial `mac_filter` block flipped an `allow` policy to `deny`. (#680, part of #544)
- **`unifi_network` and `unifi_wan` no longer plan static defaults over the controller's values.** An imported or adopted network no longer proposes re-enabling itself or its internet access, turning off IGMP snooping, isolation or DHCP guarding, or (when `dhcp_server` is declared without them) resetting the lease to 24h, re-enabling conflict checking and switching DHCP DNS/NTP/WINS off. An adopted WAN keeps its `type` (a PPPoE/static uplink was planned, and on adoption written, back to `dhcp`), its VLAN id, egress QoS, Smart Queue and enabled flag. Defaults that a new resource needs (`internet_access`, `dhcp_server.enabled`, `conflict_checking`, `leasetime`, `gateway_type`) now apply on create only. `egress_qos.enabled` is no longer sent as `false` when unset (#682, part of #544)
- **`unifi_firewall_policy` no longer resets controller values on adopted policies.** `protocol`, `description`, `logging`, `match_opposite_protocol`, `create_allow_respond` and the endpoints' `port_group_id`, `ip_group_id`, `port_matching_type` and `match_opposite_{ips,networks,ports}` drop their static defaults and keep the controller's value when not declared. `create_allow_respond` alone was wrong for 333 of 377 policies on a live site, and importing a grouped policy cleared its address and port groups. `enabled` still defaults to `true`, but only for a new policy. (#683, part of #544)
- **`unifi_nat` keeps a disabled rule disabled.** `enabled` defaults to `true` only on create. `exclude`, `logging`, `pppoe_use_base_interface` and the filters' `invert_address`/`invert_port` keep the controller's value instead of being reset to `false`. (#685, part of #544)
- **`unifi_port_forward` drops its last static defaults.** `logging` and `source_limiting.enabled` keep the controller's value, and `source_limiting.ip` no longer invents `"any"`: an unset source address is not sent. (#687, part of #544)
- **`unifi_firewall_rule` applies its defaults on create only.** An adopted rule keeps its `enabled`, `network_type` (`ADDRv4` is no longer rewritten to `NETv4`), `state` flags, `logging` and `protocol_match_excepted`. An omitted `source`/`destination` block no longer plans nulls over the controller's addresses and ports, which used to end in "inconsistent result after apply". New rules are created exactly as before. (#689, part of #544)
- **`unifi_radius_profile`, `unifi_radius_user`, `unifi_port_profile`, `unifi_power_supervisor`: static defaults no longer overwrite the controller's values on adopted objects.** Importing the built-in RADIUS `Default` profile planned `use_usg_auth_server = true -> false`, moving it off the gateway's RADIUS server. RADIUS users with a VLAN tunnel planned `tunnel.type` back to `3`. Server ports and tunnel types the controller stores as `""` (read as null since go-unifi v1.42.0) planned `null -> 1812` / `null -> 3` on every first apply. Attributes the controller always reports now come from it. Values that must be on the wire for a create (`autoneg`, `lldpmed.enabled`, the `dot1x`/`lldpmed`/`interim_update`/`vlan`/`tunnel` groups, the RADIUS server ports, the power supervisor settings) are applied to new objects only, and an existing object keeps the controller's value, null included. New objects are created exactly as before (#684, part of #544)
- **`unifi_client`: adopting a blocked client no longer unblocks it.** `blocked` carried `Default(false)` next to `UseStateForUnknown`, and the Default always wins, so an imported blocked client with `blocked` left out planned `true -> false`. Taking over an existing client with `allow_existing` also sent `blocked = false`. The Default is dropped, an unset `blocked` is no longer sent, and the controller's value is kept (#686, part of #544)
- **VPN resources no longer overwrite an adopted tunnel with schema defaults.** `unifi_vpn_server`, `unifi_vpn_client`, `unifi_site_to_site_vpn` and `unifi_wireguard_peer` planned undeclared attributes back to static defaults, because the framework applies defaults before plan modifiers: a disabled tunnel was re-enabled, a `wan2` tunnel moved to `wan`, an IKEv1 tunnel switched to IKEv2, a server put back on port 51820/1194 or narrowed from v6 to v4, `wan.ip = "any"` written over a server storing none, and a peer's `allowed_ips` cleared. Values the controller always supplies are now held from state; values a new tunnel has always been created with are applied on create only, so the create request is unchanged (#690, part of #544)
- **Routing resources no longer overwrite adopted routes and BGP with schema defaults.** An imported `unifi_static_route` or `unifi_traffic_route` disabled on the controller was re-enabled, a switch static route moved to the gateway, a traffic route's kill switch turned off (letting traffic leak past the VPN when it is down), and an enabled `unifi_bgp` configuration turned off and renamed. These are now held from state when undeclared; new routes are still created enabled on the default gateway and new BGP configurations keep `frr.conf` / `BGP Configuration` (#691, part of #544)
- **QoS and DNS resources no longer overwrite adopted objects with schema defaults.** A disabled `unifi_qos_rule`, `unifi_content_filter` or `unifi_dns_record` was re-enabled on import, a rule's burst allowance reset to `OFF`, a rate-limited `unifi_client_qos_rate` group lifted to unlimited, and a `unifi_dynamic_dns` entry on `wan2` planned for replacement. These are now held from state when undeclared; new objects are still created enabled, unlimited, with bursts `OFF` and on `wan` (#692, part of #544)
- **`unifi_firewall_policy` keeps an adopted IP/MAC binding and IPv6 interface ID match.** `match_mac`, `mac`, `iid` and `match_opposite_iid` drop their static defaults: a new policy is still created with `false`/empty, an existing one keeps the controller's values while the endpoint's `matching_target` is unchanged (switching the target resets them as before). `unifi_client_qos_rate` now accepts `qos_rate.max_up = -1` (unlimited), like `max_down`. New `unifi_vpn_server`, `unifi_vpn_client`, `unifi_site_to_site_vpn`, `unifi_static_route`, `unifi_qos_rule`, `unifi_content_filter` and `unifi_dns_record` resources now plan `enabled = true` instead of `(known after apply)`; the value sent is unchanged. (#693, part of #544)

### 🔧 Dependency Updates

- go-unifi v1.42.0 → v1.43.0: generated against UniFi Network 10.6.109 (go-unifi#120), nullable NTP server fields (go-unifi#104 by @danilobuerger), case-insensitive client MAC lookup (go-unifi#78 by @sargant), more secret fields masked in error payloads (go-unifi#107 by @sergeychernyshov-code). `unifi_device` now also carries the new port override `ld_status` across updates.

## [v0.63.0] - 2026-10-31

IPv6 interface-identifier matching and the IP/MAC binding on
`unifi_firewall_policy`, a write-only WireGuard private key on
`unifi_vpn_server`, and a fix for WAN updates rejected because of
`egress_qos.priority`. go-unifi is now v1.42.0.

**Upgrade notes:**

- `unifi_firewall_policy`: `match_mac = true` is now rejected at plan time
  unless the source has `matching_target = "IP"` and a `mac`. The controller
  silently dropped the flag everywhere else, so such configurations already
  failed with "Provider produced inconsistent result after apply". On a
  `CLIENT` source, remove `match_mac` (the target already matches
  `client_macs` by MAC).
- `unifi_wan`: the schema version moves to 2 so a stored
  `egress_qos.priority = 0` is upgraded to null. A state written by this
  version cannot be read by an older provider.
- `data.unifi_network`: `vlan` and `wan.egress_qos` read null instead of `0`
  when the controller stores an empty value.

### ✨ Features

- **`unifi_firewall_policy`: match an IPv6 interface identifier with the new `iid` and `match_opposite_iid` attributes on `source` and `destination`.** `matching_target` now accepts `IID`, so a rule can match a host by its interface ID (for example the EUI-64 lower 64 bits with `iid = "::eaff:1eff:fed7:bf17/::ffff:ffff:ffff:ffff"`) and keep working when the delegated IPv6 prefix rotates, which a full address in `ips` cannot. Such a rule could not be created from configuration before, and importing one planned a diff. `iid` must be written as `<address>/<mask>` in IPv6 notation, the only form the controller accepts. It is required with `IID`, only valid with it, and cannot be combined with the attributes of the other targets. `match_opposite_iid` inverts the match. Both are checked at plan time (#677, from #614 by @ldobbelsteen)
- **`unifi_firewall_policy`: `source.mac` makes `match_mac = true` work on an `IP` source (the controller's IP/MAC binding).** The controller requires the bound MAC in a `mac` field and rejected every write with `match_mac = true` without it (`api.err.MissingFirewallPolicySourceIpMac`). `match_mac = true` on an `IP` source now requires `mac`, and `mac` is rejected without `match_mac = true` on an `IP` source, and on the destination (#676)
- **`unifi_vpn_server`: write-only `wireguard.private_key_wo`.** The new `wireguard.private_key_wo` (Terraform 1.11+) and `wireguard.private_key_wo_version` attributes set the WireGuard server private key without writing it to the state, as `unifi_vpn_client` already allows. `private_key_wo` cannot be combined with `private_key`. When it is used, the state holds neither attribute and the key the controller echoes back is not stored; `public_key` is still computed. The key is sent on create and each time `private_key_wo_version` changes. Other updates keep the key the controller holds, so they never rotate or drop it (#675, from #574 by @rolandjohann)

### 🐛 Bug Fixes

- **`unifi_firewall_policy`: `match_mac = true` on a `CLIENT` source no longer fails with "Provider produced inconsistent result after apply".** The controller only stores `match_mac` on a source with `matching_target = "IP"`; on any other source target, and on the destination, it silently drops the flag, so it read back as `false`. The provider now rejects `match_mac = true` in those places at plan time (#676, from #575 by @deividfortuna)
- **`unifi_wan`: `egress_qos.priority` is no longer sent as `0`, which made the controller reject the whole WAN update.** The controller stores an unset priority as `""` and accepts only `1`-`7`, but the attribute defaulted to `0`, so declaring `egress_qos` (even only to set `enabled`) sent `wan_egress_qos: 0` and failed with `api.err.InvalidPayload`. An unset priority is now null, read back as null and never sent; values are validated `1`-`7`. Existing states holding `0` are upgraded to null, so no diff appears (#678, from go-unifi#105 by @florinsule)
- **`unifi_network` and `unifi_wlan`: no more spurious `vlan` diff when the controller stores an empty VLAN.** go-unifi v1.42.0 reads numeric fields stored as `""` as null instead of `0` when `0` is not a valid value (go-unifi#119)

### 🔧 Dependency Updates

- go-unifi v1.41.0 → v1.42.0: IID and source `mac` on firewall policies (go-unifi#118), empty numeric fields decoded as null (go-unifi#119)

## [v0.62.0] - 2026-10-31

New resources for QoS rules, content filtering, NAT rules and traffic
matching lists, a Teleport data source, and new `unifi_setting` sections for
SNMP, Multicast DNS, Channel AI and Etherlighting. `unifi_setting`,
`unifi_network` and `unifi_wan` updates now send only what the plan changes,
and an imported `unifi_setting` reads every section. go-unifi is now v1.41.0.

**Upgrade notes:**

- `unifi_device`: `port_override` booleans now send an explicit `false`. A
  configured `autoneg = false` (or any other `false` port override boolean)
  used to be dropped from the request, so the controller kept `true`; it is
  now sent with the next update of the device's port overrides. `port_override.tagged_networkconf_ids` is now sent and
  read when it is set, where it used to be silently ignored.
- `unifi_site_to_site_vpn`: IKE phase 1 settings are now sent and read as
  `ipsec_ike_encryption`, `ipsec_ike_hash` and `ipsec_ike_dh_group` instead of
  the generic `ipsec_encryption`, `ipsec_hash` and `ipsec_dh_group`.
- `unifi_qos_rule` and `unifi_content_filter`: removing every entry from a
  list attribute (or dropping one that was set) recreates the object, because
  the API cannot clear a list in place; an explicitly empty list (`[]`) is
  rejected.
- `unifi_traffic_matching_list` uses the UniFi Network Integration API, which
  only accepts API key authentication: configure the provider with `api_key`.

### ✨ Features

- **New resources `unifi_qos_rule` and `unifi_content_filter`.** `unifi_qos_rule` manages a QoS rule (Settings > Routing > QoS): `objective` (`PRIORITIZE`, `LIMIT` or `LIMIT_AND_PRIORITIZE`), download and upload limits and bursts, an optional `wan_or_vpn_network`, and nested `source` (`ANY`, `CLIENT` or `NETWORK`), `destination` (`ANY`, `APP`, `APP_CATEGORY`, `IP`, `IID`, `REGION` or `WEB`, with an optional port match) and `schedule`. `unifi_content_filter` manages a content filter (Settings > Security > Content Filtering): `network_ids` or `client_macs`, blocked `categories`, `allow_list`, `block_list`, `safe_search` (`GOOGLE`, `YOUTUBE`, `BING`) and `schedule`. Both import by `id` or `site:id`. Lists the controller returns empty read as null, and the defaults (`ANY` source and destination, no port match, `ALWAYS`) are not stored, so a configuration that leaves them out does not drift. Removing every entry from a list recreates the object, because go-unifi sends the lists with `omitempty` and an update could not clear them (#659, from #563 by @kubicgruenfeld)
- **New resource `unifi_nat`.** Manages a gateway NAT rule: `type` (`DNAT`, `SNAT` or `MASQUERADE`), `in_interface` / `out_interface`, the translated `ip_address` and `port`, `protocol`, `ip_version`, `exclude`, `logging`, `pppoe_use_base_interface`, `rule_index`, and `source_filter` / `destination_filter` matching by address and port, firewall groups or network. Ports are strings: `source_filter.port` and `destination_filter.port` accept a single port (`443`) or a range (`8080-8090`), while the translated `port` takes a single port (1-65535), because the controller rejects a translated range with `NatRuleInvalidParameters`. Rules can be imported (#667, from #578 by @denisyfrolov; #579; #670)
- **New resource and list resource `unifi_traffic_matching_list`.** Manages a reusable list of IPv4 addresses or ports (`type` `IPV4_ADDRESSES` or `PORTS`, `items`) for firewall and traffic-management rules, and lists the existing ones in a site, filtered by `name` or `type`. Both use the UniFi Network Integration API, which addresses sites by UUID: the configured `site` (name or UUID) is resolved to its UUID, while state keeps the value you set. The Integration API only accepts API key authentication, so the provider must be configured with `api_key` (#658, from #576 by @denisyfrolov; #577)
- **New data source `unifi_teleport`.** Reads a site's Teleport settings: `enabled` and `subnet_cidr` (#665, from #588 by @denisyfrolov; #589)
- **`unifi_setting`: `snmp` block.** Manages the SNMP agent (Settings > System > SNMP): a v1/v2c `community` (`enabled`) and one SNMPv3 user (`enabled_v3`, `username`, `password`). `password` is stored in state and kept on read, because controllers may omit or mask it, so a password changed outside Terraform is not detected; the write-only `password_wo` (Terraform 1.11+) with `password_wo_version` is the alternative that never stores it. Writes overlay the configured values on the controller's document, so unmanaged fields are kept. Only a configured `snmp` block is read; import does not populate it (#651, from #485 by @jaxzin)
- **`unifi_setting`: `mdns` block.** Manages Multicast DNS (Settings > Networks > Multicast DNS): `mode` (`all`, `auto` or `custom`), `enabled_for` (`all`, `some` or `none`), `predefined_services`, `custom_services`, and the read-only `enabled_for_network_ids`. With `enabled_for = "some"` the networks are chosen with `multicast_dns` on `unifi_network`: the controller derives the list from each network's flag and ignores writes to it. Options the block does not expose keep their controller values (#661, from #562 by @kubicgruenfeld)
- **`unifi_setting`: `radio_ai` block for Channel AI.** Manages the nightly channel optimization (Settings > WiFi > Channel AI): `enabled` (the `cron_expr` schedule), `auto_enabled` (the controller's separate automatic-optimization flag), `cron_expr`, `radios`, `optimize`, `channels_ng` / `channels_na` / `channels_6e`, `exclude_devices`, plus `setting_preference`, `auto_channel_presets_type`, `auto_adjust_channels_to_country`, `ht_modes_ng` / `ht_modes_na`, `high_priority_devices`, `channels_blacklist` and `radios_configuration`. The optimizer rewrites the channel of every radio in the bands listed in `radios`, overriding a channel set on the device, so leaving a band out of `radios` pins its channels. Writes are partial: only configured attributes whose value differs from the controller's document are sent, and the rest keep their controller values. An attribute left unset stays null instead of being filled from the controller after apply. The plan fails when `channels_na` lists DFS channels (52-144) while the `na` entry of `radios_configuration` has `dfs = false`, or when `ht_modes_ng` / `ht_modes_na` include a width above that band's `channel_width`, since the controller would silently drop them. `radio_ai` is not read on import (#650, from #630 by @johnmerchant; #661 and #671, from #562 by @kubicgruenfeld; #629)
- **`unifi_device` and `unifi_setting`: manage Etherlighting via the new `etherlighting` blocks.** On switches with per-port LED lighting (e.g. USW Pro Max), `unifi_device.etherlighting` sets the per-switch `mode` (`speed` or `network`), `brightness` (1-100), `behavior` (`steady` or `breath`) and `led_mode` (`etherlighting` or `standard`); its fields are Optional+Computed with `UseStateForUnknown`, and `ether_lighting` is carried into the minimal update body, so a change is sent on update rather than only on adoption. `unifi_setting.etherlighting` sets the site-wide colors per link speed (`speed_overrides`) and per network (`network_overrides`), as 6-digit hex codes without the `#`. The setting block is opt-in like the others on `unifi_setting` and writes only the lists present in the configuration: a declared list replaces the controller's list (`[]` clears it), and an omitted one keeps the colors set in the UI (#666, from #463 by @angel-penchev)
- **`unifi_setting`: write-only RADIUS shared secret.** `radius_secret_wo` (Terraform 1.11+) sends the RADIUS shared secret at apply time without persisting it to state; increment `radius_secret_wo_version` to send a new value. It is mutually exclusive with `radius.secret`, which keeps its current behaviour, and requires the `radius` block. The pair sits at the root of the resource rather than inside `radius` because Terraform does not allow a write-only attribute inside a computed nested attribute, and `radius` is Optional+Computed (#648, from #628 by @l50)
- **`unifi_vpn_server` and `unifi_wireguard_peer`: IPv6 for WireGuard servers.** `unifi_vpn_server.subnet_ipv6` sets the server's IPv6 subnet (forces a new server, since the controller only accepts it at creation), `wireguard.ip_version` (`v4` or `v6`, default `v4`) chooses the WAN address family the server listens on, and `unifi_wireguard_peer.interface_ipv6` gives a peer its IPv6 tunnel address. Existing configurations plan no changes (#657, from #625 by @johnmerchant; #622)
- **`unifi_vpn_client`: `ipv6_subnet`.** Manages the WireGuard client's IPv6 tunnel address. In file mode it defaults to the IPv6 entry of the configuration's `Address` line, which used to be dropped. When unset, the controller's value is read into state and sent back on update, so an address set in the UI survives; removing the attribute keeps the current address rather than clearing it (#587 by @marcobox)
- **`unifi_site_to_site_vpn`: IPsec `tunnel_ip`, `tunnel_ip_enabled` and `remote_vpn_dynamic_subnets_enabled`.** `tunnel_ip` (CIDR) sets the tunnel IP and enables it unless `tunnel_ip_enabled` says otherwise, also when it is added to an existing tunnel; removing it from the configuration keeps the controller's value, so set `tunnel_ip_enabled = false` to turn it off. `remote_vpn_dynamic_subnets_enabled` can be enabled manually and is forced on (an explicit `false` is rejected) when `dynamic_routing` is enabled with empty `remote_subnets`; when unset and not forced on, it keeps the controller's value. Both it and `dynamic_routing` update the tunnel in place (#660, from #559 and #556 by @denisyfrolov; #560, #557, #558)
- **`unifi_wan`: `interface_mtu` and `interface_mtu_enabled`.** Model the WAN interface MTU, e.g. `1508` for PPPoE with RFC 4638 ("baby jumbo") so the session carries a full 1500. Both are Optional+Computed and taken from the controller when not set, so an MTU configured in the UniFi UI is kept. go-unifi v1.41.0 (go-unifi#117) sends both fields for WAN networks, which earlier go-unifi releases left out (#645, from #601 by @lewis-green; #673)

### 🐛 Bug Fixes

- **`unifi_setting`: importing a site's settings no longer plans an update that rewrites the live values.** `Read` refreshed only the sections already in state, so an import read nothing, and every section the configuration set (IGMP snooping, NTP, syslog, mgmt, ...) planned as an update that rewrote the controller's values. An import now reads every section the controller holds a document for, in full, and plans no changes for a configuration that matches the controller, whether it sets a section in full or only in part. A section the configuration does not set is carried in state and is never written back: `Update` now writes only the sections the configuration sets. To support this, `igmp_snooping`, `connectivity` and `global_switch` are now Optional+Computed; those three plus `radius` and `usg` keep their prior value when the configuration omits them; and the leaf defaults of `auto_speedtest`, `dpi`, `lcm`, `network_optimization` and `syslog` apply only to a section the configuration sets, as `syslog.netconsole.enabled` already did. Inside a section the configuration sets, a leaf it leaves out that has one of these defaults still plans to that default, so a partial configuration plans no changes only where those omitted leaves already hold their defaults on the controller. An import never reads the RADIUS shared secret or `mgmt.ssh.password` into state, so a configuration that sets `radius.secret` plans one sensitive update after import. `snmp`, `radio_ai` and `mdns` are not read on import. Likewise, the standalone `usg_geo` and `ips_suppression` documents are written only when the configuration sets `usg.geo_ip_filtering` or `ips.suppression`, not whenever their parent section changes (#668, from #620 by @l50)
- **`unifi_setting`: an `ips` update no longer duplicates the controller's honeypot entries.** The planned `ips.honeypot` list was appended to the live list instead of replacing it, so every existing entry was sent twice and the apply failed with an inconsistent result (#668, from #620 by @l50)
- **`unifi_setting`: a changed section sends only the keys that change.** v0.61.0 stopped writing unchanged sections, but a section that did change was still sent as the whole go-unifi struct, whose booleans have no `omitempty` (for example `mgmt` `alert_enabled` / `boot_sound` / `led_enabled`, `usg` `dhcpd_use_dnsmasq`, `ips` `restrict_torrents`, `rsyslogd` `debug`), so keys the controller never stored were written as `false`. Each write now compares the setting with the controller's stored document and sends only the keys that differ; the controller merges partial updates (#668, from #564 by @kubicgruenfeld)
- **`unifi_setting`: five attributes no longer turn off features the controller has enabled, including DPI and remote syslog.** Same defect as #543/#544 elsewhere, and `unifi_setting` is where it hurts most: one resource fronts many site-level settings as nested blocks, so declaring a block to manage a *single* attribute pulls in every static `Default` in that block - and the framework applies defaults (`TransformDefaults`) *before* it runs plan modifiers (`SchemaModifyPlan`), so each one overwrites what the controller holds. Measured against a live site, `dpi.enabled`, `syslog.enabled`, `syslog.log_all_contents`, `auto_speedtest.enabled` and `lcm.sync` all read `true` on the controller against a `false` default. The syslog pair is the sharpest: a configuration declaring the `syslog` block only to set the server address was writing `enabled = false` alongside it, **disabling the very logging it was configuring**; `dpi.enabled` likewise switched off deep packet inspection. Verified live by reproducing exactly that configuration - the plan wrote `enabled = false` and `log_all_contents = false` before the fix, and leaves both to the controller after. All five defaults are dropped; the attributes stay `Optional + Computed`, matching their neighbours (#544, #552)
- **`unifi_setting`: adding `global_switch` to an existing resource no longer fails with an inconsistent result.** When the state had no `global_switch`, the fields the configuration leaves out planned as null, and the read-back filled `acl_device_isolation`, `dhcp_snoop` and `dot1x_portctrl_enabled` from the controller, failing the apply although the settings were written. Unset fields now plan as unknown (#641, from #596 by @jautaxpo; #572)
- **`unifi_network`: an update sends only what the plan changes.** Update used to PUT a whole network built from the plan, so a changed attribute also resent every DHCP, IPv6 and flag field the provider encodes, and a DHCP block left out of the configuration had to be read back from the controller first so the PUT would not clear it. Update now encodes the prior state and the plan and sends only the keys that differ, together with the keys the controller validates with them: `vlan` and its flag, and the keys of `dhcp_guarding`, the DHCP range, `dhcp_server.boot`, `dns`, `ntp` and `wins`, `dhcp_relay`, `ipv6`, `ipv6.ra`, `ipv6.pd` and `dhcp_v6_server`. A `dhcp_guarding` or `dhcp_server` block left out of the configuration sends nothing. Adding a `dhcp_server` block sends every key the block sets, with the DHCP range derived from `subnet` when `start` and `stop` are unset, and leaves the controller's boot settings alone when `boot` is unset. A plan that changes nothing on the controller sends no request. Removing `vlan` fails before any request, because the controller rejects a null `vlan` and treats an untagged network as VLAN 1, which the Default network holds (#664, from #607 by @sergeychernyshov-code)
- **`unifi_wan`: an update sends only what the plan changes.** Update used to PUT a whole WAN built from prior state with only some planned values copied over, so changes to `username`, `password` and `networkgroup` never reached the controller, and every update resent `enabled`, `wan_vlan` 0 and empty `wan_dhcp_options` and `wan_ip_aliases`. Update now encodes the prior state and the plan and sends only the keys that differ, together with the other keys of the same nested object: `vlan`, `egress_qos`, `dns`, `dns.ipv6`, `dhcp`, `dhcpv6`, `dhcpv6.pd`, `smartq`, `upnp`, `load_balance` and `igmp_proxy`. Adding a `dns`, `upnp` or `load_balance` block sends only the values it sets, and `dns.ipv6` left out of the configuration keeps its prior value instead of planning a change. A plan that changes nothing on the controller sends no request. `password_wo` is still sent with every update while it is set (#664, from #608 by @sergeychernyshov-code)
- **`unifi_network`: importing the default LAN no longer plans `enabled` from `false` to `true`.** The controller stores the default LAN without `enabled`, and Read took the missing key as `false`. A missing key now reads as `true`, and an explicit `false` is kept. The `unifi_network` data source, `unifi_site_to_site_vpn`, `unifi_vpn_client` and `unifi_vpn_server` read `enabled` the same way (#664, from #607 and #608 by @sergeychernyshov-code)
- **`unifi_wan`: importing or updating a WAN no longer switches it off.** The controller omits `enabled` from WAN networks (Network 10.x has no enable toggle for a WAN), and the missing key was read as `false`, so an import planned `enabled = false` and every update sent it, turning the uplink off. A value the controller does send is used as is; when it omits the key, a known prior value (an explicit `enabled = false` included) is kept, and a WAN with no value yet reads as `true` (#649, from #617 by @l50; #600)
- **`unifi_wan`: `igmp_proxy.downstream_network_ids` for UniFi OS gateways.** These gateways keep the downstream side of the IGMP proxy as a list of network IDs next to `igmp_proxy_for`, which reads `some` while the list is non-empty, so a WAN with downstream networks ticked in the UI never converged. The new set manages that list; `downstream` follows it (`some` while it is non-empty, `none` when empty), accepts `some`, and is no longer carried over from state. A USG-era `lan` / `guest` without IDs is sent unchanged. The list reaches the controller with go-unifi v1.41.0 (go-unifi#117), which sends `igmp_proxy_downstream_networkconf_ids` for WAN networks (#642, from #594 by @jautaxpo; #592; #673)
- **`unifi_device`: `port_override` booleans send an explicit `false`.** go-unifi encoded the port override booleans with `omitempty`, so `autoneg = false` and every other `false` boolean was never sent, and any port change left (or put back) the controller's `true` on every port. They are pointers since go-unifi v1.40.0 (go-unifi#115), and a configured `false` now reaches the controller (#664, from #568 by @HalisCz; #567)
- **`unifi_device`: `port_override.tagged_networkconf_ids` is sent and read.** It was in the schema but always read as null and never written, so a configured value was dropped without warning, including the uplink tagging the `mgmt_network_id` description asks for. When set it is now sent and refreshed as a set, so the controller reordering or duplicating IDs causes no diff, and a configured `[]` clears the tagged networks. When unset, the controller's value is carried, so declaring a port for its name or profile no longer deletes its tagged networks (#669)
- **`unifi_device`: a declared `port_override` no longer strips the port fields the schema does not expose.** Fields such as `stp_edge_state`, `multicast_router_mode`, `link_debounce_auto` and `qos_profile` were never carried into a declared entry, so any controller-side value made it differ, the whole `port_overrides` array was sent, and the full-replace PUT deleted those fields from every port on the device. Every field go-unifi models but the schema does not expose is now carried from the controller's entry, and a test fails if a go-unifi bump adds one that is neither exposed nor carried (#652, from #561 by @kubicgruenfeld)
- **`unifi_device`: changing `bandsteering_mode` no longer fails with an inconsistent result.** The controller applies it to access points asynchronously, like the LED overrides, so the read right after the PUT still returned the old mode. The planned value now wins over that read, and the next refresh reconciles with the controller (#654, from #566 by @kubicgruenfeld)
- **`unifi_client`: an update no longer re-enables a fixed AP that was turned off.** With `fixed_ap_enabled = false` the controller keeps echoing the last `fixed_ap_mac`, and the provider read it back into state. The stale MAC then reached the plan, and any later update of the client sent it with `fixed_ap_enabled = true`, pinning the client to that access point again. A disabled fixed AP now reads as a null `fixed_ap_mac`, so updates leave it off; an enabled fixed AP still reports its MAC. Same defect as the `fixed_ip` and `local_dns_record` echoes fixed in #386 and #387 (#644, from #618 by @l50)
- **`unifi_client`: an update no longer re-enables a disabled network override.** With the override off, the controller keeps echoing the last override network, and the provider read it back as `network_id`, so the next update of the client switched the override back on. `network_id` now reads as null while the override is disabled, and an active override is switched off (its ID kept, as the UI does) when no `network_id` is planned. The `network_id` description now says it is UniFi's Network Override, not the network of `fixed_ip` (#653, from #565 by @kubicgruenfeld)
- **`unifi_port_forward`: a disabled rule is no longer re-enabled, and a `tcp` rule no longer widened to UDP.** The sharpest instance of the #544 class, because here the wrong default *opens* a hole instead of closing one. `enabled` defaulted to `true` and `protocol` to `tcp_udp`, and the framework applies defaults (`TransformDefaults`) *before* it runs plan modifiers (`SchemaModifyPlan`), so both overwrote the controller's value for an undeclared attribute. Measured on a live site with eight rules: 3 of 8 are disabled on the controller and 5 of 8 are `tcp`-only. Verified live on a rule that is **disabled and forwards to SSH** - importing it without declaring `enabled` planned `false -> true`, so an apply would have reopened the port to the internet, with `tcp -> tcp_udp` alongside it. Both defaults are dropped in favour of `UseStateForUnknown`. Note `enabled` is deprecated, but deprecation never protected anyone here: the attribute still works and its default still won. Its message is also reworded, because the old wording - "instead of disabling a port forwarding rule you can remove it from your configuration" - read as advice to delete the `enabled = false` line, a manoeuvre whose failure mode was a WAN port reopening. Keeping a rule declared and disabled is a legitimate pattern (maintenance access reopened periodically rather than rewritten each time), and the message now says so; it also notes that removing just the attribute is safe as of this change. Verified live in both directions: with the rule in state and the `enabled = false` line deleted, the plan keeps `enabled = false`; and a rule **created** with the attribute undeclared is written `enabled: false`, because the field has no `omitempty` and an unknown value serializes as `false` - so omitting the attribute never opens a port, on an existing rule or a new one (#544, #553)
- **`unifi_port_forward`: an omitted `wan.ip_address` no longer plans `"any" -> null` on every run.** The controller stores and returns `"any"` for a rule without a destination IP filter, but the attribute was `Optional` only, so a configuration that sets `wan` without `ip_address` could never match the state: every plan proposed clearing it, also right after an import. #162 made `"any"` a valid value; this makes it the computed value. `ip_address` is now `Optional + Computed` with `UseStateForUnknown`, so an unset value tracks the controller. Verified against a UXG Fiber on UniFi OS Server: the perpetual diff is gone and the `lifecycle { ignore_changes = [wan] }` workaround can be removed. A rule whose state still carries a `source_limiting` block written before v0.43.0 keeps planning that block away; `terraform state rm` plus `import` clears it (#640, from #582 by @simonzrln)
- **`unifi_port_profile`: `forward = "customize"` is accepted with `tagged_vlan_mgmt = "custom"`.** The plan-time refusal of `customize` on an untagged native network is skipped for `tagged_vlan_mgmt = "custom"`, where the controller keeps `customize`; the error message names it as a way out (#595 by @jautaxpo; #571)
- **`unifi_port_profile`: an unset `forward` follows `tagged_vlan_mgmt`.** Its `all` default made a profile with `tagged_vlan_mgmt = "custom"` that leaves `forward` out fail after apply, because the controller stores `forward` in step with `tagged_vlan_mgmt` (`all` for `auto`, `native` for `block_all`, `customize` for `custom`). The default is dropped and an unset `forward` is derived from `tagged_vlan_mgmt` (#639, from #597 by @jautaxpo; #593)
- **`unifi_radius_profile`: `interim_update.interval` no longer overwrites a profile the controller stores without one.** The static `1h0m0s` default planned `null -> 1h0m0s` on every adopted profile whose controller document has no interval (the built-in Default profile has none), and `ignore_changes` could not suppress it: Terraform core passes the prior null as configuration, and the default filled it in again. The `1h0m0s` default now applies when a profile is created; an existing profile keeps the controller's value, which may be none. The new `planmodifiers.StringDefaultOnCreateKeepNull` holds a null prior value on update instead of falling back to the default (#544; #643, from #619 by @l50)
- **Refreshing a state written without resource identities no longer fails with `Unexpected Identity Change` on Terraform 1.12 and newer.** Terraform 1.12+ asks the provider to upgrade the identity of every resource whose stored identity version is older than the current one, including resources that have no stored identity at all: state last written by Terraform < 1.12, or migrated from `paultyng/unifi`. Since v0.57.0 (#506) the shared version 0 upgrader filled the provider's site into that empty identity, which made it a stored identity with a null `id`. `Read` then either derived the full identity from state, which the framework rejects as a change (`unifi_firewall_group`, `unifi_firewall_rule` and others failed every plan), or passed the null `id` through (`unifi_network`, `unifi_wlan` and others). An identity upgraded from nothing now keeps every attribute null, which the framework treats as no identity yet, and `Read` and `Update` derive it from state; a stored v0.55.0 `{"id"}` identity is upgraded as before. An identity v0.60.0 already stored with a null `id` is repaired too: the identity version is now 2, and the upgrade from version 1 treats an identity without an `id` as absent, so `Read` derives it again (Terraform rejects any change to a stored identity, so it can only be fixed during the upgrade). Resources covered: `unifi_ap_group`, `unifi_client_qos_rate`, `unifi_dns_record`, `unifi_firewall_group`, `unifi_firewall_policy`, `unifi_firewall_rule`, `unifi_firewall_zone`, `unifi_network`, `unifi_port_forward`, `unifi_port_profile`, `unifi_power_supervisor`, `unifi_radius_profile`, `unifi_radius_user`, `unifi_site_to_site_vpn`, `unifi_static_route`, `unifi_traffic_route`, `unifi_vpn_client`, `unifi_vpn_server`, `unifi_wan`, `unifi_wireguard_peer` and `unifi_wlan` (#647, from #621 by @l50)
- **`unifi_vpn_server`: `wireguard.public_key` is populated.** It is documented as computed from the private key but was only copied from the API response, which never carries it, so it was always null. It is now derived from the private key (X25519, the same calculation as `wg pubkey`) when the controller does not return one. Existing state fills in on the next refresh without a planned change (#624 by @johnmerchant; #623)
- **`unifi_wlan`: the deprecated `bandsteering_mode` no longer plans `+ (known after apply)`, including a perpetual in-place update on unchanged WLANs.** The attribute is Optional+Computed and always reads back null, but carried no plan modifier, so whenever the framework saw the plan differ from the prior state it re-planned it as unknown. Besides real changes, that happens on an unchanged WLAN whose controller holds `mac_filter.policy = "allow"`: the nested `"deny"` Default trips the gate and `mac_filter` restores its own value, leaving `bandsteering_mode` as the only, never-converging diff. It now keeps its prior value with `UseStateForUnknown`. Plan-side only; the attribute is still neither read nor written (#591 by @user-cube)
- **`unifi_site_to_site_vpn`: IKE phase 1 settings are sent under the IKE keys.** `ike.encryption`, `ike.hash` and `ike.dh_group` were mapped to the generic `ipsec_encryption`, `ipsec_hash` and `ipsec_dh_group` fields. They are now written and read as `ipsec_ike_encryption`, `ipsec_ike_hash` and `ipsec_ike_dh_group`, which go-unifi v1.39.0 sends in place of the generic IKE keys (go-unifi#112) (#656, from #555 by @denisyfrolov; #554)

### 🔧 Dependency Updates

- go-unifi v1.38.0 → v1.41.0 (#656, #664, #673). v1.39.0 and v1.40.0 add the API support behind the new resources and attributes above; v1.40.0 also makes the device port override booleans and `Network.Enabled` pointers (go-unifi#115, go-unifi#116); v1.41.0 sends `interface_mtu`, `interface_mtu_enabled` and `igmp_proxy_downstream_networkconf_ids` for WAN networks (go-unifi#117).
- GitHub Actions: `securego/gosec` 2.30.0 (#611), `github/codeql-action` and `codeql-action/upload-sarif` 4.39.1 (#609, #610), `goreleaser/goreleaser-action` 7.3.0 (#590).
- CI: bot PRs use GitHub's native auto-merge, so they merge once every rule (including Code Scanning) has passed (#655).

## [v0.61.0] - 2026-10-31

Fixes for the regressions reported against v0.60.0 and for settings the
provider overwrote without being asked. Upgrading from v0.59.0 no longer
leaves every `port_override` and every access point with a perpetual diff;
changing one `unifi_setting` section no longer rotates the controller API
token; a `unifi_wlan` update sends only what the plan changes, so it no longer
turns off WLAN settings the configuration does not declare or stores the
passphrase echo; and a `guest` network now lands in its firewall zone. Each
fix was checked against a live controller. go-unifi is now v1.38.0.

**Upgrade note:** `unifi_wlan.passphrase_wo` is now sent on create and when
`passphrase_wo_version` changes, no longer on every update. To rotate a
write-only passphrase, change `passphrase_wo` and increment
`passphrase_wo_version`.

### ✨ Features

- **`unifi_wlan`: `passphrase_wo_version`.** Write-only values have no prior state to compare, so changing `passphrase_wo` alone planned nothing. Increment `passphrase_wo_version` to send the current `passphrase_wo` on the next apply.

### 🐛 Bug Fixes

- **`unifi_setting`: `ips.enabled_networks` keeps the configured networks when `ips.suppression` is set on controllers without the standalone `ips_suppression` document.** There suppression is written nested in the `ips` document in a second update. Measured on Network 10.0.162, that controller drops `enabled_networks` from the first update while the document holds no suppression, then fills it with every network on the site when the suppression arrives without it, so the apply failed with *inconsistent result after apply* (`[Default, configured]` read back). The nested write now carries the configured `enabled_networks`. This was the only failure in the nightly acceptance run since 2026-09-29.
- **`unifi_setting`: changing one section no longer rewrites the others, so it no longer rotates the controller API token.** `Update` wrote every configured section on every apply. Writing `mgmt` is not a no-op: the controller regenerates `x_api_token` on every `mgmt` write, even one that sends the document back unchanged (measured on Network 10.0.162), so a change to `dpi`, `global_switch` or any other section broke every client of the old token. `Update` now writes only the sections whose planned value differs from state; leaves planned as unknown (unset `Optional + Computed` attributes) do not count as a change (#580)
- **`unifi_device`: access points no longer plan `state -> (known after apply)` on every run after upgrading from an earlier release.** The deprecated `radio_table[].assisted_roaming_enabled` and `assisted_roaming_rssi` leaves keep the value an earlier release read from the controller, carried from prior state on every read. As plain `Optional` leaves, a configuration that omits them planned that value away, so every plan was an update that left the device's computed attributes unknown. Both leaves are now `Optional + Computed`, so an omitted leaf follows prior state (#615)
- **Upgrading state from v0.59.0 no longer turns unset nested groups into objects of nulls.** v0.59.0 stored an unset flat leaf (`dot1x_ctrl`, `stormctrl_bcast_level`, …) as present but null, and the v0.60.0 state upgraders nested a present-but-null key exactly like a set one, so a `port_override` with no 802.1X, storm-control or similar settings upgraded to `dot1x = {}`, `stormctrl = { bcast = {}, … }` and so on. The configuration leaves those groups null, so inside the `port_override` set no element ever equalled its prior counterpart, and every plan removed and re-added every override on `unifi_device` (#616). A null flat leaf is now dropped like an absent one, so a group with no set leaves upgrades to null. The fix is in the shared nesting helper and applies to every v0.60.0 upgrader. State already written by v0.60.0 is not rewritten.
- **`unifi_network`: `firewall_zone_id` reaches the controller, so a `guest` network can be created in its zone.** go-unifi's corporate and guest payloads never carried `firewall_zone_id`, so on zone-based-firewall controllers the zone was never set and a `purpose = "guest"` network was stored as `corporate` in the Internal zone, failing the apply with *inconsistent result* on `.purpose` and `.firewall_zone_id`. Fixed by go-unifi v1.37.0 (go-unifi#110) (#605)
- **`unifi_wlan`: an update sends only what the plan changes (#583).** Update used to PUT a whole WLAN built from the plan, so every controller field the provider does not set went out as `false` or empty, and an unknown planned value such as `roaming_assistant_6e.enabled` went out as `false`. Update now encodes the prior state and the plan, takes every unknown planned value from the prior state, and sends only the keys that differ, together with the keys the controller validates with them: a minimum data rate and its flag, the `mac_filter` keys, the `schedule` keys and the keys of each nested object. A plan that changes nothing on the controller sends no request. Changes to `roaming_assistant_na` and `roaming_assistant_6e` now reach the controller, the passphrase the controller echoes no longer enters state, and removing `vlan` fails before any request because no empty value for it is known. `passphrase_wo` is sent on create and when `passphrase_wo_version` changes, no longer on every update.

## [v0.60.0] - 2026-10-26

One breaking change and the fixes that followed it. The headline is the
attribute nesting shipped as v0.60.0-beta.0 on 2026-10-07: groups of flat,
prefix-named attributes across sixteen resources and data sources become
nested objects. Every resource involved bumps its schema version and ships a
state upgrader, so state migrates on the next plan, but **configuration must
change**; the full mapping is below.

Also in this release: assisted roaming on `unifi_wlan` for Network 10.x; a
refresh fix for resources deleted outside Terraform, which failed every plan
with `Missing Resource Identity After Read` on CLIs without resource identity
support (OpenTofu < 1.12, Terraform < 1.12); and three fixes measured on
Network 10.0.x controllers for `unifi_network` and `unifi_setting`.

### ✨ Features

- **`unifi_wlan`: `roaming_assistant_na` and `roaming_assistant_6e`.** UniFi Network 10.x moved assisted roaming from the device's radio table to the WLAN; these nested objects (`enabled`, `rssi`) replace the deprecated device-level `radio_table.assisted_roaming_*` attributes.

### ⚠️ Breaking Changes

- **Prefixed attributes are now nested objects across resources and data sources.** Groups of flat, prefix-named attributes (`lcm_idle_timeout`, `stormctrl_bcast_level`, `ipv6_ra_priority`, …) have been bundled into nested attributes (`lcm = { idle_timeout = … }`, `stormctrl = { bcast = { level = … } }`, `ipv6 = { ra = { priority = … } }`). Every resource involved bumps its schema version and ships a state upgrader, so existing state migrates automatically on the next plan; only configuration needs to change. Leaf names, types, validators and defaults are unchanged (with the exceptions called out below), and `HH:MM` clock times are now validated. The full mapping:
  - `unifi_device` (schema v3): `led_override`/`led_override_color`/`led_override_color_brightness` → `led = { override, color, brightness }`; `stp_version`/`stp_priority` → `stp = { version, priority }`; `lcm_*` → `lcm = { brightness, brightness_override, idle_timeout, idle_timeout_override, night_mode = { begins, ends } }`; inside `port_override`: `dot1x_*` → `dot1x = { ctrl, idle_timeout }`, `egress_rate_limit_kbps[_enabled]` → `egress_rate_limit = { enabled, kbps }`, `lldpmed_*` → `lldpmed = { enabled, notify_enabled }`, `port_security_*` → `port_security = { enabled, mac_address }`, `stormctrl_*` → `stormctrl = { type, bcast = { enabled, level, rate }, mcast = {…}, ucast = {…} }`.
    Inside `port_override`, the value leaves of these groups (`dot1x.ctrl`, `dot1x.idle_timeout`, `egress_rate_limit.kbps`, `port_security.mac_address`, `stormctrl.type` and every `level`/`rate`) are now Optional+Computed rather than Optional-only, so a partially declared group (e.g. `dot1x = { ctrl = "auto" }`) resolves its undeclared leaves from the controller instead of forcing them to null.
  - `unifi_port_profile` (v2): the same `dot1x`, `egress_rate_limit`, `lldpmed`, `port_security` and `stormctrl` objects as `port_override`. `egress_rate_limit`, `port_security` and `stormctrl` are now actually written to and read from the controller (they were previously accepted but never sent); their value leaves are computed from the controller when unset, so disable a feature with `enabled = false` rather than by removing the block.
  - `unifi_wlan` (v2): `wpa_mode`/`wpa_enc` → `wpa = { mode, enc }`; `wpa3_*` → `wpa3 = { support, transition, fast_roaming, enhanced_192 }`; `radius_profile_id`/`radius_mac_auth_enabled` → `radius = { profile_id, mac_auth_enabled }`; `ap_group_ids`/`ap_group_mode` → `ap_group = { ids, mode }`; `schedule[].start_hour`/`start_minute` → `schedule[].start = { hour, minute }`. Following the v0.59.0 fixes, `wpa3.support`, `wpa3.transition` and `wpa.enc` carry no static default and are taken from the controller when unset, so the `wpa` and `wpa3` groups are planned from `ModifyPlan` rather than a schema `Default`.
  - `unifi_firewall_rule` (v1): `src_*` → `source = { network_id, network_type, firewall_group_ids, address, address_ipv6, port, mac }`; `dst_*` → `destination = { … }`; `icmp_typename`/`icmp_v6_typename` → `icmp = { typename, v6_typename }`; `state_*` → `state = { established, invalid, new, related }`.
  - `unifi_firewall_policy` (v2): `icmp_typename`/`icmp_v6_typename` → `icmp = { typename, v6_typename }`; `schedule.time_all_day`/`time_range_start`/`time_range_end` → `schedule.time = { all_day, range = { start, end } }`.
  - `unifi_site_to_site_vpn` (v2): `ike_*` → `ike = { encryption, hash, dh_group, lifetime }`; `esp_*` → `esp = { … }`.
  - `unifi_client_qos_rate` resource (v1) and data source: `qos_rate_max_down`/`qos_rate_max_up` → `qos_rate = { max_down, max_up }` (matching `unifi_client.qos_rate`).
  - `unifi_static_route` (v1): `gateway_device`/`gateway_type` → `gateway = { device, type }`.
  - `unifi_client_info`, `unifi_client_info_list` and `unifi_client_list` data sources: `network_id`/`network_name` → `network = { id, name }`; `last_uplink_*` → `last_uplink = { mac, name, remote_port }`; `last_connection_network_*` → `last_connection_network = { id, name }`; `tx_rate`/`tx_bytes` → `tx = { rate, bytes }`; `rx_rate`/`rx_bytes` → `rx = { rate, bytes }`.
  - `unifi_network` (v2) and data source: `ipv6_*` → `ipv6 = { interface_type, client_address_assignment, static_subnet, aliases, ra = { enabled (was ipv6_ra), priority, preferred_lifetime, valid_lifetime }, pd = { interface, prefixid, start, stop, auto_prefixid_enabled } }`; `dhcp_server.dns_enabled`/`dns_servers` → `dhcp_server.dns = { enabled, servers }`; `dhcp_server.ntp_enabled`/`ntp_servers` → `dhcp_server.ntp = { enabled, servers }`; `dhcp_v6_server.dns_auto`/`dns_servers` → `dhcp_v6_server.dns = { auto, servers }`; data source only: `wan_*` → `wan = { dns, egress_qos, gateway, gateway_v6, ip, netmask, network_group, type, type_v6, username }`.
  - `unifi_setting` (v2): `usg.tcp_*_timeout` → `usg.tcp = { close_timeout, close_wait_timeout, established_timeout, fin_wait_timeout, last_ack_timeout, syn_recv_timeout, syn_sent_timeout, time_wait_timeout }`; `usg.udp_*_timeout` → `usg.udp = { other_timeout, stream_timeout }`; `usg.upnp_*` → `usg.upnp = { enabled, nat_pmp_enabled, secure_mode, wan_interface }`; `usg.geo_ip_filtering_*` → `usg.geo_ip_filtering = { block, countries, enabled, traffic_direction }`; `usg.offload_*` → `usg.offload = { accounting, l2_blocking, sch }`; `mgmt.ssh_*` → `mgmt.ssh = { enabled, keys, username, password, auth_password_enabled }`; `mgmt.auto_upgrade`/`auto_upgrade_hour` → `mgmt.auto_upgrade = { enabled, hour }`; `syslog.netconsole_*` → `syslog.netconsole = { enabled, host, port }`; `syslog.this_controller`/`this_controller_encrypted_only` → `syslog.this_controller = { enabled, encrypted_only }`; `ips.suppression_whitelist`/`suppression_alerts` → `ips.suppression = { whitelist, alerts }`.
  - `unifi_radius_profile` resource (v2) and data source: `interim_update_enabled`/`interim_update_interval` → `interim_update = { enabled, interval }`; `vlan_enabled`/`vlan_wlan_mode` → `vlan = { enabled, wlan_mode }`.
  - `unifi_radius_user` resource (v1, shared with the deprecated `unifi_account`) and data source: `tunnel_type`/`tunnel_medium_type`/`tunnel_config_type` → `tunnel = { type, medium_type, config_type }`. Moving a v0 `unifi_account` into `unifi_radius_user` still works (`moved` blocks).
  - `unifi_vpn_server` (v1): `openvpn.ca_crt`/`ca_key` → `openvpn.ca = { crt, key }`; `openvpn.server_crt`/`server_key` → `openvpn.server = { crt, key }`; `openvpn.shared_client_crt`/`shared_client_key` → `openvpn.shared_client = { crt, key }`.
  - `unifi_wan` (v1): `wan_dslite_remote_host`/`wan_dslite_remote_host_auto` → `dslite = { remote_host, remote_host_auto }`; `dns.ipv6_primary`/`ipv6_secondary`/`ipv6_preference` → `dns.ipv6 = { primary, secondary, preference }`; `dhcpv6.pd_size`/`pd_size_auto` → `dhcpv6.pd = { size, size_auto }`.
  Groups that mix a static default with controller-computed leaves (`unifi_network.ipv6`, `unifi_wlan.radius`, `unifi_setting.syslog.netconsole`) apply the default from `ModifyPlan` rather than a schema `Default`: a nested object Default carrying computed leaves can never equal the prior state, which would make the framework re-plan every other computed attribute of the resource (`firewall_zone_id`, `bandsteering_mode`, …) as `(known after apply)` on every run. A plan-level regression test (`TestPlanUnchangedConfigIsEmpty`) now guards every nested-group resource against that.
  Left flat on purpose: pairs where the prefix is itself a non-boolean leaf (`tx_power`/`tx_power_mode`, `min_rssi`/`min_rssi_enabled`, `passphrase`/`passphrase_wo`, `private_key`/`private_key_wo`, `vlan`/`vlan_enabled`), numbered slots (`priority_queue{1..4}_level`, `ntp_server_{1..4}`), groups whose leaf names would not be valid identifiers (`dtim_6e`, `minimum_data_rate_2g_kbps`), `tagged_networkconf_ids`/`tagged_vlan_mgmt` (the `*_networkconf_id(s)` family), `outlet_enabled`/`outlet_overrides`, `use_usg_*`, and the `radio_table` sub-fields.

---

### 🐛 Bug Fixes

- **Refreshing a resource deleted outside Terraform no longer fails with `Missing Resource Identity After Read` on OpenTofu and Terraform < 1.12.** When the controller no longer had the object, `Read` removed the resource from state without returning a resource identity. terraform-plugin-framework rejects a read response whose identity is null, even one that drops the resource, and the response identity is only pre-filled from the stored one, which CLIs without resource identity support (OpenTofu before 1.12, Terraform before 1.12) never persist. Every out-of-band deletion of `unifi_client`, `unifi_device`, and 19 other identity-bearing resources therefore broke the whole plan instead of being planned as a re-creation (the symptom of #134 again, on the removal path). The removal path now returns the identity rebuilt from the state keys when none was stored, and leaves a stored identity untouched. Resources covered: `unifi_ap_group`, `unifi_bgp`, `unifi_client`, `unifi_client_qos_rate`, `unifi_device`, `unifi_dns_record`, `unifi_dynamic_dns`, `unifi_firewall_group`, `unifi_firewall_policy`, `unifi_firewall_rule`, `unifi_firewall_zone`, `unifi_port_forward`, `unifi_port_profile`, `unifi_power_supervisor`, `unifi_radius_profile`, `unifi_radius_user`, `unifi_site`, `unifi_site_to_site_vpn`, `unifi_static_route`, `unifi_traffic_route` and `unifi_wireguard_peer`.
- **`unifi_network`: `ipv6.interface_type` no longer overwrites the controller's value on an adopted network.** The nested `ipv6` group carries no schema `Default`, but its `ModifyPlan` reproduced the old flat `ipv6_interface_type` default and re-asserted `none` on every plan whose configuration omitted the block, which brought back the overwrite v0.59.0 removed (#550): importing a network with static IPv6 again proposed `static` -> `none`. The default is now applied on create only; once a prior value exists it is kept, matching the leaf's `UseStateForUnknown` and its documentation (#544).
- **`unifi_network`: creating a network without `setting_preference` no longer fails with `api.err.InvalidPayload`.** Since v0.59.0 dropped the attribute's static default (#550) it is unknown on create, and the write path turned that unknown into an empty string, which the controller rejects. The request now omits an unset `setting_preference` so the controller applies its own default; a configured value is sent as before.
- **`unifi_setting`: Region Blocking and IPS suppression work again on controllers without the standalone `usg_geo` and `ips_suppression` documents (Network 10.0.x).** Both writes went only to the standalone keys, which those controllers reject with `api.err.Invalid`; the geo fallback also required the legacy fields to already exist on the `usg` document, which a fresh site never has. When the controller has no standalone document, `usg.geo_ip_filtering` is now merged into the `usg` setting as the flat `geo_ip_filtering_*` fields and `ips.suppression` is merged into the `ips` setting, and both are read back from there. Measured on Network 10.0.162: nested suppression is only accepted when at least one network is listed in `ips.enabled_networks`.

## [v0.59.0] - 2026-10-03

Five fixes to one defect class, each measured against a live controller rather
than inferred from the schema: an `Optional + Computed` attribute that also
carries a static `Default` overwrites whatever the controller holds. The
framework applies defaults (`TransformDefaults`) *before* it runs plan
modifiers (`SchemaModifyPlan`), so the `Default` wins and pairing it with
`UseStateForUnknown` does **not** protect an adopted resource - a point worth
remembering beyond these attributes (#544 tracks the remaining ones).

**If you create resources without declaring these attributes, read the entries
below**: thirteen attributes on `unifi_wlan` and `unifi_network` no longer fall
back to a provider-side constant, so a new SSID or network that relied on one
must now set it explicitly. `unifi_firewall_policy.ip_version` is the exception
- the controller rejects a create without it, so it still defaults to `IPV4`,
but only when the policy is being created. Nothing changes for an existing
resource except that the provider stops proposing to overwrite it.

### 🐛 Bug Fixes

- **`unifi_network`: `setting_preference` and `ipv6_interface_type` no longer overwrite the controller's value on an adopted network.** Same defect as #543 and #546: both were `Optional + Computed` and also carried a static `Default`, and the framework applies defaults (`TransformDefaults`) *before* it runs plan modifiers (`SchemaModifyPlan`), so the `Default` wins. Measured on a live twelve-network site, 11 of 12 networks store `setting_preference = "manual"` against an `auto` default, and 6 of the 9 that report it store `ipv6_interface_type = "static"` against a `none` default - so importing a network proposed **cutting its static IPv6** (`static` -> `none`) and switching it to controller-managed (`manual` -> `auto`), which also resets DHCP guarding. Both defaults are dropped in favour of `UseStateForUnknown`; the read path already normalizes a field the controller omits to `none` / `default` (#414), so nothing else changes. A configuration relying on the old defaults for a **new** network must set them explicitly (#544)
- **`unifi_wlan`: nine more attributes no longer overwrite the controller's value on an adopted SSID, four of them security settings.** Same defect as #543, found by cross-referencing every `Optional + Computed` attribute that also carries a static `Default` against a live six-SSID site: the framework applies defaults (`TransformDefaults`) *before* it runs plan modifiers (`SchemaModifyPlan`), so a `Default` always beats the controller's value for an attribute the configuration does not set. `wpa3_support`, `wpa3_transition`, `pmf_mode`, `bss_transition`, `hide_ssid`, `no2ghz_oui`, `enhanced_iot`, `wlan_band` and `wlan_bands` each disagreed with what the controller actually stores on at least two of the six SSIDs. Measured on a real WPA3 SSID, importing it proposed **turning WPA3 off** (`wpa3_support`, `wpa3_transition` true -> false), **dropping 802.11r roaming** (`bss_transition` true -> false) and **disabling management-frame protection** (`pmf_mode` `optional` -> `disabled`) - a silent security regression, with nothing in the configuration asking for it. All nine defaults are dropped in favour of `UseStateForUnknown`, matching the neighbouring attributes, and the guard test now covers all eleven. A configuration relying on the old defaults for a **new** SSID must set them explicitly (#544)
- **`unifi_device`: a `config_network` change no longer deletes the sibling keys it leaves at their zero value.** `config_network` is a full replace on the controller - a key the PUT body leaves out is *deleted* from the stored object, not left untouched - and go-unifi marked every field `omitempty`, so the fields whose ordinary value *is* the zero value never reached the wire: `bonding_enabled = false` on any switch, and `dns2 = ""` whenever a single resolver is set. Changing `dnssuffix` therefore wrote a body without those two keys, the controller dropped them, and the provider read them back as absent, failing the apply with `Provider produced inconsistent result after apply` and aborting every later change in the same run. Measured on a UCG-Fiber running Network 10.6.106: a write omitting the two keys removed them from the stored object, and re-sending them explicitly restored it. `bonding_enabled`, `dns1`, `dns2`, `dnssuffix` and `gateway` are now always serialized (the controller accepts and stores an empty value for each); `ip`, `netmask` and `type` stay omitted when empty, since a static `config_network` is rejected without them. Verified live: changing `dnssuffix` now leaves `bonding_enabled` and `dns2` intact and the next plan is clean. The `lifecycle { ignore_changes = [config_network] }` workaround can be removed. Requires go-unifi ≥ v1.36.0 (ubiquiti-community/go-unifi#89) (#542)
- **`unifi_firewall_policy`: `ip_version` no longer narrows an adopted policy to IPv4.** The attribute was `Optional + Computed` and also carried a static `Default` of `IPV4`, and the two contracts conflict: the framework applies defaults (`TransformDefaults`) *before* it runs plan modifiers (`SchemaModifyPlan`), so the default wins over `UseStateForUnknown` and an undeclared `ip_version` is planned at `IPV4` whatever the controller holds. Measured on a 372-policy site, 301 policies store `BOTH` and 9 store `IPV6`, so importing almost any policy proposed stripping its IPv6 scope - with nothing in the configuration asking for it. The default cannot simply be dropped either: the controller requires the field on both POST and PUT (`ip_version: must not be null`), so a create with no value fails. It is now applied by a new create-only plan modifier: `IPV4` is still planned when the resource is being created, and the controller's value is held on every subsequent plan (#544)
- **`unifi_wlan`: `group_rekey` and `wpa_enc` no longer overwrite the controller's value on an adopted SSID.** Both were `Optional + Computed` and also carried a static `Default`, and the two contracts conflict: `Optional + Computed` means "take the controller's value when unset", `Default` means "plan this constant", and `Default` wins. So an undeclared attribute was planned at the constant and written on apply. Measured on a six-SSID site, five stored `group_rekey = 0` against a default of `3600` and two stored a `wpa_enc` other than `ccmp`, so a plan proposed turning group rekeying on where it was deliberately disabled and changing the encryption mode - with nothing in the configuration asking for it. Both defaults are dropped, keeping `UseStateForUnknown`, matching the neighbouring attributes. A configuration relying on the old defaults for a **new** SSID must now set them explicitly (#543)

---

## [v0.58.0] - 2026-10-03

### ✨ Features

- **`unifi_setting`: manage Global Switch Settings via the new `global_switch` block** (`stp_version`, `dhcp_snoop`, `jumboframe_enabled`, `dot1x_portctrl_enabled`). Current controllers only honor jumbo frames at the site level: setting `unifi_device.jumboframe_enabled = true` is accepted and then read back as `false`, failing apply with `Provider produced inconsistent result after apply`, so jumbo frames were previously unmanageable. The block is opt-in like the others on `unifi_setting`, all fields are Optional+Computed with `UseStateForUnknown`, and only the fields you set are sent to the controller, so Global Switch options the provider doesn't model (ACL isolation, switch exclusions, link debounce, PoE staging) are left untouched (#513)
- **`unifi_firewall_policy`: expose `match_mac` on the `source` and `destination` blocks.** The controller stores a `match_mac` flag on every policy endpoint that makes the listed `client_macs` match by MAC address rather than by the clients' current IP. The provider neither read nor wrote it, so a policy using MAC matching could not be expressed in Terraform and any update through the provider serialized `match_mac: false`, silently disabling it on the controller. The new attribute is Optional+Computed with a `false` default and is round-tripped on read, so existing configurations plan clean; policies with MAC matching enabled outside Terraform show a diff until the attribute is declared. The v0 to v1 endpoint state upgrader seeds it as `false` and the next refresh overwrites it with the live value (#472)
- **`unifi_setting`: manage Wireless Meshing via the new `connectivity` block** (`enabled`, `mlo_mesh_enabled`, `uplink_type`, `uplink_host`). Turning meshing off on a fully wired site frees the standby mesh radio and doubles the per-band SSID budget: with meshing on, APs reserve a hidden backhaul SSID and allow 4 SSIDs per band instead of 8, so a site rebuilt from code could fail to create its fifth WLAN with `reached the limit of WiFi networks per AP` before this toggle was manageable. The block is opt-in like the others on `unifi_setting`, every field is Optional+Computed with `UseStateForUnknown`, and only the fields you set are written - so the controller-generated mesh SSID and pre-shared key (`x_mesh_essid`, `x_mesh_psk`), and any option the provider does not model, are preserved across updates (#518)
- **`unifi_wan`: manage PPPoE credentials via `username`, `password` and the write-only `password_wo`.** `unifi_wan` accepted `type = "pppoe"` but had no way to set the ISP login, because `wan_username` and `x_wan_password` were absent from go-unifi's curated WAN payload and so never reached the controller. Both now travel, and only when set: an unset attribute keeps the key off the wire, so an imported PPPoE uplink can be managed for its other settings without clearing the login and dropping the connection. `password_wo` (Terraform 1.11+) is used at apply time and never written to state, so it can come from an ephemeral resource - with the trade-off that the provider then cannot detect a password changed outside Terraform, which produces no diff. Requires go-unifi ≥ v1.35.0 (ubiquiti-community/go-unifi#85) (#515)
- **`unifi_wireguard_peer`: manage a peer's pre-shared key via `preshared_key` and the write-only `preshared_key_wo`.** The UI offers it as a Pre-Shared Key toggle on every WireGuard client and the controller stores it, but the resource had no such attribute - and because the peer endpoints are full replaces, a key configured in the UI was silently destroyed by the next apply that touched the peer (verified on Network 10.6.106: a write omitting `preshared_key` removes the stored key). Both attributes are now written only when set, so leaving them unset keeps the key off the wire and preserves whatever the controller holds. `preshared_key_wo` (Terraform 1.11+) is used at apply time and never written to state, with the trade-off that the provider cannot then detect a key changed outside Terraform. Requires go-unifi ≥ v1.35.0 (ubiquiti-community/go-unifi#86) (#490)
- **`unifi_firewall_policy`: match on region via the new `regions` attribute on `source` and `destination`.** Zone-based policies that filter by country (`matching_target = "REGION"`) could not be expressed: neither the schema nor go-unifi carried the field, so such a policy had to be left out of Terraform entirely. `matching_target` now accepts `REGION`, and `regions` takes a list of two-letter country codes, round-tripped from the controller in both directions. Two controller constraints are worth knowing: `REGION` is only valid on an external zone, and a write that leaves the list empty is rejected with `api.err.EmptyFirewallSourceRegions` - so an imported region policy was never silently losing its country list, contrary to the original report; an apply that dropped the list failed outright instead. Requires go-unifi ≥ v1.35.0 (ubiquiti-community/go-unifi#87) (#492)
- **`unifi_setting`: manage Client Device Isolation via `global_switch.acl_device_isolation`.** The "Device Isolation (ACL)" toggle under Settings > Networks is the `acl_device_isolation` list on the site's `global_switch` setting: the network IDs whose devices may not talk to each other. It is a switch ACL, so it covers same-network traffic *across* access points - which neither `unifi_wlan.l2_isolation` (one access point) nor `unifi_network.network_isolation` (between networks) reaches. Previously it could only be set in the UI, so a change there produced no plan diff and drift went unnoticed. The list round-trips, an explicitly empty list clears the setting, and an unmanaged one stays off the wire so isolation configured outside Terraform survives an unrelated change to the block. Note the controller only offers this for networks routed by a UniFi gateway or L3 switch, and rejects an unsupported network rather than ignoring it (#509)
- **`unifi_site_to_site_vpn`: accept a hostname as `peer_ip`, and manage the IKE identifiers.** `peer_ip` was typed as an IPv4 address, so a tunnel whose peer is configured by hostname (a peer behind dynamic DNS, which the controller stores verbatim) could not even be refreshed: `terraform import` failed with `Invalid IPv4 Address String Value` before any configuration was compared. It is now a string accepting either an address or a hostname. The new `local_identifier`, `local_identifier_enabled`, `remote_identifier` and `remote_identifier_enabled` attributes expose the IKE peer-authentication identifiers the UI offers; setting an identifier enables it, as the UI does, and an explicit `*_enabled` flag overrides that. Unmanaged identifiers stay off the wire. Requires go-unifi ≥ v1.35.0 (ubiquiti-community/go-unifi#88), which adds the four fields to the site-vpn payload - they were absent from it, so they were never written **and** never cleared (#484)

### ⚠️ Deprecations

- **`unifi_device`: `radio_table`'s `assisted_roaming_enabled` and `assisted_roaming_rssi` are deprecated and no longer applied.** UniFi removed 802.11k assisted roaming from the device radio table: the fields are absent from the controller API and from the firmware's own field definitions as of Network 10.6 (verified against the 10.6.106 field set, where the sibling radio fields `min_rssi`, `maxsta` and `sens_level` are all still present), and a UCG-Fiber on 10.6.106 reports neither key on any radio. Both attributes keep their schema entry so existing configurations still parse, but they now read back as null, are no longer sent in the device update PUT, and are no longer range-validated. Remove them from your configuration; they will be dropped in a future release
- **`unifi_wlan`: `bandsteering_mode` is deprecated and no longer applied.** UniFi moved band steering off the WLAN object: the field is absent from the controller's WLAN field definitions as of Network 10.6 while still present on the device, so the setting now lives on `unifi_device`'s `bandsteering_mode`. The attribute keeps its schema entry so existing configurations still parse, but it is neither read nor written and always reads back null. Set it on `unifi_device` instead

### 🐛 Bug Fixes

- **`unifi_port_profile`: `forward = "customize"` on an untagged native network now fails at plan time instead of leaving the resource tainted.** The controller accepts such a profile and then stores `forward = "all"`, so the post-apply read disagreed with the plan: Create failed with `Provider produced inconsistent result after apply`, the resource was marked tainted, and every later apply destroyed, recreated and failed identically - the configuration could never converge. The provider now checks the native network's VLAN id while planning and rejects the combination with the reason and both ways out (set `forward = "all"`, or point `native_networkconf_id` at a tagged network). A lookup failure does not block the plan, and an unresolved native network is left to the apply (#496)
- **`unifi_setting`: managing part of the `ips` or `usg` block no longer disables everything else in it.** Both blocks built their outgoing document from the Terraform model alone, and every boolean on go-unifi's `settings.Ips` and `settings.Usg` serializes without `omitempty` - so an attribute the configuration did not manage was written as `false`. Managing only `ips_mode` therefore switched off an existing honeypot, the content-filtering blocking page, memory optimisation and torrent restriction, and the `usg` block did the same across twenty flags (FTP/GRE/H.323 helpers, broadcast ping, LLDP, mDNS and the rest). Both write paths now read the live setting document first and overlay only the attributes present in configuration, so unmanaged options keep their controller values (#493)
- **`unifi_network`: adopting a network by import no longer switches auto-scaling and LTE-LAN on.** `auto_scale` and `lte_lan` were declared with a schema default of `true`, but the controller stores no default for either: a network created without the keys comes back without them, while a network written even once carries an explicit value (verified on Network 10.6.106 - a freshly created network has neither key, all eight pre-existing networks on the same site have both, set to `false`). So importing a network that had these off planned `false -> true`, and because both values were unconditionally serialized into the update PUT, `apply` turned the features on - with the diff attributed to a default the user never wrote. Both attributes are now `Optional + Computed` with no default and `UseStateForUnknown`: left unset they stay off the wire entirely and the controller's value is preserved; set explicitly, `false` included, they are sent as before. Requires go-unifi ≥ v1.35.0, where the two fields became tri-state pointers (ubiquiti-community/go-unifi#84). Importing an existing corporate network now reaches a strictly empty plan (#524)
- **`unifi_network`: importing a `vlan-only` network no longer plans `auto_scale`, `internet_access`, `lte_lan` and `setting_preference` forever.** Same root cause as #414 (fixed in #415 for `gateway_type` / `ipv6_interface_type`): the controller omits these fields for a `vlan-only` network, and the read path copied them from the prior model, which on import carries nothing but the ID. They stayed null while the schema defaults are `true` / `"auto"`, so every ordinary plan proposed an in-place update and import-first adoption could never reach a strict no-op - `lifecycle { ignore_changes }` does not suppress it, because the default is applied to the null config value after the prior state is substituted. A null or unknown prior value now resolves to the documented default; an explicitly configured value, `false` included, is preserved. Read-side only, with no change to what is written to the controller. `lte_lan` has no schema `Default`, so it falls back to the `true` its documentation promises (#517)
- **`unifi_port_profile`: a configured storm-control, rate-limit or priority-queue value no longer leaves the resource tainted.** `egress_rate_limit_kbps`, `egress_rate_limit_kbps_enabled`, the four `priority_queue*_level` attributes and the ten `stormctrl_*` attributes were hardcoded to null/false on read, whatever the controller actually held, so any configured value failed the post-apply consistency check with `Provider produced inconsistent result after apply`. The profile was created on the controller and recorded in state, but Terraform marked it tainted and the next apply destroyed, recreated and failed identically - the configuration could never converge. All sixteen are now round-tripped from the controller, and an attribute the controller does not hold still reads back null rather than zero (#496)
- **`unifi_network`: `firewall_zone_id` no longer shows `-> (known after apply)` on every plan.** The attribute is `Optional + Computed` with no plan modifier, so the framework re-planned it as unknown on any update whose configuration left it unset. `ModifyPlan` already pinned it back, but only when the prior state was null - the case for controllers without zone-based firewalling. On a ZBF controller, where the controller assigns a zone on first apply, the state is always populated, so the unknown survived and made every follow-up plan non-empty. The plan is now pinned to the prior state value whenever the configuration declares none, which covers both cases. The `dhcp_relay` acceptance test no longer needs its zone-based-firewall precheck as a result. The code change shipped in #526; this adds the changelog entry it was missing (#519)
- **`unifi_device`: carry every configurable field into the update PUT.** `stp_version`, `stp_priority`, `outlet_overrides`, `outlet_enabled`, the `lcm_*` display settings, `poe_mode`, `locked`, `disabled`, `bandsteering_mode`, `flowctrl_enabled`, `jumboframe_enabled`, `outdoor_mode_override`, `volume` and `x_baresip_password` were converted from the plan but never copied into the minimal body sent on update, so the controller kept its previous values and the post-apply read failed with `Provider produced inconsistent result after apply` (for example `stp_priority` staying at `32768` after planning `4096`). All of them are now included. Every one of these fields is `omitempty` in go-unifi, so attributes that are not declared stay off the wire and existing configurations are unaffected (#476, #510)
- **CI: stop the nightly acceptance run failing on `TestAccDeviceFramework_radioTable`.** The test declared an `na` (5 GHz) radio on `00:15:6d:00:00:01`, which the compose controller simulates as a **U2O** - a single-band device whose `radio_table` holds only an `ng` entry. With no matching entry to echo the controller-required radio name from, the PUT was rejected with a bare `api.err.Invalid (400)` and the failure was attributed to whichever change had merged last. The simulated APs also populate `radio_table` asynchronously after adoption (and often not at all), which is why the same commit passed and failed on consecutive nightly runs. The test now checks the target device actually exposes the radios it configures and skips with the reason when it does not, so radio coverage is only claimed where the hardware provides it
- **`unifi_device`: apply per-device management IP and DNS changes from `config_network`.** The Terraform configuration was converted into `DeviceConfigNetwork` but dropped when assembling the minimal update payload, so the controller kept its previous values and the post-apply read could fail with `Provider produced inconsistent result after apply`. The update payload now includes the configured management network settings, including `dns1` and `dns2`; an unset block stays omitted (#482)

---

## [v0.57.0] - 2026-09-29

### ✨ Features

- **`unifi_firewall_policy`: expose the "Match Opposite" (invert) toggles.** New `match_opposite_ips`, `match_opposite_networks` and `match_opposite_ports` attributes on the `source` and `destination` blocks, plus a top-level `match_opposite_protocol`, map 1:1 to the controller's `match_opposite_*` flags — the "Match Opposite" switches in the UI that make an endpoint match everything *except* the listed networks/IPs/ports (or protocol). Previously the provider neither read nor wrote these flags, so a policy inverted in the UI could not be expressed in Terraform and any update through the provider silently reset the inversion to `false`. All four are Optional+Computed with a `false` default and are round-tripped from the controller on read, so existing configurations plan clean; policies inverted outside Terraform now show a diff until the attribute is declared. The v0→v1 endpoint state upgrader seeds the new fields as `false` (refresh overwrites them with the live values)

### 🐛 Bug Fixes

- **`unifi_network`: collapse duplicate DHCP NTP servers returned by the controller.** UniFi can store a single configured server in both DHCP NTP fields, causing `dhcp_server.ntp_servers` to read back with duplicate entries and produce inconsistent-result errors or persistent drift. Both the resource and data source now return unique servers in their original order; the resource continues to preserve the distinction between an unset list and an explicitly empty list (#477)
- **Fix every plan failing under OpenTofu after upgrading from v0.55.0 with `attribute "site" is required`.** v0.56.0 added `site` (and `network_id` on `unifi_wireguard_peer`) to the resource identity of 21 resources without bumping the identity schema version. Terraform decodes the old `{"id"}` identity with the new attributes null, but OpenTofu requires every attribute of the current identity schema to be present, so `unifi_dns_record`, `unifi_firewall_group`, `unifi_network`, `unifi_port_forward` and `unifi_wan` failed directly and their dependents were skipped. The identity schema of `ap_group`, `client_qos_rate`, `dns_record`, `firewall_group`, `firewall_policy`, `firewall_rule`, `firewall_zone`, `network`, `port_forward`, `port_profile`, `power_supervisor`, `radius_profile`, `radius_user`, `site_to_site_vpn`, `static_route`, `traffic_route`, `vpn_client`, `vpn_server`, `wan`, `wireguard_peer` and `wlan` is now at version 1, with a shared upgrader that carries stored values over and fills a missing `site` from the provider's configured site. No configuration or state changes are needed. A resource whose `site` differs from the provider's site gets the provider's site in its upgraded identity. A `unifi_wireguard_peer` identity written before v0.56.0 keeps a null `network_id`, since an identity upgrader cannot see state; plans are unaffected because Read takes `network_id` from state (#506)
- **`unifi_port_profile`: an explicitly empty `port_security_mac_address` no longer fails apply with `Provider produced inconsistent result after apply`.** The controller stores a profile whose Port State is Disabled as `port_security_enabled = true` with an empty MAC allowlist, so no device can pass. The read turned an empty allowlist from the controller into `null`, so a configured `[]` could not be kept in state and both create and update failed, although the controller had accepted the write. An explicitly empty set now reads back as `[]`, an unset attribute still reads as `null`, and addresses the controller reports are adopted as before. To disable ports through a profile, set `port_security_enabled = true` with `port_security_mac_address = []`: `forward = "disabled"` alone leaves the port Active (#470)
- **`unifi_firewall_policy`: fix `Provider produced inconsistent result after apply` when UniFi renumbers a policy's `index`.** The controller can renumber remaining policies when siblings are deleted during the same apply. The computed, read-only `index` no longer uses `UseStateForUnknown`, allowing an updated policy's post-apply read to refresh the controller-assigned value instead of comparing it against a stale index pinned in the plan (#348, #473)

## [v0.56.1] - 2026-09-24

### 🐛 Bug Fixes

- **`unifi_device`: fix `terraform plan` failing after upgrading from v0.55.0 with `failed to decode identity: unsupported attribute "id"`.** v0.56.0 changed the `unifi_device` resource identity key from the controller device `id` to the device `mac` without bumping the identity schema version, so every state holding a `unifi_device` written by v0.55.0 or earlier failed to plan. The identity schema is now at version 1 with an upgrader for version 0 identities, which exist in two shapes: a `{"mac"}` identity written by v0.56.0 is carried over, and an `{"id"}` identity written by earlier versions is rebuilt from the state's `mac` attribute on the next refresh. No configuration or state changes are needed, and states already written by v0.56.0 keep working. Other resources whose identity only gained an optional `site` (or `network_id`) attribute in v0.56.0 were not affected (#502, #504)

## [v0.56.0] - 2026-09-23

### ✨ Features

- **`unifi_wlan`: 5 GHz and 6 GHz roaming assistants via the new `roaming_assistant_na` and `roaming_assistant_6e` attributes.** UniFi Network 10.x moved assisted roaming from the device's radio table onto the WLAN and added a 6 GHz variant. Each is a nested object of `enabled` and `rssi` (validated `-80`..`-60` for 5 GHz, `-90`..`-70` for 6 GHz), replacing the now-deprecated `unifi_device` `radio_table.assisted_roaming_*` attributes. Following the rules for groups whose leaves the controller computes, the objects carry no defaults at any level and use `UseStateForUnknown`, so an unchanged configuration still plans empty.

- **`unifi_wlan`: per-SSID band steering via the new `bandsteering_mode` attribute** (`off` | `equal` | `prefer_5g`). Modern controllers expose band steering on the wlanconf record, and on WiFi 6/7 access points this per-SSID control has replaced the legacy device-level one (still available as `unifi_device.bandsteering_mode`), so band steering was previously unmanageable on that hardware. Optional+Computed with value validation; the value is echoed from the controller on read, stays entirely off the wire when unset, and on controllers without per-SSID band steering (which accept and ignore the key) the declared value is kept in state instead of failing the apply with an inconsistent-result error. Requires go-unifi with `WLAN.BandsteeringMode` (go-unifi#72) (#388). **Superseded within this same release:** the go-unifi v1.34.1 upgrade tracks Network 10.x, which moved band steering back to the access point, so this attribute is now a deprecated no-op — see Breaking Changes

### 🐛 Bug Fixes

- **`unifi_client_list` / `unifi_client_info_list`: client enrichment no longer fails with `cannot unmarshal number into Go struct field .1.channel_width of type string`.** The controller reports a client's `channel_width` quoted for some clients and bare for others, which failed the whole list decode and silently skipped enrichment for every client. Fixed upstream in go-unifi v1.34.1 and picked up by the go.mod bump.
- **`unifi_setting`: IPS suppression and USG Region Blocking keep working on both controller generations after the v10 model upgrade.** The v10 models dropped `Ips.Suppression` and `Usg.GeoIPFiltering*`, which would have left older controllers — the ones that store this data on the `ips` and `usg` settings rather than under the standalone `ips_suppression` / `usg_geo` keys — silently unable to read or write it. Both paths are preserved: the legacy fields are now read from, and written back to, the raw settings.

- **`unifi_device`: state carrying the earlier `id`-keyed resource identity no longer fails every plan with `failed to decode identity: unsupported attribute "id"`.** The identity-based import work renamed the device identity attribute from the controller's internal `id` to `mac` without versioning the identity schema, so Terraform could not decode identities written by builds that used `id`. The identity schema is now version 1 with an upgrader that resolves the stored `id` to the device's MAC through the controller.
- **`unifi_device`: `stp.version` / `stp.priority` are now sent in the update PUT.** The minimal update body never carried the STP fields, so changing the bridge priority planned cleanly but never reached the controller and the post-apply read failed with an inconsistent result (#476).
- **Build: pin go-unifi back to the pre-v10.x-regeneration pseudo-version.** The dependabot bump to go-unifi v1.34.0 (which regenerated the models for controller v10.x) removed and reshaped types the provider still uses (`DeviceRadioTable.AssistedRoaming*`, `Network.DHCPDDNS1..4`, the IPS suppression and USG geo-filtering settings), so `main` had not compiled since 2026-08-28. Adapting to the v10.x models is a separate migration.
- **`unifi_network`: `dhcp_server.dns_servers`, `dhcp_server.ntp_servers`, and `dhcp_server.wins.addresses` can now be set back to empty.** Two halves made an explicit `[]` impossible. Read collapsed an empty controller response to `null` while the plan held `[]`, failing apply with "provider produced inconsistent result after apply"; the readback now mirrors the previous value's null-ness, so `[]` round-trips as `[]` and never-configured stays `null`. And on the wire, go-unifi tagged `dhcpd_dns_1..4` with `omitempty` and squashed a pointer-to-empty `dhcpd_ntp_1..2` to nil, so the clearing PUT silently omitted the fields and the controller (whose networkconf PUT keeps omitted fields) retained the old servers — fixed upstream in go-unifi#73, picked up by the go.mod bump. Because corporate/guest updates now serialize those fields unconditionally, updates on networks whose configuration does not manage the `dhcp_server` block preserve the controller's current DHCP options (range, lease time, DNS/NTP/WINS, boot fields) by reading the network first, the same pattern #439 introduced for `dhcp_guarding` (#429)
- **`unifi_wlan`: creating a WLAN with `"6g"` in `wlan_bands` no longer fails with `Provider produced inconsistent result after apply`.** The provider marshals the full declared band list — `6g` included — on both create and update, but some controllers (observed on Network 10.4.x) silently drop `6g` from the initial create response while accepting the identical payload on a subsequent update; the reporter's manual workaround (create without `6g`, then add it) confirmed the asymmetry. `Create` now compares the controller's response against the requested band list and, when a band was dropped, immediately re-asserts the intended configuration with a single follow-up update — the created WLAN carries all declared bands in one `terraform apply`. If the controller refuses the band even then, the apply now fails with an actionable diagnostic (6GHz gating: WPA3/SAE with PMF, 6GHz-capable APs) instead of the cryptic consistency error, and the created WLAN is tracked in state as tainted rather than orphaned on the controller (#406)
- **`unifi_device`: fix declared `radio_table` rejecting every update with `api.err.InvalidPayload` (400).** A radio_table entry declared with only some sub-fields (e.g. `radio`/`channel`/`ht`/`tx_power_mode`) leaves the rest Unknown — not Null — in the plan, and `ValueInt64Pointer()` maps Unknown to a pointer at the Go zero value, so every undeclared numeric sub-field went out as a literal `0` (`"antenna_gain":0,"min_rssi":0,"sens_level":0,…`), which the controller rejects; and simply omitting them is not enough, because the controller requires each entry to carry the hardware-assigned radio `name` and fails with `api.err.MissingValue` (key `radio`) without it. Unknown sub-fields now stay off the wire like Null, hardware-derived fields the practitioner left unset (`name`, `antenna_gain`, `antenna_id`, channel/width/power when undeclared) are echoed from the device's current radio table so controller-required values are always present, and the post-apply state keeps the declared list's count/order/values, resolving only the undeclared sub-fields from the controller. As part of the same diff-hygiene class, an empty `port_overrides` now mirrors the device's existing representation (null vs `[]`) instead of always sending `[]`, which manufactured a spurious `null→[]` change that some controllers reject on devices without ports (#427)
- **`unifi_setting.ips`: `suppression_alerts` / `suppression_whitelist` are now actually saved on current controllers instead of producing a perpetual diff.** Newer controllers (observed on Network 10.4.x) no longer store IPS suppression nested inside the `ips` setting: the `set/setting/ips` endpoint silently drops the nested `suppression` field and the data lives under the standalone `ips_suppression` setting key, so the provider's writes never landed and every plan re-showed the whole list. The provider now re-reads the `ips` setting after writing it; when the controller did not persist the nested field, it writes the entries to the `ips_suppression` setting (and refresh reads them back from there). Controllers that still nest suppression under `ips` keep using the nested path unchanged, and controllers that support neither shape now fail loudly instead of drifting silently (#381)
- **`unifi_setting.usg`: `geo_ip_filtering_*` now actually configures Region Blocking on current controllers instead of applying without effect.** Newer controllers (observed on Network 10.4.x) ignore the `geo_ip_filtering_*` fields on the `usg` setting: the live Region Blocking configuration is stored under the standalone `usg_geo` setting key (as `ip_filtering.{action,countries,enabled,traffic_direction}`), so applies never changed anything and OpenTofu/Terraform reported an inconsistent result. The provider now also writes the configured fields to `usg_geo` (mapping `geo_ip_filtering_block` to `action`), treats a stored `usg_geo` setting as authoritative on refresh, and keeps existing configurations working unchanged on older controllers that reject the `usg_geo` key and persist the fields on `usg` itself — no configuration changes needed on either controller generation (#374)

- **`unifi_network`: stop `ip_aliases` and `nat_outbound_ip_addresses` always failing apply with "provider produced inconsistent result after apply".** `Read` hardcoded both attributes to `null` regardless of what the API returned, so any network with a non-empty value configured failed every apply, unconditionally. Both now round-trip from the controller's response. `ipv6_aliases` remains unsupported — go-unifi's `Network` struct has no field for it even though the controller accepts and returns it — but a configured value is now rejected with a clear error at plan time instead of failing apply with a confusing inconsistent-result error (#413)
- **`unifi_client`: fix every in-place update failing with `Provider produced inconsistent result after apply: .last_ip`.** `last_ip` and `hostname` are values the controller reports from live observation, not derived from any configured attribute, yet both used `UseStateForUnknown`. That plan modifier pins the *planned* value to the prior state whenever config doesn't set the attribute — appropriate for values that only change when the practitioner changes them, but wrong here, since the controller can legitimately report a new value between plan and apply (the client re-associates, a DHCP lease renews, etc.). Terraform then requires the applied value to exactly match the pinned plan value, so any update — regardless of which attribute actually changed — failed once `last_ip` or `hostname` drifted. Both are now plain `Computed` attributes that plan as `(known after apply)` on update, so the real post-apply value from the controller is always accepted (#428)
- **`unifi_network`: make `dhcp_guarding` actually take effect on `corporate`/`guest`/`vlan-only` networks.** Two independent drops hid `dhcp_guarding` from the controller. First, go-unifi historically only marshaled `dhcpd_ip_1..3` for `purpose = "vlan-only"` networks — fixed upstream (go-unifi#68) and already picked up by the go-unifi bump on main, which serializes them for `corporate` and `guest` too. Second — and still present until now — the provider defaults `setting_preference` to `auto`, and the controller force-resets `dhcpguard_enabled` to `false` on any write to an auto-managed network, so guarding either silently never took effect or apply failed with `Provider produced inconsistent result after apply: .dhcp_guarding.enabled`. `ModifyPlan` now pins `setting_preference` to `manual` whenever `dhcp_guarding.enabled` is planned `true` on a `corporate`/`guest` network (vlan-only networks keep guarding under `auto`) and the practitioner has not set `setting_preference` explicitly, mirroring the existing DHCP relay behavior; an explicit `setting_preference = "auto"` combined with enabled guarding now gets a plan-time warning explaining the controller will reset it. Also fixes the perpetual non-empty plan this pinning previously caused for DHCP relay networks on controllers without zone-based firewalling: the `setting_preference` default flapping `auto`→`manual` made every plan an update, which re-planned the null `firewall_zone_id` as `(known after apply)` forever; `ModifyPlan` now pins the plan back to null when neither state nor config carry a zone (#419)

- **`unifi_network`: stop updates silently disabling DHCP guarding configured outside Terraform.** The update PUT is assembled from the Terraform model alone, so when the `dhcp_guarding` block is absent from configuration the body carries `dhcpguard_enabled: false` (with the trusted-server fields empty or, for corporate/guest networks on current go-unifi, absent from the wire entirely) — any unrelated update (changing the DHCP pool, DNS, anything) wiped guarding that was enabled on the controller, with no plan diff and no error. When the block is unmanaged the provider now reads the network first and carries the controller's current guarding fields through the update; removing the block therefore preserves guarding rather than disabling it — disable explicitly with `enabled = false`. Managing `dhcp_guarding` end-to-end additionally requires go-unifi to marshal `dhcpd_ip_1..3` for corporate/guest networks (go-unifi#68) — without that fix the controller rejects an enabled guard with `api.err.MissingIPAddress` (#439)

- **`unifi_device`: pin down and guard the fix that stops zero declared `port_override` blocks wiping live switch overrides.** A switch with live controller-side overrides, updated while config declares zero `port_override` blocks (e.g. a name-only change), must send the controller's current overrides unchanged — not `port_overrides: null` (rejected by some controllers with `api.err.InvalidPayload`, 400) and not `[]` (which would silently reset every live override, #436 is only safe when the device truly has none). This behavior already existed in `updateDevice` but was untested and duplicated across an `if`/`else`; it is now a single `resolvePortOverridesForUpdate` helper with direct regression coverage (#438)
- **`unifi_device`: stop a declared `port_override` stripping settings from every port on the device.** `op_mode` is only written when it is not `"switch"` (gateways reject it, #213) and `DevicePortOverrides.OpMode` is `omitempty`, so declaring a port that carries `op_mode: "switch"` on the controller produced an entry with the field missing. `UpdateDevice` PUTs `getDeviceDiff(existing, target)` and compares `port_overrides` as a single JSON value, so that one difference sent the whole array — full-replaced from a copy round-tripped through `DevicePortOverrides`, which drops the fields it does not model (`stp_edge_state`, `stp_bpdu_guard_enabled`, `multicast_router_mode`, `sd_wan_underlay_port`) and every field at its zero value. Undeclared ports were stripped along with declared ones, the plan showed nothing, and the apply reported success. The merge now carries a controller-side `op_mode` forward onto the declared entry, so the marshalled array stays identical and nothing is written; a config-supplied non-`switch` `op_mode` still wins, and no value is ever sourced from config, so #213 stays fixed (#430, #266, #213)
- **`unifi_setting.ntp`: stop empty NTP server slots causing perpetual diffs or inconsistent results.** The controller stores unused `ntp_server_1..4` values as empty strings, but the provider read them back as `null`, conflicting with an explicitly configured `""`. The server attributes now preserve prior state during unrelated plans and normalize controller empty strings to known empty Terraform values (#382)

## [v0.55.0] - 2026-07-10

### ✨ Features

- **`unifi_ap_group`: manage AP group membership.** Full CRUD, complementing the existing read-only data source. Which APs belong to a group was fixed in the controller UI: the data source could read a group, but nothing could create or edit one, so `unifi_wlan.ap_group_ids` could only reference groups built by hand. The resource writes membership through the v2 `apgroups` API. `device_macs` reuses the `unifi_client` MAC type, so `AA-BB-…` and `aa:bb:…` read back equal rather than churning the plan on every refresh. Import takes the group ID, or `site:id` for a non-default site (#359, go-unifi#52).

### 🐛 Bug Fixes

- **`unifi_firewall_policy`: fix creating a policy that matches an IP group failing with `api.err.EmptyFirewallDestinationIps` (400).** A `source`/`destination` referencing an address group via `ip_group_id` (#316) must be sent with `matching_target_type = "OBJECT"`, but the #293 derivation back-filled an empty type as `SPECIFIC` for any non-ANY match — and on create the type is never controller-assigned, so every create with `ip_group_id` was rejected and only literal `ips` worked. A group reference now derives `OBJECT`, also overriding a stale `""`/`"ANY"`/`"SPECIFIC"` carried in state so switching an existing policy from literal `ips` to a group reference works on update too; a controller-assigned `OBJECT`/`LIST` is still preserved (#365, #316, #293)
- **`unifi_device`: carry `switch_vlan_enabled`, `radio_table[].vwire_enabled`, and `mesh_sta_vap_enabled` in the update PUT.** The update PUT was assembled from a minimal `Device` that dropped several configured fields, so the controller never received them and every apply that set one failed with `inconsistent result after apply` (`was cty.True, but now cty.False`). Fixed for: `switch_vlan_enabled` (the "Port VLAN" toggle, e.g. an AP with a built-in switch, where the toggle is what makes VLAN tagging take effect on the built-in ports); `radio_table[].vwire_enabled` (the "Mesh Parent" toggle — the whole `radio_table` was omitted from the minimal PUT, dropping every radio sub-field); and `mesh_sta_vap_enabled` (the "Mesh Connect" toggle, newly added to the `unifi_device` schema as an `Optional + Computed` bool). All are now carried in the PUT body when configured. `omitempty` (at every level, including `radio_table`) keeps a `false`/empty off the wire, so it never disturbs the controller default. Verified against a real controller (#363)
- **`unifi_device` / `unifi_setting`: stop controller-managed lists churning to "known after apply" on unrelated edits.** Several `Optional + Computed` lists were replanned as `(known after apply)` whenever any other field on the same resource changed — a spurious diff (the same class as #338). They now use `UseStateForUnknown`, keeping their prior value unless explicitly changed: `unifi_device` `radio_table` and `outlet_overrides`, and `unifi_setting` `contents` (syslog facilities), `server_names` (DoH), `enabled_categories` / `enabled_networks` (IPS), and `network_ids` (IGMP snooping).
- **`unifi_ap_group`: allow empty membership and stop empty groups reading back as `null`.** `device_macs` was `Required` with a `SizeAtLeast(1)` validator, and the read mapped an empty member list to `SetNull` — so a group the controller legitimately allows to have zero members (the API returns 201 for an empty membership) could not be authored, and importing one surfaced as an empty-vs-`null` inconsistency. `device_macs` now accepts an empty set and reads empty back as an empty set. The built-in default "All APs" group (which the controller marks read-only) is documented as non-editable through the resource.

## [v0.54.1] - 2026-07-05

### 🐛 Bug Fixes

- **`unifi_radius_profile`: make `auth_server` / `acct_server` `ip` optional so the default profile can be imported.** The controller-managed default RADIUS profile (created when a gateway RADIUS/VPN service is enabled, with `use_usg_auth_server = true`) returns a server entry without an IP. `ip` was `Required`, so re-declaring an imported profile failed with `The argument "ip" is required`, and an empty IP read back as `""` instead of null. `ip` is now `Optional` and an absent IP maps to null, so the default profile round-trips cleanly (#356)

## [v0.54.0] - 2026-07-02

### ✨ Features

- **`unifi_network`: expose the network `purpose` (`corporate`, `guest`, `vlan-only`).** A new `Optional + Computed` attribute. The provider previously hard-coded `corporate` (or `vlan-only` for a `third_party_gateway`), so a `guest` network could not be authored and a controller-assigned guest purpose was silently fought on every apply. `purpose` is now sent when configured and read back from the controller. **Note:** on Zone-Based-Firewall controllers the purpose is coupled to the firewall zone — a `guest` network only keeps `purpose = "guest"` while it belongs to the guest/Hotspot zone (assign it there via `unifi_firewall_zone`); placed in a non-guest zone the controller rewrites it back to `corporate`. `third_party_gateway = true` still forces `vlan-only` for backward compatibility (#276)
- **`unifi_firewall_policy`: make `connection_state_type` / `connection_states` author-settable.** Both attributes were `Computed`-only, so setting them returned `Invalid Configuration for Read-Only Attribute` — you could not author a policy scoped to a specific connection state. They are now `Optional + Computed`: leave them unset and the controller manages them as before, or set `connection_state_type = "CUSTOM"` with `connection_states = ["NEW", …]` (or `RESPOND_ONLY`) to author, for example, a `NEW`-only logging/deny policy that coexists with stateful returns in a zone-based firewall. Values are validated (`ALL`/`RESPOND_ONLY`/`CUSTOM`; states `NEW`/`ESTABLISHED`/`RELATED`/`INVALID`) and still round-trip on update (#351)
- **`unifi_wan`: expose `networkgroup` (`WAN`, `WAN2`, …).** A new computed-by-default attribute identifying which WAN group an interface belongs to. The provider previously hard-coded `wan_networkgroup`/`attr_hidden_id` to `WAN`, so updating a **secondary** uplink (`WAN2`) collided with the primary and the controller rejected the PUT (`api.err.WanConfigurationForNetworkGroupAlreadyExists`). The group is now read from the controller and preserved in the update payload (`UseStateForUnknown`, so an imported `WAN2` needs no explicit config), making multi-WAN setups manageable (#334)

### 🐛 Bug Fixes

- **`unifi_network`: fix `inconsistent result after apply` on `multicast_dns` for non-vlan-only networks.** Some controllers (notably UniFi OS gateways) ignore the per-network `mdns_enabled` flag and always store `false`, so a configured `true` conflicted with the post-apply read. The corporate-network read path now preserves the configured value (the vlan-only path already did), falling back to the controller's value only when it was left unset (#282)
- **`unifi_wan`: fix `inconsistent result after apply` on `wan_dslite_remote_host_auto`.** The controller can force this field back to `true` server-side, so the post-apply read conflicted with a user-configured `false`. The create/update paths now re-assert the configured DS-Lite values on the post-apply state (the update path applied its write-preserve before the API round-trip, so the controller value won); the next refresh still reconciles with the controller (#281)
- **`unifi_firewall_policy`: stop `source`/`destination` match lists churning to "known after apply" on unrelated edits.** Changing any other field (e.g. `index` or `protocol`) replanned `network_ids`, `client_macs`, `ips` and `web_domains` as `(known after apply)` — showing a spurious diff and risking the controller recomputing them. These Computed attributes now use `UseStateForUnknown`, so they keep their prior value unless explicitly changed (#338)
- **`unifi_device`: fix LED updates failing with `inconsistent result after apply`.** The update PUT body was assembled as a minimal device that dropped the LED override fields (`led_override`, `led_override_color`, `led_override_color_brightness`), so the controller kept the old values and the post-apply read conflicted with the plan. They are now included in the PUT, and — because the controller applies LED changes to APs asynchronously — the update path also re-asserts the planned LED values on the post-apply state, leaving the next refresh to reconcile with the controller (#337)
- **`unifi_device`: fix `mgmt_network_id` (Network Override) never persisting.** The update PUT was assembled from a minimal `Device` that dropped a configured `mgmt_network_id`, so the controller never received it: every apply that set it failed with `inconsistent result after apply`, and the per-device management VLAN could not be set through the provider. The field is now carried in the PUT body when configured. `omitempty` keeps a null value off the wire, so it never reintroduces the #177 zero-value rejection. The tag-upstream-first connectivity requirement documented in #330 still applies (#329)
- **`unifi_wan`: fix `inconsistent result after apply` on `dns` address fields (`primary`, `secondary`, `ipv6_primary`, `ipv6_secondary`).** When no DNS server is configured the controller persists and returns an empty string `""`, but these Optional fields plan as `null`, so the post-apply read conflicted with the plan (e.g. after import with IPv6 DNS preference `auto`). The read now normalizes `""` (and a nil pointer) to `null`, so unset addresses stay null and a real address still round-trips (#333)
- **`unifi_firewall_policy`: make `index` read-only to stop `inconsistent result after apply` and a perpetual diff.** Pinning `index` failed: the controller ignores a client-supplied value and always appends the policy at the end of its source/destination zone-pair, so the post-apply read (e.g. `10010` → `10020`) conflicted with the plan and then looped forever. Verified against a real UniFi OS 10.x controller — the supported integration API rejects `index` as input and exposes no reorder operation, so policy ordering cannot be managed through the provider. `index` is now `Computed` (controller-assigned) and the provider no longer sends it; reorder policies in the UniFi UI if needed (#348)

## [v0.53.0] - 2026-06-24

### ✨ Features

- **`unifi_firewall_policy`: match an IP group on `source`/`destination`.** A new `ip_group_id` attribute references a `unifi_firewall_group` of type address-group (used with `matching_target = "IP"` and `matching_target_type = "OBJECT"`), alongside the existing `port_group_id`. Backed by a go-unifi change adding the `ip_group_id` field to the firewall-policy source/destination structs (#316)
- **`unifi_dns_record`: support `NS` records.** `record_type` now accepts `NS`, enabling Forward Domain entries (delegating a domain to another name server). Schema, validator, docs and an example were updated (#318, #319)

### 🐛 Bug Fixes

- **`unifi_firewall_policy`: fix `inconsistent result after apply` on `source`/`destination` `matching_target_type` when updating a policy (e.g. changing `action`).** This field is firmware-derived: the controller (and the provider's own derivation for #293) may set it to a concrete value during the update PUT (e.g. `""` → `"SPECIFIC"` for a non-ANY match), which the planned value cannot anticipate when the prior state still carries an empty type. The update path now re-asserts the planned value on the post-apply state, leaving the next refresh to reconcile it with the controller (#324)
- **`unifi_wlan`: fix `inconsistent result after apply` on controller-managed fields.** `minimum_data_rate_2g_kbps`/`minimum_data_rate_5g_kbps` defaulted to `0`, but the controller assigns its own value in `auto` mode (e.g. `1000`/`6000`); they are now `Computed` (via `UseStateForUnknown`) instead of statically defaulted. `radius_profile_id` and `bc_filter_list` were `Optional`-only yet the controller populates them on its own, so they too became `Optional + Computed`. When these are left unset, the controller's value is now accepted instead of conflicting with a `0`/`null` plan (#323)

### 📚 Documentation

- **`unifi_device`: document the `mgmt_network_id` tag-upstream-first requirement.** Setting the Network Override tags the device's management onto the target VLAN; if that VLAN is not tagged on the device's upstream port the device drops off and the apply fails with an inconsistent-result error. The description now spells out the two-step apply (tag the uplink first, then set `mgmt_network_id`) (#329, #330)

## [v0.52.4] - 2026-06-17

### 🐛 Bug Fixes

- **`unifi_firewall_zone`: create no longer fails with "Unrecognized field default_zone" (400) on UniFi Network 10.4.x.** The server-computed `default_zone` was always serialized into the create request; it is now omitted (modeled as `*bool` in go-unifi) and only read back as a computed attribute (#310)

### 📚 Documentation

- **`unifi_network`: clarify that `subnet` sets the gateway IP.** A custom gateway is already supported — the host portion of `subnet` is the gateway (e.g. `10.0.10.254/24` → gateway `.254`); it need not be the first usable address (#308, #309)

## [v0.52.3] - 2026-06-17

### 🐛 Bug Fixes

- Fix operation timeouts for the list resources, and add acceptance tests for them

## [v0.52.2] - 2026-06-16

### 🐛 Bug Fixes

- **`unifi_firewall_policy`: set `matching_target_type` for specific matches.** Switching a `source`/`destination` from `matching_target = "ANY"` to a specific target (e.g. `"IP"`) left `matching_target_type` empty, so the update was rejected with `api.err.MissingFirewallPolicySourceMatchingTargetType (400)`. The provider now sends `SPECIFIC` for a non-ANY match (preserving a controller-assigned `OBJECT`/`LIST`) (#293)

---

## [v0.52.1] - 2026-06-16

### 🐛 Bug Fixes

- **`unifi_setting`: stop serializing `0` for unset numeric fields.** An unset Optional+Computed integer was sent as `0`, which the controller rejects (e.g. syslog `netconsole_port: 0` → `400 api.err.InvalidPayload`). The provider now omits `syslog.port`/`syslog.netconsole_port`, `lcm.brightness`/`lcm.idle_timeout`, and `ips` alert `gid`/`id` when unset (#303)

---

## [v0.52.0] - 2026-06-16

### ✨ Features

- **`unifi_setting` `mgmt` block — full management settings** (#274): `advanced_feature_enabled`, `auto_upgrade_hour`, `debug_tools_enabled`, `direct_connect_enabled`, `unifi_idp_enabled`, `wifiman_enabled`, `ssh_username`, `ssh_password` (sensitive), `ssh_auth_password_enabled`. Configured fields are overlaid onto the controller's current settings, so unset fields are preserved.
- **`unifi_setting` `ips` block — signature alert suppression** (#275): new `suppression_alerts` list (`category`, `gid`, `id`, `signature`, `type`) with a nested `tracking` list (`direction`, `mode`, `value`).

---

## [v0.51.0] - 2026-06-16

### ✨ Features

- **`unifi_client`: new read-only `last_ip` attribute** — the most recent IP the controller has seen for the client (#287)
- **`unifi_setting`: new `auto_speedtest` block** — periodic internet speed test (`enabled`, `cron_expr`) (#272)
- **`unifi_setting`: six more setting categories** (#273):
  - `dpi` — Deep Packet Inspection (`enabled`, `fingerprinting_enabled`)
  - `lcm` — device display (`enabled`, `brightness`, `idle_timeout`, `sync`, `touch_event`)
  - `network_optimization` — automated network optimization (`enabled`)
  - `ntp` — time servers (`ntp_server_1..4`, `setting_preference`)
  - `syslog` — remote rsyslog (`enabled`, `ip`, `port`, `contents`, `log_all_contents`, `debug`, `this_controller`/`this_controller_encrypted_only`, `netconsole_*`)
  - `country` — regulatory `code`

---

## [v0.50.0] - 2026-06-16

### ⚠️ Breaking Changes

- **`unifi_firewall_policy` `source.port`/`destination.port` are now strings** (were numbers). Update configs from `port = 161` to `port = "161"`. Existing state is migrated automatically by a schema upgrader, so no manual action is required. This is what fixes #288 below and adds comma-separated port lists (#286).

### ✨ Features

- **List resources for 19 more managed resources** (5 → 24 listable), enabling `terraform query` / config-driven import workflows: `radius_user`, `dns_record`, `dynamic_dns`, `radius_profile`, `firewall_group`, `port_forward`, `static_route`, `traffic_route`, `wan`, `vpn_client`, `vpn_server`, `wireguard_peer`, `device`, `client_qos_rate`, `site`, `power_supervisor`, `firewall_rule`, `network`, `port_profile` (#277, #279)
- **Per-resource operation timeouts** — resources and data sources now accept a standardized `timeouts` block (create/read/update/delete) (#285)
- **`unifi_firewall_policy` ports accept a comma-separated list** (e.g. `"80,443"`) and round-trip correctly on import (#286)

### 🐛 Bug Fixes

- **`unifi_firewall_policy`: a portless source/destination no longer freezes the gateway firewall.** A policy with `port_matching_type = ANY` was serialized with `port = "0"`, which current UniFi OS rejects (valid ports are 1–65535) — silently dropping the *entire* firewall ruleset while `apply` reported success. Portless endpoints now omit the port field entirely (#288)
- **`unifi_wlan`: `enhanced_iot = true` no longer fails with "provider produced inconsistent result after apply".** When enhanced IoT is enabled the controller forces `iapp_enabled`, `wpa3_support`, `wpa3_transition`, `pmf_mode` and `dtim_ng`; the provider now pins those fields to the controller's values so apply and subsequent plans stay consistent (#283)

### 🔧 Maintenance

- CI: gate `golangci-lint` on newly-introduced issues only, so a `latest`-tracking linter no longer blocks every PR on pre-existing findings, and clear the existing findings in the test suite (#294)
- CI: workflow cleanup, coverage reporting, and stricter dependency linting (#278, #285)
- Build(deps): bump `golangci/golangci-lint-action` 8 → 9.2.1 (#291) and `codecov/codecov-action` 5 → 7 (#289)

---

## [v0.49.0] - 2026-06-12

### ✨ Features

- **New `unifi_power_supervisor` resource — UniFi Device Supervisor** (UniFi Network 10.2+). Watch a device's heartbeat and have the controller automatically power-cycle its upstream PoE source after a silence threshold. Reference the supervised device by `device_mac`; set the `heartbeat_interval` / `silence_threshold` / `power_off_duration` timings (seconds). The controller resolves the upstream PoE port automatically (`power_sources` is computed). Full CRUD + import by `id`, `site:id`, or the device's MAC. Backed by a new go-unifi v2 client; live-validated on UniFi Network 10.4.57. Note: the supervised device must be powered by a controller-manageable PoE port — a non-PoE uplink is rejected with `PORT_NOT_POE_CAPABLE` (#244)

### 🐛 Bug Fixes

- **Surface the controller's actual error message on v2 API failures.** Errors from the v2 API (firewall policy/zone, wireguard peer, power supervisor) previously showed only a bare `(400 Bad Request)` because the SDK parsed only the v1 error shape. The underlying go-unifi SDK now reads the v2 error body too, so failures include the controller's reason and code (e.g. `api.err.PurePoeRequiresUplinkException: … PORT_NOT_POE_CAPABLE`)

---

## [v0.48.0] - 2026-06-12

### ✨ Features

- **`unifi_firewall_policy`: allow `protocol = "icmp"` / `"icmpv6"`.** The protocol validator only accepted `all`/`tcp`/`udp`/`tcp_udp`, so zone-based firewall ICMP policies could not be planned even though the controller (UniFi Network 10.4.57) accepts and returns them. The firmware-managed `icmp_typename` / `icmp_v6_typename` fields are already round-tripped, so the validator was the only blocker. Note: the controller rejects `create_allow_respond = true` for ICMP policies (`FirewallPolicyCreateRespondTrafficPolicyNotAllowed`) — keep it `false` and add an explicit reverse policy for the reply (#259)

### 🐛 Bug Fixes

- **`unifi_device`: stop a single `port_override` from wiping every other port.** The UniFi `PUT /rest/device/<id>` treats `port_overrides` as a full-replace array, and the provider sent only the declared subset — so declaring one port silently dropped all other ports' overrides back to the default VLAN (a port carrying e.g. an NVR on a CCTV VLAN would lose connectivity). The provider now merges the declared `port_override` blocks (by `index`) onto the device's current overrides before the PUT, making `port_override` **partial management**: manage only the ports you declare, leave the rest untouched. Removing a block stops managing that port but does not reset it (#266)

---

## [v0.47.2] - 2026-06-12

### 🐛 Bug Fixes

- **`unifi_site`: fix provider panic when importing/reading with an unmatched identifier.** Importing a site by an identifier that is neither a 24-hex controller id nor a known site name (e.g. the UUID shown in the UI / Integration API) crashed the provider with a nil-pointer dereference. The read paths now return cleanly on not-found, and `siteToModel` guards against a nil site. Import docs clarify the supported forms (24-hex `_id` or `name=<site-name>`) (#261)
- **`unifi_wan`: fix spurious plan diff after import.** Two read quirks made an imported WAN unable to reach `No changes` without an apply: `vlan.id` was read as null (so it always wanted `+ id = 0`) and is now mapped to the schema default `0`; and `provider_capabilities` (the detected line rate) became `Optional + Computed` with `UseStateForUnknown`, so omitting it from config no longer tries to clear it (#262)

---

## [v0.47.1] - 2026-06-11

### 🔒 Security

- **Stop leaking secrets in error messages.** A failed create/update embedded the raw request payload in the error — including `x_wireguard_private_key`, `x_passphrase`, and `x_ipsec_pre_shared_key` in cleartext — exposing them in terminal scrollback and CI logs. The underlying go-unifi SDK now redacts sensitive fields from payloads in error messages (#256)

### 🐛 Bug Fixes

- **`unifi_vpn_server`: generate the WireGuard `private_key` when unset.** The controller does not generate one (it rejects creation with `api.err.WireguardMissingPrivateKey`) despite the schema marking the field optional/computed. The provider now generates a valid key at create time, and the subnet docs note that the **gateway** form (`10.x.0.1/24`) is required, not the network address (#255)

- **`unifi_network`: fix `inconsistent result after apply` / perpetual diffs on the IPv6 RA/PD attributes.** Networks that carry controller-set RA/PD values (`ipv6_ra`, `ipv6_ra_priority`, `ipv6_ra_preferred_lifetime`, `ipv6_ra_valid_lifetime`, `ipv6_pd_start`, `ipv6_pd_stop`, `ipv6_pd_auto_prefixid_enabled`) — common even on v4-only networks — drifted forever (e.g. `ipv6_ra: true -> false`, `ipv6_pd_start: "::2" -> null`) and could fail apply. These are now `Optional + Computed` with `UseStateForUnknown`, and unset values are no longer serialized as `""`/`0`, so controller-normalized values are preserved instead of clobbered. Extends the v0.47.0 fix to `unifi_network` (#253)
- **`unifi_network`: fix create failing with `api.err.InvalidPayload` when `ipv6_client_address_assignment` is unset.** The attribute (added in v0.45.0) is `Optional + Computed`, so on create it was serialized as an empty string `""`, which the controller rejects — breaking network creation unless the field was pinned to a value. It is now omitted from the payload when unset (#252)
- **`unifi_wan`: allow `type_v6 = "slaac"`.** The validator only accepted `dhcpv6`/`static`/`disabled`, but the controller also supports `slaac` — and **requires** it when the IPv6 delegation type is `single_network` (`api.err.SingleNetworkMustBeSLAAC` otherwise). This blocked enabling IPv6 on the WAN for ISPs that deliver it by Router Advertisement (e.g. Free/Freebox in bridge mode). Validated live on UniFi Network 10.4.57 (#250)

---

## [v0.47.0] - 2026-06-11

### ✨ Features

- **`unifi_firewall_policy`: match traffic by domain/FQDN.** A new `web_domains` attribute on `source` and `destination` (used with `matching_target = "WEB"`) lets a policy filter on hostnames. Backed by a go-unifi change that adds the `web_domains` field and the `WEB` matching target to the firewall-policy schema (#242)

### 🐛 Bug Fixes

- **`unifi_firewall_policy`: actually send/read `network_ids` and `client_macs`.** These match fields were exposed in the schema but never wired to the API — the provider dropped them on write and forced them to `null` on read. They now round-trip like `ips` (#242)
- **`unifi_device`: fix `Provider produced inconsistent result after apply` that broke every device update.** Write-only attributes never returned by the controller (`forget_on_destroy`, `allow_adoption`) are no longer clobbered to `null` by prior state (notably after an import), and the LED attributes (`led_override`, `led_override_color`, `led_override_color_brightness`) now preserve their configured value when the controller does not echo them back. All five gained `UseStateForUnknown` plan modifiers (#243)
- **`unifi_port_profile`: fix `inconsistent result after apply` on `stp_port_mode` and `excluded_networkconf_ids`.** `stp_port_mode` is now actually round-tripped to/from the controller (it was forced to `null` and never sent), and both attributes became `Optional + Computed` with `UseStateForUnknown` so controller-computed values no longer conflict with the plan (#245)
- **`unifi_wlan`: fix `inconsistent result after apply` on `dtim_ng`/`dtim_na`/`dtim_6e` and `iapp_enabled`.** The DTIM fields became `Optional + Computed` so controller defaults (e.g. `1`/`3`/`3`) are accepted when unset, and `iapp_enabled` dropped its static `false` default (the controller may return `true`) in favor of `Optional + Computed` + `UseStateForUnknown` (#245)

---

## [v0.46.0] - 2026-06-11

### ✨ Features

- **New `unifi_site_to_site_vpn` resource** — manage a UniFi manual site-to-site IPsec VPN (`purpose = site-vpn`, `vpn_type = ipsec-vpn`). Exposes the tunnel essentials (`peer_ip`, `interface`, `key_exchange`, `remote_subnets`, `pre_shared_key`) plus the full `profile = customized` IKE/ESP tuning surface (encryption, hash, DH groups, lifetimes, PFS, dynamic routing, route distance). The pre-shared key supports a write-only variant (`pre_shared_key_wo`, Terraform 1.11+). Backed by a go-unifi fix that completes the previously-stubbed site-VPN marshaler. Validated live on UniFi Network 10.4.57 (#78, #239)

### 🧹 Maintenance

- Added a regression unit test for the `unifi_device` `port_override` refresh crash fixed in v0.45.1, and removed a duplicate initialization left by merging the parallel fix (#236, #240)

---

## [v0.45.1] - 2026-06-11

### 🐛 Bug Fixes

- `unifi_device`: fix a refresh/plan crash (`Value Conversion Error … types.ListType[!!! MISSING TYPE !!!]` on `tagged_networkconf_ids`) that hit any device with `port_override` blocks. The override read path now initializes the list to a typed null. Note: `tagged_networkconf_ids` is not yet round-tripped (it reads as null) pending the field being added to the go-unifi SDK (#235, #237)

---

## [v0.45.0] - 2026-06-10

### ✨ Features

- **`unifi_network.ipv6_client_address_assignment`** — new optional+computed attribute to declaratively pin how clients on a network obtain an IPv6 address: `slaac` (SLAAC only), `dhcpv6` (DHCPv6 only), or `slaac-dhcpv6` (both). UI: Networks → IPv6 → Client Address Assignment. Backed by a go-unifi fix that emits the field in the corporate/guest marshalers (it was decode-only before). Validated on a live UniFi Network 10.4.57 controller (#232, #233)

### 🐛 Bug Fixes

- **Login rate-limit resilience** — username/password auth no longer fails with `Unable to Create HTTP Client` when several back-to-back operations (`init → import → plan → plan → apply`) exhaust the controller's `POST /api/auth/login` rate-limit. The SDK now surfaces HTTP 429 and retries login with a dedicated budget that honors `Retry-After`. API-key auth is unaffected (it skips login) (#231)

---

## [v0.44.0] - 2026-06-10

### ✨ Features

- **Site-level IGMP snooping** — manage the `igmp_snooping` site setting (`enabled` + `network_ids`) through the `unifi_setting` resource. On UniFi Network 10.3.x+ the effective IGMP snooping toggle moved from the per-network object to this site setting; advanced querier/flood options configured in the UI are preserved across updates (#164)

### 🐛 Bug Fixes

- `unifi_firewall_policy`: round-trip `connection_states` so a policy whose `connection_state_type` is `CUSTOM` updates successfully — the provider previously sent an empty state list and the firmware rejected it with HTTP 400 (#227)

---

## [v0.43.1] - 2026-06-10

### ✨ Features

- `unifi_radius_user`: derive the assigned VLAN from `network_id`, so MAC-based authentication (MAB) hands out the correct VLAN without hand-setting the tunnel attributes (#226)
- `unifi_radius_user`: support moving a deprecated `unifi_account` in place via a `moved` block — no more destroy/recreate or hand-edited state when migrating, since both are backed by the same RADIUS account (#222, #224)

### 🐛 Bug Fixes

- `unifi_firewall_policy`: round-trip the firmware-required fields (`connection_state_type`, `icmp_typename`, `icmp_v6_typename`, and the source/destination `matching_target_type`) so a zone-based UPDATE no longer fails with HTTP 400 on UniFi OS 5.1.x / Network 10.x (#220, #221, #223)
- `unifi_device`: write `op_mode` for non-default ports so SFP+ link aggregation (LAG) actually forms, while still skipping it on gateways (UDM) that reject `op_mode` on a PUT (#213, #225)

---

## [v0.43.0] - 2026-06-09

### ✨ Features

- **New `unifi_wireguard_peer` resource** — manage WireGuard VPN peers (the "clients" of a WireGuard server network), with full CRUD and import (#194)
- **New `unifi_firewall_zone` resource** — create and manage zone-based firewall zones (UniFi OS 8.x+) and their network membership, alongside the existing data source (#214, #218)
- **IPv6 network configuration** on `unifi_network` — static IPv6 subnet, Router Advertisement (`ipv6_ra*`), Prefix Delegation (`ipv6_pd_*`) and a DHCPv6 server block (#158)
- **WLAN private pre-shared keys (PPSK)** — per-key passphrases each optionally bound to a network/VLAN (#47, #212)
- **WLAN write-only passphrase** `passphrase_wo` (Terraform 1.11+) so the secret is used at apply time but never persisted to state (#201)

### 🐛 Bug Fixes

- `unifi_device`: read `radio_table` `channel`/`tx_power` returned as numbers by UniFi 10.x controllers — previously broke device read/import with an unmarshal error (#112)
- `unifi_device`: stop resetting `state`/`adopted` in the update payload, fixing writes on UDM / Dream Machine gateways (#177)
- `unifi_network`: keep `dhcp_relay` enabled by pinning a manual `setting_preference` (#208)
- `unifi_network`: stop forcing `multicast_dns = true` at create, which caused an "inconsistent result after apply" on UniFi OS gateways (#209)
- `unifi_network`: make `subnet` optional for vlan-only networks (#124)
- `unifi_network`: tolerate string-encoded boolean flags such as `dhcpd_enabled` from some controllers (#65)
- `unifi_network`: send `vlan_enabled` so create/update with a VLAN no longer fails with `api.err.VlanUsed` (#76, #85)
- `unifi_port_forward`: stop perpetual drift when the `source_limiting` block is omitted (#187)
- `unifi_firewall_policy`: support SPECIFIC port matching via a `port` attribute (#207)
- `unifi_wlan`: stop `mac_filter` drift, populate `wlangroup_id`, and stabilize `minimum_data_rate` (#200, #203)
- `unifi_dns_record`: make `record_type` required (#197)
- `unifi_port_profile`: expose forward/native/tagged VLANs in the data source schema (#196)
- `unifi_radius_user`: allow `tunnel_type` 13 (VLAN) (#193)
- `unifi_client`: zero-diff import/create for `blocked`/groups/`qos_rate` (#174)
- `unifi_client_info`: don't fail with 404 on controllers where the active-clients endpoint is unavailable (#121)
- structured logging via a dedicated subsystem (#168)

### 🔧 Build & CI

- run `gosec` on dependabot PRs and on `go.mod`/`go.sum` changes so dependency bumps can satisfy the code-scanning gate (#204, #205)
- dependency updates: testcontainers/compose, terraform-plugin-testing, grouped go modules, and GitHub Actions (#206, #166)

### 📄 Documentation

- clarify what `lte_lan` does (#202)
- document that `ipv6_pd_start`/`ipv6_pd_stop` are required for prefix-delegation networks (#215)

---

## [v0.41.20] - 2026-03-08

### 💥 Breaking Changes

#### `unifi_network` Resource Replaced

The `unifi_network` resource has been replaced with the modernized `unifi_virtual_network` implementation, which is now renamed to `unifi_network`.

**What changed:**

* The old `unifi_network` resource (flat attribute schema with `purpose`, `vlan_id`, `dhcp_start`, `dhcp_stop`, etc.) has been removed
* The `unifi_virtual_network` resource has been renamed to `unifi_network`
* The new `unifi_network` resource uses nested attributes (`dhcp_server`, `dhcp_relay`, `dhcp_guarding`) instead of flat prefixed fields
* The `unifi_network` data source is unchanged

**Migration guide:**

* Replace `purpose = "corporate"` — the new resource defaults to corporate purpose
* Replace `vlan_id` with `vlan`
* Replace `subnet` value format — now uses `cidrtypes.IPv4Prefix` (e.g., `"192.168.1.1/24"`)
* Replace flat DHCP fields (`dhcp_start`, `dhcp_stop`, `dhcp_enabled`) with nested `dhcp_server` block
* Replace `purpose = "vlan-only"` with `third_party_gateway = true`
* Remove `purpose`, `network_group`, and `vlan_enabled` attributes (no longer needed)
* WAN-specific attributes are no longer part of this resource — use `unifi_wan` instead

**Example migration:**

```hcl
# Before (old unifi_network)
resource "unifi_network" "vlan" {
  name         = "my-vlan"
  purpose      = "corporate"
  subnet       = "10.0.0.1/24"
  vlan_id      = 10
  dhcp_start   = "10.0.0.6"
  dhcp_stop    = "10.0.0.254"
  dhcp_enabled = true
}

# After (new unifi_network)
resource "unifi_network" "vlan" {
  name   = "my-vlan"
  subnet = "10.0.0.1/24"
  vlan   = 10

  dhcp_server = {
    enabled = true
    start   = "10.0.0.6"
    stop    = "10.0.0.254"
  }
}
```

**Other changes:**

* **Removed**: Old `unifi_network` resource and tests
* **Updated**: Examples for `unifi_client`, `unifi_port_profile`, and `unifi_wlan` to use new schema
* **Updated**: Documentation regenerated with new schema and examples

---

## [v0.41.19] - 2026-03-07

### 🔧 Improvements

#### Client Resource Enhancements

This release adds bulk import capability to the `unifi_client` resource, building on the expanded client list support introduced in v0.41.18.

**Changes**

* **New Example**: Added bulk import example (`examples/resources/unifi_client/bulk-import.tf`)
  * Demonstrates how to manage multiple client devices using a tfquery data file
* **New Example**: Added bulk import tfquery configuration (`examples/resources/unifi_client/bulk-import.tfquery.hcl`)
* **Improved**: Enhanced `unifi_client` resource with additional attributes and fixes
* **Docs**: Updated client list resource and port action documentation

**Full Changelog**: <https://github.com/ubiquiti-community/terraform-provider-unifi/compare/v0.41.18...v0.41.19>

---

## [v0.41.18] - 2026-03-07

### 🚀 New Features

#### New Data Sources

This release introduces two new list-style data sources for querying UniFi network clients and network member groups.

##### `unifi_client_list` (List Data Source)

A new list data source that provides a rich, queryable view of all UniFi network clients.

* Query and filter clients by various attributes
* Supports bulk operations and data-driven configurations
* Includes comprehensive tests

##### `unifi_network_members_group_list` (Data Source)

A new data source for listing network member groups.

**Other Changes**

* **Improved**: Enhanced `unifi_client` resource with additional attributes (158 additions)
* **Updated**: go-unifi dependency version bump
* **Fixed**: Minor fixes to `unifi_virtual_network_resource` and `unifi_vpn_client_resource`
* **Added**: New data source examples for `unifi_client_list` and `unifi_network_members_group_list`

**Full Changelog**: <https://github.com/ubiquiti-community/terraform-provider-unifi/compare/v0.41.17...v0.41.18>

---

## [v0.41.17] - 2026-02-26

### 🐛 Bug Fixes

#### Dynamic DNS Identity Field Fix

* **Fixed**: `bug: Fix identity in dynamic dns` — corrected the identity field in the Dynamic DNS resource that was broken since v0.41.13

**Full Changelog**: <https://github.com/ubiquiti-community/terraform-provider-unifi/compare/v0.41.16...v0.41.17>

---

## [v0.41.16] - 2026-02-26

### 🐛 Bug Fixes

#### UniFi Client Fix

* **Fixed**: Additional fixes to the `unifi_client` resource following the v0.41.15 update

**Full Changelog**: <https://github.com/ubiquiti-community/terraform-provider-unifi/compare/v0.41.15...v0.41.16>

---

## [v0.41.15] - 2026-02-26

### 🐛 Bug Fixes

#### UniFi Client Update

* **Fixed**: Updated `unifi_client` resource to resolve issues introduced in v0.41.13

**Full Changelog**: <https://github.com/ubiquiti-community/terraform-provider-unifi/compare/v0.41.14...v0.41.15>

---

## [v0.41.14] - 2026-02-26

### 🐛 Bug Fixes

#### Network Data Source Fix

* **Fixed**: `bug: Fix Network Data Source` — resolved a regression in the `unifi_network` data source introduced in v0.41.13

**Full Changelog**: <https://github.com/ubiquiti-community/terraform-provider-unifi/compare/v0.41.13...v0.41.14>

---

## [v0.41.13] - 2026-02-22

### 🔧 Maintenance

#### go-unifi Dependency Update and Provider Refactor

This release updates the go-unifi client library and significantly refactors the provider configuration code.

**Changes**

* **Updated**: go-unifi dependency version bump
* **Refactored**: Significant cleanup of `provider.go` (removed 92 lines of legacy code, -81 net lines)
* **Updated**: Provider tests updated to reflect new provider configuration
* **Fixed**: Minor fixes to `setting_resource.go`

> ⚠️ **Warning**: This release introduced regressions that were fixed in v0.41.14–v0.41.17:
>
> * **Network Data Source** had issues (fixed in v0.41.14)
> * **UniFi Client** had issues (fixed in v0.41.15–v0.41.16)
> * **Dynamic DNS** identity field was broken (fixed in v0.41.17)
>
> **Upgrade recommendation**: If upgrading from v0.41.12, skip directly to v0.41.17 or later.

**Full Changelog**: <https://github.com/ubiquiti-community/terraform-provider-unifi/compare/v0.41.12...v0.41.13>

---

## [v0.41.12] - 2026-01-25

### 🐛 Bug Fixes & 📄 Documentation

#### Client Data Source Fix and Documentation Update

* **Fixed**: `bug: Fix client data source` — resolved field mapping issues in the `unifi_client` data source
* **Fixed**: `Fix pointer` — corrected a nil pointer issue
* **Docs**: Updated generated documentation

**Full Changelog**: <https://github.com/ubiquiti-community/terraform-provider-unifi/compare/v0.41.11...v0.41.12>

---

## [v0.41.11] - 2026-01-25

### 🐛 Bug Fixes

#### DNS Port Fix

* **Fixed**: `bug: Fix DNS port` — corrected the port used for DNS queries in the provider

**Full Changelog**: <https://github.com/ubiquiti-community/terraform-provider-unifi/compare/v0.41.10...v0.41.11>

---

## [v0.41.10] - 2026-01-22

### 🐛 Bug Fixes

#### go-unifi Version Fix

* **Fixed**: `bug: Fix go-unifi version` — pinned the correct go-unifi dependency version to resolve compatibility issues introduced in v0.41.9

**Full Changelog**: <https://github.com/ubiquiti-community/terraform-provider-unifi/compare/v0.41.9...v0.41.10>

---

## [v0.41.9] - 2026-01-22

### 🚀 New Features & 🔧 Improvements

#### New WireGuard VPN Client Resource, WAN/WLAN Refactoring, and Expanded Tests

This release adds the `unifi_vpn_client` resource for WireGuard VPN configuration, refactors the WAN and WLAN resources for better code quality, and significantly expands test coverage.

**New Features**

* **NEW**: `unifi_vpn_client` resource (`unifi/vpn_client_resource.go`, 667 lines)
  * WireGuard VPN client configuration support
  * Dual configuration modes:
    * **File mode**: Upload a complete WireGuard configuration file
    * **Manual mode**: Configure peer settings directly (public key, endpoint, allowed IPs)
  * DNS servers support (1–2 entries required in manual mode)
  * Auto-mode detection based on nested configuration structure
  * Preshared key support for enhanced security
  * Sensitive field handling for private keys and configuration content
  * Flexible import formats: `id`, `name=<name>`, `site:id`, `site:name=<name>`
  * Complete CRUD operations with comprehensive error handling

**Improvements**

* **WAN Resource Refactoring**: Migrated to pointer-based API calls, simplified null value handling, reduced code verbosity (net -22 lines)
* **WLAN Resource Refactoring**: Converted to pointer-based API patterns, cleaner enabled state checks (net -16 lines)

**Testing**

* **New**: VPN client acceptance tests (file mode, manual mode with DNS, preshared key)
* **New**: Virtual network acceptance tests (basic VLAN, DHCP server, guest network)

**Files Changed**

* `unifi/vpn_client_resource.go` (NEW, 667 lines)
* `unifi/vpn_client_resource_test.go` (NEW, 211 lines)
* `unifi/virtual_network_resource_test.go` (NEW, 185 lines)
* `unifi/wan_resource.go` (+242/-264)
* `unifi/wlan_resource.go` (+11/-27)

**Full Changelog**: <https://github.com/ubiquiti-community/terraform-provider-unifi/compare/v0.41.8...v0.41.9>

---

## [v0.41.8] - 2026-01-16

### 🔧 Dependency Updates

#### Security and Dependency Bumps

* **Updated**: `github/codeql-action` from 3.29.0 to 4.31.10 (major version bump via Dependabot)
* **Updated**: `github.com/containerd/containerd/v2` from 2.1.4 to 2.1.5 (security patch, indirect dependency)

**Full Changelog**: <https://github.com/ubiquiti-community/terraform-provider-unifi/compare/v0.41.7...v0.41.8>

---

## [v0.41.7] - 2026-01-16

### 🔧 Improvements

#### CodeQL Security Scanning and Query/Actions Fixes

* **Added**: CodeQL analysis workflow configuration for automated security scanning
* **Fixed**: `feat: Fix query and actions` — resolved issues with list resource queries and action handling
* **Fixed**: `chore: Fix formatting and generation` — corrected code formatting and regenerated provider documentation

**Full Changelog**: <https://github.com/ubiquiti-community/terraform-provider-unifi/compare/v0.41.6...v0.41.7>

---

## [v0.41.6] - 2026-01-16

### 🚀 New Features

#### Client Info Data Source

* **Added**: `feat: Added Client Info` — new `unifi_client_info` data source for retrieving detailed information about a specific network client by MAC address or hostname

**Full Changelog**: <https://github.com/ubiquiti-community/terraform-provider-unifi/compare/v0.41.5...v0.41.6>

---

## [v0.41.5] - 2026-01-15

### 🐛 Bug Fixes & Build Improvements

#### Client Info Data Source Fix and GoReleaser Update

This release fixes the `unifi_client_info` data source and updates the release pipeline for proper Terraform Registry integration.

**Changes**

* **Fixed**: `unifi_client_info` data source field mapping and model alignment
* **Updated**: GoReleaser configuration with Terraform Registry support
* **Added**: `terraform-registry-manifest.json` for proper Terraform Registry integration
  * This enables correct discovery by the Terraform Registry

**Full Changelog**: <https://github.com/ubiquiti-community/terraform-provider-unifi/compare/v0.41.4...v0.41.5>

---

## [v0.41.4] - 2026-01-15

### 🚀 New Features

#### Terraform Plugin Framework Migration (Stable Release) and Client Info Data Sources

This is the stable release of the Terraform Plugin Framework migration, incorporating all the work from the beta and RC pre-releases.

**Changes since v0.41.3**

* **Migrated**: Full provider migration from Terraform Plugin SDK v2 to Terraform Plugin Framework via the MUX adapter — allows both old SDK resources and new Framework resources to coexist
* **Added**: `unifi_client_info` data source (single-client lookup by MAC/hostname)
* **Added**: `unifi_client_info_list` data source (bulk client info queries)
* **Breaking**: `unifi_user` renamed to `unifi_client`; `unifi_user_group` renamed to `unifi_client_group`
* **Added**: `unifi_wan` resource for full WAN interface configuration
* **Improved**: `unifi_wlan` resource with major schema and behavior improvements
* **Added**: Structured logging via `unifi/logger.go`
* **Fixed**: GoReleaser configuration and Terraform Registry manifest

## What's Changed

* Pivot to Plugin Framework via the MUX Framework by @appkins in <https://github.com/ubiquiti-community/terraform-provider-unifi/pull/17>
* feat: Migrate to Terraform plugin framework by @appkins in <https://github.com/ubiquiti-community/terraform-provider-unifi/pull/50>

**Full Changelog**: <https://github.com/ubiquiti-community/terraform-provider-unifi/compare/v0.41.3...v0.41.4>

---

## [v0.41.4-rc3] - 2026-01-06

### ⚠️ BREAKING CHANGES

#### Renamed `unifi_user` → `unifi_client` and `unifi_user_group` → `unifi_client_group`

This release candidate introduces a **breaking rename** of the user-related resources and data sources to better reflect their purpose in UniFi terminology.

**Breaking Changes**

| Old Name | New Name |
|----------|----------|
| `unifi_user` (resource) | `unifi_client` (resource) |
| `unifi_user_group` (resource) | `unifi_client_group` (resource) |
| `unifi_user` (data source) | `unifi_client` (data source) |
| `unifi_user_group` (data source) | `unifi_client_group` (data source) |

> **Migration**: Replace all references to `unifi_user` with `unifi_client` and `unifi_user_group` with `unifi_client_group` in your Terraform configurations.

**Other Changes**

* **Added**: WAN resource (`unifi_wan`) documentation and import examples
* **Updated**: go-unifi dependency

**Full Changelog**: <https://github.com/ubiquiti-community/terraform-provider-unifi/compare/v0.41.4-rc2...v0.41.4-rc3>

---

## [v0.41.4-rc2] - 2026-01-06

### 🚀 New Features & Bug Fixes

#### New WAN Resource, WLAN Improvements, and Acceptance Test Fixes

This release candidate adds the `unifi_wan` resource, significantly improves `unifi_wlan`, and fixes the acceptance test suite for the new plugin framework.

**New Features**

* **NEW**: `unifi_wan` resource (`unifi/wan_resource.go`, ~1129 lines)
  * Full WAN interface configuration management
  * Import support
  * Comprehensive documentation
* **Improved**: `unifi_wlan` resource with major enhancements (319 additions)
* **Added**: Structured logging (`unifi/logger.go`)
* **Improved**: `unifi_network` resource with bug fixes and schema improvements

**Bug Fixes**

* Fixed acceptance tests to work with the new plugin framework
* Updated `unifi_site` resource with framework compatibility fixes
* Updated Dependabot configuration for automated dependency management

**Full Changelog**: <https://github.com/ubiquiti-community/terraform-provider-unifi/compare/v0.41.4-rc1...v0.41.4-rc2>

---

## [v0.41.4-rc1] - 2025-12-31

### 🚀 Release Candidate: Terraform Plugin Framework Migration

This release candidate marks the first RC of the full migration from Terraform Plugin SDK v2 to the Terraform Plugin Framework, delivered via the MUX adapter so old and new resource implementations can coexist.

**Changes**

* **Migrated**: Provider core pivoted to Terraform Plugin Framework via the MUX (protocol multiplexer) adapter
* **Maintained**: Full backward compatibility with all existing resources during the migration period

## What's Changed

* Pivot to Plugin Framework via the MUX Framework by @appkins in <https://github.com/ubiquiti-community/terraform-provider-unifi/pull/17>
* feat: Migrate to Terraform plugin framework by @appkins in <https://github.com/ubiquiti-community/terraform-provider-unifi/pull/50>

**Full Changelog**: <https://github.com/ubiquiti-community/terraform-provider-unifi/compare/v0.41.3...v0.41.4-rc1>

---

## [v0.41.4-beta2] - 2025-11-18

### 🔧 Improvements

#### Optional Provider Configuration

This beta release makes provider configuration fields optional, allowing more flexible authentication configuration via environment variables.

**Changes**

* **Improved**: Provider configuration fields are now optional (previously required)
  * All fields can now be configured via environment variables (`UNIFI_API_URL`, `UNIFI_USERNAME`, `UNIFI_PASSWORD`, `UNIFI_API_KEY`, etc.)
  * This enables cleaner CI/CD configurations without hardcoded provider blocks
* **Added**: Expanded `unifi_device` resource documentation with full attribute reference

> **Note**: This is a beta release for the Terraform Plugin Framework migration. See v0.41.4-beta1 for the full feature list.

**Full Changelog**: <https://github.com/ubiquiti-community/terraform-provider-unifi/compare/v0.41.4-beta1...v0.41.4-beta2>

---

## [v0.41.4-beta1] - 2025-11-18

### 🧪 Beta: Terraform Plugin Framework Migration

Initial beta release of the Terraform Plugin Framework migration. This beta introduces the new plugin framework architecture while maintaining compatibility with all existing resources.

**Changes**

* **Migrated**: Provider core to Terraform Plugin Framework via the MUX adapter
* **Refactored**: Multiple resources updated to use the new plugin framework patterns

## What's Changed

* Pivot to Plugin Framework via the MUX Framework by @appkins in <https://github.com/ubiquiti-community/terraform-provider-unifi/pull/17>
* Plugin-framework-migration by @appkins in <https://github.com/ubiquiti-community/terraform-provider-unifi/pull/19>

**Full Changelog**: <https://github.com/ubiquiti-community/terraform-provider-unifi/compare/v0.41.3...v0.41.4-beta1>

---

## [v0.41.3] - 2025-06-19

### 🚀 New Features

#### API Key Authentication Support and Code Quality Improvements

This release introduces **API Key authentication** as an alternative to username/password authentication, providing enhanced security and convenience for automated deployments. It also includes extensive code quality improvements across the provider.

**New Features**

* **New `api_key` provider configuration**: Authenticate using API keys instead of username/password
* **Environment variable support**: Use `UNIFI_API_KEY` environment variable for CI/CD pipelines
* **Automatic fallback**: When API key is provided, username/password fields are ignored
* **Validation**: API keys are validated to ensure they meet minimum length requirements (32+ characters)

```terraform
provider "unifi" {
  api_key = var.api_key    # or use UNIFI_API_KEY env var
  api_url = var.api_url
  site    = "default"
}
```

**Code Quality Improvements**

* **Fixed 60+ golangci-lint issues** across data sources and resources
* **Enhanced type safety**: All type assertions now include proper error checking to prevent runtime panics
* **Improved error handling**: Return values from `d.Set()` calls are now properly handled
* **Parameter validation**: Function parameters validated with appropriate error messages

**Migration from Username/Password**

Existing configurations using username/password will continue to work unchanged. This release is **fully backward compatible**.

**Full Changelog**: <https://github.com/ubiquiti-community/terraform-provider-unifi/compare/v0.41.2...v0.41.3>

---

## [v0.41.2] - 2024-07-31

### 🔧 Build & Release Fixes

#### GoReleaser and Workflow Updates

* **Updated**: GoReleaser configuration to fix release artifact generation
* **Updated**: Release workflow permissions and configuration
* **Fixed**: Version bump and cleanup of release tooling

**Full Changelog**: <https://github.com/ubiquiti-community/terraform-provider-unifi/compare/v0.41.1...v0.41.2>

---

## [v0.41.1] - 2024-07-31

### 🚀 Initial Release of Community Fork

#### DNS Record Resource, WireGuard, and Provider Modernization

This is the initial release of the `ubiquiti-community/terraform-provider-unifi` fork, establishing the project foundation with new resources, updated tooling, and a clean dependency structure.

**New Features**

* **Added**: `unifi_dns_record` resource for managing DNS records in UniFi controllers
* **Added**: WireGuard VPN configuration support
* **Updated**: DNS record resource with improved field handling

**Infrastructure**

* **Updated**: Go module versions and dependency versions
* **Removed**: Vendored dependencies in favor of Go modules
* **Added**: Dependabot configuration for automated dependency management
* **Updated**: Release workflow permissions
* **Added**: Provider documentation

**Full Changelog**: <https://github.com/ubiquiti-community/terraform-provider-unifi/commits/v0.41.1>
