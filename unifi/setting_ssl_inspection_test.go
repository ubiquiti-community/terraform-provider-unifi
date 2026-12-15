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

// ssl_inspection as UniFi Network 11.1.61 stores it.
func storedSslInspection() map[string]any {
	return map[string]any{
		"key":                            "ssl_inspection",
		"state":                          "off",
		"identity_certificate_all_users": true,
	}
}

func sslInspectionConfig(state string) map[string]any {
	return map[string]any{"ssl_inspection": map[string]any{"state": state}}
}

func sslInspectionState(t *testing.T, obj types.Object) string {
	t.Helper()
	if !isKnown(obj) {
		t.Fatalf("ssl_inspection = %v, want a value", obj)
	}
	var m settingSslInspectionModel
	if d := obj.As(context.Background(), &m, basetypes.ObjectAsOptions{}); d.HasError() {
		t.Fatalf("ssl_inspection: %v", d)
	}
	return m.State.ValueString()
}

// ssl_inspection writes only the mode, so the certificate distribution keys
// stored next to it are never sent; an unchanged mode writes nothing and an
// unset block writes nothing at all.
func TestSettingSslInspectionWritesOnlyTheMode(t *testing.T) {
	stored := func() []map[string]any {
		return append(storedSettingKeys(), storedSslInspection())
	}

	t.Run("unset", func(t *testing.T) {
		r, puts := newSettingsFakeController(t, stored())
		created := settingCreate(t, r, map[string]any{})
		if got := puts(); len(got) != 0 {
			t.Errorf("create without ssl_inspection wrote %v", got)
		}
		if state := stateModel(t, created); !state.SslInspection.IsNull() {
			t.Errorf("ssl_inspection = %v, want null", state.SslInspection)
		}
	})

	t.Run("set", func(t *testing.T) {
		r, puts := newSettingsFakeController(t, stored())
		created := settingCreate(t, r, sslInspectionConfig("simple"))
		want := map[string]map[string]any{
			"ssl_inspection": {"key": "ssl_inspection", "state": "simple"},
		}
		if got := puts(); !reflect.DeepEqual(got, want) {
			t.Errorf("create wrote %v, want %v", got, want)
		}
		if got := sslInspectionState(t, stateModel(t, created).SslInspection); got != "simple" {
			t.Errorf("ssl_inspection.state = %q, want simple", got)
		}

		settingUpdate(t, r, *created, sslInspectionConfig("simple"))
		if got := puts(); len(got) != 0 {
			t.Errorf("unchanged update wrote %v", got)
		}

		settingUpdate(t, r, *created, sslInspectionConfig("advanced"))
		want = map[string]map[string]any{
			"ssl_inspection": {"key": "ssl_inspection", "state": "advanced"},
		}
		if got := puts(); !reflect.DeepEqual(got, want) {
			t.Errorf("update wrote %v, want %v", got, want)
		}
	})

	t.Run("not stored", func(t *testing.T) {
		r, puts := newSettingsFakeController(t, storedSettingKeys())
		created := settingCreate(t, r, sslInspectionConfig("simple"))
		if got := puts()["ssl_inspection"]["state"]; got != "simple" {
			t.Errorf("create wrote state %v, want simple", got)
		}
		if got := sslInspectionState(t, stateModel(t, created).SslInspection); got != "simple" {
			t.Errorf("ssl_inspection.state = %q, want simple", got)
		}
	})
}

// A controller error while reading or writing ssl_inspection fails the apply
// with a diagnostic naming the setting.
func TestSettingSslInspectionErrors(t *testing.T) {
	for _, tt := range []struct{ fail, want string }{
		{"read", "Error Creating SSL Inspection Setting"},
		{"write", "Error Creating SSL Inspection Setting"},
		{"readback", "Error Reading SSL Inspection Setting"},
	} {
		t.Run(tt.fail, func(t *testing.T) {
			doc := storedSslInspection()
			doc["_fail"] = tt.fail
			r, _ := newSettingsFakeController(t, []map[string]any{doc})
			resp := createSettings(t, r, sslInspectionConfig("simple"))
			if !resp.Diagnostics.HasError() {
				t.Fatal("Create succeeded, want an error")
			}
			if got := resp.Diagnostics.Errors()[0].Summary(); got != tt.want {
				t.Errorf("error = %q, want %q", got, tt.want)
			}
		})
	}

	t.Run("update write", func(t *testing.T) {
		doc := storedSslInspection()
		r, _ := newSettingsFakeController(t, []map[string]any{doc})
		created := settingCreate(t, r, sslInspectionConfig("simple"))
		doc["_fail"] = "write"

		s := resourceSchema(t, r)
		attrs := sslInspectionConfig("advanced")
		resp := &fwresource.UpdateResponse{State: created.State, Identity: created.Identity}
		r.Update(context.Background(), fwresource.UpdateRequest{
			Plan: tfPlan(t, s, attrs), Config: tfConfig(t, s, attrs), State: created.State,
		}, resp)
		if !resp.Diagnostics.HasError() {
			t.Fatal("Update succeeded, want a write error")
		}
		if got := resp.Diagnostics.Errors()[0].Summary(); got != "Error Updating SSL Inspection Setting" {
			t.Errorf("error = %q", got)
		}
	})
}

// Import populates ssl_inspection from the controller, a refresh reads a mode
// changed on the controller, and a configuration that leaves ssl_inspection
// out does not write the imported value back.
func TestSettingSslInspectionImportAndRead(t *testing.T) {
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
	if got := sslInspectionState(t, state.SslInspection); got != "off" {
		t.Errorf("imported ssl_inspection.state = %q, want off", got)
	}

	fc.docs["ssl_inspection"] = `{"key":"ssl_inspection","state":"simple"}`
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
	if got := sslInspectionState(t, refreshed.SslInspection); got != "simple" {
		t.Errorf("refreshed ssl_inspection.state = %q, want simple", got)
	}

	// The plan differs from state in ssl_inspection, but the configuration
	// omits it.
	plan := refreshed
	plan.SslInspection = types.ObjectValueMust(sslInspectionAttrTypes, map[string]attr.Value{
		"state": types.StringValue("advanced"),
	})
	config := plan
	config.SslInspection = types.ObjectNull(sslInspectionAttrTypes)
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
		t.Errorf("update wrote %v, want nothing: ssl_inspection is not configured", fc.puts)
	}

	// A controller that no longer stores the setting reads the section as
	// unset.
	delete(fc.docs, "ssl_inspection")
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
	if !refreshed.SslInspection.IsNull() {
		t.Errorf(
			"ssl_inspection = %v, want null once the controller drops it",
			refreshed.SslInspection,
		)
	}
}
