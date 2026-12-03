package unifi

import "testing"

// Two A records with the same name and different values (round-robin DNS)
// are distinct objects. After the Network 11 re-key, each stored record must
// adopt the record with its own value instead of being dropped and created
// again as a duplicate.
func Test_read_adoptsRoundRobinDNSRecords(t *testing.T) {
	const (
		oldID   = "0123456789abcdef01234567"
		firstID = "864031f8-6747-498b-9509-7fb704a144a4"
		otherID = "9a1c2b3d-4e5f-4a6b-8c7d-0e1f2a3b4c5d"
	)
	record := func(id, value string) map[string]any {
		return map[string]any{
			"_id": id, "key": "auth.example.com", "record_type": "A",
			"value": value, "enabled": true,
		}
	}
	read := func(t *testing.T, value string, items ...map[string]any) string {
		t.Helper()
		client, fake := newV2FakeController(t)
		fake.items["static-dns"] = items
		r := &dnsRecordFrameworkResource{client: client}
		state := tfState(t, resourceSchema(t, r), map[string]any{
			"id": oldID, "site": "default",
			"name": "auth.example.com", "record_type": "A", "value": value,
		})
		resp := doRead(t, r, state, nil)
		if resp.Diagnostics.HasError() {
			t.Fatalf("Read: %v", resp.Diagnostics)
		}
		if resp.State.Raw.IsNull() {
			return ""
		}
		return stateString(t, resp.State, "id")
	}

	both := []map[string]any{record(firstID, "192.0.2.10"), record(otherID, "192.0.2.11")}
	for value, want := range map[string]string{"192.0.2.10": firstID, "192.0.2.11": otherID} {
		if got := read(t, value, both...); got != want {
			t.Errorf("record %s: id = %q, want %q", value, got, want)
		}
	}

	t.Run("value changed, key still unique", func(t *testing.T) {
		if got := read(t, "192.0.2.99", record(firstID, "192.0.2.10")); got != firstID {
			t.Errorf("id = %q, want %q", got, firstID)
		}
	})
	t.Run("value changed, key shared", func(t *testing.T) {
		if got := read(t, "192.0.2.99", both...); got != "" {
			t.Errorf("adopted %q from two records it cannot tell apart", got)
		}
	})
}
