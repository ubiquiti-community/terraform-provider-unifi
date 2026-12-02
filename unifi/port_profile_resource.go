package unifi

import (
	"context"
	"fmt"
	"time"

	"github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework-timetypes/timetypes"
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
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/objectplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/setplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/ubiquiti-community/go-unifi/unifi"
	"github.com/ubiquiti-community/terraform-provider-unifi/unifi/planmodifiers"
	"github.com/ubiquiti-community/terraform-provider-unifi/unifi/util"
	"github.com/ubiquiti-community/terraform-provider-unifi/unifi/validators"
)

// Ensure provider defined types fully satisfy framework interfaces.
var (
	_ resource.Resource                 = &portProfileResource{}
	_ resource.ResourceWithImportState  = &portProfileResource{}
	_ resource.ResourceWithIdentity     = &portProfileResource{}
	_ resource.ResourceWithUpgradeState = &portProfileResource{}
	_ resource.ResourceWithModifyPlan   = &portProfileResource{}
)

// Ensure provider defined types fully satisfy list interfaces.
var (
	_ list.ListResource              = &portProfileResource{}
	_ list.ListResourceWithConfigure = &portProfileResource{}
)

func NewPortProfileFrameworkResource() resource.Resource {
	return &portProfileResource{}
}

func NewPortProfileListResource() list.ListResource {
	return &portProfileResource{}
}

// portProfileResource defines the resource implementation.
type portProfileResource struct {
	client *Client
}

// portProfileIdentityModel describes the resource identity data model.
type portProfileIdentityModel struct {
	ID   types.String `tfsdk:"id"`
	Site types.String `tfsdk:"site"`
}

// portProfileListConfigModel describes the list configuration model.
type portProfileListConfigModel struct {
	Site   types.String `tfsdk:"site"`
	Filter types.List   `tfsdk:"filter"`
}

// portProfileListFilterModel represents a single name/value filter entry.
type portProfileListFilterModel struct {
	Name  types.String `tfsdk:"name"`
	Value types.String `tfsdk:"value"`
}

// portProfileResourceModel describes the resource data model.
type portProfileResourceModel struct {
	ID                        types.String   `tfsdk:"id"`
	Site                      types.String   `tfsdk:"site"`
	Autoneg                   types.Bool     `tfsdk:"autoneg"`
	Dot1X                     types.Object   `tfsdk:"dot1x"`
	EgressRateLimit           types.Object   `tfsdk:"egress_rate_limit"`
	Forward                   types.String   `tfsdk:"forward"`
	FullDuplex                types.Bool     `tfsdk:"full_duplex"`
	Isolation                 types.Bool     `tfsdk:"isolation"`
	Lldpmed                   types.Object   `tfsdk:"lldpmed"`
	NativeNetworkConfID       types.String   `tfsdk:"native_networkconf_id"`
	Name                      types.String   `tfsdk:"name"`
	OpMode                    types.String   `tfsdk:"op_mode"`
	PoeMode                   types.String   `tfsdk:"poe_mode"`
	PortSecurity              types.Object   `tfsdk:"port_security"`
	PriorityQueue1Level       types.Int64    `tfsdk:"priority_queue1_level"`
	PriorityQueue2Level       types.Int64    `tfsdk:"priority_queue2_level"`
	PriorityQueue3Level       types.Int64    `tfsdk:"priority_queue3_level"`
	PriorityQueue4Level       types.Int64    `tfsdk:"priority_queue4_level"`
	Speed                     types.Int64    `tfsdk:"speed"`
	Stormctrl                 types.Object   `tfsdk:"stormctrl"`
	STPPortMode               types.Bool     `tfsdk:"stp_port_mode"`
	TaggedNetworkConfIDs      types.Set      `tfsdk:"tagged_networkconf_ids"`
	VoiceNetworkConfID        types.String   `tfsdk:"voice_networkconf_id"`
	ExcludedNetworkConfIDs    types.Set      `tfsdk:"excluded_networkconf_ids"`
	MulticastRouterNetworkIDs types.Set      `tfsdk:"multicast_router_networkconf_ids"`
	TaggedVLANMgmt            types.String   `tfsdk:"tagged_vlan_mgmt"`
	FecMode                   types.String   `tfsdk:"fec_mode"`
	SettingPreference         types.String   `tfsdk:"setting_preference"`
	PortKeepaliveEnabled      types.Bool     `tfsdk:"port_keepalive_enabled"`
	STPBPDUGuardEnabled       types.Bool     `tfsdk:"stp_bpdu_guard_enabled"`
	STPEdgeState              types.String   `tfsdk:"stp_edge_state"`
	STPUplink                 types.Bool     `tfsdk:"stp_uplink"`
	MulticastRouterMode       types.String   `tfsdk:"multicast_router_mode"`
	EEEEnabled                types.Bool     `tfsdk:"eee_enabled"`
	FlowControlEnabled        types.Bool     `tfsdk:"flow_control_enabled"`
	LinkDebounce              types.Object   `tfsdk:"link_debounce"`
	StablePortEnabled         types.Bool     `tfsdk:"stable_port_enabled"`
	PTPEnabled                types.Bool     `tfsdk:"precision_time_protocol_enabled"`
	QOSProfile                types.Object   `tfsdk:"qos_profile"`
	Timeouts                  timeouts.Value `tfsdk:"timeouts"`
}

// portProfilePortSecurityModel is the `port_security` nested object. The MAC
// allow-list is a Set here (it is a List on unifi_device.port_override).
type portProfilePortSecurityModel struct {
	Enabled    types.Bool `tfsdk:"enabled"`
	MACAddress types.Set  `tfsdk:"mac_address"`
}

func portProfilePortSecurityAttrTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"enabled":     types.BoolType,
		"mac_address": types.SetType{ElemType: types.StringType},
	}
}

// Object-level defaults for dot1x and lldpmed reproduce the values the flat
// attributes used to send when the practitioner left the group out of
// configuration, so the request body on create is unchanged by the nesting.
//
// egress_rate_limit, port_security and stormctrl deliberately have NO object
// default: their value leaves (kbps, mac_address, level, rate) are omitempty
// on the wire, so the controller keeps a residual value after they are unset.
// Those leaves are Optional+Computed and the groups resolve from the
// controller, exactly like unifi_device.port_override; disable a feature with
// `enabled = false` rather than by removing the block.
//
// Their leaves carry no Defaults either, and the groups use
// objectplanmodifier.UseStateForUnknown: the framework applies a nested
// leaf's Default even when the parent object is null in configuration, which
// manufactures a transient diff whenever the controller value differs from
// the default (e.g. bcast.enabled = true) and re-plans every computed
// attribute of the resource on every run.

// portProfileDot1xDefault and portProfileLldpmedDefault are create-time
// shapes, applied by ModifyPlan to a new profile that leaves the group out.
// They used to be schema Defaults, which the framework applies before any plan
// modifier runs: every adopted profile whose configuration left the group out
// planned these constants over the controller's 802.1X and LLDP-MED settings
// (#544). On update the groups keep the controller's object.
func portProfileDot1xDefault() types.Object {
	return types.ObjectValueMust(portDot1xAttrTypes(), map[string]attr.Value{
		"ctrl":         types.StringValue("force_authorized"),
		"idle_timeout": timetypes.NewGoDurationValue(5 * time.Minute),
	})
}

func portProfileLldpmedDefault() types.Object {
	return types.ObjectValueMust(portLldpmedAttrTypes(), map[string]attr.Value{
		"enabled":        types.BoolValue(true),
		"notify_enabled": types.BoolNull(),
	})
}

// portProfileBoolAttribute is an Optional+Computed boolean that keeps the
// controller's value when configuration leaves it out.
func portProfileBoolAttribute(description string) schema.BoolAttribute {
	return schema.BoolAttribute{
		Description: description + " Taken from the controller when not set.",
		Optional:    true,
		Computed:    true,
		PlanModifiers: []planmodifier.Bool{
			boolplanmodifier.UseStateForUnknown(),
		},
	}
}

// portProfileStormctrlSchema is the `stormctrl` nested attribute.
func portProfileStormctrlSchema() schema.SingleNestedAttribute {
	class := func(kind string) schema.SingleNestedAttribute {
		return schema.SingleNestedAttribute{
			Description: kind + " Storm Control for the port profile.",
			Optional:    true,
			Computed:    true,
			PlanModifiers: []planmodifier.Object{
				objectplanmodifier.UseStateForUnknown(),
			},
			Attributes: map[string]schema.Attribute{
				"enabled": schema.BoolAttribute{
					Description: "Enable " + kind + " Storm Control for the port profile. Computed from the controller when not set.",
					Optional:    true,
					Computed:    true,
				},
				"level": schema.Int64Attribute{
					Description: "The " + kind + " Storm Control level for the port profile. Can be between 0 and 100.",
					Optional:    true,
					Computed:    true,
					Validators: []validator.Int64{
						int64validator.Between(0, 100),
						int64validator.ConflictsWith(
							path.MatchRelative().AtParent().AtName("rate"),
						),
					},
				},
				"rate": schema.Int64Attribute{
					Description: "The " + kind + " Storm Control rate for the port profile. Can be between 0 and 14880000.",
					Optional:    true,
					Computed:    true,
					Validators: []validator.Int64{
						int64validator.Between(0, 14880000),
						int64validator.ConflictsWith(
							path.MatchRelative().AtParent().AtName("level"),
						),
					},
				},
			},
		}
	}
	return schema.SingleNestedAttribute{
		Description: "Storm Control settings for the port profile. Computed from the controller when not set; disable a class with `enabled = false` rather than by removing the block.",
		Optional:    true,
		Computed:    true,
		PlanModifiers: []planmodifier.Object{
			objectplanmodifier.UseStateForUnknown(),
		},
		Attributes: map[string]schema.Attribute{
			"type": schema.StringAttribute{
				Description: "The type of Storm Control to use for the port profile. Can be `level` or `rate`.",
				Optional:    true,
				Computed:    true,
				Validators: []validator.String{
					stringvalidator.OneOf("level", "rate"),
				},
			},
			"bcast": class("broadcast"),
			"mcast": class("multicast"),
			"ucast": class("unknown unicast"),
		},
	}
}

func (r *portProfileResource) Metadata(
	ctx context.Context,
	req resource.MetadataRequest,
	resp *resource.MetadataResponse,
) {
	resp.TypeName = req.ProviderTypeName + "_port_profile"
}

// IdentitySchema implements [resource.ResourceWithIdentity].
func (r *portProfileResource) IdentitySchema(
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
func (r *portProfileResource) UpgradeIdentity(
	_ context.Context,
) map[int64]resource.IdentityUpgrader {
	return siteIdentityUpgraders(func() *Client { return r.client })
}

func (r *portProfileResource) Schema(
	ctx context.Context,
	req resource.SchemaRequest,
	resp *resource.SchemaResponse,
) {
	resp.Schema = schema.Schema{
		// v1: dot1x_idle_timeout changed from Int64 (seconds) to a GoDuration string.
		// v2: prefixed attributes bundled into nested objects (dot1x,
		//     egress_rate_limit, lldpmed, port_security, stormctrl). See UpgradeState.
		Version:     2,
		Description: "`unifi_port_profile` manages a port profile for use on network switches.",

		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description: "The ID of the port profile.",
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"site": schema.StringAttribute{
				Description: "The name of the site to associate the port profile with.",
				Computed:    true,
				Optional:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"autoneg": schema.BoolAttribute{
				Description: "Enable link auto negotiation for the port profile. When set to `true` this overrides `speed`. " +
					"Defaults to `true` for a newly created profile; an existing profile keeps the controller's value.",
				Optional: true,
				Computed: true,
				// Always on the wire (go-unifi sends false for an unset bool), so a
				// new profile still needs the old `true` (#544).
				PlanModifiers: []planmodifier.Bool{
					planmodifiers.BoolDefaultOnCreateKeepNull(true),
				},
			},
			"dot1x": schema.SingleNestedAttribute{
				Description: "802.1X port authentication settings for the port profile. Taken from the controller when not set.",
				Optional:    true,
				Computed:    true,
				PlanModifiers: []planmodifier.Object{
					objectplanmodifier.UseStateForUnknown(),
				},
				Attributes: map[string]schema.Attribute{
					"ctrl": schema.StringAttribute{
						Description: "The type of 802.1X control to use. Can be `auto`, `force_authorized`, `force_unauthorized`, `mac_based` or `multi_host`. " +
							"Defaults to `force_authorized` for a newly created profile; an existing profile keeps the controller's value.",
						Optional: true,
						Computed: true,
						PlanModifiers: []planmodifier.String{
							planmodifiers.StringDefaultOnCreate("force_authorized"),
						},
						Validators: []validator.String{
							stringvalidator.OneOf(
								"auto",
								"force_authorized",
								"force_unauthorized",
								"mac_based",
								"multi_host",
							),
						},
					},
					"idle_timeout": schema.StringAttribute{
						Description: "The idle timeout to use when using MAC Based 802.1X control, as a " +
							"Go duration string (e.g. `5m`, `300s`). Defaults to `5m0s` for a newly " +
							"created profile; an existing profile keeps the controller's value, which " +
							"may be none.",
						CustomType: timetypes.GoDurationType{},
						Optional:   true,
						Computed:   true,
						PlanModifiers: []planmodifier.String{
							planmodifiers.StringDefaultOnCreateKeepNull("5m0s"),
						},
						Validators: []validator.String{
							validators.GoDurationBetween(0, 65535*time.Second),
							validators.GoDurationMultipleOf(time.Second),
						},
					},
				},
			},
			"egress_rate_limit": schema.SingleNestedAttribute{
				Description: "Egress rate limiting for the port profile. Computed from the controller when not set; disable with `enabled = false` rather than by removing the block.",
				Optional:    true,
				Computed:    true,
				PlanModifiers: []planmodifier.Object{
					objectplanmodifier.UseStateForUnknown(),
				},
				Attributes: map[string]schema.Attribute{
					"enabled": schema.BoolAttribute{
						Description: "Enable egress rate limiting for the port profile. Computed from the controller when not set.",
						Optional:    true,
						Computed:    true,
					},
					"kbps": schema.Int64Attribute{
						Description: "The egress rate limit, in kbps, for the port profile. Can be between `64` and `9999999`.",
						Optional:    true,
						Computed:    true,
						Validators: []validator.Int64{
							int64validator.Between(64, 9999999),
						},
					},
				},
			},
			"forward": schema.StringAttribute{
				Description: "The type forwarding to use for the port profile. Can be " +
					"`all`, `native`, `customize` or `disabled`. When unset it follows " +
					"`tagged_vlan_mgmt`, which is what the controller stores for that mode: " +
					"`all` for `auto`, `native` for `block_all`, `customize` for `custom`. " +
					"`customize` requires a native network that carries a VLAN id, unless " +
					"`tagged_vlan_mgmt` is `custom`: otherwise the controller silently stores " +
					"`all` for a profile whose native network is untagged, which the provider " +
					"rejects at plan time rather than letting the apply leave the resource tainted. " +
					"An unchanged imported profile is allowed because no write is planned.",
				Optional: true,
				Computed: true,
				Validators: []validator.String{
					stringvalidator.OneOf("all", "native", "customize", "disabled"),
				},
			},
			"full_duplex": schema.BoolAttribute{
				Description: "Enable full duplex for the port profile. Taken from the controller when not set.",
				Optional:    true,
				Computed:    true,
				PlanModifiers: []planmodifier.Bool{
					boolplanmodifier.UseStateForUnknown(),
				},
			},
			"isolation": schema.BoolAttribute{
				Description: "Enable port isolation for the port profile. Taken from the controller when not set.",
				Optional:    true,
				Computed:    true,
				PlanModifiers: []planmodifier.Bool{
					boolplanmodifier.UseStateForUnknown(),
				},
			},
			"lldpmed": schema.SingleNestedAttribute{
				Description: "LLDP-MED settings for the port profile. Taken from the controller when not set.",
				Optional:    true,
				Computed:    true,
				PlanModifiers: []planmodifier.Object{
					objectplanmodifier.UseStateForUnknown(),
				},
				Attributes: map[string]schema.Attribute{
					"enabled": schema.BoolAttribute{
						Description: "Enable LLDP-MED for the port profile. Defaults to `true` for a newly " +
							"created profile; an existing profile keeps the controller's value.",
						Optional: true,
						Computed: true,
					},
					"notify_enabled": schema.BoolAttribute{
						Description: "Enable LLDP-MED topology change notifications for the port profile.",
						Optional:    true,
					},
				},
			},
			"native_networkconf_id": schema.StringAttribute{
				Description: "The ID of network to use as the main (native/untagged) network on the port profile. Assigned by the controller if not set.",
				Optional:    true,
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"name": schema.StringAttribute{
				Description: "The name of the port profile.",
				Optional:    true,
			},
			"op_mode": schema.StringAttribute{
				Description: "The operation mode for the port profile. Can only be `switch`",
				Optional:    true,
				Computed:    true,
				// Kept (#544): `switch` is the only value a port profile takes
				// (Read maps an absent op_mode to it), so the Default cannot
				// overwrite a different controller value.
				Default: stringdefault.StaticString("switch"),
				Validators: []validator.String{
					stringvalidator.OneOf("switch"),
				},
			},
			"poe_mode": schema.StringAttribute{
				Description: "The POE mode for the port profile. Can be one of `auto`, `passv24`, `passthrough` or `off`.",
				Optional:    true,
				Validators: []validator.String{
					stringvalidator.OneOf("auto", "passv24", "passthrough", "off"),
				},
			},
			"port_security": schema.SingleNestedAttribute{
				Description: "Port security (MAC allow-list) settings for the port profile. Computed from the controller when not set; disable with `enabled = false` rather than by removing the block.",
				Optional:    true,
				Computed:    true,
				PlanModifiers: []planmodifier.Object{
					objectplanmodifier.UseStateForUnknown(),
				},
				Attributes: map[string]schema.Attribute{
					"enabled": schema.BoolAttribute{
						Description: "Enable port security for the port profile. Computed from the controller when not set.",
						Optional:    true,
						Computed:    true,
					},
					"mac_address": schema.SetAttribute{
						Description: "The MAC addresses associated with the port security for the port profile.",
						Optional:    true,
						Computed:    true,
						ElementType: types.StringType,
					},
				},
			},
			"priority_queue1_level": schema.Int64Attribute{
				Description: "The priority queue 1 level for the port profile. Can be between 0 and 100.",
				Optional:    true,
				Validators: []validator.Int64{
					int64validator.Between(0, 100),
				},
			},
			"priority_queue2_level": schema.Int64Attribute{
				Description: "The priority queue 2 level for the port profile. Can be between 0 and 100.",
				Optional:    true,
				Validators: []validator.Int64{
					int64validator.Between(0, 100),
				},
			},
			"priority_queue3_level": schema.Int64Attribute{
				Description: "The priority queue 3 level for the port profile. Can be between 0 and 100.",
				Optional:    true,
				Validators: []validator.Int64{
					int64validator.Between(0, 100),
				},
			},
			"priority_queue4_level": schema.Int64Attribute{
				Description: "The priority queue 4 level for the port profile. Can be between 0 and 100.",
				Optional:    true,
				Validators: []validator.Int64{
					int64validator.Between(0, 100),
				},
			},
			"speed": schema.Int64Attribute{
				Description: "The link speed to set for the port profile. Can be one of `10`, `100`, `1000`, `2500`, `5000`, `10000`, `20000`, `25000`, `40000`, `50000` or `100000`",
				Optional:    true,
				Validators: []validator.Int64{
					int64validator.OneOf(
						10,
						100,
						1000,
						2500,
						5000,
						10000,
						20000,
						25000,
						40000,
						50000,
						100000,
					),
				},
			},
			"stormctrl": portProfileStormctrlSchema(),
			"stp_port_mode": schema.BoolAttribute{
				Description: "Enable Spanning Tree Protocol (STP) for the port profile. Computed from the controller when not set.",
				Optional:    true,
				Computed:    true,
				PlanModifiers: []planmodifier.Bool{
					boolplanmodifier.UseStateForUnknown(),
				},
			},
			"tagged_networkconf_ids": schema.SetAttribute{
				Description: "The IDs of networks to tag traffic with for the port profile.",
				Optional:    true,
				ElementType: types.StringType,
			},
			"voice_networkconf_id": schema.StringAttribute{
				Description: "The ID of network to use for voice traffic for the port profile.",
				Optional:    true,
			},
			"excluded_networkconf_ids": schema.SetAttribute{
				Description: "The IDs of networks excluded from the port profile (used when `tagged_vlan_mgmt` is `custom`). Computed from the controller when not set.",
				Optional:    true,
				Computed:    true,
				ElementType: types.StringType,
				PlanModifiers: []planmodifier.Set{
					setplanmodifier.UseStateForUnknown(),
				},
			},
			"multicast_router_networkconf_ids": schema.SetAttribute{
				Description: "The IDs of networks on which the port is a multicast router port, used when " +
					"`multicast_router_mode` is `CUSTOM`. Each network needs IGMP snooping.",
				Optional:    true,
				ElementType: types.StringType,
			},
			"tagged_vlan_mgmt": schema.StringAttribute{
				Description: "How tagged VLANs are managed on the port. Can be `auto`, `block_all`, or `custom`.",
				Optional:    true,
				Computed:    true,
				Validators: []validator.String{
					stringvalidator.OneOf("auto", "block_all", "custom"),
				},
			},
			"fec_mode": schema.StringAttribute{
				Description: "Forward Error Correction mode. Can be `rs-fec`, `fc-fec`, `default`, or `disabled`.",
				Optional:    true,
				Validators: []validator.String{
					stringvalidator.OneOf("rs-fec", "fc-fec", "default", "disabled"),
				},
			},
			"setting_preference": schema.StringAttribute{
				Description: "Whether the port profile settings are managed automatically or manually. Can be `auto` or `manual`.",
				Optional:    true,
				Computed:    true,
				Validators: []validator.String{
					stringvalidator.OneOf("auto", "manual"),
				},
			},
			"port_keepalive_enabled": schema.BoolAttribute{
				Description: "Enable port keepalive for the port profile. Taken from the controller when not set.",
				Optional:    true,
				Computed:    true,
				PlanModifiers: []planmodifier.Bool{
					boolplanmodifier.UseStateForUnknown(),
				},
			},
			"stp_bpdu_guard_enabled": portProfileBoolAttribute(
				"Enable BPDU Guard: the switch shuts the port down if it receives STP BPDUs (a switch " +
					"behind it), and the port stays down until it is re-enabled by hand. For ports facing end " +
					"devices, typically with `stp_edge_state = \"enabled\"`; the UI does not offer it on an " +
					"`stp_uplink` port.",
			),
			"stp_edge_state": schema.StringAttribute{
				Description: "STP edge port mode: `enabled` (the UI's STP Edge: the port forwards as soon as " +
					"its link comes up and takes no part in STP convergence, for end devices) or `disabled`. " +
					"Taken from the controller when not set; a profile that never set it uses the switch's " +
					"Auto STP Edge and reads as null. Once set, the controller only accepts `enabled` or " +
					"`disabled`: it cannot be returned to Auto STP Edge through the API.",
				Optional: true,
				Computed: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
				Validators: []validator.String{
					stringvalidator.OneOf("enabled", "disabled"),
				},
			},
			"stp_uplink": portProfileBoolAttribute(
				"Mark the port as the preferred STP uplink (the UI's STP Uplink): on a non-root switch, " +
					"the port STP keeps forwarding when it blocks redundant paths.",
			),
			"multicast_router_mode": schema.StringAttribute{
				Description: "Multicast router port mode (the UI's Multicast Router Port, with IGMP " +
					"snooping): `NONE`, `ALL` (a multicast router port on every network of the port) or " +
					"`CUSTOM` (on the networks in `multicast_router_networkconf_ids`, each of which needs " +
					"IGMP snooping; the controller rejects the profile otherwise). Taken from the controller " +
					"when not set; once set, it cannot be returned to unset, use `NONE`.",
				Optional: true,
				Computed: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
				Validators: []validator.String{
					stringvalidator.OneOf("ALL", "CUSTOM", "NONE"),
				},
			},
			"eee_enabled": portProfileBoolAttribute(
				"Enable Energy Efficient Ethernet (802.3az): the link enters a low-power state when traffic " +
					"is low. The UI does not offer it together with a Pro AV `qos_profile`.",
			),
			"flow_control_enabled": portProfileBoolAttribute(
				"Enable flow control (802.3x pause frames).",
			),
			"link_debounce": portLinkDebounceSchema("port profile"),
			"stable_port_enabled": portProfileBoolAttribute(
				"The controller's `stable_port_enabled` setting. Network 11.0 defines it for port profiles " +
					"but does not show it in its UI.",
			),
			"precision_time_protocol_enabled": portProfileBoolAttribute(
				"Enable Precision Time Protocol (PTP) on the port, for AV timing (AES67, SMPTE ST 2110). " +
					"It needs PTP enabled in the switch's settings, and does not run over aggregated ports.",
			),
			"qos_profile": portQOSProfileSchema("port profile", portQOSProfileModes),
			"timeouts": timeouts.Attributes(
				ctx,
				timeouts.Opts{Create: true, Read: true, Update: true, Delete: true},
			),
		},
	}
}

// UpgradeState migrates prior port profile state to the current schema version.
//
//	v0 -> current: dot1x_idle_timeout changed from integer seconds to a
//	    GoDuration string.
//	v1 -> current: the flat dot1x_*, egress_rate_limit_*, lldpmed_*,
//	    port_security_* and stormctrl_* attributes moved into nested objects
//	    (see nestPortGroupState, shared with unifi_device.port_override).
func (r *portProfileResource) UpgradeState(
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
						nestPortGroupState(state)
					},
				)
				if err != nil {
					resp.Diagnostics.AddError("Failed to upgrade port profile state", err.Error())
					return
				}
				resp.DynamicValue = dv
			},
		}
	}

	return map[int64]resource.StateUpgrader{
		0: upgrader(func(state map[string]any) {
			util.SetDurationField(state, "dot1x_idle_timeout", time.Second)
		}),
		1: upgrader(func(map[string]any) {}),
	}
}

func (r *portProfileResource) Configure(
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

func (r *portProfileResource) Create(
	ctx context.Context,
	req resource.CreateRequest,
	resp *resource.CreateResponse,
) {
	var plan portProfileResourceModel
	diags := req.Plan.Get(ctx, &plan)
	resp.Diagnostics.Append(diags...)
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

	site := plan.Site.ValueString()
	if site == "" {
		site = r.client.Site
	}

	// #383 made go-unifi always serialize native_networkconf_id (no omitempty)
	// so an explicit "" can clear the native network. On create with the
	// attribute unset (unknown), that would send "" — which some controllers
	// (e.g. Network 10.0 demo mode) store as-is and answer by flipping forward
	// to "customize" instead of auto-assigning the default network. Resolve the
	// site's default network up front so the create body carries the same
	// concrete native ID the controller would have auto-assigned.
	// Unknown covers both omitted and explicitly-null config (the attribute is
	// Optional+Computed); the null check is defensive so an explicit null can
	// never fall through and serialize as a clearing "".
	if plan.NativeNetworkConfID.IsUnknown() || plan.NativeNetworkConfID.IsNull() {
		defaultNetworkID, d := r.defaultNativeNetworkID(ctx, site)
		resp.Diagnostics.Append(d...)
		if resp.Diagnostics.HasError() {
			return
		}
		plan.NativeNetworkConfID = types.StringValue(defaultNetworkID)
	}

	// Convert model to API request
	portProfile, convDiags := r.modelToAPIPortProfile(ctx, &plan)
	resp.Diagnostics.Append(convDiags...)
	if resp.Diagnostics.HasError() {
		return
	}

	apiPortProfile, err := r.client.CreatePortProfile(ctx, site, portProfile)
	if err != nil {
		resp.Diagnostics.AddError(
			"Error Creating Port Profile",
			fmt.Sprintf("Could not create port profile: %s", err),
		)
		return
	}

	// Set state
	plan.ID = types.StringValue(apiPortProfile.ID)
	plan.Site = types.StringValue(site)
	resp.Diagnostics.Append(r.portProfileToModel(ctx, apiPortProfile, &plan, site)...)

	resp.Diagnostics.Append(resp.Identity.Set(ctx, portProfileIdentityModel{
		ID:   plan.ID,
		Site: plan.Site,
	})...)
	diags = resp.State.Set(ctx, plan)
	resp.Diagnostics.Append(diags...)
}

func (r *portProfileResource) Read(
	ctx context.Context,
	req resource.ReadRequest,
	resp *resource.ReadResponse,
) {
	var state portProfileResourceModel
	diags := req.State.Get(ctx, &state)
	resp.Diagnostics.Append(diags...)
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

	// Fall back to the resource identity when the state carries no ID (e.g.
	// old states, or a state written by an identity-based import).
	if state.ID.IsNull() || state.ID.IsUnknown() {
		if req.Identity != nil && !req.Identity.Raw.IsFullyNull() {
			var identity portProfileIdentityModel
			resp.Diagnostics.Append(req.Identity.Get(ctx, &identity)...)
			if resp.Diagnostics.HasError() {
				return
			}
			state.ID = identity.ID
			if (state.Site.IsNull() || state.Site.IsUnknown()) &&
				identity.Site.ValueString() != "" {
				state.Site = identity.Site
			}
		}
	}

	id := state.ID.ValueString()
	site := state.Site.ValueString()
	if site == "" {
		site = r.client.Site
	}

	portProfile, err := r.client.GetPortProfile(ctx, site, id)
	if err != nil {
		if _, ok := err.(*unifi.NotFoundError); ok {
			removeResourceOnRead(
				ctx,
				resp,
				portProfileIdentityModel{ID: state.ID, Site: state.Site},
			)
			return
		}
		resp.Diagnostics.AddError(
			"Error Reading Port Profile",
			fmt.Sprintf("Could not read port profile %s: %s", id, err),
		)
		return
	}

	// Update state from API response
	resp.Diagnostics.Append(r.portProfileToModel(ctx, portProfile, &state, site)...)

	// A stored identity must be passed through unchanged: Terraform treats
	// any modification of a non-null identity (including filling a null
	// attribute) as an error. Only derive identity from state when none exists.
	if req.Identity == nil || req.Identity.Raw.IsFullyNull() {
		resp.Diagnostics.Append(resp.Identity.Set(ctx, portProfileIdentityModel{
			ID:   state.ID,
			Site: state.Site,
		})...)
	}
	diags = resp.State.Set(ctx, state)
	resp.Diagnostics.Append(diags...)
}

func (r *portProfileResource) Update(
	ctx context.Context,
	req resource.UpdateRequest,
	resp *resource.UpdateResponse,
) {
	var plan portProfileResourceModel
	diags := req.Plan.Get(ctx, &plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	var state portProfileResourceModel
	diags = req.State.Get(ctx, &state)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	updateTimeout, timeoutDiags := plan.Timeouts.Update(ctx, 20*time.Minute)
	resp.Diagnostics.Append(timeoutDiags...)
	if resp.Diagnostics.HasError() {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, updateTimeout)
	defer cancel()

	site := plan.Site.ValueString()
	if site == "" {
		site = r.client.Site
	}

	id := state.ID.ValueString()

	// Read current port profile and merge with planned changes
	currentPortProfile, err := r.client.GetPortProfile(ctx, site, id)
	if err != nil {
		resp.Diagnostics.AddError(
			"Error Reading Port Profile for Update",
			fmt.Sprintf("Could not read port profile %s for update: %s", id, err),
		)
		return
	}

	// Apply current API values to state
	r.setResourceData(ctx, currentPortProfile, &state, site)

	// Apply plan changes to the state (merge pattern)
	r.applyPlanToState(ctx, &plan, &state)

	// Convert updated state to API request
	portProfile, convDiags := r.modelToAPIPortProfile(ctx, &state)
	resp.Diagnostics.Append(convDiags...)
	if resp.Diagnostics.HasError() {
		return
	}

	portProfile.ID = id
	portProfile.SiteID = site
	carryUnexposedPortProfileFields(currentPortProfile, portProfile)

	apiPortProfile, err := r.client.UpdatePortProfile(ctx, site, portProfile)
	if err != nil {
		resp.Diagnostics.AddError(
			"Error Updating Port Profile",
			fmt.Sprintf("Could not update port profile %s: %s", id, err),
		)
		return
	}

	// Update state from API response
	resp.Diagnostics.Append(r.portProfileToModel(ctx, apiPortProfile, &state, site)...)

	state.Timeouts = plan.Timeouts

	// A stored identity must be passed through unchanged: Terraform treats
	// any modification of a non-null identity (including filling a null
	// attribute) as an error. Only derive identity from state when none exists.
	if req.Identity == nil || req.Identity.Raw.IsFullyNull() {
		resp.Diagnostics.Append(resp.Identity.Set(ctx, portProfileIdentityModel{
			ID:   state.ID,
			Site: state.Site,
		})...)
	}
	diags = resp.State.Set(ctx, state)
	resp.Diagnostics.Append(diags...)
}

func (r *portProfileResource) Delete(
	ctx context.Context,
	req resource.DeleteRequest,
	resp *resource.DeleteResponse,
) {
	var state portProfileResourceModel
	diags := req.State.Get(ctx, &state)
	resp.Diagnostics.Append(diags...)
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

	id := state.ID.ValueString()
	site := state.Site.ValueString()
	if site == "" {
		site = r.client.Site
	}

	err := r.client.DeletePortProfile(ctx, site, id)
	if err != nil {
		if _, ok := err.(*unifi.NotFoundError); ok {
			return
		}
		resp.Diagnostics.AddError(
			"Error Deleting Port Profile",
			fmt.Sprintf("Could not delete port profile %s: %s", id, err),
		)
		return
	}
}

func (r *portProfileResource) ImportState(
	ctx context.Context,
	req resource.ImportStateRequest,
	resp *resource.ImportStateResponse,
) {
	// Import by resource identity (import block with identity, Terraform 1.12+).
	if req.ID == "" {
		var identity portProfileIdentityModel
		resp.Diagnostics.Append(req.Identity.Get(ctx, &identity)...)
		if resp.Diagnostics.HasError() {
			return
		}
		resp.Diagnostics.Append(
			resp.State.SetAttribute(ctx, path.Root("id"), identity.ID)...)
		if identity.Site.ValueString() != "" {
			resp.Diagnostics.Append(
				resp.State.SetAttribute(ctx, path.Root("site"), identity.Site)...)
		}
		return
	}

	// Import by ID string: "id" or "site:id".
	idParts, diags := util.ParseImportID(req.ID, 1, 2)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	if site := idParts["site"]; site != "" {
		resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("site"), site)...)
		resp.Diagnostics.Append(resp.Identity.SetAttribute(ctx, path.Root("site"), site)...)
	}

	if id := idParts["id"]; id != "" {
		resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), id)...)
		resp.Diagnostics.Append(resp.Identity.SetAttribute(ctx, path.Root("id"), id)...)
	}
}

// Helper methods

// defaultNativeNetworkID returns the network the controller would auto-assign
// as a port profile's native network: the site's default (undeletable)
// corporate network, falling back to the first corporate network.
// ModifyPlan rejects forward = "customize" on a profile whose native network
// has no VLAN id. The controller accepts such a write and then stores
// forward = "all" instead, so the post-apply read disagrees with the plan:
// Create fails with "Provider produced inconsistent result after apply", leaves
// the resource tainted, and every later apply destroys, recreates and fails
// identically - the configuration can never converge (#496).
//
// Failing at plan time with the reason is the only outcome that lets the
// operator act. Adopting the controller's value instead would hide a silent
// divergence between configuration and state, and retrying cannot help: the
// controller is not going to change its mind.
func (r *portProfileResource) ModifyPlan(
	ctx context.Context,
	req resource.ModifyPlanRequest,
	resp *resource.ModifyPlanResponse,
) {
	if req.Plan.Raw.IsNull() {
		return // resource is being destroyed
	}

	// Create-only defaults (#544): these were schema Defaults, which replaced
	// the controller's value on every adopted profile. lldpmed.enabled is
	// always on the wire (go-unifi sends false for an unset bool), so a new
	// profile still needs the old `true` - otherwise it would be created with
	// LLDP-MED off. It is planned here rather than by an attribute modifier
	// because the lldpmed object itself only gets its create-time shape here
	// (autoneg is planmodifiers.BoolDefaultOnCreateKeepNull on the attribute).
	hasPrior := !req.State.Raw.IsNull()
	planObjectOnCreate(ctx, req, resp, path.Root("dot1x"), portProfileDot1xDefault())
	planObjectOnCreate(ctx, req, resp, path.Root("lldpmed"), portProfileLldpmedDefault())
	planDefaultOnCreate(ctx, req, resp, path.Root("lldpmed").AtName("enabled"),
		types.BoolValue(true), hasPrior)
	if resp.Diagnostics.HasError() {
		return
	}

	// A configured qos_profile is planned exactly as written (its leaves are
	// Computed only so that an unset qos_profile keeps the controller's).
	planConfiguredObject(ctx, req, resp, path.Root("qos_profile"))
	if resp.Diagnostics.HasError() {
		return
	}

	// A refreshed, unchanged legacy profile requires no write. Keep the guard
	// for creates and updates, where the controller can rewrite customize.
	if hasPrior && req.Plan.Raw.Equal(req.State.Raw) {
		return
	}

	if r.client == nil {
		return // not configured yet (e.g. during validation)
	}

	var forward, nativeID, site, taggedMgmt, configTaggedMgmt, priorTaggedMgmt types.String
	resp.Diagnostics.Append(req.Plan.GetAttribute(ctx, path.Root("forward"), &forward)...)
	resp.Diagnostics.Append(
		req.Plan.GetAttribute(ctx, path.Root("tagged_vlan_mgmt"), &taggedMgmt)...)
	resp.Diagnostics.Append(
		req.Config.GetAttribute(ctx, path.Root("tagged_vlan_mgmt"), &configTaggedMgmt)...)
	if !req.State.Raw.IsNull() {
		resp.Diagnostics.Append(
			req.State.GetAttribute(ctx, path.Root("tagged_vlan_mgmt"), &priorTaggedMgmt)...)
	}
	resp.Diagnostics.Append(
		req.Plan.GetAttribute(ctx, path.Root("native_networkconf_id"), &nativeID)...)
	resp.Diagnostics.Append(req.Plan.GetAttribute(ctx, path.Root("site"), &site)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if forward.IsNull() || forward.IsUnknown() || forward.ValueString() != "customize" {
		return
	}
	// An unknown native network is resolved at apply time to the site default,
	// which is a corporate network and may well be untagged - but the plan
	// cannot know which, so leave it to the apply rather than guess.
	if nativeID.IsNull() || nativeID.IsUnknown() || nativeID.ValueString() == "" {
		return
	}
	mode, known := customizeTaggedVLANMgmt(taggedMgmt, configTaggedMgmt, priorTaggedMgmt)
	if !known {
		return
	}

	siteName := site.ValueString()
	if siteName == "" {
		siteName = r.client.Site
	}

	network, err := r.client.GetNetwork(ctx, siteName, nativeID.ValueString())
	if err != nil {
		// Do not fail the plan on a lookup problem: the apply will surface a
		// real error, and a transient read must not block an unrelated change.
		return
	}
	if !customizeIsRewritten(mode, network.VLAN) {
		return
	}

	resp.Diagnostics.AddAttributeError(
		path.Root("forward"),
		"forward = \"customize\" requires a native network with a VLAN id",
		fmt.Sprintf(
			"The native network %q has no VLAN id, and the controller silently stores "+
				"forward = \"all\" for such a profile instead of \"customize\". The "+
				"post-apply read would then disagree with the plan, failing with "+
				"\"Provider produced inconsistent result after apply\" and leaving the "+
				"resource tainted.\n\n"+
				"Either set forward = \"all\" for this profile, set "+
				"tagged_vlan_mgmt = \"custom\" (the controller keeps customize "+
				"for it), or point native_networkconf_id at a network that carries "+
				"a VLAN id.",
			networkName(network),
		),
	)
}

// customizeIsRewritten reports whether the controller stores forward = "all"
// for a customize profile: custom keeps customize whatever the native network,
// the other modes keep it only on a native network with a VLAN id.
func customizeIsRewritten(taggedVLANMgmt string, nativeVLAN *int64) bool {
	if taggedVLANMgmt == "custom" {
		return false
	}
	return nativeVLAN == nil || *nativeVLAN == 0
}

// customizeTaggedVLANMgmt resolves the tagged_vlan_mgmt that the customize
// check judges. The attribute is Optional+Computed, so when configuration
// leaves it out it plans unknown on any update; the controller keeps the
// stored mode, which prior state holds. On create there is no prior mode and
// the controller assigns its default, so the empty mode keeps the refusal. A
// value set by an expression that is unknown until apply cannot be judged,
// so the second return is false and the check is skipped.
func customizeTaggedVLANMgmt(planned, configured, prior types.String) (string, bool) {
	if !planned.IsUnknown() {
		return planned.ValueString(), true
	}
	if configured.IsUnknown() {
		return "", false
	}
	if prior.IsNull() || prior.IsUnknown() {
		return "", true
	}
	return prior.ValueString(), true
}

// networkName returns a network's name for diagnostics, falling back to its ID.
func networkName(n *unifi.Network) string {
	if n.Name != nil && *n.Name != "" {
		return *n.Name
	}
	return n.ID
}

func (r *portProfileResource) defaultNativeNetworkID(
	ctx context.Context,
	site string,
) (string, diag.Diagnostics) {
	var diags diag.Diagnostics

	networks, err := r.client.ListNetwork(ctx, site)
	if err != nil {
		diags.AddError(
			"Error Listing Networks",
			fmt.Sprintf("Could not resolve the default native network: %s", err),
		)
		return "", diags
	}

	fallback := ""
	for _, network := range networks {
		if network.Purpose != "corporate" {
			continue
		}
		if network.NoDelete {
			return network.ID, diags
		}
		if fallback == "" {
			fallback = network.ID
		}
	}
	if fallback == "" {
		diags.AddError(
			"No Native Network Found",
			"Could not find a corporate network to use as the port profile's native network; set native_networkconf_id explicitly.",
		)
	}
	return fallback, diags
}

func (r *portProfileResource) modelToAPIPortProfile(
	ctx context.Context,
	model *portProfileResourceModel,
) (*unifi.PortProfile, diag.Diagnostics) {
	var diags diag.Diagnostics

	portProfile := &unifi.PortProfile{
		Name:   model.Name.ValueString(),
		OpMode: model.OpMode.ValueString(),
	}

	if !model.Autoneg.IsNull() && !model.Autoneg.IsUnknown() {
		portProfile.Autoneg = model.Autoneg.ValueBool()
	}

	if !model.FullDuplex.IsNull() && !model.FullDuplex.IsUnknown() {
		portProfile.FullDuplex = model.FullDuplex.ValueBool()
	}

	if !model.Isolation.IsNull() && !model.Isolation.IsUnknown() {
		portProfile.Isolation = model.Isolation.ValueBool()
	}

	// Nested feature groups. A null/unknown group contributes nothing, exactly
	// as its flat attributes did when unset.
	if dot1x, ok, d := util.ObjectAs[portDot1xModel](ctx, model.Dot1X); ok {
		if !dot1x.Ctrl.IsNull() && !dot1x.Ctrl.IsUnknown() {
			portProfile.Dot1XCtrl = dot1x.Ctrl.ValueString()
		}
		portProfile.Dot1XIDleTimeout = util.DurationUnitsPtr(dot1x.IdleTimeout, time.Second)
	} else {
		diags.Append(d...)
	}

	if !model.Forward.IsNull() && !model.Forward.IsUnknown() {
		portProfile.Forward = model.Forward.ValueString()
	}

	if lldp, ok, d := util.ObjectAs[portLldpmedModel](ctx, model.Lldpmed); ok {
		if !lldp.Enabled.IsNull() && !lldp.Enabled.IsUnknown() {
			portProfile.LldpmedEnabled = lldp.Enabled.ValueBool()
		}
		if !lldp.NotifyEnabled.IsNull() && !lldp.NotifyEnabled.IsUnknown() {
			portProfile.LldpmedNotifyEnabled = lldp.NotifyEnabled.ValueBool()
		}
	} else {
		diags.Append(d...)
	}

	// Skip native network config for now as field name is unclear

	if !model.PoeMode.IsNull() && !model.PoeMode.IsUnknown() {
		portProfile.PoeMode = model.PoeMode.ValueString()
	}

	if ps, ok, d := util.ObjectAs[portProfilePortSecurityModel](ctx, model.PortSecurity); ok {
		if !ps.Enabled.IsNull() && !ps.Enabled.IsUnknown() {
			portProfile.PortSecurityEnabled = ps.Enabled.ValueBool()
		}
		if !ps.MACAddress.IsNull() && !ps.MACAddress.IsUnknown() {
			var macAddresses []string
			diags.Append(ps.MACAddress.ElementsAs(ctx, &macAddresses, false)...)
			if !diags.HasError() {
				portProfile.PortSecurityMACAddress = macAddresses
			}
		}
	} else {
		diags.Append(d...)
	}

	if erl, ok, d := util.ObjectAs[portEgressRateLimitModel](ctx, model.EgressRateLimit); ok {
		if !erl.Enabled.IsNull() && !erl.Enabled.IsUnknown() {
			portProfile.EgressRateLimitKbpsEnabled = erl.Enabled.ValueBool()
		}
		if !erl.Kbps.IsNull() && !erl.Kbps.IsUnknown() {
			portProfile.EgressRateLimitKbps = erl.Kbps.ValueInt64Pointer()
		}
	} else {
		diags.Append(d...)
	}

	sc, d := portStormctrlFromObject(ctx, model.Stormctrl)
	diags.Append(d...)
	portProfile.StormctrlType = sc.Type
	portProfile.StormctrlBroadcastastEnabled = sc.BcastEnabled != nil && *sc.BcastEnabled
	portProfile.StormctrlBroadcastastLevel = sc.BcastLevel
	portProfile.StormctrlBroadcastastRate = sc.BcastRate
	portProfile.StormctrlMcastEnabled = sc.McastEnabled != nil && *sc.McastEnabled
	portProfile.StormctrlMcastLevel = sc.McastLevel
	portProfile.StormctrlMcastRate = sc.McastRate
	portProfile.StormctrlUcastEnabled = sc.UcastEnabled != nil && *sc.UcastEnabled
	portProfile.StormctrlUcastLevel = sc.UcastLevel
	portProfile.StormctrlUcastRate = sc.UcastRate

	portProfile.PriorityQueue1Level = util.ConvertInt64ToAPIValue(model.PriorityQueue1Level)
	portProfile.PriorityQueue2Level = util.ConvertInt64ToAPIValue(model.PriorityQueue2Level)
	portProfile.PriorityQueue3Level = util.ConvertInt64ToAPIValue(model.PriorityQueue3Level)
	portProfile.PriorityQueue4Level = util.ConvertInt64ToAPIValue(model.PriorityQueue4Level)

	portProfile.Speed = model.Speed.ValueInt64Pointer()

	if !model.NativeNetworkConfID.IsNull() {
		portProfile.NATiveNetworkID = model.NativeNetworkConfID.ValueString()
	}
	if !model.VoiceNetworkConfID.IsNull() {
		portProfile.VoiceNetworkID = model.VoiceNetworkConfID.ValueString()
	}
	if !model.TaggedVLANMgmt.IsNull() && !model.TaggedVLANMgmt.IsUnknown() {
		portProfile.TaggedVLANMgmt = model.TaggedVLANMgmt.ValueString()
	}

	// The controller stores forward in step with tagged_vlan_mgmt, so an unset
	// forward is derived from it rather than defaulted.
	if model.Forward.IsNull() || model.Forward.IsUnknown() {
		portProfile.Forward = forwardForTaggedVLANMgmt(portProfile.TaggedVLANMgmt)
	}
	if !model.FecMode.IsNull() {
		portProfile.FecMode = model.FecMode.ValueString()
	}
	if !model.SettingPreference.IsNull() && !model.SettingPreference.IsUnknown() {
		portProfile.SettingPreference = model.SettingPreference.ValueString()
	}
	portProfile.PortKeepaliveEnabled = model.PortKeepaliveEnabled.ValueBool()
	portProfile.StpPortMode = model.STPPortMode.ValueBool()

	if !model.ExcludedNetworkConfIDs.IsNull() && !model.ExcludedNetworkConfIDs.IsUnknown() {
		var ids []string
		diags.Append(model.ExcludedNetworkConfIDs.ElementsAs(ctx, &ids, false)...)
		if !diags.HasError() {
			portProfile.ExcludedNetworkIDs = ids
		}
	}
	if !model.MulticastRouterNetworkIDs.IsNull() && !model.MulticastRouterNetworkIDs.IsUnknown() {
		var ids []string
		diags.Append(model.MulticastRouterNetworkIDs.ElementsAs(ctx, &ids, false)...)
		if !diags.HasError() {
			portProfile.MulticastRouterNetworkIDs = ids
		}
	}

	setBool := func(v types.Bool, dst *bool) {
		if !v.IsNull() && !v.IsUnknown() {
			*dst = v.ValueBool()
		}
	}
	setString := func(v types.String, dst *string) {
		if !v.IsNull() && !v.IsUnknown() {
			*dst = v.ValueString()
		}
	}
	setBool(model.STPBPDUGuardEnabled, &portProfile.StpBpduGuardEnabled)
	setString(model.STPEdgeState, &portProfile.StpEdgeState)
	setBool(model.STPUplink, &portProfile.StpUplink)
	setString(model.MulticastRouterMode, &portProfile.MulticastRouterMode)
	setBool(model.EEEEnabled, &portProfile.EeeEnabled)
	setBool(model.FlowControlEnabled, &portProfile.FlowControlEnabled)
	setBool(model.StablePortEnabled, &portProfile.StablePortEnabled)
	setBool(model.PTPEnabled, &portProfile.PrecisionTimeProtocolEnabled)

	if ld, ok, d := util.ObjectAs[portLinkDebounceModel](ctx, model.LinkDebounce); ok {
		setBool(ld.Auto, &portProfile.LinkDebounceAuto)
		if delay := util.DurationUnitsPtr(ld.Delay, time.Millisecond); delay != nil {
			portProfile.LinkDebounce = delay
		}
	} else {
		diags.Append(d...)
	}

	if q, ok, d := portQOSProfileFromObject(ctx, model.QOSProfile); ok {
		portProfile.QOSProfile = portProfileQOSToAPI(q)
	} else {
		diags.Append(d...)
	}

	return portProfile, diags
}

func (r *portProfileResource) setResourceData(
	ctx context.Context,
	portProfile *unifi.PortProfile,
	model *portProfileResourceModel,
	site string,
) {
	r.portProfileToModel(ctx, portProfile, model, site)
}

// portProfileToModel populates the resource model from the API struct, setting
// every schema field. It is the reusable API->model converter shared by Read
// and List. It only performs API->model field population; plan/state
// reconciliation (applyPlanToState) is intentionally left to the callers.
func (r *portProfileResource) portProfileToModel(
	ctx context.Context,
	api *unifi.PortProfile,
	model *portProfileResourceModel,
	site string,
) diag.Diagnostics {
	var diags diag.Diagnostics

	portProfile := api

	if portProfile.ID != "" {
		model.ID = types.StringValue(portProfile.ID)
	}

	model.Site = types.StringValue(site)

	if portProfile.Name == "" {
		model.Name = types.StringNull()
	} else {
		model.Name = types.StringValue(portProfile.Name)
	}

	model.Autoneg = types.BoolValue(portProfile.Autoneg)

	dot1xCtrl := portProfile.Dot1XCtrl
	if dot1xCtrl == "" {
		dot1xCtrl = "force_authorized"
	}
	dot1x, d := portDot1xObject(ctx, dot1xCtrl, portProfile.Dot1XIDleTimeout)
	diags.Append(d...)
	model.Dot1X = dot1x

	if portProfile.Forward == "" {
		model.Forward = types.StringValue("native")
	} else {
		model.Forward = types.StringValue(portProfile.Forward)
	}

	model.FullDuplex = types.BoolValue(portProfile.FullDuplex)

	model.Isolation = types.BoolValue(portProfile.Isolation)

	// Only set lldpmed.notify_enabled if it was in the plan or if it's explicitly true
	notify := types.BoolNull()
	priorNotifyNull := true
	if prior, ok, _ := util.ObjectAs[portLldpmedModel](ctx, model.Lldpmed); ok {
		priorNotifyNull = prior.NotifyEnabled.IsNull()
	}
	if !priorNotifyNull || portProfile.LldpmedNotifyEnabled {
		notify = types.BoolValue(portProfile.LldpmedNotifyEnabled)
	}
	lldpmed, d := types.ObjectValueFrom(ctx, portLldpmedAttrTypes(), portLldpmedModel{
		Enabled:       types.BoolValue(portProfile.LldpmedEnabled),
		NotifyEnabled: notify,
	})
	diags.Append(d...)
	model.Lldpmed = lldpmed

	// #383: the controller reports "" when the native network is explicitly set to
	// None. Surface that as a known empty string (not null) so an explicit
	// native_networkconf_id = "" round-trips and actually clears the native network,
	// instead of triggering an inconsistent-result-after-apply. A profile that never
	// set it gets the controller-assigned ID here (non-empty). Requires the go-unifi
	// fix that stops dropping the empty value from the request body.
	model.NativeNetworkConfID = types.StringValue(portProfile.NATiveNetworkID)

	if portProfile.OpMode == "" {
		model.OpMode = types.StringValue("switch")
	} else {
		model.OpMode = types.StringValue(portProfile.OpMode)
	}

	if portProfile.PoeMode == "" {
		model.PoeMode = types.StringNull()
	} else {
		model.PoeMode = types.StringValue(portProfile.PoeMode)
	}

	// Convert port security MAC addresses.
	// An empty allowlist with port security on is how the controller stores a disabled port, so an
	// explicitly empty set is meaningful and nulling it fails the apply as an inconsistent result.
	macExplicitlyEmpty := false
	if prior, ok, _ := util.ObjectAs[portProfilePortSecurityModel](ctx, model.PortSecurity); ok {
		macExplicitlyEmpty = !prior.MACAddress.IsNull() &&
			!prior.MACAddress.IsUnknown() &&
			len(prior.MACAddress.Elements()) == 0
	}

	macAddressSet := types.SetNull(types.StringType)
	if len(portProfile.PortSecurityMACAddress) > 0 {
		set, d := types.SetValueFrom(ctx, types.StringType, portProfile.PortSecurityMACAddress)
		diags.Append(d...)
		macAddressSet = set
	} else if macExplicitlyEmpty {
		set, d := types.SetValueFrom(ctx, types.StringType, []string{})
		diags.Append(d...)
		macAddressSet = set
	}
	portSecurity, d := types.ObjectValueFrom(ctx, portProfilePortSecurityAttrTypes(),
		portProfilePortSecurityModel{
			Enabled:    types.BoolValue(portProfile.PortSecurityEnabled),
			MACAddress: macAddressSet,
		})
	diags.Append(d...)
	model.PortSecurity = portSecurity

	// Only set speed if it was in the plan or if it's non-zero
	model.Speed = types.Int64PointerValue(portProfile.Speed)

	// tagged_networkconf_ids has no corresponding go-unifi field; tagged VLANs are
	// managed via tagged_vlan_mgmt + excluded_networkconf_ids instead.
	model.TaggedNetworkConfIDs = types.SetNull(types.StringType)

	if portProfile.VoiceNetworkID != "" {
		model.VoiceNetworkConfID = types.StringValue(portProfile.VoiceNetworkID)
	} else {
		model.VoiceNetworkConfID = types.StringNull()
	}

	if portProfile.TaggedVLANMgmt != "" {
		model.TaggedVLANMgmt = types.StringValue(portProfile.TaggedVLANMgmt)
	} else {
		model.TaggedVLANMgmt = types.StringNull()
	}

	if portProfile.FecMode != "" {
		model.FecMode = types.StringValue(portProfile.FecMode)
	} else {
		model.FecMode = types.StringNull()
	}

	if portProfile.SettingPreference != "" {
		model.SettingPreference = types.StringValue(portProfile.SettingPreference)
	} else {
		model.SettingPreference = types.StringNull()
	}

	model.PortKeepaliveEnabled = types.BoolValue(portProfile.PortKeepaliveEnabled)

	// The controller can store the same network ID twice: creating a network
	// appends it to every Custom-trunk profile's excluded list, and an update
	// that already lists the new ID in the same apply adds it again. A set
	// cannot hold duplicates ("Duplicate Set Element" on every later plan), so
	// read through stringSetFromAPI, which drops them; the next update then
	// writes a clean list back.
	excluded, d := stringSetFromAPI(portProfile.ExcludedNetworkIDs, true)
	diags.Append(d...)
	model.ExcludedNetworkConfIDs = excluded

	multicast, d := stringSetFromAPI(portProfile.MulticastRouterNetworkIDs, true)
	diags.Append(d...)
	model.MulticastRouterNetworkIDs = multicast

	// Round-trip the rate-limit, priority-queue and storm-control fields from
	// the controller. These used to be hardcoded to null/false regardless of
	// what the controller held, so a configured value could not survive the
	// post-apply read: Create reported "Provider produced inconsistent result
	// after apply", left the resource tainted, and the next apply looped on the
	// same error (#496). Every one of them exists on go-unifi's PortProfile.
	egress, d := portEgressRateLimitObject(
		ctx, &portProfile.EgressRateLimitKbpsEnabled, portProfile.EgressRateLimitKbps)
	diags.Append(d...)
	model.EgressRateLimit = egress

	model.PriorityQueue1Level = types.Int64PointerValue(portProfile.PriorityQueue1Level)
	model.PriorityQueue2Level = types.Int64PointerValue(portProfile.PriorityQueue2Level)
	model.PriorityQueue3Level = types.Int64PointerValue(portProfile.PriorityQueue3Level)
	model.PriorityQueue4Level = types.Int64PointerValue(portProfile.PriorityQueue4Level)

	// go-unifi spells the broadcast fields StormctrlBroadcastast* (a codegen
	// typo); they carry the stormctrl_bcast_* JSON keys.
	stormctrl, d := portStormctrlObject(ctx, portStormctrlAPI{
		Type:         portProfile.StormctrlType,
		BcastEnabled: &portProfile.StormctrlBroadcastastEnabled,
		BcastLevel:   portProfile.StormctrlBroadcastastLevel,
		BcastRate:    portProfile.StormctrlBroadcastastRate,
		McastEnabled: &portProfile.StormctrlMcastEnabled,
		McastLevel:   portProfile.StormctrlMcastLevel,
		McastRate:    portProfile.StormctrlMcastRate,
		UcastEnabled: &portProfile.StormctrlUcastEnabled,
		UcastLevel:   portProfile.StormctrlUcastLevel,
		UcastRate:    portProfile.StormctrlUcastRate,
	})
	diags.Append(d...)
	model.Stormctrl = stormctrl

	model.STPPortMode = types.BoolValue(portProfile.StpPortMode)

	model.STPBPDUGuardEnabled = types.BoolValue(portProfile.StpBpduGuardEnabled)
	model.STPEdgeState = util.StringValueOrNull(portProfile.StpEdgeState)
	model.STPUplink = types.BoolValue(portProfile.StpUplink)
	model.MulticastRouterMode = util.StringValueOrNull(portProfile.MulticastRouterMode)
	model.EEEEnabled = types.BoolValue(portProfile.EeeEnabled)
	model.FlowControlEnabled = types.BoolValue(portProfile.FlowControlEnabled)
	model.StablePortEnabled = types.BoolValue(portProfile.StablePortEnabled)
	model.PTPEnabled = types.BoolValue(portProfile.PrecisionTimeProtocolEnabled)

	linkDebounce, d := portLinkDebounceObject(
		ctx, &portProfile.LinkDebounceAuto, portProfile.LinkDebounce)
	diags.Append(d...)
	model.LinkDebounce = linkDebounce

	qos, d := portQOSProfileObject(
		ctx,
		portProfileQOSFromAPI(portProfile.QOSProfile),
		model.QOSProfile,
	)
	diags.Append(d...)
	model.QOSProfile = qos

	return diags
}

func (r *portProfileResource) applyPlanToState(
	ctx context.Context,
	plan *portProfileResourceModel,
	state *portProfileResourceModel,
) {
	// Apply all plan values that are not null/unknown to the state
	if !plan.Name.IsNull() && !plan.Name.IsUnknown() {
		state.Name = plan.Name
	}
	if !plan.Autoneg.IsNull() && !plan.Autoneg.IsUnknown() {
		state.Autoneg = plan.Autoneg
	}
	// Nested feature groups: re-assert every sub-attribute the plan knows,
	// keeping the controller's value for the rest.
	state.Dot1X = util.OverlayKnownObject(ctx, plan.Dot1X, state.Dot1X)
	state.EgressRateLimit = util.OverlayKnownObject(
		ctx,
		plan.EgressRateLimit,
		state.EgressRateLimit,
	)
	state.Lldpmed = util.OverlayKnownObject(ctx, plan.Lldpmed, state.Lldpmed)
	state.PortSecurity = util.OverlayKnownObject(ctx, plan.PortSecurity, state.PortSecurity)
	state.Stormctrl = util.OverlayKnownObject(ctx, plan.Stormctrl, state.Stormctrl)
	for _, q := range []struct{ p, s *types.Int64 }{
		{&plan.PriorityQueue1Level, &state.PriorityQueue1Level},
		{&plan.PriorityQueue2Level, &state.PriorityQueue2Level},
		{&plan.PriorityQueue3Level, &state.PriorityQueue3Level},
		{&plan.PriorityQueue4Level, &state.PriorityQueue4Level},
	} {
		if !q.p.IsNull() && !q.p.IsUnknown() {
			*q.s = *q.p
		}
	}
	if !plan.Forward.IsNull() && !plan.Forward.IsUnknown() {
		state.Forward = plan.Forward
	}
	if !plan.FullDuplex.IsNull() && !plan.FullDuplex.IsUnknown() {
		state.FullDuplex = plan.FullDuplex
	}
	if !plan.Isolation.IsNull() && !plan.Isolation.IsUnknown() {
		state.Isolation = plan.Isolation
	}
	if !plan.NativeNetworkConfID.IsNull() && !plan.NativeNetworkConfID.IsUnknown() {
		state.NativeNetworkConfID = plan.NativeNetworkConfID
	}
	if !plan.OpMode.IsNull() && !plan.OpMode.IsUnknown() {
		state.OpMode = plan.OpMode
	}
	if !plan.PoeMode.IsNull() && !plan.PoeMode.IsUnknown() {
		state.PoeMode = plan.PoeMode
	}
	if !plan.Speed.IsNull() && !plan.Speed.IsUnknown() {
		state.Speed = plan.Speed
	}
	if !plan.TaggedNetworkConfIDs.IsNull() && !plan.TaggedNetworkConfIDs.IsUnknown() {
		state.TaggedNetworkConfIDs = plan.TaggedNetworkConfIDs
	}
	if !plan.VoiceNetworkConfID.IsNull() && !plan.VoiceNetworkConfID.IsUnknown() {
		state.VoiceNetworkConfID = plan.VoiceNetworkConfID
	}
	if !plan.ExcludedNetworkConfIDs.IsNull() && !plan.ExcludedNetworkConfIDs.IsUnknown() {
		state.ExcludedNetworkConfIDs = plan.ExcludedNetworkConfIDs
	}
	if !plan.MulticastRouterNetworkIDs.IsNull() && !plan.MulticastRouterNetworkIDs.IsUnknown() {
		state.MulticastRouterNetworkIDs = plan.MulticastRouterNetworkIDs
	}
	if !plan.TaggedVLANMgmt.IsNull() && !plan.TaggedVLANMgmt.IsUnknown() {
		state.TaggedVLANMgmt = plan.TaggedVLANMgmt
	}
	if !plan.FecMode.IsNull() && !plan.FecMode.IsUnknown() {
		state.FecMode = plan.FecMode
	}
	if !plan.SettingPreference.IsNull() && !plan.SettingPreference.IsUnknown() {
		state.SettingPreference = plan.SettingPreference
	}
	if !plan.PortKeepaliveEnabled.IsNull() && !plan.PortKeepaliveEnabled.IsUnknown() {
		state.PortKeepaliveEnabled = plan.PortKeepaliveEnabled
	}
	if !plan.STPPortMode.IsNull() && !plan.STPPortMode.IsUnknown() {
		state.STPPortMode = plan.STPPortMode
	}
	for _, b := range []struct{ p, s *types.Bool }{
		{&plan.STPBPDUGuardEnabled, &state.STPBPDUGuardEnabled},
		{&plan.STPUplink, &state.STPUplink},
		{&plan.EEEEnabled, &state.EEEEnabled},
		{&plan.FlowControlEnabled, &state.FlowControlEnabled},
		{&plan.StablePortEnabled, &state.StablePortEnabled},
		{&plan.PTPEnabled, &state.PTPEnabled},
	} {
		if !b.p.IsNull() && !b.p.IsUnknown() {
			*b.s = *b.p
		}
	}
	if !plan.STPEdgeState.IsNull() && !plan.STPEdgeState.IsUnknown() {
		state.STPEdgeState = plan.STPEdgeState
	}
	if !plan.MulticastRouterMode.IsNull() && !plan.MulticastRouterMode.IsUnknown() {
		state.MulticastRouterMode = plan.MulticastRouterMode
	}
	state.LinkDebounce = util.OverlayKnownObject(ctx, plan.LinkDebounce, state.LinkDebounce)
	// A configured qos_profile replaces the controller's whole profile (its
	// policies are an ordered list, not a set of independent leaves).
	if !plan.QOSProfile.IsNull() && !plan.QOSProfile.IsUnknown() {
		state.QOSProfile = plan.QOSProfile
	}
	// Apply other fields as needed...
}

// ListResourceConfigSchema implements [list.ListResource].
func (r *portProfileResource) ListResourceConfigSchema(
	_ context.Context,
	_ list.ListResourceSchemaRequest,
	resp *list.ListResourceSchemaResponse,
) {
	resp.Schema = listschema.Schema{
		MarkdownDescription: "List port profiles in a site.",
		Attributes: map[string]listschema.Attribute{
			"site": listschema.StringAttribute{
				MarkdownDescription: "The name of the site to list port profiles from.",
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
func (r *portProfileResource) List(
	ctx context.Context,
	req list.ListRequest,
	stream *list.ListResultsStream,
) {
	var config portProfileListConfigModel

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
	var filters []portProfileListFilterModel
	if !config.Filter.IsNull() && !config.Filter.IsUnknown() {
		config.Filter.ElementsAs(ctx, &filters, false)
	}

	postFilters := make(map[string]string)
	for _, f := range filters {
		postFilters[f.Name.ValueString()] = f.Value.ValueString()
	}

	profiles, err := r.client.ListPortProfile(ctx, site)
	if err != nil {
		var d diag.Diagnostics
		d.AddError(
			"Error Listing Port Profiles",
			"Could not list port profiles: "+err.Error(),
		)
		stream.Results = list.ListResultsStreamDiagnostics(d)
		return
	}

	stream.Results = func(push func(list.ListResult) bool) {
		for _, profile := range profiles {
			// Apply name filter.
			if val, ok := postFilters["name"]; ok {
				if profile.Name != val {
					continue
				}
			}

			result := req.NewListResult(ctx)

			// Display name: prefer name, fall back to ID.
			if profile.Name != "" {
				result.DisplayName = profile.Name
			} else {
				result.DisplayName = profile.ID
			}

			// Set identity.
			result.Diagnostics.Append(result.Identity.Set(ctx, portProfileIdentityModel{
				ID:   types.StringValue(profile.ID),
				Site: types.StringValue(site),
			})...)

			// Convert to model.
			var model portProfileResourceModel
			result.Diagnostics.Append(
				r.portProfileToModel(ctx, &profile, &model, site)...,
			)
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

// forwardForTaggedVLANMgmt is the forward mode the controller stores for a
// tagged VLAN management mode.
func forwardForTaggedVLANMgmt(taggedVLANMgmt string) string {
	switch taggedVLANMgmt {
	case "block_all":
		return "native"
	case "custom":
		return "customize"
	default:
		return "all"
	}
}

// carryUnexposedPortProfileFields copies from the controller's profile the
// fields go-unifi always sends but the schema does not expose. The update body
// is built from the model, so without this every update would send them as
// false and switch off what was set in the UI (#741). ld_status is a status the
// controller reports; the other fields #741 found are attributes now, read from
// the controller when configuration leaves them out.
func carryUnexposedPortProfileFields(current, body *unifi.PortProfile) {
	body.LdStatus = current.LdStatus
}
