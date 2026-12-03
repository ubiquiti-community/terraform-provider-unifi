package unifi

import "testing"

// Network 11 re-keys a WireGuard peer and its server network together. The
// stored network_id then lists no peers, so Read must find the server under
// its new UUID and adopt the peer with the same public key, and must still
// drop a peer that is gone.
func Test_wireguardPeerRead_adoptsMigratedPeer(t *testing.T) {
	const (
		oldNetwork = "0123456789abcdef01234567"
		newNetwork = "1f2e3d4c-5b6a-4978-8695-a4b3c2d1e0f9"
		oldPeer    = "76543210fedcba9876543210"
		newPeer    = "864031f8-6747-498b-9509-7fb704a144a4"
		publicKey  = "kM1Ylj8Oo8gfmnK/xX4V3d1PZsfTfLn6YnzFqgD4LmY="
	)
	read := func(t *testing.T, peerKey string) map[string]any {
		client, fake := newV2FakeController(t)
		fake.networks[oldNetwork] = map[string]any{
			"_id":     newNetwork,
			"name":    "wg",
			"purpose": "remote-user-vpn",
		}
		fake.items["wireguard/"+newNetwork+"/users"] = []map[string]any{{
			"_id": newPeer, "name": "laptop", "public_key": peerKey,
			"interface_ip": "192.168.42.2", "allowed_ips": []any{},
		}}
		r := &wireguardPeerResource{client: client}
		state := tfState(t, resourceSchema(t, r), map[string]any{
			"id": oldPeer, "network_id": oldNetwork, "site": "default",
			"name": "laptop", "public_key": publicKey,
		})
		resp := doRead(t, r, state, nil)
		if resp.Diagnostics.HasError() {
			t.Fatalf("Read: %v", resp.Diagnostics)
		}
		if resp.State.Raw.IsNull() {
			return nil
		}
		return map[string]any{
			"id":         stateString(t, resp.State, "id"),
			"network_id": stateString(t, resp.State, "network_id"),
		}
	}

	t.Run("adopts the peer under its server's new UUID", func(t *testing.T) {
		got := read(t, publicKey)
		if got == nil {
			t.Fatal("Read dropped a peer that still exists under its new ID")
		}
		if got["id"] != newPeer || got["network_id"] != newNetwork {
			t.Errorf("state = %v, want id %s and network_id %s", got, newPeer, newNetwork)
		}
	})
	t.Run("drops a peer whose public key is gone", func(t *testing.T) {
		if got := read(t, "c3VwZXJzZWNyZXRvdGhlcnBlZXJwdWJsaWNrZXk0NQ="); got != nil {
			t.Errorf("Read kept a peer that is gone: %v", got)
		}
	})
}
