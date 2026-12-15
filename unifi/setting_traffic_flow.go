package unifi

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/objectplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
	ui "github.com/ubiquiti-community/go-unifi/unifi"
	"github.com/ubiquiti-community/go-unifi/unifi/settings"
)

// The traffic_flow block of unifi_setting, stored by the controller as the
// traffic_flow setting: which traffic flow logging records. The go-unifi
// struct serializes its booleans without omitempty, so writes start from the
// stored document and only the configured attributes are overlaid.

type settingTrafficFlowModel struct {
	EnabledAllowedTraffic        types.Bool `tfsdk:"enabled_allowed_traffic"`
	GatewayDNSEnabled            types.Bool `tfsdk:"gateway_dns_enabled"`
	UnifiServicesEnabled         types.Bool `tfsdk:"unifi_services_enabled"`
	UnifiDeviceManagementEnabled types.Bool `tfsdk:"unifi_device_management_enabled"`
}

var trafficFlowAttrTypes = map[string]attr.Type{
	"enabled_allowed_traffic":         types.BoolType,
	"gateway_dns_enabled":             types.BoolType,
	"unifi_services_enabled":          types.BoolType,
	"unifi_device_management_enabled": types.BoolType,
}

func trafficFlowSchemaAttribute() schema.Attribute {
	return schema.SingleNestedAttribute{
		MarkdownDescription: "Flow logging (Settings > CyberSecure > Traffic Logging): which " +
			"traffic is logged as flows. Attributes not set are taken from the controller.",
		Optional: true,
		Computed: true,
		PlanModifiers: []planmodifier.Object{
			objectplanmodifier.UseStateForUnknown(),
		},
		Attributes: map[string]schema.Attribute{
			"enabled_allowed_traffic": schema.BoolAttribute{
				MarkdownDescription: "Log allowed traffic as well as blocked traffic (\"All " +
					"Traffic\"), which may increase resource usage. When `false`, flow logging " +
					"is limited to blocked traffic.",
				Optional: true,
				Computed: true,
			},
			"gateway_dns_enabled": schema.BoolAttribute{
				MarkdownDescription: "Additional flows: log local traffic from devices that use " +
					"the UniFi gateway as their DNS server.",
				Optional: true,
				Computed: true,
			},
			"unifi_services_enabled": schema.BoolAttribute{
				MarkdownDescription: "Additional flows: log traffic from UniFi devices to online " +
					"services such as Site Manager.",
				Optional: true,
				Computed: true,
			},
			"unifi_device_management_enabled": schema.BoolAttribute{
				MarkdownDescription: "Additional flows: log management and connectivity traffic " +
					"from UniFi devices.",
				Optional: true,
				Computed: true,
			},
		},
	}
}

// persistTrafficFlow writes the planned traffic_flow block obj: the configured
// attributes are overlaid on the stored document and only the keys that
// changed are sent. action ("Creating" or "Updating") names the operation in
// an error.
func (r *settingResource) persistTrafficFlow(
	ctx context.Context,
	site string,
	obj types.Object,
	action string,
	diags *diag.Diagnostics,
) {
	var m settingTrafficFlowModel
	diags.Append(obj.As(ctx, &m, basetypes.ObjectAsOptions{})...)
	if diags.HasError() {
		return
	}
	_, stored, err := ui.GetSetting[*settings.TrafficFlow](r.client.ApiClient, ctx, site)
	if err == nil || isNotFound(err) {
		err = r.writeSetting(ctx, site, trafficFlowModelToSetting(&m, stored))
	}
	if err != nil {
		diags.AddError("Error "+action+" Traffic Flow Setting", err.Error())
	}
}

func trafficFlowModelToSetting(
	m *settingTrafficFlowModel,
	base *settings.TrafficFlow,
) *settings.TrafficFlow {
	setting := &settings.TrafficFlow{}
	if base != nil {
		*setting = *base
	}
	for _, f := range []struct {
		v   types.Bool
		dst *bool
	}{
		{m.EnabledAllowedTraffic, &setting.EnabledAllowedTraffic},
		{m.GatewayDNSEnabled, &setting.GatewayDNSEnabled},
		{m.UnifiServicesEnabled, &setting.UnifiServicesEnabled},
		{m.UnifiDeviceManagementEnabled, &setting.UnifiDeviceManagementEnabled},
	} {
		if isKnown(f.v) {
			*f.dst = f.v.ValueBool()
		}
	}
	return setting
}

// readTrafficFlow refreshes the traffic_flow block if it is present in data.
func (r *settingResource) readTrafficFlow(
	ctx context.Context,
	site string,
	data *settingResourceModel,
	diags *diag.Diagnostics,
) {
	if !isKnown(data.TrafficFlow) {
		data.TrafficFlow = types.ObjectNull(trafficFlowAttrTypes)
		return
	}
	_, s, err := ui.GetSetting[*settings.TrafficFlow](r.client.ApiClient, ctx, site)
	if err != nil {
		if !isNotFound(err) {
			diags.AddError("Error Reading Traffic Flow Setting", err.Error())
			return
		}
		// The controller stores no such setting: read the section as unset so
		// the plan writes it again.
		data.TrafficFlow = types.ObjectNull(trafficFlowAttrTypes)
		return
	}
	obj, d := types.ObjectValueFrom(ctx, trafficFlowAttrTypes, settingTrafficFlowModel{
		EnabledAllowedTraffic:        types.BoolValue(s.EnabledAllowedTraffic),
		GatewayDNSEnabled:            types.BoolValue(s.GatewayDNSEnabled),
		UnifiServicesEnabled:         types.BoolValue(s.UnifiServicesEnabled),
		UnifiDeviceManagementEnabled: types.BoolValue(s.UnifiDeviceManagementEnabled),
	})
	diags.Append(d...)
	data.TrafficFlow = obj
}
