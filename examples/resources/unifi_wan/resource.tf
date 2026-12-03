# Basic DHCP WAN on a tagged VLAN.
resource "unifi_wan" "primary" {
  name    = "Internet 1"
  type    = "dhcp"   # one of: dhcp, static, pppoe, disabled
  type_v6 = "dhcpv6" # IPv6 WAN type: dhcpv6, slaac, ...
  enabled = true

  # WAN VLAN tagging.
  vlan = {
    enabled = true
    id      = 10
  }

  # Manual upstream DNS instead of the ISP-provided servers.
  dns = {
    preference = "manual" # auto or manual
    primary    = "1.1.1.1"
    secondary  = "1.0.0.1"
  }
}

# Fully-featured secondary WAN used as a weighted load-balance member, with
# Smart Queues (SQM), QoS marking, IGMP proxy and advertised line capacity.
resource "unifi_wan" "secondary" {
  name    = "Internet 2"
  type    = "dhcp"
  enabled = true

  vlan = {
    enabled = true
    id      = 20
  }

  # Smart Queue Management rates are in kbps.
  smartq = {
    enabled   = true
    up_rate   = 500000
    down_rate = 500000
  }

  # Egress QoS / 802.1p priority (1-7); leave priority out to keep it unset.
  egress_qos = {
    enabled  = true
    priority = 1
  }

  # Participate in WAN load balancing. type: failover-only | weighted.
  load_balance = {
    type              = "weighted"
    weight            = 75 # 1-100
    failover_priority = 2  # 1-10
  }

  # Multicast/IGMP proxy: downstream is none | lan | guest.
  igmp_proxy = {
    downstream = "lan"
    upstream   = true
  }

  # Advertise the line's real capacity to the controller (kbps).
  provider_capabilities = {
    download_kilobits_per_second = 1000000
    upload_kilobits_per_second   = 100000
  }
}

# A PPPoE uplink. The credentials are only written when set, so an imported
# PPPoE WAN can be managed for its other settings without touching the ISP
# login. Prefer password_wo: it never lands in state, at the cost of the
# provider being unable to detect a password changed outside Terraform.
resource "unifi_wan" "pppoe" {
  name = "Internet (PPPoE)"
  type = "pppoe"

  username    = var.isp_username
  password_wo = var.isp_password

  # RFC 4638 "baby jumbo" frames: a 1508-byte WAN interface leaves room for the
  # 8-byte PPPoE header, so the session itself carries a full 1500-byte MTU.
  # Leave both unset to keep whatever MTU the controller already has.
  interface_mtu_enabled = true
  interface_mtu         = 1508
}

# WAN with a fixed address from the ISP.
resource "unifi_wan" "static" {
  name = "Internet 3"
  type = "static"

  static = {
    ip      = "203.0.113.10"
    netmask = "255.255.255.0"
    gateway = "203.0.113.1"
  }
}
