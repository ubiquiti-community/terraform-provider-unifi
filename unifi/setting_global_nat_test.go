package unifi

import (
	"context"
	"maps"
	"reflect"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	fwresource "github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
)

// global_nat as UniFi Network 11.1.61 stores it.
func storedGlobalNat() map[string]any {
	return map[string]any{
		"key":                  "global_nat",
		"mode":                 "auto",
		"excluded_network_ids": []any{},
	}
}

func globalNatConfig(mode string, excluded any) map[string]any {
	return map[string]any{
		"global_nat": map[string]any{"mode": mode, "excluded_network_ids": excluded},
	}
}

func globalNatState(t *testing.T, obj types.Object) (string, []string) {
	t.Helper()
	if !isKnown(obj) {
		t.Fatalf("global_nat = %v, want a value", obj)
	}
	var m settingGlobalNatModel
	if d := obj.As(context.Background(), &m, basetypes.ObjectAsOptions{}); d.HasError() {
		t.Fatalf("global_nat: %v", d)
	}
	var excluded []string
	if d := m.ExcludedNetworkIDs.ElementsAs(context.Background(), &excluded, false); d.HasError() {
		t.Fatalf("global_nat.excluded_network_ids: %v", d)
	}
	return m.Mode.ValueString(), excluded
}

// global_nat writes only the keys that change. An empty excluded_network_ids
// is sent as [] to clear a stored list, although the go-unifi field is
// omitempty, and an unset one keeps the stored list.
func TestSettingGlobalNatWrites(t *testing.T) {
	stored := func() []map[string]any {
		return append(storedSettingKeys(), storedGlobalNat())
	}

	t.Run("unset", func(t *testing.T) {
		r, puts := newSettingsFakeController(t, stored())
		created := settingCreate(t, r, map[string]any{})
		if got := puts(); len(got) != 0 {
			t.Errorf("create without global_nat wrote %v", got)
		}
		if state := stateModel(t, created); !state.GlobalNat.IsNull() {
			t.Errorf("global_nat = %v, want null", state.GlobalNat)
		}
	})

	t.Run("set and clear", func(t *testing.T) {
		r, puts := newSettingsFakeController(t, stored())
		created := settingCreate(t, r, globalNatConfig("custom", []any{"net-a", "net-b"}))
		want := map[string]map[string]any{"global_nat": {
			"key": "global_nat", "mode": "custom",
			"excluded_network_ids": []any{"net-a", "net-b"},
		}}
		if got := puts(); !reflect.DeepEqual(got, want) {
			t.Errorf("create wrote %v, want %v", got, want)
		}
		mode, excluded := globalNatState(t, stateModel(t, created).GlobalNat)
		if mode != "custom" || !reflect.DeepEqual(excluded, []string{"net-a", "net-b"}) {
			t.Errorf("global_nat = %q %v, want custom [net-a net-b]", mode, excluded)
		}

		settingUpdate(t, r, *created, globalNatConfig("custom", []any{"net-a", "net-b"}))
		if got := puts(); len(got) != 0 {
			t.Errorf("unchanged update wrote %v", got)
		}

		settingUpdate(t, r, *created, globalNatConfig("custom", []any{}))
		want = map[string]map[string]any{"global_nat": {
			"key": "global_nat", "excluded_network_ids": []any{},
		}}
		if got := puts(); !reflect.DeepEqual(got, want) {
			t.Errorf("clearing update wrote %v, want %v", got, want)
		}
	})

	t.Run("unset list keeps the stored one", func(t *testing.T) {
		doc := storedGlobalNat()
		doc["mode"] = "custom"
		doc["excluded_network_ids"] = []any{"net-a"}
		r, puts := newSettingsFakeController(t, append(storedSettingKeys(), doc))
		created := settingCreate(t, r, globalNatConfig("off", tfUnknown))
		want := map[string]map[string]any{"global_nat": {"key": "global_nat", "mode": "off"}}
		if got := puts(); !reflect.DeepEqual(got, want) {
			t.Errorf("create wrote %v, want %v", got, want)
		}
		mode, excluded := globalNatState(t, stateModel(t, created).GlobalNat)
		if mode != "off" || !reflect.DeepEqual(excluded, []string{"net-a"}) {
			t.Errorf("global_nat = %q %v, want off [net-a]", mode, excluded)
		}
	})

	t.Run("not stored", func(t *testing.T) {
		r, puts := newSettingsFakeController(t, storedSettingKeys())
		created := settingCreate(t, r, globalNatConfig("custom", []any{}))
		want := map[string]map[string]any{"global_nat": {"key": "global_nat", "mode": "custom"}}
		if got := puts(); !reflect.DeepEqual(got, want) {
			t.Errorf("create wrote %v, want %v", got, want)
		}
		mode, excluded := globalNatState(t, stateModel(t, created).GlobalNat)
		if mode != "custom" || len(excluded) != 0 {
			t.Errorf("global_nat = %q %v, want custom []", mode, excluded)
		}
	})
}

// A refresh keeps the configured order of excluded_network_ids when the
// controller returns the same networks reordered, and reads a changed list.
func TestSettingGlobalNatReadKeepsOrder(t *testing.T) {
	r, _ := newSettingsFakeController(t, []map[string]any{storedGlobalNat()})
	created := settingCreate(t, r, globalNatConfig("custom", []any{"net-a", "net-b"}))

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
		_, excluded := globalNatState(t, m.GlobalNat)
		return excluded
	}

	storedSettingSet(t, r, "global_nat", "excluded_network_ids", []string{"net-b", "net-a"})
	if got := read(); !reflect.DeepEqual(got, []string{"net-a", "net-b"}) {
		t.Errorf("reordered excluded_network_ids read as %v, want the configured order", got)
	}
	storedSettingSet(t, r, "global_nat", "excluded_network_ids", []string{"net-c"})
	if got := read(); !reflect.DeepEqual(got, []string{"net-c"}) {
		t.Errorf("changed excluded_network_ids read as %v, want [net-c]", got)
	}
}

// A controller error while reading or writing global_nat fails the apply with
// a diagnostic naming the setting.
func TestSettingGlobalNatErrors(t *testing.T) {
	config := globalNatConfig("custom", []any{"net-a"})
	for _, tt := range []struct{ fail, want string }{
		{"read", "Error Creating Global NAT Setting"},
		{"write", "Error Creating Global NAT Setting"},
		{"readback", "Error Reading Global NAT Setting"},
	} {
		t.Run(tt.fail, func(t *testing.T) {
			doc := storedGlobalNat()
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
		doc := storedGlobalNat()
		r, _ := newSettingsFakeController(t, []map[string]any{doc})
		created := settingCreate(t, r, config)
		doc["_fail"] = "write"

		s := resourceSchema(t, r)
		attrs := globalNatConfig("off", []any{"net-a"})
		resp := &fwresource.UpdateResponse{State: created.State, Identity: created.Identity}
		r.Update(context.Background(), fwresource.UpdateRequest{
			Plan: tfPlan(t, s, attrs), Config: tfConfig(t, s, attrs), State: created.State,
		}, resp)
		if !resp.Diagnostics.HasError() {
			t.Fatal("Update succeeded, want a write error")
		}
		if got := resp.Diagnostics.Errors()[0].Summary(); got != "Error Updating Global NAT Setting" {
			t.Errorf("error = %q", got)
		}
	})
}

// Import populates global_nat from the controller, a refresh reads a mode
// changed on the controller, and a configuration that leaves global_nat out
// does not write the imported value back.
func TestSettingGlobalNatImportAndRead(t *testing.T) {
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
	if mode, excluded := globalNatState(t, state.GlobalNat); mode != "auto" ||
		len(excluded) != 0 {
		t.Errorf("imported global_nat = %q %v, want auto []", mode, excluded)
	}

	fc.docs["global_nat"] = `{"key":"global_nat","mode":"custom","excluded_network_ids":["net-a"]}`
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
	if mode, excluded := globalNatState(t, refreshed.GlobalNat); mode != "custom" ||
		!reflect.DeepEqual(excluded, []string{"net-a"}) {
		t.Errorf("refreshed global_nat = %q %v, want custom [net-a]", mode, excluded)
	}

	// The plan differs from state in global_nat, but the configuration omits
	// it.
	plan := refreshed
	plan.GlobalNat = types.ObjectValueMust(globalNatAttrTypes, map[string]attr.Value{
		"mode":                 types.StringValue("off"),
		"excluded_network_ids": types.ListValueMust(types.StringType, nil),
	})
	config := plan
	config.GlobalNat = types.ObjectNull(globalNatAttrTypes)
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
		t.Errorf("update wrote %v, want nothing: global_nat is not configured", fc.puts)
	}

	// A controller that no longer stores the setting reads the section as
	// unset.
	delete(fc.docs, "global_nat")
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
	if !refreshed.GlobalNat.IsNull() {
		t.Errorf("global_nat = %v, want null once the controller drops it", refreshed.GlobalNat)
	}
}
