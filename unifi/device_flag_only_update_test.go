package unifi

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework-nettypes/hwtypes"
	"github.com/hashicorp/terraform-plugin-framework/path"
	fwresource "github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/ubiquiti-community/go-unifi/unifi"
)

// newRecordingDeviceController serves one connected switch and records every
// request that is not a read (the login aside), with its body.
func newRecordingDeviceController(t *testing.T, dev map[string]any) (*Client, func() []string) {
	t.Helper()
	var mu sync.Mutex
	var writes []string
	reply := func(w http.ResponseWriter) {
		_ = json.NewEncoder(w).
			Encode(map[string]any{"meta": map[string]any{"rc": "ok"}, "data": []any{dev}})
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		switch {
		case r.URL.Path == "/":
			http.Redirect(w, r, "/manage", http.StatusFound)
		case r.URL.Path == "/api/login":
			http.SetCookie(w, &http.Cookie{Name: "unifises", Value: "fake-session", Path: "/"})
			_, _ = w.Write([]byte(`{"meta":{"rc":"ok"},"data":[]}`))
		case r.Method != http.MethodGet:
			b, _ := io.ReadAll(r.Body)
			writes = append(writes, r.Method+" "+r.URL.Path+" "+string(b))
			var body map[string]any
			_ = json.Unmarshal(b, &body)
			for k, v := range body {
				dev[k] = v
			}
			reply(w)
		case strings.TrimPrefix(r.URL.Path, "/api/s/default/stat/device/") == dev["mac"],
			strings.TrimPrefix(r.URL.Path, "/api/s/default/stat/device/") == dev["_id"]:
			reply(w)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	apiClient, err := unifi.New(context.Background(), &unifi.Config{
		BaseURL: srv.URL, Username: "admin", Password: "admin",
	})
	if err != nil {
		t.Fatalf("creating client against fake controller: %v", err)
	}
	return &Client{ApiClient: apiClient, Site: "default"}, func() []string {
		mu.Lock()
		defer mu.Unlock()
		return append([]string(nil), writes...)
	}
}

// updateDeviceFlags runs Update from an imported switch's state to a plan
// that turns allow_adoption and forget_on_destroy off and applies change.
func updateDeviceFlags(
	t *testing.T,
	change func(prior, planned map[string]any),
) (*fwresource.UpdateResponse, []string) {
	t.Helper()
	client, writes := newRecordingDeviceController(t, map[string]any{
		"_id":            "000000000000000000000001",
		"mac":            "00:00:5e:00:53:01",
		"name":           "switch",
		"type":           "usw",
		"model":          "USMINI",
		"adopted":        true,
		"state":          1,
		"config_network": map[string]any{"type": "dhcp"},
	})
	r := &deviceResource{client: client}
	s := resourceSchema(t, r)

	prior := map[string]any{
		"id":                "000000000000000000000001",
		"mac":               "00:00:5e:00:53:01",
		"site":              "default",
		"name":              "switch",
		"type":              "usw",
		"model":             "USMINI",
		"adopted":           true,
		"state":             1,
		"allow_adoption":    true,
		"forget_on_destroy": true,
	}
	planned := map[string]any{}
	for k, v := range prior {
		planned[k] = v
	}
	planned["allow_adoption"] = false
	planned["forget_on_destroy"] = false
	// Computed without UseStateForUnknown: the framework plans it unknown.
	planned["state"] = tfUnknown
	change(prior, planned)
	config := map[string]any{
		"mac":               planned["mac"],
		"name":              planned["name"],
		"allow_adoption":    false,
		"forget_on_destroy": false,
	}

	resp := &fwresource.UpdateResponse{State: tfState(t, s, prior), Identity: tfIdentity(t, r)}
	r.Update(context.Background(), fwresource.UpdateRequest{
		Plan:   tfPlan(t, s, planned),
		Config: tfConfig(t, s, config),
		State:  tfState(t, s, prior),
	}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("Update: %v", resp.Diagnostics)
	}
	return resp, writes()
}

func stateBool(t *testing.T, resp *fwresource.UpdateResponse, attr string) types.Bool {
	t.Helper()
	var got types.Bool
	if d := resp.State.GetAttribute(context.Background(), path.Root(attr), &got); d.HasError() {
		t.Fatalf("state %s: %v", attr, d)
	}
	return got
}

// allow_adoption, forget_on_destroy and timeouts are never sent to the
// controller, so changing only them (as after an import) must not write to the
// device.
func Test_deviceResource_updateProviderFlagsOnlySendsNoWrite(t *testing.T) {
	resp, writes := updateDeviceFlags(t, func(prior, planned map[string]any) {
		planned["timeouts"] = map[string]any{"update": "30m"}
		// Nested computed leaves that are null in state are planned unknown too.
		prior["config_network"] = map[string]any{"type": "dhcp"}
		planned["config_network"] = map[string]any{"type": "dhcp", "dns2": tfUnknown}
		prior["lcm"] = map[string]any{"night_mode": map[string]any{}}
		planned["lcm"] = map[string]any{
			"brightness": tfUnknown,
			"night_mode": map[string]any{"begins": tfUnknown},
		}
	})

	if len(writes) != 0 {
		t.Errorf("controller received writes %q, want none", writes)
	}
	for _, attr := range []string{"allow_adoption", "forget_on_destroy"} {
		if got := stateBool(t, resp, attr); !got.Equal(types.BoolValue(false)) {
			t.Errorf("state %s = %s, want the planned false", attr, got)
		}
	}
	var state types.Int64
	resp.State.GetAttribute(context.Background(), path.Root("state"), &state)
	if !state.Equal(types.Int64Value(1)) {
		t.Errorf("state state = %s, want the prior 1", state)
	}
	var mac hwtypes.MACAddress
	if d := resp.Identity.GetAttribute(context.Background(), path.Root("mac"), &mac); d.HasError() {
		t.Fatalf("identity mac: %v", d)
	}
	if mac.ValueString() != "00:00:5e:00:53:01" {
		t.Errorf("identity mac = %s, want the device MAC", mac)
	}
}

// A flag change alongside a real change still writes the device.
func Test_deviceResource_updateProviderFlagsWithNameStillWrites(t *testing.T) {
	resp, writes := updateDeviceFlags(t, func(_, planned map[string]any) {
		planned["name"] = "switch-renamed"
	})

	if len(writes) != 1 || !strings.HasPrefix(writes[0], "PUT /api/s/default/rest/device/") ||
		!strings.Contains(writes[0], `"name":"switch-renamed"`) {
		t.Errorf("controller received writes %q, want one device PUT with the new name", writes)
	}
	if got := stateBool(t, resp, "forget_on_destroy"); !got.Equal(types.BoolValue(false)) {
		t.Errorf("state forget_on_destroy = %s, want the planned false", got)
	}
}
