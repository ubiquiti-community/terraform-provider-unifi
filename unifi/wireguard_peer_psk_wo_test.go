package unifi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

const (
	pskWOTypeName  = "unifi_wireguard_peer"
	pskWONetworkID = "net-wg-1"
	pskWOSecret    = "controller-clear-text-psk"
)

// pskWOController is a minimal controller serving the peers of one WireGuard
// server. Like the real one it keeps a peer's pre-shared key when a write
// omits it, and returns it in clear text.
type pskWOController struct {
	mu    sync.Mutex
	peers map[string]map[string]any
	// sentKeys records the preshared_key of every write, "" when omitted.
	sentKeys []string
	// failWrites makes every write fail with HTTP 400, storing nothing.
	failWrites bool
}

func newPskWOController(t *testing.T) (*pskWOController, string) {
	t.Helper()
	c := &pskWOController{peers: map[string]map[string]any{}}
	base := "/v2/api/site/default/wireguard/" + pskWONetworkID + "/users"

	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" {
			http.Redirect(w, r, "/manage", http.StatusFound)
			return
		}
		http.NotFound(w, r)
	})
	mux.HandleFunc("/api/login", func(w http.ResponseWriter, _ *http.Request) {
		http.SetCookie(w, &http.Cookie{Name: "unifises", Value: "fake-session", Path: "/"})
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"meta":{"rc":"ok"},"data":[]}`))
	})
	mux.HandleFunc(base, func(w http.ResponseWriter, _ *http.Request) {
		c.mu.Lock()
		defer c.mu.Unlock()
		list := make([]map[string]any, 0, len(c.peers))
		for _, p := range c.peers {
			list = append(list, p)
		}
		c.reply(w, list)
	})
	mux.HandleFunc(base+"/batch", func(w http.ResponseWriter, r *http.Request) {
		var body []map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || len(body) != 1 {
			t.Errorf("batch body: %v, %v", body, err)
			http.Error(w, "bad body", http.StatusBadRequest)
			return
		}
		c.mu.Lock()
		defer c.mu.Unlock()
		if c.failWrites {
			http.Error(w, "rejected", http.StatusBadRequest)
			return
		}
		sent, _ := body[0]["preshared_key"].(string)
		c.sentKeys = append(c.sentKeys, sent)

		id, _ := body[0]["_id"].(string)
		if r.Method == http.MethodPost {
			id = "peer-1"
			body[0]["_id"] = id
		}
		stored, ok := c.peers[id]
		if !ok {
			stored = map[string]any{}
		}
		if _, sentKey := body[0]["preshared_key"]; !sentKey {
			if kept, had := stored["preshared_key"]; had {
				body[0]["preshared_key"] = kept
			}
		}
		body[0]["network_id"] = pskWONetworkID
		c.peers[id] = body[0]
		c.reply(w, []map[string]any{body[0]})
	})

	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return c, srv.URL
}

func (c *pskWOController) reply(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

// storedKey returns the key the controller holds for peer-1.
func (c *pskWOController) storedKey() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	k, _ := c.peers["peer-1"]["preshared_key"].(string)
	return k
}

func (c *pskWOController) lastSentKey() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.sentKeys) == 0 {
		return "<no write>"
	}
	return c.sentKeys[len(c.sentKeys)-1]
}

// pskWOHarness drives the real provider server against a fake controller, so
// that the framework itself carries the private state between the calls.
type pskWOHarness struct {
	t          *testing.T
	srv        tfprotov6.ProviderServer
	stateType  tftypes.Type
	identType  tftypes.Type
	controller *pskWOController
}

func newPskWOHarness(t *testing.T) *pskWOHarness {
	t.Helper()
	ctx := t.Context()
	controller, url := newPskWOController(t)
	srv := newConfiguredProviderServer(t, url)

	schemas, err := srv.GetProviderSchema(ctx, &tfprotov6.GetProviderSchemaRequest{})
	if err != nil {
		t.Fatalf("GetProviderSchema: %v", err)
	}
	identitySchemas, err := srv.GetResourceIdentitySchemas(
		ctx,
		&tfprotov6.GetResourceIdentitySchemasRequest{},
	)
	if err != nil {
		t.Fatalf("GetResourceIdentitySchemas: %v", err)
	}
	return &pskWOHarness{
		t:          t,
		srv:        srv,
		stateType:  schemas.ResourceSchemas[pskWOTypeName].ValueType(),
		identType:  identitySchemas.IdentitySchemas[pskWOTypeName].ValueType(),
		controller: controller,
	}
}

func (h *pskWOHarness) str(v any) tftypes.Value {
	if v == tfUnknown {
		return tftypes.NewValue(tftypes.String, tftypes.UnknownValue)
	}
	return tftypes.NewValue(tftypes.String, v)
}

func (h *pskWOHarness) dynamic(attrs map[string]tftypes.Value) *tfprotov6.DynamicValue {
	h.t.Helper()
	dv, err := tfprotov6.NewDynamicValue(h.stateType, objectWithNulls(h.t, h.stateType, attrs))
	if err != nil {
		h.t.Fatalf("dynamic value: %v", err)
	}
	return &dv
}

// config is the configuration of a peer; key and keyWO are the values of
// preshared_key and preshared_key_wo, nil leaving the attribute unset.
func (h *pskWOHarness) config(key, keyWO any) map[string]tftypes.Value {
	attrs := map[string]tftypes.Value{
		"network_id":   h.str(pskWONetworkID),
		"name":         h.str("laptop"),
		"interface_ip": h.str("10.8.0.7"),
		"public_key":   h.str("pub"),
	}
	if key != nil {
		attrs["preshared_key"] = h.str(key)
	}
	if keyWO != nil {
		attrs["preshared_key_wo"] = h.str(keyWO)
	}
	return attrs
}

// plan is what Terraform hands Create or Update: the configuration with the
// computed attributes filled in, and the write-only attribute null.
func (h *pskWOHarness) plan(config map[string]tftypes.Value, id any) map[string]tftypes.Value {
	planned := map[string]tftypes.Value{}
	for k, v := range config {
		if k != "preshared_key_wo" {
			planned[k] = v
		}
	}
	planned["id"] = h.str(id)
	planned["site"] = h.str("default")
	planned["allowed_ips"] = tftypes.NewValue(
		tftypes.List{ElementType: tftypes.String},
		[]tftypes.Value{},
	)
	return planned
}

// pskWOState is a resource as Terraform stores it: the state and the private
// state, as returned by an apply, an import or an earlier refresh.
type pskWOState struct {
	attrs    map[string]tftypes.Value
	private  []byte
	identity *tfprotov6.ResourceIdentityData
}

func (h *pskWOHarness) apply(
	prior *pskWOState,
	config map[string]tftypes.Value,
) *pskWOState {
	h.t.Helper()
	resp := h.applyRaw(prior, config)
	failOnErrorDiagnostics(h.t, "apply", resp.Diagnostics)
	return &pskWOState{
		attrs:    h.attrsOf(resp.NewState),
		private:  resp.Private,
		identity: resp.NewIdentity,
	}
}

// applyRaw runs Create (nil prior) or Update and returns the raw response,
// diagnostics included.
func (h *pskWOHarness) applyRaw(
	prior *pskWOState,
	config map[string]tftypes.Value,
) *tfprotov6.ApplyResourceChangeResponse {
	h.t.Helper()
	req := &tfprotov6.ApplyResourceChangeRequest{
		TypeName: pskWOTypeName,
		Config:   h.dynamic(config),
	}
	if prior == nil {
		nullState, err := tfprotov6.NewDynamicValue(h.stateType, tftypes.NewValue(h.stateType, nil))
		if err != nil {
			h.t.Fatalf("null state: %v", err)
		}
		req.PriorState = &nullState
		req.PlannedState = h.dynamic(h.plan(config, tfUnknown))
	} else {
		req.PriorState = h.dynamic(prior.attrs)
		req.PlannedState = h.dynamic(h.plan(config, "peer-1"))
		req.PlannedPrivate = prior.private
		req.PlannedIdentity = &tfprotov6.ResourceIdentityData{
			IdentityData: prior.identity.IdentityData,
		}
	}
	resp, err := h.srv.ApplyResourceChange(h.t.Context(), req)
	if err != nil {
		h.t.Fatalf("ApplyResourceChange: %v", err)
	}
	return resp
}

func (h *pskWOHarness) refresh(prior *pskWOState) *pskWOState {
	h.t.Helper()
	resp, err := h.srv.ReadResource(h.t.Context(), &tfprotov6.ReadResourceRequest{
		TypeName:        pskWOTypeName,
		CurrentState:    h.dynamic(prior.attrs),
		Private:         prior.private,
		CurrentIdentity: prior.identity,
	})
	if err != nil {
		h.t.Fatalf("ReadResource: %v", err)
	}
	failOnErrorDiagnostics(h.t, "read", resp.Diagnostics)
	return &pskWOState{
		attrs:    h.attrsOf(resp.NewState),
		private:  resp.Private,
		identity: resp.NewIdentity,
	}
}

func (h *pskWOHarness) attrsOf(dv *tfprotov6.DynamicValue) map[string]tftypes.Value {
	h.t.Helper()
	v, err := dv.Unmarshal(h.stateType)
	if err != nil {
		h.t.Fatalf("unmarshal state: %v", err)
	}
	var attrs map[string]tftypes.Value
	if err := v.As(&attrs); err != nil {
		h.t.Fatalf("state is not an object: %v", err)
	}
	return attrs
}

// stateKey returns the preshared_key of a state, "<null>" when it is null.
func (h *pskWOHarness) stateKey(s *pskWOState) string {
	h.t.Helper()
	var key *string
	if err := s.attrs["preshared_key"].As(&key); err != nil {
		h.t.Fatalf("preshared_key: %v", err)
	}
	if key == nil {
		return "<null>"
	}
	return *key
}

// marked reports whether the private state carries the write-only marker.
func (h *pskWOHarness) marked(s *pskWOState) bool {
	h.t.Helper()
	if len(s.private) == 0 {
		return false
	}
	var data map[string][]byte
	if err := json.Unmarshal(s.private, &data); err != nil {
		h.t.Fatalf("private state %q: %v", s.private, err)
	}
	return string(data[presharedKeyWOMarkerKey]) == "true"
}

// importedState is what an import leaves: the identifying attributes only, no
// private state.
func (h *pskWOHarness) importedState(created *pskWOState) *pskWOState {
	return &pskWOState{
		attrs: map[string]tftypes.Value{
			"id":         created.attrs["id"],
			"site":       created.attrs["site"],
			"network_id": created.attrs["network_id"],
		},
		identity: created.identity,
	}
}

func (h *pskWOHarness) requireStateKey(s *pskWOState, step, want string) {
	h.t.Helper()
	if got := h.stateKey(s); got != want {
		h.t.Errorf("%s: preshared_key in state = %q, want %q", step, got, want)
	}
}

// TestWireguardPeerPresharedKeyWO_refresh covers a peer whose key is set with
// preshared_key_wo. The attribute is null in state, so a refresh that mirrored
// the controller's clear-text key into preshared_key put the secret in state
// and made the next plan show preshared_key going to null.
func TestWireguardPeerPresharedKeyWO_refresh(t *testing.T) {
	h := newPskWOHarness(t)

	created := h.apply(nil, h.config(nil, pskWOSecret))
	if got := h.controller.lastSentKey(); got != pskWOSecret {
		t.Fatalf("key sent on create = %q, want the write-only value", got)
	}
	h.requireStateKey(created, "create", "<null>")
	if !h.marked(created) {
		t.Fatalf("create left no write-only marker, private state %q", created.private)
	}

	// The controller returns the key in clear text, yet refreshes keep it out
	// of state and keep the marker, however many there are.
	if h.controller.storedKey() != pskWOSecret {
		t.Fatalf("controller key = %q, want the write-only value", h.controller.storedKey())
	}
	refreshed := created
	for i := range 2 {
		refreshed = h.refresh(refreshed)
		h.requireStateKey(refreshed, "refresh", "<null>")
		if !h.marked(refreshed) {
			t.Fatalf("refresh %d dropped the marker, private state %q", i, refreshed.private)
		}
	}
}

// Without the marker, Read mirrors the controller's key only into a
// preshared_key the prior state already holds. An imported peer and a state
// written before the marker existed hold none, so the key stays out of state.
func TestWireguardPeerPresharedKeyWO_refreshWithoutMarker(t *testing.T) {
	t.Run("preshared_key is mirrored", func(t *testing.T) {
		h := newPskWOHarness(t)
		created := h.apply(nil, h.config("stateful-psk", nil))
		h.requireStateKey(created, "create", "stateful-psk")
		if h.marked(created) {
			t.Errorf("create with preshared_key set a marker, private state %q", created.private)
		}
		h.controller.mu.Lock()
		h.controller.peers["peer-1"]["preshared_key"] = "rotated-in-ui"
		h.controller.mu.Unlock()
		h.requireStateKey(h.refresh(created), "refresh", "rotated-in-ui")
	})

	t.Run("imported peer is not mirrored", func(t *testing.T) {
		h := newPskWOHarness(t)
		wo := h.apply(nil, h.config(nil, pskWOSecret))
		imported := h.refresh(h.importedState(wo))
		h.requireStateKey(imported, "import refresh", "<null>")
		if h.marked(imported) {
			t.Errorf("import refresh set a marker, private state %q", imported.private)
		}
	})

	t.Run("state written before the marker stays null", func(t *testing.T) {
		h := newPskWOHarness(t)
		created := h.apply(nil, h.config(nil, pskWOSecret))
		legacy := &pskWOState{attrs: created.attrs, identity: created.identity}
		refreshed := h.refresh(legacy)
		h.requireStateKey(refreshed, "refresh", "<null>")

		applied := h.apply(refreshed, h.config(nil, pskWOSecret))
		h.requireStateKey(applied, "apply", "<null>")
		if !h.marked(applied) {
			t.Fatalf("apply left no marker, private state %q", applied.private)
		}
		h.requireStateKey(h.refresh(applied), "refresh after apply", "<null>")
	})
}

// With neither preshared_key nor preshared_key_wo configured, a key set out of
// band on the controller is preserved there and never reaches state: a state
// holding it would make every plan propose removing it.
func TestWireguardPeerPresharedKey_unmanagedKeyStaysOutOfState(t *testing.T) {
	t.Run("create then refresh", func(t *testing.T) {
		h := newPskWOHarness(t)
		created := h.apply(nil, h.config(nil, nil))
		h.requireStateKey(created, "create", "<null>")

		h.controller.mu.Lock()
		h.controller.peers["peer-1"]["preshared_key"] = "set-in-the-ui"
		h.controller.mu.Unlock()
		h.requireStateKey(h.refresh(created), "refresh", "<null>")
	})

	t.Run("update keeps the key on the controller and out of state", func(t *testing.T) {
		h := newPskWOHarness(t)
		created := h.apply(nil, h.config(nil, nil))
		h.controller.mu.Lock()
		h.controller.peers["peer-1"]["preshared_key"] = "set-in-the-ui"
		h.controller.mu.Unlock()

		cfg := h.config(nil, nil)
		cfg["name"] = h.str("renamed")
		updated := h.apply(created, cfg)
		h.requireStateKey(updated, "update", "<null>")
		if got := h.controller.storedKey(); got != "set-in-the-ui" {
			t.Errorf("controller key = %q, want the key set in the UI preserved", got)
		}
	})

	t.Run("a managed key removed on the controller reads back null", func(t *testing.T) {
		h := newPskWOHarness(t)
		created := h.apply(nil, h.config("stateful-psk", nil))
		h.controller.mu.Lock()
		delete(h.controller.peers["peer-1"], "preshared_key")
		h.controller.mu.Unlock()
		h.requireStateKey(h.refresh(created), "refresh", "<null>")
	})
}

// Update keeps the marker while preshared_key_wo is configured and removes it
// when the key moves to the stateful attribute or is no longer managed.
func TestWireguardPeerPresharedKeyWO_update(t *testing.T) {
	t.Run("marker kept across an update", func(t *testing.T) {
		h := newPskWOHarness(t)
		created := h.apply(nil, h.config(nil, pskWOSecret))
		cfg := h.config(nil, pskWOSecret)
		cfg["name"] = h.str("renamed")
		updated := h.apply(created, cfg)
		if !h.marked(updated) {
			t.Fatalf("update dropped the marker, private state %q", updated.private)
		}
		h.requireStateKey(h.refresh(updated), "refresh", "<null>")
	})

	t.Run("marker removed when the key moves to preshared_key", func(t *testing.T) {
		h := newPskWOHarness(t)
		created := h.apply(nil, h.config(nil, pskWOSecret))
		updated := h.apply(created, h.config("stateful-psk", nil))
		if h.marked(updated) {
			t.Errorf("update left the marker, private state %q", updated.private)
		}
		h.requireStateKey(updated, "update", "stateful-psk")
		h.requireStateKey(h.refresh(updated), "refresh", "stateful-psk")
	})

	t.Run("marker removed when no key is configured", func(t *testing.T) {
		h := newPskWOHarness(t)
		created := h.apply(nil, h.config(nil, pskWOSecret))
		cfg := h.config(nil, nil)
		cfg["name"] = h.str("renamed")
		updated := h.apply(created, cfg)
		if h.marked(updated) {
			t.Errorf("update left the marker, private state %q", updated.private)
		}
		if got := h.controller.lastSentKey(); got != "" {
			t.Errorf("key sent on update = %q, want it left off the wire", got)
		}
	})
}

// A write the controller refuses leaves the private state as it was: the
// framework returns it for a failed apply too, so a marker written before the
// call would claim a key the controller never received, and the next refresh
// would hide the drift for good.
func TestWireguardPeerPresharedKeyWO_failedWriteKeepsMarker(t *testing.T) {
	t.Run("update from preshared_key to preshared_key_wo", func(t *testing.T) {
		h := newPskWOHarness(t)
		created := h.apply(nil, h.config("stateful-psk", nil))

		h.controller.mu.Lock()
		h.controller.failWrites = true
		h.controller.mu.Unlock()

		resp := h.applyRaw(created, h.config(nil, pskWOSecret))
		if len(resp.Diagnostics) == 0 {
			t.Fatal("update succeeded against a controller that rejects writes")
		}
		failed := &pskWOState{private: resp.Private}
		if h.marked(failed) {
			t.Errorf("failed update left the marker, private state %q", resp.Private)
		}
		if got := h.controller.storedKey(); got != "stateful-psk" {
			t.Errorf("controller key = %q, want the old key untouched", got)
		}
	})

	t.Run("update from preshared_key_wo to no key keeps the marker", func(t *testing.T) {
		h := newPskWOHarness(t)
		created := h.apply(nil, h.config(nil, pskWOSecret))

		h.controller.mu.Lock()
		h.controller.failWrites = true
		h.controller.mu.Unlock()

		cfg := h.config(nil, nil)
		cfg["name"] = h.str("renamed")
		resp := h.applyRaw(created, cfg)
		if len(resp.Diagnostics) == 0 {
			t.Fatal("update succeeded against a controller that rejects writes")
		}
		if !h.marked(&pskWOState{private: resp.Private}) {
			t.Errorf("failed update dropped the marker, private state %q", resp.Private)
		}
	})

	t.Run("create", func(t *testing.T) {
		h := newPskWOHarness(t)
		h.controller.mu.Lock()
		h.controller.failWrites = true
		h.controller.mu.Unlock()

		resp := h.applyRaw(nil, h.config(nil, pskWOSecret))
		if len(resp.Diagnostics) == 0 {
			t.Fatal("create succeeded against a controller that rejects writes")
		}
		if h.marked(&pskWOState{private: resp.Private}) {
			t.Errorf("failed create left the marker, private state %q", resp.Private)
		}
	})
}
