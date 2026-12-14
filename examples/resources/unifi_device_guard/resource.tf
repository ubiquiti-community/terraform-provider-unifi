resource "unifi_device_guard" "example" {
  enabled      = true
  network_mode = "all"
  response     = "alert"
}
