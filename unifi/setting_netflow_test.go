package unifi

import (
	"context"
	"maps"
	"reflect"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/path"
	fwresource "github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
)

// netflow as UniFi Network 11.1.61 stores it before it is ever turned on.
func storedNetflow() map[string]any {
	return map[string]any{
		"key":                    "netflow",
		"enabled":                false,
		"sampling_rate":          512,
		"auto_engine_id_enabled": true,
		"port":                   2055,
		"refresh_rate":           20,
		"version":                10,
		"sampling_mode":          "hash",
		"export_frequency":       5,
	}
}

// netflowConfig sets the given attributes; the others are computed and
// unknown until the controller reports them.
func netflowConfig(set map[string]any) map[string]any {
	block := map[string]any{}
	for name := range netflowAttrTypes {
		block[name] = tfUnknown
	}
	maps.Copy(block, set)
	return map[string]any{"netflow": block}
}

func netflowState(t *testing.T, obj types.Object) settingNetflowModel {
	t.Helper()
	if !isKnown(obj) {
		t.Fatalf("netflow = %v, want a value", obj)
	}
	var m settingNetflowModel
	if d := obj.As(context.Background(), &m, basetypes.ObjectAsOptions{}); d.HasError() {
		t.Fatalf("netflow: %v", d)
	}
	return m
}

func netflowNetworks(t *testing.T, m settingNetflowModel) []string {
	t.Helper()
	var ids []string
	if d := m.NetworkIDs.ElementsAs(context.Background(), &ids, false); d.HasError() {
		t.Fatalf("netflow.network_ids: %v", d)
	}
	return ids
}

var netflowEnable = map[string]any{
	"enabled":     true,
	"network_ids": []any{"net-a", "net-b"},
	"server":      "192.0.2.10",
}

// netflow writes only the attributes that change, on top of the stored
// document: turning export on keeps the controller's port, version and
// sampling, and turning it off sends nothing but enabled.
func TestSettingNetflowWritesOnlyChangedAttributes(t *testing.T) {
	stored := func() []map[string]any {
		return append(storedSettingKeys(), storedNetflow())
	}

	t.Run("unset", func(t *testing.T) {
		r, puts := newSettingsFakeController(t, stored())
		created := settingCreate(t, r, map[string]any{})
		if got := puts(); len(got) != 0 {
			t.Errorf("create without netflow wrote %v", got)
		}
		if state := stateModel(t, created); !state.Netflow.IsNull() {
			t.Errorf("netflow = %v, want null", state.Netflow)
		}
	})

	t.Run("set", func(t *testing.T) {
		r, puts := newSettingsFakeController(t, stored())
		created := settingCreate(t, r, netflowConfig(netflowEnable))
		want := map[string]map[string]any{"netflow": {
			"key": "netflow", "enabled": true,
			"network_ids": []any{"net-a", "net-b"}, "server": "192.0.2.10",
		}}
		if got := puts(); !reflect.DeepEqual(got, want) {
			t.Errorf("create wrote %v, want %v", got, want)
		}
		got := netflowState(t, stateModel(t, created).Netflow)
		if got.Port.ValueInt64() != 2055 || got.Version.ValueInt64() != 10 ||
			got.SamplingMode.ValueString() != "hash" || got.SamplingRate.ValueInt64() != 512 ||
			got.ExportFrequency.ValueInt64() != 5 || got.RefreshRate.ValueInt64() != 20 ||
			!got.AutoEngineIDEnabled.ValueBool() || !got.EngineID.IsNull() {
			t.Errorf("netflow = %+v, want the stored port, version, sampling and engine ID", got)
		}
		if ids := netflowNetworks(t, got); !reflect.DeepEqual(ids, []string{"net-a", "net-b"}) {
			t.Errorf("netflow.network_ids = %v", ids)
		}

		settingUpdate(t, r, *created, netflowConfig(netflowEnable))
		if got := puts(); len(got) != 0 {
			t.Errorf("unchanged update wrote %v", got)
		}

		changed := maps.Clone(netflowEnable)
		changed["port"] = 9995
		changed["auto_engine_id_enabled"] = false
		changed["engine_id"] = 7
		settingUpdate(t, r, *created, netflowConfig(changed))
		want = map[string]map[string]any{"netflow": {
			"key": "netflow", "port": float64(9995),
			"auto_engine_id_enabled": false, "engine_id": float64(7),
		}}
		if got := puts(); !reflect.DeepEqual(got, want) {
			t.Errorf("update wrote %v, want %v", got, want)
		}

		settingUpdate(t, r, *created, netflowConfig(map[string]any{"enabled": false}))
		want = map[string]map[string]any{"netflow": {"key": "netflow", "enabled": false}}
		if got := puts(); !reflect.DeepEqual(got, want) {
			t.Errorf("disabling update wrote %v, want %v", got, want)
		}
	})

	t.Run("not stored", func(t *testing.T) {
		r, puts := newSettingsFakeController(t, storedSettingKeys())
		config := maps.Clone(netflowEnable)
		config["port"] = 2055
		config["version"] = 9
		config["sampling_mode"] = "off"
		created := settingCreate(t, r, netflowConfig(config))
		want := map[string]map[string]any{"netflow": {
			"key": "netflow", "enabled": true,
			"network_ids": []any{"net-a", "net-b"}, "server": "192.0.2.10",
			"port": float64(2055), "version": float64(9), "sampling_mode": "off",
		}}
		if got := puts(); !reflect.DeepEqual(got, want) {
			t.Errorf("create wrote %v, want %v", got, want)
		}
		got := netflowState(t, stateModel(t, created).Netflow)
		if got.Version.ValueInt64() != 9 || !got.SamplingRate.IsNull() {
			t.Errorf("netflow = %+v, want version 9 and no sampling rate", got)
		}
	})
}

// A refresh keeps the configured order of network_ids when the controller
// returns the same networks reordered, and reads a changed list.
func TestSettingNetflowReadKeepsOrder(t *testing.T) {
	r, _ := newSettingsFakeController(t, []map[string]any{storedNetflow()})
	created := settingCreate(t, r, netflowConfig(netflowEnable))

	read := func() []string {
		t.Helper()
		resp := &fwresource.ReadResponse{State: created.State, Identity: created.Identity}
		r.Read(
			context.Background(),
			fwresource.ReadRequest{State: created.State, Identity: created.Identity},
			resp,
		)
		if resp.Diagnostics.HasError() {
			t.Fatalf("Read: %v", resp.Diagnostics)
		}
		var m settingResourceModel
		if d := resp.State.Get(context.Background(), &m); d.HasError() {
			t.Fatal(d)
		}
		return netflowNetworks(t, netflowState(t, m.Netflow))
	}

	storedSettingSet(t, r, "netflow", "network_ids", []string{"net-b", "net-a"})
	if got := read(); !reflect.DeepEqual(got, []string{"net-a", "net-b"}) {
		t.Errorf("reordered network_ids read as %v, want the configured order", got)
	}
	storedSettingSet(t, r, "netflow", "network_ids", []string{"net-c"})
	if got := read(); !reflect.DeepEqual(got, []string{"net-c"}) {
		t.Errorf("changed network_ids read as %v, want [net-c]", got)
	}
}

// A controller error while reading or writing netflow fails the apply with a
// diagnostic naming the setting.
func TestSettingNetflowErrors(t *testing.T) {
	config := netflowConfig(netflowEnable)
	for _, tt := range []struct{ fail, want string }{
		{"read", "Error Creating NetFlow Setting"},
		{"write", "Error Creating NetFlow Setting"},
		{"readback", "Error Reading NetFlow Setting"},
	} {
		t.Run(tt.fail, func(t *testing.T) {
			doc := storedNetflow()
			doc["_fail"] = tt.fail
			r, _ := newSettingsFakeController(t, []map[string]any{doc})
			resp := createSettings(t, r, config)
			if !resp.Diagnostics.HasError() {
				t.Fatal("Create succeeded, want an error")
			}
			if got := resp.Diagnostics.Errors()[0].Summary(); got != tt.want {
				t.Errorf("error = %q, want %q", got, tt.want)
			}
		})
	}

	t.Run("update write", func(t *testing.T) {
		doc := storedNetflow()
		r, _ := newSettingsFakeController(t, []map[string]any{doc})
		created := settingCreate(t, r, config)
		doc["_fail"] = "write"

		s := resourceSchema(t, r)
		attrs := netflowConfig(map[string]any{"enabled": false})
		resp := &fwresource.UpdateResponse{State: created.State, Identity: created.Identity}
		r.Update(context.Background(), fwresource.UpdateRequest{
			Plan: tfPlan(t, s, attrs), Config: tfConfig(t, s, attrs), State: created.State,
		}, resp)
		if !resp.Diagnostics.HasError() {
			t.Fatal("Update succeeded, want a write error")
		}
		if got := resp.Diagnostics.Errors()[0].Summary(); got != "Error Updating NetFlow Setting" {
			t.Errorf("error = %q", got)
		}
	})
}

// Import populates netflow from the controller, a refresh reads a change made
// on the controller, and a configuration that leaves netflow out does not
// write the imported value back.
func TestSettingNetflowImportAndRead(t *testing.T) {
	ctx := context.Background()
	fc := &fakeSettingController{docs: maps.Clone(allSettingDocuments)}
	r := &settingResource{client: newSettingFakeControllerClient(t, fc)}

	imported := importSettings(ctx, t, r, false)
	if imported.Diagnostics.HasError() {
		t.Fatalf("ImportState: %v", imported.Diagnostics)
	}
	var state settingResourceModel
	if d := imported.State.Get(ctx, &state); d.HasError() {
		t.Fatalf("reading imported state: %v", d)
	}
	if got := netflowState(t, state.Netflow); got.Enabled.ValueBool() ||
		got.Port.ValueInt64() != 2055 || !got.NetworkIDs.IsNull() || !got.Server.IsNull() {
		t.Errorf("imported netflow = %+v", got)
	}

	fc.docs["netflow"] = `{"key":"netflow","enabled":true,"network_ids":["net-a"],` +
		`"server":"collector.example.com","port":"9995","version":9}`
	readResp := &fwresource.ReadResponse{State: imported.State, Identity: imported.Identity}
	r.Read(
		ctx,
		fwresource.ReadRequest{State: imported.State, Identity: imported.Identity},
		readResp,
	)
	if readResp.Diagnostics.HasError() {
		t.Fatalf("Read: %v", readResp.Diagnostics)
	}
	var refreshed settingResourceModel
	if d := readResp.State.Get(ctx, &refreshed); d.HasError() {
		t.Fatal(d)
	}
	got := netflowState(t, refreshed.Netflow)
	if !got.Enabled.ValueBool() || got.Server.ValueString() != "collector.example.com" ||
		got.Port.ValueInt64() != 9995 || got.Version.ValueInt64() != 9 {
		t.Errorf("refreshed netflow = %+v", got)
	}
	if ids := netflowNetworks(t, got); !reflect.DeepEqual(ids, []string{"net-a"}) {
		t.Errorf("refreshed netflow.network_ids = %v, want [net-a]", ids)
	}

	// The plan differs from state in netflow, but the configuration omits it.
	plan := refreshed
	attrs := maps.Clone(refreshed.Netflow.Attributes())
	attrs["enabled"] = types.BoolValue(false)
	plan.Netflow = types.ObjectValueMust(netflowAttrTypes, attrs)
	config := plan
	config.Netflow = types.ObjectNull(netflowAttrTypes)
	planned := tfsdk.Plan{Schema: readResp.State.Schema}
	if d := planned.Set(ctx, &plan); d.HasError() {
		t.Fatalf("building plan: %v", d)
	}
	configPlan := tfsdk.Plan{Schema: readResp.State.Schema}
	if d := configPlan.Set(ctx, &config); d.HasError() {
		t.Fatalf("building config: %v", d)
	}

	fc.puts = nil
	updateResp := &fwresource.UpdateResponse{State: readResp.State, Identity: readResp.Identity}
	r.Update(ctx, fwresource.UpdateRequest{
		State: readResp.State, Plan: planned, Config: tfsdk.Config(configPlan),
		Identity: readResp.Identity,
	}, updateResp)
	if updateResp.Diagnostics.HasError() {
		t.Fatalf("Update: %v", updateResp.Diagnostics)
	}
	if len(fc.puts) != 0 {
		t.Errorf("update wrote %v, want nothing: netflow is not configured", fc.puts)
	}

	// A controller that no longer stores the setting reads the section as
	// unset.
	delete(fc.docs, "netflow")
	readResp = &fwresource.ReadResponse{State: imported.State, Identity: imported.Identity}
	r.Read(
		ctx,
		fwresource.ReadRequest{State: imported.State, Identity: imported.Identity},
		readResp,
	)
	if readResp.Diagnostics.HasError() {
		t.Fatalf("Read: %v", readResp.Diagnostics)
	}
	if d := readResp.State.Get(ctx, &refreshed); d.HasError() {
		t.Fatal(d)
	}
	if !refreshed.Netflow.IsNull() {
		t.Errorf("netflow = %v, want null once the controller drops it", refreshed.Netflow)
	}
}

// netflow rejects an empty network_ids: the go-unifi field is omitempty, so
// an empty list would never reach the controller, which requires a network
// while export is on anyway.
func TestSettingNetflowRejectsEmptyNetworkIDs(t *testing.T) {
	block, ok := netflowSchemaAttribute().(schema.SingleNestedAttribute)
	if !ok {
		t.Fatal("netflow is not a single nested attribute")
	}
	ids, ok := block.Attributes["network_ids"].(schema.ListAttribute)
	if !ok {
		t.Fatal("netflow.network_ids is not a list attribute")
	}
	for _, tt := range []struct {
		name    string
		value   types.List
		wantErr bool
	}{
		{"empty", types.ListValueMust(types.StringType, []attr.Value{}), true},
		{"one network", types.ListValueMust(types.StringType, []attr.Value{
			types.StringValue("net-a"),
		}), false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			req := validator.ListRequest{
				Path:        path.Root("netflow").AtName("network_ids"),
				ConfigValue: tt.value,
			}
			var resp validator.ListResponse
			for _, v := range ids.Validators {
				v.ValidateList(context.Background(), req, &resp)
			}
			if resp.Diagnostics.HasError() != tt.wantErr {
				t.Errorf("errors = %v, want error %v", resp.Diagnostics, tt.wantErr)
			}
		})
	}
}
