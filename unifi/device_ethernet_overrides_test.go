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

	"github.com/hashicorp/terraform-plugin-framework/path"
	fwresource "github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/ubiquiti-community/go-unifi/unifi"
)

var testGatewayPortRoles = []any{
	map[string]any{"ifname": "eth0", "networkgroup": "LAN"},
	map[string]any{"ifname": "eth1", "networkgroup": "WAN"},
}

// newPortRolesController serves one connected device and records the body of
// every device PUT.
func newPortRolesController(t *testing.T, dev map[string]any) (*Client, func() []string) {
	t.Helper()
	var mu sync.Mutex
	var puts []string
	reply := func(w http.ResponseWriter) {
		_ = json.NewEncoder(w).
			Encode(map[string]any{"meta": map[string]any{"rc": "ok"}, "data": []any{dev}})
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" {
			http.Redirect(w, r, "/manage", http.StatusFound)
			return
		}
		if r.Method != http.MethodGet {
			t.Errorf("unexpected write %s %s", r.Method, r.URL.Path)
		}
		http.NotFound(w, r)
	})
	mux.HandleFunc("/api/login", func(w http.ResponseWriter, r *http.Request) {
		http.SetCookie(w, &http.Cookie{Name: "unifises", Value: "fake-session", Path: "/"})
		_, _ = w.Write([]byte(`{"meta":{"rc":"ok"},"data":[]}`))
	})
	mux.HandleFunc("/api/s/default/stat/device/", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if k := strings.TrimPrefix(r.URL.Path, "/api/s/default/stat/device/"); k != dev["mac"] &&
			k != dev["_id"] {
			http.NotFound(w, r)
			return
		}
		reply(w)
	})
	mux.HandleFunc("/api/s/default/rest/device/", func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		var body map[string]any
		if err := json.Unmarshal(b, &body); err != nil {
			t.Errorf("PUT body is not JSON: %v", err)
		}
		mu.Lock()
		defer mu.Unlock()
		puts = append(puts, string(b))
		for k, v := range body {
			dev[k] = v
		}
		reply(w)
	})

	srv := httptest.NewServer(mux)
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
		return append([]string(nil), puts...)
	}
}

func testGateway() map[string]any {
	return map[string]any{
		"_id":                "000000000000000000000001",
		"mac":                "00:00:5e:00:53:01",
		"name":               "gateway",
		"type":               "uxg",
		"model":              "UXG",
		"adopted":            true,
		"state":              1,
		"ethernet_overrides": testGatewayPortRoles,
	}
}

func readDeviceAfterImport(t *testing.T, dev map[string]any) (*fwresource.ReadResponse, []string) {
	t.Helper()
	client, puts := newPortRolesController(t, dev)
	r := &deviceResource{client: client}
	s := resourceSchema(t, r)
	imported := map[string]any{"id": dev["_id"], "mac": dev["mac"], "site": "default"}
	resp := &fwresource.ReadResponse{State: tfState(t, s, imported), Identity: tfIdentity(t, r)}
	r.Read(context.Background(), fwresource.ReadRequest{State: tfState(t, s, imported)}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("Read: %v", resp.Diagnostics)
	}
	return resp, puts()
}

// Importing a gateway reads its port roles into state.
func Test_deviceResource_readImportsGatewayPortRoles(t *testing.T) {
	resp, puts := readDeviceAfterImport(t, testGateway())

	var got []ethernetOverrideModel
	if d := resp.State.GetAttribute(
		context.Background(),
		path.Root("ethernet_overrides"),
		&got,
	); d.HasError() {
		t.Fatalf("state ethernet_overrides: %v", d)
	}
	want := []ethernetOverrideModel{
		{Ifname: "eth0", NetworkGroup: "LAN"},
		{Ifname: "eth1", NetworkGroup: "WAN"},
	}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Errorf("state ethernet_overrides = %+v, want %+v", got, want)
	}
	if len(puts) != 0 {
		t.Errorf("Read sent writes %q", puts)
	}
}

// A device that reports no port roles (a switch or access point) reads as null.
func Test_deviceResource_readNoPortRolesIsNull(t *testing.T) {
	sw := testGateway()
	sw["type"], sw["model"] = "usw", "USMINI"
	delete(sw, "ethernet_overrides")
	resp, _ := readDeviceAfterImport(t, sw)

	var got types.List
	resp.State.GetAttribute(context.Background(), path.Root("ethernet_overrides"), &got)
	if !got.IsNull() {
		t.Errorf("state ethernet_overrides = %s, want null", got)
	}
}

// Updating another attribute of a gateway never sends its port roles, even if
// the planned value differs from the controller's, and keeps them in state.
func Test_deviceResource_updateNeverSendsPortRoles(t *testing.T) {
	client, puts := newPortRolesController(t, testGateway())
	r := &deviceResource{client: client}
	s := resourceSchema(t, r)

	prior := map[string]any{
		"id":                 "000000000000000000000001",
		"mac":                "00:00:5e:00:53:01",
		"site":               "default",
		"name":               "gateway",
		"type":               "uxg",
		"model":              "UXG",
		"ethernet_overrides": testGatewayPortRoles,
	}
	planned := map[string]any{}
	for k, v := range prior {
		planned[k] = v
	}
	planned["name"] = "gateway-renamed"
	// A stale or altered plan value must still never reach the controller.
	planned["ethernet_overrides"] = []any{
		map[string]any{"ifname": "eth0", "networkgroup": "WAN"},
		map[string]any{"ifname": "eth1", "networkgroup": "LAN"},
	}

	resp := &fwresource.UpdateResponse{State: tfState(t, s, prior), Identity: tfIdentity(t, r)}
	r.Update(context.Background(), fwresource.UpdateRequest{
		Plan:   tfPlan(t, s, planned),
		Config: tfConfig(t, s, map[string]any{"mac": planned["mac"], "name": planned["name"]}),
		State:  tfState(t, s, prior),
	}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("Update: %v", resp.Diagnostics)
	}

	got := puts()
	if len(got) != 1 || !strings.Contains(got[0], `"name":"gateway-renamed"`) {
		t.Fatalf("PUTs = %q, want one with the new name", got)
	}
	if strings.Contains(got[0], "ethernet_overrides") {
		t.Errorf("PUT %s carries ethernet_overrides", got[0])
	}
	var roles []ethernetOverrideModel
	resp.State.GetAttribute(context.Background(), path.Root("ethernet_overrides"), &roles)
	if len(roles) != 2 || roles[1] != (ethernetOverrideModel{Ifname: "eth1", NetworkGroup: "WAN"}) {
		t.Errorf("state ethernet_overrides = %+v, want the controller's roles", roles)
	}
}

// The attribute cannot be set in configuration, so it can never be written.
func Test_deviceResource_portRolesAreReadOnly(t *testing.T) {
	a, ok := resourceSchema(t, &deviceResource{}).Attributes["ethernet_overrides"].(schema.ListNestedAttribute)
	if !ok || !a.Computed || a.Optional || a.Required {
		t.Errorf("ethernet_overrides = %+v, want a computed-only list", a)
	}
	if !strings.Contains(a.Description, "lock you out") {
		t.Errorf("ethernet_overrides description lacks the connectivity warning")
	}
}
