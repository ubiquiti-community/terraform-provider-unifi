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

func localeTimezone(t *testing.T, obj types.Object) string {
	t.Helper()
	if obj.IsNull() || obj.IsUnknown() {
		t.Fatalf("locale = %v, want a value", obj)
	}
	var m settingLocaleModel
	if d := obj.As(context.Background(), &m, basetypes.ObjectAsOptions{}); d.HasError() {
		t.Fatalf("locale: %v", d)
	}
	return m.Timezone.ValueString()
}

// locale writes only its own document and only the timezone, so fields of the
// locale document the block does not model are left to the controller. An
// unset locale writes nothing.
func TestSettingLocaleWritesOnlyLocale(t *testing.T) {
	stored := func() []map[string]any {
		return append(storedSettingKeys(), map[string]any{
			"key": "locale", "timezone": "UTC", "unmodeled": "kept",
		})
	}
	locale := func(tz string) map[string]any {
		return map[string]any{"locale": map[string]any{"timezone": tz}}
	}

	t.Run("unset", func(t *testing.T) {
		r, puts := newSettingsFakeController(t, stored())
		created := settingCreate(t, r, map[string]any{})
		if got := puts(); len(got) != 0 {
			t.Errorf("create without locale wrote %v", got)
		}
		if state := stateModel(t, created); !state.Locale.IsNull() {
			t.Errorf("locale = %v, want null", state.Locale)
		}
	})

	t.Run("set", func(t *testing.T) {
		r, puts := newSettingsFakeController(t, stored())
		created := settingCreate(t, r, locale("Europe/Berlin"))
		want := map[string]map[string]any{
			"locale": {"key": "locale", "timezone": "Europe/Berlin"},
		}
		if got := puts(); !reflect.DeepEqual(got, want) {
			t.Errorf("create wrote %v, want %v", got, want)
		}
		if tz := localeTimezone(t, stateModel(t, created).Locale); tz != "Europe/Berlin" {
			t.Errorf("locale.timezone = %q, want Europe/Berlin", tz)
		}

		settingUpdate(t, r, *created, locale("Europe/Berlin"))
		if got := puts(); len(got) != 0 {
			t.Errorf("unchanged update wrote %v", got)
		}

		settingUpdate(t, r, *created, locale("Asia/Tokyo"))
		want = map[string]map[string]any{
			"locale": {"key": "locale", "timezone": "Asia/Tokyo"},
		}
		if got := puts(); !reflect.DeepEqual(got, want) {
			t.Errorf("update wrote %v, want %v", got, want)
		}
	})
}

// Import populates locale from the controller, a refresh reads a timezone
// changed on the controller, and a configuration that leaves locale out does
// not write the imported value back.
func TestSettingLocaleImportAndRead(t *testing.T) {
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
	if tz := localeTimezone(t, state.Locale); tz != "Europe/Berlin" {
		t.Errorf("imported locale.timezone = %q, want Europe/Berlin", tz)
	}

	fc.docs["locale"] = `{"key":"locale","timezone":"Asia/Tokyo"}`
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
	if tz := localeTimezone(t, refreshed.Locale); tz != "Asia/Tokyo" {
		t.Errorf("refreshed locale.timezone = %q, want Asia/Tokyo", tz)
	}

	// The plan differs from state in locale, but the configuration omits it.
	plan := refreshed
	plan.Locale = types.ObjectValueMust(localeAttrTypes, map[string]attr.Value{
		"timezone": types.StringValue("Europe/Berlin"),
	})
	config := plan
	config.Locale = types.ObjectNull(localeAttrTypes)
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
		t.Errorf("update wrote %v, want nothing: locale is not configured", fc.puts)
	}
}
