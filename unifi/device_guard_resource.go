package unifi

import (
	"context"
	"fmt"
	"slices"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	ui "github.com/ubiquiti-community/go-unifi/unifi"
)

type deviceGuardResource struct{ client *Client }

func NewDeviceGuardResource() resource.Resource { return &deviceGuardResource{} }

type deviceGuardModel struct {
	ID                 types.String `tfsdk:"id"`
	Site               types.String `tfsdk:"site"`
	Enabled            types.Bool   `tfsdk:"enabled"`
	NetworkMode        types.String `tfsdk:"network_mode"`
	NetworkIDs         types.Set    `tfsdk:"network_ids"`
	Response           types.String `tfsdk:"response"`
	KeepInternetAccess types.Bool   `tfsdk:"keep_internet_access"`
	AutoRelease        types.Bool   `tfsdk:"auto_release"`
	ExcludedMACs       types.Set    `tfsdk:"excluded_macs"`
	LearningEnabled    types.Bool   `tfsdk:"learning_enabled"`
	Decoys             types.Set    `tfsdk:"decoys"`
}

type deviceGuardDecoy struct {
	NetworkID types.String `tfsdk:"network_id"`
	IPAddress types.String `tfsdk:"ip_address"`
	Version   types.String `tfsdk:"version"`
	State     types.String `tfsdk:"state"`
}

func (r *deviceGuardResource) Metadata(
	_ context.Context,
	req resource.MetadataRequest,
	resp *resource.MetadataResponse,
) {
	resp.TypeName = req.ProviderTypeName + "_device_guard"
}

func (r *deviceGuardResource) Configure(
	_ context.Context,
	req resource.ConfigureRequest,
	resp *resource.ConfigureResponse,
) {
	if req.ProviderData == nil {
		return
	}
	client, ok := req.ProviderData.(*Client)
	if !ok {
		resp.Diagnostics.AddError(
			"Unexpected provider data",
			fmt.Sprintf("Expected *Client, got %T", req.ProviderData),
		)
		return
	}
	r.client = client
}

func (r *deviceGuardResource) Schema(
	_ context.Context,
	_ resource.SchemaRequest,
	resp *resource.SchemaResponse,
) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manages the Device Guard settings for one UniFi Network site (11.2+). Use one resource per site. The controller assigns the decoy addresses. Destroying the resource leaves the settings in place. Set enabled to false and apply to disable detection.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Site name.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"site": schema.StringAttribute{
				Optional:            true,
				Computed:            true,
				MarkdownDescription: "Site name. Defaults to the provider site.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"enabled": schema.BoolAttribute{
				Required:            true,
				MarkdownDescription: "Enable Device Guard.",
			},
			"network_mode": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Protect all eligible networks (all) or selected networks (custom).",
				Validators:          []validator.String{stringvalidator.OneOf("all", "custom")},
			},
			"network_ids": schema.SetAttribute{
				ElementType:         types.StringType,
				Optional:            true,
				Computed:            true,
				MarkdownDescription: "Network IDs to protect. Required in custom mode.",
			},
			"response": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Controller response to a detection. Supported actions depend on the controller and site.",
				Validators: []validator.String{
					stringvalidator.OneOf("observe", "alert", "block", "quarantine"),
				},
			},
			"keep_internet_access": schema.BoolAttribute{
				Optional:            true,
				Computed:            true,
				MarkdownDescription: "Keep internet access during containment. Omit to preserve the controller setting.",
			},
			"auto_release": schema.BoolAttribute{
				Optional:            true,
				Computed:            true,
				MarkdownDescription: "Release contained clients after 24 hours. Omit to preserve the current interval.",
			},
			"excluded_macs": schema.SetAttribute{
				Optional:            true,
				Computed:            true,
				ElementType:         types.StringType,
				MarkdownDescription: "Excluded client MAC addresses. Omit to preserve exclusions or specify an empty set to clear them.",
			},
			"learning_enabled": schema.BoolAttribute{
				Optional:            true,
				Computed:            true,
				MarkdownDescription: "Enable the learning period. Omit to leave the controller learning state alone.",
			},
			"decoys": schema.SetNestedAttribute{
				Computed:            true,
				MarkdownDescription: "Decoys assigned by the controller.",
				NestedObject: schema.NestedAttributeObject{Attributes: map[string]schema.Attribute{
					"network_id": schema.StringAttribute{
						Computed:            true,
						MarkdownDescription: "Network containing this decoy.",
					},
					"ip_address": schema.StringAttribute{
						Computed:            true,
						MarkdownDescription: "Assigned address, if available.",
					},
					"version": schema.StringAttribute{
						Computed:            true,
						MarkdownDescription: "IP version.",
					},
					"state": schema.StringAttribute{
						Computed:            true,
						MarkdownDescription: "Provisioning state reported by the controller.",
					},
				}},
			},
		},
	}
}

func (r *deviceGuardResource) ValidateConfig(
	ctx context.Context,
	req resource.ValidateConfigRequest,
	resp *resource.ValidateConfigResponse,
) {
	var m deviceGuardModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() || m.NetworkIDs.IsUnknown() {
		return
	}
	if m.NetworkMode.ValueString() == "custom" && len(m.NetworkIDs.Elements()) == 0 {
		resp.Diagnostics.AddAttributeError(
			path.Root("network_ids"),
			"Missing protected networks",
			"Specify at least one network ID for custom mode.",
		)
	}
	if m.NetworkMode.ValueString() == "all" && len(m.NetworkIDs.Elements()) > 0 {
		resp.Diagnostics.AddAttributeError(
			path.Root("network_ids"),
			"Unexpected protected networks",
			"Omit network IDs for all mode.",
		)
	}
}

func (m *deviceGuardModel) config(
	ctx context.Context,
	current ui.DeviceGuardConfig,
	d *diag.Diagnostics,
) ui.DeviceGuardConfig {
	current.Enabled = m.Enabled.ValueBool()
	current.NetworkMode = m.NetworkMode.ValueString()
	current.Response = m.Response.ValueString()
	current.NetworkIDs = []string{}
	if current.NetworkMode == "custom" {
		d.Append(m.NetworkIDs.ElementsAs(ctx, &current.NetworkIDs, false)...)
		slices.Sort(current.NetworkIDs)
	}
	if !m.ExcludedMACs.IsUnknown() && !m.ExcludedMACs.IsNull() {
		d.Append(m.ExcludedMACs.ElementsAs(ctx, &current.ExcludedMACs, false)...)
		slices.Sort(current.ExcludedMACs)
	}
	if v := m.KeepInternetAccess.ValueBoolPointer(); !m.KeepInternetAccess.IsUnknown() && v != nil {
		current.KeepInternetAccess = *v
	}
	if !m.AutoRelease.IsUnknown() && !m.AutoRelease.IsNull() {
		current.AutoReleaseHours = nil
		if m.AutoRelease.ValueBool() {
			hours := int64(24)
			current.AutoReleaseHours = &hours
		}
	}
	current.LearningEnabled = nil
	if !m.LearningEnabled.IsUnknown() {
		current.LearningEnabled = m.LearningEnabled.ValueBoolPointer()
	}
	return current
}

func (r *deviceGuardResource) refresh(
	ctx context.Context,
	site string,
	state *tfsdk.State,
	d *diag.Diagnostics,
) {
	g, err := r.client.GetDeviceGuardSetting(ctx, site)
	if err != nil {
		d.AddError("Unable to read Device Guard settings", err.Error())
		return
	}
	m := deviceGuardModel{
		ID: types.StringValue(
			site,
		),
		Site:        types.StringValue(site),
		Enabled:     types.BoolValue(g.Enabled),
		NetworkMode: types.StringValue(g.NetworkMode),
		Response:    types.StringValue(g.Response),
		KeepInternetAccess: types.BoolValue(
			g.KeepInternetAccess,
		),
		AutoRelease:     types.BoolValue(g.AutoReleaseHours != nil),
		LearningEnabled: types.BoolPointerValue(g.LearningEnabled),
	}
	var diags diag.Diagnostics
	m.NetworkIDs, diags = types.SetValueFrom(
		ctx,
		types.StringType,
		append([]string{}, g.NetworkIDs...),
	)
	d.Append(diags...)
	m.ExcludedMACs, diags = types.SetValueFrom(
		ctx,
		types.StringType,
		append([]string{}, g.ExcludedMACs...),
	)
	d.Append(diags...)
	decoys := make([]deviceGuardDecoy, 0, len(g.Decoys))
	for _, v := range g.Decoys {
		decoys = append(
			decoys,
			deviceGuardDecoy{
				NetworkID: types.StringValue(v.NetworkID),
				IPAddress: types.StringValue(v.IPAddress),
				Version:   types.StringValue(v.Version),
				State:     types.StringValue(v.State),
			},
		)
	}
	m.Decoys, diags = types.SetValueFrom(
		ctx,
		types.ObjectType{
			AttrTypes: map[string]attr.Type{
				"network_id": types.StringType,
				"ip_address": types.StringType,
				"version":    types.StringType,
				"state":      types.StringType,
			},
		},
		decoys,
	)
	d.Append(diags...)
	if !d.HasError() {
		d.Append(state.Set(ctx, &m)...)
	}
}

func (r *deviceGuardResource) apply(
	ctx context.Context,
	plan tfsdk.Plan,
	config tfsdk.Config,
	state *tfsdk.State,
	d *diag.Diagnostics,
) {
	var m deviceGuardModel
	d.Append(plan.Get(ctx, &m)...)
	if d.HasError() {
		return
	}
	site := m.Site.ValueString()
	if site == "" {
		site = r.client.Site
	}
	g, err := r.client.GetDeviceGuardSetting(ctx, site)
	if err != nil {
		d.AddError("Unable to read Device Guard before update", err.Error())
		return
	}
	// Optional computed values in the plan can be carried over from old state.
	// Only override settings the user still manages.
	var desired deviceGuardModel
	d.Append(config.Get(ctx, &desired)...)
	if d.HasError() {
		return
	}
	if desired.LearningEnabled.IsNull() {
		m.LearningEnabled = types.BoolNull()
	}
	if desired.AutoRelease.IsNull() {
		m.AutoRelease = types.BoolNull()
	}
	if desired.KeepInternetAccess.IsNull() {
		m.KeepInternetAccess = types.BoolNull()
	}
	if desired.ExcludedMACs.IsNull() {
		m.ExcludedMACs = types.SetNull(types.StringType)
	}
	cfg := m.config(ctx, g.DeviceGuardConfig, d)
	if d.HasError() {
		return
	}
	if err := r.client.UpdateDeviceGuardSetting(ctx, site, cfg); err != nil {
		d.AddError("Unable to update Device Guard", err.Error())
		return
	}
	r.refresh(ctx, site, state, d)
}

func (r *deviceGuardResource) Create(
	ctx context.Context,
	req resource.CreateRequest,
	resp *resource.CreateResponse,
) {
	r.apply(ctx, req.Plan, req.Config, &resp.State, &resp.Diagnostics)
}

func (r *deviceGuardResource) Update(
	ctx context.Context,
	req resource.UpdateRequest,
	resp *resource.UpdateResponse,
) {
	r.apply(ctx, req.Plan, req.Config, &resp.State, &resp.Diagnostics)
}

func (r *deviceGuardResource) Read(
	ctx context.Context,
	req resource.ReadRequest,
	resp *resource.ReadResponse,
) {
	var site string
	resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root("site"), &site)...)
	if !resp.Diagnostics.HasError() {
		r.refresh(ctx, site, &resp.State, &resp.Diagnostics)
	}
}

func (r *deviceGuardResource) Delete(
	context.Context,
	resource.DeleteRequest,
	*resource.DeleteResponse,
) {
	// Site settings outlive Terraform management.
}

func (r *deviceGuardResource) ImportState(
	ctx context.Context,
	req resource.ImportStateRequest,
	resp *resource.ImportStateResponse,
) {
	resource.ImportStatePassthroughID(ctx, path.Root("site"), req, resp)
}
