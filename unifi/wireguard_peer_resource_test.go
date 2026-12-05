package unifi

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"

	fwlist "github.com/hashicorp/terraform-plugin-framework/list"
	fwresource "github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-testing/config"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/querycheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfversion"
	"github.com/ubiquiti-community/go-unifi/unifi"
)

func TestAccWireguardPeer_basic(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { preCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: testAccWireguardPeerConfig_basic(),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(
						"unifi_wireguard_peer.test",
						"name",
						"tfacc-wg-peer",
					),
					resource.TestCheckResourceAttr(
						"unifi_wireguard_peer.test",
						"interface_ip",
						"192.0.2.10",
					),
					resource.TestCheckResourceAttr(
						"unifi_wireguard_peer.test",
						"public_key",
						"ZmFrZS10ZXN0LXdpcmVndWFyZC1wdWJrZXkAAAAAAAA=",
					),
					resource.TestCheckResourceAttr(
						"unifi_wireguard_peer.test",
						"allowed_ips.#",
						"0",
					),
					resource.TestCheckResourceAttrSet("unifi_wireguard_peer.test", "id"),
					resource.TestCheckResourceAttrPair(
						"unifi_wireguard_peer.test",
						"network_id",
						"unifi_vpn_server.test",
						"id",
					),
				),
			},
			{
				ResourceName:      "unifi_wireguard_peer.test",
				ImportState:       true,
				ImportStateVerify: true,
				ImportStateIdFunc: func(s *terraform.State) (string, error) {
					rs, ok := s.RootModule().Resources["unifi_wireguard_peer.test"]
					if !ok {
						return "", fmt.Errorf("resource not found in state")
					}
					return rs.Primary.Attributes["network_id"] + ":" + rs.Primary.ID, nil
				},
			},
			// String import in the "site:network_id:id" format.
			{
				ResourceName:      "unifi_wireguard_peer.test",
				ImportState:       true,
				ImportStateVerify: true,
				ImportStateIdFunc: func(s *terraform.State) (string, error) {
					rs, ok := s.RootModule().Resources["unifi_wireguard_peer.test"]
					if !ok {
						return "", fmt.Errorf("resource not found in state")
					}
					site := rs.Primary.Attributes["site"]
					if site == "" {
						site = "default"
					}
					return site + ":" + rs.Primary.Attributes["network_id"] + ":" + rs.Primary.ID, nil
				},
			},
			// Identity-based import (import block with identity, Terraform 1.12+).
			{
				ResourceName:    "unifi_wireguard_peer.test",
				ImportState:     true,
				ImportStateKind: resource.ImportBlockWithResourceIdentity,
			},
		},
	})
}

func TestAccWireguardPeer_update(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { preCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: testAccWireguardPeerConfig_basic(),
				Check: resource.TestCheckResourceAttr(
					"unifi_wireguard_peer.test",
					"interface_ip",
					"192.0.2.10",
				),
			},
			{
				Config: testAccWireguardPeerConfig_update(),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(
						"unifi_wireguard_peer.test",
						"interface_ip",
						"192.0.2.20",
					),
					resource.TestCheckResourceAttr(
						"unifi_wireguard_peer.test",
						"allowed_ips.#",
						"1",
					),
					resource.TestCheckResourceAttr(
						"unifi_wireguard_peer.test",
						"allowed_ips.0",
						"198.51.100.0/24",
					),
				),
			},
		},
	})
}

func testAccWireguardPeerConfig_basic() string {
	return `
resource "unifi_vpn_server" "test" {
  name   = "tfacc-wg-peer-server"
  subnet = "192.0.2.1/24"

  wireguard = {
    private_key = "WPiBa/Ak1W+8Sp8L5yvbyhHeRO2o5kJvihq2VtJ+kFg="
    port        = 51822
  }
}

resource "unifi_wireguard_peer" "test" {
  network_id   = unifi_vpn_server.test.id
  name         = "tfacc-wg-peer"
  interface_ip = "192.0.2.10"
  public_key   = "ZmFrZS10ZXN0LXdpcmVndWFyZC1wdWJrZXkAAAAAAAA="
}
`
}

func testAccWireguardPeerConfig_update() string {
	return `
resource "unifi_vpn_server" "test" {
  name   = "tfacc-wg-peer-server"
  subnet = "192.0.2.1/24"

  wireguard = {
    private_key = "WPiBa/Ak1W+8Sp8L5yvbyhHeRO2o5kJvihq2VtJ+kFg="
    port        = 51822
  }
}

resource "unifi_wireguard_peer" "test" {
  network_id   = unifi_vpn_server.test.id
  name         = "tfacc-wg-peer"
  interface_ip = "192.0.2.20"
  public_key   = "ZmFrZS10ZXN0LXdpcmVndWFyZC1wdWJrZXkAAAAAAAA="
  allowed_ips  = ["198.51.100.0/24"]
}
`
}

// TestWireguardPeerPresharedKey covers #490. The peer endpoints are full
// replaces: verified on Network 10.6.106 that a PUT omitting preshared_key
// destroys a stored one, so the attribute must stay off the wire when it is
// not managed, or an apply silently drops a key set in the UI.
func TestWireguardPeerPresharedKey(t *testing.T) {
	r := &wireguardPeerResource{}
	ctx := context.Background()

	base := func() *wireguardPeerResourceModel {
		return &wireguardPeerResourceModel{
			Name:           types.StringValue("laptop"),
			InterfaceIP:    types.StringValue("10.8.0.7"),
			PublicKey:      types.StringValue("pub"),
			AllowedIPs:     types.ListNull(types.StringType),
			PresharedKey:   types.StringNull(),
			PresharedKeyWO: types.StringNull(),
		}
	}

	t.Run("unmanaged key stays off the wire", func(t *testing.T) {
		peer, diags := r.modelToPeer(ctx, base())
		if diags.HasError() {
			t.Fatalf("modelToPeer: %v", diags)
		}
		if peer.PresharedKey != nil {
			t.Errorf(
				"PresharedKey = %q, want nil so a key set out of band survives",
				*peer.PresharedKey,
			)
		}
	})

	t.Run("configured key travels", func(t *testing.T) {
		model := base()
		model.PresharedKey = types.StringValue("psk-value")
		peer, diags := r.modelToPeer(ctx, model)
		if diags.HasError() {
			t.Fatalf("modelToPeer: %v", diags)
		}
		if peer.PresharedKey == nil || *peer.PresharedKey != "psk-value" {
			t.Errorf("PresharedKey = %v, want psk-value", peer.PresharedKey)
		}
	})

	t.Run("write-only key travels but never reaches state", func(t *testing.T) {
		model := base()
		model.PresharedKeyWO = types.StringValue("ephemeral-psk")
		peer, diags := r.modelToPeer(ctx, model)
		if diags.HasError() {
			t.Fatalf("modelToPeer: %v", diags)
		}
		if peer.PresharedKey == nil || *peer.PresharedKey != "ephemeral-psk" {
			t.Errorf("PresharedKey = %v, want ephemeral-psk", peer.PresharedKey)
		}

		// A read must not mirror the controller's value into preshared_key
		// while the write-only attribute is the one in use.
		psk := "ephemeral-psk"
		api := &unifi.WireGuardPeer{
			ID:           "p1",
			Name:         "laptop",
			InterfaceIP:  "10.8.0.7",
			PublicKey:    "pub",
			PresharedKey: &psk,
		}
		if diags := r.peerToModel(ctx, api, model, "default"); diags.HasError() {
			t.Fatalf("peerToModel: %v", diags)
		}
		if !model.PresharedKey.IsNull() {
			t.Errorf(
				"preshared_key = %v, want null with preshared_key_wo in use",
				model.PresharedKey,
			)
		}
	})

	t.Run("read mirrors the controller key into a managed preshared_key", func(t *testing.T) {
		model := base()
		model.PresharedKey = types.StringValue("old-value")
		psk := "from-controller"
		api := &unifi.WireGuardPeer{
			ID:           "p1",
			Name:         "laptop",
			InterfaceIP:  "10.8.0.7",
			PublicKey:    "pub",
			PresharedKey: &psk,
		}
		if diags := r.peerToModel(ctx, api, model, "default"); diags.HasError() {
			t.Fatalf("peerToModel: %v", diags)
		}
		if model.PresharedKey.ValueString() != "from-controller" {
			t.Errorf("preshared_key = %v, want from-controller", model.PresharedKey)
		}

		// A managed peer whose key was removed on the controller reads back
		// null, not "".
		model2 := base()
		model2.PresharedKey = types.StringValue("old-value")
		if diags := r.peerToModel(ctx, &unifi.WireGuardPeer{
			ID: "p2", Name: "n", InterfaceIP: "10.8.0.8", PublicKey: "pub2",
		}, model2, "default"); diags.HasError() {
			t.Fatalf("peerToModel: %v", diags)
		}
		if !model2.PresharedKey.IsNull() {
			t.Errorf("preshared_key = %v, want null", model2.PresharedKey)
		}
	})

	t.Run("a zero-value model, as the list resource builds it, stays null", func(t *testing.T) {
		var model wireguardPeerResourceModel
		psk := "set-in-the-ui"
		api := &unifi.WireGuardPeer{
			ID:           "p1",
			Name:         "laptop",
			InterfaceIP:  "10.8.0.7",
			PublicKey:    "pub",
			PresharedKey: &psk,
		}
		if diags := r.peerToModel(ctx, api, &model, "default"); diags.HasError() {
			t.Fatalf("peerToModel: %v", diags)
		}
		if !model.PresharedKey.IsNull() {
			t.Errorf("preshared_key = %v, want null", model.PresharedKey)
		}
	})

	t.Run("read leaves an unmanaged preshared_key null", func(t *testing.T) {
		model := base()
		psk := "set-in-the-ui"
		api := &unifi.WireGuardPeer{
			ID:           "p1",
			Name:         "laptop",
			InterfaceIP:  "10.8.0.7",
			PublicKey:    "pub",
			PresharedKey: &psk,
		}
		if diags := r.peerToModel(ctx, api, model, "default"); diags.HasError() {
			t.Fatalf("peerToModel: %v", diags)
		}
		if !model.PresharedKey.IsNull() {
			t.Errorf(
				"preshared_key = %v, want null: a key set out of band is not managed",
				model.PresharedKey,
			)
		}
	})
}

func TestNewWireguardPeerResource(t *testing.T) {
	r := NewWireguardPeerResource()
	if r == nil {
		t.Fatal("NewWireguardPeerResource() returned nil")
	}
	if _, ok := r.(fwresource.ResourceWithConfigure); !ok {
		t.Error("expected ResourceWithConfigure interface")
	}
	if _, ok := r.(fwresource.ResourceWithImportState); !ok {
		t.Error("expected ResourceWithImportState interface")
	}
	if _, ok := r.(fwresource.ResourceWithIdentity); !ok {
		t.Error("expected ResourceWithIdentity interface")
	}
}

func TestNewWireguardPeerListResource(t *testing.T) {
	r := NewWireguardPeerListResource()
	if r == nil {
		t.Fatal("NewWireguardPeerListResource() returned nil")
	}
	if _, ok := r.(fwlist.ListResourceWithConfigure); !ok {
		t.Error("expected fwlist.ListResourceWithConfigure interface")
	}
}

func Test_wireguardPeerResource_Metadata(t *testing.T) {
	for _, tt := range []struct{ p, w string }{
		{"unifi", "unifi_wireguard_peer"},
		{"test", "test_wireguard_peer"},
	} {
		t.Run(tt.p, func(t *testing.T) {
			r := &wireguardPeerResource{}
			resp := &fwresource.MetadataResponse{}
			r.Metadata(
				context.Background(),
				fwresource.MetadataRequest{ProviderTypeName: tt.p},
				resp,
			)
			if resp.TypeName != tt.w {
				t.Errorf("TypeName = %q, want %q", resp.TypeName, tt.w)
			}
		})
	}
}

func Test_wireguardPeerResource_IdentitySchema(t *testing.T) {
	r := &wireguardPeerResource{}
	resp := &fwresource.IdentitySchemaResponse{}
	r.IdentitySchema(context.Background(), fwresource.IdentitySchemaRequest{}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("IdentitySchema() returned errors: %v", resp.Diagnostics)
	}
	if len(resp.IdentitySchema.Attributes) == 0 {
		t.Error("IdentitySchema() returned no attributes")
	}
	if _, ok := resp.IdentitySchema.Attributes["id"]; !ok {
		t.Error("IdentitySchema() missing 'id' attribute")
	}
}

func Test_wireguardPeerResource_Schema(t *testing.T) {
	r := &wireguardPeerResource{}
	resp := &fwresource.SchemaResponse{}
	r.Schema(context.Background(), fwresource.SchemaRequest{}, resp)
	if resp.Diagnostics.HasError() {
		t.Errorf("Schema() returned errors: %v", resp.Diagnostics)
	}
	for _, key := range []string{"id", "site", "network_id", "name", "interface_ip", "public_key", "allowed_ips", "timeouts"} {
		if _, ok := resp.Schema.Attributes[key]; !ok {
			t.Errorf("Schema() missing attribute %q", key)
		}
	}
}

func Test_wireguardPeerResource_Configure(t *testing.T) {
	for _, tt := range []struct {
		name string
		data any
		err  bool
	}{
		{"nil", nil, false},
		{"wrong", "wrong", true},
		{"ok", &Client{}, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := &wireguardPeerResource{}
			resp := &fwresource.ConfigureResponse{}
			r.Configure(
				context.Background(),
				fwresource.ConfigureRequest{ProviderData: tt.data},
				resp,
			)
			if tt.err && !resp.Diagnostics.HasError() {
				t.Error("expected error in diagnostics")
			}
			if !tt.err && resp.Diagnostics.HasError() {
				t.Errorf("unexpected error: %v", resp.Diagnostics)
			}
		})
	}
}

func Test_wireguardPeerResource_modelToPeer(t *testing.T) {
	ctx := context.Background()
	r := &wireguardPeerResource{}

	t.Run("maps all fields", func(t *testing.T) {
		allowedIPs, _ := types.ListValueFrom(
			ctx,
			types.StringType,
			[]string{"10.0.0.0/8", "192.168.1.0/24"},
		)
		model := &wireguardPeerResourceModel{
			Name:        types.StringValue("my-peer"),
			InterfaceIP: types.StringValue("10.0.0.2"),
			PublicKey:   types.StringValue("abc123=="),
			AllowedIPs:  allowedIPs,
		}
		got, diags := r.modelToPeer(ctx, model)
		if diags.HasError() {
			t.Fatalf("modelToPeer() errors: %v", diags)
		}
		if got == nil {
			t.Fatal("modelToPeer() returned nil")
		}
		if got.Name != "my-peer" {
			t.Errorf("Name = %q, want my-peer", got.Name)
		}
		if got.InterfaceIP != "10.0.0.2" {
			t.Errorf("InterfaceIP = %q, want 10.0.0.2", got.InterfaceIP)
		}
		if got.PublicKey != "abc123==" {
			t.Errorf("PublicKey = %q, want abc123==", got.PublicKey)
		}
		if len(got.AllowedIPs) != 2 {
			t.Errorf("AllowedIPs len = %d, want 2", len(got.AllowedIPs))
		}
	})

	t.Run("null allowed_ips gives empty slice", func(t *testing.T) {
		model := &wireguardPeerResourceModel{
			Name:        types.StringValue("peer2"),
			InterfaceIP: types.StringValue("10.0.0.3"),
			PublicKey:   types.StringValue("xyz=="),
			AllowedIPs:  types.ListNull(types.StringType),
		}
		got, diags := r.modelToPeer(ctx, model)
		if diags.HasError() {
			t.Fatalf("modelToPeer() errors: %v", diags)
		}
		if got.AllowedIPs == nil {
			t.Error("AllowedIPs should be non-nil empty slice, got nil")
		}
		if len(got.AllowedIPs) != 0 {
			t.Errorf("AllowedIPs should be empty, got %v", got.AllowedIPs)
		}
	})
}

func Test_wireguardPeerResource_peerToModel(t *testing.T) {
	ctx := context.Background()
	r := &wireguardPeerResource{}

	t.Run("populates all model fields", func(t *testing.T) {
		peer := &unifi.WireGuardPeer{
			ID:          "peer-abc",
			NetworkID:   "net-xyz",
			Name:        "my-peer",
			InterfaceIP: "10.0.0.5",
			PublicKey:   "pubkey==",
			AllowedIPs:  []string{"172.16.0.0/12"},
		}
		var model wireguardPeerResourceModel
		diags := r.peerToModel(ctx, peer, &model, "default")
		if diags.HasError() {
			t.Fatalf("peerToModel() errors: %v", diags)
		}
		if model.ID.ValueString() != "peer-abc" {
			t.Errorf("ID = %q, want peer-abc", model.ID.ValueString())
		}
		if model.Site.ValueString() != "default" {
			t.Errorf("Site = %q, want default", model.Site.ValueString())
		}
		if model.NetworkID.ValueString() != "net-xyz" {
			t.Errorf("NetworkID = %q, want net-xyz", model.NetworkID.ValueString())
		}
		if model.Name.ValueString() != "my-peer" {
			t.Errorf("Name = %q, want my-peer", model.Name.ValueString())
		}
		if model.InterfaceIP.ValueString() != "10.0.0.5" {
			t.Errorf("InterfaceIP = %q, want 10.0.0.5", model.InterfaceIP.ValueString())
		}
		if model.PublicKey.ValueString() != "pubkey==" {
			t.Errorf("PublicKey = %q, want pubkey==", model.PublicKey.ValueString())
		}
		if len(model.AllowedIPs.Elements()) != 1 {
			t.Errorf("AllowedIPs len = %d, want 1", len(model.AllowedIPs.Elements()))
		}
	})

	t.Run("empty allowed_ips becomes empty list", func(t *testing.T) {
		peer := &unifi.WireGuardPeer{
			ID:          "peer-empty",
			NetworkID:   "net-1",
			Name:        "p",
			InterfaceIP: "10.0.0.1",
			PublicKey:   "k==",
			AllowedIPs:  []string{},
		}
		var model wireguardPeerResourceModel
		diags := r.peerToModel(ctx, peer, &model, "site1")
		if diags.HasError() {
			t.Fatalf("peerToModel() errors: %v", diags)
		}
		if model.AllowedIPs.IsNull() {
			t.Error("AllowedIPs should not be null for empty slice")
		}
		if len(model.AllowedIPs.Elements()) != 0 {
			t.Errorf(
				"AllowedIPs should be empty, got %d elements",
				len(model.AllowedIPs.Elements()),
			)
		}
	})
}

func Test_wireguardPeerResource_ListResourceConfigSchema(t *testing.T) {
	r := &wireguardPeerResource{}
	resp := &fwlist.ListResourceSchemaResponse{}
	r.ListResourceConfigSchema(context.Background(), fwlist.ListResourceSchemaRequest{}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("ListResourceConfigSchema() returned errors: %v", resp.Diagnostics)
	}
	if _, ok := resp.Schema.Attributes["site"]; !ok {
		t.Error("ListResourceConfigSchema() missing 'site' attribute")
	}
	if _, ok := resp.Schema.Attributes["network_id"]; !ok {
		t.Error("ListResourceConfigSchema() missing 'network_id' attribute")
	}
}

// lazyStringVariable implements config.Variable by reading a *string at JSON
// marshal time. The testing framework marshals ConfigVariables when each step
// runs, so this lets a query step reference a value captured by an earlier
// step (e.g. a resource ID) that is not yet known when the steps are built.
type lazyStringVariable struct {
	value *string
}

func (v lazyStringVariable) MarshalJSON() ([]byte, error) {
	return json.Marshal(*v.value)
}

func TestAccWireguardPeerList_basic(t *testing.T) {
	var serverID string
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { preCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		TerraformVersionChecks: []tfversion.TerraformVersionCheck{
			tfversion.SkipBelow(tfversion.Version1_14_0),
		},
		Steps: []resource.TestStep{
			{
				Config: testAccWireguardPeerConfig_basic(),
				Check:  testAccCaptureResourceID("unifi_vpn_server.test", &serverID),
			},
			{
				// Query steps only honor the inline Config (Raw) field;
				// ConfigFile/ConfigDirectory are ignored by the query runner.
				// The network_id is injected via an auto-loaded tfvars file so
				// the value captured in the previous step can be referenced.
				Query: true,
				Config: `
provider "unifi" {}

variable "network_id" {
  type = string
}

list "unifi_wireguard_peer" "test" {
  provider = unifi
  config {
    network_id = var.network_id
    filter {
      name  = "name"
      value = "tfacc-wg-peer"
    }
  }
}
`,
				ConfigVariables: config.Variables{
					"network_id": lazyStringVariable{value: &serverID},
				},
				QueryResultChecks: []querycheck.QueryResultCheck{
					querycheck.ExpectLengthAtLeast("unifi_wireguard_peer.test", 1),
				},
			},
		},
	})
}

// TestWireguardPeerIPv6 covers interface_ipv6, the peer's address in a
// server's subnet_ipv6, as the controller returns it for a peer of a server
// created with "IPv6 Gateway/Subnet" (Network 10.x).
func TestWireguardPeerIPv6(t *testing.T) {
	r := &wireguardPeerResource{}
	ctx := context.Background()

	model := &wireguardPeerResourceModel{
		Name:           types.StringValue("laptop"),
		InterfaceIP:    types.StringValue("10.8.0.7"),
		InterfaceIPv6:  types.StringValue("fd00:db8::7"),
		PublicKey:      types.StringValue("pub"),
		AllowedIPs:     types.ListNull(types.StringType),
		PresharedKey:   types.StringNull(),
		PresharedKeyWO: types.StringNull(),
	}
	peer, diags := r.modelToPeer(ctx, model)
	if diags.HasError() {
		t.Fatalf("modelToPeer: %v", diags)
	}
	if peer.InterfaceIPv6 == nil || *peer.InterfaceIPv6 != "fd00:db8::7" {
		t.Errorf("InterfaceIPv6 = %v, want fd00:db8::7", peer.InterfaceIPv6)
	}

	model.InterfaceIPv6 = types.StringNull()
	peer, diags = r.modelToPeer(ctx, model)
	if diags.HasError() {
		t.Fatalf("modelToPeer: %v", diags)
	}
	if peer.InterfaceIPv6 != nil {
		t.Errorf("InterfaceIPv6 = %q, want nil (off the wire)", *peer.InterfaceIPv6)
	}

	v6 := "fd00:db8::8"
	if diags := r.peerToModel(ctx, &unifi.WireGuardPeer{
		ID: "p1", Name: "n", InterfaceIP: "10.8.0.8", InterfaceIPv6: &v6, PublicKey: "pub",
	}, model, "default"); diags.HasError() {
		t.Fatalf("peerToModel: %v", diags)
	}
	if model.InterfaceIPv6.ValueString() != "fd00:db8::8" {
		t.Errorf("interface_ipv6 = %v, want fd00:db8::8", model.InterfaceIPv6)
	}

	if diags := r.peerToModel(ctx, &unifi.WireGuardPeer{
		ID: "p2", Name: "n", InterfaceIP: "10.8.0.9", PublicKey: "pub",
	}, model, "default"); diags.HasError() {
		t.Fatalf("peerToModel: %v", diags)
	}
	if !model.InterfaceIPv6.IsNull() {
		t.Errorf("interface_ipv6 = %v, want null", model.InterfaceIPv6)
	}
}
