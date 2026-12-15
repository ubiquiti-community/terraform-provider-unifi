package unifi

import (
	"context"
	"maps"
	"reflect"
	"testing"

	fwresource "github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
)

// storedGuestAccess is a guest_access document with fields the guest_portal
// block does not model set to non-zero values: plain bools and lists without
// omitempty, secrets, and a key go-unifi does not know. expire is a number, as
// the controller stores it.
func storedGuestAccess() []map[string]any {
	return append(storedSettingKeys(), map[string]any{
		"key":                         "guest_access",
		"portal_enabled":              true,
		"auth":                        "none",
		"expire":                      480,
		"expire_number":               8,
		"expire_unit":                 60,
		"redirect_enabled":            false,
		"redirect_https":              true,
		"redirect_to_https":           true,
		"portal_customized":           true,
		"portal_customized_title":     "Welcome",
		"portal_customized_languages": []any{"en", "de"},
		"password_enabled":            true,
		"voucher_enabled":             true,
		"facebook_enabled":            true,
		"ec_enabled":                  true,
		"restricted_dns_servers":      []any{"192.0.2.53"},
		"restricted_subnet_1":         "192.0.2.0/24",
		"x_password":                  "unmodeled-secret",
		"x_stripe_api_key":            "unmodeled-key",
	})
}

func guestPortalOf(t *testing.T, obj types.Object) settingGuestPortalModel {
	t.Helper()
	if obj.IsNull() || obj.IsUnknown() {
		t.Fatalf("guest_portal = %v, want a value", obj)
	}
	var m settingGuestPortalModel
	if d := obj.As(context.Background(), &m, basetypes.ObjectAsOptions{}); d.HasError() {
		t.Fatalf("guest_portal: %v", d)
	}
	return m
}

// guestPortalConfig sets the given leaves and leaves the rest unknown, as a
// plan does for Optional+Computed leaves the configuration omits.
func guestPortalConfig(set map[string]any) map[string]any {
	m := map[string]any{}
	for k := range guestPortalAttrTypes {
		m[k] = tfUnknown
	}
	maps.Copy(m, set)
	return map[string]any{"guest_portal": m}
}

// guest_portal writes only the guest_access keys it models that changed, so
// unmodelled plain bools and lists are never sent as zero values and secrets
// are never sent. Unset, nothing is written.
func TestSettingGuestAccessWritesOnlyChangedKeys(t *testing.T) {
	t.Run("unset", func(t *testing.T) {
		r, puts := newSettingsFakeController(t, storedGuestAccess())
		created := settingCreate(t, r, map[string]any{})
		if got := puts(); len(got) != 0 {
			t.Errorf("create without the block wrote %v", got)
		}
		if s := stateModel(t, created); !s.GuestPortal.IsNull() {
			t.Errorf("guest_portal = %v, want null", s.GuestPortal)
		}
	})

	r, puts := newSettingsFakeController(t, storedGuestAccess())
	attrs := guestPortalConfig(map[string]any{
		"enabled": true, "auth": "hotspot", "expire": "1440",
		"redirect_enabled": true, "redirect_url": "https://example.com/welcome",
	})
	created := settingCreate(t, r, attrs)
	want := map[string]map[string]any{"guest_access": {
		"key": "guest_access", "auth": "hotspot", "expire": float64(1440),
		"redirect_enabled": true, "redirect_url": "https://example.com/welcome",
	}}
	if got := puts(); !reflect.DeepEqual(got, want) {
		t.Errorf("create wrote %v, want %v", got, want)
	}
	gp := guestPortalOf(t, stateModel(t, created).GuestPortal)
	if !gp.Enabled.ValueBool() || gp.Auth.ValueString() != "hotspot" ||
		gp.Expire.ValueString() != "1440" || gp.ExpireNumber.ValueInt64() != 8 ||
		gp.ExpireUnit.ValueInt64() != 60 || !gp.RedirectEnabled.ValueBool() ||
		gp.RedirectURL.ValueString() != "https://example.com/welcome" ||
		!gp.RedirectHTTPS.ValueBool() {
		t.Errorf("guest_portal state = %+v", gp)
	}

	settingUpdate(t, r, *created, attrs)
	if got := puts(); len(got) != 0 {
		t.Errorf("unchanged update wrote %v", got)
	}

	settingUpdate(t, r, *created, guestPortalConfig(map[string]any{
		"enabled": false, "expire": "custom", "expire_number": 3, "expire_unit": 1440,
		"redirect_https": false,
	}))
	want = map[string]map[string]any{"guest_access": {
		"key": "guest_access", "portal_enabled": false, "expire": "custom",
		"expire_number": float64(3), "expire_unit": float64(1440), "redirect_https": false,
	}}
	if got := puts(); !reflect.DeepEqual(got, want) {
		t.Errorf("update wrote %v, want %v", got, want)
	}
}

// Import populates guest_portal from guest_access, a refresh reads values
// changed on the controller, and a configuration that leaves the block out
// does not write the imported values back.
func TestSettingGuestAccessImportAndRead(t *testing.T) {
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
	gp := guestPortalOf(t, state.GuestPortal)
	if !gp.Enabled.ValueBool() || gp.Auth.ValueString() != "none" ||
		gp.Expire.ValueString() != "480" || gp.ExpireUnit.ValueInt64() != 60 ||
		!gp.RedirectURL.IsNull() {
		t.Errorf("imported guest_portal = %+v", gp)
	}

	fc.docs["guest_access"] = `{"key":"guest_access","portal_enabled":false,"auth":"custom",
		"expire":"custom","expire_number":"2","expire_unit":1440,"redirect_enabled":true,
		"redirect_url":"https://example.com/","redirect_https":false}`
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
	gp = guestPortalOf(t, refreshed.GuestPortal)
	if gp.Enabled.ValueBool() || gp.Auth.ValueString() != "custom" ||
		gp.Expire.ValueString() != "custom" || gp.ExpireNumber.ValueInt64() != 2 ||
		gp.ExpireUnit.ValueInt64() != 1440 || !gp.RedirectEnabled.ValueBool() ||
		gp.RedirectURL.ValueString() != "https://example.com/" || gp.RedirectHTTPS.ValueBool() {
		t.Errorf("refreshed guest_portal = %+v", gp)
	}

	// The plan differs from state, but the configuration omits the block.
	plan := refreshed
	gp.Enabled = types.BoolValue(true)
	gpObj, d := types.ObjectValueFrom(ctx, guestPortalAttrTypes, gp)
	if d.HasError() {
		t.Fatal(d)
	}
	plan.GuestPortal = gpObj
	config := plan
	config.GuestPortal = types.ObjectNull(guestPortalAttrTypes)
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
		t.Errorf("update wrote %v, want nothing: the block is not configured", fc.puts)
	}
}
