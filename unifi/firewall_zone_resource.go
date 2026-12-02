package unifi

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/list"
	listschema "github.com/hashicorp/terraform-plugin-framework/list/schema"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/identityschema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/ubiquiti-community/go-unifi/unifi"
)

// Ensure provider defined types fully satisfy framework interfaces.
var (
	_ resource.Resource                = &firewallZoneResource{}
	_ resource.ResourceWithImportState = &firewallZoneResource{}
	_ resource.ResourceWithIdentity    = &firewallZoneResource{}
)

// Ensure provider defined types fully satisfy list interfaces.
var (
	_ list.ListResource              = &firewallZoneResource{}
	_ list.ListResourceWithConfigure = &firewallZoneResource{}
)

func NewFirewallZoneResource() resource.Resource {
	return &firewallZoneResource{}
}

func NewFirewallZoneListResource() list.ListResource {
	return &firewallZoneResource{}
}

// firewallZoneResource defines the resource implementation.
type firewallZoneResource struct {
	client *Client
}

// firewallZoneIdentityModel describes the resource identity data model.
type firewallZoneIdentityModel struct {
	ID   types.String `tfsdk:"id"`
	Site types.String `tfsdk:"site"`
}

// firewallZoneListConfigModel describes the list configuration model.
type firewallZoneListConfigModel struct {
	Site   types.String `tfsdk:"site"`
	Filter types.List   `tfsdk:"filter"`
}

// firewallZoneListFilterModel represents a single name/value filter entry.
type firewallZoneListFilterModel struct {
	Name  types.String `tfsdk:"name"`
	Value types.String `tfsdk:"value"`
}

// firewallZoneResourceModel describes the resource data model.
type firewallZoneResourceModel struct {
	ID          types.String   `tfsdk:"id"`
	Site        types.String   `tfsdk:"site"`
	Name        types.String   `tfsdk:"name"`
	NetworkIDs  types.List     `tfsdk:"network_ids"`
	ZoneKey     types.String   `tfsdk:"zone_key"`
	DefaultZone types.Bool     `tfsdk:"default_zone"`
	Timeouts    timeouts.Value `tfsdk:"timeouts"`
}

func (r *firewallZoneResource) Metadata(
	ctx context.Context,
	req resource.MetadataRequest,
	resp *resource.MetadataResponse,
) {
	resp.TypeName = req.ProviderTypeName + "_firewall_zone"
}

// IdentitySchema implements [resource.ResourceWithIdentity].
func (r *firewallZoneResource) IdentitySchema(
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
func (r *firewallZoneResource) UpgradeIdentity(
	_ context.Context,
) map[int64]resource.IdentityUpgrader {
	return siteIdentityUpgraders(func() *Client { return r.client })
}

func (r *firewallZoneResource) Schema(
	ctx context.Context,
	req resource.SchemaRequest,
	resp *resource.SchemaResponse,
) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manages a zone-based firewall zone (UniFi OS 8.x+). Create a zone and " +
			"attach networks to it, then reference its `id` from `unifi_firewall_policy`.",

		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				MarkdownDescription: "The ID of the firewall zone.",
				Computed:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"site": schema.StringAttribute{
				MarkdownDescription: "The name of the site the zone belongs to.",
				Optional:            true,
				Computed:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"name": schema.StringAttribute{
				MarkdownDescription: "The name of the firewall zone.",
				Required:            true,
			},
			"network_ids": schema.ListAttribute{
				MarkdownDescription: "IDs of the networks assigned to this zone.",
				ElementType:         types.StringType,
				Optional:            true,
				Computed:            true,
			},
			"zone_key": schema.StringAttribute{
				MarkdownDescription: "The controller-assigned key of the zone.",
				Computed:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"default_zone": schema.BoolAttribute{
				MarkdownDescription: "Whether this is a controller default zone.",
				Computed:            true,
			},
			"timeouts": timeouts.Attributes(
				ctx,
				timeouts.Opts{Create: true, Read: true, Update: true, Delete: true},
			),
		},
	}
}

func (r *firewallZoneResource) Configure(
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

func (r *firewallZoneResource) Create(
	ctx context.Context,
	req resource.CreateRequest,
	resp *resource.CreateResponse,
) {
	var data firewallZoneResourceModel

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

	zone, diags := r.modelToFirewallZone(ctx, &data)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	site := data.Site.ValueString()
	if site == "" {
		site = r.client.Site
	}

	created, err := r.client.CreateFirewallZone(ctx, site, zone)
	if err != nil {
		resp.Diagnostics.AddError("Error Creating Firewall Zone", err.Error())
		return
	}

	resp.Diagnostics.Append(r.firewallZoneToModel(ctx, created, &data, site)...)
	identity := firewallZoneIdentityModel{
		ID:   data.ID,
		Site: data.Site,
	}
	resp.Diagnostics.Append(resp.Identity.Set(ctx, identity)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *firewallZoneResource) Read(
	ctx context.Context,
	req resource.ReadRequest,
	resp *resource.ReadResponse,
) {
	var data firewallZoneResourceModel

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

	// Read identity, falling back to state for resources created before
	// identity support. This also lets Read work from an identity-only state
	// (the refresh right after an identity-based import).
	var identity firewallZoneIdentityModel
	if req.Identity != nil && !req.Identity.Raw.IsFullyNull() {
		resp.Diagnostics.Append(req.Identity.Get(ctx, &identity)...)
		if resp.Diagnostics.HasError() {
			return
		}
	} else {
		identity.ID = data.ID
		identity.Site = data.Site
	}

	id := data.ID.ValueString()
	if id == "" {
		id = identity.ID.ValueString()
	}
	site := data.Site.ValueString()
	if site == "" {
		site = identity.Site.ValueString()
	}
	if site == "" {
		site = r.client.Site
	}

	zone, err := r.client.GetFirewallZone(ctx, site, id)
	if _, ok := err.(*unifi.NotFoundError); ok {
		zone, err = adoptMigrated(id,
			func() ([]unifi.FirewallZone, error) { return r.client.ListFirewallZone(ctx, site) },
			func(z unifi.FirewallZone) string { return z.ID },
			func(z unifi.FirewallZone) bool {
				return z.Name == data.Name.ValueString() &&
					z.ZoneKey == data.ZoneKey.ValueString()
			})
		if err == nil && zone == nil {
			err = &unifi.NotFoundError{}
		}
	}
	if err != nil {
		if _, ok := err.(*unifi.NotFoundError); ok {
			removeResourceOnRead(ctx, resp, identity)
			return
		}
		resp.Diagnostics.AddError(
			"Error Reading Firewall Zone",
			"Could not read firewall zone with ID "+id+": "+err.Error(),
		)
		return
	}

	resp.Diagnostics.Append(r.firewallZoneToModel(ctx, zone, &data, site)...)
	if identity.ID.IsNull() || identity.ID.ValueString() == "" {
		identity.ID = data.ID
	}
	resp.Diagnostics.Append(resp.Identity.Set(ctx, identity)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *firewallZoneResource) Update(
	ctx context.Context,
	req resource.UpdateRequest,
	resp *resource.UpdateResponse,
) {
	var data firewallZoneResourceModel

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

	zone, diags := r.modelToFirewallZone(ctx, &data)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	zone.ID = data.ID.ValueString()

	site := data.Site.ValueString()
	if site == "" {
		site = r.client.Site
	}

	updated, err := r.client.GetFirewallZone(ctx, site, zone.ID)
	if err != nil {
		resp.Diagnostics.AddError("Error Reading Firewall Zone", err.Error())
		return
	}
	// A reorder of network_ids alone changes nothing on the controller, and
	// Network 11 rejects every write to a built-in zone (#717).
	if updated.Name != zone.Name || !sameElements(updated.NetworkIDs, zone.NetworkIDs) {
		updated, err = r.client.UpdateFirewallZone(ctx, site, zone)
		if err != nil {
			resp.Diagnostics.AddError("Error Updating Firewall Zone", err.Error())
			return
		}
	}

	resp.Diagnostics.Append(r.firewallZoneToModel(ctx, updated, &data, site)...)

	// Identity should not change during update; fall back to state for
	// resources created before identity support.
	identity := firewallZoneIdentityModel{
		ID:   data.ID,
		Site: data.Site,
	}
	if req.Identity != nil && !req.Identity.Raw.IsFullyNull() {
		resp.Diagnostics.Append(req.Identity.Get(ctx, &identity)...)
		if resp.Diagnostics.HasError() {
			return
		}
		if identity.ID.IsNull() || identity.ID.ValueString() == "" {
			identity.ID = data.ID
		}
	}
	resp.Diagnostics.Append(resp.Identity.Set(ctx, identity)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *firewallZoneResource) Delete(
	ctx context.Context,
	req resource.DeleteRequest,
	resp *resource.DeleteResponse,
) {
	var data firewallZoneResourceModel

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

	site := data.Site.ValueString()
	if site == "" {
		site = r.client.Site
	}

	err := r.client.DeleteFirewallZone(ctx, site, data.ID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Error Deleting Firewall Zone", err.Error())
		return
	}
}

func (r *firewallZoneResource) ImportState(
	ctx context.Context,
	req resource.ImportStateRequest,
	resp *resource.ImportStateResponse,
) {
	// Identity-based import (import block with identity, Terraform 1.12+).
	if req.ID == "" {
		var identity firewallZoneIdentityModel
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

	// Import formats:
	//   "id"            - zone id on the default site
	//   "site:id"       - zone id on an explicit site
	//   "name=<name>"   - resolve the zone id by name on the default site
	//   "site:name=<name>" - resolve by name on an explicit site
	// The name forms let the built-in zones (e.g. "Hotspot") be imported without
	// first looking up their controller-assigned id (#396).
	id := req.ID
	var site string
	if parts := strings.SplitN(req.ID, ":", 2); len(parts) == 2 {
		site, id = parts[0], parts[1]
	}

	if name, ok := strings.CutPrefix(id, "name="); ok {
		lookupSite := site
		if lookupSite == "" {
			lookupSite = r.client.Site
		}
		zones, err := r.client.ListFirewallZone(ctx, lookupSite)
		if err != nil {
			resp.Diagnostics.AddError(
				"Error Importing Firewall Zone",
				fmt.Sprintf("Could not list firewall zones on site %q: %s", lookupSite, err),
			)
			return
		}
		var matches []string
		for _, z := range zones {
			if z.Name == name {
				matches = append(matches, z.ID)
			}
		}
		switch len(matches) {
		case 0:
			resp.Diagnostics.AddError(
				"Firewall Zone Not Found",
				fmt.Sprintf("No firewall zone named %q on site %q.", name, lookupSite),
			)
			return
		case 1:
			id, site = matches[0], lookupSite
		default:
			resp.Diagnostics.AddError(
				"Ambiguous Firewall Zone Name",
				fmt.Sprintf(
					"Multiple firewall zones named %q on site %q; import by id instead.",
					name, lookupSite,
				),
			)
			return
		}
	}

	if site != "" {
		resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("site"), site)...)
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), id)...)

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

// modelToFirewallZone converts the Terraform model to the API struct.
func (r *firewallZoneResource) modelToFirewallZone(
	ctx context.Context,
	model *firewallZoneResourceModel,
) (*unifi.FirewallZone, diag.Diagnostics) {
	var diags diag.Diagnostics
	zone := &unifi.FirewallZone{
		Name:       model.Name.ValueString(),
		NetworkIDs: []string{},
	}
	if !model.NetworkIDs.IsNull() && !model.NetworkIDs.IsUnknown() {
		diags = model.NetworkIDs.ElementsAs(ctx, &zone.NetworkIDs, false)
	}
	return zone, diags
}

// firewallZoneToModel converts the API struct to the Terraform model.
func (r *firewallZoneResource) firewallZoneToModel(
	ctx context.Context,
	zone *unifi.FirewallZone,
	model *firewallZoneResourceModel,
	site string,
) diag.Diagnostics {
	model.ID = types.StringValue(zone.ID)
	model.Site = types.StringValue(site)
	model.Name = types.StringValue(zone.Name)
	model.ZoneKey = types.StringValue(zone.ZoneKey)
	model.DefaultZone = types.BoolPointerValue(zone.DefaultZone)

	networkIDs, diags := listInPriorOrder(ctx, model.NetworkIDs, zone.NetworkIDs)
	model.NetworkIDs = networkIDs
	return diags
}

// ListResourceConfigSchema implements [list.ListResource].
func (r *firewallZoneResource) ListResourceConfigSchema(
	_ context.Context,
	_ list.ListResourceSchemaRequest,
	resp *list.ListResourceSchemaResponse,
) {
	resp.Schema = listschema.Schema{
		MarkdownDescription: "List firewall zones in a site.",
		Attributes: map[string]listschema.Attribute{
			"site": listschema.StringAttribute{
				MarkdownDescription: "The name of the site to list firewall zones from.",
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
func (r *firewallZoneResource) List(
	ctx context.Context,
	req list.ListRequest,
	stream *list.ListResultsStream,
) {
	var config firewallZoneListConfigModel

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
	var filters []firewallZoneListFilterModel
	if !config.Filter.IsNull() && !config.Filter.IsUnknown() {
		config.Filter.ElementsAs(ctx, &filters, false)
	}

	postFilters := make(map[string]string)
	for _, f := range filters {
		postFilters[f.Name.ValueString()] = f.Value.ValueString()
	}

	zones, err := r.client.ListFirewallZone(ctx, site)
	if err != nil {
		var d diag.Diagnostics
		d.AddError("Error Listing Firewall Zones", "Could not list firewall zones: "+err.Error())
		stream.Results = list.ListResultsStreamDiagnostics(d)
		return
	}

	stream.Results = func(push func(list.ListResult) bool) {
		for _, zone := range zones {
			// Apply name filter.
			if val, ok := postFilters["name"]; ok {
				if zone.Name != val {
					continue
				}
			}

			result := req.NewListResult(ctx)

			// Display name: prefer name, fall back to ID.
			if zone.Name != "" {
				result.DisplayName = zone.Name
			} else {
				result.DisplayName = zone.ID
			}

			// Set identity.
			result.Diagnostics.Append(
				result.Identity.SetAttribute(
					ctx,
					path.Root("id"),
					types.StringValue(zone.ID),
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
			var model firewallZoneResourceModel
			zoneCopy := zone
			result.Diagnostics.Append(r.firewallZoneToModel(ctx, &zoneCopy, &model, site)...)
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
