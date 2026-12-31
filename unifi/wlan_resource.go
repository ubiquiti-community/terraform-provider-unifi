package unifi

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework-timetypes/timetypes"
	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/setvalidator"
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
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64default"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/objectplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/setplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
	"github.com/hashicorp/terraform-plugin-log/tflog"
	"github.com/ubiquiti-community/go-unifi/unifi"
	"github.com/ubiquiti-community/terraform-provider-unifi/unifi/planmodifiers"
	"github.com/ubiquiti-community/terraform-provider-unifi/unifi/util"
	"github.com/ubiquiti-community/terraform-provider-unifi/unifi/validators"
)

// Ensure provider defined types fully satisfy framework interfaces.
var (
	_ resource.Resource                 = &wlanFrameworkResource{}
	_ resource.ResourceWithImportState  = &wlanFrameworkResource{}
	_ resource.ResourceWithIdentity     = &wlanFrameworkResource{}
	_ resource.ResourceWithUpgradeState = &wlanFrameworkResource{}
	_ resource.ResourceWithModifyPlan   = &wlanFrameworkResource{}
)

// Ensure provider defined types fully satisfy list interfaces.
var (
	_ list.ListResource              = &wlanFrameworkResource{}
	_ list.ListResourceWithConfigure = &wlanFrameworkResource{}
)

func NewWLANFrameworkResource() resource.Resource {
	return &wlanFrameworkResource{}
}

func NewWLANListResource() list.ListResource {
	return &wlanFrameworkResource{}
}

// wlanFrameworkResource defines the resource implementation.
type wlanFrameworkResource struct {
	client *Client
}

// wlanScheduleModel represents a schedule block for WLAN.
type wlanScheduleModel struct {
	DayOfWeek types.String         `tfsdk:"day_of_week"`
	Start     types.Object         `tfsdk:"start"`
	Duration  timetypes.GoDuration `tfsdk:"duration"`
	Name      types.String         `tfsdk:"name"`
}

func wlanScheduleAttrTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"day_of_week": types.StringType,
		"start":       types.ObjectType{AttrTypes: wlanScheduleStartAttrTypes()},
		"duration":    timetypes.GoDurationType{},
		"name":        types.StringType,
	}
}

// wlanScheduleStartModel is the `schedule[].start` nested object.
type wlanScheduleStartModel struct {
	Hour   types.Int64 `tfsdk:"hour"`
	Minute types.Int64 `tfsdk:"minute"`
}

func wlanScheduleStartAttrTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"hour":   types.Int64Type,
		"minute": types.Int64Type,
	}
}

// wlanWPAModel is the `wpa` nested object.
type wlanWPAModel struct {
	Mode types.String `tfsdk:"mode"`
	Enc  types.String `tfsdk:"enc"`
}

func wlanWPAAttrTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"mode": types.StringType,
		"enc":  types.StringType,
	}
}

// wlanWPA3Model is the `wpa3` nested object.
type wlanWPA3Model struct {
	Support     types.Bool `tfsdk:"support"`
	Transition  types.Bool `tfsdk:"transition"`
	FastRoaming types.Bool `tfsdk:"fast_roaming"`
	Enhanced192 types.Bool `tfsdk:"enhanced_192"`
}

func wlanWPA3AttrTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"support":      types.BoolType,
		"transition":   types.BoolType,
		"fast_roaming": types.BoolType,
		"enhanced_192": types.BoolType,
	}
}

// wlanRadiusModel is the `radius` nested object.
type wlanRadiusModel struct {
	ProfileID      types.String `tfsdk:"profile_id"`
	MacAuthEnabled types.Bool   `tfsdk:"mac_auth_enabled"`
}

func wlanRadiusAttrTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"profile_id":       types.StringType,
		"mac_auth_enabled": types.BoolType,
	}
}

// wlanRoamingAssistantModel is a `roaming_assistant_*` nested object.
type wlanRoamingAssistantModel struct {
	Enabled types.Bool  `tfsdk:"enabled"`
	Rssi    types.Int64 `tfsdk:"rssi"`
}

func wlanRoamingAssistantAttrTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"enabled": types.BoolType,
		"rssi":    types.Int64Type,
	}
}

// wlanApGroupModel is the `ap_group` nested object.
type wlanApGroupModel struct {
	IDs  types.Set    `tfsdk:"ids"`
	Mode types.String `tfsdk:"mode"`
}

func wlanApGroupAttrTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"ids":  types.SetType{ElemType: types.StringType},
		"mode": types.StringType,
	}
}

// Object-level defaults reproduce the values the flat attributes used to send
// when the practitioner leaves a whole group out of configuration, so the
// request body on create is unchanged by the nesting.

// wlanWPADefault and wlanWPA3Default are what a read of a WLAN carrying no WPA
// fields resolves to (the values the flat attributes used to default to). They
// are not schema Defaults: see wlanWPAPlanShape / wlanWPA3PlanShape.
func wlanWPADefault() types.Object {
	return types.ObjectValueMust(wlanWPAAttrTypes(), map[string]attr.Value{
		"mode": types.StringValue("wpa2"),
		"enc":  types.StringValue("ccmp"),
	})
}

func wlanWPA3Default() types.Object {
	return types.ObjectValueMust(wlanWPA3AttrTypes(), map[string]attr.Value{
		"support":      types.BoolValue(false),
		"transition":   types.BoolValue(false),
		"fast_roaming": types.BoolValue(false),
		"enhanced_192": types.BoolValue(false),
	})
}

// wlanWPAPlanShape is what the wpa group plans on create when the configuration
// omits it: mode defaults to wpa2 and enc resolves from the controller. Like
// radius, the group has no schema Default because `enc` must not be pinned to
// a constant (it would overwrite an adopted SSID's encryption); see
// planGroupDefaults.
func wlanWPAPlanShape() types.Object {
	return types.ObjectValueMust(wlanWPAAttrTypes(), map[string]attr.Value{
		"mode": types.StringValue("wpa2"),
		"enc":  types.StringUnknown(),
	})
}

// wlanWPA3PlanShape is the create-time shape of the wpa3 group when the
// configuration omits it: `support` and `transition` resolve from the
// controller, the other leaves default to false.
func wlanWPA3PlanShape() types.Object {
	return types.ObjectValueMust(wlanWPA3AttrTypes(), map[string]attr.Value{
		"support":      types.BoolUnknown(),
		"transition":   types.BoolUnknown(),
		"fast_roaming": types.BoolValue(false),
		"enhanced_192": types.BoolValue(false),
	})
}

// wlanRadiusPlanShape is what the radius group plans on create when the
// configuration omits it: profile_id resolves from the controller (it may
// assign a default profile) and mac_auth_enabled defaults to false. The group
// has no schema Default on purpose: a Default carrying the computed profile_id
// can never equal the prior state, so it would trip the framework's plan-change
// gate on every plan and re-plan bandsteering_mode as unknown forever. See
// planRadiusDefaults.
func wlanRadiusPlanShape() types.Object {
	return types.ObjectValueMust(wlanRadiusAttrTypes(), map[string]attr.Value{
		"profile_id":       types.StringUnknown(),
		"mac_auth_enabled": types.BoolValue(false),
	})
}

func wlanApGroupDefault() types.Object {
	return types.ObjectValueMust(wlanApGroupAttrTypes(), map[string]attr.Value{
		"ids":  types.SetNull(types.StringType),
		"mode": types.StringValue("all"),
	})
}

// wlanMacFilterModel represents the MAC filter configuration for WLAN.
type wlanMacFilterModel struct {
	Enabled types.Bool   `tfsdk:"enabled"`
	List    types.Set    `tfsdk:"list"`
	Policy  types.String `tfsdk:"policy"`
}

// wlanPrivatePresharedKeyModel represents a single private pre-shared key (PPSK)
// entry: a per-key password optionally bound to its own VLAN/network.
type wlanPrivatePresharedKeyModel struct {
	NetworkID types.String `tfsdk:"network_id"`
	Password  types.String `tfsdk:"password"`
}

func (m wlanPrivatePresharedKeyModel) AttributeTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"network_id": types.StringType,
		"password":   types.StringType,
	}
}

// wlanFrameworkResourceModel describes the resource data model.
type wlanFrameworkResourceModel struct {
	ID                          types.String `tfsdk:"id"`
	Site                        types.String `tfsdk:"site"`
	Name                        types.String `tfsdk:"name"`
	NetworkID                   types.String `tfsdk:"network_id"`
	UserGroupID                 types.String `tfsdk:"user_group_id"`
	Security                    types.String `tfsdk:"security"`
	WPA3                        types.Object `tfsdk:"wpa3"`
	PMFMode                     types.String `tfsdk:"pmf_mode"`
	Passphrase                  types.String `tfsdk:"passphrase"`
	PassphraseWO                types.String `tfsdk:"passphrase_wo"`
	PassphraseWOVersion         types.Int64  `tfsdk:"passphrase_wo_version"`
	HideSSID                    types.Bool   `tfsdk:"hide_ssid"`
	IsGuest                     types.Bool   `tfsdk:"is_guest"`
	Enabled                     types.Bool   `tfsdk:"enabled"`
	ApGroup                     types.Object `tfsdk:"ap_group"`
	VLANEnabled                 types.Bool   `tfsdk:"vlan_enabled"`
	VLAN                        types.Int64  `tfsdk:"vlan"`
	WLANBand                    types.String `tfsdk:"wlan_band"`
	WLANBands                   types.Set    `tfsdk:"wlan_bands"`
	BandsteeringMode            types.String `tfsdk:"bandsteering_mode"`
	MulticastEnhance            types.Bool   `tfsdk:"multicast_enhance"`
	MacFilter                   types.Object `tfsdk:"mac_filter"`
	PrivatePresharedKeysEnabled types.Bool   `tfsdk:"private_preshared_keys_enabled"`
	PrivatePresharedKeys        types.List   `tfsdk:"private_preshared_keys"`
	Radius                      types.Object `tfsdk:"radius"`
	RoamingAssistantNa          types.Object `tfsdk:"roaming_assistant_na"`
	RoamingAssistant6E          types.Object `tfsdk:"roaming_assistant_6e"`
	NasIDentifierType           types.String `tfsdk:"nas_identifier_type"`
	Schedule                    types.List   `tfsdk:"schedule"`
	No2GhzOui                   types.Bool   `tfsdk:"no2ghz_oui"`
	L2Isolation                 types.Bool   `tfsdk:"l2_isolation"`
	ProxyArp                    types.Bool   `tfsdk:"proxy_arp"`
	BssTransition               types.Bool   `tfsdk:"bss_transition"`
	Uapsd                       types.Bool   `tfsdk:"uapsd"`
	FastRoamingEnabled          types.Bool   `tfsdk:"fast_roaming_enabled"`
	MinimumDataRate2GKbps       types.Int64  `tfsdk:"minimum_data_rate_2g_kbps"`
	MinimumDataRate5GKbps       types.Int64  `tfsdk:"minimum_data_rate_5g_kbps"`
	MinrateSettingPreference    types.String `tfsdk:"minrate_setting_preference"`

	// Security / encryption
	WPA types.Object `tfsdk:"wpa"`

	// DTIM
	DTIMMode types.String `tfsdk:"dtim_mode"`
	DTIMNg   types.Int64  `tfsdk:"dtim_ng"`
	DTIMNa   types.Int64  `tfsdk:"dtim_na"`
	DTIM6E   types.Int64  `tfsdk:"dtim_6e"`

	// Misc toggles
	GroupRekey          types.Int64 `tfsdk:"group_rekey"`
	IappEnabled         types.Bool  `tfsdk:"iapp_enabled"`
	EnhancedIot         types.Bool  `tfsdk:"enhanced_iot"`
	Hotspot2ConfEnabled types.Bool  `tfsdk:"hotspot2conf_enabled"`
	MloEnabled          types.Bool  `tfsdk:"mlo_enabled"`
	BroadcastFilterList types.Set   `tfsdk:"bc_filter_list"`

	Timeouts timeouts.Value `tfsdk:"timeouts"`
}

// wlanListConfigModel describes the list configuration model.
type wlanListConfigModel struct {
	Site   types.String `tfsdk:"site"`
	Filter types.List   `tfsdk:"filter"`
}

// wlanListFilterModel represents a single name/value filter entry.
type wlanListFilterModel struct {
	Name  types.String `tfsdk:"name"`
	Value types.String `tfsdk:"value"`
}

func (r *wlanFrameworkResource) Metadata(
	ctx context.Context,
	req resource.MetadataRequest,
	resp *resource.MetadataResponse,
) {
	resp.TypeName = req.ProviderTypeName + "_wlan"
}

// wlanIdentityModel describes the resource identity data model.
type wlanIdentityModel struct {
	ID   types.String `tfsdk:"id"`
	Site types.String `tfsdk:"site"`
}

// IdentitySchema implements [resource.ResourceWithIdentity].
func (r *wlanFrameworkResource) IdentitySchema(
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
func (r *wlanFrameworkResource) UpgradeIdentity(
	_ context.Context,
) map[int64]resource.IdentityUpgrader {
	return siteIdentityUpgraders(func() *Client { return r.client })
}

func (r *wlanFrameworkResource) Schema(
	ctx context.Context,
	req resource.SchemaRequest,
	resp *resource.SchemaResponse,
) {
	resp.Schema = schema.Schema{
		// v1: schedule[].duration changed from Int64 (minutes) to a GoDuration string.
		// v2: the flat wpa_*, wpa3_*, radius_*, ap_group_* and schedule[].start_*
		//     attributes moved into nested objects (wpa, wpa3, radius, ap_group,
		//     schedule[].start). See UpgradeState.
		Version:             2,
		MarkdownDescription: "Manages a WiFi network / SSID in UniFi Controller",

		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				MarkdownDescription: "The ID of the WLAN.",
				Computed:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"site": schema.StringAttribute{
				MarkdownDescription: "The name of the site to associate the WLAN with.",
				Optional:            true,
				Computed:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"name": schema.StringAttribute{
				MarkdownDescription: "The SSID of the network.",
				Required:            true,
			},
			"network_id": schema.StringAttribute{
				MarkdownDescription: "ID of the network for this WLAN.",
				Optional:            true,
			},
			"user_group_id": schema.StringAttribute{
				MarkdownDescription: "ID of the user group to use for this network.",
				Required:            true,
			},
			"security": schema.StringAttribute{
				MarkdownDescription: "The type of WiFi security for this network.",
				Required:            true,
				Validators: []validator.String{
					stringvalidator.OneOf("wpapsk", "wpaeap", "open"),
				},
			},
			"wpa3": schema.SingleNestedAttribute{
				MarkdownDescription: "WPA3 settings.",
				Optional:            true,
				Computed:            true,
				// No schema Default on the group: `support` and `transition`
				// take the controller's value when unset (a static Default
				// would overwrite an adopted SSID's WPA3 settings), so the
				// create-time shape comes from ModifyPlan (wlanWPA3PlanShape).
				PlanModifiers: []planmodifier.Object{
					objectplanmodifier.UseStateForUnknown(),
				},
				Attributes: map[string]schema.Attribute{
					"support": schema.BoolAttribute{
						MarkdownDescription: "Enable WPA 3 support (security must be `wpapsk` and PMF must be turned on).",
						Optional:            true,
						Computed:            true,
						PlanModifiers: []planmodifier.Bool{
							boolplanmodifier.UseStateForUnknown(),
						},
					},
					"transition": schema.BoolAttribute{
						MarkdownDescription: "Enable WPA 3 and WPA 2 support (security must be `wpapsk` and `wpa3.support` must be true).",
						Optional:            true,
						Computed:            true,
						PlanModifiers: []planmodifier.Bool{
							boolplanmodifier.UseStateForUnknown(),
						},
					},
					"fast_roaming": schema.BoolAttribute{
						MarkdownDescription: "Enable WPA3 fast roaming (802.11r).",
						Optional:            true,
						Computed:            true,
						PlanModifiers: []planmodifier.Bool{
							boolplanmodifier.UseStateForUnknown(),
						},
					},
					"enhanced_192": schema.BoolAttribute{
						MarkdownDescription: "Enable WPA3 Enterprise 192-bit mode.",
						Optional:            true,
						Computed:            true,
						PlanModifiers: []planmodifier.Bool{
							boolplanmodifier.UseStateForUnknown(),
						},
					},
				},
			},
			"pmf_mode": schema.StringAttribute{
				MarkdownDescription: "Enable Protected Management Frames. This cannot be disabled if using WPA 3.",
				Optional:            true,
				Computed:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
				Validators: []validator.String{
					stringvalidator.OneOf("required", "optional", "disabled"),
				},
			},
			"passphrase": schema.StringAttribute{
				MarkdownDescription: "The passphrase for the network, only required if `security` is not `open`. Stored in state — use `passphrase_wo` to avoid persisting the secret.",
				Optional:            true,
				Sensitive:           true,
			},
			"passphrase_wo": schema.StringAttribute{
				MarkdownDescription: "Write-only equivalent of `passphrase` (Terraform 1.11+). " +
					"Sent on create and whenever `passphrase_wo_version` changes, and never " +
					"written to state, so it can be sourced from an ephemeral resource (e.g. a " +
					"Vault secret). Mutually exclusive with `passphrase`.",
				Optional:  true,
				Sensitive: true,
				WriteOnly: true,
				Validators: []validator.String{
					stringvalidator.ConflictsWith(path.MatchRoot("passphrase")),
				},
			},
			"passphrase_wo_version": schema.Int64Attribute{
				MarkdownDescription: "Version counter for `passphrase_wo`. Increment this value to " +
					"send the current `passphrase_wo` to the controller on the next apply.",
				Optional: true,
				Validators: []validator.Int64{
					int64validator.AtLeast(1),
					int64validator.AlsoRequires(path.MatchRoot("passphrase_wo")),
				},
			},
			"hide_ssid": schema.BoolAttribute{
				MarkdownDescription: "Indicates whether or not to hide the SSID from broadcast.",
				Optional:            true,
				Computed:            true,
				PlanModifiers: []planmodifier.Bool{
					boolplanmodifier.UseStateForUnknown(),
				},
			},
			"is_guest": schema.BoolAttribute{
				MarkdownDescription: "Indicates that this is a guest WLAN and should use guest behaviors.",
				Optional:            true,
				Computed:            true,
				PlanModifiers: []planmodifier.Bool{
					boolplanmodifier.UseStateForUnknown(),
				},
			},
			"enabled": schema.BoolAttribute{
				MarkdownDescription: "Enable or disable the WLAN. Defaults to `true` for a newly created WLAN; " +
					"an existing WLAN keeps the controller's value when unset.",
				Optional: true,
				Computed: true,
				// go-unifi always sends `enabled` (no omitempty), so an unset value
				// would create a disabled SSID; a schema Default would also switch
				// on an adopted SSID the controller holds disabled (#544).
				PlanModifiers: []planmodifier.Bool{
					planmodifiers.BoolDefaultOnCreate(true),
				},
			},
			"ap_group": schema.SingleNestedAttribute{
				MarkdownDescription: "Access point group assignment.",
				Optional:            true,
				Computed:            true,
				// No schema Default on the group: an adopted SSID keeps its AP
				// group assignment; the create-time shape comes from ModifyPlan.
				PlanModifiers: []planmodifier.Object{
					objectplanmodifier.UseStateForUnknown(),
				},
				Attributes: map[string]schema.Attribute{
					"ids": schema.SetAttribute{
						MarkdownDescription: "List of AP group IDs to apply this WLAN to.",
						Optional:            true,
						ElementType:         types.StringType,
					},
					"mode": schema.StringAttribute{
						MarkdownDescription: "Access point group mode. Defaults to `all` for a newly created WLAN; " +
							"an existing WLAN keeps the controller's value when unset.",
						Optional: true,
						Computed: true,
						PlanModifiers: []planmodifier.String{
							planmodifiers.StringDefaultOnCreate("all"),
						},
						Validators: []validator.String{
							stringvalidator.OneOf("all", "groups", "devices"),
						},
					},
				},
			},
			"vlan_enabled": schema.BoolAttribute{
				MarkdownDescription: "Enable VLAN tagging.",
				Optional:            true,
				Computed:            true,
				PlanModifiers: []planmodifier.Bool{
					boolplanmodifier.UseStateForUnknown(),
				},
			},
			"vlan": schema.Int64Attribute{
				MarkdownDescription: "VLAN ID.",
				Optional:            true,
				Validators: []validator.Int64{
					int64validator.Between(2, 4095),
				},
			},
			"wlan_band": schema.StringAttribute{
				MarkdownDescription: "WLAN band.",
				Optional:            true,
				Computed:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
				Validators: []validator.String{
					stringvalidator.OneOf("2g", "5g", "both"),
				},
			},
			"wlan_bands": schema.SetAttribute{
				MarkdownDescription: "List of WLAN bands.",
				Optional:            true,
				Computed:            true,
				ElementType:         types.StringType,
				PlanModifiers: []planmodifier.Set{
					setplanmodifier.UseStateForUnknown(),
				},
				Validators: []validator.Set{
					setvalidator.ValueStringsAre(stringvalidator.OneOf("2g", "5g", "6g")),
				},
			},
			"roaming_assistant_na": schema.SingleNestedAttribute{
				MarkdownDescription: "5 GHz roaming assistant. Disconnects clients whose " +
					"signal drops below `rssi` so they re-associate with a closer AP. " +
					"Replaces the device-level `radio_table.assisted_roaming_*` attributes, " +
					"which UniFi Network 10.x moved to the WLAN.",
				Optional: true,
				Computed: true,
				PlanModifiers: []planmodifier.Object{
					objectplanmodifier.UseStateForUnknown(),
				},
				Attributes: map[string]schema.Attribute{
					"enabled": schema.BoolAttribute{
						MarkdownDescription: "Enable the 5 GHz roaming assistant.",
						Optional:            true,
						Computed:            true,
					},
					"rssi": schema.Int64Attribute{
						MarkdownDescription: "Signal strength threshold in dBm, `-80` to `-60`. " +
							"The controller supplies a value when unset.",
						Optional: true,
						Computed: true,
						Validators: []validator.Int64{
							int64validator.Between(-80, -60),
						},
						PlanModifiers: []planmodifier.Int64{
							int64planmodifier.UseStateForUnknown(),
						},
					},
				},
			},
			"roaming_assistant_6e": schema.SingleNestedAttribute{
				MarkdownDescription: "6 GHz roaming assistant. Disconnects clients whose " +
					"signal drops below `rssi` so they re-associate with a closer AP.",
				Optional: true,
				Computed: true,
				PlanModifiers: []planmodifier.Object{
					objectplanmodifier.UseStateForUnknown(),
				},
				Attributes: map[string]schema.Attribute{
					"enabled": schema.BoolAttribute{
						MarkdownDescription: "Enable the 6 GHz roaming assistant.",
						Optional:            true,
						Computed:            true,
					},
					"rssi": schema.Int64Attribute{
						MarkdownDescription: "Signal strength threshold in dBm, `-90` to `-70`. " +
							"The controller supplies a value when unset.",
						Optional: true,
						Computed: true,
						Validators: []validator.Int64{
							int64validator.Between(-90, -70),
						},
						PlanModifiers: []planmodifier.Int64{
							int64planmodifier.UseStateForUnknown(),
						},
					},
				},
			},
			"bandsteering_mode": schema.StringAttribute{
				MarkdownDescription: "**Moved to `unifi_device.bandsteering_mode`.** Per-SSID " +
					"band steering mode (`off`, `equal`, `prefer_5g`), which steers dual-band " +
					"capable clients toward the less congested / higher-throughput band. " +
					"UniFi Network 10.x moved band steering off the WLAN back to the access " +
					"point, so this attribute no longer reaches the controller: set " +
					"`bandsteering_mode` on the `unifi_device` resource for the AP instead. " +
					"Still accepted and preserved in state for one release.",
				DeprecationMessage: "Deprecated: UniFi Network 10.x moved band steering off the WLAN to the access point, where the provider already exposes it as `unifi_device.bandsteering_mode`. This attribute no longer reaches the controller and will be removed in a future release.",
				Optional:           true,
				Computed:           true,
				// The WLAN never reports band steering, so the prior state is
				// the only value there is. Without this, any other change to
				// the WLAN re-plans it as unknown.
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
				Validators: []validator.String{
					stringvalidator.OneOf("off", "equal", "prefer_5g"),
				},
			},
			"multicast_enhance": schema.BoolAttribute{
				MarkdownDescription: "Indicates whether or not Multicast Enhance is turned of for the network.",
				Optional:            true,
				Computed:            true,
				PlanModifiers: []planmodifier.Bool{
					boolplanmodifier.UseStateForUnknown(),
				},
			},
			"mac_filter": schema.SingleNestedAttribute{
				MarkdownDescription: "MAC address filtering configuration.",
				Optional:            true,
				Computed:            true,
				PlanModifiers: []planmodifier.Object{
					objectplanmodifier.UseStateForUnknown(),
				},
				Attributes: map[string]schema.Attribute{
					"enabled": schema.BoolAttribute{
						MarkdownDescription: "Indicates whether or not the MAC filter is turned on for the network.",
						Optional:            true,
						Computed:            true,
						PlanModifiers: []planmodifier.Bool{
							boolplanmodifier.UseStateForUnknown(),
						},
					},
					"list": schema.SetAttribute{
						MarkdownDescription: "List of MAC addresses to filter (only valid if `enabled` is `true`).",
						Optional:            true,
						ElementType:         types.StringType,
					},
					"policy": schema.StringAttribute{
						MarkdownDescription: "MAC address filter policy (only valid if `enabled` is `true`). " +
							"Defaults to `deny` for a newly created WLAN; an existing WLAN keeps the " +
							"controller's value when unset.",
						Optional: true,
						Computed: true,
						PlanModifiers: []planmodifier.String{
							planmodifiers.StringDefaultOnCreate("deny"),
						},
						Validators: []validator.String{
							stringvalidator.OneOf("allow", "deny"),
						},
					},
				},
			},
			"private_preshared_keys_enabled": schema.BoolAttribute{
				MarkdownDescription: "Whether per-key (PPSK) passphrases are enabled for this WLAN. " +
					"Requires `security = wpapsk`.",
				Optional: true,
				Computed: true,
				PlanModifiers: []planmodifier.Bool{
					boolplanmodifier.UseStateForUnknown(),
				},
			},
			"private_preshared_keys": schema.ListNestedAttribute{
				MarkdownDescription: "Private pre-shared keys (PPSK): a list of per-key passphrases, " +
					"each optionally bound to its own network/VLAN. Only valid when " +
					"`private_preshared_keys_enabled` is `true`.",
				Optional: true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"network_id": schema.StringAttribute{
							MarkdownDescription: "ID of the network/VLAN this key is bound to. " +
								"Leave unset to use the WLAN's default network.",
							Optional: true,
							Computed: true,
							// Kept (#544): the key list is not Computed, so the
							// configuration owns every entry and there is no
							// adopted value to overwrite; "" is how the controller
							// stores "the WLAN's own network".
							Default: stringdefault.StaticString(""),
						},
						"password": schema.StringAttribute{
							MarkdownDescription: "The passphrase for this key (8-255 characters).",
							Required:            true,
							Sensitive:           true,
							Validators: []validator.String{
								stringvalidator.LengthBetween(8, 255),
							},
						},
					},
				},
			},
			"radius": schema.SingleNestedAttribute{
				MarkdownDescription: "RADIUS settings.",
				Optional:            true,
				Computed:            true,
				PlanModifiers: []planmodifier.Object{
					objectplanmodifier.UseStateForUnknown(),
				},
				Attributes: map[string]schema.Attribute{
					"profile_id": schema.StringAttribute{
						MarkdownDescription: "ID of the RADIUS profile to use when security `wpaeap`. " +
							"The controller may assign a default profile, so this is computed when unset.",
						Optional: true,
						Computed: true,
						PlanModifiers: []planmodifier.String{
							stringplanmodifier.UseStateForUnknown(),
						},
					},
					"mac_auth_enabled": schema.BoolAttribute{
						MarkdownDescription: "Enable RADIUS MAC authentication. Defaults to `false` when not set.",
						Optional:            true,
						Computed:            true,
					},
				},
			},
			"nas_identifier_type": schema.StringAttribute{
				MarkdownDescription: "NAS identifier type for RADIUS.",
				Optional:            true,
				Computed:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
				Validators: []validator.String{
					stringvalidator.OneOf("ap_name", "ap_mac", "bssid", "site_name", "custom"),
				},
			},
			"no2ghz_oui": schema.BoolAttribute{
				MarkdownDescription: "Connect high performance clients to 5 GHz only.",
				Optional:            true,
				Computed:            true,
				PlanModifiers: []planmodifier.Bool{
					boolplanmodifier.UseStateForUnknown(),
				},
			},
			"l2_isolation": schema.BoolAttribute{
				MarkdownDescription: "Isolates stations on layer 2 (ethernet) level.",
				Optional:            true,
				Computed:            true,
				PlanModifiers: []planmodifier.Bool{
					boolplanmodifier.UseStateForUnknown(),
				},
			},
			"proxy_arp": schema.BoolAttribute{
				MarkdownDescription: "Reduces airtime usage by allowing APs to \"proxy\" common broadcast frames as unicast.",
				Optional:            true,
				Computed:            true,
				PlanModifiers: []planmodifier.Bool{
					boolplanmodifier.UseStateForUnknown(),
				},
			},
			"bss_transition": schema.BoolAttribute{
				MarkdownDescription: "Improves client roaming by providing connection details of nearby APs.",
				Optional:            true,
				Computed:            true,
				PlanModifiers: []planmodifier.Bool{
					boolplanmodifier.UseStateForUnknown(),
				},
			},
			"uapsd": schema.BoolAttribute{
				MarkdownDescription: "Enable Unscheduled Automatic Power Save Delivery.",
				Optional:            true,
				Computed:            true,
				PlanModifiers: []planmodifier.Bool{
					boolplanmodifier.UseStateForUnknown(),
				},
			},
			"fast_roaming_enabled": schema.BoolAttribute{
				MarkdownDescription: "Enable fast roaming, aka 802.11r.",
				Optional:            true,
				Computed:            true,
				PlanModifiers: []planmodifier.Bool{
					boolplanmodifier.UseStateForUnknown(),
				},
			},
			"minimum_data_rate_2g_kbps": schema.Int64Attribute{
				MarkdownDescription: "Minimum data rate for 2G clients in Kbps. " +
					"When unset, the controller assigns a value (e.g. `1000` in `auto` mode), " +
					"so this is computed rather than defaulted to `0`.",
				Optional: true,
				Computed: true,
				PlanModifiers: []planmodifier.Int64{
					int64planmodifier.UseStateForUnknown(),
				},
				Validators: []validator.Int64{
					int64validator.OneOf(
						0,
						1000,
						2000,
						5500,
						6000,
						9000,
						11000,
						12000,
						18000,
						24000,
						36000,
						48000,
						54000,
					),
				},
			},
			"minimum_data_rate_5g_kbps": schema.Int64Attribute{
				MarkdownDescription: "Minimum data rate for 5G clients in Kbps. " +
					"When unset, the controller assigns a value (e.g. `6000` in `auto` mode), " +
					"so this is computed rather than defaulted to `0`.",
				Optional: true,
				Computed: true,
				PlanModifiers: []planmodifier.Int64{
					int64planmodifier.UseStateForUnknown(),
				},
				Validators: []validator.Int64{
					int64validator.OneOf(0, 6000, 9000, 12000, 18000, 24000, 36000, 48000, 54000),
				},
			},
			"minrate_setting_preference": schema.StringAttribute{
				MarkdownDescription: "Minimum rate setting preference. Defaults to `auto` for a newly " +
					"created WLAN; an existing WLAN keeps the controller's value when unset.",
				Optional: true,
				Computed: true,
				PlanModifiers: []planmodifier.String{
					planmodifiers.StringDefaultOnCreate("auto"),
				},
				Validators: []validator.String{
					stringvalidator.OneOf("auto", "manual"),
				},
			},
			"wpa": schema.SingleNestedAttribute{
				MarkdownDescription: "WPA mode and encryption settings.",
				Optional:            true,
				Computed:            true,
				// No schema Default on the group: `enc` takes the controller's
				// value when unset, so the create-time shape comes from
				// ModifyPlan (wlanWPAPlanShape).
				PlanModifiers: []planmodifier.Object{
					objectplanmodifier.UseStateForUnknown(),
				},
				Attributes: map[string]schema.Attribute{
					"mode": schema.StringAttribute{
						MarkdownDescription: "WPA mode. Can be one of `auto`, `wpa1`, or `wpa2`. Defaults to " +
							"`wpa2` for a newly created WLAN; an existing WLAN keeps the controller's " +
							"value when unset.",
						Optional: true,
						Computed: true,
						PlanModifiers: []planmodifier.String{
							planmodifiers.StringDefaultOnCreate("wpa2"),
						},
						Validators: []validator.String{
							stringvalidator.OneOf("auto", "wpa1", "wpa2"),
						},
					},
					"enc": schema.StringAttribute{
						MarkdownDescription: "WPA encryption. Can be one of `auto`, `ccmp`, `gcmp`, `ccmp-256`, or `gcmp-256`. Computed from the controller when not set.",
						Optional:            true,
						Computed:            true,
						Validators: []validator.String{
							stringvalidator.OneOf("auto", "ccmp", "gcmp", "ccmp-256", "gcmp-256"),
						},
						PlanModifiers: []planmodifier.String{
							stringplanmodifier.UseStateForUnknown(),
						},
					},
				},
			},
			"dtim_mode": schema.StringAttribute{
				MarkdownDescription: "DTIM mode. Can be one of `default` or `custom`. Use `custom` together " +
					"with `dtim_ng`/`dtim_na`/`dtim_6e`. Defaults to `default` for a newly created " +
					"WLAN; an existing WLAN keeps the controller's value when unset.",
				Optional: true,
				Computed: true,
				PlanModifiers: []planmodifier.String{
					planmodifiers.StringDefaultOnCreate("default"),
				},
				Validators: []validator.String{
					stringvalidator.OneOf("default", "custom"),
				},
			},
			"dtim_ng": schema.Int64Attribute{
				MarkdownDescription: "DTIM period for the 2.4 GHz band (1-255). Only used when `dtim_mode` is `custom`. Computed from the controller when not set.",
				Optional:            true,
				Computed:            true,
				Validators: []validator.Int64{
					int64validator.Between(1, 255),
				},
				PlanModifiers: []planmodifier.Int64{
					int64planmodifier.UseStateForUnknown(),
				},
			},
			"dtim_na": schema.Int64Attribute{
				MarkdownDescription: "DTIM period for the 5 GHz band (1-255). Only used when `dtim_mode` is `custom`. Computed from the controller when not set.",
				Optional:            true,
				Computed:            true,
				Validators: []validator.Int64{
					int64validator.Between(1, 255),
				},
				PlanModifiers: []planmodifier.Int64{
					int64planmodifier.UseStateForUnknown(),
				},
			},
			"dtim_6e": schema.Int64Attribute{
				MarkdownDescription: "DTIM period for the 6 GHz band (1-255). Only used when `dtim_mode` is `custom`. Computed from the controller when not set.",
				Optional:            true,
				Computed:            true,
				Validators: []validator.Int64{
					int64validator.Between(1, 255),
				},
				PlanModifiers: []planmodifier.Int64{
					int64planmodifier.UseStateForUnknown(),
				},
			},
			"group_rekey": schema.Int64Attribute{
				MarkdownDescription: "Group rekey interval in seconds (0 to disable). " +
					"Computed from the controller when not set.",
				Optional: true,
				Computed: true,
				PlanModifiers: []planmodifier.Int64{
					int64planmodifier.UseStateForUnknown(),
				},
			},
			"iapp_enabled": schema.BoolAttribute{
				MarkdownDescription: "Enable Inter-Access Point Protocol (802.11f) for faster roaming. Computed from the controller when not set.",
				Optional:            true,
				Computed:            true,
				PlanModifiers: []planmodifier.Bool{
					boolplanmodifier.UseStateForUnknown(),
				},
			},
			"enhanced_iot": schema.BoolAttribute{
				MarkdownDescription: "Enable enhanced IoT connectivity. When `true`, the " +
					"controller forces `iapp_enabled = true`, `wpa3.support = false`, " +
					"`wpa3.transition = false`, `pmf_mode = \"disabled\"` and `dtim_ng = 1`; " +
					"the provider pins those fields to match, so any conflicting values you " +
					"set for them are ignored (this disables WPA3 on the SSID).",
				Optional: true,
				Computed: true,
				PlanModifiers: []planmodifier.Bool{
					boolplanmodifier.UseStateForUnknown(),
				},
			},
			"hotspot2conf_enabled": schema.BoolAttribute{
				MarkdownDescription: "Enable Hotspot 2.0 configuration.",
				Optional:            true,
				Computed:            true,
				PlanModifiers: []planmodifier.Bool{
					boolplanmodifier.UseStateForUnknown(),
				},
			},
			"mlo_enabled": schema.BoolAttribute{
				MarkdownDescription: "Enable Multi-Link Operation (6 GHz).",
				Optional:            true,
				Computed:            true,
				PlanModifiers: []planmodifier.Bool{
					boolplanmodifier.UseStateForUnknown(),
				},
			},
			"bc_filter_list": schema.SetAttribute{
				MarkdownDescription: "List of MAC addresses for the broadcast filter. " +
					"The controller may populate this on its own, so it is computed when unset.",
				Optional:    true,
				Computed:    true,
				ElementType: types.StringType,
				PlanModifiers: []planmodifier.Set{
					setplanmodifier.UseStateForUnknown(),
				},
				Validators: []validator.Set{
					setvalidator.ValueStringsAre(validators.MACAddressValidator()),
				},
			},
			"timeouts": timeouts.Attributes(ctx, timeouts.Opts{
				Create: true,
				Read:   true,
				Update: true,
				Delete: true,
			}),
		},

		Blocks: map[string]schema.Block{
			"schedule": schema.ListNestedBlock{
				MarkdownDescription: "Start and stop schedules for the WLAN",
				NestedObject: schema.NestedBlockObject{
					Attributes: map[string]schema.Attribute{
						"day_of_week": schema.StringAttribute{
							MarkdownDescription: "Day of week for the block.",
							Required:            true,
							Validators: []validator.String{
								stringvalidator.OneOf(
									"sun",
									"mon",
									"tue",
									"wed",
									"thu",
									"fri",
									"sat",
								),
							},
						},
						"start": schema.SingleNestedAttribute{
							MarkdownDescription: "Start time of the block.",
							Required:            true,
							Attributes: map[string]schema.Attribute{
								"hour": schema.Int64Attribute{
									MarkdownDescription: "Start hour for the block (0-23).",
									Required:            true,
									Validators: []validator.Int64{
										int64validator.Between(0, 23),
									},
								},
								"minute": schema.Int64Attribute{
									MarkdownDescription: "Start minute for the block (0-59).",
									Optional:            true,
									Computed:            true,
									// Kept (#544): schedule is a plain list block the
									// configuration owns entry by entry, so this only
									// completes a declared start time to the full hour.
									Default: int64default.StaticInt64(0),
									Validators: []validator.Int64{
										int64validator.Between(0, 59),
									},
								},
							},
						},
						"duration": schema.StringAttribute{
							MarkdownDescription: "Length of the block, as a Go duration string. " +
								"The controller stores this value with one-minute resolution, so the " +
								"duration must be at least `1m` and a whole multiple of one minute " +
								"(e.g. `30m`, `2h`).",
							CustomType: timetypes.GoDurationType{},
							Required:   true,
							Validators: []validator.String{
								validators.GoDurationBetween(time.Minute, 7*24*time.Hour),
								validators.GoDurationMultipleOf(time.Minute),
							},
						},
						"name": schema.StringAttribute{
							MarkdownDescription: "Name of the block.",
							Optional:            true,
						},
					},
				},
			},
		},
	}
}

// UpgradeState migrates prior WLAN state to the current schema version.
//
//	v0 -> current: schedule[].duration changed from integer minutes to a
//	    GoDuration string.
//	v1 -> current: the flat wpa_*, wpa3_*, radius_*, ap_group_* and
//	    schedule[].start_* attributes moved into nested objects (see
//	    nestWLANState).
func (r *wlanFrameworkResource) UpgradeState(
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
						nestWLANState(state)
					},
				)
				if err != nil {
					resp.Diagnostics.AddError("Failed to upgrade WLAN state", err.Error())
					return
				}
				resp.DynamicValue = dv
			},
		}
	}

	return map[int64]resource.StateUpgrader{
		0: upgrader(func(state map[string]any) {
			util.EachObject(state, "schedule", func(sched map[string]any) {
				util.SetDurationField(sched, "duration", time.Minute)
			})
		}),
		1: upgrader(func(map[string]any) {}),
	}
}

// nestWLANState rewrites flat v0-v1 WLAN state into the nested-object layout
// introduced in schema v2. Keys that are absent are skipped, so it is safe to
// run on state from any earlier version.
func nestWLANState(state map[string]any) {
	util.NestFields(state, "wpa", map[string]string{
		"wpa_mode": "mode",
		"wpa_enc":  "enc",
	})
	util.NestFields(state, "wpa3", map[string]string{
		"wpa3_support":      "support",
		"wpa3_transition":   "transition",
		"wpa3_fast_roaming": "fast_roaming",
		"wpa3_enhanced_192": "enhanced_192",
	})
	util.NestFields(state, "radius", map[string]string{
		"radius_profile_id":       "profile_id",
		"radius_mac_auth_enabled": "mac_auth_enabled",
	})
	util.NestFields(state, "ap_group", map[string]string{
		"ap_group_ids":  "ids",
		"ap_group_mode": "mode",
	})
	util.EachObject(state, "schedule", func(sched map[string]any) {
		util.NestFields(sched, "start", map[string]string{
			"start_hour":   "hour",
			"start_minute": "minute",
		})
	})
}

func (r *wlanFrameworkResource) Configure(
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

// ModifyPlan reconciles the fields the controller forces when enhanced IoT is
// enabled. With `enhanced_iot = true` the controller silently overrides
// iapp_enabled, wpa3.support, wpa3.transition, pmf_mode and dtim_ng with fixed
// values, so a plan that kept the configured/default values would fail the
// post-apply consistency check (and re-propose them on every plan). Pin those
// fields to what the controller will return. When enhanced_iot is false (the
// common case) this is a no-op, so non-IoT WLANs are unaffected. See #283.
func (r *wlanFrameworkResource) ModifyPlan(
	ctx context.Context,
	req resource.ModifyPlanRequest,
	resp *resource.ModifyPlanResponse,
) {
	// No plan on destroy.
	if req.Plan.Raw.IsNull() {
		return
	}

	var plan wlanFrameworkResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	changed := applyEnhancedIotOverrides(&plan)

	radiusChanged, d := planRadiusDefaults(ctx, req, &plan)
	resp.Diagnostics.Append(d...)
	if resp.Diagnostics.HasError() {
		return
	}

	groupsChanged := planGroupDefaults(&plan)

	apGroupChanged, d := planApGroupDefault(ctx, req, &plan)
	resp.Diagnostics.Append(d...)
	if resp.Diagnostics.HasError() {
		return
	}

	bandChanged, d := planWLANBand(ctx, req, &plan)
	resp.Diagnostics.Append(d...)
	if resp.Diagnostics.HasError() {
		return
	}

	if changed || radiusChanged || groupsChanged || apGroupChanged || bandChanged {
		resp.Diagnostics.Append(resp.Plan.Set(ctx, &plan)...)
	}
}

// planWLANBand re-plans the legacy wlan_band when wlan_bands changes on update
// and the configuration leaves wlan_band unset. UseStateForUnknown carries the
// prior wlan_band, but the update derives a new one from wlan_bands (see
// wlanBandFromBands), so the apply would fail the consistency check (#841).
// The derived value is planned when there is one; otherwise (wlan_bands
// unknown, or no 2g/5g band) wlan_band is planned unknown. Creates and
// unchanged wlan_bands are left alone. Returns true when plan changed.
func planWLANBand(
	ctx context.Context,
	req resource.ModifyPlanRequest,
	plan *wlanFrameworkResourceModel,
) (bool, diag.Diagnostics) {
	var diags diag.Diagnostics
	if req.State.Raw.IsNull() {
		return false, diags
	}

	var configBand types.String
	var stateBands types.Set
	diags.Append(req.Config.GetAttribute(ctx, path.Root("wlan_band"), &configBand)...)
	diags.Append(req.State.GetAttribute(ctx, path.Root("wlan_bands"), &stateBands)...)
	if diags.HasError() || !configBand.IsNull() || plan.WLANBands.IsNull() ||
		plan.WLANBands.Equal(stateBands) {
		return false, diags
	}

	planned := types.StringUnknown()
	if !plan.WLANBands.IsUnknown() {
		var bands []string
		diags.Append(plan.WLANBands.ElementsAs(ctx, &bands, false)...)
		if diags.HasError() {
			return false, diags
		}
		if band := wlanBandFromBands(bands); band != "" {
			planned = types.StringValue(band)
		}
	}
	if plan.WLANBand.Equal(planned) {
		return false, diags
	}
	plan.WLANBand = planned
	return true, diags
}

// wlanBandFromBands derives the legacy wlan_band from wlan_bands: "both" for
// 2g and 5g, "2g" or "5g" for one of them, and "" when neither is present.
func wlanBandFromBands(bands []string) string {
	var contains2g, contains5g bool
	for _, band := range bands {
		switch band {
		case "2g":
			contains2g = true
		case "5g":
			contains5g = true
		}
	}
	switch {
	case contains2g && contains5g:
		return "both"
	case contains2g:
		return "2g"
	case contains5g:
		return "5g"
	}
	return ""
}

// planApGroupDefault gives ap_group its create-time shape (mode `all`, no ids,
// which Create resolves to the site's default AP group) when the configuration
// omits it. The group has no schema Default: a Default would also apply on
// update and reset an adopted SSID's AP group assignment to `all`, clearing
// its ap_group_ids (#544). On update UseStateForUnknown carries the prior
// object, so only a create reaches the fill-in. Returns true when plan changed.
func planApGroupDefault(
	ctx context.Context,
	req resource.ModifyPlanRequest,
	plan *wlanFrameworkResourceModel,
) (bool, diag.Diagnostics) {
	if !plan.ApGroup.IsNull() && !plan.ApGroup.IsUnknown() {
		return false, nil
	}
	var configApGroup types.Object
	diags := req.Config.GetAttribute(ctx, path.Root("ap_group"), &configApGroup)
	if diags.HasError() || !configApGroup.IsNull() {
		return false, diags
	}
	plan.ApGroup = wlanApGroupDefault()
	return true, diags
}

// planGroupDefaults gives the wpa and wpa3 groups their create-time shape when
// the configuration omits them (the groups carry no schema Default, because a
// Default holding the controller-computed leaves would overwrite an adopted
// SSID's values; on update UseStateForUnknown carries the prior object, so
// only the unknown/null case needs filling in). Returns true when plan changed.
func planGroupDefaults(plan *wlanFrameworkResourceModel) bool {
	changed := false
	if plan.WPA.IsNull() || plan.WPA.IsUnknown() {
		plan.WPA = wlanWPAPlanShape()
		changed = true
	}
	if plan.WPA3.IsNull() || plan.WPA3.IsUnknown() {
		plan.WPA3 = wlanWPA3PlanShape()
		changed = true
	}
	return changed
}

// planRadiusDefaults reproduces the flat radius_mac_auth_enabled default for
// the nested radius object without a schema Default (see wlanRadiusPlanShape):
// mac_auth_enabled defaults to false whenever the configuration does not set
// it, and when the block is omitted with no prior object to carry (create),
// the group takes its create-time shape. Returns true when plan was changed.
func planRadiusDefaults(
	ctx context.Context,
	req resource.ModifyPlanRequest,
	plan *wlanFrameworkResourceModel,
) (bool, diag.Diagnostics) {
	var diags diag.Diagnostics

	var configMacAuth types.Bool
	var configRadius types.Object
	diags.Append(req.Config.GetAttribute(
		ctx, path.Root("radius").AtName("mac_auth_enabled"), &configMacAuth)...)
	diags.Append(req.Config.GetAttribute(ctx, path.Root("radius"), &configRadius)...)
	if diags.HasError() || !configMacAuth.IsNull() || configRadius.IsUnknown() {
		return false, diags
	}

	if plan.Radius.IsNull() || plan.Radius.IsUnknown() {
		plan.Radius = wlanRadiusPlanShape()
		return true, diags
	}
	attrs := plan.Radius.Attributes()
	if v, ok := attrs["mac_auth_enabled"].(types.Bool); ok && !v.IsNull() && !v.IsUnknown() &&
		!v.ValueBool() {
		return false, diags
	}
	attrs["mac_auth_enabled"] = types.BoolValue(false)
	obj, d := types.ObjectValue(wlanRadiusAttrTypes(), attrs)
	diags.Append(d...)
	if diags.HasError() {
		return false, diags
	}
	plan.Radius = obj
	return true, diags
}

// applyEnhancedIotOverrides pins the fields the controller forces when
// enhanced IoT is enabled. Returns true if it changed the model. A no-op when
// enhanced_iot is not true.
func applyEnhancedIotOverrides(plan *wlanFrameworkResourceModel) bool {
	if !plan.EnhancedIot.ValueBool() {
		return false
	}
	plan.IappEnabled = types.BoolValue(true)
	plan.WPA3 = wlanWPA3Pinned(plan.WPA3)
	plan.PMFMode = types.StringValue("disabled")
	plan.DTIMNg = types.Int64Value(1)
	return true
}

// wlanWPA3Pinned returns wpa3 with `support` and `transition` forced to false,
// keeping the remaining leaves as planned. A null or unknown object starts from
// the create-time plan shape.
func wlanWPA3Pinned(wpa3 types.Object) types.Object {
	base := wpa3
	if base.IsNull() || base.IsUnknown() {
		base = wlanWPA3PlanShape()
	}
	attrs := make(map[string]attr.Value, len(wlanWPA3AttrTypes()))
	for name, v := range base.Attributes() {
		attrs[name] = v
	}
	attrs["support"] = types.BoolValue(false)
	attrs["transition"] = types.BoolValue(false)
	return types.ObjectValueMust(wlanWPA3AttrTypes(), attrs)
}

// setDefaultWLANGroupID populates wlan.WLANGroupID when it is empty. go-unifi
// serializes WLANGroupID without `omitempty`, so leaving it blank sends
// `"wlangroup_id":""` in every POST/PUT, which UniFi Network 10.x rejects with
// api.err.InvalidPayload. Default to the site's default WLAN group (mirrors the
// AP-group handling in Create).
func (r *wlanFrameworkResource) setDefaultWLANGroupID(
	ctx context.Context,
	site string,
	wlan *unifi.WLAN,
) error {
	if wlan.WLANGroupID != "" {
		return nil
	}
	groups, err := r.client.ListWLANGroup(ctx, site)
	if err != nil {
		return err
	}
	// The default WLAN group reports attr_hidden_id "Default" (note the casing
	// differs from AP groups, which use "default"); match case-insensitively.
	for _, group := range groups {
		if strings.EqualFold(group.HiddenID, "default") {
			wlan.WLANGroupID = group.ID
			return nil
		}
	}
	if len(groups) > 0 {
		wlan.WLANGroupID = groups[0].ID
	}
	return nil
}

func (r *wlanFrameworkResource) Create(
	ctx context.Context,
	req resource.CreateRequest,
	resp *resource.CreateResponse,
) {
	var plan wlanFrameworkResourceModel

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

	// Convert the plan to UniFi WLAN struct
	wlan, diags := r.planToWLAN(ctx, plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Write-only passphrase: read from config, use at apply time, never persist.
	passphraseWO := r.readPassphraseWO(ctx, req.Config, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	if !passphraseWO.IsNull() && !passphraseWO.IsUnknown() {
		wlan.Passphrase = passphraseWO.ValueString()
	}

	// UDM SE API requires ap_group.ids to be set even when ap_group.mode is "all".
	// Look up and set the default AP group ID if ap_group.mode is "all" and no ap_group.ids specified.
	if wlan.ApGroupMode == "all" && len(wlan.ApGroupIDs) == 0 {
		apGroups, err := r.client.ListAPGroup(ctx, site)
		if err != nil {
			resp.Diagnostics.AddError(
				"Error Listing AP Groups",
				"Could not list AP groups: "+err.Error(),
			)
			return
		}
		// Find the default AP group (attr_hidden_id == "default")
		for _, group := range apGroups {
			if group.HiddenId == "default" {
				wlan.ApGroupIDs = []string{group.ID}
				break
			}
		}
		// If no default found, use the first group
		if len(wlan.ApGroupIDs) == 0 && len(apGroups) > 0 {
			wlan.ApGroupIDs = []string{apGroups[0].ID}
		}
	}

	if err := r.setDefaultWLANGroupID(ctx, site, wlan); err != nil {
		resp.Diagnostics.AddError(
			"Error Listing WLAN Groups",
			"Could not list WLAN groups: "+err.Error(),
		)
		return
	}

	// Create the WLAN
	createdWLAN, err := r.client.CreateWLAN(ctx, site, wlan)
	if err != nil {
		resp.Diagnostics.AddError(
			"Error Creating WLAN",
			"Could not create WLAN: "+err.Error(),
		)
		return
	}

	// #406: some controllers silently drop "6g" from wlan_bands on the
	// initial create, yet accept the identical payload on a subsequent
	// update. Re-assert the intended band list once before giving up.
	createdWLAN = reassertWLANBands(ctx, r.client, site, wlan, createdWLAN)

	// Convert response back to model
	plannedPassphrase := plan.Passphrase
	diags = r.wlanToModel(ctx, createdWLAN, &plan, site)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	// The controller echoes the stored passphrase, including one sent through
	// passphrase_wo or generated by the controller, so state keeps the plan (#583).
	plan.Passphrase = plannedPassphrase

	identity := wlanIdentityModel{
		ID:   plan.ID,
		Site: types.StringValue(site),
	}
	resp.Diagnostics.Append(resp.Identity.Set(ctx, identity)...)
	diags = resp.State.Set(ctx, plan)
	resp.Diagnostics.Append(diags...)

	// If the controller still refuses a requested band after the re-assert,
	// fail with an actionable message instead of letting Terraform surface a
	// generic "Provider produced inconsistent result after apply". State was
	// set above, so the created WLAN is tracked (and tainted) rather than
	// orphaned on the controller (#406).
	if still := missingWLANBands(wlan.WLANBands, createdWLAN.WLANBands); len(still) > 0 {
		resp.Diagnostics.AddError(
			"Controller Refused Requested WLAN Band(s)",
			fmt.Sprintf(
				"WLAN %q was created, but the controller dropped the requested band(s) %v from "+
					"wlan_bands (it kept %v) and refused them again on an immediate follow-up "+
					"update. Controllers gate the 6GHz band on the WLAN's security settings "+
					"(WPA3/SAE with Protected Management Frames) and on the site having "+
					"6GHz-capable access points — adjust those, or remove the refused band(s) "+
					"from wlan_bands. The WLAN is recorded in state and marked tainted.",
				createdWLAN.Name, still, createdWLAN.WLANBands,
			),
		)
	}
}

// wlanUpdater is the narrow slice of the UniFi client that reassertWLANBands
// needs, so the retry can be unit-tested without a live controller.
type wlanUpdater interface {
	UpdateWLAN(ctx context.Context, site string, d *unifi.WLAN) (*unifi.WLAN, error)
}

// reassertWLANBands handles the controller-side half of #406: some controllers
// (observed on Network 10.4.x) silently drop "6g" from wlan_bands on the
// initial create, yet accept the identical payload on a subsequent update —
// which is exactly the manual workaround the issue reporter confirmed (create
// without 6g, then add it). The provider marshals the full requested band list
// on both paths, so when the create response comes back missing a requested
// band, re-assert the intended configuration once with an immediate update
// instead of failing the apply with a cryptic "inconsistent result" error.
// When the retry cannot help (update error or still-missing bands), the create
// response is kept and Create raises an actionable diagnostic.
func reassertWLANBands(
	ctx context.Context,
	client wlanUpdater,
	site string,
	requested *unifi.WLAN,
	created *unifi.WLAN,
) *unifi.WLAN {
	missing := missingWLANBands(requested.WLANBands, created.WLANBands)
	if len(missing) == 0 {
		return created
	}

	tflog.Warn(ctx, "Controller dropped requested wlan_bands on create; re-asserting via update",
		map[string]any{"wlan": created.Name, "missing_bands": missing})

	requested.ID = created.ID
	reasserted, err := client.UpdateWLAN(ctx, site, requested)
	if err != nil || reasserted == nil {
		if err != nil {
			tflog.Warn(ctx, "Re-asserting wlan_bands failed; keeping the create response",
				map[string]any{"wlan": created.Name, "error": err.Error()})
		}
		return created
	}
	return reasserted
}

// missingWLANBands returns the bands in requested that are absent from actual.
// A nil result means the controller kept every requested band (#406).
func missingWLANBands(requested, actual []string) []string {
	have := make(map[string]bool, len(actual))
	for _, band := range actual {
		have[band] = true
	}
	var missing []string
	for _, band := range requested {
		if !have[band] {
			missing = append(missing, band)
		}
	}
	return missing
}

func (r *wlanFrameworkResource) Read(
	ctx context.Context,
	req resource.ReadRequest,
	resp *resource.ReadResponse,
) {
	var state wlanFrameworkResourceModel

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

	// Read identity, falling back to state for resources created before
	// identity support (or refreshed from a string import).
	var identity wlanIdentityModel
	identityStored := req.Identity != nil && !req.Identity.Raw.IsFullyNull()
	if identityStored {
		resp.Diagnostics.Append(req.Identity.Get(ctx, &identity)...)
		if resp.Diagnostics.HasError() {
			return
		}
	}
	if (state.ID.IsNull() || state.ID.IsUnknown()) &&
		!identity.ID.IsNull() && identity.ID.ValueString() != "" {
		// Identity-only state (e.g. the refresh right after an identity-based
		// import of an old state): look the WLAN up by the identity id.
		state.ID = identity.ID
	}
	if (state.Site.IsNull() || state.Site.IsUnknown()) &&
		!identity.Site.IsNull() && identity.Site.ValueString() != "" {
		state.Site = identity.Site
	}

	site := state.Site.ValueString()
	if site == "" {
		site = r.client.Site
	}

	var wlan *unifi.WLAN
	var err error

	if !state.ID.IsNull() && !state.ID.IsUnknown() {
		wlan, err = r.client.GetWLAN(ctx, site, state.ID.ValueString())
		if err != nil {
			if isNotFound(err) {
				removeResourceOnRead(
					ctx,
					resp,
					wlanIdentityModel{ID: state.ID, Site: types.StringValue(site)},
				)
				return
			}
			resp.Diagnostics.AddError(
				"Error Reading WLAN",
				"Could not read WLAN with ID "+state.ID.ValueString()+": "+err.Error(),
			)
			return
		}
	} else {
		wlan, err = r.client.GetWLANByName(ctx, site, state.Name.ValueString())
		if err != nil {
			if isNotFound(err) {
				removeResourceOnRead(
					ctx,
					resp,
					wlanIdentityModel{ID: types.StringNull(), Site: types.StringValue(site)},
				)
				return
			}
			resp.Diagnostics.AddError(
				"Error Reading WLAN",
				"Could not read WLAN with Name "+state.Name.ValueString()+": "+err.Error(),
			)
			return
		}
	}

	// #392: passphrase is an Optional (non-computed) secret. When it is managed via
	// the write-only passphrase_wo attribute (or not managed at all) it is null in
	// config and state, yet the controller echoes the stored secret on read.
	// Persisting that echo makes every subsequent plan show
	// `passphrase = (sensitive) -> null`. Preserve the prior null so the write-only
	// workflow stays stable; a config-managed passphrase keeps round-tripping normally.
	priorPassphraseNull := state.Passphrase.IsNull()

	// Convert API response to model
	diags = r.wlanToModel(ctx, wlan, &state, site)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	if priorPassphraseNull {
		state.Passphrase = types.StringNull()
	}

	// Terraform rejects any modification of a stored identity (even filling a
	// previously-null attribute), so pass a stored identity through untouched
	// (resp.Identity is pre-populated from it) and only derive a fresh one
	// from state when none exists yet.
	if !identityStored {
		identity = wlanIdentityModel{
			ID:   state.ID,
			Site: types.StringValue(site),
		}
		resp.Diagnostics.Append(resp.Identity.Set(ctx, identity)...)
	}
	diags = resp.State.Set(ctx, state)
	resp.Diagnostics.Append(diags...)
}

// wlanDiffOptions lists the WLAN keys that a per-key comparison cannot handle.
// Clear holds the Optional-only attributes whose removal must reach the
// controller. vlan has no known empty value, so removing it fails before any
// request. Each group holds the keys of one nested attribute or one derived
// pair, because the controller validates the merged document.
var wlanDiffOptions = unifi.DiffOptions{
	Clear: []string{
		"networkconf_id",
		"mac_filter_list",
		"bc_filter_list",
		"ap_group_ids",
		"private_preshared_keys",
		"vlan",
	},
	Groups: [][]string{
		{"minrate_ng_enabled", "minrate_ng_data_rate_kbps"},
		{"minrate_na_enabled", "minrate_na_data_rate_kbps"},
		{"mac_filter_enabled", "mac_filter_list", "mac_filter_policy"},
		{"schedule_enabled", "schedule_with_duration"},
		{"wlan_band", "wlan_bands"},
		{"wpa_mode", "wpa_enc"},
		{"wpa3_support", "wpa3_transition", "wpa3_fast_roaming", "wpa3_enhanced_192"},
		{"radiusprofile_id", "radius_mac_auth_enabled"},
		{"ap_group_mode", "ap_group_ids"},
		{"roaming_assistant_na_enabled", "roaming_assistant_na_rssi"},
		{"roaming_assistant_6e_enabled", "roaming_assistant_6e_rssi"},
	},
}

// Update sends only the keys whose encoding differs between the prior state and
// the plan, so the controller keeps every field the configuration does not set.
func (r *wlanFrameworkResource) Update(
	ctx context.Context,
	req resource.UpdateRequest,
	resp *resource.UpdateResponse,
) {
	var prior wlanFrameworkResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &prior)...)
	if resp.Diagnostics.HasError() {
		return
	}

	mergedRaw, err := util.ResolveUnknowns(req.Plan.Raw, req.State.Raw)
	if err != nil {
		resp.Diagnostics.AddError(
			"Error Updating WLAN",
			"Could not resolve the planned values from prior state, no request was sent: "+
				err.Error(),
		)
		return
	}
	var merged wlanFrameworkResourceModel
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

	passphraseWO := r.readPassphraseWO(ctx, req.Config, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	before, diags := r.planToWLAN(ctx, prior)
	resp.Diagnostics.Append(diags...)
	after, diags := r.planToWLAN(ctx, merged)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	rotate := !merged.PassphraseWOVersion.IsNull() &&
		!merged.PassphraseWOVersion.Equal(prior.PassphraseWOVersion)
	if rotate && !passphraseWO.IsNull() && !passphraseWO.IsUnknown() {
		after.Passphrase = passphraseWO.ValueString()
	}

	patch, err := unifi.Diff(before, after, wlanDiffOptions)
	if err != nil {
		resp.Diagnostics.AddError(
			"Error Updating WLAN",
			"Could not build the update for WLAN with ID "+id+", no request was sent: "+
				err.Error(),
		)
		return
	}

	updatedWLAN, err := r.client.UpdateWLANPatch(ctx, site, id, patch)
	if err != nil {
		resp.Diagnostics.AddError(
			"Error Updating WLAN",
			fmt.Sprintf(
				"Could not update WLAN with ID %s: %s\n\nThe request set %s. The controller "+
					"validates the stored WLAN merged with these keys, so the error can concern "+
					"a field this update did not change.",
				id, err, strings.Join(slices.Sorted(maps.Keys(patch)), ", "),
			),
		)
		return
	}

	result := merged
	resp.Diagnostics.Append(r.wlanToModel(ctx, updatedWLAN, &result, site)...)
	if resp.Diagnostics.HasError() {
		return
	}
	// The controller echoes the stored passphrase, so state keeps the plan (#583).
	result.Passphrase = merged.Passphrase

	// Pass a stored identity through untouched; derive it from state only for
	// resources created before identity support.
	if req.Identity == nil || req.Identity.Raw.IsFullyNull() {
		identity := wlanIdentityModel{
			ID:   result.ID,
			Site: types.StringValue(site),
		}
		resp.Diagnostics.Append(resp.Identity.Set(ctx, identity)...)
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &result)...)
}

// readPassphraseWO reads the write-only passphrase_wo attribute from config.
// Write-only values are only available via the request config (never plan/state).
func (r *wlanFrameworkResource) readPassphraseWO(
	ctx context.Context,
	config tfsdk.Config,
	diags *diag.Diagnostics,
) types.String {
	var passphraseWO types.String
	diags.Append(config.GetAttribute(ctx, path.Root("passphrase_wo"), &passphraseWO)...)
	return passphraseWO
}

func (r *wlanFrameworkResource) Delete(
	ctx context.Context,
	req resource.DeleteRequest,
	resp *resource.DeleteResponse,
) {
	var state wlanFrameworkResourceModel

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

	site := state.Site.ValueString()
	if site == "" {
		site = r.client.Site
	}

	id := state.ID.ValueString()

	err := r.client.DeleteWLAN(ctx, site, id)
	if err != nil {
		resp.Diagnostics.AddError(
			"Error Deleting WLAN",
			"Could not delete WLAN with ID "+id+": "+err.Error(),
		)
		return
	}
}

func (r *wlanFrameworkResource) ImportState(
	ctx context.Context,
	req resource.ImportStateRequest,
	resp *resource.ImportStateResponse,
) {
	// Import by resource identity (import block with identity, Terraform
	// 1.12+). ImportStatePassthroughID leaves the state empty on this path, so
	// copy the identity attributes into state by hand.
	if req.ID == "" {
		var identity wlanIdentityModel
		resp.Diagnostics.Append(req.Identity.Get(ctx, &identity)...)
		if resp.Diagnostics.HasError() {
			return
		}
		if identity.ID.IsNull() || identity.ID.ValueString() == "" {
			resp.Diagnostics.AddError(
				"Invalid Import Identity",
				"WLAN identity must have `id` set.",
			)
			return
		}
		resp.Diagnostics.Append(
			resp.State.SetAttribute(ctx, path.Root("id"), identity.ID)...)
		if !identity.Site.IsNull() && identity.Site.ValueString() != "" {
			resp.Diagnostics.Append(
				resp.State.SetAttribute(ctx, path.Root("site"), identity.Site)...)
		}
		return
	}

	// Import by ID string (terraform import CLI, or import block with id set):
	// `[site:]id`, `[site:]name=<name>`, or `[site:]<name>`.
	site := ""
	idParts := strings.Split(req.ID, ":")
	if len(idParts) == 2 {
		site = idParts[0]
		resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("site"), site)...)
		req.ID = idParts[1]
	}

	rootAttributeName := "name"
	if strings.HasPrefix(req.ID, "name=") {
		req.ID = strings.TrimPrefix(req.ID, "name=")
	} else if isControllerID(req.ID) {
		rootAttributeName = "id"
	}

	resp.Diagnostics.Append(
		resp.State.SetAttribute(ctx, path.Root(rootAttributeName), req.ID)...)
	if rootAttributeName == "id" {
		// Mirror the import values into the resource identity; a name-based
		// import leaves the identity to be filled in by the first Read (the
		// id is not known yet, and a partially-null identity would otherwise
		// be locked in by the identity passthrough on refresh).
		resp.Diagnostics.Append(
			resp.Identity.SetAttribute(ctx, path.Root("id"), req.ID)...)
		if site != "" {
			resp.Diagnostics.Append(
				resp.Identity.SetAttribute(ctx, path.Root("site"), site)...)
		}
	}
}

// Helper functions for conversion and merging

func (r *wlanFrameworkResource) planToWLAN(
	ctx context.Context,
	plan wlanFrameworkResourceModel,
) (*unifi.WLAN, diag.Diagnostics) {
	var diags diag.Diagnostics

	wlan := &unifi.WLAN{
		ID:                       plan.ID.ValueString(),
		Name:                     plan.Name.ValueString(),
		NetworkID:                plan.NetworkID.ValueString(),
		UserGroupID:              plan.UserGroupID.ValueString(),
		Security:                 plan.Security.ValueString(),
		PMFMode:                  plan.PMFMode.ValueString(),
		Passphrase:               plan.Passphrase.ValueString(),
		HideSSID:                 plan.HideSSID.ValueBool(),
		IsGuest:                  plan.IsGuest.ValueBool(),
		Enabled:                  plan.Enabled.ValueBool(),
		VLANEnabled:              plan.VLANEnabled.ValueBool(),
		VLAN:                     plan.VLAN.ValueInt64Pointer(),
		MulticastEnhanceEnabled:  plan.MulticastEnhance.ValueBool(),
		NasIDentifierType:        plan.NasIDentifierType.ValueString(),
		No2GhzOui:                plan.No2GhzOui.ValueBool(),
		L2Isolation:              plan.L2Isolation.ValueBool(),
		ProxyArp:                 plan.ProxyArp.ValueBool(),
		BssTransition:            plan.BssTransition.ValueBool(),
		UapsdEnabled:             plan.Uapsd.ValueBool(),
		FastRoamingEnabled:       plan.FastRoamingEnabled.ValueBool(),
		MinrateSettingPreference: plan.MinrateSettingPreference.ValueString(),
		MinrateNgEnabled:         plan.MinimumDataRate2GKbps.ValueInt64() > 0,
		MinrateNgDataRateKbps:    plan.MinimumDataRate2GKbps.ValueInt64Pointer(),
		MinrateNaEnabled:         plan.MinimumDataRate5GKbps.ValueInt64() > 0,
		MinrateNaDataRateKbps:    plan.MinimumDataRate5GKbps.ValueInt64Pointer(),

		GroupRekey:         plan.GroupRekey.ValueInt64Pointer(),
		DTIMMode:           plan.DTIMMode.ValueString(),
		NameCombineEnabled: true,

		IappEnabled:         plan.IappEnabled.ValueBool(),
		EnhancedIot:         plan.EnhancedIot.ValueBool(),
		Hotspot2ConfEnabled: plan.Hotspot2ConfEnabled.ValueBool(),
		MloEnabled:          plan.MloEnabled.ValueBool(),
	}

	// Nested groups. A null/unknown group contributes nothing, exactly as its
	// flat attributes did when unset; a null/unknown leaf inside a known group
	// yields the zero value, as the flat leaf's Value* accessor did.
	wpa, ok, d := util.ObjectAs[wlanWPAModel](ctx, plan.WPA)
	diags.Append(d...)
	if diags.HasError() {
		return nil, diags
	}
	if ok {
		wlan.WPAMode = wpa.Mode.ValueString()
		wlan.WPAEnc = wpa.Enc.ValueString()
	}

	wpa3, ok, d := util.ObjectAs[wlanWPA3Model](ctx, plan.WPA3)
	diags.Append(d...)
	if diags.HasError() {
		return nil, diags
	}
	if ok {
		wlan.WPA3Support = wpa3.Support.ValueBool()
		wlan.WPA3Transition = wpa3.Transition.ValueBool()
		wlan.WPA3FastRoaming = wpa3.FastRoaming.ValueBool()
		wlan.WPA3Enhanced192 = wpa3.Enhanced192.ValueBool()
	}

	radius, ok, d := util.ObjectAs[wlanRadiusModel](ctx, plan.Radius)
	diags.Append(d...)
	if diags.HasError() {
		return nil, diags
	}
	if ok {
		wlan.RADIUSProfileID = radius.ProfileID.ValueString()
		wlan.RADIUSMACAuthEnabled = radius.MacAuthEnabled.ValueBool()
	}

	na, naOK, d := util.ObjectAs[wlanRoamingAssistantModel](ctx, plan.RoamingAssistantNa)
	diags.Append(d...)
	if diags.HasError() {
		return nil, diags
	}
	if naOK {
		wlan.RoamingAssistantNaEnabled = na.Enabled.ValueBool()
		if !na.Rssi.IsNull() && !na.Rssi.IsUnknown() {
			wlan.RoamingAssistantNaRssi = na.Rssi.ValueInt64Pointer()
		}
	}

	sixE, sixEOK, d := util.ObjectAs[wlanRoamingAssistantModel](ctx, plan.RoamingAssistant6E)
	diags.Append(d...)
	if diags.HasError() {
		return nil, diags
	}
	if sixEOK {
		wlan.RoamingAssistant6EEnabled = sixE.Enabled.ValueBool()
		if !sixE.Rssi.IsNull() && !sixE.Rssi.IsUnknown() {
			wlan.RoamingAssistant6ERssi = sixE.Rssi.ValueInt64Pointer()
		}
	}

	// DTIM per-band values (only sent when explicitly configured)
	if !plan.DTIMNg.IsNull() && !plan.DTIMNg.IsUnknown() {
		wlan.DTIMNg = plan.DTIMNg.ValueInt64Pointer()
	}
	if !plan.DTIMNa.IsNull() && !plan.DTIMNa.IsUnknown() {
		wlan.DTIMNa = plan.DTIMNa.ValueInt64Pointer()
	}
	if !plan.DTIM6E.IsNull() && !plan.DTIM6E.IsUnknown() {
		wlan.DTIM6E = plan.DTIM6E.ValueInt64Pointer()
	}

	// Broadcast filter list
	if !plan.BroadcastFilterList.IsNull() && !plan.BroadcastFilterList.IsUnknown() {
		var bcList []types.String
		diags.Append(plan.BroadcastFilterList.ElementsAs(ctx, &bcList, false)...)
		if diags.HasError() {
			return nil, diags
		}
		for _, mac := range bcList {
			wlan.BroadcastFilterList = append(wlan.BroadcastFilterList, mac.ValueString())
		}
	}

	// Handle MAC filter
	if !plan.MacFilter.IsNull() && !plan.MacFilter.IsUnknown() {
		var macFilter wlanMacFilterModel
		diags.Append(plan.MacFilter.As(ctx, &macFilter, basetypes.ObjectAsOptions{})...)
		if diags.HasError() {
			return nil, diags
		}

		wlan.MACFilterEnabled = macFilter.Enabled.ValueBool()
		wlan.MACFilterPolicy = macFilter.Policy.ValueString()

		if !macFilter.List.IsNull() && !macFilter.List.IsUnknown() {
			var macList []types.String
			diags.Append(macFilter.List.ElementsAs(ctx, &macList, false)...)
			if diags.HasError() {
				return nil, diags
			}

			for _, mac := range macList {
				wlan.MACFilterList = append(wlan.MACFilterList, mac.ValueString())
			}
		}
	}

	// Handle private pre-shared keys (PPSK)
	wlan.PrivatePresharedKeysEnabled = plan.PrivatePresharedKeysEnabled.ValueBool()
	if !plan.PrivatePresharedKeys.IsNull() && !plan.PrivatePresharedKeys.IsUnknown() {
		var ppskList []wlanPrivatePresharedKeyModel
		diags.Append(plan.PrivatePresharedKeys.ElementsAs(ctx, &ppskList, false)...)
		if diags.HasError() {
			return nil, diags
		}

		for _, ppsk := range ppskList {
			wlan.PrivatePresharedKeys = append(
				wlan.PrivatePresharedKeys,
				unifi.WLANPrivatePresharedKeys{
					NetworkID: ppsk.NetworkID.ValueString(),
					Password:  ppsk.Password.ValueString(),
				},
			)
		}
	}

	// Handle AP group
	apGroup, ok, d := util.ObjectAs[wlanApGroupModel](ctx, plan.ApGroup)
	diags.Append(d...)
	if diags.HasError() {
		return nil, diags
	}
	if ok {
		wlan.ApGroupMode = apGroup.Mode.ValueString()
		if !apGroup.IDs.IsNull() && !apGroup.IDs.IsUnknown() {
			var apGroupList []types.String
			diags.Append(apGroup.IDs.ElementsAs(ctx, &apGroupList, false)...)
			if diags.HasError() {
				return nil, diags
			}

			for _, apGroupID := range apGroupList {
				wlan.ApGroupIDs = append(wlan.ApGroupIDs, apGroupID.ValueString())
			}
		}
	}

	// Handle WLAN bands
	if !plan.WLANBands.IsNull() && !plan.WLANBands.IsUnknown() {
		var wlanBandsList []types.String
		diags.Append(plan.WLANBands.ElementsAs(ctx, &wlanBandsList, false)...)
		if diags.HasError() {
			return nil, diags
		}

		for _, band := range wlanBandsList {
			wlan.WLANBands = append(wlan.WLANBands, band.ValueString())
		}
		wlan.WLANBand = wlanBandFromBands(wlan.WLANBands)
	}

	// Handle schedule
	if !plan.Schedule.IsNull() && !plan.Schedule.IsUnknown() {
		var schedules []wlanScheduleModel
		diags.Append(plan.Schedule.ElementsAs(ctx, &schedules, false)...)
		if diags.HasError() {
			return nil, diags
		}

		for _, sched := range schedules {
			// A null/unknown start object leaves hour/minute unset, exactly as
			// null/unknown flat start_hour/start_minute did.
			start, _, d := util.ObjectAs[wlanScheduleStartModel](ctx, sched.Start)
			diags.Append(d...)
			if diags.HasError() {
				return nil, diags
			}
			wlan.ScheduleWithDuration = append(
				wlan.ScheduleWithDuration,
				unifi.WLANScheduleWithDuration{
					StartDaysOfWeek: []string{sched.DayOfWeek.ValueString()},
					StartHour:       start.Hour.ValueInt64Pointer(),
					StartMinute:     start.Minute.ValueInt64Pointer(),
					DurationMinutes: util.DurationUnitsPtr(sched.Duration, time.Minute),
					Name:            sched.Name.ValueString(),
				},
			)
		}
		wlan.ScheduleEnabled = len(wlan.ScheduleWithDuration) > 0
	}

	// The go-unifi schedule_with_duration field has no omitempty, so a nil slice
	// marshals as `null`, which the controller rejects with api.err.InvalidPayload.
	// Always send an empty list instead of null when there are no schedules.
	if wlan.ScheduleWithDuration == nil {
		wlan.ScheduleWithDuration = []unifi.WLANScheduleWithDuration{}
	}

	return wlan, diags
}

func privatePresharedKeysState(
	ctx context.Context,
	wlan *unifi.WLAN,
	prior types.List,
) (types.List, diag.Diagnostics) {
	var diags diag.Diagnostics
	ppskType := types.ObjectType{AttrTypes: wlanPrivatePresharedKeyModel{}.AttributeTypes()}

	// Disabled PPSK has no key state.
	if !wlan.PrivatePresharedKeysEnabled {
		return types.ListNull(ppskType), diags
	}
	if len(wlan.PrivatePresharedKeys) == 0 {
		return types.ListNull(ppskType), diags
	}

	// Build the state used for imports and real controller-side changes.
	values := make([]wlanPrivatePresharedKeyModel, len(wlan.PrivatePresharedKeys))
	for i, key := range wlan.PrivatePresharedKeys {
		values[i] = wlanPrivatePresharedKeyModel{
			NetworkID: types.StringValue(key.NetworkID),
			Password:  types.StringValue(key.Password),
		}
	}
	remote, d := types.ListValueFrom(ctx, ppskType, values)
	diags.Append(d...)
	if prior.IsNull() || prior.IsUnknown() || len(values) != len(prior.Elements()) {
		return remote, diags
	}

	// Keep prior secrets when the same bindings return in another order or without passwords.
	var keys []wlanPrivatePresharedKeyModel
	diags.Append(prior.ElementsAs(ctx, &keys, false)...)
	if diags.HasError() {
		return remote, diags
	}

	matched := make([]bool, len(keys))
	match := func(current unifi.WLANPrivatePresharedKeys) bool {
		for i, old := range keys {
			if matched[i] || old.NetworkID.ValueString() != current.NetworkID {
				continue
			}
			if current.Password != "" && old.Password.ValueString() != current.Password {
				continue
			}
			matched[i] = true
			return true
		}
		return false
	}

	// Match visible passwords before an omitted password can consume their entry.
	for _, current := range wlan.PrivatePresharedKeys {
		if current.Password != "" && !match(current) {
			return remote, diags
		}
	}
	for _, current := range wlan.PrivatePresharedKeys {
		if current.Password == "" && !match(current) {
			return remote, diags
		}
	}

	return prior, diags
}

func (r *wlanFrameworkResource) wlanToModel(
	ctx context.Context,
	wlan *unifi.WLAN,
	model *wlanFrameworkResourceModel,
	site string,
) diag.Diagnostics {
	var diags diag.Diagnostics

	model.ID = types.StringValue(wlan.ID)
	model.Site = types.StringValue(site)
	model.Name = types.StringValue(wlan.Name)

	if wlan.NetworkID != "" {
		model.NetworkID = types.StringValue(wlan.NetworkID)
	} else {
		model.NetworkID = types.StringNull()
	}

	model.UserGroupID = types.StringValue(wlan.UserGroupID)
	model.Security = types.StringValue(wlan.Security)

	wpa3, d := types.ObjectValueFrom(ctx, wlanWPA3AttrTypes(), wlanWPA3Model{
		Support:     types.BoolValue(wlan.WPA3Support),
		Transition:  types.BoolValue(wlan.WPA3Transition),
		FastRoaming: types.BoolValue(wlan.WPA3FastRoaming),
		Enhanced192: types.BoolValue(wlan.WPA3Enhanced192),
	})
	diags.Append(d...)
	model.WPA3 = wpa3

	if wlan.PMFMode != "" {
		model.PMFMode = types.StringValue(wlan.PMFMode)
	} else {
		model.PMFMode = types.StringValue("disabled")
	}

	// Only set passphrase if it's not empty (don't overwrite sensitive data unnecessarily)
	if wlan.Passphrase != "" {
		model.Passphrase = types.StringValue(wlan.Passphrase)
	}

	model.HideSSID = types.BoolValue(wlan.HideSSID)
	model.IsGuest = types.BoolValue(wlan.IsGuest)
	model.Enabled = types.BoolValue(wlan.Enabled)

	// Handle AP group
	apGroupIDs := types.SetNull(types.StringType)
	if len(wlan.ApGroupIDs) > 0 {
		apGroupValues := make([]attr.Value, len(wlan.ApGroupIDs))
		for i, id := range wlan.ApGroupIDs {
			apGroupValues[i] = types.StringValue(id)
		}
		apGroupIDs, d = types.SetValue(types.StringType, apGroupValues)
		diags.Append(d...)
	}
	apGroupMode := types.StringValue("all")
	if wlan.ApGroupMode != "" {
		apGroupMode = types.StringValue(wlan.ApGroupMode)
	}
	apGroup, d := types.ObjectValueFrom(ctx, wlanApGroupAttrTypes(), wlanApGroupModel{
		IDs:  apGroupIDs,
		Mode: apGroupMode,
	})
	diags.Append(d...)
	model.ApGroup = apGroup

	model.VLANEnabled = types.BoolValue(wlan.VLANEnabled)
	model.VLAN = types.Int64PointerValue(wlan.VLAN)

	if wlan.WLANBand != "" {
		model.WLANBand = types.StringValue(wlan.WLANBand)
	} else {
		model.WLANBand = types.StringValue("both")
	}

	// Deprecated no-op: v10 moved band steering to the access point, so the
	// WLAN never reports it. Keep whatever the model already carries — the
	// declared value on create/update, the prior state on read — and resolve a
	// never-configured Unknown to null (#388).
	if model.BandsteeringMode.IsUnknown() {
		model.BandsteeringMode = types.StringNull()
	}

	model.MulticastEnhance = types.BoolValue(wlan.MulticastEnhanceEnabled)

	// Handle MAC filter
	macFilterEnabled := types.BoolValue(wlan.MACFilterEnabled)
	macFilterPolicy := types.StringValue("deny")
	if wlan.MACFilterPolicy != "" {
		macFilterPolicy = types.StringValue(wlan.MACFilterPolicy)
	}

	var macFilterList types.Set
	if len(wlan.MACFilterList) > 0 {
		macValues := make([]attr.Value, len(wlan.MACFilterList))
		for i, mac := range wlan.MACFilterList {
			macValues[i] = types.StringValue(mac)
		}
		macFilterList, d = types.SetValue(types.StringType, macValues)
		diags.Append(d...)
	} else {
		macFilterList = types.SetNull(types.StringType)
	}

	macFilterObj, d := types.ObjectValue(
		map[string]attr.Type{
			"enabled": types.BoolType,
			"list":    types.SetType{ElemType: types.StringType},
			"policy":  types.StringType,
		},
		map[string]attr.Value{
			"enabled": macFilterEnabled,
			"list":    macFilterList,
			"policy":  macFilterPolicy,
		},
	)
	diags.Append(d...)
	model.MacFilter = macFilterObj

	// Handle private pre-shared keys (PPSK). The per-key password is sensitive
	// and not always echoed back by the controller; create and update decode
	// over the planned model, so privatePresharedKeysState keeps its passwords.
	model.PrivatePresharedKeysEnabled = types.BoolValue(wlan.PrivatePresharedKeysEnabled)

	model.PrivatePresharedKeys, d = privatePresharedKeysState(ctx, wlan, model.PrivatePresharedKeys)
	diags.Append(d...)

	radius, d := types.ObjectValueFrom(ctx, wlanRadiusAttrTypes(), wlanRadiusModel{
		ProfileID:      stringOrNull(wlan.RADIUSProfileID),
		MacAuthEnabled: types.BoolValue(wlan.RADIUSMACAuthEnabled),
	})
	diags.Append(d...)
	model.Radius = radius

	roamingNa, d := types.ObjectValueFrom(
		ctx, wlanRoamingAssistantAttrTypes(), wlanRoamingAssistantModel{
			Enabled: types.BoolValue(wlan.RoamingAssistantNaEnabled),
			Rssi:    types.Int64PointerValue(wlan.RoamingAssistantNaRssi),
		})
	diags.Append(d...)
	model.RoamingAssistantNa = roamingNa

	roaming6E, d := types.ObjectValueFrom(
		ctx, wlanRoamingAssistantAttrTypes(), wlanRoamingAssistantModel{
			Enabled: types.BoolValue(wlan.RoamingAssistant6EEnabled),
			Rssi:    types.Int64PointerValue(wlan.RoamingAssistant6ERssi),
		})
	diags.Append(d...)
	model.RoamingAssistant6E = roaming6E

	if wlan.NasIDentifierType != "" {
		model.NasIDentifierType = types.StringValue(wlan.NasIDentifierType)
	} else {
		model.NasIDentifierType = types.StringValue("bssid")
	}

	model.No2GhzOui = types.BoolValue(wlan.No2GhzOui)
	model.L2Isolation = types.BoolValue(wlan.L2Isolation)
	model.ProxyArp = types.BoolValue(wlan.ProxyArp)
	model.BssTransition = types.BoolValue(wlan.BssTransition)
	model.Uapsd = types.BoolValue(wlan.UapsdEnabled)
	model.FastRoamingEnabled = types.BoolValue(wlan.FastRoamingEnabled)

	if wlan.MinrateSettingPreference != "" {
		model.MinrateSettingPreference = types.StringValue(wlan.MinrateSettingPreference)
	} else {
		model.MinrateSettingPreference = types.StringValue("auto")
	}

	// The API omits these fields from GET responses when unset; map the missing
	// value to 0 (the schema default) instead of null to avoid perpetual
	// null->0 plan drift after import.
	if wlan.MinrateNgDataRateKbps != nil {
		model.MinimumDataRate2GKbps = types.Int64Value(*wlan.MinrateNgDataRateKbps)
	} else {
		model.MinimumDataRate2GKbps = types.Int64Value(0)
	}
	if wlan.MinrateNaDataRateKbps != nil {
		model.MinimumDataRate5GKbps = types.Int64Value(*wlan.MinrateNaDataRateKbps)
	} else {
		model.MinimumDataRate5GKbps = types.Int64Value(0)
	}

	wpaMode := types.StringValue("wpa2")
	if wlan.WPAMode != "" {
		wpaMode = types.StringValue(wlan.WPAMode)
	}
	wpaEnc := types.StringValue("ccmp")
	if wlan.WPAEnc != "" {
		wpaEnc = types.StringValue(wlan.WPAEnc)
	}
	wpa, d := types.ObjectValueFrom(ctx, wlanWPAAttrTypes(), wlanWPAModel{
		Mode: wpaMode,
		Enc:  wpaEnc,
	})
	diags.Append(d...)
	model.WPA = wpa

	if wlan.DTIMMode != "" {
		model.DTIMMode = types.StringValue(wlan.DTIMMode)
	} else {
		model.DTIMMode = types.StringValue("default")
	}
	model.GroupRekey = types.Int64PointerValue(wlan.GroupRekey)
	model.DTIMNg = types.Int64PointerValue(wlan.DTIMNg)
	model.DTIMNa = types.Int64PointerValue(wlan.DTIMNa)
	model.DTIM6E = types.Int64PointerValue(wlan.DTIM6E)
	model.IappEnabled = types.BoolValue(wlan.IappEnabled)
	model.EnhancedIot = types.BoolValue(wlan.EnhancedIot)
	model.Hotspot2ConfEnabled = types.BoolValue(wlan.Hotspot2ConfEnabled)
	model.MloEnabled = types.BoolValue(wlan.MloEnabled)

	if len(wlan.BroadcastFilterList) > 0 {
		bcValues := make([]attr.Value, len(wlan.BroadcastFilterList))
		for i, mac := range wlan.BroadcastFilterList {
			bcValues[i] = types.StringValue(mac)
		}
		bcSet, d := types.SetValue(types.StringType, bcValues)
		diags.Append(d...)
		model.BroadcastFilterList = bcSet
	} else {
		model.BroadcastFilterList = types.SetNull(types.StringType)
	}

	// Handle WLAN bands
	if len(wlan.WLANBands) > 0 {
		bandValues := make([]attr.Value, len(wlan.WLANBands))
		for i, band := range wlan.WLANBands {
			bandValues[i] = types.StringValue(band)
		}
		bandSet, d := types.SetValue(types.StringType, bandValues)
		diags.Append(d...)
		model.WLANBands = bandSet
	} else {
		model.WLANBands = types.SetNull(types.StringType)
	}

	// Handle schedule - convert WLANScheduleWithDuration back to individual schedule entries
	scheduleType := types.ObjectType{AttrTypes: wlanScheduleAttrTypes()}
	if len(wlan.ScheduleWithDuration) > 0 {
		var scheduleValues []attr.Value
		for _, sched := range wlan.ScheduleWithDuration {
			start, d := types.ObjectValueFrom(ctx, wlanScheduleStartAttrTypes(),
				wlanScheduleStartModel{
					Hour:   types.Int64PointerValue(sched.StartHour),
					Minute: types.Int64PointerValue(sched.StartMinute),
				})
			diags.Append(d...)
			// Each schedule can have multiple days of week, so we need to expand them
			for _, dow := range sched.StartDaysOfWeek {
				scheduleObj, d := types.ObjectValueFrom(ctx, wlanScheduleAttrTypes(),
					wlanScheduleModel{
						DayOfWeek: types.StringValue(dow),
						Start:     start,
						Duration:  util.DurationPtrValue(sched.DurationMinutes, time.Minute),
						Name:      types.StringValue(sched.Name),
					})
				diags.Append(d...)
				scheduleValues = append(scheduleValues, scheduleObj)
			}
		}
		scheduleList, d := types.ListValue(scheduleType, scheduleValues)
		diags.Append(d...)
		model.Schedule = scheduleList
	} else {
		model.Schedule = types.ListNull(scheduleType)
	}

	return diags
}

// ListResourceConfigSchema implements [list.ListResource].
func (r *wlanFrameworkResource) ListResourceConfigSchema(
	_ context.Context,
	_ list.ListResourceSchemaRequest,
	resp *list.ListResourceSchemaResponse,
) {
	resp.Schema = listschema.Schema{
		MarkdownDescription: "List WLANs in a site.",
		Attributes: map[string]listschema.Attribute{
			"site": listschema.StringAttribute{
				MarkdownDescription: "The name of the site to list WLANs from.",
				Optional:            true,
			},
		},
		Blocks: map[string]listschema.Block{
			"filter": listschema.ListNestedBlock{
				NestedObject: listschema.NestedBlockObject{
					Attributes: map[string]listschema.Attribute{
						"name": listschema.StringAttribute{
							MarkdownDescription: "The name of the filter to apply. Supported values are: `name`, `enabled`.",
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
func (r *wlanFrameworkResource) List(
	ctx context.Context,
	req list.ListRequest,
	stream *list.ListResultsStream,
) {
	var config wlanListConfigModel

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
	var filters []wlanListFilterModel
	if !config.Filter.IsNull() && !config.Filter.IsUnknown() {
		config.Filter.ElementsAs(ctx, &filters, false)
	}

	postFilters := make(map[string]string)
	for _, f := range filters {
		postFilters[f.Name.ValueString()] = f.Value.ValueString()
	}

	wlans, err := r.client.ListWLAN(ctx, site)
	if err != nil {
		var d diag.Diagnostics
		d.AddError("Error Listing WLANs", "Could not list WLANs: "+err.Error())
		stream.Results = list.ListResultsStreamDiagnostics(d)
		return
	}

	stream.Results = func(push func(list.ListResult) bool) {
		for _, wlan := range wlans {
			// Apply name filter.
			if val, ok := postFilters["name"]; ok {
				if wlan.Name != val {
					continue
				}
			}

			// Apply enabled filter.
			if val, ok := postFilters["enabled"]; ok {
				enabled := fmt.Sprintf("%t", wlan.Enabled)
				if enabled != val {
					continue
				}
			}

			result := req.NewListResult(ctx)
			result.DisplayName = wlan.Name

			// Set identity.
			result.Diagnostics.Append(
				result.Identity.SetAttribute(
					ctx,
					path.Root("id"),
					types.StringValue(wlan.ID),
				)...,
			)
			result.Diagnostics.Append(
				result.Identity.SetAttribute(
					ctx,
					path.Root("site"),
					types.StringValue(site),
				)...,
			)

			// Convert to model.
			var model wlanFrameworkResourceModel
			result.Diagnostics.Append(r.wlanToModel(ctx, &wlan, &model, site)...)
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
