package unifi

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/listvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/objectplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
	ui "github.com/ubiquiti-community/go-unifi/unifi"
	"github.com/ubiquiti-community/go-unifi/unifi/settings"
	"github.com/ubiquiti-community/terraform-provider-unifi/unifi/util"
)

// The netflow block of unifi_setting, stored by the controller as the netflow
// setting: exporting flow records to a NetFlow/IPFIX collector. The go-unifi
// struct serializes enabled and auto_engine_id_enabled without omitempty, so
// writes start from the stored document and only the configured attributes
// are overlaid.

type settingNetflowModel struct {
	Enabled             types.Bool   `tfsdk:"enabled"`
	NetworkIDs          types.List   `tfsdk:"network_ids"`
	Server              types.String `tfsdk:"server"`
	Port                types.Int64  `tfsdk:"port"`
	Version             types.Int64  `tfsdk:"version"`
	AutoEngineIDEnabled types.Bool   `tfsdk:"auto_engine_id_enabled"`
	EngineID            types.Int64  `tfsdk:"engine_id"`
	ExportFrequency     types.Int64  `tfsdk:"export_frequency"`
	RefreshRate         types.Int64  `tfsdk:"refresh_rate"`
	SamplingMode        types.String `tfsdk:"sampling_mode"`
	SamplingRate        types.Int64  `tfsdk:"sampling_rate"`
}

var netflowAttrTypes = map[string]attr.Type{
	"enabled":                types.BoolType,
	"network_ids":            types.ListType{ElemType: types.StringType},
	"server":                 types.StringType,
	"port":                   types.Int64Type,
	"version":                types.Int64Type,
	"auto_engine_id_enabled": types.BoolType,
	"engine_id":              types.Int64Type,
	"export_frequency":       types.Int64Type,
	"refresh_rate":           types.Int64Type,
	"sampling_mode":          types.StringType,
	"sampling_rate":          types.Int64Type,
}

func netflowSchemaAttribute() schema.Attribute {
	return schema.SingleNestedAttribute{
		MarkdownDescription: "NetFlow (IPFIX) export (Settings > CyberSecure > Traffic Logging): " +
			"the gateway sends flow records of the selected networks to a collector. Using " +
			"NetFlow has an impact on performance. Attributes not set are taken from the " +
			"controller.",
		Optional: true,
		Computed: true,
		PlanModifiers: []planmodifier.Object{
			objectplanmodifier.UseStateForUnknown(),
		},
		Attributes: map[string]schema.Attribute{
			"enabled": schema.BoolAttribute{
				MarkdownDescription: "Whether flow records are exported. The controller then " +
					"requires `server` and at least one network in `network_ids`.",
				Optional: true,
				Computed: true,
			},
			"network_ids": schema.ListAttribute{
				MarkdownDescription: "IDs of the networks whose traffic is exported. To stop " +
					"exporting, set `enabled = false` rather than emptying the list.",
				ElementType: types.StringType,
				Optional:    true,
				Computed:    true,
				Validators: []validator.List{
					listvalidator.SizeAtLeast(1),
				},
			},
			"server": schema.StringAttribute{
				MarkdownDescription: "Collector address: an IPv4 or IPv6 address or a hostname.",
				Optional:            true,
				Computed:            true,
				Validators: []validator.String{
					stringvalidator.LengthBetween(1, 253),
				},
			},
			"port": schema.Int64Attribute{
				MarkdownDescription: "Collector port (1024-65535).",
				Optional:            true,
				Computed:            true,
				Validators: []validator.Int64{
					int64validator.Between(1024, 65535),
				},
			},
			"version": schema.Int64Attribute{
				MarkdownDescription: "NetFlow version: `5`, `9` or `10` (IPFIX). Version 5 " +
					"does not support IPv6.",
				Optional: true,
				Computed: true,
				Validators: []validator.Int64{
					int64validator.OneOf(5, 9, 10),
				},
			},
			"auto_engine_id_enabled": schema.BoolAttribute{
				MarkdownDescription: "Let the gateway choose the engine ID, which helps the " +
					"collector tell multiple exporters apart. When `false`, `engine_id` is used.",
				Optional: true,
				Computed: true,
			},
			"engine_id": schema.Int64Attribute{
				MarkdownDescription: "Engine ID used when `auto_engine_id_enabled` is `false`.",
				Optional:            true,
				Computed:            true,
				Validators: []validator.Int64{
					int64validator.AtLeast(1),
				},
			},
			"export_frequency": schema.Int64Attribute{
				MarkdownDescription: "Timeout rate in minutes (1-60): how often templates are " +
					"resent.",
				Optional: true,
				Computed: true,
				Validators: []validator.Int64{
					int64validator.Between(1, 60),
				},
			},
			"refresh_rate": schema.Int64Attribute{
				MarkdownDescription: "Refresh rate in packets: how often the templates " +
					"describing the data format are sent.",
				Optional: true,
				Computed: true,
				Validators: []validator.Int64{
					int64validator.AtLeast(1),
				},
			},
			"sampling_mode": schema.StringAttribute{
				MarkdownDescription: "Which flows are sent to the collector: `off` (all), " +
					"`hash` (selected by hash, which can reduce resource usage), `random` or " +
					"`deterministic` (one per `sampling_rate` interval).",
				Optional: true,
				Computed: true,
				Validators: []validator.String{
					stringvalidator.OneOf("off", "hash", "random", "deterministic"),
				},
			},
			"sampling_rate": schema.Int64Attribute{
				MarkdownDescription: "Sampling rate (2-16383): a rate of 100 selects one flow " +
					"in every 100. Not used when `sampling_mode` is `off`.",
				Optional: true,
				Computed: true,
				Validators: []validator.Int64{
					int64validator.Between(2, 16383),
				},
			},
		},
	}
}

// persistNetflow writes the planned netflow block obj: the configured
// attributes are overlaid on the stored document and only the keys that
// changed are sent. action ("Creating" or "Updating") names the operation in
// an error.
func (r *settingResource) persistNetflow(
	ctx context.Context,
	site string,
	obj types.Object,
	action string,
	diags *diag.Diagnostics,
) {
	var m settingNetflowModel
	diags.Append(obj.As(ctx, &m, basetypes.ObjectAsOptions{})...)
	if diags.HasError() {
		return
	}
	_, stored, err := ui.GetSetting[*settings.Netflow](r.client.ApiClient, ctx, site)
	if err == nil || isNotFound(err) {
		err = r.writeSetting(ctx, site, netflowModelToSetting(ctx, &m, stored))
	}
	if err != nil {
		diags.AddError("Error "+action+" NetFlow Setting", err.Error())
	}
}

func netflowModelToSetting(
	ctx context.Context,
	m *settingNetflowModel,
	base *settings.Netflow,
) *settings.Netflow {
	setting := &settings.Netflow{}
	if base != nil {
		*setting = *base
	}
	if isKnown(m.Enabled) {
		setting.Enabled = m.Enabled.ValueBool()
	}
	if isKnown(m.NetworkIDs) {
		setting.NetworkIDs = util.ConvertStringSliceToAPIValue(ctx, m.NetworkIDs)
	}
	if isKnown(m.Server) {
		setting.Server = m.Server.ValueString()
	}
	if isKnown(m.AutoEngineIDEnabled) {
		setting.AutoEngineIDEnabled = m.AutoEngineIDEnabled.ValueBool()
	}
	if isKnown(m.SamplingMode) {
		setting.SamplingMode = m.SamplingMode.ValueString()
	}
	for _, f := range []struct {
		v   types.Int64
		dst **int64
	}{
		{m.Port, &setting.Port},
		{m.Version, &setting.Version},
		{m.EngineID, &setting.EngineID},
		{m.ExportFrequency, &setting.ExportFrequency},
		{m.RefreshRate, &setting.RefreshRate},
		{m.SamplingRate, &setting.SamplingRate},
	} {
		if isKnown(f.v) {
			*f.dst = f.v.ValueInt64Pointer()
		}
	}
	return setting
}

// readNetflow refreshes the netflow block if it is present in data.
func (r *settingResource) readNetflow(
	ctx context.Context,
	site string,
	data *settingResourceModel,
	diags *diag.Diagnostics,
) {
	if !isKnown(data.Netflow) {
		data.Netflow = types.ObjectNull(netflowAttrTypes)
		return
	}
	_, s, err := ui.GetSetting[*settings.Netflow](r.client.ApiClient, ctx, site)
	if err != nil {
		if !isNotFound(err) {
			diags.AddError("Error Reading NetFlow Setting", err.Error())
			return
		}
		// The controller stores no such setting: read the section as unset so
		// the plan writes it again.
		data.Netflow = types.ObjectNull(netflowAttrTypes)
		return
	}
	networkIDs := types.ListNull(types.StringType)
	if s.NetworkIDs != nil {
		// Keep the configured order when the controller returns the same
		// networks reordered.
		prior, _ := data.Netflow.Attributes()["network_ids"].(types.List)
		var d diag.Diagnostics
		networkIDs, d = listInPriorOrder(ctx, prior, s.NetworkIDs)
		diags.Append(d...)
	}
	obj, d := types.ObjectValue(netflowAttrTypes, map[string]attr.Value{
		"enabled":                types.BoolValue(s.Enabled),
		"network_ids":            networkIDs,
		"server":                 util.StringValueOrNull(s.Server),
		"port":                   types.Int64PointerValue(s.Port),
		"version":                types.Int64PointerValue(s.Version),
		"auto_engine_id_enabled": types.BoolValue(s.AutoEngineIDEnabled),
		"engine_id":              types.Int64PointerValue(s.EngineID),
		"export_frequency":       types.Int64PointerValue(s.ExportFrequency),
		"refresh_rate":           types.Int64PointerValue(s.RefreshRate),
		"sampling_mode":          util.StringValueOrNull(s.SamplingMode),
		"sampling_rate":          types.Int64PointerValue(s.SamplingRate),
	})
	diags.Append(d...)
	data.Netflow = obj
}
