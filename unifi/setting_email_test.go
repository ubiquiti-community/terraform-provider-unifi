package unifi

import (
	"context"
	"maps"
	"strings"
	"testing"

	fwresource "github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
	"github.com/ubiquiti-community/go-unifi/unifi/settings"
)

// An unset provider is left out of the request, so the stored one stays.
func TestEmailModelToSetting(t *testing.T) {
	r := &settingResource{}
	for _, tc := range []struct {
		name  string
		value types.String
		want  string
	}{
		{"set", types.StringValue("disabled"), "disabled"},
		{"null", types.StringNull(), ""},
		{"unknown", types.StringUnknown(), ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := r.emailModelToSetting(&settingEmailModel{Provider: tc.value})
			if got.Provider != tc.want {
				t.Errorf("provider = %q, want %q", got.Provider, tc.want)
			}
		})
	}
	if m := r.emailSettingToModel(&settings.SuperMail{}); !m.Provider.IsNull() {
		t.Errorf("empty provider read as %v, want null", m.Provider)
	}
}

// Import reads the email provider, and changing it writes only the super_mail
// document with the new provider.
func TestSettingEmailImportAndUpdate(t *testing.T) {
	ctx := context.Background()
	docs := maps.Clone(allSettingDocuments)
	docs["super_mail"] = `{"key":"super_mail","provider":"cloud"}`
	fc := &fakeSettingController{docs: docs}
	r := &settingResource{client: newSettingFakeControllerClient(t, fc)}

	imported := importSettings(ctx, t, r, false)
	if imported.Diagnostics.HasError() {
		t.Fatalf("ImportState: %v", imported.Diagnostics)
	}
	if len(fc.puts) != 0 {
		t.Fatalf("import wrote %v, want no writes", fc.puts)
	}
	var plan settingResourceModel
	if d := imported.State.Get(ctx, &plan); d.HasError() {
		t.Fatalf("reading imported state: %v", d)
	}
	var email settingEmailModel
	if d := plan.Email.As(ctx, &email, basetypes.ObjectAsOptions{}); d.HasError() {
		t.Fatalf("email: %v", d)
	}
	if email.Provider.ValueString() != "cloud" {
		t.Fatalf("email.provider imported as %v, want cloud", email.Provider)
	}

	update := func(t *testing.T, provider string) {
		t.Helper()
		obj, d := types.ObjectValueFrom(ctx, emailAttrTypes,
			settingEmailModel{Provider: types.StringValue(provider)})
		if d.HasError() {
			t.Fatal(d)
		}
		next := plan
		next.Email = obj
		planned := tfsdk.Plan{Schema: imported.State.Schema}
		if d := planned.Set(ctx, &next); d.HasError() {
			t.Fatalf("building plan: %v", d)
		}
		fc.puts = nil
		resp := &fwresource.UpdateResponse{State: imported.State, Identity: imported.Identity}
		r.Update(ctx, fwresource.UpdateRequest{
			State: imported.State, Plan: planned, Config: tfsdk.Config(planned),
			Identity: imported.Identity,
		}, resp)
		if resp.Diagnostics.HasError() {
			t.Fatalf("Update: %v", resp.Diagnostics)
		}
	}

	t.Run("changed provider", func(t *testing.T) {
		update(t, "disabled")
		if strings.Join(fc.puts, ",") != "super_mail" {
			t.Fatalf("update wrote %v, want only super_mail", fc.puts)
		}
		body := string(fc.bodies["super_mail"])
		if !strings.Contains(body, `"provider":"disabled"`) {
			t.Errorf("super_mail body = %s, want provider disabled", body)
		}
	})

	t.Run("unchanged provider", func(t *testing.T) {
		update(t, "cloud")
		if len(fc.puts) != 0 {
			t.Errorf("update wrote %v, want no writes", fc.puts)
		}
	})
}
