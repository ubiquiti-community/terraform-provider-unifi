package unifi

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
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
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/objectplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/setplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
	"github.com/ubiquiti-community/go-unifi/unifi"
	"github.com/ubiquiti-community/terraform-provider-unifi/unifi/util"
	"github.com/ubiquiti-community/terraform-provider-unifi/unifi/validators"
)

// Ensure provider defined types fully satisfy framework interfaces.
var (
	_ resource.Resource                 = &wanResource{}
	_ resource.ResourceWithImportState  = &wanResource{}
	_ resource.ResourceWithIdentity     = &wanResource{}
	_ resource.ResourceWithUpgradeState = &wanResource{}
)

// Ensure provider defined types fully satisfy list interfaces.
var (
	_ list.ListResource              = &wanResource{}
	_ list.ListResourceWithConfigure = &wanResource{}
)

func NewWANResource() resource.Resource {
	return &wanResource{}
}

func NewWANListResource() list.ListResource {
	return &wanResource{}
}

// wanResource defines the resource implementation.
type wanResource struct {
	client *Client
}

// wanIdentityModel describes the resource identity data model.
type wanIdentityModel struct {
	ID   types.String `tfsdk:"id"`
	Site types.String `tfsdk:"site"`
}

// wanResourceModel describes the resource data model.
type wanResourceModel struct {
	ID           types.String `tfsdk:"id"`
	Site         types.String `tfsdk:"site"`
	Name         types.String `tfsdk:"name"`
	NetworkGroup types.String `tfsdk:"networkgroup"`

	// WAN Type Settings
	Type   types.String `tfsdk:"type"`
	TypeV6 types.String `tfsdk:"type_v6"`

	// PPPoE credentials, used when type = "pppoe".
	Username   types.String `tfsdk:"username"`
	Password   types.String `tfsdk:"password"`
	PasswordWO types.String `tfsdk:"password_wo"`

	// VLAN Settings
	Vlan types.Object `tfsdk:"vlan"`

	// QoS Settings
	EgressQoS types.Object `tfsdk:"egress_qos"`

	// DNS Settings
	DNS types.Object `tfsdk:"dns"`

	// DHCP Settings
	DHCP   types.Object `tfsdk:"dhcp"`
	DHCPv6 types.Object `tfsdk:"dhcpv6"`

	// Smart Queue Settings
	SmartQ types.Object `tfsdk:"smartq"`

	// UPnP Settings
	UPnP types.Object `tfsdk:"upnp"`

	// Load Balance Settings
	LoadBalance types.Object `tfsdk:"load_balance"`

	// IGMP Settings
	IGMPProxy types.Object `tfsdk:"igmp_proxy"`

	// Additional Settings
	ReportWANEvent        types.Bool   `tfsdk:"report_wan_event"`
	Enabled               types.Bool   `tfsdk:"enabled"`
	IPAliases             types.List   `tfsdk:"ip_aliases"`
	SettingPreference     types.String `tfsdk:"setting_preference"`
	SLAID                 types.String `tfsdk:"sla_id"`
	IPv6SettingPreference types.String `tfsdk:"ipv6_setting_preference"`
	SingleNetworkLAN      types.String `tfsdk:"single_network_lan"`
	MACOverrideEnabled    types.Bool   `tfsdk:"mac_override_enabled"`
	InterfaceMTU          types.Int64  `tfsdk:"interface_mtu"`
	InterfaceMTUEnabled   types.Bool   `tfsdk:"interface_mtu_enabled"`
	Dslite                types.Object `tfsdk:"dslite"`
	Static                types.Object `tfsdk:"static"`

	// Provider Capabilities
	ProviderCapabilities types.Object `tfsdk:"provider_capabilities"`

	Timeouts timeouts.Value `tfsdk:"timeouts"`
}

// wanListConfigModel describes the list configuration model.
type wanListConfigModel struct {
	Site   types.String `tfsdk:"site"`
	Filter types.List   `tfsdk:"filter"`
}

// wanListFilterModel represents a single name/value filter entry.
type wanListFilterModel struct {
	Name  types.String `tfsdk:"name"`
	Value types.String `tfsdk:"value"`
}

// wanDsliteModel describes the DS-Lite (AFTR) configuration nested object.
type wanDsliteModel struct {
	RemoteHost     types.String `tfsdk:"remote_host"`
	RemoteHostAuto types.Bool   `tfsdk:"remote_host_auto"`
}

func (m wanDsliteModel) AttributeTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"remote_host":      types.StringType,
		"remote_host_auto": types.BoolType,
	}
}

// wanStaticModel describes the static address nested object (wan_ip, wan_netmask, wan_gateway).
type wanStaticModel struct {
	IP      types.String `tfsdk:"ip"`
	Netmask types.String `tfsdk:"netmask"`
	Gateway types.String `tfsdk:"gateway"`
}

func (m wanStaticModel) AttributeTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"ip":      types.StringType,
		"netmask": types.StringType,
		"gateway": types.StringType,
	}
}

// vlanModel describes the VLAN configuration.
type vlanModel struct {
	Enabled types.Bool  `tfsdk:"enabled"`
	ID      types.Int64 `tfsdk:"id"`
}

func (m vlanModel) AttributeTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"enabled": types.BoolType,
		"id":      types.Int64Type,
	}
}

// egressQosModel describes the Egress QoS configuration.
type egressQosModel struct {
	Enabled  types.Bool  `tfsdk:"enabled"`
	Priority types.Int64 `tfsdk:"priority"`
}

func (m egressQosModel) AttributeTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"enabled":  types.BoolType,
		"priority": types.Int64Type,
	}
}

// wanEgressQOSPriority returns the wan_egress_qos value to send for priority:
// nil when it is null, unknown or 0. The controller validates the field as
// [1-7] or "", so a 0 fails the whole update with api.err.InvalidPayload
// (go-unifi#105); 0 can only come from a state written while the attribute
// defaulted to 0.
func wanEgressQOSPriority(priority types.Int64) *int64 {
	if priority.IsNull() || priority.IsUnknown() || priority.ValueInt64() == 0 {
		return nil
	}
	return priority.ValueInt64Pointer()
}

// smartqModel describes the Smart Queue configuration.
type smartqModel struct {
	Enabled  types.Bool  `tfsdk:"enabled"`
	UpRate   types.Int64 `tfsdk:"up_rate"`
	DownRate types.Int64 `tfsdk:"down_rate"`
}

func (m smartqModel) AttributeTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"enabled":   types.BoolType,
		"up_rate":   types.Int64Type,
		"down_rate": types.Int64Type,
	}
}

// providerCapabilitiesModel describes the provider capabilities nested object.
type providerCapabilitiesModel struct {
	DownloadKbps types.Int64 `tfsdk:"download_kilobits_per_second"`
	UploadKbps   types.Int64 `tfsdk:"upload_kilobits_per_second"`
}

func (m providerCapabilitiesModel) AttributeTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"download_kilobits_per_second": types.Int64Type,
		"upload_kilobits_per_second":   types.Int64Type,
	}
}

// dhcpOptionModel describes a DHCPv6 option.
type dhcpOptionModel struct {
	OptionNumber types.Int64  `tfsdk:"option_number"`
	Value        types.String `tfsdk:"value"`
}

func (m dhcpOptionModel) AttributeTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"option_number": types.Int64Type,
		"value":         types.StringType,
	}
}

// dnsIPv6Model describes the IPv6 half of the DNS configuration (dns.ipv6).
type dnsIPv6Model struct {
	Primary    types.String `tfsdk:"primary"`
	Secondary  types.String `tfsdk:"secondary"`
	Preference types.String `tfsdk:"preference"`
}

func (m dnsIPv6Model) AttributeTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"primary":    types.StringType,
		"secondary":  types.StringType,
		"preference": types.StringType,
	}
}

// dnsModel describes the DNS configuration nested object.
type dnsModel struct {
	Primary    types.String `tfsdk:"primary"`
	Secondary  types.String `tfsdk:"secondary"`
	Tertiary   types.String `tfsdk:"tertiary"`
	Quaternary types.String `tfsdk:"quaternary"`
	Preference types.String `tfsdk:"preference"`
	IPv6       types.Object `tfsdk:"ipv6"`
}

func (m dnsModel) AttributeTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"primary":    types.StringType,
		"secondary":  types.StringType,
		"tertiary":   types.StringType,
		"quaternary": types.StringType,
		"preference": types.StringType,
		"ipv6":       types.ObjectType{AttrTypes: dnsIPv6Model{}.AttributeTypes()},
	}
}

// upnpModel describes the UPnP configuration nested object.
type upnpModel struct {
	Enabled       types.Bool   `tfsdk:"enabled"`
	WANInterface  types.String `tfsdk:"wan_interface"`
	NatPMPEnabled types.Bool   `tfsdk:"nat_pmp_enabled"`
	SecureMode    types.Bool   `tfsdk:"secure_mode"`
}

func (m upnpModel) AttributeTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"enabled":         types.BoolType,
		"wan_interface":   types.StringType,
		"nat_pmp_enabled": types.BoolType,
		"secure_mode":     types.BoolType,
	}
}

// loadBalanceModel describes the load balance configuration nested object.
type loadBalanceModel struct {
	Type             types.String `tfsdk:"type"`
	Weight           types.Int64  `tfsdk:"weight"`
	FailoverPriority types.Int64  `tfsdk:"failover_priority"`
}

func (m loadBalanceModel) AttributeTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"type":              types.StringType,
		"weight":            types.Int64Type,
		"failover_priority": types.Int64Type,
	}
}

// igmpProxyModel describes the IGMP proxy configuration nested object.
type igmpProxyModel struct {
	Downstream           types.String `tfsdk:"downstream"`
	DownstreamNetworkIDs types.Set    `tfsdk:"downstream_network_ids"`
	Upstream             types.Bool   `tfsdk:"upstream"`
}

func (m igmpProxyModel) AttributeTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"downstream":             types.StringType,
		"downstream_network_ids": types.SetType{ElemType: types.StringType},
		"upstream":               types.BoolType,
	}
}

// dhcpv6PDModel describes the DHCPv6 prefix delegation settings (dhcpv6.pd).
type dhcpv6PDModel struct {
	Size     types.Int64 `tfsdk:"size"`
	SizeAuto types.Bool  `tfsdk:"size_auto"`
}

func (m dhcpv6PDModel) AttributeTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"size":      types.Int64Type,
		"size_auto": types.BoolType,
	}
}

// igmpProxyForDownstream is the igmp_proxy_for value that goes with a
// downstream network list: some when it is non-empty, none otherwise.
func igmpProxyForDownstream(networkIDs []string) string {
	if len(networkIDs) > 0 {
		return "some"
	}
	return "none"
}

// dhcpv6WanModel describes the DHCPv6 WAN configuration nested object.
type dhcpv6WanModel struct {
	CoS            types.Int64  `tfsdk:"cos"`
	PD             types.Object `tfsdk:"pd"`
	Options        types.List   `tfsdk:"options"`
	DelegationType types.String `tfsdk:"wan_delegation_type"`
}

func (m dhcpv6WanModel) AttributeTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"cos": types.Int64Type,
		"pd":  types.ObjectType{AttrTypes: dhcpv6PDModel{}.AttributeTypes()},
		"options": types.ListType{
			ElemType: types.ObjectType{AttrTypes: dhcpOptionModel{}.AttributeTypes()},
		},
		"wan_delegation_type": types.StringType,
	}
}

// dhcpWanModel describes the DHCP WAN configuration nested object.
type dhcpWanModel struct {
	CoS     types.Int64 `tfsdk:"cos"`
	Options types.List  `tfsdk:"options"`
}

func (m dhcpWanModel) AttributeTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"cos": types.Int64Type,
		"options": types.ListType{
			ElemType: types.ObjectType{AttrTypes: dhcpOptionModel{}.AttributeTypes()},
		},
	}
}

func (r *wanResource) Metadata(
	ctx context.Context,
	req resource.MetadataRequest,
	resp *resource.MetadataResponse,
) {
	resp.TypeName = req.ProviderTypeName + "_wan"
}

// IdentitySchema implements [resource.ResourceWithIdentity].
func (r *wanResource) IdentitySchema(
	_ context.Context,
	_ resource.IdentitySchemaRequest,
	resp *resource.IdentitySchemaResponse,
) {
	resp.IdentitySchema = identityschema.Schema{
		Version: 2,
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
func (r *wanResource) UpgradeIdentity(
	_ context.Context,
) map[int64]resource.IdentityUpgrader {
	return siteIdentityUpgraders(func() *Client { return r.client })
}

func (r *wanResource) Schema(
	ctx context.Context,
	req resource.SchemaRequest,
	resp *resource.SchemaResponse,
) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "WAN network resource",
		// Version history:
		//   0: initial schema (flat wan_dslite_*, dns.ipv6_*, dhcpv6.pd_size*).
		//   1: those prefixed attributes are nested objects (dslite, dns.ipv6,
		//      dhcpv6.pd). See UpgradeState.
		//   2: egress_qos.priority has no default and 0 is not a valid value;
		//      a stored 0 becomes null. See UpgradeState.
		Version: 2,
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "The ID of the WAN network",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"site": schema.StringAttribute{
				Optional:            true,
				Computed:            true,
				MarkdownDescription: "The name of the site to associate the WAN network with",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"name": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "The name of the WAN network",
			},
			"networkgroup": schema.StringAttribute{
				Optional: true,
				Computed: true,
				MarkdownDescription: "The WAN network group this interface belongs to " +
					"(`WAN`, `WAN2`, …). The primary uplink is `WAN`; a secondary/SFP " +
					"uplink is `WAN2`. Computed from the controller when unset (so an " +
					"imported `WAN2` is preserved), defaulting to `WAN` on create. " +
					"Required to manage multi-WAN (WAN2+) setups, where a hard-coded " +
					"`WAN` collides with the primary " +
					"(`api.err.WanConfigurationForNetworkGroupAlreadyExists`).",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
				Validators: []validator.String{
					stringvalidator.RegexMatches(
						regexp.MustCompile(`^WAN([2-9])?$|^WAN_LTE_FAILOVER$`),
						"must be WAN, WAN2-WAN9, or WAN_LTE_FAILOVER",
					),
				},
			},
			"type": schema.StringAttribute{
				Optional: true,
				Computed: true,
				MarkdownDescription: "The WAN type (`dhcp`, `static`, `pppoe` or `disabled`). " +
					"Taken from the controller when not set: an imported or adopted static or " +
					"PPPoE uplink keeps its type instead of being planned back to `dhcp` (#544).",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
				Validators: []validator.String{
					stringvalidator.OneOf("dhcp", "static", "pppoe", "disabled"),
				},
			},
			"username": schema.StringAttribute{
				Optional: true,
				MarkdownDescription: "PPPoE username supplied by the ISP. Only " +
					"meaningful when `type` is `pppoe`. Left unset, the attribute is " +
					"not written and whatever the controller holds is preserved, so an " +
					"imported PPPoE uplink can be managed without touching its login.",
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
				},
			},
			"password": schema.StringAttribute{
				Optional:  true,
				Sensitive: true,
				MarkdownDescription: "PPPoE password supplied by the ISP. Stored in " +
					"state - use `password_wo` to avoid persisting the secret. Only " +
					"meaningful when `type` is `pppoe`.",
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
					stringvalidator.ConflictsWith(path.MatchRoot("password_wo")),
				},
			},
			"password_wo": schema.StringAttribute{
				MarkdownDescription: "Write-only equivalent of `password` " +
					"(Terraform 1.11+). Used at apply time but never written to state, " +
					"so it can be sourced from an ephemeral resource. Because nothing " +
					"is stored, the provider cannot detect a password changed outside " +
					"Terraform: such a change produces no diff. Mutually exclusive " +
					"with `password`.",
				Optional:  true,
				Sensitive: true,
				WriteOnly: true,
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
				},
			},
			"type_v6": schema.StringAttribute{
				Optional: true,
				Computed: true,
				MarkdownDescription: "The IPv6 WAN type. One of `dhcpv6`, `slaac`, " +
					"`static`, or `disabled`. Note: the controller requires `slaac` when " +
					"the IPv6 delegation type is `single_network` " +
					"(`api.err.SingleNetworkMustBeSLAAC` otherwise) — common with ISPs that " +
					"deliver IPv6 by Router Advertisement, e.g. Free/Freebox in bridge mode.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
				Validators: []validator.String{
					stringvalidator.OneOf("dhcpv6", "slaac", "static", "disabled"),
				},
			},
			"vlan": schema.SingleNestedAttribute{
				Optional:            true,
				Computed:            true,
				MarkdownDescription: "VLAN configuration",
				PlanModifiers: []planmodifier.Object{
					objectplanmodifier.UseStateForUnknown(),
				},
				Attributes: map[string]schema.Attribute{
					"enabled": schema.BoolAttribute{
						Optional:            true,
						Computed:            true,
						MarkdownDescription: "Whether VLAN is enabled. Taken from the controller when not set (#544).",
						PlanModifiers: []planmodifier.Bool{
							boolplanmodifier.UseNonNullStateForUnknown(),
						},
					},
					"id": schema.Int64Attribute{
						Optional:            true,
						Computed:            true,
						MarkdownDescription: "The VLAN ID. Taken from the controller when not set (#544).",
						PlanModifiers: []planmodifier.Int64{
							int64planmodifier.UseNonNullStateForUnknown(),
						},
						Validators: []validator.Int64{
							int64validator.Between(0, 4094),
						},
					},
				},
			},
			"egress_qos": schema.SingleNestedAttribute{
				Optional:            true,
				Computed:            true,
				MarkdownDescription: "Egress QoS configuration",
				PlanModifiers: []planmodifier.Object{
					objectplanmodifier.UseStateForUnknown(),
				},
				Attributes: map[string]schema.Attribute{
					"enabled": schema.BoolAttribute{
						Optional: true,
						Computed: true,
						MarkdownDescription: "Whether egress QoS is enabled. Null when the controller " +
							"holds no value, and not sent unless set (#544).",
						PlanModifiers: []planmodifier.Bool{
							boolplanmodifier.UseNonNullStateForUnknown(),
						},
					},
					"priority": schema.Int64Attribute{
						Optional: true,
						Computed: true,
						MarkdownDescription: "Egress QoS priority (802.1p CoS), `1`-`7`. Null when the controller " +
							"holds no priority; it is never sent as `0`, which the controller rejects.",
						PlanModifiers: []planmodifier.Int64{
							int64planmodifier.UseStateForUnknown(),
						},
						Validators: []validator.Int64{
							int64validator.Between(1, 7),
						},
					},
				},
			},
			"dns": schema.SingleNestedAttribute{
				Optional:            true,
				Computed:            true,
				MarkdownDescription: "DNS configuration",
				PlanModifiers: []planmodifier.Object{
					objectplanmodifier.UseStateForUnknown(),
				},
				Attributes: map[string]schema.Attribute{
					"primary": schema.StringAttribute{
						Optional:            true,
						MarkdownDescription: "Primary DNS server",
						Validators: []validator.String{
							validators.IPv4Validator(),
						},
					},
					"secondary": schema.StringAttribute{
						Optional:            true,
						MarkdownDescription: "Secondary DNS server",
						Validators: []validator.String{
							validators.IPv4Validator(),
						},
					},
					"tertiary": schema.StringAttribute{
						Optional: true,
						Computed: true,
						MarkdownDescription: "Third DNS server (IPv4). Taken from the controller " +
							"when not set; set it to `\"\"` to clear it.",
						PlanModifiers: []planmodifier.String{
							stringplanmodifier.UseStateForUnknown(),
						},
						Validators: []validator.String{
							stringvalidator.Any(
								stringvalidator.OneOf(""),
								validators.IPv4Validator(),
							),
						},
					},
					"quaternary": schema.StringAttribute{
						Optional: true,
						Computed: true,
						MarkdownDescription: "Fourth DNS server (IPv4). Taken from the controller " +
							"when not set; set it to `\"\"` to clear it.",
						PlanModifiers: []planmodifier.String{
							stringplanmodifier.UseStateForUnknown(),
						},
						Validators: []validator.String{
							stringvalidator.Any(
								stringvalidator.OneOf(""),
								validators.IPv4Validator(),
							),
						},
					},
					"preference": schema.StringAttribute{
						Optional:            true,
						Computed:            true,
						MarkdownDescription: "DNS preference (auto, manual)",
						PlanModifiers: []planmodifier.String{
							stringplanmodifier.UseStateForUnknown(),
						},
						Validators: []validator.String{
							stringvalidator.OneOf("auto", "manual"),
						},
					},
					"ipv6": schema.SingleNestedAttribute{
						Optional:            true,
						Computed:            true,
						MarkdownDescription: "IPv6 DNS configuration",
						PlanModifiers: []planmodifier.Object{
							objectplanmodifier.UseNonNullStateForUnknown(),
						},
						Attributes: map[string]schema.Attribute{
							"primary": schema.StringAttribute{
								Optional:            true,
								MarkdownDescription: "Primary IPv6 DNS server",
							},
							"secondary": schema.StringAttribute{
								Optional:            true,
								MarkdownDescription: "Secondary IPv6 DNS server",
							},
							"preference": schema.StringAttribute{
								Optional:            true,
								Computed:            true,
								MarkdownDescription: "IPv6 DNS preference (auto, manual)",
								PlanModifiers: []planmodifier.String{
									stringplanmodifier.UseStateForUnknown(),
								},
								Validators: []validator.String{
									stringvalidator.OneOf("auto", "manual"),
								},
							},
						},
					},
				},
			},
			"dhcp": schema.SingleNestedAttribute{
				Optional:            true,
				Computed:            true,
				MarkdownDescription: "DHCP configuration",
				PlanModifiers: []planmodifier.Object{
					objectplanmodifier.UseStateForUnknown(),
				},
				Attributes: map[string]schema.Attribute{
					"cos": schema.Int64Attribute{
						Optional:            true,
						Computed:            true,
						MarkdownDescription: "DHCP Class of Service",
						PlanModifiers: []planmodifier.Int64{
							int64planmodifier.UseStateForUnknown(),
						},
						Validators: []validator.Int64{
							int64validator.Between(0, 7),
						},
					},
					"options": schema.ListNestedAttribute{
						Optional:            true,
						MarkdownDescription: "DHCP options",
						NestedObject: schema.NestedAttributeObject{
							Attributes: map[string]schema.Attribute{
								"option_number": schema.Int64Attribute{
									Required:            true,
									MarkdownDescription: "DHCP option number",
								},
								"value": schema.StringAttribute{
									Required:            true,
									MarkdownDescription: "DHCP option value",
								},
							},
						},
					},
				},
			},
			"dhcpv6": schema.SingleNestedAttribute{
				Optional:            true,
				Computed:            true,
				MarkdownDescription: "DHCPv6 configuration",
				PlanModifiers: []planmodifier.Object{
					objectplanmodifier.UseStateForUnknown(),
				},
				Attributes: map[string]schema.Attribute{
					"cos": schema.Int64Attribute{
						Optional:            true,
						Computed:            true,
						MarkdownDescription: "DHCPv6 Class of Service",
						PlanModifiers: []planmodifier.Int64{
							int64planmodifier.UseStateForUnknown(),
						},
						Validators: []validator.Int64{
							int64validator.Between(0, 7),
						},
					},
					"pd": schema.SingleNestedAttribute{
						Optional:            true,
						Computed:            true,
						MarkdownDescription: "DHCPv6 prefix delegation configuration",
						PlanModifiers: []planmodifier.Object{
							objectplanmodifier.UseStateForUnknown(),
						},
						Attributes: map[string]schema.Attribute{
							"size": schema.Int64Attribute{
								Optional:            true,
								Computed:            true,
								MarkdownDescription: "DHCPv6 prefix delegation size",
								PlanModifiers: []planmodifier.Int64{
									int64planmodifier.UseStateForUnknown(),
								},
								Validators: []validator.Int64{
									int64validator.Between(48, 64),
								},
							},
							"size_auto": schema.BoolAttribute{
								Optional:            true,
								Computed:            true,
								MarkdownDescription: "Whether DHCPv6 PD size is automatic",
								PlanModifiers: []planmodifier.Bool{
									boolplanmodifier.UseStateForUnknown(),
								},
							},
						},
					},
					"options": schema.ListNestedAttribute{
						Optional:            true,
						MarkdownDescription: "DHCPv6 options",
						NestedObject: schema.NestedAttributeObject{
							Attributes: map[string]schema.Attribute{
								"option_number": schema.Int64Attribute{
									Required:            true,
									MarkdownDescription: "DHCPv6 option number (1, 11, 15, 16, or 17)",
									Validators: []validator.Int64{
										int64validator.OneOf(1, 11, 15, 16, 17),
									},
								},
								"value": schema.StringAttribute{
									Required:            true,
									MarkdownDescription: "DHCPv6 option value",
								},
							},
						},
					},
					"wan_delegation_type": schema.StringAttribute{
						Optional:            true,
						Computed:            true,
						MarkdownDescription: "IPv6 WAN delegation type (pd, single_network, none)",
						PlanModifiers: []planmodifier.String{
							stringplanmodifier.UseStateForUnknown(),
						},
						Validators: []validator.String{
							stringvalidator.OneOf("pd", "single_network", "none"),
						},
					},
				},
			},
			"smartq": schema.SingleNestedAttribute{
				Optional:            true,
				Computed:            true,
				MarkdownDescription: "Smart Queue configuration",
				PlanModifiers: []planmodifier.Object{
					objectplanmodifier.UseStateForUnknown(),
				},
				Attributes: map[string]schema.Attribute{
					"enabled": schema.BoolAttribute{
						Optional:            true,
						Computed:            true,
						MarkdownDescription: "Whether Smart Queue is enabled. Taken from the controller when not set (#544).",
						PlanModifiers: []planmodifier.Bool{
							boolplanmodifier.UseNonNullStateForUnknown(),
						},
					},
					"up_rate": schema.Int64Attribute{
						Optional:            true,
						MarkdownDescription: "Smart Queue upload rate in kbps",
					},
					"down_rate": schema.Int64Attribute{
						Optional:            true,
						MarkdownDescription: "Smart Queue download rate in kbps",
					},
				},
			},
			"upnp": schema.SingleNestedAttribute{
				Optional:            true,
				Computed:            true,
				MarkdownDescription: "UPnP configuration",
				PlanModifiers: []planmodifier.Object{
					objectplanmodifier.UseStateForUnknown(),
				},
				Attributes: map[string]schema.Attribute{
					"enabled": schema.BoolAttribute{
						Optional:            true,
						Computed:            true,
						MarkdownDescription: "Whether UPnP is enabled",
						PlanModifiers: []planmodifier.Bool{
							boolplanmodifier.UseStateForUnknown(),
						},
					},
					"wan_interface": schema.StringAttribute{
						Optional:            true,
						MarkdownDescription: "UPnP WAN interface",
					},
					"nat_pmp_enabled": schema.BoolAttribute{
						Optional:            true,
						Computed:            true,
						MarkdownDescription: "Whether UPnP NAT-PMP is enabled",
						PlanModifiers: []planmodifier.Bool{
							boolplanmodifier.UseStateForUnknown(),
						},
					},
					"secure_mode": schema.BoolAttribute{
						Optional:            true,
						Computed:            true,
						MarkdownDescription: "Whether UPnP secure mode is enabled",
						PlanModifiers: []planmodifier.Bool{
							boolplanmodifier.UseStateForUnknown(),
						},
					},
				},
			},
			"load_balance": schema.SingleNestedAttribute{
				Optional:            true,
				Computed:            true,
				MarkdownDescription: "Load balance configuration",
				PlanModifiers: []planmodifier.Object{
					objectplanmodifier.UseStateForUnknown(),
				},
				Attributes: map[string]schema.Attribute{
					"type": schema.StringAttribute{
						Optional:            true,
						Computed:            true,
						MarkdownDescription: "Load balance type (failover-only, weighted)",
						PlanModifiers: []planmodifier.String{
							stringplanmodifier.UseStateForUnknown(),
						},
						Validators: []validator.String{
							stringvalidator.OneOf("failover-only", "weighted"),
						},
					},
					"weight": schema.Int64Attribute{
						Optional:            true,
						Computed:            true,
						MarkdownDescription: "Load balance weight",
						PlanModifiers: []planmodifier.Int64{
							int64planmodifier.UseStateForUnknown(),
						},
						Validators: []validator.Int64{
							int64validator.Between(1, 100),
						},
					},
					"failover_priority": schema.Int64Attribute{
						Optional:            true,
						Computed:            true,
						MarkdownDescription: "Failover priority",
						PlanModifiers: []planmodifier.Int64{
							int64planmodifier.UseStateForUnknown(),
						},
						Validators: []validator.Int64{
							int64validator.Between(1, 10),
						},
					},
				},
			},
			"igmp_proxy": schema.SingleNestedAttribute{
				Optional:            true,
				Computed:            true,
				MarkdownDescription: "IGMP proxy configuration",
				PlanModifiers: []planmodifier.Object{
					objectplanmodifier.UseStateForUnknown(),
				},
				Attributes: map[string]schema.Attribute{
					"downstream": schema.StringAttribute{
						Optional:            true,
						Computed:            true,
						MarkdownDescription: "IGMP proxy downstream target (`none`, `lan`, `guest`). UniFi OS gateways take the downstream side from `downstream_network_ids` instead and report `some` here while that set is non-empty; they reject `lan` and `guest`. Left unset it follows the set, so it is not carried over from state at plan time.",
						Validators: []validator.String{
							stringvalidator.OneOf("none", "lan", "guest", "some"),
						},
					},
					"downstream_network_ids": schema.SetAttribute{
						ElementType:         types.StringType,
						Optional:            true,
						Computed:            true,
						MarkdownDescription: "IDs of the LAN networks the proxy forwards multicast onto (UniFi OS gateways). Setting it also sets `downstream` to `some`, or `none` when empty, unless `downstream` names a target itself.",
						PlanModifiers: []planmodifier.Set{
							setplanmodifier.UseStateForUnknown(),
						},
					},
					"upstream": schema.BoolAttribute{
						Optional:            true,
						Computed:            true,
						MarkdownDescription: "Whether IGMP proxy upstream is enabled",
						PlanModifiers: []planmodifier.Bool{
							boolplanmodifier.UseStateForUnknown(),
						},
					},
				},
			},
			"report_wan_event": schema.BoolAttribute{
				Optional:            true,
				Computed:            true,
				MarkdownDescription: "Whether to report WAN events",
				PlanModifiers: []planmodifier.Bool{
					boolplanmodifier.UseStateForUnknown(),
				},
			},
			"enabled": schema.BoolAttribute{
				Optional: true,
				Computed: true,
				MarkdownDescription: "Whether the WAN network is enabled. Taken from the " +
					"controller when not set; a WAN stored without the key reads as enabled (#544).",
				PlanModifiers: []planmodifier.Bool{
					boolplanmodifier.UseStateForUnknown(),
				},
			},
			"ip_aliases": schema.ListAttribute{
				ElementType:         types.StringType,
				Optional:            true,
				MarkdownDescription: "IP aliases",
			},
			"setting_preference": schema.StringAttribute{
				Optional:            true,
				Computed:            true,
				MarkdownDescription: "Whether WAN settings are managed automatically by the controller or manually. Can be one of `auto` or `manual`.",
				Validators: []validator.String{
					stringvalidator.OneOf("auto", "manual"),
				},
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"sla_id": schema.StringAttribute{
				Optional: true,
				Computed: true,
				MarkdownDescription: "ID of the WAN SLA profile (`unifi_wan_sla`) that decides whether this WAN is usable. " +
					"When the profile is down, the WAN is taken out of load balancing or failover. Taken from the controller " +
					"when not set; set it to `\"\"` to detach the profile.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"ipv6_setting_preference": schema.StringAttribute{
				Optional:            true,
				Computed:            true,
				MarkdownDescription: "Whether WAN IPv6 settings are managed automatically by the controller or manually. Can be one of `auto` or `manual`.",
				Validators: []validator.String{
					stringvalidator.OneOf("auto", "manual"),
				},
				// A WAN stored without it gets "manual" when the controller next
				// saves it, so a null prior stays unknown on update (#717).
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseNonNullStateForUnknown(),
				},
			},
			"single_network_lan": schema.StringAttribute{
				Optional:            true,
				Computed:            true,
				MarkdownDescription: "The LAN network used for IPv6 single-network prefix delegation (used when the IPv6 delegation type is `single_network`).",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"mac_override_enabled": schema.BoolAttribute{
				Optional:            true,
				Computed:            true,
				MarkdownDescription: "Whether the WAN interface MAC address is overridden.",
				PlanModifiers: []planmodifier.Bool{
					boolplanmodifier.UseStateForUnknown(),
				},
			},
			"interface_mtu": schema.Int64Attribute{
				Optional: true,
				Computed: true,
				MarkdownDescription: "MTU of the WAN interface, in bytes. Only applied when " +
					"`interface_mtu_enabled` is `true`. For PPPoE with RFC 4638 (\"baby jumbo\" " +
					"frames), set `1508` so the PPPoE session itself can carry a 1500-byte MTU. " +
					"Taken from the controller when not set.",
				Validators: []validator.Int64{
					// The controller's own bounds for interface_mtu.
					int64validator.Between(68, 65536),
				},
				PlanModifiers: []planmodifier.Int64{
					int64planmodifier.UseStateForUnknown(),
				},
			},
			"interface_mtu_enabled": schema.BoolAttribute{
				Optional: true,
				Computed: true,
				MarkdownDescription: "Whether `interface_mtu` overrides the WAN interface's default MTU. " +
					"Taken from the controller when not set, so an MTU configured in the UniFi UI " +
					"is preserved by applies that do not manage it.",
				PlanModifiers: []planmodifier.Bool{
					boolplanmodifier.UseStateForUnknown(),
				},
			},
			"dslite": schema.SingleNestedAttribute{
				Optional:            true,
				Computed:            true,
				MarkdownDescription: "DS-Lite (AFTR) configuration.",
				PlanModifiers: []planmodifier.Object{
					objectplanmodifier.UseStateForUnknown(),
				},
				Attributes: map[string]schema.Attribute{
					"remote_host": schema.StringAttribute{
						Optional:            true,
						Computed:            true,
						MarkdownDescription: "The DS-Lite AFTR remote host. Only used when `remote_host_auto` is disabled.",
						PlanModifiers: []planmodifier.String{
							stringplanmodifier.UseStateForUnknown(),
						},
					},
					"remote_host_auto": schema.BoolAttribute{
						Optional:            true,
						Computed:            true,
						MarkdownDescription: "Whether the DS-Lite AFTR remote host is detected automatically.",
						PlanModifiers: []planmodifier.Bool{
							boolplanmodifier.UseStateForUnknown(),
						},
					},
				},
			},
			"static": schema.SingleNestedAttribute{
				Optional: true,
				Computed: true,
				MarkdownDescription: "Static IPv4 address of the WAN, used when `type` is `static`. " +
					"Taken from the controller when not set, so an adopted WAN keeps its address.",
				PlanModifiers: []planmodifier.Object{
					objectplanmodifier.UseStateForUnknown(),
				},
				Attributes: map[string]schema.Attribute{
					"ip": schema.StringAttribute{
						Optional:            true,
						Computed:            true,
						MarkdownDescription: "The IPv4 address of the WAN.",
						PlanModifiers: []planmodifier.String{
							stringplanmodifier.UseStateForUnknown(),
						},
						Validators: []validator.String{
							validators.IPv4Validator(),
						},
					},
					"netmask": schema.StringAttribute{
						Optional:            true,
						Computed:            true,
						MarkdownDescription: "The subnet mask of the WAN, in dotted form (for example `255.255.255.0`).",
						PlanModifiers: []planmodifier.String{
							stringplanmodifier.UseStateForUnknown(),
						},
						Validators: []validator.String{
							validators.IPv4Validator(),
						},
					},
					"gateway": schema.StringAttribute{
						Optional:            true,
						Computed:            true,
						MarkdownDescription: "The IPv4 gateway of the WAN.",
						PlanModifiers: []planmodifier.String{
							stringplanmodifier.UseStateForUnknown(),
						},
						Validators: []validator.String{
							validators.IPv4Validator(),
						},
					},
				},
			},
			"provider_capabilities": schema.SingleNestedAttribute{
				Optional: true,
				Computed: true,
				MarkdownDescription: "WAN provider capabilities (line rate). Detected/" +
					"populated by the controller; preserved when not set in config.",
				PlanModifiers: []planmodifier.Object{
					objectplanmodifier.UseStateForUnknown(),
				},
				Attributes: map[string]schema.Attribute{
					"download_kilobits_per_second": schema.Int64Attribute{
						Optional:            true,
						Computed:            true,
						MarkdownDescription: "Download speed in kilobits per second",
						PlanModifiers: []planmodifier.Int64{
							int64planmodifier.UseStateForUnknown(),
						},
					},
					"upload_kilobits_per_second": schema.Int64Attribute{
						Optional:            true,
						Computed:            true,
						MarkdownDescription: "Upload speed in kilobits per second",
						PlanModifiers: []planmodifier.Int64{
							int64planmodifier.UseStateForUnknown(),
						},
					},
				},
			},
			"timeouts": timeouts.Attributes(ctx, timeouts.Opts{
				Create: true,
				Read:   true,
				Update: true,
				Delete: true,
			}),
		},
	}
}

// UpgradeState migrates prior WAN state to the current schema version.
//
//	v0 -> v1: the flat wan_dslite_remote_host{,_auto}, dns.ipv6_* and
//	    dhcpv6.pd_size{,_auto} attributes move into the nested dslite,
//	    dns.ipv6 and dhcpv6.pd objects. See nestWANState.
//	v1 -> v2: egress_qos.priority 0, written while the attribute defaulted to
//	    0, becomes null. See nullZeroEgressQOSPriority.
func (r *wanResource) UpgradeState(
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
					rewrite,
				)
				if err != nil {
					resp.Diagnostics.AddError("Failed to upgrade WAN state", err.Error())
					return
				}
				resp.DynamicValue = dv
			},
		}
	}

	return map[int64]resource.StateUpgrader{
		0: upgrader(func(state map[string]any) {
			nestWANState(state)
			nullZeroEgressQOSPriority(state)
		}),
		1: upgrader(nullZeroEgressQOSPriority),
	}
}

// nullZeroEgressQOSPriority replaces an egress_qos.priority of 0 with null.
// The attribute defaulted to 0 until v2, but the controller accepts only 1-7
// or "" (unset), so 0 in state always meant "no priority" (go-unifi#105).
// Without this, a plan run with -refresh=false would carry the 0 into an
// update whose result reads back null.
func nullZeroEgressQOSPriority(state map[string]any) {
	util.WithObject(state, "egress_qos", func(qos map[string]any) {
		if n, ok := qos["priority"].(json.Number); ok && n.String() == "0" {
			qos["priority"] = nil
		}
	})
}

// nestWANState rewrites flat v0 WAN state into the nested-object shape of the
// current schema.
func nestWANState(state map[string]any) {
	util.NestFields(state, "dslite", map[string]string{
		"wan_dslite_remote_host":      "remote_host",
		"wan_dslite_remote_host_auto": "remote_host_auto",
	})
	util.WithObject(state, "dns", func(dns map[string]any) {
		util.NestFields(dns, "ipv6", map[string]string{
			"ipv6_primary":    "primary",
			"ipv6_secondary":  "secondary",
			"ipv6_preference": "preference",
		})
	})
	util.WithObject(state, "dhcpv6", func(dhcpv6 map[string]any) {
		util.NestFields(dhcpv6, "pd", map[string]string{
			"pd_size":      "size",
			"pd_size_auto": "size_auto",
		})
	})
}

func (r *wanResource) Configure(
	ctx context.Context,
	req resource.ConfigureRequest,
	resp *resource.ConfigureResponse,
) {
	// Prevent panic if the provider has not been configured.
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

func (r *wanResource) Create(
	ctx context.Context,
	req resource.CreateRequest,
	resp *resource.CreateResponse,
) {
	var plan wanResourceModel

	// Read Terraform plan data into the model
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	createTimeout, timeoutDiags := plan.Timeouts.Create(ctx, 20*time.Minute)
	resp.Diagnostics.Append(timeoutDiags...)
	if resp.Diagnostics.HasError() {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, createTimeout)
	defer cancel()

	plan.PasswordWO = r.readPasswordWO(ctx, req.Config, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	// Convert to unifi.Network
	network, diags := r.modelToNetwork(ctx, &plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Create the network
	site := plan.Site.ValueString()
	if site == "" {
		site = r.client.Site
	}

	// A brand-new WAN is created exactly as before #544: enabled and on DHCP
	// unless the configuration says otherwise. The adoption path below keeps
	// the unset values nil, so an existing PPPoE or static uplink keeps its type.
	newWAN := *network
	if newWAN.WANType == nil {
		newWAN.WANType = new("dhcp")
	}
	if newWAN.Enabled == nil {
		newWAN.Enabled = new(true)
	}

	createdNetwork, err := r.client.CreateNetwork(ctx, site, &newWAN)
	if err != nil {
		// If a WAN configuration already exists for this network group,
		// adopt the existing one and update it with the planned configuration.
		if strings.Contains(err.Error(), "WanConfigurationForNetworkGroupAlreadyExists") {
			createdNetwork, err = r.adoptExistingWAN(ctx, site, network)
			if err != nil {
				resp.Diagnostics.AddError(
					"Client Error",
					fmt.Sprintf("Unable to adopt existing WAN network, got error: %s", err),
				)
				return
			}

			// For adoption: read the existing WAN's state, then overlay with
			// only the values the user explicitly configured (from req.Config,
			// which has null for fields not set in HCL, unlike req.Plan which
			// has defaults applied).
			var config wanResourceModel
			resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
			if resp.Diagnostics.HasError() {
				return
			}

			// Start with the adopted WAN's actual state
			var state wanResourceModel
			diags = r.networkToModel(ctx, createdNetwork, &state, site)
			resp.Diagnostics.Append(diags...)
			if resp.Diagnostics.HasError() {
				return
			}

			// Overlay explicit config values onto the API state
			r.overlayConfig(ctx, &state, &config, &plan)
			state.Timeouts = plan.Timeouts

			resp.Diagnostics.Append(resp.Identity.Set(ctx, wanIdentityModel{
				ID:   state.ID,
				Site: state.Site,
			})...)
			resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
			return
		}

		resp.Diagnostics.AddError(
			"Client Error",
			fmt.Sprintf("Unable to create WAN network, got error: %s", err),
		)
		return
	}

	// For normal creation, read the API response into a fresh model
	// (not the plan, which may have unknown values for Computed fields).
	var config wanResourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	var state wanResourceModel
	diags = r.networkToModel(ctx, createdNetwork, &state, site)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Overlay explicit config values onto the API state
	r.overlayConfig(ctx, &state, &config, &plan)
	state.Timeouts = plan.Timeouts

	// Save data into Terraform state
	resp.Diagnostics.Append(resp.Identity.Set(ctx, wanIdentityModel{
		ID:   state.ID,
		Site: state.Site,
	})...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// adoptExistingWAN finds the existing WAN network in the given network group and updates it.
func (r *wanResource) adoptExistingWAN(
	ctx context.Context,
	site string,
	network *unifi.Network,
) (*unifi.Network, error) {
	networks, err := r.client.ListNetwork(ctx, site)
	if err != nil {
		return nil, fmt.Errorf("listing networks: %w", err)
	}

	// Match the WAN that owns the same network group we are creating (WAN, WAN2,
	// …), not just the primary "WAN" — otherwise a WAN2 conflict adopts the wrong
	// interface (#334).
	wantGroup := "WAN"
	if network.WANNetworkGroup != nil && *network.WANNetworkGroup != "" {
		wantGroup = *network.WANNetworkGroup
	}
	var existing *unifi.Network
	for _, n := range networks {
		if n.Purpose == unifi.PurposeWAN && n.WANNetworkGroup != nil &&
			*n.WANNetworkGroup == wantGroup {
			existing = &n
			break
		}
	}
	if existing == nil {
		return nil, fmt.Errorf(
			"existing WAN network (group %s) not found despite creation conflict",
			wantGroup,
		)
	}

	network.ID = existing.ID
	return r.client.UpdateNetwork(ctx, site, network)
}

// overlayConfig applies only explicitly-configured values from config onto state.
// The config has null for fields not set in HCL; plan has defaults applied.
// For non-null config fields, we use the plan value (which includes any validation/transform).
// For null config fields, we keep the state value (from the API).
func (r *wanResource) overlayConfig(
	ctx context.Context,
	state *wanResourceModel,
	config *wanResourceModel,
	plan *wanResourceModel,
) {
	if !config.Name.IsNull() {
		state.Name = plan.Name
	}
	if !config.Type.IsNull() {
		state.Type = plan.Type
	}
	if !config.TypeV6.IsNull() {
		state.TypeV6 = plan.TypeV6
	}
	// Note: nested objects (Vlan, EgressQoS, DNS, DHCP, DHCPv6, SmartQ, UPnP,
	// LoadBalance, IGMPProxy) are NOT overlaid from the plan because the plan
	// may contain unknown values for computed child attributes that don't have
	// prior state (e.g. on initial create). The API response in state already
	// has the correct, fully-resolved values for these objects.
	if !config.ReportWANEvent.IsNull() {
		state.ReportWANEvent = plan.ReportWANEvent
	}
	if !config.Enabled.IsNull() {
		state.Enabled = plan.Enabled
	}
	if !config.IPAliases.IsNull() {
		state.IPAliases = plan.IPAliases
	}
	if !config.ProviderCapabilities.IsNull() {
		state.ProviderCapabilities = plan.ProviderCapabilities
	}
	// setting_preference / ipv6_setting_preference are Computed: the controller
	// may echo back "auto" in the create response even when the user asked for
	// "manual". When the user explicitly set them, keep their value so the result
	// stays consistent with the plan.
	if !config.SettingPreference.IsNull() {
		state.SettingPreference = plan.SettingPreference
	}
	if !config.SLAID.IsNull() {
		state.SLAID = plan.SLAID
	}
	if !config.IPv6SettingPreference.IsNull() {
		state.IPv6SettingPreference = plan.IPv6SettingPreference
	}
	if !config.InterfaceMTU.IsNull() {
		state.InterfaceMTU = plan.InterfaceMTU
	}
	if !config.InterfaceMTUEnabled.IsNull() {
		state.InterfaceMTUEnabled = plan.InterfaceMTUEnabled
	}
	// The controller can force dslite.remote_host_auto back to `true`
	// server-side; re-assert each DS-Lite leaf the plan knows so the create
	// result matches the plan (#281). A leaf not set in config is unknown in
	// the create plan and so keeps the controller's value.
	state.Dslite = util.OverlayKnownObject(ctx, plan.Dslite, state.Dslite)
	state.Static = util.OverlayKnownObject(ctx, plan.Static, state.Static)
}

func (r *wanResource) Read(
	ctx context.Context,
	req resource.ReadRequest,
	resp *resource.ReadResponse,
) {
	var state wanResourceModel

	// Read Terraform prior state data into the model
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	readTimeout, timeoutDiags := state.Timeouts.Read(ctx, 20*time.Minute)
	resp.Diagnostics.Append(timeoutDiags...)
	if resp.Diagnostics.HasError() {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, readTimeout)
	defer cancel()

	// Read identity, falling back to state for resources created before
	// identity support. When an identity comes in it must be passed through
	// unchanged: Terraform treats any modification of a non-null identity
	// (including filling a null attribute) as an error.
	haveIdentity := req.Identity != nil && !req.Identity.Raw.IsFullyNull()
	var identity wanIdentityModel
	if haveIdentity {
		resp.Diagnostics.Append(req.Identity.Get(ctx, &identity)...)
		if resp.Diagnostics.HasError() {
			return
		}
	} else {
		identity.ID = state.ID
		identity.Site = state.Site
	}

	// Tolerate identity-only state (the refresh right after an identity-based
	// import): fill the missing lookup keys from identity.
	id := ""
	if !state.ID.IsNull() && !state.ID.IsUnknown() {
		id = state.ID.ValueString()
	}
	if id == "" {
		id = identity.ID.ValueString()
	}

	site := state.Site.ValueString()
	if site == "" {
		site = identity.Site.ValueString()
	}
	if site == "" {
		site = r.client.Site
	}

	var network *unifi.Network
	var err error

	if id == "" {
		network, err = r.client.GetNetworkByName(ctx, site, state.Name.ValueString())
		if err != nil {
			if isNotFound(err) {
				removeResourceOnRead(
					ctx,
					resp,
					wanIdentityModel{ID: types.StringNull(), Site: types.StringValue(site)},
				)
				return
			}
			resp.Diagnostics.AddError(
				"Client Error",
				fmt.Sprintf("Unable to read WAN network, got error: %s", err),
			)
			return
		}
	} else {
		// Get the network
		network, err = r.client.GetNetwork(ctx, site, id)
		if err != nil {
			if isNotFound(err) {
				removeResourceOnRead(
					ctx,
					resp,
					wanIdentityModel{ID: types.StringValue(id), Site: types.StringValue(site)},
				)
				return
			}
			resp.Diagnostics.AddError(
				"Client Error",
				fmt.Sprintf("Unable to read WAN network, got error: %s", err),
			)
			return
		}
	}

	// Convert to model
	diags := r.networkToModel(ctx, network, &state, site)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Save updated data into Terraform state. A pre-existing identity is
	// re-set unchanged; a fresh one is derived from the refreshed state.
	if !haveIdentity {
		identity.ID = state.ID
		identity.Site = state.Site
	}
	resp.Diagnostics.Append(resp.Identity.Set(ctx, identity)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// wanDiffOptions groups the keys of each nested attribute, so a change to one
// leaf sends the whole object as planned, because the controller validates the
// merged document.
var wanDiffOptions = unifi.DiffOptions{
	Groups: [][]string{
		{"wan_vlan_enabled", "wan_vlan"},
		{"wan_egress_qos_enabled", "wan_egress_qos"},
		{"wan_dns1", "wan_dns2", "wan_dns3", "wan_dns4", "wan_dns_preference"},
		{"wan_ipv6_dns1", "wan_ipv6_dns2", "wan_ipv6_dns_preference"},
		{"wan_dhcp_cos", "wan_dhcp_options"},
		{"wan_dhcpv6_cos", "wan_dhcpv6_options", "ipv6_wan_delegation_type"},
		{"wan_dhcpv6_pd_size", "wan_dhcpv6_pd_size_auto"},
		{"wan_smartq_enabled", "wan_smartq_up_rate", "wan_smartq_down_rate"},
		{"upnp_enabled", "upnp_wan_interface", "upnp_nat_pmp_enabled", "upnp_secure_mode"},
		{"wan_load_balance_type", "wan_load_balance_weight", "wan_failover_priority"},
		{"igmp_proxy_for", "igmp_proxy_upstream"},
		{"wan_ip", "wan_netmask", "wan_gateway"},
	},
}

// Update sends only the keys whose encoding differs between the prior state and
// the plan, so the controller keeps every field the configuration does not set.
func (r *wanResource) Update(
	ctx context.Context,
	req resource.UpdateRequest,
	resp *resource.UpdateResponse,
) {
	var prior wanResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &prior)...)
	if resp.Diagnostics.HasError() {
		return
	}

	mergedRaw, err := util.ResolveUnknowns(req.Plan.Raw, req.State.Raw)
	if err != nil {
		resp.Diagnostics.AddError(
			"Client Error",
			"Could not resolve the planned values from prior state, no request was sent: "+
				err.Error(),
		)
		return
	}
	var merged wanResourceModel
	resp.Diagnostics.Append(
		tfsdk.Plan{Schema: req.Plan.Schema, Raw: mergedRaw}.Get(ctx, &merged)...)
	if resp.Diagnostics.HasError() {
		return
	}

	updateTimeout, timeoutDiags := merged.Timeouts.Update(ctx, 20*time.Minute)
	resp.Diagnostics.Append(timeoutDiags...)
	if resp.Diagnostics.HasError() {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, updateTimeout)
	defer cancel()

	site := prior.Site.ValueString()
	if site == "" {
		site = r.client.Site
	}
	id := prior.ID.ValueString()

	target := merged
	target.PasswordWO = r.readPasswordWO(ctx, req.Config, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	before, diags := r.modelToNetwork(ctx, &prior)
	resp.Diagnostics.Append(diags...)
	after, diags := r.modelToNetwork(ctx, &target)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	patch, err := unifi.Diff(before, after, wanDiffOptions)
	if err != nil {
		resp.Diagnostics.AddError(
			"Client Error",
			"Could not build the update for WAN network with ID "+id+", no request was sent: "+
				err.Error(),
		)
		return
	}

	updatedNetwork, err := r.client.UpdateNetworkPatch(ctx, site, id, patch)
	if err != nil {
		resp.Diagnostics.AddError(
			"Client Error",
			fmt.Sprintf(
				"Unable to update WAN network with ID %s, got error: %s\n\nThe request set %s. "+
					"The controller validates the stored network merged with these keys, so the "+
					"error can concern a field this update did not change.",
				id, err, strings.Join(slices.Sorted(maps.Keys(patch)), ", "),
			),
		)
		return
	}

	result := merged
	resp.Diagnostics.Append(r.networkToModel(ctx, updatedNetwork, &result, site)...)
	if resp.Diagnostics.HasError() {
		return
	}
	// The controller can force dslite.remote_host_auto to true, so state keeps
	// the planned DS-Lite values until the next Read (#281).
	result.Dslite = util.OverlayKnownObject(ctx, merged.Dslite, result.Dslite)
	result.Static = util.OverlayKnownObject(ctx, merged.Static, result.Static)

	// Save updated data into Terraform state. Identity is immutable once set:
	// carry the incoming identity through unchanged, deriving a fresh one from
	// state only when it was absent.
	identity := wanIdentityModel{ID: result.ID, Site: result.Site}
	if req.Identity != nil && !req.Identity.Raw.IsFullyNull() {
		resp.Diagnostics.Append(req.Identity.Get(ctx, &identity)...)
		if resp.Diagnostics.HasError() {
			return
		}
	}
	resp.Diagnostics.Append(resp.Identity.Set(ctx, identity)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &result)...)
}

func (r *wanResource) Delete(
	ctx context.Context,
	req resource.DeleteRequest,
	resp *resource.DeleteResponse,
) {
	var state wanResourceModel

	// Read Terraform prior state data into the model
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	deleteTimeout, timeoutDiags := state.Timeouts.Delete(ctx, 20*time.Minute)
	resp.Diagnostics.Append(timeoutDiags...)
	if resp.Diagnostics.HasError() {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, deleteTimeout)
	defer cancel()

	site := state.Site.ValueString()
	if site == "" {
		site = r.client.Site
	}

	// Delete the network
	networkName := state.Name.ValueString()
	networkID := state.ID.ValueString()
	err := r.client.DeleteNetwork(ctx, site, networkID, networkName)
	if err != nil {
		// WAN networks cannot be deleted from the controller; removing from state only.
		if strings.Contains(err.Error(), "NoDelete") {
			return
		}
		resp.Diagnostics.AddError(
			"Client Error",
			fmt.Sprintf("Unable to delete WAN network, got error: %s", err),
		)
		return
	}
}

func (r *wanResource) ImportState(
	ctx context.Context,
	req resource.ImportStateRequest,
	resp *resource.ImportStateResponse,
) {
	// Import by ID string (terraform import CLI, or import block with id set).
	// Formats: "site:id", "name=<name>", a bare controller ID (ObjectID or UUID), or
	// a plain network name.
	if req.ID != "" {
		var site types.String

		idParts := strings.Split(req.ID, ":")
		if len(idParts) == 2 {
			site = types.StringValue(idParts[0])
			resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("site"), site)...)
			req.ID = idParts[1]
		}

		if strings.HasPrefix(req.ID, "name=") {
			req.ID = strings.TrimPrefix(req.ID, "name=")
			resource.ImportStatePassthroughID(ctx, path.Root("name"), req, resp)
		} else if isControllerID(req.ID) {
			identity := wanIdentityModel{ID: types.StringValue(req.ID), Site: site}
			resp.Diagnostics.Append(
				resp.State.SetAttribute(ctx, path.Root("id"), identity.ID)...)
			resp.Diagnostics.Append(resp.Identity.Set(ctx, identity)...)
		} else {
			// Fall back to importing by name.
			resource.ImportStatePassthroughID(ctx, path.Root("name"), req, resp)
		}
		return
	}

	// Import by resource identity (import block with identity, Terraform 1.12+).
	var identity wanIdentityModel
	resp.Diagnostics.Append(req.Identity.Get(ctx, &identity)...)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), identity.ID)...)
	if !identity.Site.IsNull() && identity.Site.ValueString() != "" {
		resp.Diagnostics.Append(
			resp.State.SetAttribute(ctx, path.Root("site"), identity.Site)...)
	}
}

// modelToNetwork converts from Terraform model to unifi.Network.
// Only fields with known values are set on the Network struct; null/unknown
// fields are left as nil so marshalWAN omits them via omitempty.
// readPasswordWO reads the write-only password_wo attribute. Write-only values
// only ever appear in the request config, never in the plan or state, so they
// have to be fetched explicitly and copied into the model before conversion.
func (r *wanResource) readPasswordWO(
	ctx context.Context,
	config tfsdk.Config,
	diags *diag.Diagnostics,
) types.String {
	var passwordWO types.String
	diags.Append(config.GetAttribute(ctx, path.Root("password_wo"), &passwordWO)...)
	return passwordWO
}

func (r *wanResource) modelToNetwork(
	ctx context.Context,
	model *wanResourceModel,
) (*unifi.Network, diag.Diagnostics) {
	var diags diag.Diagnostics

	// Preserve the interface's WAN network group (WAN, WAN2, …). Hard-coding "WAN"
	// breaks a secondary uplink: its PUT collides with the primary WAN and the
	// controller rejects it (WanConfigurationForNetworkGroupAlreadyExists) (#334).
	// attr_hidden_id mirrors the group. Defaults to "WAN" via the schema default.
	networkGroup := "WAN"
	if !model.NetworkGroup.IsNull() && !model.NetworkGroup.IsUnknown() &&
		model.NetworkGroup.ValueString() != "" {
		networkGroup = model.NetworkGroup.ValueString()
	}

	network := &unifi.Network{
		Name:            model.Name.ValueStringPointer(),
		Purpose:         unifi.PurposeWAN, // Statically set to "wan"
		WANNetworkGroup: new(networkGroup),
		HiddenID:        networkGroup,
		Enabled:         boolPointerIfKnown(model.Enabled),
	}

	// WAN type and type_v6 have no schema Default (#544): left unset they are
	// unknown on Create and stay off the wire, so an adopted uplink keeps the
	// type the controller holds.
	if !model.Type.IsNull() && !model.Type.IsUnknown() {
		network.WANType = model.Type.ValueStringPointer()
	}
	if !model.TypeV6.IsNull() && !model.TypeV6.IsUnknown() {
		network.WANTypeV6 = model.TypeV6.ValueStringPointer()
	}

	// PPPoE credentials. go-unifi models both as *string with omitempty, so an
	// unset attribute keeps the key off the wire and the controller preserves
	// the stored login - an imported PPPoE uplink can be managed for its other
	// settings without wiping the ISP credentials (#515). password_wo is
	// write-only, so it reaches modelToNetwork through the model only after
	// Create/Update copy it in from the request config.
	if !model.Username.IsNull() && !model.Username.IsUnknown() {
		network.WANUsername = model.Username.ValueStringPointer()
	}
	if !model.Password.IsNull() && !model.Password.IsUnknown() {
		network.WANPassword = model.Password.ValueStringPointer()
	} else if !model.PasswordWO.IsNull() && !model.PasswordWO.IsUnknown() {
		network.WANPassword = model.PasswordWO.ValueStringPointer()
	}

	// DNS Settings
	if !model.DNS.IsNull() && !model.DNS.IsUnknown() {
		var dns dnsModel
		d := model.DNS.As(ctx, &dns, basetypes.ObjectAsOptions{})
		diags.Append(d...)
		if !diags.HasError() {
			if !dns.Primary.IsNull() && !dns.Primary.IsUnknown() {
				network.WANDNS1 = dns.Primary.ValueStringPointer()
			}
			if !dns.Secondary.IsNull() && !dns.Secondary.IsUnknown() {
				network.WANDNS2 = dns.Secondary.ValueStringPointer()
			}
			// A known "" is sent as is: go-unifi leaves a nil pointer off the request
			// and sends "" to clear the server.
			if !dns.Tertiary.IsNull() && !dns.Tertiary.IsUnknown() {
				network.WANDNS3 = dns.Tertiary.ValueStringPointer()
			}
			if !dns.Quaternary.IsNull() && !dns.Quaternary.IsUnknown() {
				network.WANDNS4 = dns.Quaternary.ValueStringPointer()
			}
			if !dns.Preference.IsNull() && !dns.Preference.IsUnknown() {
				network.WANDNSPreference = dns.Preference.ValueStringPointer()
			}
			// A null/unknown ipv6 object contributes nothing, as its unset
			// flat leaves did.
			ipv6, ok, d := util.ObjectAs[dnsIPv6Model](ctx, dns.IPv6)
			diags.Append(d...)
			if ok {
				if !ipv6.Primary.IsNull() && !ipv6.Primary.IsUnknown() {
					network.WANIPV6DNS1 = ipv6.Primary.ValueStringPointer()
				}
				if !ipv6.Secondary.IsNull() && !ipv6.Secondary.IsUnknown() {
					network.WANIPV6DNS2 = ipv6.Secondary.ValueStringPointer()
				}
				if !ipv6.Preference.IsNull() && !ipv6.Preference.IsUnknown() {
					network.WANIPV6DNSPreference = ipv6.Preference.ValueStringPointer()
				}
			}
		}
	}

	// Handle VLAN configuration
	if !model.Vlan.IsNull() && !model.Vlan.IsUnknown() {
		var vlan vlanModel
		d := model.Vlan.As(ctx, &vlan, basetypes.ObjectAsOptions{})
		diags.Append(d...)
		if !diags.HasError() {
			network.WANVLANEnabled = vlan.Enabled.ValueBool()
			network.WANVLAN = vlan.ID.ValueInt64Pointer()
		}
	}

	// Handle Egress QoS configuration
	if !model.EgressQoS.IsNull() && !model.EgressQoS.IsUnknown() {
		var egressQos egressQosModel
		d := model.EgressQoS.As(ctx, &egressQos, basetypes.ObjectAsOptions{})
		diags.Append(d...)
		if !diags.HasError() {
			// Unset (unknown on create, or null when the controller holds no
			// value) stays off the wire rather than being sent as false (#544).
			network.WANEgressQOSEnabled = boolPointerIfKnown(egressQos.Enabled)
			network.WANEgressQOS = wanEgressQOSPriority(egressQos.Priority)
		}
	}

	// DHCP Settings
	if !model.DHCP.IsNull() && !model.DHCP.IsUnknown() {
		var dhcp dhcpWanModel
		d := model.DHCP.As(ctx, &dhcp, basetypes.ObjectAsOptions{})
		diags.Append(d...)
		if !diags.HasError() {
			if !dhcp.CoS.IsNull() && !dhcp.CoS.IsUnknown() {
				network.WANDHCPCos = dhcp.CoS.ValueInt64Pointer()
			}
			if !dhcp.Options.IsNull() && !dhcp.Options.IsUnknown() {
				var dhcpOptionsModel []dhcpOptionModel
				diags.Append(dhcp.Options.ElementsAs(ctx, &dhcpOptionsModel, false)...)
				if !diags.HasError() {
					dhcpOptions := make([]unifi.NetworkWANDHCPOptions, len(dhcpOptionsModel))
					for i, opt := range dhcpOptionsModel {
						dhcpOptions[i] = unifi.NetworkWANDHCPOptions{
							OptionNumber: opt.OptionNumber.ValueInt64Pointer(),
							Value:        opt.Value.ValueStringPointer(),
						}
					}
					network.WANDHCPOptions = dhcpOptions
				}
			}
		}
	}

	// DHCPv6 Settings
	if !model.DHCPv6.IsNull() && !model.DHCPv6.IsUnknown() {
		var dhcpv6 dhcpv6WanModel
		d := model.DHCPv6.As(ctx, &dhcpv6, basetypes.ObjectAsOptions{})
		diags.Append(d...)
		if !diags.HasError() {
			if !dhcpv6.CoS.IsNull() && !dhcpv6.CoS.IsUnknown() {
				network.WANDHCPv6Cos = dhcpv6.CoS.ValueInt64Pointer()
			}
			pd, ok, d := util.ObjectAs[dhcpv6PDModel](ctx, dhcpv6.PD)
			diags.Append(d...)
			if ok {
				if !pd.Size.IsNull() && !pd.Size.IsUnknown() {
					network.WANDHCPv6PDSize = pd.Size.ValueInt64Pointer()
				}
				if !pd.SizeAuto.IsNull() && !pd.SizeAuto.IsUnknown() {
					network.WANDHCPv6PDSizeAuto = pd.SizeAuto.ValueBool()
				}
			}
			if !dhcpv6.DelegationType.IsNull() && !dhcpv6.DelegationType.IsUnknown() {
				network.IPV6WANDelegationType = dhcpv6.DelegationType.ValueStringPointer()
			}
			if !dhcpv6.Options.IsNull() && !dhcpv6.Options.IsUnknown() {
				var dhcpV6Options []dhcpOptionModel
				diags.Append(dhcpv6.Options.ElementsAs(ctx, &dhcpV6Options, false)...)
				if !diags.HasError() {
					network.WANDHCPv6Options = make(
						[]unifi.NetworkWANDHCPv6Options,
						len(dhcpV6Options),
					)
					for i, opt := range dhcpV6Options {
						network.WANDHCPv6Options[i] = unifi.NetworkWANDHCPv6Options{
							OptionNumber: opt.OptionNumber.ValueInt64Pointer(),
							Value:        opt.Value.ValueStringPointer(),
						}
					}
				}
			}
		}
	}

	// Handle Smart Queue configuration
	if !model.SmartQ.IsNull() && !model.SmartQ.IsUnknown() {
		var smartq smartqModel
		d := model.SmartQ.As(ctx, &smartq, basetypes.ObjectAsOptions{})
		diags.Append(d...)
		if !diags.HasError() {
			network.WANSmartQEnabled = smartq.Enabled.ValueBool()
			network.WANSmartQUpRate = smartq.UpRate.ValueInt64Pointer()
			network.WANSmartQDownRate = smartq.DownRate.ValueInt64Pointer()
		}
	}

	// UPnP Settings
	if !model.UPnP.IsNull() && !model.UPnP.IsUnknown() {
		var upnp upnpModel
		d := model.UPnP.As(ctx, &upnp, basetypes.ObjectAsOptions{})
		diags.Append(d...)
		if !diags.HasError() {
			if !upnp.Enabled.IsNull() && !upnp.Enabled.IsUnknown() {
				network.UPnPEnabled = upnp.Enabled.ValueBoolPointer()
			}
			if !upnp.WANInterface.IsNull() && !upnp.WANInterface.IsUnknown() {
				network.UPnPWANInterface = upnp.WANInterface.ValueStringPointer()
			}
			if !upnp.NatPMPEnabled.IsNull() && !upnp.NatPMPEnabled.IsUnknown() {
				network.UPnPNatPMPEnabled = upnp.NatPMPEnabled.ValueBoolPointer()
			}
			if !upnp.SecureMode.IsNull() && !upnp.SecureMode.IsUnknown() {
				network.UPnPSecureMode = upnp.SecureMode.ValueBoolPointer()
			}
		}
	}

	// Load Balance Settings
	if !model.LoadBalance.IsNull() && !model.LoadBalance.IsUnknown() {
		var lb loadBalanceModel
		d := model.LoadBalance.As(ctx, &lb, basetypes.ObjectAsOptions{})
		diags.Append(d...)
		if !diags.HasError() {
			if !lb.Type.IsNull() && !lb.Type.IsUnknown() {
				network.WANLoadBalanceType = lb.Type.ValueStringPointer()
			}
			if !lb.Weight.IsNull() && !lb.Weight.IsUnknown() {
				network.WANLoadBalanceWeight = lb.Weight.ValueInt64Pointer()
			}
			if !lb.FailoverPriority.IsNull() && !lb.FailoverPriority.IsUnknown() {
				network.WANFailoverPriority = lb.FailoverPriority.ValueInt64Pointer()
			}
		}
	}

	// IGMP Settings
	if !model.IGMPProxy.IsNull() && !model.IGMPProxy.IsUnknown() {
		var igmp igmpProxyModel
		d := model.IGMPProxy.As(ctx, &igmp, basetypes.ObjectAsOptions{})
		diags.Append(d...)
		if !diags.HasError() {
			if !igmp.Downstream.IsNull() && !igmp.Downstream.IsUnknown() {
				network.IGMPProxyFor = igmp.Downstream.ValueStringPointer()
			}
			if !igmp.DownstreamNetworkIDs.IsNull() && !igmp.DownstreamNetworkIDs.IsUnknown() {
				var networkIDs []string
				diags.Append(igmp.DownstreamNetworkIDs.ElementsAs(ctx, &networkIDs, false)...)
				network.IGMPProxyDownstreamNetworkIDs = networkIDs
				// An explicit lan or guest stays as configured; otherwise
				// some/none follows the list.
				if network.IGMPProxyFor == nil || *network.IGMPProxyFor == "some" ||
					*network.IGMPProxyFor == "none" {
					igmpProxyFor := igmpProxyForDownstream(networkIDs)
					network.IGMPProxyFor = &igmpProxyFor
				}
			}
			if !igmp.Upstream.IsNull() && !igmp.Upstream.IsUnknown() {
				network.IGMPProxyUpstream = igmp.Upstream.ValueBool()
			}
		}
	}

	// Additional Settings
	if !model.ReportWANEvent.IsNull() && !model.ReportWANEvent.IsUnknown() {
		network.ReportWANEvent = model.ReportWANEvent.ValueBool()
	}
	if !model.SettingPreference.IsNull() && !model.SettingPreference.IsUnknown() {
		network.SettingPreference = model.SettingPreference.ValueStringPointer()
	}
	if !model.SLAID.IsNull() && !model.SLAID.IsUnknown() {
		network.WANSla = model.SLAID.ValueStringPointer()
	}
	if !model.IPv6SettingPreference.IsNull() && !model.IPv6SettingPreference.IsUnknown() {
		network.IPV6SettingPreference = model.IPv6SettingPreference.ValueStringPointer()
	}
	if !model.SingleNetworkLAN.IsNull() && !model.SingleNetworkLAN.IsUnknown() {
		network.SingleNetworkLan = model.SingleNetworkLAN.ValueStringPointer()
	}
	if !model.MACOverrideEnabled.IsNull() && !model.MACOverrideEnabled.IsUnknown() {
		network.MACOverrideEnabled = model.MACOverrideEnabled.ValueBool()
	}
	// interface_mtu_enabled has no omitempty in go-unifi, so it is always on the
	// wire: an update that left it out of the model would send `false` and
	// silently drop an MTU set in the UI. State always carries the controller's
	// value (networkToModel), so an unmanaged MTU round-trips unchanged.
	if !model.InterfaceMTU.IsNull() && !model.InterfaceMTU.IsUnknown() {
		network.InterfaceMtu = model.InterfaceMTU.ValueInt64Pointer()
	}
	if !model.InterfaceMTUEnabled.IsNull() && !model.InterfaceMTUEnabled.IsUnknown() {
		network.InterfaceMtuEnabled = model.InterfaceMTUEnabled.ValueBool()
	}
	dslite, ok, d := util.ObjectAs[wanDsliteModel](ctx, model.Dslite)
	diags.Append(d...)
	if ok {
		if !dslite.RemoteHost.IsNull() && !dslite.RemoteHost.IsUnknown() {
			network.WANDsliteRemoteHost = dslite.RemoteHost.ValueStringPointer()
		}
		if !dslite.RemoteHostAuto.IsNull() && !dslite.RemoteHostAuto.IsUnknown() {
			network.WANDsliteRemoteHostAuto = dslite.RemoteHostAuto.ValueBool()
		}
	}

	static, ok, d := util.ObjectAs[wanStaticModel](ctx, model.Static)
	diags.Append(d...)
	if ok {
		if !static.IP.IsNull() && !static.IP.IsUnknown() {
			network.WANIP = static.IP.ValueStringPointer()
		}
		if !static.Netmask.IsNull() && !static.Netmask.IsUnknown() {
			network.WANNetmask = static.Netmask.ValueStringPointer()
		}
		if !static.Gateway.IsNull() && !static.Gateway.IsUnknown() {
			network.WANGateway = static.Gateway.ValueStringPointer()
		}
	}

	// Convert IP aliases list
	if !model.IPAliases.IsNull() && !model.IPAliases.IsUnknown() {
		var ipAliases []string
		diags.Append(model.IPAliases.ElementsAs(ctx, &ipAliases, false)...)
		network.WANIPAliases = ipAliases
	}

	// Provider Capabilities
	if !model.ProviderCapabilities.IsNull() && !model.ProviderCapabilities.IsUnknown() {
		var providerCaps providerCapabilitiesModel
		diags.Append(
			model.ProviderCapabilities.As(ctx, &providerCaps, basetypes.ObjectAsOptions{})...)
		if !diags.HasError() {
			network.WANProviderCapabilities = &unifi.NetworkWANProviderCapabilities{
				DownloadKilobitsPerSecond: providerCaps.DownloadKbps.ValueInt64Pointer(),
				UploadKilobitsPerSecond:   providerCaps.UploadKbps.ValueInt64Pointer(),
			}
		}
	}

	return network, diags
}

// dnsAddrValue maps a controller WAN DNS address pointer to a Terraform value,
// treating both a nil pointer and an empty string as null. The DNS address
// fields are Optional (not Computed), so when no server is configured the
// controller persists and returns "" — which would otherwise conflict with the
// planned null and fail the consistency check (#333).
func dnsAddrValue(p *string) types.String {
	if p == nil || *p == "" {
		return types.StringNull()
	}
	return types.StringValue(*p)
}

// dnsOptionalAddrValue is dnsAddrValue for an Optional+Computed address: a configured ""
// (clear the server) stays "" when the controller answers with an empty value, so the applied
// state matches the plan.
func dnsOptionalAddrValue(p *string, prior types.String) types.String {
	if (p == nil || *p == "") && !prior.IsNull() && !prior.IsUnknown() &&
		prior.ValueString() == "" {
		return prior
	}
	return dnsAddrValue(p)
}

// networkToModel converts from unifi.Network to Terraform model.
func (r *wanResource) networkToModel(
	ctx context.Context,
	network *unifi.Network,
	model *wanResourceModel,
	site string,
) diag.Diagnostics {
	var diags diag.Diagnostics

	model.ID = types.StringValue(network.ID)
	model.Site = types.StringValue(site)
	model.Name = types.StringPointerValue(network.Name)

	// Preserve the WAN network group (WAN, WAN2, …) so updates target the right
	// interface instead of always defaulting to "WAN" (#334).
	if network.WANNetworkGroup != nil && *network.WANNetworkGroup != "" {
		model.NetworkGroup = types.StringValue(*network.WANNetworkGroup)
	} else {
		model.NetworkGroup = types.StringValue("WAN")
	}

	// WAN Type Settings — only overwrite when API returns a value
	// username round-trips; the controller never returns the password, and a
	// write-only password_wo must never be written to state, so both password
	// attributes are left exactly as the configuration had them.
	if network.WANUsername != nil && *network.WANUsername != "" {
		model.Username = types.StringValue(*network.WANUsername)
	} else {
		model.Username = types.StringNull()
	}

	if network.WANType != nil {
		model.Type = types.StringValue(*network.WANType)
	}
	if network.WANTypeV6 != nil {
		model.TypeV6 = types.StringValue(*network.WANTypeV6)
	}

	// VLAN Settings. The controller omits the VLAN id when no WAN VLAN is set;
	// map it to the schema default (0) rather than null so an imported WAN plans
	// clean without needing an apply (#262).
	vlanID := int64(0)
	if network.WANVLAN != nil {
		vlanID = *network.WANVLAN
	}
	vlanValue := vlanModel{
		Enabled: types.BoolValue(network.WANVLANEnabled),
		ID:      types.Int64Value(vlanID),
	}
	vlanObj, d := types.ObjectValueFrom(ctx, vlanValue.AttributeTypes(), vlanValue)
	diags.Append(d...)
	model.Vlan = vlanObj

	// Egress QoS Settings — only create/update the object if model already has it or API has data
	hasEgressQosData := network.WANEgressQOSEnabled != nil || network.WANEgressQOS != nil
	if !model.EgressQoS.IsNull() || hasEgressQosData {
		var currentEgressQos egressQosModel
		if !model.EgressQoS.IsNull() && !model.EgressQoS.IsUnknown() {
			d := model.EgressQoS.As(ctx, &currentEgressQos, basetypes.ObjectAsOptions{})
			diags.Append(d...)
		}
		if network.WANEgressQOSEnabled != nil {
			currentEgressQos.Enabled = types.BoolValue(*network.WANEgressQOSEnabled)
		}
		// The controller stores an unset priority as "" and accepts only 1-7.
		// Older go-unifi releases decode "" as 0, and states written while
		// priority defaulted to 0 hold 0, so both read back as null.
		if network.WANEgressQOS != nil && *network.WANEgressQOS != 0 {
			currentEgressQos.Priority = types.Int64Value(*network.WANEgressQOS)
		} else {
			currentEgressQos.Priority = types.Int64Null()
		}
		egressQosObj, d := types.ObjectValueFrom(
			ctx,
			currentEgressQos.AttributeTypes(),
			currentEgressQos,
		)
		diags.Append(d...)
		model.EgressQoS = egressQosObj
	}

	// DNS Settings — only populate if model already has it or API has data
	hasDNSData := network.WANDNS1 != nil || network.WANDNS2 != nil ||
		network.WANDNS3 != nil || network.WANDNS4 != nil ||
		network.WANIPV6DNS1 != nil || network.WANIPV6DNS2 != nil ||
		network.WANDNSPreference != nil || network.WANIPV6DNSPreference != nil
	if !model.DNS.IsNull() || hasDNSData {
		var currentDNS dnsModel
		if !model.DNS.IsNull() && !model.DNS.IsUnknown() {
			d := model.DNS.As(ctx, &currentDNS, basetypes.ObjectAsOptions{})
			diags.Append(d...)
		}
		if network.WANDNS1 != nil {
			currentDNS.Primary = dnsAddrValue(network.WANDNS1)
		}
		if network.WANDNS2 != nil {
			currentDNS.Secondary = dnsAddrValue(network.WANDNS2)
		}
		// tertiary and quaternary are Optional+Computed: an empty answer keeps a configured "",
		// otherwise reads as null, and a value still unknown after apply becomes null.
		if network.WANDNS3 != nil {
			currentDNS.Tertiary = dnsOptionalAddrValue(network.WANDNS3, currentDNS.Tertiary)
		}
		if network.WANDNS4 != nil {
			currentDNS.Quaternary = dnsOptionalAddrValue(network.WANDNS4, currentDNS.Quaternary)
		}
		if currentDNS.Tertiary.IsUnknown() {
			currentDNS.Tertiary = types.StringNull()
		}
		if currentDNS.Quaternary.IsUnknown() {
			currentDNS.Quaternary = types.StringNull()
		}
		if network.WANDNSPreference != nil {
			currentDNS.Preference = types.StringValue(*network.WANDNSPreference)
		}
		// dns.ipv6 is rebuilt the same way: prior leaves first (none when the
		// object was null or unknown), then what the controller returned. It
		// is always a known object, as its flat leaves always existed.
		currentIPv6, _, d := util.ObjectAs[dnsIPv6Model](ctx, currentDNS.IPv6)
		diags.Append(d...)
		if network.WANIPV6DNS1 != nil {
			currentIPv6.Primary = dnsAddrValue(network.WANIPV6DNS1)
		}
		if network.WANIPV6DNS2 != nil {
			currentIPv6.Secondary = dnsAddrValue(network.WANIPV6DNS2)
		}
		if network.WANIPV6DNSPreference != nil {
			currentIPv6.Preference = types.StringValue(*network.WANIPV6DNSPreference)
		}
		currentDNS.IPv6, d = types.ObjectValueFrom(ctx, currentIPv6.AttributeTypes(), currentIPv6)
		diags.Append(d...)
		dnsObj, d := types.ObjectValueFrom(ctx, currentDNS.AttributeTypes(), currentDNS)
		diags.Append(d...)
		model.DNS = dnsObj
	}

	// DHCP Settings — only populate if model already has it or API has data
	hasDHCPData := network.WANDHCPCos != nil || len(network.WANDHCPOptions) > 0
	if !model.DHCP.IsNull() || hasDHCPData {
		var currentDHCP dhcpWanModel
		if !model.DHCP.IsNull() && !model.DHCP.IsUnknown() {
			d := model.DHCP.As(ctx, &currentDHCP, basetypes.ObjectAsOptions{})
			diags.Append(d...)
		}
		if network.WANDHCPCos != nil {
			currentDHCP.CoS = types.Int64Value(*network.WANDHCPCos)
		}
		dhcpOptType := types.ObjectType{AttrTypes: dhcpOptionModel{}.AttributeTypes()}
		if len(network.WANDHCPOptions) > 0 {
			dhcpOptionsValues := make([]attr.Value, len(network.WANDHCPOptions))
			for i, opt := range network.WANDHCPOptions {
				dhcpOptionsValues[i], _ = types.ObjectValue(
					dhcpOptionModel{}.AttributeTypes(),
					map[string]attr.Value{
						"option_number": types.Int64PointerValue(opt.OptionNumber),
						"value":         types.StringPointerValue(opt.Value),
					},
				)
			}
			currentDHCP.Options, _ = types.ListValue(dhcpOptType, dhcpOptionsValues)
		} else if currentDHCP.Options.IsNull() || currentDHCP.Options.IsUnknown() {
			currentDHCP.Options = types.ListNull(dhcpOptType)
		}
		dhcpObj, d := types.ObjectValueFrom(ctx, currentDHCP.AttributeTypes(), currentDHCP)
		diags.Append(d...)
		model.DHCP = dhcpObj
	}

	// DHCPv6 Settings — only populate if model already has it or API has data
	hasDHCPv6Data := network.WANDHCPv6Cos != nil || network.WANDHCPv6PDSize != nil ||
		network.IPV6WANDelegationType != nil || len(network.WANDHCPv6Options) > 0
	if !model.DHCPv6.IsNull() || hasDHCPv6Data {
		var currentDHCPv6 dhcpv6WanModel
		if !model.DHCPv6.IsNull() && !model.DHCPv6.IsUnknown() {
			d := model.DHCPv6.As(ctx, &currentDHCPv6, basetypes.ObjectAsOptions{})
			diags.Append(d...)
		}
		if network.WANDHCPv6Cos != nil {
			currentDHCPv6.CoS = types.Int64Value(*network.WANDHCPv6Cos)
		}
		// dhcpv6.pd: prior leaves first, then the controller's values (size
		// only when returned, size_auto always, as before).
		currentPD, _, d := util.ObjectAs[dhcpv6PDModel](ctx, currentDHCPv6.PD)
		diags.Append(d...)
		if network.WANDHCPv6PDSize != nil {
			currentPD.Size = types.Int64Value(*network.WANDHCPv6PDSize)
		}
		currentPD.SizeAuto = types.BoolValue(network.WANDHCPv6PDSizeAuto)
		currentDHCPv6.PD, d = types.ObjectValueFrom(ctx, currentPD.AttributeTypes(), currentPD)
		diags.Append(d...)
		if network.IPV6WANDelegationType != nil {
			currentDHCPv6.DelegationType = types.StringValue(*network.IPV6WANDelegationType)
		}
		dhcpV6OptType := types.ObjectType{AttrTypes: dhcpOptionModel{}.AttributeTypes()}
		if len(network.WANDHCPv6Options) > 0 {
			dhcpV6OptionsValues := make([]attr.Value, len(network.WANDHCPv6Options))
			for i, opt := range network.WANDHCPv6Options {
				dhcpV6OptionsValues[i], _ = types.ObjectValue(
					dhcpOptionModel{}.AttributeTypes(),
					map[string]attr.Value{
						"option_number": types.Int64PointerValue(opt.OptionNumber),
						"value":         types.StringPointerValue(opt.Value),
					},
				)
			}
			currentDHCPv6.Options, _ = types.ListValue(dhcpV6OptType, dhcpV6OptionsValues)
		} else if currentDHCPv6.Options.IsNull() || currentDHCPv6.Options.IsUnknown() {
			currentDHCPv6.Options = types.ListNull(dhcpV6OptType)
		}
		dhcpv6Obj, d := types.ObjectValueFrom(ctx, currentDHCPv6.AttributeTypes(), currentDHCPv6)
		diags.Append(d...)
		model.DHCPv6 = dhcpv6Obj
	}

	// Smart Queue Settings — only create/update the object if model already has it or API has data
	hasSmartqData := network.WANSmartQEnabled || network.WANSmartQUpRate != nil ||
		network.WANSmartQDownRate != nil
	if !model.SmartQ.IsNull() || hasSmartqData {
		var currentSmartq smartqModel
		if !model.SmartQ.IsNull() && !model.SmartQ.IsUnknown() {
			d := model.SmartQ.As(ctx, &currentSmartq, basetypes.ObjectAsOptions{})
			diags.Append(d...)
		}
		if hasSmartqData {
			currentSmartq.Enabled = types.BoolValue(network.WANSmartQEnabled)
			if network.WANSmartQUpRate != nil {
				currentSmartq.UpRate = types.Int64Value(*network.WANSmartQUpRate)
			}
			if network.WANSmartQDownRate != nil {
				currentSmartq.DownRate = types.Int64Value(*network.WANSmartQDownRate)
			}
		}
		smartqObj, d := types.ObjectValueFrom(ctx, currentSmartq.AttributeTypes(), currentSmartq)
		diags.Append(d...)
		model.SmartQ = smartqObj
	}

	// UPnP Settings — only populate if model already has it or API has data
	hasUPnPData := network.UPnPEnabled != nil || network.UPnPWANInterface != nil ||
		network.UPnPNatPMPEnabled != nil || network.UPnPSecureMode != nil
	if !model.UPnP.IsNull() || hasUPnPData {
		var currentUPnP upnpModel
		if !model.UPnP.IsNull() && !model.UPnP.IsUnknown() {
			d := model.UPnP.As(ctx, &currentUPnP, basetypes.ObjectAsOptions{})
			diags.Append(d...)
		}
		if network.UPnPEnabled != nil {
			currentUPnP.Enabled = types.BoolValue(*network.UPnPEnabled)
		}
		if network.UPnPWANInterface != nil {
			currentUPnP.WANInterface = types.StringValue(*network.UPnPWANInterface)
		}
		if network.UPnPNatPMPEnabled != nil {
			currentUPnP.NatPMPEnabled = types.BoolValue(*network.UPnPNatPMPEnabled)
		}
		if network.UPnPSecureMode != nil {
			currentUPnP.SecureMode = types.BoolValue(*network.UPnPSecureMode)
		}
		upnpObj, d := types.ObjectValueFrom(ctx, currentUPnP.AttributeTypes(), currentUPnP)
		diags.Append(d...)
		model.UPnP = upnpObj
	}

	// Load Balance Settings — only populate if model already has it or API has data
	hasLBData := network.WANLoadBalanceType != nil || network.WANLoadBalanceWeight != nil ||
		network.WANFailoverPriority != nil
	if !model.LoadBalance.IsNull() || hasLBData {
		var currentLB loadBalanceModel
		if !model.LoadBalance.IsNull() && !model.LoadBalance.IsUnknown() {
			d := model.LoadBalance.As(ctx, &currentLB, basetypes.ObjectAsOptions{})
			diags.Append(d...)
		}
		if network.WANLoadBalanceType != nil {
			currentLB.Type = types.StringValue(*network.WANLoadBalanceType)
		}
		if network.WANLoadBalanceWeight != nil {
			currentLB.Weight = types.Int64Value(*network.WANLoadBalanceWeight)
		}
		if network.WANFailoverPriority != nil {
			currentLB.FailoverPriority = types.Int64Value(*network.WANFailoverPriority)
		}
		lbObj, d := types.ObjectValueFrom(ctx, currentLB.AttributeTypes(), currentLB)
		diags.Append(d...)
		model.LoadBalance = lbObj
	}

	// IGMP Settings — only populate if model already has it or API has data
	hasIGMPData := network.IGMPProxyFor != nil || network.IGMPProxyUpstream ||
		len(network.IGMPProxyDownstreamNetworkIDs) > 0
	if !model.IGMPProxy.IsNull() || hasIGMPData {
		var currentIGMP igmpProxyModel
		if !model.IGMPProxy.IsNull() && !model.IGMPProxy.IsUnknown() {
			d := model.IGMPProxy.As(ctx, &currentIGMP, basetypes.ObjectAsOptions{})
			diags.Append(d...)
		}
		if network.IGMPProxyFor != nil {
			currentIGMP.Downstream = types.StringValue(*network.IGMPProxyFor)
		}
		networkIDs := network.IGMPProxyDownstreamNetworkIDs
		if networkIDs == nil {
			networkIDs = []string{}
		}
		downstreamNetworkIDs, d := types.SetValueFrom(ctx, types.StringType, networkIDs)
		diags.Append(d...)
		currentIGMP.DownstreamNetworkIDs = downstreamNetworkIDs
		currentIGMP.Upstream = types.BoolValue(network.IGMPProxyUpstream)
		igmpObj, d := types.ObjectValueFrom(ctx, currentIGMP.AttributeTypes(), currentIGMP)
		diags.Append(d...)
		model.IGMPProxy = igmpObj
	}

	// Additional Settings
	model.ReportWANEvent = types.BoolValue(network.ReportWANEvent)
	// The controller omits `enabled` from WAN networks (Network 10.x has no
	// enable toggle for a WAN). Reading a missing key as false would plan
	// `enabled = false` on import and then send it, switching the uplink off
	// (#600). An explicit value from the controller wins; without one, a known
	// prior value (an explicit `enabled = false` included) is kept, and a model
	// that holds no value yet reads as true.
	switch {
	case network.Enabled != nil:
		model.Enabled = types.BoolValue(*network.Enabled)
	case model.Enabled.IsNull() || model.Enabled.IsUnknown():
		model.Enabled = types.BoolValue(true)
	}
	model.SettingPreference = types.StringPointerValue(network.SettingPreference)
	model.SLAID = types.StringPointerValue(network.WANSla)
	model.IPv6SettingPreference = types.StringPointerValue(network.IPV6SettingPreference)
	model.SingleNetworkLAN = types.StringPointerValue(network.SingleNetworkLan)
	model.MACOverrideEnabled = types.BoolValue(network.MACOverrideEnabled)
	model.InterfaceMTU = types.Int64PointerValue(network.InterfaceMtu)
	model.InterfaceMTUEnabled = types.BoolValue(network.InterfaceMtuEnabled)
	dsliteObj, d := types.ObjectValueFrom(ctx, wanDsliteModel{}.AttributeTypes(), wanDsliteModel{
		RemoteHost:     types.StringPointerValue(network.WANDsliteRemoteHost),
		RemoteHostAuto: types.BoolValue(network.WANDsliteRemoteHostAuto),
	})
	diags.Append(d...)
	model.Dslite = dsliteObj
	// The address leaves are Optional+Computed: the controller keeps "" for a WAN without a
	// static address, which reads as null.
	staticObj, d := types.ObjectValueFrom(ctx, wanStaticModel{}.AttributeTypes(), wanStaticModel{
		IP:      dnsAddrValue(network.WANIP),
		Netmask: dnsAddrValue(network.WANNetmask),
		Gateway: dnsAddrValue(network.WANGateway),
	})
	diags.Append(d...)
	model.Static = staticObj

	// Convert IP aliases to list
	if len(network.WANIPAliases) > 0 {
		ipAliasesValues := make([]attr.Value, len(network.WANIPAliases))
		for i, alias := range network.WANIPAliases {
			ipAliasesValues[i] = types.StringValue(alias)
		}
		model.IPAliases, diags = types.ListValue(types.StringType, ipAliasesValues)
	} else {
		model.IPAliases = types.ListNull(types.StringType)
	}

	// Provider Capabilities — only overwrite when API returns data
	if network.WANProviderCapabilities != nil &&
		(network.WANProviderCapabilities.DownloadKilobitsPerSecond != nil ||
			network.WANProviderCapabilities.UploadKilobitsPerSecond != nil) {
		providerCapsAttrTypes := map[string]attr.Type{
			"download_kilobits_per_second": types.Int64Type,
			"upload_kilobits_per_second":   types.Int64Type,
		}
		providerCapsValues := map[string]attr.Value{
			"download_kilobits_per_second": types.Int64PointerValue(
				network.WANProviderCapabilities.DownloadKilobitsPerSecond,
			),
			"upload_kilobits_per_second": types.Int64PointerValue(
				network.WANProviderCapabilities.UploadKilobitsPerSecond,
			),
		}
		var d diag.Diagnostics
		model.ProviderCapabilities, d = types.ObjectValue(
			providerCapsAttrTypes,
			providerCapsValues,
		)
		diags.Append(d...)
	}
	// If API returns nil, preserve existing model.ProviderCapabilities

	// Apply schema defaults for fields that are still null/unknown (handles import case
	// where there's no previous state to preserve).
	applyWANDefaults(model)

	return diags
}

// applyWANDefaults ensures fields that are still null or unknown have properly-typed values.
// For complex types (objects, lists), this sets typed null values so the framework can
// distinguish between "not configured" and "configured as empty" correctly.
// For scalar fields, unknown values are converted to null (which is valid for Computed
// fields). This prevents "unknown value after apply" errors.
func applyWANDefaults(model *wanResourceModel) {
	// Convert any remaining unknown scalars to null — unknown is not valid after apply.
	if model.Type.IsUnknown() {
		model.Type = types.StringNull()
	}
	if model.TypeV6.IsUnknown() {
		model.TypeV6 = types.StringNull()
	}
	if model.ReportWANEvent.IsUnknown() {
		model.ReportWANEvent = types.BoolNull()
	}
	if model.SLAID.IsUnknown() {
		model.SLAID = types.StringNull()
	}
	if model.Enabled.IsUnknown() {
		model.Enabled = types.BoolNull()
	}
	// Nested objects need properly-typed null values
	if model.EgressQoS.IsNull() || model.EgressQoS.IsUnknown() {
		model.EgressQoS = types.ObjectNull(egressQosModel{}.AttributeTypes())
	}
	if model.SmartQ.IsNull() || model.SmartQ.IsUnknown() {
		model.SmartQ = types.ObjectNull(smartqModel{}.AttributeTypes())
	}
	if model.Vlan.IsNull() || model.Vlan.IsUnknown() {
		model.Vlan = types.ObjectNull(vlanModel{}.AttributeTypes())
	}
	if model.ProviderCapabilities.IsNull() || model.ProviderCapabilities.IsUnknown() {
		model.ProviderCapabilities = types.ObjectNull(providerCapabilitiesModel{}.AttributeTypes())
	}
	if model.DNS.IsNull() || model.DNS.IsUnknown() {
		model.DNS = types.ObjectNull(dnsModel{}.AttributeTypes())
	}
	if model.DHCP.IsNull() || model.DHCP.IsUnknown() {
		model.DHCP = types.ObjectNull(dhcpWanModel{}.AttributeTypes())
	}
	if model.DHCPv6.IsNull() || model.DHCPv6.IsUnknown() {
		model.DHCPv6 = types.ObjectNull(dhcpv6WanModel{}.AttributeTypes())
	}
	if model.UPnP.IsNull() || model.UPnP.IsUnknown() {
		model.UPnP = types.ObjectNull(upnpModel{}.AttributeTypes())
	}
	if model.LoadBalance.IsNull() || model.LoadBalance.IsUnknown() {
		model.LoadBalance = types.ObjectNull(loadBalanceModel{}.AttributeTypes())
	}
	if model.IGMPProxy.IsNull() || model.IGMPProxy.IsUnknown() {
		model.IGMPProxy = types.ObjectNull(igmpProxyModel{}.AttributeTypes())
	}
	if model.Dslite.IsNull() || model.Dslite.IsUnknown() {
		model.Dslite = types.ObjectNull(wanDsliteModel{}.AttributeTypes())
	}
	if model.Static.IsNull() || model.Static.IsUnknown() {
		model.Static = types.ObjectNull(wanStaticModel{}.AttributeTypes())
	}
	// List types need properly-typed null values
	if model.IPAliases.IsNull() || model.IPAliases.IsUnknown() {
		model.IPAliases = types.ListNull(types.StringType)
	}
}

// ListResourceConfigSchema implements [list.ListResource].
func (r *wanResource) ListResourceConfigSchema(
	_ context.Context,
	_ list.ListResourceSchemaRequest,
	resp *list.ListResourceSchemaResponse,
) {
	resp.Schema = listschema.Schema{
		MarkdownDescription: "List WAN networks in a site.",
		Attributes: map[string]listschema.Attribute{
			"site": listschema.StringAttribute{
				MarkdownDescription: "The name of the site to list WAN networks from.",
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
func (r *wanResource) List(
	ctx context.Context,
	req list.ListRequest,
	stream *list.ListResultsStream,
) {
	var config wanListConfigModel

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
	var filters []wanListFilterModel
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
		d.AddError("Error Listing WAN Networks", "Could not list WAN networks: "+err.Error())
		stream.Results = list.ListResultsStreamDiagnostics(d)
		return
	}

	stream.Results = func(push func(list.ListResult) bool) {
		for _, network := range networks {
			// Filter to only WAN networks.
			if network.Purpose != unifi.PurposeWAN || network.WANNetworkGroup == nil {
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
				result.Identity.Set(ctx, wanIdentityModel{
					ID:   types.StringValue(network.ID),
					Site: types.StringValue(site),
				})...,
			)

			// Convert to model.
			var model wanResourceModel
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
