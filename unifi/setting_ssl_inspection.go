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
)

// The ssl_inspection block of unifi_setting, stored by the controller as the
// ssl_inspection setting. Only the mode is modeled: the document also holds the
// distribution of the inspection certificate to users
// (identity_certificate_all_users, ...), which writeSetting leaves alone
// because it sends only the keys that change.

type settingSslInspectionModel struct {
	State types.String `tfsdk:"state"`
}

var sslInspectionAttrTypes = map[string]attr.Type{
	"state": types.StringType,
}

// sslInspectionStates are the modes the ssl_inspection setting accepts.
var sslInspectionStates = []string{"off", "simple", "advanced"}

func sslInspectionSchemaAttribute() schema.Attribute {
	return schema.SingleNestedAttribute{
		MarkdownDescription: "SSL inspection, shown as Deep Inspection in Settings > " +
			"CyberSecure: decrypting and inspecting encrypted traffic. Only the mode is " +
			"managed: inspection profiles, the inspection certificate and its distribution " +
			"to users keep their controller values.",
		Optional: true,
		Computed: true,
		PlanModifiers: []planmodifier.Object{
			objectplanmodifier.UseStateForUnknown(),
		},
		Attributes: map[string]schema.Attribute{
			"state": schema.StringAttribute{
				MarkdownDescription: "SSL inspection mode: `off`, `simple` (inspect with the " +
					"default inspection profile) or `advanced` (inspect with the custom " +
					"inspection profiles, of which the UI requires at least one).",
				Required: true,
				Validators: []validator.String{
					stringvalidator.OneOf(sslInspectionStates...),
				},
			},
		},
	}
}

// persistSslInspection writes the planned ssl_inspection block obj: the mode
// is overlaid on the stored document and only the keys that changed are sent.
// action ("Creating" or "Updating") names the operation in an error.
func (r *settingResource) persistSslInspection(
	ctx context.Context,
	site string,
	obj types.Object,
	action string,
	diags *diag.Diagnostics,
) {
	var m settingSslInspectionModel
	diags.Append(obj.As(ctx, &m, basetypes.ObjectAsOptions{})...)
	if diags.HasError() {
		return
	}
	_, stored, err := ui.GetSetting[*settings.SslInspection](r.client.ApiClient, ctx, site)
	if err == nil || isNotFound(err) {
		err = r.writeSetting(ctx, site, sslInspectionModelToSetting(&m, stored))
	}
	if err != nil {
		diags.AddError("Error "+action+" SSL Inspection Setting", err.Error())
	}
}

func sslInspectionModelToSetting(
	m *settingSslInspectionModel,
	base *settings.SslInspection,
) *settings.SslInspection {
	setting := &settings.SslInspection{}
	if base != nil {
		*setting = *base
	}
	if isKnown(m.State) {
		setting.State = m.State.ValueString()
	}
	return setting
}

// readSslInspection refreshes the ssl_inspection block if it is present in
// data.
func (r *settingResource) readSslInspection(
	ctx context.Context,
	site string,
	data *settingResourceModel,
	diags *diag.Diagnostics,
) {
	if !isKnown(data.SslInspection) {
		data.SslInspection = types.ObjectNull(sslInspectionAttrTypes)
		return
	}
	_, s, err := ui.GetSetting[*settings.SslInspection](r.client.ApiClient, ctx, site)
	if err != nil {
		if !isNotFound(err) {
			diags.AddError("Error Reading SSL Inspection Setting", err.Error())
			return
		}
		// The controller stores no such setting: read the section as unset so
		// the plan writes it again.
		data.SslInspection = types.ObjectNull(sslInspectionAttrTypes)
		return
	}
	obj, d := types.ObjectValueFrom(ctx, sslInspectionAttrTypes, settingSslInspectionModel{
		State: types.StringValue(s.State),
	})
	diags.Append(d...)
	data.SslInspection = obj
}
