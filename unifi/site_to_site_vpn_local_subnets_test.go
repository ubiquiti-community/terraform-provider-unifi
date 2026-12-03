package unifi

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	fwresource "github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/ubiquiti-community/go-unifi/unifi"
)

func strList(t *testing.T, vals ...string) types.List {
	t.Helper()
	l, d := types.ListValueFrom(context.Background(), types.StringType, vals)
	if d.HasError() {
		t.Fatalf("building list: %v", d)
	}
	return l
}

func TestSiteToSiteVPNLocalSubnets_modelToNetwork(t *testing.T) {
	ctx := context.Background()
	r := &siteToSiteVPNResource{}

	t.Run("selected networks are sent", func(t *testing.T) {
		model := &siteToSiteVPNResourceModel{
			Name:             types.StringValue("vpn"),
			RemoteSubnets:    strList(t, "198.51.100.0/24"),
			LocalSubnetsMode: types.StringValue("selected_networks"),
			LocalNetworkIDs:  strList(t, "net-a", "net-b"),
			LocalSubnets:     types.ListUnknown(types.StringType),
		}
		network, diags := r.modelToNetwork(ctx, model)
		if diags.HasError() {
			t.Fatalf("modelToNetwork: %v", diags)
		}
		if mode := network.LocalVPNSubnetsMode; mode == nil || *mode != "selected_networks" {
			t.Errorf("LocalVPNSubnetsMode = %v", network.LocalVPNSubnetsMode)
		}
		if got := network.LocalVPNNetworkIDs; len(got) != 2 || got[0] != "net-a" ||
			got[1] != "net-b" {
			t.Errorf("LocalVPNNetworkIDs = %v", got)
		}
		if network.LocalVPNSubnets != nil {
			t.Errorf("LocalVPNSubnets = %v, want nil for an unknown list", network.LocalVPNSubnets)
		}
	})

	t.Run("custom subnets are sent", func(t *testing.T) {
		model := &siteToSiteVPNResourceModel{
			Name:             types.StringValue("vpn"),
			RemoteSubnets:    strList(t, "198.51.100.0/24"),
			LocalSubnetsMode: types.StringValue("custom"),
			LocalSubnets:     strList(t, "192.0.2.0/25"),
			LocalNetworkIDs:  types.ListNull(types.StringType),
		}
		network, diags := r.modelToNetwork(ctx, model)
		if diags.HasError() {
			t.Fatalf("modelToNetwork: %v", diags)
		}
		if got := network.LocalVPNSubnets; len(got) != 1 || got[0] != "192.0.2.0/25" {
			t.Errorf("LocalVPNSubnets = %v", got)
		}
		if network.LocalVPNNetworkIDs != nil {
			t.Errorf("LocalVPNNetworkIDs = %v, want nil", network.LocalVPNNetworkIDs)
		}
	})

	t.Run("unset attributes send nothing", func(t *testing.T) {
		model := &siteToSiteVPNResourceModel{
			Name:             types.StringValue("vpn"),
			RemoteSubnets:    strList(t, "198.51.100.0/24"),
			LocalSubnetsMode: types.StringNull(),
			LocalNetworkIDs:  types.ListNull(types.StringType),
			LocalSubnets:     types.ListNull(types.StringType),
		}
		network, diags := r.modelToNetwork(ctx, model)
		if diags.HasError() {
			t.Fatalf("modelToNetwork: %v", diags)
		}
		if network.LocalVPNSubnetsMode != nil || network.LocalVPNNetworkIDs != nil ||
			network.LocalVPNSubnets != nil {
			t.Errorf("expected no local_vpn_* fields, got %+v", network)
		}
	})
}

func TestSiteToSiteVPNLocalSubnets_networkToModel(t *testing.T) {
	ctx := context.Background()
	r := &siteToSiteVPNResource{}

	t.Run("adopted selection is read back", func(t *testing.T) {
		network := &unifi.Network{
			ID:                  "net-1",
			Purpose:             unifi.PurposeSiteVPN,
			LocalVPNSubnetsMode: unifi.Ptr("selected_networks"),
			LocalVPNNetworkIDs:  []string{"net-a"},
		}
		out := &siteToSiteVPNResourceModel{
			LocalNetworkIDs: types.ListNull(types.StringType),
			LocalSubnets:    types.ListNull(types.StringType),
		}
		if diags := r.networkToModel(ctx, network, out, "default"); diags.HasError() {
			t.Fatalf("networkToModel: %v", diags)
		}
		if out.LocalSubnetsMode.ValueString() != "selected_networks" {
			t.Errorf("LocalSubnetsMode = %v", out.LocalSubnetsMode)
		}
		if len(out.LocalNetworkIDs.Elements()) != 1 {
			t.Errorf("LocalNetworkIDs = %v", out.LocalNetworkIDs)
		}
		if !out.LocalSubnets.IsNull() {
			t.Errorf("LocalSubnets = %v, want null", out.LocalSubnets)
		}
	})

	t.Run("absent fields read back as null", func(t *testing.T) {
		out := &siteToSiteVPNResourceModel{
			LocalNetworkIDs: types.ListUnknown(types.StringType),
			LocalSubnets:    types.ListUnknown(types.StringType),
		}
		diags := r.networkToModel(ctx, &unifi.Network{ID: "net-1"}, out, "default")
		if diags.HasError() {
			t.Fatalf("networkToModel: %v", diags)
		}
		if !out.LocalSubnetsMode.IsNull() || !out.LocalNetworkIDs.IsNull() ||
			!out.LocalSubnets.IsNull() {
			t.Errorf("expected nulls, got %v %v %v",
				out.LocalSubnetsMode, out.LocalNetworkIDs, out.LocalSubnets)
		}
	})

	t.Run("an explicitly empty list stays empty", func(t *testing.T) {
		out := &siteToSiteVPNResourceModel{
			LocalSubnets: types.ListValueMust(types.StringType, nil),
		}
		diags := r.networkToModel(ctx, &unifi.Network{ID: "net-1"}, out, "default")
		if diags.HasError() {
			t.Fatalf("networkToModel: %v", diags)
		}
		if out.LocalSubnets.IsNull() {
			t.Error("LocalSubnets = null, want the configured empty list")
		}
	})
}

func buildLocalSubnetsConfig(
	t *testing.T,
	ctx context.Context,
	mode types.String,
	networkIDs, subnets types.List,
) tfsdk.Config {
	t.Helper()

	var schemaResp fwresource.SchemaResponse
	(&siteToSiteVPNResource{}).Schema(ctx, fwresource.SchemaRequest{}, &schemaResp)

	objType, ok := schemaResp.Schema.Type().TerraformType(ctx).(tftypes.Object)
	if !ok {
		t.Fatalf("schema terraform type is not an object")
	}
	vals := make(map[string]tftypes.Value, len(objType.AttributeTypes))
	for name, at := range objType.AttributeTypes {
		vals[name] = tftypes.NewValue(at, nil)
	}
	vals["local_subnets_mode"], _ = mode.ToTerraformValue(ctx)
	vals["local_network_ids"], _ = networkIDs.ToTerraformValue(ctx)
	vals["local_subnets"], _ = subnets.ToTerraformValue(ctx)

	return tfsdk.Config{
		Schema: schemaResp.Schema,
		Raw:    tftypes.NewValue(objType, vals),
	}
}

func TestSiteToSiteVPNLocalSubnetsValidator(t *testing.T) {
	ctx := context.Background()
	null := types.ListNull(types.StringType)
	ids := strList(t, "net-a")
	cidrs := strList(t, "192.0.2.0/25")

	for _, tt := range []struct {
		name      string
		mode      types.String
		ids, cidr types.List
		wantErr   bool
	}{
		{"unset", types.StringNull(), null, null, false},
		{"all", types.StringValue("all"), null, null, false},
		{"all with ids", types.StringValue("all"), ids, null, true},
		{"all with subnets", types.StringValue("all"), null, cidrs, true},
		{"selected with ids", types.StringValue("selected_networks"), ids, null, false},
		{"selected without ids", types.StringValue("selected_networks"), null, null, true},
		{"custom with subnets", types.StringValue("custom"), null, cidrs, false},
		{"custom without subnets", types.StringValue("custom"), null, null, true},
		{"unknown mode defers", types.StringUnknown(), null, null, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			resp := &fwresource.ValidateConfigResponse{}
			(&siteToSiteVPNLocalSubnetsValidator{}).ValidateResource(
				ctx,
				fwresource.ValidateConfigRequest{
					Config: buildLocalSubnetsConfig(t, ctx, tt.mode, tt.ids, tt.cidr),
				},
				resp,
			)
			if got := resp.Diagnostics.HasError(); got != tt.wantErr {
				t.Errorf("HasError = %v, want %v: %v", got, tt.wantErr, resp.Diagnostics)
			}
		})
	}
}

func TestSiteToSiteVPNLocalSubnets_wireKeys(t *testing.T) {
	ctx := context.Background()
	r := &siteToSiteVPNResource{}

	marshal := func(t *testing.T, model *siteToSiteVPNResourceModel) map[string]any {
		t.Helper()
		network, diags := r.modelToNetwork(ctx, model)
		if diags.HasError() {
			t.Fatalf("modelToNetwork: %v", diags)
		}
		network.Purpose = unifi.PurposeSiteVPN
		raw, err := json.Marshal(network)
		if err != nil {
			t.Fatalf("json.Marshal: %v", err)
		}
		var got map[string]any
		if err := json.Unmarshal(raw, &got); err != nil {
			t.Fatalf("json.Unmarshal: %v", err)
		}
		return got
	}
	base := func() *siteToSiteVPNResourceModel {
		return &siteToSiteVPNResourceModel{
			Name:            types.StringValue("vpn"),
			RemoteSubnets:   strList(t, "198.51.100.0/24"),
			LocalNetworkIDs: types.ListNull(types.StringType),
			LocalSubnets:    types.ListNull(types.StringType),
		}
	}
	const (
		modeKey = "local_vpn_subnets_mode"
		idsKey  = "local_vpn_networkconf_ids"
		cidrKey = "local_vpn_subnets"
	)

	t.Run("all on create", func(t *testing.T) {
		m := base()
		m.LocalSubnetsMode = types.StringValue("all")
		got := marshal(t, m)
		if got[modeKey] != "all" {
			t.Errorf("%s = %v, want all", modeKey, got[modeKey])
		}
		for _, k := range []string{idsKey, cidrKey} {
			if _, ok := got[k]; ok {
				t.Errorf("%s should be absent, got %v", k, got[k])
			}
		}
	})

	t.Run("selected networks", func(t *testing.T) {
		m := base()
		m.LocalSubnetsMode = types.StringValue("selected_networks")
		m.LocalNetworkIDs = strList(t, "net-a", "net-b")
		got := marshal(t, m)
		if got[modeKey] != "selected_networks" {
			t.Errorf("%s = %v", modeKey, got[modeKey])
		}
		ids, _ := got[idsKey].([]any)
		if len(ids) != 2 || ids[0] != "net-a" || ids[1] != "net-b" {
			t.Errorf("%s = %v", idsKey, got[idsKey])
		}
		if _, ok := got[cidrKey]; ok {
			t.Errorf("%s should be absent", cidrKey)
		}
	})

	t.Run("custom subnets", func(t *testing.T) {
		m := base()
		m.LocalSubnetsMode = types.StringValue("custom")
		m.LocalSubnets = strList(t, "192.0.2.0/25")
		got := marshal(t, m)
		if got[modeKey] != "custom" {
			t.Errorf("%s = %v", modeKey, got[modeKey])
		}
		cidrs, _ := got[cidrKey].([]any)
		if len(cidrs) != 1 || cidrs[0] != "192.0.2.0/25" {
			t.Errorf("%s = %v", cidrKey, got[cidrKey])
		}
		if _, ok := got[idsKey]; ok {
			t.Errorf("%s should be absent", idsKey)
		}
	})

	t.Run("adopted tunnel sends nothing", func(t *testing.T) {
		m := base()
		m.LocalSubnetsMode = types.StringNull()
		got := marshal(t, m)
		for _, k := range []string{modeKey, idsKey, cidrKey} {
			if _, ok := got[k]; ok {
				t.Errorf("%s should be absent, got %v", k, got[k])
			}
		}
	})
}

func TestStringPtrOrPrevious(t *testing.T) {
	all, custom := types.StringValue("all"), types.StringValue("custom")
	null, unknown := types.StringNull(), types.StringUnknown()

	for _, tt := range []struct {
		name     string
		got      *string
		previous types.String
		want     types.String
	}{
		{"controller value wins", unifi.Ptr("custom"), all, custom},
		{"controller value, no previous", unifi.Ptr("all"), null, all},
		{"missing keeps the plan", nil, all, all},
		{"empty keeps the plan", unifi.Ptr(""), all, all},
		{"missing and null stays null", nil, null, null},
		{"missing and unknown becomes null", nil, unknown, null},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := stringPtrOrPrevious(tt.got, tt.previous); !got.Equal(tt.want) {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}
}

func TestSiteToSiteVPNLocalSubnets_modeKeptWhenControllerOmitsIt(t *testing.T) {
	ctx := context.Background()
	r := &siteToSiteVPNResource{}
	out := &siteToSiteVPNResourceModel{LocalSubnetsMode: types.StringValue("all")}
	network := &unifi.Network{ID: "net-1", Purpose: unifi.PurposeSiteVPN}
	if diags := r.networkToModel(ctx, network, out, "default"); diags.HasError() {
		t.Fatalf("networkToModel: %v", diags)
	}
	if out.LocalSubnetsMode.ValueString() != "all" {
		t.Errorf("LocalSubnetsMode = %v, want the planned all", out.LocalSubnetsMode)
	}

	network.LocalVPNSubnetsMode = unifi.Ptr("selected_networks")
	if diags := r.networkToModel(ctx, network, out, "default"); diags.HasError() {
		t.Fatalf("networkToModel: %v", diags)
	}
	if out.LocalSubnetsMode.ValueString() != "selected_networks" {
		t.Errorf("LocalSubnetsMode = %v, want the controller value", out.LocalSubnetsMode)
	}
}

func TestWarnLocalSubnetsModeNotStored(t *testing.T) {
	for name, tc := range map[string]struct {
		sent, stored *string
		wantWarning  bool
	}{
		"unset":               {},
		"all not returned":    {sent: unifi.Ptr("all")},
		"custom returned":     {sent: unifi.Ptr("custom"), stored: unifi.Ptr("custom")},
		"custom not returned": {sent: unifi.Ptr("custom"), wantWarning: true},
		"selected returned all": {
			sent:        unifi.Ptr("selected_networks"),
			stored:      unifi.Ptr("all"),
			wantWarning: true,
		},
		"selected returned empty": {
			sent:        unifi.Ptr("selected_networks"),
			stored:      unifi.Ptr(""),
			wantWarning: true,
		},
	} {
		t.Run(name, func(t *testing.T) {
			var diags diag.Diagnostics
			warnLocalSubnetsModeNotStored(
				&unifi.Network{LocalVPNSubnetsMode: tc.sent},
				&unifi.Network{LocalVPNSubnetsMode: tc.stored},
				&diags,
			)
			if diags.HasError() {
				t.Fatalf("unexpected error: %v", diags)
			}
			if got := diags.WarningsCount() > 0; got != tc.wantWarning {
				t.Errorf("warning = %t, want %t (%v)", got, tc.wantWarning, diags)
			}
		})
	}
}
