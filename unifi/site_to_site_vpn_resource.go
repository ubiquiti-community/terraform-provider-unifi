package unifi

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/hashicorp/terraform-plugin-framework-nettypes/iptypes"
	"github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework-timetypes/timetypes"
	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/listvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/list"
	listschema "github.com/hashicorp/terraform-plugin-framework/list/schema"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/identityschema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/listplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/objectplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
	"github.com/ubiquiti-community/go-unifi/unifi"
	"github.com/ubiquiti-community/terraform-provider-unifi/unifi/planmodifiers"
	"github.com/ubiquiti-community/terraform-provider-unifi/unifi/util"
	"github.com/ubiquiti-community/terraform-provider-unifi/unifi/validators"
)

// Ensure provider defined types fully satisfy framework interfaces.
var (
	_ resource.Resource                     = &siteToSiteVPNResource{}
	_ resource.ResourceWithConfigValidators = &siteToSiteVPNResource{}
	_ resource.ResourceWithImportState      = &siteToSiteVPNResource{}
	_ resource.ResourceWithIdentity         = &siteToSiteVPNResource{}
	_ resource.ResourceWithUpgradeState     = &siteToSiteVPNResource{}
)

// Ensure provider defined types fully satisfy list interfaces.
var (
	_ list.ListResource              = &siteToSiteVPNResource{}
	_ list.ListResourceWithConfigure = &siteToSiteVPNResource{}
)

func NewSiteToSiteVPNResource() resource.Resource {
	return &siteToSiteVPNResource{}
}

func NewSiteToSiteVPNListResource() list.ListResource {
	return &siteToSiteVPNResource{}
}

// siteToSiteVPNResource defines the resource implementation.
type siteToSiteVPNResource struct {
	client *Client
}

// siteToSiteVPNResourceModel describes the resource data model. It wraps a
// purpose="site-vpn", vpn_type="ipsec-vpn" network — the UniFi manual
// site-to-site IPsec VPN.
type siteToSiteVPNResourceModel struct {
	ID        types.String `tfsdk:"id"`
	Site      types.String `tfsdk:"site"`
	Name      types.String `tfsdk:"name"`
	Enabled   types.Bool   `tfsdk:"enabled"`
	Interface types.String `tfsdk:"interface"`
	// The controller stores whatever the UI accepted here, including a
	// dynamic-DNS hostname, so this cannot be an IPv4-only type: a hostname
	// peer failed to even refresh (#484).
	PeerIP types.String `tfsdk:"peer_ip"`

	// IKE peer-authentication identifiers.
	LocalIdentifier                types.String        `tfsdk:"local_identifier"`
	LocalIdentifierEnabled         types.Bool          `tfsdk:"local_identifier_enabled"`
	RemoteIdentifier               types.String        `tfsdk:"remote_identifier"`
	RemoteIdentifierEnabled        types.Bool          `tfsdk:"remote_identifier_enabled"`
	LocalIP                        iptypes.IPv4Address `tfsdk:"local_ip"`
	TunnelIP                       types.String        `tfsdk:"tunnel_ip"`
	TunnelIPEnabled                types.Bool          `tfsdk:"tunnel_ip_enabled"`
	KeyExchange                    types.String        `tfsdk:"key_exchange"`
	PreSharedKey                   types.String        `tfsdk:"pre_shared_key"`
	PreSharedKeyWO                 types.String        `tfsdk:"pre_shared_key_wo"`
	RemoteSubnets                  types.List          `tfsdk:"remote_subnets"`
	LocalSubnetsMode               types.String        `tfsdk:"local_subnets_mode"`
	LocalNetworkIDs                types.List          `tfsdk:"local_network_ids"`
	LocalSubnets                   types.List          `tfsdk:"local_subnets"`
	Profile                        types.String        `tfsdk:"profile"`
	IKE                            types.Object        `tfsdk:"ike"`
	ESP                            types.Object        `tfsdk:"esp"`
	PFS                            types.Bool          `tfsdk:"pfs"`
	DynamicRouting                 types.Bool          `tfsdk:"dynamic_routing"`
	RouteDistance                  types.Int64         `tfsdk:"route_distance"`
	Timeouts                       timeouts.Value      `tfsdk:"timeouts"`
	RemoteVPNDynamicSubnetsEnabled types.Bool          `tfsdk:"remote_vpn_dynamic_subnets_enabled"`
}

// siteToSiteVPNProposalModel is the shape shared by the `ike` (phase 1) and
// `esp` (phase 2) nested objects.
type siteToSiteVPNProposalModel struct {
	Encryption types.String         `tfsdk:"encryption"`
	Hash       types.String         `tfsdk:"hash"`
	DhGroup    types.Int64          `tfsdk:"dh_group"`
	Lifetime   timetypes.GoDuration `tfsdk:"lifetime"`
}

func siteToSiteVPNProposalAttrTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"encryption": types.StringType,
		"hash":       types.StringType,
		"dh_group":   types.Int64Type,
		"lifetime":   timetypes.GoDurationType{},
	}
}

// siteToSiteVPNProposalToFramework builds an `ike`/`esp` object from the API
// fields, mapping nil/empty to null leaves exactly as the flat attributes did.
func siteToSiteVPNProposalToFramework(
	ctx context.Context,
	encryption, hash *string,
	dhGroup, lifetime *int64,
) (types.Object, diag.Diagnostics) {
	return types.ObjectValueFrom(ctx, siteToSiteVPNProposalAttrTypes(), siteToSiteVPNProposalModel{
		Encryption: stringPtrOrNull(encryption),
		Hash:       stringPtrOrNull(hash),
		DhGroup:    types.Int64PointerValue(dhGroup),
		Lifetime:   util.DurationPtrValue(lifetime, time.Second),
	})
}

// siteToSiteVPNProposalSchema builds the `ike` / `esp` nested attribute. Both
// phases share one shape (encryption, hash, dh_group, lifetime) and only
// differ in their descriptions. Every leaf is Optional+Computed with
// UseStateForUnknown, so the object carries the same plan modifier: omitting
// the whole block keeps the controller's values, as the flat attributes did.
func siteToSiteVPNProposalSchema(
	phase, dhGroupNote, lifetimeExample string,
) schema.SingleNestedAttribute {
	cipherValues := []string{"aes128", "aes192", "aes256", "3des"}
	hashValues := []string{"sha1", "md5", "sha256", "sha384", "sha512"}

	return schema.SingleNestedAttribute{
		MarkdownDescription: phase + " proposal. Only used when `profile = customized`.",
		Optional:            true,
		Computed:            true,
		PlanModifiers:       []planmodifier.Object{objectplanmodifier.UseStateForUnknown()},
		Attributes: map[string]schema.Attribute{
			"encryption": schema.StringAttribute{
				MarkdownDescription: phase + " encryption. Only used when `profile = customized`.",
				Optional:            true,
				Computed:            true,
				Validators:          []validator.String{stringvalidator.OneOf(cipherValues...)},
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"hash": schema.StringAttribute{
				MarkdownDescription: phase + " hash. Only used when `profile = customized`.",
				Optional:            true,
				Computed:            true,
				Validators:          []validator.String{stringvalidator.OneOf(hashValues...)},
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"dh_group": schema.Int64Attribute{
				MarkdownDescription: phase + " Diffie-Hellman group" + dhGroupNote +
					". Only used when `profile = customized`.",
				Optional:      true,
				Computed:      true,
				PlanModifiers: []planmodifier.Int64{int64planmodifier.UseStateForUnknown()},
			},
			"lifetime": schema.StringAttribute{
				MarkdownDescription: phase + " security-association lifetime, as a Go " +
					"duration string (e.g. " + lifetimeExample + "). Must be a whole number " +
					"of seconds between `30s` and `86400s` (24h).",
				CustomType: timetypes.GoDurationType{},
				Optional:   true,
				Computed:   true,
				Validators: []validator.String{
					validators.GoDurationBetween(30*time.Second, 86400*time.Second),
					validators.GoDurationMultipleOf(time.Second),
				},
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
		},
	}
}

// siteToSiteVPNIdentityModel describes the resource identity data model.
type siteToSiteVPNIdentityModel struct {
	ID   types.String `tfsdk:"id"`
	Site types.String `tfsdk:"site"`
}

// siteToSiteVPNListConfigModel describes the list configuration model.
type siteToSiteVPNListConfigModel struct {
	Site   types.String `tfsdk:"site"`
	Filter types.List   `tfsdk:"filter"`
}

// siteToSiteVPNListFilterModel represents a single name/value filter entry.
type siteToSiteVPNListFilterModel struct {
	Name  types.String `tfsdk:"name"`
	Value types.String `tfsdk:"value"`
}

func (r *siteToSiteVPNResource) Metadata(
	ctx context.Context,
	req resource.MetadataRequest,
	resp *resource.MetadataResponse,
) {
	resp.TypeName = req.ProviderTypeName + "_site_to_site_vpn"
}

// IdentitySchema implements [resource.ResourceWithIdentity].
func (r *siteToSiteVPNResource) IdentitySchema(
	_ context.Context,
	_ resource.IdentitySchemaRequest,
	resp *resource.IdentitySchemaResponse,
) {
	resp.IdentitySchema = identityschema.Schema{
		Version: 2,
		// The optional "site" attribute defaults to the provider site on
		// import. Identities stored by older provider versions ({id} only)
		// are version 0 and go through siteIdentityUpgraders, which fills
		// site from the provider's configured site.
		Attributes: map[string]identityschema.Attribute{
			"id": identityschema.StringAttribute{
				RequiredForImport: true,
			},
			"site": identityschema.StringAttribute{
				OptionalForImport: true,
			},
		},
	}
}

// UpgradeIdentity implements [resource.ResourceWithUpgradeIdentity]. See
// siteIdentityUpgraders.
func (r *siteToSiteVPNResource) UpgradeIdentity(
	_ context.Context,
) map[int64]resource.IdentityUpgrader {
	return siteIdentityUpgraders(func() *Client { return r.client })
}

func (r *siteToSiteVPNResource) Schema(
	ctx context.Context,
	req resource.SchemaRequest,
	resp *resource.SchemaResponse,
) {
	resp.Schema = schema.Schema{
		// v1: ike_lifetime/esp_lifetime changed from Int64 (seconds) to GoDuration.
		// v2: the flat ike_*/esp_* attributes moved into the nested `ike`/`esp`
		//     objects. See UpgradeState.
		Version: 2,
		MarkdownDescription: "Manages a manual site-to-site IPsec VPN (the UniFi " +
			"`Settings → VPN → Site-to-Site` network, `purpose = site-vpn`, " +
			"`vpn_type = ipsec-vpn`). The advanced `ike`/`esp` proposal objects only " +
			"apply when `profile = customized`.",

		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				MarkdownDescription: "The ID of the site-to-site VPN network.",
				Computed:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"site": schema.StringAttribute{
				MarkdownDescription: "The name of the site to associate the VPN with.",
				Optional:            true,
				Computed:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"name": schema.StringAttribute{
				MarkdownDescription: "The name of the site-to-site VPN.",
				Required:            true,
			},
			"enabled": schema.BoolAttribute{
				MarkdownDescription: "Whether the tunnel is enabled. A new tunnel is created " +
					"enabled; an existing one keeps the controller's value when this is not " +
					"set, so adopting a disabled tunnel does not re-enable it (#544).",
				Optional: true,
				Computed: true,
				PlanModifiers: []planmodifier.Bool{
					planmodifiers.BoolDefaultOnCreate(true),
				},
			},
			"interface": schema.StringAttribute{
				MarkdownDescription: "The local WAN interface the tunnel binds to: `wan`, or " +
					"`wan2` through `wan9`. Defaults to `wan` for a new tunnel; an existing tunnel keeps the " +
					"controller's value when this is not set, so adopting a tunnel on `wan2` " +
					"does not move it (#544).",
				Optional: true,
				Computed: true,
				PlanModifiers: []planmodifier.String{
					planmodifiers.StringDefaultOnCreateKeepNull("wan"),
				},
				Validators: []validator.String{
					validators.WANInterface(),
				},
			},
			"peer_ip": schema.StringAttribute{
				MarkdownDescription: "The public IP address **or hostname** of the remote " +
					"VPN gateway (peer). The controller accepts and stores a hostname, " +
					"which is how a peer behind dynamic DNS is configured.",
				Required: true,
				Validators: []validator.String{
					stringvalidator.Any(
						validators.IPv4Validator(),
						validators.DomainNameValidator(),
					),
				},
			},
			"local_identifier": schema.StringAttribute{
				MarkdownDescription: "IKE local identifier used for peer authentication " +
					"(the UI's \"Local Identifier\"). Setting it also enables identifier " +
					"authentication; left unset, the attribute is not written and " +
					"whatever the controller holds is preserved.",
				Optional: true,
				Computed: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"local_identifier_enabled": schema.BoolAttribute{
				MarkdownDescription: "Whether the local identifier is used for " +
					"authentication. Set automatically when `local_identifier` is " +
					"configured; declare it explicitly to enable identifier " +
					"authentication without pinning a value.",
				Optional: true,
				Computed: true,
				PlanModifiers: []planmodifier.Bool{
					boolplanmodifier.UseStateForUnknown(),
				},
			},
			"remote_identifier": schema.StringAttribute{
				MarkdownDescription: "IKE remote identifier used for peer authentication " +
					"(the UI's \"Remote Identifier\"). See `local_identifier`.",
				Optional: true,
				Computed: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"remote_identifier_enabled": schema.BoolAttribute{
				MarkdownDescription: "Whether the remote identifier is used for " +
					"authentication. See `local_identifier_enabled`.",
				Optional: true,
				Computed: true,
				PlanModifiers: []planmodifier.Bool{
					boolplanmodifier.UseStateForUnknown(),
				},
			},
			"local_ip": schema.StringAttribute{
				MarkdownDescription: "The local IP used for the tunnel. Defaults to the WAN address when omitted.",
				CustomType:          iptypes.IPv4AddressType{},
				Optional:            true,
				Computed:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"tunnel_ip": schema.StringAttribute{
				MarkdownDescription: "The tunnel IP used for the IPsec connection, in CIDR " +
					"notation (e.g. `169.254.0.1/30`). Removing it from the configuration " +
					"keeps the controller's value (the API cannot clear it); set " +
					"`tunnel_ip_enabled = false` to stop using it.",
				Optional: true,
				Computed: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
				Validators: []validator.String{
					stringvalidator.All(
						validators.CIDRValidator(),
					),
				},
			},
			"tunnel_ip_enabled": schema.BoolAttribute{
				MarkdownDescription: "Whether the tunnel IP is used. " +
					"Set automatically when `tunnel_ip` is " +
					"configured; declare it explicitly to enable the tunnel IP " +
					"without pinning a value, or set it to `false` to disable it.",
				Optional: true,
				Computed: true,
				PlanModifiers: []planmodifier.Bool{
					boolplanmodifier.UseStateForUnknown(),
					tunnelIPEnabledPlanModifier{},
				},
			},
			"key_exchange": schema.StringAttribute{
				MarkdownDescription: "IKE key-exchange version. One of `ikev1` or `ikev2`. " +
					"Defaults to `ikev2` for a new tunnel; an existing tunnel keeps the " +
					"controller's value when this is not set, so adopting an IKEv1 tunnel " +
					"does not switch it to IKEv2 and break it (#544).",
				Optional: true,
				Computed: true,
				PlanModifiers: []planmodifier.String{
					planmodifiers.StringDefaultOnCreateKeepNull("ikev2"),
				},
				Validators: []validator.String{
					stringvalidator.OneOf("ikev1", "ikev2"),
				},
			},
			"pre_shared_key": schema.StringAttribute{
				MarkdownDescription: "The IPsec pre-shared key. Stored in state — use " +
					"`pre_shared_key_wo` to avoid persisting the secret.",
				Optional:  true,
				Sensitive: true,
			},
			"pre_shared_key_wo": schema.StringAttribute{
				MarkdownDescription: "Write-only equivalent of `pre_shared_key` (Terraform 1.11+). " +
					"Used at apply time but never written to state, so it can be sourced from " +
					"an ephemeral resource (e.g. a Vault secret). Mutually exclusive with " +
					"`pre_shared_key`.",
				Optional:  true,
				Sensitive: true,
				WriteOnly: true,
				Validators: []validator.String{
					stringvalidator.ConflictsWith(path.MatchRoot("pre_shared_key")),
				},
			},
			"remote_subnets": schema.ListAttribute{
				MarkdownDescription: "The remote site's subnets reachable through the tunnel (CIDR). " +
					"May be empty when dynamic routing is enabled.",
				ElementType: types.StringType,
				Required:    true,
				Validators: []validator.List{
					listvalidator.ValueStringsAre(validators.CIDRValidator()),
				},
			},
			"local_subnets_mode": schema.StringAttribute{
				MarkdownDescription: "Which of this site's subnets are reachable through the " +
					"tunnel (the UI's \"Local Networks\" choice): `all` (every network), " +
					"`selected_networks` (the networks in `local_network_ids`) or `custom` " +
					"(the CIDRs in `local_subnets`). Defaults to `all` for a new tunnel; an " +
					"existing tunnel keeps the controller's value when this is not set, so " +
					"adopting a tunnel limited to selected networks does not widen it.",
				Optional: true,
				Computed: true,
				PlanModifiers: []planmodifier.String{
					planmodifiers.StringDefaultOnCreateKeepNull("all"),
				},
				Validators: []validator.String{
					stringvalidator.OneOf("all", "selected_networks", "custom"),
				},
			},
			"local_network_ids": schema.ListAttribute{
				MarkdownDescription: "IDs of the local networks reachable through the tunnel. " +
					"Used when `local_subnets_mode` is `selected_networks`, and required " +
					"then. The controller cannot clear the list, so removing it from the " +
					"configuration keeps the controller's value; switch `local_subnets_mode` " +
					"instead.",
				ElementType: types.StringType,
				Optional:    true,
				Computed:    true,
				PlanModifiers: []planmodifier.List{
					listplanmodifier.UseStateForUnknown(),
				},
			},
			"local_subnets": schema.ListAttribute{
				MarkdownDescription: "CIDRs of this site reachable through the tunnel. Used " +
					"when `local_subnets_mode` is `custom`, and required then. The " +
					"controller cannot clear the list, so removing it from the configuration " +
					"keeps the controller's value; switch `local_subnets_mode` instead.",
				ElementType: types.StringType,
				Optional:    true,
				Computed:    true,
				Validators: []validator.List{
					listvalidator.ValueStringsAre(validators.CIDRValidator()),
				},
				PlanModifiers: []planmodifier.List{
					listplanmodifier.UseStateForUnknown(),
				},
			},
			"profile": schema.StringAttribute{
				MarkdownDescription: "IPsec profile. One of `customized`, `azure_dynamic`, or " +
					"`azure_static`. Set to `customized` to tune the `ike`/`esp` objects; " +
					"the controller may derive the ESP values from the IKE ones.",
				Optional: true,
				Computed: true,
				Validators: []validator.String{
					stringvalidator.OneOf("customized", "azure_dynamic", "azure_static"),
				},
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"ike": siteToSiteVPNProposalSchema("IKE (phase 1)", "", "`8h`, `28800s`"),
			"esp": siteToSiteVPNProposalSchema("ESP (phase 2)", " (PFS)", "`1h`, `3600s`"),
			"pfs": schema.BoolAttribute{
				MarkdownDescription: "Whether Perfect Forward Secrecy is enabled.",
				Optional:            true,
				Computed:            true,
				PlanModifiers:       []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()},
			},
			"dynamic_routing": schema.BoolAttribute{
				MarkdownDescription: "Whether IPsec dynamic routing is enabled.",
				Optional:            true,
				Computed:            true,
				PlanModifiers:       []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()},
			},
			"route_distance": schema.Int64Attribute{
				MarkdownDescription: "The route distance (administrative metric) for tunnel routes (1-255).",
				Optional:            true,
				Computed:            true,
				Validators:          []validator.Int64{int64validator.Between(1, 255)},
				PlanModifiers:       []planmodifier.Int64{int64planmodifier.UseStateForUnknown()},
			},
			"timeouts": timeouts.Attributes(
				ctx,
				timeouts.Opts{Create: true, Read: true, Update: true, Delete: true},
			),
			"remote_vpn_dynamic_subnets_enabled": schema.BoolAttribute{
				MarkdownDescription: "Whether the tunnel advertises dynamically learned " +
					"subnets. It can be enabled manually, but it is forced on (and cannot " +
					"be disabled) when `dynamic_routing` is enabled and `remote_subnets` " +
					"is empty, since the tunnel then relies entirely on learned routes. " +
					"When omitted (and not forced on), the current value is kept.",
				Optional:   true,
				Computed:   true,
				Validators: []validator.Bool{dynamicSubnetsValidator{}},
				PlanModifiers: []planmodifier.Bool{
					dynamicSubnetsPlanModifier{},
				},
			},
		},
	}
}

// UpgradeState migrates prior site-to-site VPN state to the current schema
// version.
//
//	v0 -> current: ike_lifetime/esp_lifetime changed from integer seconds to
//	    GoDuration strings.
//	v1 -> current: the flat ike_* and esp_* attributes moved into the nested
//	    `ike` and `esp` objects (see nestSiteToSiteVPNState).
//
// The duration rewrite runs on the flat keys before nesting, so both
// upgraders share one rewrite pipeline.
func (r *siteToSiteVPNResource) UpgradeState(
	ctx context.Context,
) map[int64]resource.StateUpgrader {
	var schemaResp resource.SchemaResponse
	r.Schema(ctx, resource.SchemaRequest{}, &schemaResp)
	schemaType := schemaResp.Schema.Type().TerraformType(ctx)

	upgrader := func(rewrite func(state map[string]any)) resource.StateUpgrader {
		return resource.StateUpgrader{
			StateUpgrader: func(
				ctx context.Context,
				req resource.UpgradeStateRequest,
				resp *resource.UpgradeStateResponse,
			) {
				if req.RawState == nil {
					return
				}
				dv, err := util.UpgradeRawState(
					schemaType,
					req.RawState.JSON,
					func(state map[string]any) {
						rewrite(state)
						nestSiteToSiteVPNState(state)
					},
				)
				if err != nil {
					resp.Diagnostics.AddError(
						"Failed to upgrade site-to-site VPN state",
						err.Error(),
					)
					return
				}
				resp.DynamicValue = dv
			},
		}
	}

	return map[int64]resource.StateUpgrader{
		0: upgrader(func(state map[string]any) {
			util.SetDurationField(state, "ike_lifetime", time.Second)
			util.SetDurationField(state, "esp_lifetime", time.Second)
		}),
		1: upgrader(func(map[string]any) {}),
	}
}

// nestSiteToSiteVPNState rewrites flat v0/v1 state into the nested `ike` and
// `esp` objects introduced in schema v2. Absent keys are skipped, so it is
// safe to run on state from any earlier version.
func nestSiteToSiteVPNState(state map[string]any) {
	util.NestFields(state, "ike", map[string]string{
		"ike_encryption": "encryption",
		"ike_hash":       "hash",
		"ike_dh_group":   "dh_group",
		"ike_lifetime":   "lifetime",
	})
	util.NestFields(state, "esp", map[string]string{
		"esp_encryption": "encryption",
		"esp_hash":       "hash",
		"esp_dh_group":   "dh_group",
		"esp_lifetime":   "lifetime",
	})
}

func (r *siteToSiteVPNResource) ConfigValidators(
	_ context.Context,
) []resource.ConfigValidator {
	return []resource.ConfigValidator{
		&siteToSiteVPNRemoteSubnetsValidator{},
		&siteToSiteVPNLocalSubnetsValidator{},
	}
}

// siteToSiteVPNRemoteSubnetsValidator allows dynamic-routing tunnels to rely
// entirely on learned routes while retaining the static-tunnel safeguard.
type siteToSiteVPNRemoteSubnetsValidator struct{}

func (v *siteToSiteVPNRemoteSubnetsValidator) Description(_ context.Context) string {
	return "remote_subnets must contain at least one CIDR unless dynamic routing is enabled"
}

func (v *siteToSiteVPNRemoteSubnetsValidator) MarkdownDescription(
	_ context.Context,
) string {
	return "`remote_subnets` must contain at least one CIDR unless `dynamic_routing` is enabled"
}

func (v *siteToSiteVPNRemoteSubnetsValidator) ValidateResource(
	ctx context.Context,
	req resource.ValidateConfigRequest,
	resp *resource.ValidateConfigResponse,
) {
	var dynamicRouting types.Bool
	var remoteSubnets types.List

	resp.Diagnostics.Append(
		req.Config.GetAttribute(ctx, path.Root("dynamic_routing"), &dynamicRouting)...,
	)
	resp.Diagnostics.Append(
		req.Config.GetAttribute(ctx, path.Root("remote_subnets"), &remoteSubnets)...,
	)
	if resp.Diagnostics.HasError() {
		return
	}

	if siteToSiteVPNRemoteSubnetsValid(dynamicRouting, remoteSubnets) {
		return
	}

	resp.Diagnostics.AddAttributeError(
		path.Root("remote_subnets"),
		"Empty Remote Subnets",
		"remote_subnets must contain at least one CIDR unless dynamic_routing is enabled.",
	)
}

// siteToSiteVPNLocalSubnetsValidator requires the list that the chosen
// local_subnets_mode reads, and rejects a list the mode would ignore.
type siteToSiteVPNLocalSubnetsValidator struct{}

func (v *siteToSiteVPNLocalSubnetsValidator) Description(_ context.Context) string {
	return "local_network_ids and local_subnets must match local_subnets_mode"
}

func (v *siteToSiteVPNLocalSubnetsValidator) MarkdownDescription(
	_ context.Context,
) string {
	return "`local_network_ids` and `local_subnets` must match `local_subnets_mode`"
}

func (v *siteToSiteVPNLocalSubnetsValidator) ValidateResource(
	ctx context.Context,
	req resource.ValidateConfigRequest,
	resp *resource.ValidateConfigResponse,
) {
	var mode types.String
	var networkIDs, subnets types.List

	resp.Diagnostics.Append(
		req.Config.GetAttribute(ctx, path.Root("local_subnets_mode"), &mode)...,
	)
	resp.Diagnostics.Append(
		req.Config.GetAttribute(ctx, path.Root("local_network_ids"), &networkIDs)...,
	)
	resp.Diagnostics.Append(
		req.Config.GetAttribute(ctx, path.Root("local_subnets"), &subnets)...,
	)
	if resp.Diagnostics.HasError() {
		return
	}

	if mode.IsUnknown() {
		return
	}
	switch mode.ValueString() {
	case "selected_networks":
		if networkIDs.IsNull() {
			resp.Diagnostics.AddAttributeError(
				path.Root("local_network_ids"),
				"Missing Local Network IDs",
				"local_network_ids is required when local_subnets_mode is \"selected_networks\".",
			)
		}
	case "custom":
		if subnets.IsNull() {
			resp.Diagnostics.AddAttributeError(
				path.Root("local_subnets"),
				"Missing Local Subnets",
				"local_subnets is required when local_subnets_mode is \"custom\".",
			)
		}
	case "all":
		if !networkIDs.IsNull() {
			resp.Diagnostics.AddAttributeError(
				path.Root("local_network_ids"),
				"Unused Local Network IDs",
				"local_network_ids is ignored when local_subnets_mode is \"all\".",
			)
		}
		if !subnets.IsNull() {
			resp.Diagnostics.AddAttributeError(
				path.Root("local_subnets"),
				"Unused Local Subnets",
				"local_subnets is ignored when local_subnets_mode is \"all\".",
			)
		}
	}
}

func siteToSiteVPNRemoteSubnetsValid(
	dynamicRouting types.Bool,
	remoteSubnets types.List,
) bool {
	if remoteSubnets.IsNull() || remoteSubnets.IsUnknown() || len(remoteSubnets.Elements()) > 0 {
		return true
	}
	if dynamicRouting.IsUnknown() {
		return true
	}
	return !dynamicRouting.IsNull() && dynamicRouting.ValueBool()
}

// dynamicSubnetsValidator mirrors remoteVPNDynamicSubnetsEnabled: the flag is
// forced on when dynamic routing is enabled with no static remote_subnets, so
// rejecting an explicit false there surfaces the conflict as a config error
// rather than silently overriding it.
type dynamicSubnetsValidator struct{}

func (v dynamicSubnetsValidator) Description(_ context.Context) string {
	return "cannot be false when dynamic routing is enabled with no remote_subnets"
}

func (v dynamicSubnetsValidator) MarkdownDescription(_ context.Context) string {
	return "cannot be `false` when `dynamic_routing` is enabled and `remote_subnets` is empty"
}

func (v dynamicSubnetsValidator) ValidateBool(
	ctx context.Context,
	req validator.BoolRequest,
	resp *validator.BoolResponse,
) {
	var dynamicRouting types.Bool
	var remoteSubnets types.List

	resp.Diagnostics.Append(
		req.Config.GetAttribute(ctx, path.Root("dynamic_routing"), &dynamicRouting)...,
	)
	resp.Diagnostics.Append(
		req.Config.GetAttribute(ctx, path.Root("remote_subnets"), &remoteSubnets)...,
	)
	if resp.Diagnostics.HasError() {
		return
	}

	if siteToSiteVPNDynamicSubnetsValid(req.ConfigValue, dynamicRouting, remoteSubnets) {
		return
	}

	resp.Diagnostics.AddAttributeError(
		req.Path,
		"Dynamic Subnets Forced On",
		"remote_vpn_dynamic_subnets_enabled cannot be false when dynamic_routing is "+
			"enabled and remote_subnets is empty; the tunnel relies entirely on learned routes.",
	)
}

// siteToSiteVPNDynamicSubnetsValid reports whether the configured flag is
// compatible with the forced-on rule. Unknown inputs defer validation.
func siteToSiteVPNDynamicSubnetsValid(
	flag types.Bool,
	dynamicRouting types.Bool,
	remoteSubnets types.List,
) bool {
	if flag.IsNull() || flag.IsUnknown() || flag.ValueBool() {
		return true
	}
	if dynamicRouting.IsUnknown() || remoteSubnets.IsUnknown() {
		return true
	}
	return !remoteVPNDynamicSubnetsEnabled(flag, dynamicRouting, remoteSubnets)
}

func (r *siteToSiteVPNResource) Configure(
	ctx context.Context,
	req resource.ConfigureRequest,
	resp *resource.ConfigureResponse,
) {
	if req.ProviderData == nil {
		return
	}

	client, ok := req.ProviderData.(*Client)
	if !ok {
		resp.Diagnostics.AddError(
			"Unexpected Resource Configure Type",
			fmt.Sprintf(
				"Expected *Client, got: %T. Please report this issue to the provider developers.",
				req.ProviderData,
			),
		)
		return
	}

	r.client = client
}

func (r *siteToSiteVPNResource) Create(
	ctx context.Context,
	req resource.CreateRequest,
	resp *resource.CreateResponse,
) {
	var data siteToSiteVPNResourceModel

	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	createTimeout, timeoutDiags := data.Timeouts.Create(ctx, 20*time.Minute)
	resp.Diagnostics.Append(timeoutDiags...)
	if resp.Diagnostics.HasError() {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, createTimeout)
	defer cancel()

	network, diags := r.modelToNetwork(ctx, &data)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	usedWO := r.applyPreSharedKeyWO(ctx, req.Config, network, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	site := r.siteOrDefault(data.Site)

	created, err := r.client.CreateNetwork(ctx, site, network)
	if err != nil {
		resp.Diagnostics.AddError("Error Creating Site-to-Site VPN", err.Error())
		return
	}

	warnLocalSubnetsModeNotStored(network, created, &resp.Diagnostics)
	resp.Diagnostics.Append(r.networkToModel(ctx, created, &data, site)...)
	if usedWO {
		data.PreSharedKey = types.StringNull()
	}
	resp.Diagnostics.Append(resp.Identity.Set(ctx, siteToSiteVPNIdentityModel{
		ID:   data.ID,
		Site: data.Site,
	})...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *siteToSiteVPNResource) Read(
	ctx context.Context,
	req resource.ReadRequest,
	resp *resource.ReadResponse,
) {
	var data siteToSiteVPNResourceModel

	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	readTimeout, timeoutDiags := data.Timeouts.Read(ctx, 20*time.Minute)
	resp.Diagnostics.Append(timeoutDiags...)
	if resp.Diagnostics.HasError() {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, readTimeout)
	defer cancel()

	// Get the resource identity, tolerating null/empty identities (state
	// written by older provider versions).
	var identity siteToSiteVPNIdentityModel
	if req.Identity != nil && !req.Identity.Raw.IsFullyNull() {
		resp.Diagnostics.Append(req.Identity.Get(ctx, &identity)...)
		if resp.Diagnostics.HasError() {
			return
		}
	}

	siteAttr := data.Site
	if siteAttr.ValueString() == "" {
		siteAttr = identity.Site
	}
	site := r.siteOrDefault(siteAttr)

	// Prefer the state ID; fall back to the identity ID (the post-import
	// refresh may run from an identity-only state).
	lookupID := data.ID.ValueString()
	if lookupID == "" {
		lookupID = identity.ID.ValueString()
	}
	if lookupID == "" {
		resp.Diagnostics.AddError(
			"Invalid State",
			"Site-to-site VPN must have an ID in state or identity",
		)
		return
	}

	network, err := r.client.GetNetwork(ctx, site, lookupID)
	if err != nil {
		if _, ok := err.(*unifi.NotFoundError); ok {
			removeResourceOnRead(
				ctx,
				resp,
				siteToSiteVPNIdentityModel{ID: data.ID, Site: data.Site},
			)
			return
		}
		resp.Diagnostics.AddError(
			"Error Reading Site-to-Site VPN",
			"Could not read network "+lookupID+": "+err.Error(),
		)
		return
	}

	resp.Diagnostics.Append(r.networkToModel(ctx, network, &data, site)...)
	// Terraform rejects any modification of an existing stored identity
	// (including filling a null attribute), so pass an incoming identity
	// through unchanged and only derive one when none is stored yet.
	if resp.Identity != nil && (req.Identity == nil || req.Identity.Raw.IsFullyNull()) {
		resp.Diagnostics.Append(resp.Identity.Set(ctx, siteToSiteVPNIdentityModel{
			ID:   data.ID,
			Site: data.Site,
		})...)
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *siteToSiteVPNResource) Update(
	ctx context.Context,
	req resource.UpdateRequest,
	resp *resource.UpdateResponse,
) {
	var data siteToSiteVPNResourceModel

	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	updateTimeout, timeoutDiags := data.Timeouts.Update(ctx, 20*time.Minute)
	resp.Diagnostics.Append(timeoutDiags...)
	if resp.Diagnostics.HasError() {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, updateTimeout)
	defer cancel()

	network, diags := r.modelToNetwork(ctx, &data)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	network.ID = data.ID.ValueString()

	usedWO := r.applyPreSharedKeyWO(ctx, req.Config, network, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	site := r.siteOrDefault(data.Site)

	updated, err := r.client.UpdateNetwork(ctx, site, network)
	if err != nil {
		resp.Diagnostics.AddError("Error Updating Site-to-Site VPN", err.Error())
		return
	}

	warnLocalSubnetsModeNotStored(network, updated, &resp.Diagnostics)
	resp.Diagnostics.Append(r.networkToModel(ctx, updated, &data, site)...)
	if usedWO {
		data.PreSharedKey = types.StringNull()
	}
	// Pass an existing identity through unchanged; only derive one when
	// none is stored yet (see Read).
	if resp.Identity != nil && (req.Identity == nil || req.Identity.Raw.IsFullyNull()) {
		resp.Diagnostics.Append(resp.Identity.Set(ctx, siteToSiteVPNIdentityModel{
			ID:   data.ID,
			Site: data.Site,
		})...)
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *siteToSiteVPNResource) Delete(
	ctx context.Context,
	req resource.DeleteRequest,
	resp *resource.DeleteResponse,
) {
	var data siteToSiteVPNResourceModel

	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	deleteTimeout, timeoutDiags := data.Timeouts.Delete(ctx, 20*time.Minute)
	resp.Diagnostics.Append(timeoutDiags...)
	if resp.Diagnostics.HasError() {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, deleteTimeout)
	defer cancel()

	site := r.siteOrDefault(data.Site)

	err := r.client.DeleteNetwork(ctx, site, data.ID.ValueString(), data.Name.ValueString())
	if err != nil {
		if _, ok := err.(*unifi.NotFoundError); ok {
			return
		}
		resp.Diagnostics.AddError("Error Deleting Site-to-Site VPN", err.Error())
		return
	}
}

func (r *siteToSiteVPNResource) ImportState(
	ctx context.Context,
	req resource.ImportStateRequest,
	resp *resource.ImportStateResponse,
) {
	// The pre-shared key is not recovered on import (write the secret in
	// config and re-apply).

	// Identity-based import (Terraform 1.12+ import block with identity).
	if req.ID == "" {
		if req.Identity == nil {
			resp.Diagnostics.AddError(
				"Invalid Import Request",
				"Importing a site-to-site VPN requires either an import ID or a resource identity.",
			)
			return
		}
		var identity siteToSiteVPNIdentityModel
		resp.Diagnostics.Append(req.Identity.Get(ctx, &identity)...)
		if resp.Diagnostics.HasError() {
			return
		}
		if identity.ID.IsNull() || identity.ID.ValueString() == "" {
			resp.Diagnostics.AddError(
				"Invalid Import Identity",
				"The `id` identity attribute is required to import a site-to-site VPN.",
			)
			return
		}
		if identity.Site.IsNull() || identity.Site.ValueString() == "" {
			identity.Site = types.StringValue(r.client.Site)
		}
		resp.Diagnostics.Append(
			resp.State.SetAttribute(ctx, path.Root("id"), identity.ID)...)
		resp.Diagnostics.Append(
			resp.State.SetAttribute(ctx, path.Root("site"), identity.Site)...)
		resp.Diagnostics.Append(resp.Identity.Set(ctx, &identity)...)
		return
	}

	// Classic string import: "site:id" or just "id" for the default site.
	idParts := strings.Split(req.ID, ":")
	site := r.client.Site
	id := ""
	switch len(idParts) {
	case 2:
		site = idParts[0]
		id = idParts[1]
		resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("site"), site)...)
	case 1:
		id = req.ID
	default:
		resp.Diagnostics.AddError(
			"Invalid Import ID",
			"Import ID must be in format 'site:id' or 'id'",
		)
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), id)...)
	resp.Diagnostics.Append(resp.Identity.Set(ctx, siteToSiteVPNIdentityModel{
		ID:   types.StringValue(id),
		Site: types.StringValue(site),
	})...)
}

func (r *siteToSiteVPNResource) siteOrDefault(site types.String) string {
	if s := site.ValueString(); s != "" {
		return s
	}
	return r.client.Site
}

// applyPreSharedKeyWO reads the write-only pre_shared_key_wo from config and, if
// set, uses it for the API call. Returns true when the write-only key was used
// (so the caller can keep pre_shared_key null in state).
func (r *siteToSiteVPNResource) applyPreSharedKeyWO(
	ctx context.Context,
	config tfsdk.Config,
	network *unifi.Network,
	diags *diag.Diagnostics,
) bool {
	var wo types.String
	diags.Append(config.GetAttribute(ctx, path.Root("pre_shared_key_wo"), &wo)...)
	if diags.HasError() || wo.IsNull() || wo.IsUnknown() {
		return false
	}
	network.IPSecPreSharedKey = new(wo.ValueString())
	return true
}

// identifierEnabled resolves an IKE identifier's enabled flag. A declared flag
// wins; otherwise configuring the identifier itself enables it, which is what
// the UI does and spares the operator from setting both.
func identifierEnabled(flag types.Bool, identifier types.String) bool {
	if !flag.IsNull() && !flag.IsUnknown() {
		return flag.ValueBool()
	}
	return !identifier.IsNull() && !identifier.IsUnknown() && identifier.ValueString() != ""
}

// tunnelIPEnabled resolves a tunnel IP's enabled flag. A declared flag
// wins; otherwise configuring the tunnel IP itself enables it, which is what
// the UI does and spares the operator from setting both.
func tunnelIPEnabled(flag types.Bool, tunnelIP types.String) bool {
	if !flag.IsNull() && !flag.IsUnknown() {
		return flag.ValueBool()
	}
	return !tunnelIP.IsNull() && !tunnelIP.IsUnknown() && tunnelIP.ValueString() != ""
}

// remoteVPNDynamicSubnetsEnabled resolves the dynamic-subnets flag: it
// can be turned on manually, but it cannot be turned off while dynamic routing
// is on with no static remote_subnets, since the tunnel then relies entirely on
// learned routes.
func remoteVPNDynamicSubnetsEnabled(
	flag types.Bool,
	dynamicRouting types.Bool,
	remoteSubnets types.List,
) bool {
	opts := basetypes.CollectionLengthOptions{
		UnhandledNullAsZero:    true,
		UnhandledUnknownAsZero: true,
	}
	if dynamicRouting.ValueBool() && remoteSubnets.Length(opts) == 0 {
		return true
	}
	return flag.ValueBool()
}

// modelToNetwork converts the Terraform model to the go-unifi Network struct.
// The pre-shared key from config (pre_shared_key) is set here; the write-only
// variant is applied separately in Create/Update.
func (r *siteToSiteVPNResource) modelToNetwork(
	ctx context.Context,
	model *siteToSiteVPNResourceModel,
) (*unifi.Network, diag.Diagnostics) {
	var diags diag.Diagnostics

	network := &unifi.Network{
		Purpose:               unifi.PurposeSiteVPN,
		Name:                  new(model.Name.ValueString()),
		Enabled:               boolPointerIfKnown(model.Enabled),
		VPNType:               new("ipsec-vpn"),
		IPSecInterface:        optStr(model.Interface),
		IPSecPeerIP:           optStr(model.PeerIP),
		IPSecLocalIDentifier:  optStr(model.LocalIdentifier),
		IPSecRemoteIDentifier: optStr(model.RemoteIdentifier),
		IPSecLocalIDentifierEnabled: identifierEnabled(
			model.LocalIdentifierEnabled, model.LocalIdentifier,
		),
		IPSecRemoteIDentifierEnabled: identifierEnabled(
			model.RemoteIdentifierEnabled, model.RemoteIdentifier,
		),
		IPSecLocalIP:  optStr(model.LocalIP),
		IPSecTunnelIP: optStr(model.TunnelIP),
		IPSecTunnelIPEnabled: tunnelIPEnabled(
			model.TunnelIPEnabled, model.TunnelIP,
		),
		LocalVPNSubnetsMode: optStr(model.LocalSubnetsMode),
		IPSecKeyExchange:    optStr(model.KeyExchange),
		IPSecProfile:        optStr(model.Profile),
		IPSecPfs:            model.PFS.ValueBool(),
		IPSecDynamicRouting: model.DynamicRouting.ValueBool(),
		RouteDistance:       optInt64(model.RouteDistance),
		RemoteVPNDynamicSubnetsEnabled: remoteVPNDynamicSubnetsEnabled(
			model.RemoteVPNDynamicSubnetsEnabled, model.DynamicRouting, model.RemoteSubnets,
		),
	}

	// Nested proposal groups. A null/unknown group contributes nothing, exactly
	// as its flat attributes did when unset.
	if ike, ok, d := util.ObjectAs[siteToSiteVPNProposalModel](ctx, model.IKE); ok {
		network.IPSecIkeEncryption = optStr(ike.Encryption)
		network.IPSecIkeHash = optStr(ike.Hash)
		network.IPSecIkeDhGroup = optInt64(ike.DhGroup)
		network.IPSecIkeLifetime = util.DurationUnitsPtr(ike.Lifetime, time.Second)
	} else {
		diags.Append(d...)
	}
	if esp, ok, d := util.ObjectAs[siteToSiteVPNProposalModel](ctx, model.ESP); ok {
		network.IPSecEspEncryption = optStr(esp.Encryption)
		network.IPSecEspHash = optStr(esp.Hash)
		network.IPSecEspDhGroup = optInt64(esp.DhGroup)
		network.IPSecEspLifetime = util.DurationUnitsPtr(esp.Lifetime, time.Second)
	} else {
		diags.Append(d...)
	}

	if !model.PreSharedKey.IsNull() && !model.PreSharedKey.IsUnknown() {
		network.IPSecPreSharedKey = model.PreSharedKey.ValueStringPointer()
	}

	if !model.RemoteSubnets.IsNull() && !model.RemoteSubnets.IsUnknown() {
		diags.Append(model.RemoteSubnets.ElementsAs(ctx, &network.RemoteVPNSubnets, false)...)
	}

	diags.Append(optStringList(ctx, model.LocalNetworkIDs, &network.LocalVPNNetworkIDs)...)
	diags.Append(optStringList(ctx, model.LocalSubnets, &network.LocalVPNSubnets)...)

	return network, diags
}

// optStringList copies a known list attribute into dst and leaves dst nil for
// null or unknown, so the marshaler omits it.
func optStringList(ctx context.Context, l types.List, dst *[]string) diag.Diagnostics {
	if l.IsNull() || l.IsUnknown() {
		return nil
	}
	return l.ElementsAs(ctx, dst, false)
}

// networkToModel maps the API network back onto the model. It deliberately does
// not touch pre_shared_key / pre_shared_key_wo: the controller echoes the secret
// on read, so re-importing it would cause perpetual diffs for write-only users
// and pointless drift for the stored variant. The configured value is preserved.
func (r *siteToSiteVPNResource) networkToModel(
	ctx context.Context,
	network *unifi.Network,
	model *siteToSiteVPNResourceModel,
	site string,
) diag.Diagnostics {
	var diags diag.Diagnostics

	model.ID = types.StringValue(network.ID)
	model.Site = types.StringValue(site)
	if network.Name != nil {
		model.Name = types.StringValue(*network.Name)
	}
	model.Enabled = networkEnabled(network.Enabled)
	model.Interface = stringPtrOrNull(network.IPSecInterface)
	// Verbatim: the controller may hold a hostname, which an IPv4 type rejects.
	if network.IPSecPeerIP != nil && *network.IPSecPeerIP != "" {
		model.PeerIP = types.StringValue(*network.IPSecPeerIP)
	} else {
		model.PeerIP = types.StringNull()
	}

	model.LocalIdentifier = stringPtrOrNull(network.IPSecLocalIDentifier)
	model.LocalIdentifierEnabled = types.BoolValue(network.IPSecLocalIDentifierEnabled)
	model.RemoteIdentifier = stringPtrOrNull(network.IPSecRemoteIDentifier)
	model.RemoteIdentifierEnabled = types.BoolValue(network.IPSecRemoteIDentifierEnabled)
	model.LocalIP = util.IPv4PtrValueOrNull(network.IPSecLocalIP)
	model.TunnelIP = stringPtrOrNull(network.IPSecTunnelIP)
	model.TunnelIPEnabled = types.BoolValue(network.IPSecTunnelIPEnabled)
	model.KeyExchange = stringPtrOrNull(network.IPSecKeyExchange)
	model.Profile = stringPtrOrNull(network.IPSecProfile)
	ike, ikeDiags := siteToSiteVPNProposalToFramework(
		ctx,
		network.IPSecIkeEncryption,
		network.IPSecIkeHash,
		network.IPSecIkeDhGroup,
		network.IPSecIkeLifetime,
	)
	diags.Append(ikeDiags...)
	model.IKE = ike
	esp, espDiags := siteToSiteVPNProposalToFramework(
		ctx,
		network.IPSecEspEncryption,
		network.IPSecEspHash,
		network.IPSecEspDhGroup,
		network.IPSecEspLifetime,
	)
	diags.Append(espDiags...)
	model.ESP = esp
	model.PFS = types.BoolValue(network.IPSecPfs)
	model.DynamicRouting = types.BoolValue(network.IPSecDynamicRouting)
	model.RouteDistance = types.Int64PointerValue(network.RouteDistance)
	model.RemoteVPNDynamicSubnetsEnabled = types.BoolValue(network.RemoteVPNDynamicSubnetsEnabled)

	subnets, subnetDiags := types.ListValueFrom(ctx, types.StringType, network.RemoteVPNSubnets)
	diags.Append(subnetDiags...)
	model.RemoteSubnets = subnets

	model.LocalSubnetsMode = stringPtrOrPrevious(
		network.LocalVPNSubnetsMode,
		model.LocalSubnetsMode,
	)
	localNetworks, d := stringListOrNull(ctx, network.LocalVPNNetworkIDs, model.LocalNetworkIDs)
	diags.Append(d...)
	model.LocalNetworkIDs = localNetworks
	localSubnets, d := stringListOrNull(ctx, network.LocalVPNSubnets, model.LocalSubnets)
	diags.Append(d...)
	model.LocalSubnets = localSubnets

	return diags
}

// optStr returns the string pointer for an optional attribute, or nil when the
// value is null, unknown, or empty — so the marshaler omits it rather than
// sending "" (which the controller rejects for IP/enum fields).
// optStr accepts any framework string-backed value (types.String or the custom
// nettypes values, which all embed basetypes.StringValue) and returns nil for
// null/unknown/empty.
func optStr(s interface {
	IsNull() bool
	IsUnknown() bool
	ValueString() string
},
) *string {
	if s.IsNull() || s.IsUnknown() || s.ValueString() == "" {
		return nil
	}
	v := s.ValueString()
	return &v
}

// optInt64 returns the int64 pointer for an optional attribute, or nil when the
// value is null, unknown, or zero — so the marshaler omits it rather than
// sending 0 (which the controller rejects for the lifetime/group/distance fields).
func optInt64(v types.Int64) *int64 {
	if v.IsNull() || v.IsUnknown() || v.ValueInt64() == 0 {
		return nil
	}
	return v.ValueInt64Pointer()
}

// stringPtrOrNull maps an API string pointer to types.String, treating nil and the
// empty string as null (the provider's null-vs-empty convention).
// stringPtrOrPrevious reads a controller string that may be missing from the
// response (older controllers, or a field that does not apply to the tunnel).
// When the controller returns nothing, a known planned or stored value is kept
// so the result stays consistent with the plan; a value the controller does
// return always wins, even when it differs.
func stringPtrOrPrevious(v *string, previous types.String) types.String {
	if v != nil && *v != "" {
		return types.StringValue(*v)
	}
	if !previous.IsNull() && !previous.IsUnknown() {
		return previous
	}
	return types.StringNull()
}

// warnLocalSubnetsModeNotStored warns when a tunnel was written with a
// restricted local_subnets_mode and the controller's answer does not carry it.
// The state keeps the planned value (see stringPtrOrPrevious), so without the
// warning a controller that ignores the selection would leave every local
// network reachable through the tunnel while the state says otherwise. A
// missing "all" is not reported: it is what such a controller does anyway.
func warnLocalSubnetsModeNotStored(sent, stored *unifi.Network, diags *diag.Diagnostics) {
	if sent == nil || sent.LocalVPNSubnetsMode == nil {
		return
	}
	want := *sent.LocalVPNSubnetsMode
	if want == "" || want == "all" {
		return
	}
	if stored != nil && stored.LocalVPNSubnetsMode != nil &&
		*stored.LocalVPNSubnetsMode == want {
		return
	}
	diags.AddAttributeWarning(
		path.Root("local_subnets_mode"),
		"Local Networks Selection Not Confirmed",
		fmt.Sprintf(
			"The controller did not return local_subnets_mode = %q after the write. "+
				"It may not support the selection, in which case the tunnel still "+
				"exposes every local network. Check the tunnel's Local Networks in "+
				"the UniFi UI.",
			want,
		),
	)
}

func stringPtrOrNull(v *string) types.String {
	if v == nil || *v == "" {
		return types.StringNull()
	}
	return types.StringValue(*v)
}

// ListResourceConfigSchema implements [list.ListResource].
func (r *siteToSiteVPNResource) ListResourceConfigSchema(
	_ context.Context,
	_ list.ListResourceSchemaRequest,
	resp *list.ListResourceSchemaResponse,
) {
	resp.Schema = listschema.Schema{
		MarkdownDescription: "List site-to-site VPN networks in a site.",
		Attributes: map[string]listschema.Attribute{
			"site": listschema.StringAttribute{
				MarkdownDescription: "The name of the site to list site-to-site VPN networks from.",
				Optional:            true,
			},
		},
		Blocks: map[string]listschema.Block{
			"filter": listschema.ListNestedBlock{
				NestedObject: listschema.NestedBlockObject{
					Attributes: map[string]listschema.Attribute{
						"name": listschema.StringAttribute{
							MarkdownDescription: "The name of the filter to apply. Supported values are: `name`.",
							Required:            true,
						},
						"value": listschema.StringAttribute{
							MarkdownDescription: "The value to filter by.",
							Required:            true,
						},
					},
				},
			},
		},
	}
}

// List implements [list.ListResource].
func (r *siteToSiteVPNResource) List(
	ctx context.Context,
	req list.ListRequest,
	stream *list.ListResultsStream,
) {
	var config siteToSiteVPNListConfigModel

	diags := req.Config.Get(ctx, &config)
	if diags.HasError() {
		stream.Results = list.ListResultsStreamDiagnostics(diags)
		return
	}

	site := config.Site.ValueString()
	if site == "" {
		site = r.client.Site
	}

	// Process filter blocks.
	var filters []siteToSiteVPNListFilterModel
	if !config.Filter.IsNull() && !config.Filter.IsUnknown() {
		config.Filter.ElementsAs(ctx, &filters, false)
	}

	postFilters := make(map[string]string)
	for _, f := range filters {
		postFilters[f.Name.ValueString()] = f.Value.ValueString()
	}

	networks, err := r.client.ListNetwork(ctx, site)
	if err != nil {
		var d diag.Diagnostics
		d.AddError(
			"Error Listing Site-to-Site VPNs",
			"Could not list site-to-site VPNs: "+err.Error(),
		)
		stream.Results = list.ListResultsStreamDiagnostics(d)
		return
	}

	stream.Results = func(push func(list.ListResult) bool) {
		for _, network := range networks {
			// Filter to only site-to-site IPsec VPN networks.
			if network.Purpose != unifi.PurposeSiteVPN ||
				network.VPNType == nil || *network.VPNType != "ipsec-vpn" {
				continue
			}

			// Apply name filter if specified.
			if nameFilter, ok := postFilters["name"]; ok {
				if network.Name == nil || *network.Name != nameFilter {
					continue
				}
			}

			result := req.NewListResult(ctx)
			if network.Name != nil {
				result.DisplayName = *network.Name
			}

			// Set identity.
			result.Diagnostics.Append(
				result.Identity.Set(ctx, siteToSiteVPNIdentityModel{
					ID:   types.StringValue(network.ID),
					Site: types.StringValue(site),
				})...,
			)

			// Convert to model.
			var model siteToSiteVPNResourceModel
			result.Diagnostics.Append(r.networkToModel(ctx, &network, &model, site)...)
			if !result.Diagnostics.HasError() {
				model.Timeouts = timeoutsNullValue()
				result.Diagnostics.Append(result.Resource.Set(ctx, model)...)
			}

			if !push(result) {
				return
			}
		}
	}
}

type dynamicSubnetsPlanModifier struct{}

func (m dynamicSubnetsPlanModifier) Description(_ context.Context) string {
	return "Forces the value on when dynamic_routing is enabled with an empty " +
		"remote_subnets; otherwise uses the configured value, or keeps the " +
		"prior state when unset."
}

func (m dynamicSubnetsPlanModifier) MarkdownDescription(ctx context.Context) string {
	return m.Description(ctx)
}

func (m dynamicSubnetsPlanModifier) PlanModifyBool(
	ctx context.Context,
	req planmodifier.BoolRequest,
	resp *planmodifier.BoolResponse,
) {
	var dynamicRouting types.Bool
	var remoteSubnets types.List
	resp.Diagnostics.Append(
		req.Plan.GetAttribute(ctx, path.Root("dynamic_routing"), &dynamicRouting)...)
	resp.Diagnostics.Append(
		req.Plan.GetAttribute(ctx, path.Root("remote_subnets"), &remoteSubnets)...)
	if resp.Diagnostics.HasError() || dynamicRouting.IsUnknown() || remoteSubnets.IsUnknown() {
		return // leave as unknown; can't resolve yet
	}
	// Unset and not forced on: keep what the controller has rather than
	// planning false, which would switch the flag off on an imported tunnel
	// that has it on.
	if req.ConfigValue.IsNull() && !req.StateValue.IsNull() && !req.StateValue.IsUnknown() &&
		!remoteVPNDynamicSubnetsEnabled(types.BoolNull(), dynamicRouting, remoteSubnets) {
		resp.PlanValue = req.StateValue
		return
	}
	resp.PlanValue = types.BoolValue(
		remoteVPNDynamicSubnetsEnabled(req.ConfigValue, dynamicRouting, remoteSubnets),
	)
}

// tunnelIPEnabledPlanModifier plans tunnel_ip_enabled = true when the flag is
// not configured but tunnel_ip is, mirroring tunnelIPEnabled. Without it,
// UseStateForUnknown would carry a prior false into the plan when a tunnel IP
// is added to an existing resource, and the new IP would stay disabled.
type tunnelIPEnabledPlanModifier struct{}

func (m tunnelIPEnabledPlanModifier) Description(_ context.Context) string {
	return "Plans true when tunnel_ip is configured and tunnel_ip_enabled is not."
}

func (m tunnelIPEnabledPlanModifier) MarkdownDescription(ctx context.Context) string {
	return m.Description(ctx)
}

func (m tunnelIPEnabledPlanModifier) PlanModifyBool(
	ctx context.Context,
	req planmodifier.BoolRequest,
	resp *planmodifier.BoolResponse,
) {
	if !req.ConfigValue.IsNull() {
		return
	}
	var tunnelIP types.String
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("tunnel_ip"), &tunnelIP)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if tunnelIP.IsUnknown() {
		resp.PlanValue = types.BoolUnknown()
		return
	}
	if tunnelIPEnabled(types.BoolNull(), tunnelIP) {
		resp.PlanValue = types.BoolValue(true)
	}
}
