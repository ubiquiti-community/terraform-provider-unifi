package unifi

import (
	"context"
	"math/big"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-framework-timetypes/timetypes"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	fwlist "github.com/hashicorp/terraform-plugin-framework/list"
	"github.com/hashicorp/terraform-plugin-framework/path"
	fwresource "github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/ubiquiti-community/go-unifi/unifi"
)

// TestSiteToSiteVPNModelRoundTrip validates the model <-> go-unifi Network
// conversion for the unifi_site_to_site_vpn resource (#78). It is a unit test
// rather than an acceptance test because the dockerized acceptance controller
// has no WAN/peer to establish an IPsec tunnel; the live round-trip is exercised
// against a real controller during development.
func TestSiteToSiteVPNModelRoundTrip(t *testing.T) {
	ctx := context.Background()
	r := &siteToSiteVPNResource{}

	subnets, d := types.ListValueFrom(
		ctx,
		types.StringType,
		[]string{"192.0.2.0/24", "198.51.100.0/24"},
	)
	if d.HasError() {
		t.Fatalf("building remote_subnets: %v", d)
	}
	model := &siteToSiteVPNResourceModel{
		Name:          types.StringValue("HQ-to-Branch"),
		Enabled:       types.BoolValue(true),
		Interface:     types.StringValue("wan"),
		PeerIP:        types.StringValue("203.0.113.9"),
		KeyExchange:   types.StringValue("ikev2"),
		PreSharedKey:  types.StringValue("s3cret-psk"),
		RemoteSubnets: subnets,
		Profile:       types.StringValue("customized"),
		IKE: types.ObjectValueMust(siteToSiteVPNProposalAttrTypes(), map[string]attr.Value{
			"encryption": types.StringValue("aes256"),
			"hash":       types.StringNull(),
			"dh_group":   types.Int64Value(14),
			"lifetime":   timetypes.NewGoDurationNull(),
		}),
		PFS: types.BoolValue(true),
	}

	network, diags := r.modelToNetwork(ctx, model)
	if diags.HasError() {
		t.Fatalf("modelToNetwork: %v", diags)
	}
	if network.Purpose != unifi.PurposeSiteVPN {
		t.Errorf("Purpose = %q, want %q", network.Purpose, unifi.PurposeSiteVPN)
	}
	if network.VPNType == nil || *network.VPNType != "ipsec-vpn" {
		t.Errorf("VPNType = %v, want ipsec-vpn", network.VPNType)
	}
	if network.IPSecPeerIP == nil || *network.IPSecPeerIP != "203.0.113.9" {
		t.Errorf("IPSecPeerIP = %v", network.IPSecPeerIP)
	}
	if network.IPSecPreSharedKey == nil || *network.IPSecPreSharedKey != "s3cret-psk" {
		t.Errorf("IPSecPreSharedKey not set")
	}
	if network.IPSecIkeDhGroup == nil || *network.IPSecIkeDhGroup != 14 {
		t.Errorf("IPSecIkeDhGroup = %v, want 14", network.IPSecIkeDhGroup)
	}
	if !network.IPSecPfs {
		t.Error("IPSecPfs = false, want true")
	}
	if len(network.RemoteVPNSubnets) != 2 {
		t.Errorf("RemoteVPNSubnets = %v, want 2 entries", network.RemoteVPNSubnets)
	}

	// API -> model: secret is preserved (not re-read), other fields map back.
	apiNetwork := &unifi.Network{
		ID:                "net-1",
		Name:              unifi.Ptr("HQ-to-Branch"),
		Purpose:           unifi.PurposeSiteVPN,
		Enabled:           new(true),
		VPNType:           unifi.Ptr("ipsec-vpn"),
		IPSecInterface:    unifi.Ptr("wan"),
		IPSecPeerIP:       unifi.Ptr("203.0.113.9"),
		IPSecKeyExchange:  unifi.Ptr("ikev2"),
		IPSecPreSharedKey: unifi.Ptr("echoed-by-controller"),
		IPSecPfs:          true,
		RemoteVPNSubnets:  []string{"192.0.2.0/24", "198.51.100.0/24"},
	}
	out := &siteToSiteVPNResourceModel{
		PreSharedKey: types.StringValue("s3cret-psk"), // prior state value
	}
	if diags := r.networkToModel(ctx, apiNetwork, out, "default"); diags.HasError() {
		t.Fatalf("networkToModel: %v", diags)
	}
	if out.ID.ValueString() != "net-1" {
		t.Errorf("ID = %q, want net-1", out.ID.ValueString())
	}
	if out.PeerIP.ValueString() != "203.0.113.9" {
		t.Errorf("PeerIP = %q", out.PeerIP.ValueString())
	}
	// The controller echoes the PSK on read, but networkToModel must preserve the
	// configured/state value to avoid perpetual diffs.
	if out.PreSharedKey.ValueString() != "s3cret-psk" {
		t.Errorf(
			"PreSharedKey = %q, want preserved s3cret-psk (not the API echo)",
			out.PreSharedKey.ValueString(),
		)
	}
	if l := len(out.RemoteSubnets.Elements()); l != 2 {
		t.Errorf("RemoteSubnets length = %d, want 2", l)
	}
}

func TestNewSiteToSiteVPNResource(t *testing.T) {
	r := NewSiteToSiteVPNResource()
	if r == nil {
		t.Fatal("NewSiteToSiteVPNResource() returned nil")
	}
	if _, ok := r.(fwresource.ResourceWithImportState); !ok {
		t.Error("expected ResourceWithImportState interface")
	}
}

func TestNewSiteToSiteVPNListResource(t *testing.T) {
	r := NewSiteToSiteVPNListResource()
	if r == nil {
		t.Fatal("NewSiteToSiteVPNListResource() returned nil")
	}
	if _, ok := r.(fwlist.ListResourceWithConfigure); !ok {
		t.Error("expected ListResourceWithConfigure interface")
	}
}

func Test_siteToSiteVPNResource_Metadata(t *testing.T) {
	for _, tt := range []struct{ provider, want string }{
		{"unifi", "unifi_site_to_site_vpn"},
		{"test", "test_site_to_site_vpn"},
	} {
		t.Run(tt.provider, func(t *testing.T) {
			r := &siteToSiteVPNResource{}
			resp := &fwresource.MetadataResponse{}
			r.Metadata(
				context.Background(),
				fwresource.MetadataRequest{ProviderTypeName: tt.provider},
				resp,
			)
			if resp.TypeName != tt.want {
				t.Errorf("got %q, want %q", resp.TypeName, tt.want)
			}
		})
	}
}

func Test_siteToSiteVPNResource_IdentitySchema(t *testing.T) {
	r := &siteToSiteVPNResource{}
	resp := &fwresource.IdentitySchemaResponse{}
	r.IdentitySchema(context.Background(), fwresource.IdentitySchemaRequest{}, resp)
	if resp.Diagnostics.HasError() {
		t.Errorf("IdentitySchema() produced errors: %v", resp.Diagnostics)
	}
	if _, ok := resp.IdentitySchema.Attributes["id"]; !ok {
		t.Error("IdentitySchema missing 'id' attribute")
	}
	if _, ok := resp.IdentitySchema.Attributes["site"]; !ok {
		t.Error("IdentitySchema missing 'site' attribute")
	}
}

// siteToSiteVPNImportHarness builds the empty state and null identity
// containers the framework hands to ImportState, so the import logic can be
// unit tested without a live controller.

func siteToSiteVPNImportHarness(t *testing.T) (tfsdk.State, tfsdk.ResourceIdentity) {
	t.Helper()
	ctx := context.Background()
	r := &siteToSiteVPNResource{}

	var schemaResp fwresource.SchemaResponse
	r.Schema(ctx, fwresource.SchemaRequest{}, &schemaResp)
	if schemaResp.Diagnostics.HasError() {
		t.Fatalf("schema: %v", schemaResp.Diagnostics)
	}

	var idResp fwresource.IdentitySchemaResponse
	r.IdentitySchema(ctx, fwresource.IdentitySchemaRequest{}, &idResp)
	if idResp.Diagnostics.HasError() {
		t.Fatalf("identity schema: %v", idResp.Diagnostics)
	}

	state := tfsdk.State{
		Schema: schemaResp.Schema,
		Raw:    tftypes.NewValue(schemaResp.Schema.Type().TerraformType(ctx), nil),
	}
	identity := tfsdk.ResourceIdentity{
		Schema: idResp.IdentitySchema,
		Raw:    tftypes.NewValue(idResp.IdentitySchema.Type().TerraformType(ctx), nil),
	}
	return state, identity
}

// siteToSiteVPNIdentityValue builds a populated identity container for
// identity-based import requests. Pass "" to leave site null.

func siteToSiteVPNIdentityValue(t *testing.T, id, site string) tfsdk.ResourceIdentity {
	t.Helper()
	ctx := context.Background()
	_, identity := siteToSiteVPNImportHarness(t)

	siteVal := tftypes.NewValue(tftypes.String, nil)
	if site != "" {
		siteVal = tftypes.NewValue(tftypes.String, site)
	}
	identity.Raw = tftypes.NewValue(
		identity.Schema.Type().TerraformType(ctx),
		map[string]tftypes.Value{
			"id":   tftypes.NewValue(tftypes.String, id),
			"site": siteVal,
		},
	)
	return identity
}

func Test_siteToSiteVPNResource_ImportState(t *testing.T) {
	ctx := context.Background()
	const oid = "0123456789abcdef01234567"

	newRes := func() *siteToSiteVPNResource {
		return &siteToSiteVPNResource{client: &Client{Site: "default"}}
	}

	getString := func(t *testing.T, get func(context.Context, path.Path, any) diag.Diagnostics, p path.Path) types.String {
		t.Helper()
		var v types.String
		if d := get(ctx, p, &v); d.HasError() {
			t.Fatalf("get %s: %v", p, d)
		}
		return v
	}

	t.Run("identity import defaults omitted site to provider site", func(t *testing.T) {
		r := newRes()
		state, _ := siteToSiteVPNImportHarness(t)
		reqIdentity := siteToSiteVPNIdentityValue(t, oid, "")
		respIdentity := siteToSiteVPNIdentityValue(t, oid, "")
		resp := &fwresource.ImportStateResponse{State: state, Identity: &respIdentity}

		r.ImportState(ctx, fwresource.ImportStateRequest{ID: "", Identity: &reqIdentity}, resp)
		if resp.Diagnostics.HasError() {
			t.Fatalf("unexpected diags: %v", resp.Diagnostics)
		}
		if got := getString(t, resp.State.GetAttribute, path.Root("id")); got.ValueString() != oid {
			t.Errorf("state id = %v, want %s", got, oid)
		}
		if got := getString(
			t,
			resp.State.GetAttribute,
			path.Root("site"),
		); got.ValueString() != "default" {
			t.Errorf("state site = %v, want default", got)
		}
		if got := getString(
			t,
			resp.Identity.GetAttribute,
			path.Root("site"),
		); got.ValueString() != "default" {
			t.Errorf("identity site = %v, want default", got)
		}
	})

	t.Run("string import by id mirrors identity", func(t *testing.T) {
		r := newRes()
		state, respIdentity := siteToSiteVPNImportHarness(t)
		resp := &fwresource.ImportStateResponse{State: state, Identity: &respIdentity}

		r.ImportState(ctx, fwresource.ImportStateRequest{ID: oid}, resp)
		if resp.Diagnostics.HasError() {
			t.Fatalf("unexpected diags: %v", resp.Diagnostics)
		}
		if got := getString(t, resp.State.GetAttribute, path.Root("id")); got.ValueString() != oid {
			t.Errorf("state id = %v, want %s", got, oid)
		}
		if got := getString(
			t,
			resp.Identity.GetAttribute,
			path.Root("id"),
		); got.ValueString() != oid {
			t.Errorf("identity id = %v, want %s", got, oid)
		}
		if got := getString(
			t,
			resp.Identity.GetAttribute,
			path.Root("site"),
		); got.ValueString() != "default" {
			t.Errorf("identity site = %v, want default", got)
		}
	})

	t.Run("string import with site prefix", func(t *testing.T) {
		r := newRes()
		state, respIdentity := siteToSiteVPNImportHarness(t)
		resp := &fwresource.ImportStateResponse{State: state, Identity: &respIdentity}

		r.ImportState(ctx, fwresource.ImportStateRequest{ID: "other:" + oid}, resp)
		if resp.Diagnostics.HasError() {
			t.Fatalf("unexpected diags: %v", resp.Diagnostics)
		}
		if got := getString(
			t,
			resp.State.GetAttribute,
			path.Root("site"),
		); got.ValueString() != "other" {
			t.Errorf("state site = %v, want other", got)
		}
		if got := getString(
			t,
			resp.Identity.GetAttribute,
			path.Root("site"),
		); got.ValueString() != "other" {
			t.Errorf("identity site = %v, want other", got)
		}
	})
}

func TestAccSiteToSiteVPN_import(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { preCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: testAccSiteToSiteVPNConfig_writeOnlyPSK(),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(
						"unifi_site_to_site_vpn.test",
						"name",
						"tfacc-s2s-vpn",
					),
					resource.TestCheckResourceAttr(
						"unifi_site_to_site_vpn.test",
						"peer_ip",
						"203.0.113.9",
					),
					resource.TestCheckResourceAttr(
						"unifi_site_to_site_vpn.test",
						"remote_subnets.#",
						"1",
					),
					resource.TestCheckResourceAttr(
						"unifi_site_to_site_vpn.test",
						"remote_subnets.0",
						"192.0.2.0/24",
					),
					resource.TestCheckResourceAttr(
						"unifi_site_to_site_vpn.test",
						"local_subnets_mode",
						"all",
					),
					resource.TestCheckResourceAttrSet("unifi_site_to_site_vpn.test", "id"),
				),
			},
			// String-ID import. The pre-shared key is write-only, so it is
			// null in both the prior and imported state. The controller the
			// acceptance tests run against does not return
			// local_vpn_subnets_mode, so the state after the apply holds the
			// planned "all" while an import reads nothing.
			{
				ResourceName:            "unifi_site_to_site_vpn.test",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"local_subnets_mode"},
			},
			// Identity-based import (import block with identity, Terraform 1.12+).
			{
				ResourceName:    "unifi_site_to_site_vpn.test",
				ImportState:     true,
				ImportStateKind: resource.ImportBlockWithResourceIdentity,
			},
		},
	})
}

func testAccSiteToSiteVPNConfig_writeOnlyPSK() string {
	return `
resource "unifi_site_to_site_vpn" "test" {
  name              = "tfacc-s2s-vpn"
  peer_ip           = "203.0.113.9"
  pre_shared_key_wo = "tfacc-s2s-psk-secret"
  remote_subnets    = ["192.0.2.0/24"]
}
`
}

func Test_siteToSiteVPNResource_Schema(t *testing.T) {
	r := &siteToSiteVPNResource{}
	resp := &fwresource.SchemaResponse{}
	r.Schema(context.Background(), fwresource.SchemaRequest{}, resp)
	if resp.Diagnostics.HasError() {
		t.Errorf("Schema() produced errors: %v", resp.Diagnostics)
	}
	for _, attr := range []string{
		"id", "site", "name", "enabled", "interface", "peer_ip",
		"pre_shared_key", "remote_subnets", "profile", "ike", "esp", "timeouts",
	} {
		if _, ok := resp.Schema.Attributes[attr]; !ok {
			t.Errorf("missing attribute %q", attr)
		}
	}
}

func Test_siteToSiteVPNResource_UpgradeState(t *testing.T) {
	r := &siteToSiteVPNResource{}
	upgraders := r.UpgradeState(context.Background())
	for _, v := range []int64{0, 1} {
		if _, ok := upgraders[v]; !ok {
			t.Errorf("expected state upgrader for version %d", v)
		}
	}
}

// TestSiteToSiteVPNUpgradeState_nestsProposals guards the v2 schema upgrade:
// the flat ike_*/esp_* attributes move into the nested `ike`/`esp` objects.
// v1 state already stores lifetimes as duration strings; v0 state stores
// integer seconds, which must be rewritten before nesting.

func TestSiteToSiteVPNUpgradeState_nestsProposals(t *testing.T) {
	ctx := context.Background()
	r := &siteToSiteVPNResource{}

	var schemaResp fwresource.SchemaResponse
	r.Schema(ctx, fwresource.SchemaRequest{}, &schemaResp)
	if schemaResp.Schema.Version != 2 {
		t.Fatalf("site-to-site VPN schema Version = %d, want 2", schemaResp.Schema.Version)
	}
	schemaType := schemaResp.Schema.Type().TerraformType(ctx)

	upgrade := func(t *testing.T, version int64, prior []byte) map[string]tftypes.Value {
		t.Helper()
		up, ok := r.UpgradeState(ctx)[version]
		if !ok {
			t.Fatalf("no upgrader registered for schema version %d", version)
		}
		resp := &fwresource.UpgradeStateResponse{}
		up.StateUpgrader(ctx, fwresource.UpgradeStateRequest{
			RawState: &tfprotov6.RawState{JSON: prior},
		}, resp)
		if resp.Diagnostics.HasError() {
			t.Fatalf("upgrade failed: %v", resp.Diagnostics)
		}
		val, err := resp.DynamicValue.Unmarshal(schemaType)
		if err != nil {
			t.Fatalf("unmarshal upgraded value: %v", err)
		}
		var root map[string]tftypes.Value
		if err := val.As(&root); err != nil {
			t.Fatalf("as object: %v", err)
		}
		for _, flat := range []string{
			"ike_encryption", "ike_hash", "ike_dh_group", "ike_lifetime",
			"esp_encryption", "esp_hash", "esp_dh_group", "esp_lifetime",
		} {
			if _, exists := root[flat]; exists {
				t.Errorf("flat attribute %q survived the upgrade", flat)
			}
		}
		return root
	}
	obj := func(t *testing.T, v tftypes.Value, name string) map[string]tftypes.Value {
		t.Helper()
		var m map[string]tftypes.Value
		if err := v.As(&m); err != nil {
			t.Fatalf("%s: as object: %v (value %v)", name, err, v)
		}
		return m
	}
	str := func(t *testing.T, v tftypes.Value, name, want string) {
		t.Helper()
		var s string
		if err := v.As(&s); err != nil || s != want {
			t.Errorf("%s = %v (%v), want %q", name, v, err, want)
		}
	}
	num := func(t *testing.T, v tftypes.Value, name string, want int64) {
		t.Helper()
		var f big.Float
		if err := v.As(&f); err != nil {
			t.Errorf("%s = %v (%v), want %d", name, v, err, want)
			return
		}
		if n, _ := f.Int64(); n != want {
			t.Errorf("%s = %d, want %d", name, n, want)
		}
	}

	t.Run("v1 duration strings", func(t *testing.T) {
		root := upgrade(t, 1, []byte(`{
			"id": "net-1", "site": "default", "name": "hq", "enabled": true,
			"peer_ip": "203.0.113.9", "remote_subnets": ["192.0.2.0/24"],
			"profile": "customized", "pfs": true,
			"ike_encryption": "aes256", "ike_hash": "sha256", "ike_dh_group": 14,
			"ike_lifetime": "8h0m0s",
			"esp_encryption": "aes128", "esp_hash": null, "esp_dh_group": null,
			"esp_lifetime": "1h0m0s"
		}`))
		str(t, root["name"], "name", "hq")
		str(t, root["profile"], "profile", "customized")
		ike := obj(t, root["ike"], "ike")
		str(t, ike["encryption"], "ike.encryption", "aes256")
		str(t, ike["hash"], "ike.hash", "sha256")
		num(t, ike["dh_group"], "ike.dh_group", 14)
		str(t, ike["lifetime"], "ike.lifetime", "8h0m0s")
		esp := obj(t, root["esp"], "esp")
		str(t, esp["encryption"], "esp.encryption", "aes128")
		if !esp["hash"].IsNull() {
			t.Errorf("esp.hash = %v, want null", esp["hash"])
		}
		if !esp["dh_group"].IsNull() {
			t.Errorf("esp.dh_group = %v, want null", esp["dh_group"])
		}
		str(t, esp["lifetime"], "esp.lifetime", "1h0m0s")
	})

	t.Run("v0 integer seconds", func(t *testing.T) {
		root := upgrade(t, 0, []byte(`{
			"id": "net-1", "site": "default", "name": "hq",
			"peer_ip": "203.0.113.9", "remote_subnets": ["192.0.2.0/24"],
			"ike_encryption": "aes256", "ike_lifetime": 28800,
			"esp_encryption": "aes128", "esp_lifetime": 3600
		}`))
		ike := obj(t, root["ike"], "ike")
		str(t, ike["encryption"], "ike.encryption", "aes256")
		str(t, ike["lifetime"], "ike.lifetime", "8h0m0s")
		esp := obj(t, root["esp"], "esp")
		str(t, esp["encryption"], "esp.encryption", "aes128")
		str(t, esp["lifetime"], "esp.lifetime", "1h0m0s")
	})

	t.Run("state without proposals yields null objects", func(t *testing.T) {
		root := upgrade(t, 1, []byte(`{
			"id": "net-1", "site": "default", "name": "hq",
			"peer_ip": "203.0.113.9", "remote_subnets": ["192.0.2.0/24"]
		}`))
		if !root["ike"].IsNull() || !root["esp"].IsNull() {
			t.Errorf("ike/esp = %v / %v, want null", root["ike"], root["esp"])
		}
	})
}

// TestSiteToSiteVPNProposals_wireAndReadBack checks that the nested ike/esp
// objects are written to and read back from the API network, and that a null
// or unknown group contributes nothing (as the unset flat attributes did).

func TestSiteToSiteVPNProposals_wireAndReadBack(t *testing.T) {
	ctx := context.Background()
	r := &siteToSiteVPNResource{}
	noSubnets := types.ListValueMust(types.StringType, nil)

	model := &siteToSiteVPNResourceModel{
		Name:          types.StringValue("proposals"),
		RemoteSubnets: noSubnets,
		Profile:       types.StringValue("customized"),
		IKE: types.ObjectValueMust(siteToSiteVPNProposalAttrTypes(), map[string]attr.Value{
			"encryption": types.StringValue("aes256"),
			"hash":       types.StringValue("sha256"),
			"dh_group":   types.Int64Value(14),
			"lifetime":   timetypes.NewGoDurationValue(8 * time.Hour),
		}),
		ESP: types.ObjectValueMust(siteToSiteVPNProposalAttrTypes(), map[string]attr.Value{
			"encryption": types.StringValue("aes128"),
			"hash":       types.StringNull(),
			"dh_group":   types.Int64Unknown(),
			"lifetime":   timetypes.NewGoDurationValue(time.Hour),
		}),
	}

	network, diags := r.modelToNetwork(ctx, model)
	if diags.HasError() {
		t.Fatalf("modelToNetwork: %v", diags)
	}
	if network.IPSecIkeEncryption == nil || *network.IPSecIkeEncryption != "aes256" ||
		network.IPSecIkeHash == nil || *network.IPSecIkeHash != "sha256" ||
		network.IPSecIkeDhGroup == nil || *network.IPSecIkeDhGroup != 14 ||
		network.IPSecIkeLifetime == nil || *network.IPSecIkeLifetime != 28800 {
		t.Errorf(
			"ike wired as %v %v %v %v",
			network.IPSecIkeEncryption,
			network.IPSecIkeHash,
			network.IPSecIkeDhGroup,
			network.IPSecIkeLifetime,
		)
	}
	// Null and unknown leaves are omitted from the request, as before.
	if network.IPSecEspEncryption == nil || *network.IPSecEspEncryption != "aes128" ||
		network.IPSecEspHash != nil || network.IPSecEspDhGroup != nil ||
		network.IPSecEspLifetime == nil || *network.IPSecEspLifetime != 3600 {
		t.Errorf(
			"esp wired as %v %v %v %v",
			network.IPSecEspEncryption,
			network.IPSecEspHash,
			network.IPSecEspDhGroup,
			network.IPSecEspLifetime,
		)
	}

	// Read back: both groups are rebuilt from the API response.
	var back siteToSiteVPNResourceModel
	if d := r.networkToModel(ctx, network, &back, "default"); d.HasError() {
		t.Fatalf("networkToModel: %v", d)
	}
	ike := back.IKE.Attributes()
	if attrAs[types.String](t, ike["encryption"]).ValueString() != "aes256" ||
		attrAs[types.String](t, ike["hash"]).ValueString() != "sha256" ||
		attrAs[types.Int64](t, ike["dh_group"]).ValueInt64() != 14 {
		t.Errorf("ike read back = %v", back.IKE)
	}
	lifetime, d := attrAs[timetypes.GoDuration](t, ike["lifetime"]).ValueGoDuration()
	if d.HasError() || lifetime != 8*time.Hour {
		t.Errorf("ike.lifetime read back = %v (%v), want 8h", ike["lifetime"], d)
	}
	esp := back.ESP.Attributes()
	if attrAs[types.String](t, esp["encryption"]).ValueString() != "aes128" ||
		!esp["hash"].IsNull() || !esp["dh_group"].IsNull() {
		t.Errorf("esp read back = %v", back.ESP)
	}
	lifetime, d = attrAs[timetypes.GoDuration](t, esp["lifetime"]).ValueGoDuration()
	if d.HasError() || lifetime != time.Hour {
		t.Errorf("esp.lifetime read back = %v (%v), want 1h", esp["lifetime"], d)
	}

	for name, group := range map[string]types.Object{
		"null":    types.ObjectNull(siteToSiteVPNProposalAttrTypes()),
		"unknown": types.ObjectUnknown(siteToSiteVPNProposalAttrTypes()),
	} {
		t.Run(name+" group contributes nothing", func(t *testing.T) {
			network, diags := r.modelToNetwork(ctx, &siteToSiteVPNResourceModel{
				Name:          types.StringValue("bare"),
				RemoteSubnets: noSubnets,
				IKE:           group,
				ESP:           group,
			})
			if diags.HasError() {
				t.Fatalf("modelToNetwork: %v", diags)
			}
			if network.IPSecIkeEncryption != nil || network.IPSecIkeHash != nil ||
				network.IPSecIkeDhGroup != nil || network.IPSecIkeLifetime != nil ||
				network.IPSecEspEncryption != nil || network.IPSecEspHash != nil ||
				network.IPSecEspDhGroup != nil || network.IPSecEspLifetime != nil {
				t.Errorf("%s group leaked into the request: %+v", name, network)
			}
		})
	}
}

func Test_siteToSiteVPNResource_ConfigValidators(t *testing.T) {
	r := &siteToSiteVPNResource{}
	validators := r.ConfigValidators(context.Background())
	if len(validators) != 2 {
		t.Fatalf("expected two ConfigValidators, got %d", len(validators))
	}
	if _, ok := validators[0].(*siteToSiteVPNRemoteSubnetsValidator); !ok {
		t.Errorf("unexpected ConfigValidator type %T", validators[0])
	}
	if _, ok := validators[1].(*siteToSiteVPNLocalSubnetsValidator); !ok {
		t.Errorf("unexpected ConfigValidator type %T", validators[1])
	}
}

func TestSiteToSiteVPNDynamicRoutingRoundTrip(t *testing.T) {
	ctx := context.Background()
	r := &siteToSiteVPNResource{}

	model := &siteToSiteVPNResourceModel{
		Name:           types.StringValue("dynamic-vpn"),
		DynamicRouting: types.BoolValue(true),
		RemoteSubnets:  types.ListValueMust(types.StringType, nil),
	}

	network, diags := r.modelToNetwork(ctx, model)
	if diags.HasError() {
		t.Fatalf("modelToNetwork: %v", diags)
	}
	if !network.IPSecDynamicRouting {
		t.Error("IPSecDynamicRouting = false, want true")
	}
	if len(network.RemoteVPNSubnets) != 0 {
		t.Errorf("RemoteVPNSubnets = %v, want empty", network.RemoteVPNSubnets)
	}

	out := &siteToSiteVPNResourceModel{}
	if diags := r.networkToModel(ctx, network, out, "default"); diags.HasError() {
		t.Fatalf("networkToModel: %v", diags)
	}
	if !out.DynamicRouting.ValueBool() {
		t.Error("DynamicRouting = false, want true")
	}
	if len(out.RemoteSubnets.Elements()) != 0 {
		t.Errorf("RemoteSubnets = %v, want empty", out.RemoteSubnets.Elements())
	}
}

func TestSiteToSiteVPNRemoteSubnetsValid(t *testing.T) {
	empty := types.ListValueMust(types.StringType, nil)
	nonEmpty := types.ListValueMust(
		types.StringType,
		[]attr.Value{types.StringValue("192.0.2.0/24")},
	)

	tests := []struct {
		name           string
		dynamicRouting types.Bool
		remoteSubnets  types.List
		want           bool
	}{
		{"static tunnel with subnet", types.BoolValue(false), nonEmpty, true},
		{"dynamic tunnel with subnet", types.BoolValue(true), nonEmpty, true},
		{"dynamic tunnel without subnets", types.BoolValue(true), empty, true},
		{"static tunnel without subnets", types.BoolValue(false), empty, false},
		{"routing mode omitted", types.BoolNull(), empty, false},
		{"routing mode unknown", types.BoolUnknown(), empty, true},
		{"subnets unknown", types.BoolValue(false), types.ListUnknown(types.StringType), true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := siteToSiteVPNRemoteSubnetsValid(
				tt.dynamicRouting,
				tt.remoteSubnets,
			); got != tt.want {
				t.Errorf("siteToSiteVPNRemoteSubnetsValid() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestTunnelIPEnabled(t *testing.T) {
	tests := []struct {
		name     string
		flag     types.Bool
		tunnelIP types.String
		want     bool
	}{
		// A declared flag always wins.
		{"flag true, no ip", types.BoolValue(true), types.StringNull(), true},
		{"flag false, ip set", types.BoolValue(false), types.StringValue("169.254.0.1/30"), false},
		// Unset flag: configuring the tunnel IP implicitly enables it.
		{"flag unset, ip set", types.BoolNull(), types.StringValue("169.254.0.1/30"), true},
		{"flag unset, no ip", types.BoolNull(), types.StringNull(), false},
		{"flag unset, empty ip", types.BoolNull(), types.StringValue(""), false},
		{"flag unknown, ip set", types.BoolUnknown(), types.StringValue("169.254.0.1/30"), true},
		{"flag unknown, ip unknown", types.BoolUnknown(), types.StringUnknown(), false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tunnelIPEnabled(tt.flag, tt.tunnelIP); got != tt.want {
				t.Errorf("tunnelIPEnabled() = %v, want %v", got, tt.want)
			}
		})
	}
}

// buildDynamicSubnetsConfig builds a tfsdk.Config for the resource schema with
// every attribute null except dynamic_routing and remote_subnets, for driving
// the dynamicSubnetsValidator end-to-end.

func buildDynamicSubnetsConfig(
	t *testing.T,
	ctx context.Context,
	dynamicRouting types.Bool,
	remoteSubnets types.List,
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

	drVal, _ := dynamicRouting.ToTerraformValue(ctx)
	vals["dynamic_routing"] = drVal
	rsVal, _ := remoteSubnets.ToTerraformValue(ctx)
	vals["remote_subnets"] = rsVal

	return tfsdk.Config{
		Schema: schemaResp.Schema,
		Raw:    tftypes.NewValue(objType, vals),
	}
}

func TestDynamicSubnetsValidator_ValidateBool(t *testing.T) {
	ctx := context.Background()
	empty := types.ListValueMust(types.StringType, nil)
	nonEmpty := types.ListValueMust(
		types.StringType,
		[]attr.Value{types.StringValue("192.0.2.0/24")},
	)

	tests := []struct {
		name           string
		flag           types.Bool
		dynamicRouting types.Bool
		remoteSubnets  types.List
		wantErr        bool
	}{
		{"disabled while forced on", types.BoolValue(false), types.BoolValue(true), empty, true},
		{
			"disabled, dynamic routing with subnet",
			types.BoolValue(false),
			types.BoolValue(true),
			nonEmpty,
			false,
		},
		{
			"disabled, dynamic routing off",
			types.BoolValue(false),
			types.BoolValue(false),
			empty,
			false,
		},
		{"enabled while forced on", types.BoolValue(true), types.BoolValue(true), empty, false},
		{"unset while forced on", types.BoolNull(), types.BoolValue(true), empty, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := validator.BoolRequest{
				Path:        path.Root("remote_vpn_dynamic_subnets_enabled"),
				Config:      buildDynamicSubnetsConfig(t, ctx, tt.dynamicRouting, tt.remoteSubnets),
				ConfigValue: tt.flag,
			}
			resp := &validator.BoolResponse{}
			dynamicSubnetsValidator{}.ValidateBool(ctx, req, resp)

			if got := resp.Diagnostics.HasError(); got != tt.wantErr {
				t.Errorf(
					"ValidateBool() HasError = %v, want %v: %v",
					got,
					tt.wantErr,
					resp.Diagnostics,
				)
			}
		})
	}
}

func TestDynamicSubnetsPlanModifier_PlanModifyBool(t *testing.T) {
	ctx := context.Background()
	empty := types.ListValueMust(types.StringType, nil)
	nonEmpty := types.ListValueMust(
		types.StringType,
		[]attr.Value{types.StringValue("192.0.2.0/24")},
	)

	tests := []struct {
		name           string
		configValue    types.Bool
		dynamicRouting types.Bool
		remoteSubnets  types.List
		want           types.Bool
	}{
		// Forced on regardless of the configured value.
		{
			"forced on when disabled",
			types.BoolValue(false),
			types.BoolValue(true),
			empty,
			types.BoolValue(true),
		},
		{
			"forced on when unset",
			types.BoolNull(),
			types.BoolValue(true),
			empty,
			types.BoolValue(true),
		},
		// Not forced: the configured value wins.
		{
			"manual enable, routing off",
			types.BoolValue(true),
			types.BoolValue(false),
			empty,
			types.BoolValue(true),
		},
		{
			"manual disable, routing off",
			types.BoolValue(false),
			types.BoolValue(false),
			empty,
			types.BoolValue(false),
		},
		{
			"not forced, routing with subnet",
			types.BoolValue(false),
			types.BoolValue(true),
			nonEmpty,
			types.BoolValue(false),
		},
		{
			"unset, routing off",
			types.BoolNull(),
			types.BoolValue(false),
			empty,
			types.BoolValue(false),
		},
		// Unknown siblings defer: the planned (unknown) value is left untouched.
		{
			"deferred when routing unknown",
			types.BoolNull(),
			types.BoolUnknown(),
			empty,
			types.BoolUnknown(),
		},
		{
			"deferred when subnets unknown",
			types.BoolNull(),
			types.BoolValue(true),
			types.ListUnknown(types.StringType),
			types.BoolUnknown(),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := planmodifier.BoolRequest{
				Path:        path.Root("remote_vpn_dynamic_subnets_enabled"),
				Plan:        buildDynamicSubnetsPlan(t, ctx, tt.dynamicRouting, tt.remoteSubnets),
				ConfigValue: tt.configValue,
			}
			// The attribute is computed, so it arrives unknown before the modifier runs.
			resp := &planmodifier.BoolResponse{PlanValue: types.BoolUnknown()}
			dynamicSubnetsPlanModifier{}.PlanModifyBool(ctx, req, resp)

			if resp.Diagnostics.HasError() {
				t.Fatalf("PlanModifyBool diagnostics: %v", resp.Diagnostics)
			}
			if !resp.PlanValue.Equal(tt.want) {
				t.Errorf("PlanValue = %v, want %v", resp.PlanValue, tt.want)
			}
		})
	}
}

// buildDynamicSubnetsPlan builds a tfsdk.Plan for the resource schema with
// every attribute null except dynamic_routing and remote_subnets, for driving
// the dynamicSubnetsPlanModifier.

func buildDynamicSubnetsPlan(
	t *testing.T,
	ctx context.Context,
	dynamicRouting types.Bool,
	remoteSubnets types.List,
) tfsdk.Plan {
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

	drVal, _ := dynamicRouting.ToTerraformValue(ctx)
	vals["dynamic_routing"] = drVal
	rsVal, _ := remoteSubnets.ToTerraformValue(ctx)
	vals["remote_subnets"] = rsVal

	return tfsdk.Plan{
		Schema: schemaResp.Schema,
		Raw:    tftypes.NewValue(objType, vals),
	}
}

func Test_siteToSiteVPNResource_Configure(t *testing.T) {
	for _, tt := range []struct {
		name    string
		data    any
		wantErr bool
	}{
		{"nil", nil, false},
		{"wrong type", "wrong", true},
		{"correct", &Client{Site: "default"}, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := &siteToSiteVPNResource{}
			resp := &fwresource.ConfigureResponse{}
			r.Configure(
				context.Background(),
				fwresource.ConfigureRequest{ProviderData: tt.data},
				resp,
			)
			if tt.wantErr && !resp.Diagnostics.HasError() {
				t.Error("expected error")
			}
			if !tt.wantErr && resp.Diagnostics.HasError() {
				t.Errorf("unexpected: %v", resp.Diagnostics)
			}
		})
	}
}

func Test_siteToSiteVPNResource_siteOrDefault(t *testing.T) {
	t.Run("non-empty site is returned as-is", func(t *testing.T) {
		r := &siteToSiteVPNResource{client: &Client{Site: "fallback"}}
		got := r.siteOrDefault(types.StringValue("custom"))
		if got != "custom" {
			t.Errorf("got %q, want %q", got, "custom")
		}
	})
	t.Run("empty site falls back to client site", func(t *testing.T) {
		r := &siteToSiteVPNResource{client: &Client{Site: "default"}}
		got := r.siteOrDefault(types.StringValue(""))
		if got != "default" {
			t.Errorf("got %q, want %q", got, "default")
		}
	})
}

func Test_siteToSiteVPNResource_modelToNetwork(t *testing.T) {
	ctx := context.Background()
	r := &siteToSiteVPNResource{}

	t.Run("basic fields are set", func(t *testing.T) {
		subnets, d := types.ListValueFrom(ctx, types.StringType, []string{"10.0.0.0/24"})
		if d.HasError() {
			t.Fatalf("building subnets: %v", d)
		}
		model := &siteToSiteVPNResourceModel{
			Name:          types.StringValue("test-vpn"),
			Enabled:       types.BoolValue(true),
			Interface:     types.StringValue("wan"),
			PeerIP:        types.StringValue("1.2.3.4"),
			KeyExchange:   types.StringValue("ikev2"),
			PreSharedKey:  types.StringValue("psk"),
			RemoteSubnets: subnets,
			PFS:           types.BoolValue(true),
		}
		network, diags := r.modelToNetwork(ctx, model)
		if diags.HasError() {
			t.Fatalf("unexpected diags: %v", diags)
		}
		if network.Purpose != unifi.PurposeSiteVPN {
			t.Errorf("Purpose = %q, want site-vpn", network.Purpose)
		}
		if network.VPNType == nil || *network.VPNType != "ipsec-vpn" {
			t.Errorf("VPNType = %v, want ipsec-vpn", network.VPNType)
		}
		if network.Enabled == nil || !*network.Enabled {
			t.Error("Enabled should be true")
		}
		if !network.IPSecPfs {
			t.Error("IPSecPfs should be true")
		}
		if len(network.RemoteVPNSubnets) != 1 {
			t.Errorf("RemoteVPNSubnets length = %d, want 1", len(network.RemoteVPNSubnets))
		}
	})

	t.Run("null optional fields produce nil pointers", func(t *testing.T) {
		subnets, _ := types.ListValueFrom(ctx, types.StringType, []string{"10.0.0.0/24"})
		model := &siteToSiteVPNResourceModel{
			Name:          types.StringValue("vpn"),
			Interface:     types.StringNull(),
			PeerIP:        types.StringNull(),
			IKE:           types.ObjectNull(siteToSiteVPNProposalAttrTypes()),
			RemoteSubnets: subnets,
		}
		network, diags := r.modelToNetwork(ctx, model)
		if diags.HasError() {
			t.Fatalf("unexpected diags: %v", diags)
		}
		if network.IPSecInterface != nil {
			t.Errorf("IPSecInterface should be nil for null input, got %v", network.IPSecInterface)
		}
		if network.IPSecIkeEncryption != nil {
			t.Errorf(
				"IPSecIkeEncryption should be nil for null input, got %v",
				network.IPSecIkeEncryption,
			)
		}
	})
}

func Test_siteToSiteVPNResource_networkToModel(t *testing.T) {
	ctx := context.Background()
	r := &siteToSiteVPNResource{}

	t.Run("basic fields are populated", func(t *testing.T) {
		name := "my-vpn"
		iface := "wan"
		network := &unifi.Network{
			ID:             "net-42",
			Name:           &name,
			Purpose:        unifi.PurposeSiteVPN,
			Enabled:        new(true),
			IPSecInterface: &iface,
			RemoteVPNSubnets: []string{
				"192.168.10.0/24",
			},
		}
		model := &siteToSiteVPNResourceModel{}
		diags := r.networkToModel(ctx, network, model, "site1")
		if diags.HasError() {
			t.Fatalf("unexpected diags: %v", diags)
		}
		if model.ID.ValueString() != "net-42" {
			t.Errorf("ID = %q, want net-42", model.ID.ValueString())
		}
		if model.Site.ValueString() != "site1" {
			t.Errorf("Site = %q, want site1", model.Site.ValueString())
		}
		if model.Name.ValueString() != "my-vpn" {
			t.Errorf("Name = %q, want my-vpn", model.Name.ValueString())
		}
		if !model.Enabled.ValueBool() {
			t.Error("Enabled should be true")
		}
		if l := len(model.RemoteSubnets.Elements()); l != 1 {
			t.Errorf("RemoteSubnets length = %d, want 1", l)
		}
	})

	t.Run("nil pointer fields produce null values", func(t *testing.T) {
		network := &unifi.Network{
			ID:                 "net-99",
			IPSecInterface:     nil,
			IPSecIkeEncryption: nil,
		}
		model := &siteToSiteVPNResourceModel{}
		diags := r.networkToModel(ctx, network, model, "default")
		if diags.HasError() {
			t.Fatalf("unexpected diags: %v", diags)
		}
		if !model.Interface.IsNull() {
			t.Errorf(
				"Interface should be null for nil pointer, got %q",
				model.Interface.ValueString(),
			)
		}
		if enc := model.IKE.Attributes()["encryption"]; enc == nil || !enc.IsNull() {
			t.Errorf("ike.encryption should be null for nil pointer, got %v", enc)
		}
	})
}

func Test_optStr(t *testing.T) {
	t.Run("null returns nil", func(t *testing.T) {
		if got := optStr(types.StringNull()); got != nil {
			t.Errorf("optStr(null) = %v, want nil", got)
		}
	})
	t.Run("unknown returns nil", func(t *testing.T) {
		if got := optStr(types.StringUnknown()); got != nil {
			t.Errorf("optStr(unknown) = %v, want nil", got)
		}
	})
	t.Run("empty string returns nil", func(t *testing.T) {
		if got := optStr(types.StringValue("")); got != nil {
			t.Errorf("optStr(\"\") = %v, want nil", got)
		}
	})
	t.Run("non-empty string returns pointer", func(t *testing.T) {
		got := optStr(types.StringValue("ikev2"))
		if got == nil {
			t.Fatal("optStr(\"ikev2\") returned nil")
		}
		if *got != "ikev2" {
			t.Errorf("*got = %q, want ikev2", *got)
		}
	})
}

func Test_optInt64(t *testing.T) {
	t.Run("null returns nil", func(t *testing.T) {
		if got := optInt64(types.Int64Null()); got != nil {
			t.Errorf("optInt64(null) = %v, want nil", got)
		}
	})
	t.Run("unknown returns nil", func(t *testing.T) {
		if got := optInt64(types.Int64Unknown()); got != nil {
			t.Errorf("optInt64(unknown) = %v, want nil", got)
		}
	})
	t.Run("zero returns nil", func(t *testing.T) {
		if got := optInt64(types.Int64Value(0)); got != nil {
			t.Errorf("optInt64(0) = %v, want nil", got)
		}
	})
	t.Run("non-zero returns pointer", func(t *testing.T) {
		got := optInt64(types.Int64Value(14))
		if got == nil {
			t.Fatal("optInt64(14) returned nil")
		}
		if *got != 14 {
			t.Errorf("*got = %d, want 14", *got)
		}
	})
}

func Test_stringPtrOrNull(t *testing.T) {
	t.Run("nil pointer returns null", func(t *testing.T) {
		got := stringPtrOrNull(nil)
		if !got.IsNull() {
			t.Errorf("stringPtrOrNull(nil) = %q, want null", got.ValueString())
		}
	})
	t.Run("empty string pointer returns null", func(t *testing.T) {
		s := ""
		got := stringPtrOrNull(&s)
		if !got.IsNull() {
			t.Errorf("stringPtrOrNull(\"\") = %q, want null", got.ValueString())
		}
	})
	t.Run("non-empty pointer returns value", func(t *testing.T) {
		s := "wan"
		got := stringPtrOrNull(&s)
		if got.IsNull() {
			t.Fatal("stringPtrOrNull(\"wan\") returned null")
		}
		if got.ValueString() != "wan" {
			t.Errorf("got %q, want wan", got.ValueString())
		}
	})
}

func Test_siteToSiteVPNResource_ListResourceConfigSchema(t *testing.T) {
	r := &siteToSiteVPNResource{}
	resp := &fwlist.ListResourceSchemaResponse{}
	r.ListResourceConfigSchema(context.Background(), fwlist.ListResourceSchemaRequest{}, resp)
	if resp.Diagnostics.HasError() {
		t.Errorf("ListResourceConfigSchema() produced errors: %v", resp.Diagnostics)
	}
	if _, ok := resp.Schema.Attributes["site"]; !ok {
		t.Error("ListResourceConfigSchema missing 'site' attribute")
	}
}

func TestRemoteVPNDynamicSubnetsEnabled(t *testing.T) {
	empty := types.ListValueMust(types.StringType, nil)
	nonEmpty := types.ListValueMust(
		types.StringType,
		[]attr.Value{types.StringValue("192.0.2.0/24")},
	)

	tests := []struct {
		name           string
		flag           types.Bool
		dynamicRouting types.Bool
		remoteSubnets  types.List
		want           bool
	}{
		// Manual control when not forced on.
		{
			"manually enabled, static tunnel with subnet",
			types.BoolValue(true),
			types.BoolValue(false),
			nonEmpty,
			true,
		},
		{
			"manually disabled, static tunnel with subnet",
			types.BoolValue(false),
			types.BoolValue(false),
			nonEmpty,
			false,
		},
		{
			"unset, static tunnel with subnet",
			types.BoolNull(),
			types.BoolValue(false),
			nonEmpty,
			false,
		},
		{
			"manually enabled, dynamic routing off",
			types.BoolValue(true),
			types.BoolValue(false),
			empty,
			true,
		},
		{"unset, dynamic routing off", types.BoolNull(), types.BoolValue(false), empty, false},
		{"unknown, dynamic routing off", types.BoolUnknown(), types.BoolValue(false), empty, false},
		// Not forced on: dynamic routing but static subnets present.
		{
			"manually disabled, dynamic routing with subnet",
			types.BoolValue(false),
			types.BoolValue(true),
			nonEmpty,
			false,
		},
		{
			"manually enabled, dynamic routing with subnet",
			types.BoolValue(true),
			types.BoolValue(true),
			nonEmpty,
			true,
		},
		// Forced on: dynamic routing with no static subnets cannot be disabled.
		{
			"forced on despite disable, dynamic routing without subnets",
			types.BoolValue(false),
			types.BoolValue(true),
			empty,
			true,
		},
		{
			"forced on when unset, dynamic routing without subnets",
			types.BoolNull(),
			types.BoolValue(true),
			empty,
			true,
		},
		{
			"forced on, dynamic routing with null subnets",
			types.BoolValue(false),
			types.BoolValue(true),
			types.ListNull(types.StringType),
			true,
		},
		{
			"forced on, dynamic routing with unknown subnets",
			types.BoolValue(false),
			types.BoolValue(true),
			types.ListUnknown(types.StringType),
			true,
		},
		// Routing mode null/unknown is treated as off, so no forcing.
		{
			"routing mode omitted, no subnets, disabled",
			types.BoolValue(false),
			types.BoolNull(),
			empty,
			false,
		},
		{
			"routing mode unknown, no subnets, disabled",
			types.BoolValue(false),
			types.BoolUnknown(),
			empty,
			false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := remoteVPNDynamicSubnetsEnabled(
				tt.flag,
				tt.dynamicRouting,
				tt.remoteSubnets,
			); got != tt.want {
				t.Errorf("remoteVPNDynamicSubnetsEnabled() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestSiteToSiteVPNDynamicSubnetsValid(t *testing.T) {
	empty := types.ListValueMust(types.StringType, nil)
	nonEmpty := types.ListValueMust(
		types.StringType,
		[]attr.Value{types.StringValue("192.0.2.0/24")},
	)

	tests := []struct {
		name           string
		flag           types.Bool
		dynamicRouting types.Bool
		remoteSubnets  types.List
		want           bool
	}{
		// Only an explicit false that would be forced on is invalid.
		{"disabled while forced on", types.BoolValue(false), types.BoolValue(true), empty, false},
		{
			"disabled, dynamic routing with subnet",
			types.BoolValue(false),
			types.BoolValue(true),
			nonEmpty,
			true,
		},
		{
			"disabled, dynamic routing off",
			types.BoolValue(false),
			types.BoolValue(false),
			empty,
			true,
		},
		// Enabled or unset is always fine.
		{"enabled while forced on", types.BoolValue(true), types.BoolValue(true), empty, true},
		{"unset while forced on", types.BoolNull(), types.BoolValue(true), empty, true},
		{"unknown while forced on", types.BoolUnknown(), types.BoolValue(true), empty, true},
		// Unknown siblings defer validation.
		{"disabled, routing unknown", types.BoolValue(false), types.BoolUnknown(), empty, true},
		{
			"disabled, subnets unknown",
			types.BoolValue(false),
			types.BoolValue(true),
			types.ListUnknown(types.StringType),
			true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := siteToSiteVPNDynamicSubnetsValid(
				tt.flag,
				tt.dynamicRouting,
				tt.remoteSubnets,
			); got != tt.want {
				t.Errorf("siteToSiteVPNDynamicSubnetsValid() = %v, want %v", got, tt.want)
			}
		})
	}
}

// buildDynamicSubnetsConfig builds a tfsdk.Config for the resource schema with
// every attribute null except dynamic_routing and remote_subnets, for driving
// the dynamicSubnetsValidator end-to-end.

func TestDynamicSubnetsPlanModifier_KeepsStateWhenUnset(t *testing.T) {
	ctx := context.Background()
	nonEmpty := types.ListValueMust(
		types.StringType,
		[]attr.Value{types.StringValue("192.0.2.0/24")},
	)

	req := planmodifier.BoolRequest{
		Path:        path.Root("remote_vpn_dynamic_subnets_enabled"),
		Plan:        buildDynamicSubnetsPlan(t, ctx, types.BoolValue(false), nonEmpty),
		ConfigValue: types.BoolNull(),
		StateValue:  types.BoolValue(true),
	}
	resp := &planmodifier.BoolResponse{PlanValue: types.BoolUnknown()}
	dynamicSubnetsPlanModifier{}.PlanModifyBool(ctx, req, resp)

	if resp.Diagnostics.HasError() {
		t.Fatalf("PlanModifyBool diagnostics: %v", resp.Diagnostics)
	}
	if !resp.PlanValue.Equal(types.BoolValue(true)) {
		t.Errorf("PlanValue = %v, want true (kept from state)", resp.PlanValue)
	}
}

func TestTunnelIPEnabledPlanModifier(t *testing.T) {
	ctx := context.Background()

	var schemaResp fwresource.SchemaResponse
	(&siteToSiteVPNResource{}).Schema(ctx, fwresource.SchemaRequest{}, &schemaResp)
	objType, ok := schemaResp.Schema.Type().TerraformType(ctx).(tftypes.Object)
	if !ok {
		t.Fatalf("schema terraform type is not an object")
	}
	buildConfig := func(tunnelIP types.String) tfsdk.Config {
		vals := make(map[string]tftypes.Value, len(objType.AttributeTypes))
		for name, at := range objType.AttributeTypes {
			vals[name] = tftypes.NewValue(at, nil)
		}
		v, _ := tunnelIP.ToTerraformValue(ctx)
		vals["tunnel_ip"] = v
		return tfsdk.Config{Schema: schemaResp.Schema, Raw: tftypes.NewValue(objType, vals)}
	}

	tests := []struct {
		name        string
		configValue types.Bool
		tunnelIP    types.String
		planValue   types.Bool
		want        types.Bool
	}{
		{
			"ip added to existing resource",
			types.BoolNull(),
			types.StringValue("169.254.0.1/30"),
			types.BoolValue(false),
			types.BoolValue(true),
		},
		{
			"explicit false wins",
			types.BoolValue(false),
			types.StringValue("169.254.0.1/30"),
			types.BoolValue(false),
			types.BoolValue(false),
		},
		{
			"no ip keeps prior plan",
			types.BoolNull(),
			types.StringNull(),
			types.BoolValue(false),
			types.BoolValue(false),
		},
		{
			"unknown ip",
			types.BoolNull(),
			types.StringUnknown(),
			types.BoolValue(false),
			types.BoolUnknown(),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := planmodifier.BoolRequest{
				Path:        path.Root("tunnel_ip_enabled"),
				Config:      buildConfig(tt.tunnelIP),
				ConfigValue: tt.configValue,
			}
			resp := &planmodifier.BoolResponse{PlanValue: tt.planValue}
			tunnelIPEnabledPlanModifier{}.PlanModifyBool(ctx, req, resp)

			if resp.Diagnostics.HasError() {
				t.Fatalf("PlanModifyBool diagnostics: %v", resp.Diagnostics)
			}
			if !resp.PlanValue.Equal(tt.want) {
				t.Errorf("PlanValue = %v, want %v", resp.PlanValue, tt.want)
			}
		})
	}
}
