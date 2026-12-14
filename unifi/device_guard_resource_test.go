package unifi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	ui "github.com/ubiquiti-community/go-unifi/unifi"
)

func TestDeviceGuardConfig(t *testing.T) {
	ctx := t.Context()
	hours := int64(24)
	learn := true
	live := ui.DeviceGuardConfig{
		KeepInternetAccess: true,
		AutoReleaseHours:   &hours,
		LearningEnabled:    &learn,
		ExcludedMACs:       []string{"02:00:00:00:00:01"},
	}
	m := deviceGuardModel{
		Enabled:     types.BoolValue(true),
		NetworkMode: types.StringValue("custom"),
		NetworkIDs: types.SetValueMust(
			types.StringType,
			[]attr.Value{types.StringValue("b"), types.StringValue("a")},
		),
		Response:     types.StringValue("alert"),
		ExcludedMACs: types.SetUnknown(types.StringType),
	}
	var d diag.Diagnostics
	cfg := m.config(ctx, live, &d)
	if d.HasError() || !slices.Equal(cfg.NetworkIDs, []string{"a", "b"}) ||
		!cfg.KeepInternetAccess ||
		cfg.AutoReleaseHours == nil ||
		cfg.LearningEnabled != nil ||
		!slices.Equal(cfg.ExcludedMACs, live.ExcludedMACs) {
		t.Fatalf("unexpected overlay: %+v %v", cfg, d)
	}
	m.ExcludedMACs = types.SetValueMust(types.StringType, nil)
	m.KeepInternetAccess = types.BoolValue(false)
	m.AutoRelease = types.BoolValue(false)
	m.LearningEnabled = types.BoolValue(false)
	cfg = m.config(ctx, live, &d)
	if d.HasError() || len(cfg.ExcludedMACs) != 0 || cfg.KeepInternetAccess ||
		cfg.AutoReleaseHours != nil ||
		cfg.LearningEnabled == nil ||
		*cfg.LearningEnabled {
		t.Fatalf("explicit clears lost: %+v %v", cfg, d)
	}
}

func TestDeviceGuardLifecycle(t *testing.T) {
	ctx := t.Context()
	mux := http.NewServeMux()
	mux.HandleFunc("/api/login", func(w http.ResponseWriter, _ *http.Request) {
		http.SetCookie(w, &http.Cookie{Name: "unifises", Value: "fake-session", Path: "/"})
		_, _ = w.Write([]byte(`{"meta":{"rc":"ok"},"data":[]}`))
	})
	mux.HandleFunc(
		"/{$}",
		func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/manage", http.StatusFound) },
	)
	var writes int
	mux.HandleFunc(
		"/v2/api/site/lab/device-guard/setting",
		func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			if r.Method == http.MethodPut {
				writes++
				var body map[string]json.RawMessage
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
					t.Error(err)
				}
				if body["learning_enabled"] != nil || body["decoys"] != nil ||
					string(body["network_ids"]) != `["net"]` {
					t.Errorf("unexpected PUT: %v", body)
				}
				w.WriteHeader(http.StatusNoContent)
				return
			}
			_, _ = w.Write(
				[]byte(
					`{"enabled":true,"network_mode":"custom","network_ids":["net"],"response":"alert","excluded_macs":[],"learning_enabled":false,"decoys":[{"network_id":"net","ip_address":"192.0.2.2","version":"v4","state":"active"}]}`,
				),
			)
		},
	)
	srv := httptest.NewServer(mux)
	defer srv.Close()
	c, err := ui.New(ctx, &ui.Config{BaseURL: srv.URL, Username: "admin", Password: "test"})
	if err != nil {
		t.Fatal(err)
	}
	r := deviceGuardResource{client: &Client{ApiClient: c, Site: "default"}}
	var sch resource.SchemaResponse
	r.Schema(ctx, resource.SchemaRequest{}, &sch)
	state := tfsdk.State{
		Schema: sch.Schema,
		Raw:    tftypes.NewValue(sch.Schema.Type().TerraformType(ctx), nil),
	}
	imp := resource.ImportStateResponse{State: state}
	r.ImportState(ctx, resource.ImportStateRequest{ID: "lab"}, &imp)
	if imp.Diagnostics.HasError() {
		t.Fatal(imp.Diagnostics)
	}
	read := resource.ReadResponse{State: imp.State}
	r.Read(ctx, resource.ReadRequest{State: imp.State}, &read)
	if read.Diagnostics.HasError() {
		t.Fatal(read.Diagnostics)
	}
	var got deviceGuardModel
	if d := read.State.Get(ctx, &got); d.HasError() {
		t.Fatal(d)
	}
	if got.ID.ValueString() != "lab" || len(got.Decoys.Elements()) != 1 || writes != 0 {
		t.Fatalf("unexpected import: %+v", got)
	}
	plan := tfsdk.Plan{Raw: read.State.Raw, Schema: sch.Schema}
	input := read.State
	if d := input.SetAttribute(ctx, path.Root("learning_enabled"), types.BoolNull()); d.HasError() {
		t.Fatal(d)
	}
	cfg := tfsdk.Config{Raw: input.Raw, Schema: sch.Schema}
	up := resource.UpdateResponse{State: read.State}
	r.Update(ctx, resource.UpdateRequest{Plan: plan, Config: cfg, State: read.State}, &up)
	if up.Diagnostics.HasError() {
		t.Fatal(up.Diagnostics)
	}
	r.Delete(ctx, resource.DeleteRequest{State: up.State}, &resource.DeleteResponse{})
	if writes != 1 {
		t.Fatalf("got %d writes, want one", writes)
	}
}
