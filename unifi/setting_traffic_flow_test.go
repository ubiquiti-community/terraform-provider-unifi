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

// traffic_flow as UniFi Network 11.1.61 stores it.
func storedTrafficFlow() map[string]any {
	return map[string]any{
		"key":                             "traffic_flow",
		"enabled_allowed_traffic":         true,
		"gateway_dns_enabled":             false,
		"unifi_services_enabled":          true,
		"unifi_device_management_enabled": false,
	}
}

// trafficFlowConfig sets the given attributes; the others are computed and
// unknown until the controller reports them.
func trafficFlowConfig(set map[string]any) map[string]any {
	block := map[string]any{}
	for name := range trafficFlowAttrTypes {
		block[name] = tfUnknown
	}
	maps.Copy(block, set)
	return map[string]any{"traffic_flow": block}
}

func trafficFlowState(t *testing.T, obj types.Object) settingTrafficFlowModel {
	t.Helper()
	if !isKnown(obj) {
		t.Fatalf("traffic_flow = %v, want a value", obj)
	}
	var m settingTrafficFlowModel
	if d := obj.As(context.Background(), &m, basetypes.ObjectAsOptions{}); d.HasError() {
		t.Fatalf("traffic_flow: %v", d)
	}
	return m
}

// traffic_flow writes only the attributes that change: the go-unifi struct
// has plain booleans, so a write built from scratch would turn the unset
// ones off.
func TestSettingTrafficFlowWritesOnlyChangedFlags(t *testing.T) {
	stored := func() []map[string]any {
		return append(storedSettingKeys(), storedTrafficFlow())
	}

	t.Run("unset", func(t *testing.T) {
		r, puts := newSettingsFakeController(t, stored())
		created := settingCreate(t, r, map[string]any{})
		if got := puts(); len(got) != 0 {
			t.Errorf("create without traffic_flow wrote %v", got)
		}
		if state := stateModel(t, created); !state.TrafficFlow.IsNull() {
			t.Errorf("traffic_flow = %v, want null", state.TrafficFlow)
		}
	})

	t.Run("set", func(t *testing.T) {
		r, puts := newSettingsFakeController(t, stored())
		created := settingCreate(t, r, trafficFlowConfig(map[string]any{
			"gateway_dns_enabled": true,
		}))
		want := map[string]map[string]any{
			"traffic_flow": {"key": "traffic_flow", "gateway_dns_enabled": true},
		}
		if got := puts(); !reflect.DeepEqual(got, want) {
			t.Errorf("create wrote %v, want %v", got, want)
		}
		got := trafficFlowState(t, stateModel(t, created).TrafficFlow)
		wantState := settingTrafficFlowModel{
			EnabledAllowedTraffic:        types.BoolValue(true),
			GatewayDNSEnabled:            types.BoolValue(true),
			UnifiServicesEnabled:         types.BoolValue(true),
			UnifiDeviceManagementEnabled: types.BoolValue(false),
		}
		if got != wantState {
			t.Errorf("traffic_flow = %+v, want %+v", got, wantState)
		}

		settingUpdate(t, r, *created, trafficFlowConfig(map[string]any{
			"gateway_dns_enabled": true,
		}))
		if got := puts(); len(got) != 0 {
			t.Errorf("unchanged update wrote %v", got)
		}

		settingUpdate(t, r, *created, trafficFlowConfig(map[string]any{
			"gateway_dns_enabled":     true,
			"enabled_allowed_traffic": false,
		}))
		want = map[string]map[string]any{
			"traffic_flow": {"key": "traffic_flow", "enabled_allowed_traffic": false},
		}
		if got := puts(); !reflect.DeepEqual(got, want) {
			t.Errorf("update wrote %v, want %v", got, want)
		}
	})

	t.Run("not stored", func(t *testing.T) {
		r, puts := newSettingsFakeController(t, storedSettingKeys())
		created := settingCreate(t, r, trafficFlowConfig(map[string]any{
			"enabled_allowed_traffic":         true,
			"gateway_dns_enabled":             false,
			"unifi_services_enabled":          true,
			"unifi_device_management_enabled": false,
		}))
		want := map[string]map[string]any{"traffic_flow": {
			"key": "traffic_flow", "enabled_allowed_traffic": true,
			"unifi_services_enabled": true,
		}}
		if got := puts(); !reflect.DeepEqual(got, want) {
			t.Errorf("create wrote %v, want %v", got, want)
		}
		got := trafficFlowState(t, stateModel(t, created).TrafficFlow)
		if !got.EnabledAllowedTraffic.ValueBool() || got.GatewayDNSEnabled.ValueBool() {
			t.Errorf("traffic_flow = %+v", got)
		}
	})
}

// A controller error while reading or writing traffic_flow fails the apply
// with a diagnostic naming the setting.
func TestSettingTrafficFlowErrors(t *testing.T) {
	config := trafficFlowConfig(map[string]any{"gateway_dns_enabled": true})
	for _, tt := range []struct{ fail, want string }{
		{"read", "Error Creating Traffic Flow Setting"},
		{"write", "Error Creating Traffic Flow Setting"},
		{"readback", "Error Reading Traffic Flow Setting"},
	} {
		t.Run(tt.fail, func(t *testing.T) {
			doc := storedTrafficFlow()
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
		doc := storedTrafficFlow()
		r, _ := newSettingsFakeController(t, []map[string]any{doc})
		created := settingCreate(t, r, config)
		doc["_fail"] = "write"

		s := resourceSchema(t, r)
		attrs := trafficFlowConfig(map[string]any{"gateway_dns_enabled": false})
		resp := &fwresource.UpdateResponse{State: created.State, Identity: created.Identity}
		r.Update(context.Background(), fwresource.UpdateRequest{
			Plan: tfPlan(t, s, attrs), Config: tfConfig(t, s, attrs), State: created.State,
		}, resp)
		if !resp.Diagnostics.HasError() {
			t.Fatal("Update succeeded, want a write error")
		}
		if got := resp.Diagnostics.Errors()[0].Summary(); got != "Error Updating Traffic Flow Setting" {
			t.Errorf("error = %q", got)
		}
	})
}

// Import populates traffic_flow from the controller, a refresh reads a flag
// changed on the controller, and a configuration that leaves traffic_flow out
// does not write the imported value back.
func TestSettingTrafficFlowImportAndRead(t *testing.T) {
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
	if got := trafficFlowState(t, state.TrafficFlow); !got.EnabledAllowedTraffic.ValueBool() ||
		!got.UnifiServicesEnabled.ValueBool() || got.GatewayDNSEnabled.ValueBool() {
		t.Errorf("imported traffic_flow = %+v", got)
	}

	fc.docs["traffic_flow"] = `{"key":"traffic_flow","enabled_allowed_traffic":false}`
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
	if got := trafficFlowState(t, refreshed.TrafficFlow); got.EnabledAllowedTraffic.ValueBool() {
		t.Errorf("refreshed traffic_flow = %+v, want enabled_allowed_traffic false", got)
	}

	// The plan differs from state in traffic_flow, but the configuration
	// omits it.
	plan := refreshed
	plan.TrafficFlow = types.ObjectValueMust(trafficFlowAttrTypes, map[string]attr.Value{
		"enabled_allowed_traffic":         types.BoolValue(true),
		"gateway_dns_enabled":             types.BoolValue(true),
		"unifi_services_enabled":          types.BoolValue(true),
		"unifi_device_management_enabled": types.BoolValue(true),
	})
	config := plan
	config.TrafficFlow = types.ObjectNull(trafficFlowAttrTypes)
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
		t.Errorf("update wrote %v, want nothing: traffic_flow is not configured", fc.puts)
	}

	// A controller that no longer stores the setting reads the section as
	// unset.
	delete(fc.docs, "traffic_flow")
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
	if !refreshed.TrafficFlow.IsNull() {
		t.Errorf("traffic_flow = %v, want null once the controller drops it", refreshed.TrafficFlow)
	}
}
