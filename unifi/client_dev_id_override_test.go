package unifi

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	fwresource "github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/ubiquiti-community/go-unifi/unifi"
)

// dev_id_override is the device type a client was manually set to. A client
// without an override reads as 0, the value that clears one.
func TestClientToModel_DevIdOverride(t *testing.T) {
	r := &clientResource{}
	v := int64(3263)

	for _, tc := range []struct {
		name string
		in   *int64
		want int64
	}{
		{"override", &v, 3263},
		{"none", nil, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client := &unifi.Client{MAC: "02:00:00:de:ad:03", DevIdOverride: tc.in}
			var model clientResourceModel
			if d := r.clientToModel(context.Background(), client, &model, "default"); d.HasError() {
				t.Fatalf("clientToModel: %v", d)
			}
			if model.DevIdOverride.IsNull() || model.DevIdOverride.ValueInt64() != tc.want {
				t.Errorf("dev_id_override = %v, want %d", model.DevIdOverride, tc.want)
			}
		})
	}
}

// The override is set through its own endpoint, only when the configured value
// differs from the controller's.
func TestDevIdOverrideChange(t *testing.T) {
	v := int64(3263)
	other := int64(4815)

	for _, tc := range []struct {
		name        string
		current     *int64
		planned     types.Int64
		wantValue   int64
		wantChanged bool
	}{
		{"unset in config", &v, types.Int64Unknown(), 0, false},
		{"null in config", &v, types.Int64Null(), 0, false},
		{"unchanged", &v, types.Int64Value(3263), 3263, false},
		{"changed", &v, types.Int64Value(4815), 4815, true},
		{"set from none", nil, types.Int64Value(4815), 4815, true},
		{"cleared", &other, types.Int64Value(0), 0, true},
		{"already clear", nil, types.Int64Value(0), 0, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			value, changed := devIdOverrideChange(tc.current, tc.planned)
			if changed != tc.wantChanged || value != tc.wantValue {
				t.Errorf("devIdOverrideChange = (%d, %t), want (%d, %t)",
					value, changed, tc.wantValue, tc.wantChanged)
			}
		})
	}
}

// The client PUT never carries dev_id_override: the controller sets it through
// the fingerprint endpoint, and echoing a stale value back could undo a change.
func TestMergeClient_DropsDevIdOverride(t *testing.T) {
	r := &clientResource{}
	v := int64(3263)
	merged := r.mergeClient(
		&unifi.Client{MAC: "02:00:00:de:ad:04", DevIdOverride: &v},
		&unifi.Client{MAC: "02:00:00:de:ad:04"},
	)
	if merged.DevIdOverride != nil {
		t.Errorf("DevIdOverride = %d, want nil", *merged.DevIdOverride)
	}
}

// The serialized PUT body must not carry dev_id_override either.
func TestMergeClient_PutBodyOmitsDevIdOverride(t *testing.T) {
	r := &clientResource{}
	v := int64(3263)
	merged := r.mergeClient(
		&unifi.Client{MAC: "02:00:00:de:ad:05", DevIdOverride: &v},
		&unifi.Client{MAC: "02:00:00:de:ad:05"},
	)
	body, err := json.Marshal(merged)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if strings.Contains(string(body), "dev_id_override") {
		t.Errorf("PUT body carries dev_id_override: %s", body)
	}
}

const (
	fakeDevIDClientID  = "65f0c0ffee00000000000d01"
	fakeDevIDClientMAC = "02:00:00:00:0d:01"
)

// devIDClientDocument is a client as UniFi Network 11 stores it, with
// dev_id_override as a string. An empty devIDOverride leaves the key out, as
// for a client with no override.
func devIDClientDocument(devIDOverride string) string {
	doc := `{
		"_id": "` + fakeDevIDClientID + `",
		"site_id": "site",
		"mac": "` + fakeDevIDClientMAC + `",
		"name": "Console",
		"use_fixedip": false,
		"fixed_ap_enabled": false,
		"local_dns_record_enabled": false`
	if devIDOverride != "" {
		doc += `,
		"dev_id_override": "` + devIDOverride + `"`
	}
	return doc + "\n}"
}

// devIDFakeController serves one client from a minimal fake controller
// (old-style API: 302 on /, cookie login at /api/login). A client POST or PUT
// merges its top-level keys into the stored document. The fingerprint
// endpoint sets dev_id_override (PUT) or clears it (DELETE), storing it as a
// string the way Network 11 does. Client writes and fingerprint calls are
// recorded.
type devIDFakeController struct {
	t            *testing.T
	mu           sync.Mutex
	doc          map[string]any
	writes       []map[string]any
	fingerprints []string
	// rejectFingerprint fails every fingerprint call with HTTP 400.
	rejectFingerprint bool
}

func newDevIDFakeController(t *testing.T, document string) (*devIDFakeController, *Client) {
	t.Helper()
	f := &devIDFakeController{t: t, doc: decodeJSONObject(t, document)}

	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" {
			http.Redirect(w, r, "/manage", http.StatusFound)
			return
		}
		http.NotFound(w, r)
	})
	mux.HandleFunc("/api/login", func(w http.ResponseWriter, r *http.Request) {
		http.SetCookie(w, &http.Cookie{Name: "unifises", Value: "fake-session", Path: "/"})
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"meta":{"rc":"ok"},"data":[]}`))
	})
	mux.HandleFunc("/api/s/default/rest/user", f.serveClient)
	mux.HandleFunc("/api/s/default/rest/user/"+fakeDevIDClientID, f.serveClient)
	mux.HandleFunc(
		"/v2/api/site/default/station/"+fakeDevIDClientMAC+"/fingerprint_override",
		f.serveFingerprint,
	)

	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	apiClient, err := unifi.New(context.Background(), &unifi.Config{
		BaseURL:  srv.URL,
		Username: "admin",
		Password: "admin",
	})
	if err != nil {
		t.Fatalf("creating client against fake controller: %v", err)
	}
	return f, &Client{ApiClient: apiClient, Site: "default"}
}

func (f *devIDFakeController) serveClient(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if r.Method == http.MethodPost || r.Method == http.MethodPut {
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			f.t.Errorf("decoding client %s body: %v", r.Method, err)
		}
		f.writes = append(f.writes, body)
		maps.Copy(f.doc, body)
		f.doc["_id"] = fakeDevIDClientID
	}
	raw, err := json.Marshal(f.doc)
	if err != nil {
		f.t.Errorf("encoding client: %v", err)
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(`{"meta":{"rc":"ok"},"data":[` + string(raw) + `]}`))
}

func (f *devIDFakeController) serveFingerprint(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var body struct {
		MAC           string `json:"mac"`
		DevIDOverride int64  `json:"dev_id_override"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		f.t.Errorf("decoding fingerprint body: %v", err)
	}
	f.fingerprints = append(f.fingerprints, fmt.Sprintf("%s %d", r.Method, body.DevIDOverride))

	w.Header().Set("Content-Type", "application/json")
	if f.rejectFingerprint {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"code":"api.err.Invalid","message":"api.err.Invalid"}`))
		return
	}
	if r.Method == http.MethodDelete {
		delete(f.doc, "dev_id_override")
	} else {
		f.doc["dev_id_override"] = strconv.FormatInt(body.DevIDOverride, 10)
	}
	_, _ = fmt.Fprintf(w, `{"mac":%q,"dev_id_override":%d,"search_query":""}`,
		body.MAC, body.DevIDOverride)
}

// devIDWritesCarryOverride reports whether any recorded client write sent
// dev_id_override.
func (f *devIDFakeController) devIDWritesCarryOverride() bool {
	return slices.ContainsFunc(f.writes, func(body map[string]any) bool {
		_, ok := body["dev_id_override"]
		return ok
	})
}

// nullObjectExcept returns an object of typ whose attributes are all null
// except those in set.
func nullObjectExcept(t *testing.T, typ tftypes.Type, set map[string]tftypes.Value) tftypes.Value {
	t.Helper()
	obj, ok := typ.(tftypes.Object)
	if !ok {
		t.Fatalf("schema type is %T, want tftypes.Object", typ)
	}
	vals := make(map[string]tftypes.Value, len(obj.AttributeTypes))
	for name, attrType := range obj.AttributeTypes {
		if v, ok := set[name]; ok {
			vals[name] = v
		} else {
			vals[name] = tftypes.NewValue(attrType, nil)
		}
	}
	return tftypes.NewValue(typ, vals)
}

// devIDResourceHarness drives a clientResource against the fake controller.
type devIDResourceHarness struct {
	r        *clientResource
	schema   fwresource.SchemaResponse
	identity fwresource.IdentitySchemaResponse
}

func newDevIDResourceHarness(c *Client) *devIDResourceHarness {
	ctx := context.Background()
	h := &devIDResourceHarness{r: &clientResource{client: c}}
	h.r.Schema(ctx, fwresource.SchemaRequest{}, &h.schema)
	h.r.IdentitySchema(ctx, fwresource.IdentitySchemaRequest{}, &h.identity)
	return h
}

func (h *devIDResourceHarness) newIdentity() *tfsdk.ResourceIdentity {
	return &tfsdk.ResourceIdentity{
		Raw: tftypes.NewValue(
			h.identity.IdentitySchema.Type().TerraformType(context.Background()), nil,
		),
		Schema: h.identity.IdentitySchema,
	}
}

func (h *devIDResourceHarness) emptyState() tfsdk.State {
	return tfsdk.State{
		Raw:    tftypes.NewValue(h.schema.Schema.Type().TerraformType(context.Background()), nil),
		Schema: h.schema.Schema,
	}
}

// importAndRead imports the fake client by MAC and reads it, as
// `terraform import` does.
func (h *devIDResourceHarness) importAndRead(t *testing.T) tfsdk.State {
	t.Helper()
	ctx := context.Background()
	importResp := &fwresource.ImportStateResponse{State: h.emptyState(), Identity: h.newIdentity()}
	h.r.ImportState(ctx, fwresource.ImportStateRequest{ID: fakeDevIDClientMAC}, importResp)
	if importResp.Diagnostics.HasError() {
		t.Fatalf("ImportState: %v", importResp.Diagnostics)
	}
	readResp := &fwresource.ReadResponse{State: importResp.State, Identity: h.newIdentity()}
	h.r.Read(ctx, fwresource.ReadRequest{
		State:    importResp.State,
		Identity: importResp.Identity,
	}, readResp)
	if readResp.Diagnostics.HasError() {
		t.Fatalf("Read: %v", readResp.Diagnostics)
	}
	return readResp.State
}

func (h *devIDResourceHarness) update(
	t *testing.T,
	prior tfsdk.State,
	plan clientResourceModel,
) *fwresource.UpdateResponse {
	t.Helper()
	ctx := context.Background()
	planned := tfsdk.Plan{Schema: h.schema.Schema}
	if d := planned.Set(ctx, &plan); d.HasError() {
		t.Fatalf("building plan: %v", d)
	}
	resp := &fwresource.UpdateResponse{State: prior, Identity: h.newIdentity()}
	h.r.Update(ctx, fwresource.UpdateRequest{
		State:  prior,
		Plan:   planned,
		Config: tfsdk.Config(planned),
	}, resp)
	return resp
}

func devIDStateModel(t *testing.T, s tfsdk.State) clientResourceModel {
	t.Helper()
	var m clientResourceModel
	if d := s.Get(context.Background(), &m); d.HasError() {
		t.Fatalf("reading state: %v", d)
	}
	return m
}

// An update sets the device type through the fingerprint endpoint: PUT for
// a new type, DELETE for 0, and no call when it already matches. The client
// PUT never carries the field.
func TestClientUpdateSetsDevIdOverride(t *testing.T) {
	for _, tc := range []struct {
		name             string
		planned          int64
		wantFingerprints []string
	}{
		{"changed", 4815, []string{"PUT 4815"}},
		{"cleared", 0, []string{"DELETE 0"}},
		{"unchanged", 3263, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f, c := newDevIDFakeController(t, devIDClientDocument("3263"))
			h := newDevIDResourceHarness(c)

			prior := h.importAndRead(t)
			state := devIDStateModel(t, prior)
			if got := state.DevIdOverride.ValueInt64(); got != 3263 {
				t.Fatalf("imported dev_id_override = %d, want 3263", got)
			}

			plan := state
			plan.DevIdOverride = types.Int64Value(tc.planned)
			resp := h.update(t, prior, plan)
			if resp.Diagnostics.HasError() {
				t.Fatalf("Update: %v", resp.Diagnostics)
			}

			if !slices.Equal(f.fingerprints, tc.wantFingerprints) {
				t.Errorf("fingerprint calls = %q, want %q", f.fingerprints, tc.wantFingerprints)
			}
			if len(f.writes) != 1 {
				t.Errorf("client PUTs = %d, want 1", len(f.writes))
			}
			if f.devIDWritesCarryOverride() {
				t.Errorf("client PUT carried dev_id_override: %v", f.writes)
			}
			if got := devIDStateModel(t, resp.State).DevIdOverride.ValueInt64(); got != tc.planned {
				t.Errorf("dev_id_override after update = %d, want %d", got, tc.planned)
			}
		})
	}
}

// When the controller rejects the device type, the update fails before the
// client PUT, so none of the other planned changes are half-applied.
func TestClientUpdateStopsWhenDevIdOverrideRejected(t *testing.T) {
	f, c := newDevIDFakeController(t, devIDClientDocument("3263"))
	f.rejectFingerprint = true
	h := newDevIDResourceHarness(c)

	prior := h.importAndRead(t)
	plan := devIDStateModel(t, prior)
	plan.Name = types.StringValue("Console (renamed)")
	plan.DevIdOverride = types.Int64Value(4815)
	resp := h.update(t, prior, plan)

	if !resp.Diagnostics.HasError() {
		t.Fatal("Update succeeded, want an error")
	}
	if summary := resp.Diagnostics.Errors()[0].Summary(); summary != "Error Setting Client Device Type" {
		t.Errorf("error summary = %q", summary)
	}
	if !strings.Contains(resp.Diagnostics.Errors()[0].Detail(), fakeDevIDClientMAC) {
		t.Errorf("error detail %q does not name the client", resp.Diagnostics.Errors()[0].Detail())
	}
	if len(f.writes) != 0 {
		t.Errorf("client PUTs = %d, want 0", len(f.writes))
	}
}

// On create the device type is set once the client exists, and neither the
// create POST nor the reconciling PUT carries it.
func TestClientCreateSetsDevIdOverride(t *testing.T) {
	for _, tc := range []struct {
		name   string
		reject bool
	}{
		{"set", false},
		{"rejected", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			f, c := newDevIDFakeController(t, devIDClientDocument(""))
			f.rejectFingerprint = tc.reject
			h := newDevIDResourceHarness(c)

			raw := nullObjectExcept(t, h.schema.Schema.Type().TerraformType(ctx),
				map[string]tftypes.Value{
					"mac":             tftypes.NewValue(tftypes.String, fakeDevIDClientMAC),
					"name":            tftypes.NewValue(tftypes.String, "Console"),
					"dev_id_override": tftypes.NewValue(tftypes.Number, 4815),
				})
			plan := tfsdk.Plan{Schema: h.schema.Schema, Raw: raw}
			resp := &fwresource.CreateResponse{State: h.emptyState(), Identity: h.newIdentity()}
			h.r.Create(ctx, fwresource.CreateRequest{
				Plan:   plan,
				Config: tfsdk.Config{Schema: h.schema.Schema, Raw: raw},
			}, resp)

			if !slices.Equal(f.fingerprints, []string{"PUT 4815"}) {
				t.Errorf("fingerprint calls = %q, want [PUT 4815]", f.fingerprints)
			}
			if len(f.writes) == 0 {
				t.Error("no client writes, want the create POST")
			}
			if f.devIDWritesCarryOverride() {
				t.Errorf("a client write carried dev_id_override: %v", f.writes)
			}

			if tc.reject {
				if !resp.Diagnostics.HasError() ||
					resp.Diagnostics.Errors()[0].Summary() != "Error Setting Client Device Type" {
					t.Fatalf("Create diagnostics = %v, want Error Setting Client Device Type",
						resp.Diagnostics)
				}
				return
			}
			if resp.Diagnostics.HasError() {
				t.Fatalf("Create: %v", resp.Diagnostics)
			}
			if got := devIDStateModel(t, resp.State).DevIdOverride.ValueInt64(); got != 4815 {
				t.Errorf("dev_id_override after create = %d, want 4815", got)
			}
		})
	}
}

// The data source reads the controller's device type, and 0 for none.
func TestClientDataSourceReadsDevIdOverride(t *testing.T) {
	for _, tc := range []struct {
		name string
		doc  string
		want int64
	}{
		{"override", devIDClientDocument("3263"), 3263},
		{"none", devIDClientDocument(""), 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			_, c := newDevIDFakeController(t, tc.doc)
			d := &clientDataSource{client: c}
			var schemaResp datasource.SchemaResponse
			d.Schema(ctx, datasource.SchemaRequest{}, &schemaResp)
			objType := schemaResp.Schema.Type().TerraformType(ctx)

			config := tfsdk.Config{
				Schema: schemaResp.Schema,
				Raw: nullObjectExcept(t, objType, map[string]tftypes.Value{
					"mac": tftypes.NewValue(tftypes.String, fakeDevIDClientMAC),
				}),
			}
			resp := &datasource.ReadResponse{
				State: tfsdk.State{Schema: schemaResp.Schema, Raw: tftypes.NewValue(objType, nil)},
			}
			d.Read(ctx, datasource.ReadRequest{Config: config}, resp)
			if resp.Diagnostics.HasError() {
				t.Fatalf("Read: %v", resp.Diagnostics)
			}

			var state clientDataSourceModel
			if diags := resp.State.Get(ctx, &state); diags.HasError() {
				t.Fatalf("reading state: %v", diags)
			}
			if got := state.DevIdOverride.ValueInt64(); got != tc.want {
				t.Errorf("dev_id_override = %d, want %d", got, tc.want)
			}
		})
	}
}
