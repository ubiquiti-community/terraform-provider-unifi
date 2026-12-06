package unifi

import (
	"context"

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

// The global_nat block of unifi_setting, stored by the controller as the
// global_nat setting: whether the gateway masquerades the traffic of its
// networks, and which networks are left out.

type settingGlobalNatModel struct {
	Mode               types.String `tfsdk:"mode"`
	ExcludedNetworkIDs types.List   `tfsdk:"excluded_network_ids"`
}

var globalNatAttrTypes = map[string]attr.Type{
	"mode":                 types.StringType,
	"excluded_network_ids": types.ListType{ElemType: types.StringType},
}

// globalNatModes are the modes the global_nat setting accepts.
var globalNatModes = []string{"auto", "custom", "off"}

func globalNatSchemaAttribute() schema.Attribute {
	return schema.SingleNestedAttribute{
		MarkdownDescription: "Global NAT Settings: which networks get the gateway's automatic " +
			"source NAT (masquerade) for their internet traffic, shown on each network as " +
			"\"Auto Internet Source IP / NAT\".",
		Optional: true,
		Computed: true,
		PlanModifiers: []planmodifier.Object{
			objectplanmodifier.UseStateForUnknown(),
		},
		Attributes: map[string]schema.Attribute{
			"mode": schema.StringAttribute{
				MarkdownDescription: "`auto` masquerades every network, `custom` every network " +
					"except those in `excluded_network_ids`, and `off` none.",
				Required: true,
				Validators: []validator.String{
					stringvalidator.OneOf(globalNatModes...),
				},
			},
			"excluded_network_ids": schema.ListAttribute{
				MarkdownDescription: "IDs of the networks left out of masquerade NAT in `custom` " +
					"mode. `[]` clears the list. Taken from the controller when not set.",
				ElementType: types.StringType,
				Optional:    true,
				Computed:    true,
			},
		},
	}
}

// persistGlobalNat writes the planned global_nat block obj: the configured
// fields are overlaid on the stored document and only the keys that changed
// are sent. action ("Creating" or "Updating") names the operation in an error.
func (r *settingResource) persistGlobalNat(
	ctx context.Context,
	site string,
	obj types.Object,
	action string,
	diags *diag.Diagnostics,
) {
	var m settingGlobalNatModel
	diags.Append(obj.As(ctx, &m, basetypes.ObjectAsOptions{})...)
	if diags.HasError() {
		return
	}
	_, stored, err := ui.GetSetting[*settings.GlobalNat](r.client.ApiClient, ctx, site)
	if err == nil || isNotFound(err) {
		setting, emptyLists := globalNatModelToSetting(ctx, &m, stored)
		err = r.writeSetting(ctx, site, setting, emptyLists...)
	}
	if err != nil {
		diags.AddError("Error "+action+" Global NAT Setting", err.Error())
	}
}

// globalNatModelToSetting overlays m on base. It also returns the list keys m
// sets to an empty list, which the setting struct cannot express.
func globalNatModelToSetting(
	ctx context.Context,
	m *settingGlobalNatModel,
	base *settings.GlobalNat,
) (*settings.GlobalNat, []string) {
	setting := &settings.GlobalNat{}
	if base != nil {
		*setting = *base
	}
	if isKnown(m.Mode) {
		setting.Mode = m.Mode.ValueString()
	}
	var emptyLists []string
	if isKnown(m.ExcludedNetworkIDs) {
		setting.ExcludedNetworkIDs = util.ConvertStringSliceToAPIValue(ctx, m.ExcludedNetworkIDs)
		if len(setting.ExcludedNetworkIDs) == 0 {
			emptyLists = append(emptyLists, "excluded_network_ids")
		}
	}
	return setting, emptyLists
}

// readGlobalNat refreshes the global_nat block if it is present in data.
func (r *settingResource) readGlobalNat(
	ctx context.Context,
	site string,
	data *settingResourceModel,
	diags *diag.Diagnostics,
) {
	if !isKnown(data.GlobalNat) {
		data.GlobalNat = types.ObjectNull(globalNatAttrTypes)
		return
	}
	_, s, err := ui.GetSetting[*settings.GlobalNat](r.client.ApiClient, ctx, site)
	if err != nil {
		if !isNotFound(err) {
			diags.AddError("Error Reading Global NAT Setting", err.Error())
			return
		}
		// The controller stores no such setting: read the section as unset so
		// the plan writes it again.
		data.GlobalNat = types.ObjectNull(globalNatAttrTypes)
		return
	}
	// Keep the configured order when the controller returns the same networks
	// reordered.
	prior, _ := data.GlobalNat.Attributes()["excluded_network_ids"].(types.List)
	excluded, d := listInPriorOrder(ctx, prior, nonNilStrings(s.ExcludedNetworkIDs))
	diags.Append(d...)
	obj, d := types.ObjectValue(globalNatAttrTypes, map[string]attr.Value{
		"mode":                 types.StringValue(s.Mode),
		"excluded_network_ids": excluded,
	})
	diags.Append(d...)
	data.GlobalNat = obj
}
