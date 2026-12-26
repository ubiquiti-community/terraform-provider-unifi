package unifi

import (
	"context"
	"fmt"
	"time"

	"github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/list"
	listschema "github.com/hashicorp/terraform-plugin-framework/list/schema"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/identityschema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/ubiquiti-community/go-unifi/unifi"
	"github.com/ubiquiti-community/terraform-provider-unifi/unifi/util"
)

// Ensure provider defined types fully satisfy framework interfaces.
var (
	_ resource.Resource                = &firewallGroupResource{}
	_ resource.ResourceWithImportState = &firewallGroupResource{}
	_ resource.ResourceWithIdentity    = &firewallGroupResource{}
)

// Ensure provider defined types fully satisfy list interfaces.
var (
	_ list.ListResource              = &firewallGroupResource{}
	_ list.ListResourceWithConfigure = &firewallGroupResource{}
)

func NewFirewallGroupFrameworkResource() resource.Resource {
	return &firewallGroupResource{}
}

func NewFirewallGroupListResource() list.ListResource {
	return &firewallGroupResource{}
}

// firewallGroupResource defines the resource implementation.
type firewallGroupResource struct {
	client *Client
}

// firewallGroupResourceModel describes the resource data model.
type firewallGroupResourceModel struct {
	ID       types.String   `tfsdk:"id"`
	Site     types.String   `tfsdk:"site"`
	Name     types.String   `tfsdk:"name"`
	Type     types.String   `tfsdk:"type"`
	Members  types.Set      `tfsdk:"members"`
	Timeouts timeouts.Value `tfsdk:"timeouts"`
}

// firewallGroupIdentityModel describes the resource identity data model.
type firewallGroupIdentityModel struct {
	ID   types.String `tfsdk:"id"`
	Site types.String `tfsdk:"site"`
}

// firewallGroupListConfigModel describes the list configuration model.
type firewallGroupListConfigModel struct {
	Site   types.String `tfsdk:"site"`
	Filter types.List   `tfsdk:"filter"`
}

// firewallGroupListFilterModel represents a single name/value filter entry.
type firewallGroupListFilterModel struct {
	Name  types.String `tfsdk:"name"`
	Value types.String `tfsdk:"value"`
}

func (r *firewallGroupResource) Metadata(
	ctx context.Context,
	req resource.MetadataRequest,
	resp *resource.MetadataResponse,
) {
	resp.TypeName = req.ProviderTypeName + "_firewall_group"
}

// IdentitySchema implements [resource.ResourceWithIdentity].
func (r *firewallGroupResource) IdentitySchema(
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
func (r *firewallGroupResource) UpgradeIdentity(
	_ context.Context,
) map[int64]resource.IdentityUpgrader {
	return siteIdentityUpgraders(func() *Client { return r.client })
}

func (r *firewallGroupResource) Schema(
	ctx context.Context,
	req resource.SchemaRequest,
	resp *resource.SchemaResponse,
) {
	resp.Schema = schema.Schema{
		Description: "`unifi_firewall_group` manages groups of addresses, ports or domain names for use in firewall rules (`unifi_firewall_rule`) and policies.",

		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description: "The ID of the firewall group.",
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"site": schema.StringAttribute{
				Description: "The name of the site to associate the firewall group with.",
				Computed:    true,
				Optional:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"name": schema.StringAttribute{
				Description: "The name of the firewall group.",
				Required:    true,
			},
			"type": schema.StringAttribute{
				Description: "The type of the firewall group. Must be one of: `address-group`, `port-group`, `ipv6-address-group`, or `domain-group` (hostnames such as `example.com`; needs a controller that supports domain groups, UniFi Network 10.5 or later, as older ones reject it).",
				Required:    true,
				Validators: []validator.String{
					stringvalidator.OneOf(
						"address-group",
						"port-group",
						"ipv6-address-group",
						"domain-group",
					),
				},
			},
			"members": schema.SetAttribute{
				Description: "The members of the firewall group. For `domain-group` the controller " +
					"accepts only plain hostnames such as `example.com`, at least one and without " +
					"duplicates; it rejects empty lists, wildcards and IP addresses.",
				Required:    true,
				ElementType: types.StringType,
			},
			"timeouts": timeouts.Attributes(
				ctx,
				timeouts.Opts{Create: true, Read: true, Update: true, Delete: true},
			),
		},
	}
}

func (r *firewallGroupResource) Configure(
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

func (r *firewallGroupResource) Create(
	ctx context.Context,
	req resource.CreateRequest,
	resp *resource.CreateResponse,
) {
	var plan firewallGroupResourceModel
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

	// Convert model to API request
	firewallGroup, err := r.modelToAPIFirewallGroup(ctx, &plan)
	if err != nil {
		resp.Diagnostics.AddError(
			"Error Converting Firewall Group",
			fmt.Sprintf("Could not convert firewall group to API format: %s", err),
		)
		return
	}

	apiFirewallGroup, err := r.client.CreateFirewallGroup(ctx, site, firewallGroup)
	if err != nil {
		resp.Diagnostics.AddError(
			"Error Creating Firewall Group",
			fmt.Sprintf("Could not create firewall group: %s", err),
		)
		return
	}

	// Set state
	plan.ID = types.StringValue(apiFirewallGroup.ID)
	plan.Site = types.StringValue(site)
	resp.Diagnostics.Append(r.firewallGroupToModel(ctx, apiFirewallGroup, &plan, site)...)

	identity := firewallGroupIdentityModel{
		ID:   plan.ID,
		Site: plan.Site,
	}
	resp.Diagnostics.Append(resp.Identity.Set(ctx, identity)...)
	diags = resp.State.Set(ctx, plan)
	resp.Diagnostics.Append(diags...)
}

func (r *firewallGroupResource) Read(
	ctx context.Context,
	req resource.ReadRequest,
	resp *resource.ReadResponse,
) {
	var state firewallGroupResourceModel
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
	// identity support. This also lets Read work from an identity-only state
	// (the refresh right after an identity-based import).
	var identity firewallGroupIdentityModel
	if req.Identity != nil && !req.Identity.Raw.IsFullyNull() {
		resp.Diagnostics.Append(req.Identity.Get(ctx, &identity)...)
		if resp.Diagnostics.HasError() {
			return
		}
	} else {
		identity.ID = state.ID
		identity.Site = state.Site
	}

	id := state.ID.ValueString()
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

	firewallGroup, err := r.client.GetFirewallGroup(ctx, site, id)
	if err != nil {
		if _, ok := err.(*unifi.NotFoundError); ok {
			removeResourceOnRead(ctx, resp, identity)
			return
		}
		resp.Diagnostics.AddError(
			"Error Reading Firewall Group",
			fmt.Sprintf("Could not read firewall group %s: %s", id, err),
		)
		return
	}

	// Update state from API response
	resp.Diagnostics.Append(r.firewallGroupToModel(ctx, firewallGroup, &state, site)...)

	if identity.ID.IsNull() || identity.ID.ValueString() == "" {
		identity.ID = state.ID
	}
	resp.Diagnostics.Append(resp.Identity.Set(ctx, identity)...)
	diags = resp.State.Set(ctx, state)
	resp.Diagnostics.Append(diags...)
}

func (r *firewallGroupResource) Update(
	ctx context.Context,
	req resource.UpdateRequest,
	resp *resource.UpdateResponse,
) {
	var plan firewallGroupResourceModel
	diags := req.Plan.Get(ctx, &plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	var state firewallGroupResourceModel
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

	// Read current firewall group and merge with planned changes
	currentFirewallGroup, err := r.client.GetFirewallGroup(ctx, site, id)
	if err != nil {
		resp.Diagnostics.AddError(
			"Error Reading Firewall Group for Update",
			fmt.Sprintf("Could not read firewall group %s for update: %s", id, err),
		)
		return
	}

	// Apply current API values to state
	r.setResourceData(ctx, currentFirewallGroup, &state, site)

	// Apply plan changes to the state (merge pattern)
	if !plan.Name.IsNull() && !plan.Name.IsUnknown() {
		state.Name = plan.Name
	}
	if !plan.Type.IsNull() && !plan.Type.IsUnknown() {
		state.Type = plan.Type
	}
	if !plan.Members.IsNull() && !plan.Members.IsUnknown() {
		state.Members = plan.Members
	}

	// Convert updated state to API request
	firewallGroup, err := r.modelToAPIFirewallGroup(ctx, &state)
	if err != nil {
		resp.Diagnostics.AddError(
			"Error Converting Firewall Group for Update",
			fmt.Sprintf("Could not convert firewall group to API format: %s", err),
		)
		return
	}

	firewallGroup.ID = id
	firewallGroup.SiteID = site

	apiFirewallGroup, err := r.client.UpdateFirewallGroup(ctx, site, firewallGroup)
	if err != nil {
		resp.Diagnostics.AddError(
			"Error Updating Firewall Group",
			fmt.Sprintf("Could not update firewall group %s: %s", id, err),
		)
		return
	}

	// Update state from API response
	resp.Diagnostics.Append(r.firewallGroupToModel(ctx, apiFirewallGroup, &state, site)...)

	state.Timeouts = plan.Timeouts

	// Identity should not change during update; fall back to state for
	// resources created before identity support.
	identity := firewallGroupIdentityModel{
		ID:   state.ID,
		Site: state.Site,
	}
	if req.Identity != nil && !req.Identity.Raw.IsFullyNull() {
		resp.Diagnostics.Append(req.Identity.Get(ctx, &identity)...)
		if resp.Diagnostics.HasError() {
			return
		}
		if identity.ID.IsNull() || identity.ID.ValueString() == "" {
			identity.ID = state.ID
		}
	}
	resp.Diagnostics.Append(resp.Identity.Set(ctx, identity)...)
	diags = resp.State.Set(ctx, state)
	resp.Diagnostics.Append(diags...)
}

func (r *firewallGroupResource) Delete(
	ctx context.Context,
	req resource.DeleteRequest,
	resp *resource.DeleteResponse,
) {
	var state firewallGroupResourceModel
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

	err := r.client.DeleteFirewallGroup(ctx, site, id)
	if err != nil {
		if _, ok := err.(*unifi.NotFoundError); ok {
			return
		}
		resp.Diagnostics.AddError(
			"Error Deleting Firewall Group",
			fmt.Sprintf("Could not delete firewall group %s: %s", id, err),
		)
		return
	}
}

func (r *firewallGroupResource) ImportState(
	ctx context.Context,
	req resource.ImportStateRequest,
	resp *resource.ImportStateResponse,
) {
	// Identity-based import (import block with identity, Terraform 1.12+).
	if req.ID == "" {
		var identity firewallGroupIdentityModel
		resp.Diagnostics.Append(req.Identity.Get(ctx, &identity)...)
		if resp.Diagnostics.HasError() {
			return
		}
		resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), identity.ID)...)
		if !identity.Site.IsNull() && identity.Site.ValueString() != "" {
			resp.Diagnostics.Append(
				resp.State.SetAttribute(ctx, path.Root("site"), identity.Site)...,
			)
		}
		return
	}

	// Import by ID string ("id" or "site:id").
	idParts, diags := util.ParseImportID(req.ID, 1, 2)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	site := idParts["site"]
	id := idParts["id"]

	if site != "" {
		resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("site"), site)...)
	}

	if id != "" {
		resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), id)...)
	}

	// Mirror into identity so it is populated from the first refresh on.
	if resp.Identity != nil {
		resp.Diagnostics.Append(resp.Identity.SetAttribute(ctx, path.Root("id"), id)...)
		if site != "" {
			resp.Diagnostics.Append(
				resp.Identity.SetAttribute(ctx, path.Root("site"), site)...,
			)
		}
	}
}

// Helper methods

func (r *firewallGroupResource) modelToAPIFirewallGroup(
	ctx context.Context,
	model *firewallGroupResourceModel,
) (*unifi.FirewallGroup, error) {
	var members []string
	if !model.Members.IsNull() && !model.Members.IsUnknown() {
		diags := model.Members.ElementsAs(ctx, &members, false)
		if diags.HasError() {
			return nil, fmt.Errorf("could not convert members to string slice")
		}
	}

	return &unifi.FirewallGroup{
		Name:         model.Name.ValueString(),
		GroupType:    model.Type.ValueString(),
		GroupMembers: members,
	}, nil
}

func (r *firewallGroupResource) setResourceData(
	ctx context.Context,
	firewallGroup *unifi.FirewallGroup,
	model *firewallGroupResourceModel,
	site string,
) {
	r.firewallGroupToModel(ctx, firewallGroup, model, site)
}

// firewallGroupToModel populates the resource model from the API struct,
// setting every schema field. It is the reusable API->model converter shared
// by Read and List.
func (r *firewallGroupResource) firewallGroupToModel(
	ctx context.Context,
	api *unifi.FirewallGroup,
	model *firewallGroupResourceModel,
	site string,
) diag.Diagnostics {
	var diags diag.Diagnostics

	if api.ID != "" {
		model.ID = types.StringValue(api.ID)
	}

	model.Site = types.StringValue(site)

	if api.Name == "" {
		model.Name = types.StringNull()
	} else {
		model.Name = types.StringValue(api.Name)
	}

	if api.GroupType == "" {
		model.Type = types.StringNull()
	} else {
		model.Type = types.StringValue(api.GroupType)
	}

	if len(api.GroupMembers) == 0 {
		model.Members = types.SetNull(types.StringType)
	} else {
		membersList := make([]types.String, len(api.GroupMembers))
		for i, member := range api.GroupMembers {
			membersList[i] = types.StringValue(member)
		}
		membersSet, d := types.SetValueFrom(ctx, types.StringType, membersList)
		diags.Append(d...)
		model.Members = membersSet
	}

	return diags
}

// ListResourceConfigSchema implements [list.ListResource].
func (r *firewallGroupResource) ListResourceConfigSchema(
	_ context.Context,
	_ list.ListResourceSchemaRequest,
	resp *list.ListResourceSchemaResponse,
) {
	resp.Schema = listschema.Schema{
		MarkdownDescription: "List firewall groups in a site.",
		Attributes: map[string]listschema.Attribute{
			"site": listschema.StringAttribute{
				MarkdownDescription: "The name of the site to list firewall groups from.",
				Optional:            true,
			},
		},
		Blocks: map[string]listschema.Block{
			"filter": listschema.ListNestedBlock{
				NestedObject: listschema.NestedBlockObject{
					Attributes: map[string]listschema.Attribute{
						"name": listschema.StringAttribute{
							MarkdownDescription: "The name of the filter to apply. Supported values are: `name`, `type`.",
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
func (r *firewallGroupResource) List(
	ctx context.Context,
	req list.ListRequest,
	stream *list.ListResultsStream,
) {
	var config firewallGroupListConfigModel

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
	var filters []firewallGroupListFilterModel
	if !config.Filter.IsNull() && !config.Filter.IsUnknown() {
		config.Filter.ElementsAs(ctx, &filters, false)
	}

	postFilters := make(map[string]string)
	for _, f := range filters {
		postFilters[f.Name.ValueString()] = f.Value.ValueString()
	}

	groups, err := r.client.ListFirewallGroup(ctx, site)
	if err != nil {
		var d diag.Diagnostics
		d.AddError(
			"Error Listing Firewall Groups",
			"Could not list firewall groups: "+err.Error(),
		)
		stream.Results = list.ListResultsStreamDiagnostics(d)
		return
	}

	stream.Results = func(push func(list.ListResult) bool) {
		for _, group := range groups {
			// Apply name filter.
			if val, ok := postFilters["name"]; ok {
				if group.Name != val {
					continue
				}
			}

			// Apply type filter.
			if val, ok := postFilters["type"]; ok {
				if group.GroupType != val {
					continue
				}
			}

			result := req.NewListResult(ctx)

			// Display name: prefer name, fall back to ID.
			if group.Name != "" {
				result.DisplayName = group.Name
			} else {
				result.DisplayName = group.ID
			}

			// Set identity.
			result.Diagnostics.Append(
				result.Identity.SetAttribute(
					ctx,
					path.Root("id"),
					types.StringValue(group.ID),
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
			var model firewallGroupResourceModel
			result.Diagnostics.Append(
				r.firewallGroupToModel(ctx, &group, &model, site)...,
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
