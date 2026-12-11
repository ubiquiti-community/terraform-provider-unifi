package unifi

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework-validators/listvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/listdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/ubiquiti-community/go-unifi/unifi"
)

var (
	_ resource.Resource                   = &firewallPolicyOrderingResource{}
	_ resource.ResourceWithImportState    = &firewallPolicyOrderingResource{}
	_ resource.ResourceWithModifyPlan     = &firewallPolicyOrderingResource{}
	_ resource.ResourceWithValidateConfig = &firewallPolicyOrderingResource{}
)

func NewFirewallPolicyOrderingResource() resource.Resource {
	return &firewallPolicyOrderingResource{}
}

// firewallPolicyOrderingResource manages the order of the user-defined firewall
// policies of one source/destination zone pair through the Integration API
// ordering endpoint (#407).
//
// Users reference zones and policies by their v2 ids (unifi_firewall_zone.id,
// unifi_firewall_policy.id), while the endpoint only takes Integration API ids:
// a zone's Integration id is its external_id, and a policy is matched to its
// Integration id on (source zone, destination zone, index), which the two APIs
// share.
type firewallPolicyOrderingResource struct {
	client *Client
}

type firewallPolicyOrderingModel struct {
	ID                        types.String   `tfsdk:"id"`
	Site                      types.String   `tfsdk:"site"`
	SourceFirewallZoneID      types.String   `tfsdk:"source_firewall_zone_id"`
	DestinationFirewallZoneID types.String   `tfsdk:"destination_firewall_zone_id"`
	BeforeSystemDefined       types.List     `tfsdk:"before_system_defined"`
	AfterSystemDefined        types.List     `tfsdk:"after_system_defined"`
	Timeouts                  timeouts.Value `tfsdk:"timeouts"`
}

func (r *firewallPolicyOrderingResource) Metadata(
	_ context.Context,
	req resource.MetadataRequest,
	resp *resource.MetadataResponse,
) {
	resp.TypeName = req.ProviderTypeName + "_firewall_policy_ordering"
}

func (r *firewallPolicyOrderingResource) Schema(
	ctx context.Context,
	_ resource.SchemaRequest,
	resp *resource.SchemaResponse,
) {
	policyList := func(description string) schema.ListAttribute {
		return schema.ListAttribute{
			MarkdownDescription: description,
			ElementType:         types.StringType,
			Optional:            true,
			Computed:            true,
			Default: listdefault.StaticValue(
				types.ListValueMust(types.StringType, []attr.Value{}),
			),
			Validators: []validator.List{listvalidator.NoNullValues()},
		}
	}

	resp.Schema = schema.Schema{
		MarkdownDescription: "`unifi_firewall_policy_ordering` manages the order in which the controller " +
			"evaluates the user-defined firewall policies of one source/destination zone pair: first " +
			"`before_system_defined`, then the controller's system-defined policies, then " +
			"`after_system_defined`. Use one resource per zone pair." +
			"\n\nThe controller only accepts a complete order, so every user-defined policy of the zone " +
			"pair must be listed exactly once, in one of the two lists. A policy added to the zone pair " +
			"later must be added here too, or the next plan fails. System-defined policies and the return " +
			"policies created by `create_allow_respond` are not listed and cannot be moved." +
			"\n\nDestroying this resource only removes it from the Terraform state: the controller cannot " +
			"reset an order, so the current order is left in place." +
			"\n\n~> **Note:** The order is managed through the UniFi Network Integration API, which only " +
			"accepts API key authentication: configure the provider with `api_key`. Policies created " +
			"before the site migrated to the zone-based firewall can lack an Integration API ID; the " +
			"order of a zone pair holding such a policy can be neither read nor changed until the policy " +
			"is recreated.",

		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				MarkdownDescription: "The ID of the ordering: `<source_firewall_zone_id>:<destination_firewall_zone_id>`.",
				Computed:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"site": schema.StringAttribute{
				MarkdownDescription: "The name of the UniFi site. Defaults to the site configured in the provider.",
				Optional:            true,
				Computed:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"source_firewall_zone_id": schema.StringAttribute{
				MarkdownDescription: "The ID of the source firewall zone (`unifi_firewall_zone.id`).",
				Required:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"destination_firewall_zone_id": schema.StringAttribute{
				MarkdownDescription: "The ID of the destination firewall zone (`unifi_firewall_zone.id`).",
				Required:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"before_system_defined": policyList(
				"The IDs of the user-defined policies (`unifi_firewall_policy.id`) evaluated before the " +
					"system-defined policies of the zone pair, in evaluation order. Defaults to `[]`.",
			),
			"after_system_defined": policyList(
				"The IDs of the user-defined policies (`unifi_firewall_policy.id`) evaluated after the " +
					"system-defined policies of the zone pair, in evaluation order. Defaults to `[]`.",
			),
			"timeouts": timeouts.Attributes(
				ctx,
				timeouts.Opts{Create: true, Read: true, Update: true},
			),
		},
	}
}

func (r *firewallPolicyOrderingResource) Configure(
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

// ValidateConfig rejects a policy listed more than once, in either list.
func (r *firewallPolicyOrderingResource) ValidateConfig(
	ctx context.Context,
	req resource.ValidateConfigRequest,
	resp *resource.ValidateConfigResponse,
) {
	var config firewallPolicyOrderingModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	seen := map[string]bool{}
	for _, l := range []struct {
		name string
		list types.List
	}{
		{"before_system_defined", config.BeforeSystemDefined},
		{"after_system_defined", config.AfterSystemDefined},
	} {
		for i, e := range l.list.Elements() {
			s, ok := e.(types.String)
			if !ok || s.IsNull() || s.IsUnknown() {
				continue
			}
			if seen[s.ValueString()] {
				resp.Diagnostics.AddAttributeError(
					path.Root(l.name).AtListIndex(i),
					"Duplicate Firewall Policy ID",
					fmt.Sprintf(
						"Firewall policy %q is listed more than once. Each policy must appear exactly "+
							"once across before_system_defined and after_system_defined.",
						s.ValueString(),
					),
				)
			}
			seen[s.ValueString()] = true
		}
	}
}

// ModifyPlan checks a planned order against the controller, so that a policy
// of another zone pair, a policy of the pair left out, or a policy without an
// Integration API id fails the plan rather than the apply. Values only known
// after apply are checked by Create and Update instead.
func (r *firewallPolicyOrderingResource) ModifyPlan(
	ctx context.Context,
	req resource.ModifyPlanRequest,
	resp *resource.ModifyPlanResponse,
) {
	if req.Plan.Raw.IsNull() || r.client == nil {
		return
	}
	var plan firewallPolicyOrderingModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if !req.State.Raw.IsNull() {
		var state firewallPolicyOrderingModel
		resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
		if resp.Diagnostics.HasError() {
			return
		}
		if plan.SourceFirewallZoneID.Equal(state.SourceFirewallZoneID) &&
			plan.DestinationFirewallZoneID.Equal(state.DestinationFirewallZoneID) &&
			plan.BeforeSystemDefined.Equal(state.BeforeSystemDefined) &&
			plan.AfterSystemDefined.Equal(state.AfterSystemDefined) {
			return // nothing will be written
		}
	}

	before, beforeKnown := knownStrings(plan.BeforeSystemDefined)
	after, afterKnown := knownStrings(plan.AfterSystemDefined)
	if !beforeKnown || !afterKnown || plan.SourceFirewallZoneID.IsUnknown() ||
		plan.DestinationFirewallZoneID.IsUnknown() {
		return
	}

	pair, err := r.resolvePair(ctx, r.siteOrDefault(plan.Site), &plan)
	if err != nil {
		resp.Diagnostics.AddError("Error Reading Firewall Policies", err.Error())
		return
	}
	_, diags := pair.toIntegration(before, after)
	resp.Diagnostics.Append(diags...)
}

func (r *firewallPolicyOrderingResource) Create(
	ctx context.Context,
	req resource.CreateRequest,
	resp *resource.CreateResponse,
) {
	var plan firewallPolicyOrderingModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	createTimeout, diags := plan.Timeouts.Create(ctx, 20*time.Minute)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, createTimeout)
	defer cancel()

	resp.Diagnostics.Append(r.write(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *firewallPolicyOrderingResource) Read(
	ctx context.Context,
	req resource.ReadRequest,
	resp *resource.ReadResponse,
) {
	var state firewallPolicyOrderingModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	readTimeout, diags := state.Timeouts.Read(ctx, 20*time.Minute)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, readTimeout)
	defer cancel()

	site := r.siteOrDefault(state.Site)
	pair, err := r.resolvePair(ctx, site, &state)
	if err != nil {
		if isNotFound(err) {
			resp.State.RemoveResource(ctx) // a zone of the pair is gone
			return
		}
		resp.Diagnostics.AddError("Error Reading Firewall Policy Ordering", err.Error())
		return
	}

	ordering, err := r.client.GetFirewallPolicyOrdering(
		ctx, pair.siteID, pair.sourceID, pair.destinationID,
	)
	if err != nil {
		resp.Diagnostics.AddError("Error Reading Firewall Policy Ordering", err.Error())
		return
	}

	resp.Diagnostics.Append(pair.setModel(ordering, &state, site)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *firewallPolicyOrderingResource) Update(
	ctx context.Context,
	req resource.UpdateRequest,
	resp *resource.UpdateResponse,
) {
	var plan firewallPolicyOrderingModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	updateTimeout, diags := plan.Timeouts.Update(ctx, 20*time.Minute)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, updateTimeout)
	defer cancel()

	resp.Diagnostics.Append(r.write(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

// Delete leaves the order on the controller as it is: the ordering endpoint
// rejects anything but a complete order, so there is nothing to reset to.
func (r *firewallPolicyOrderingResource) Delete(
	_ context.Context,
	_ resource.DeleteRequest,
	_ *resource.DeleteResponse,
) {
}

// ImportState takes `<source-zone-id>:<destination-zone-id>`, optionally
// prefixed with `<site>:`.
func (r *firewallPolicyOrderingResource) ImportState(
	ctx context.Context,
	req resource.ImportStateRequest,
	resp *resource.ImportStateResponse,
) {
	parts := strings.Split(req.ID, ":")
	if len(parts) == 2 {
		parts = append([]string{""}, parts...)
	}
	if len(parts) != 3 || parts[1] == "" || parts[2] == "" {
		resp.Diagnostics.AddError(
			"Invalid Import ID",
			fmt.Sprintf(
				"Import ID must be `<source-zone-id>:<destination-zone-id>`, or "+
					"`<site>:<source-zone-id>:<destination-zone-id>` for a non-default site, got: %s",
				req.ID,
			),
		)
		return
	}

	if parts[0] != "" {
		resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("site"), parts[0])...)
	}
	resp.Diagnostics.Append(
		resp.State.SetAttribute(ctx, path.Root("source_firewall_zone_id"), parts[1])...,
	)
	resp.Diagnostics.Append(
		resp.State.SetAttribute(ctx, path.Root("destination_firewall_zone_id"), parts[2])...,
	)
}

func (r *firewallPolicyOrderingResource) siteOrDefault(site types.String) string {
	if s := site.ValueString(); s != "" {
		return s
	}
	return r.client.Site
}

// write sends the planned order and stores the order the controller returns
// in plan.
func (r *firewallPolicyOrderingResource) write(
	ctx context.Context,
	plan *firewallPolicyOrderingModel,
) diag.Diagnostics {
	var diags diag.Diagnostics
	before, _ := knownStrings(plan.BeforeSystemDefined)
	after, _ := knownStrings(plan.AfterSystemDefined)

	site := r.siteOrDefault(plan.Site)
	pair, err := r.resolvePair(ctx, site, plan)
	if err != nil {
		diags.AddError("Error Reading Firewall Policies", err.Error())
		return diags
	}
	ordering, d := pair.toIntegration(before, after)
	diags.Append(d...)
	if diags.HasError() {
		return diags
	}

	stored, err := r.client.UpdateFirewallPolicyOrdering(
		ctx, pair.siteID, pair.sourceID, pair.destinationID, ordering,
	)
	if err != nil {
		diags.AddError("Error Updating Firewall Policy Ordering", err.Error())
		return diags
	}
	diags.Append(pair.setModel(stored, plan, site)...)
	return diags
}

// orderingPolicy is a user-defined policy of a zone pair: its v2 id and name,
// as unifi_firewall_policy knows it, and its Integration API id, "" for a
// policy created before the site migrated to the zone-based firewall.
type orderingPolicy struct {
	id, name, integrationID string
}

// orderingPair is a zone pair resolved to the Integration API ids the ordering
// endpoint takes, with its user-defined policies.
type orderingPair struct {
	siteID                  unifi.IntegrationSiteID
	source, destination     string // v2 zone ids
	sourceID, destinationID string // Integration API zone ids
	policies                []orderingPolicy
}

// resolvePair looks up the zone pair of m in both APIs. A zone that does not
// exist is reported as an error wrapping a *unifi.NotFoundError.
func (r *firewallPolicyOrderingResource) resolvePair(
	ctx context.Context,
	site string,
	m *firewallPolicyOrderingModel,
) (*orderingPair, error) {
	p := &orderingPair{
		source:      m.SourceFirewallZoneID.ValueString(),
		destination: m.DestinationFirewallZoneID.ValueString(),
	}

	siteID, err := r.client.IntegrationSiteID(ctx, site)
	if err != nil {
		summary, detail := siteResolveError(site, err)
		return nil, fmt.Errorf("%s: %s", summary, detail)
	}
	p.siteID = siteID

	zones, err := r.client.ListFirewallZone(ctx, site)
	if err != nil {
		return nil, fmt.Errorf("could not list firewall zones: %w", err)
	}
	for _, z := range []struct{ id, attr string }{
		{p.source, "source_firewall_zone_id"},
		{p.destination, "destination_firewall_zone_id"},
	} {
		external := ""
		found := false
		for _, zone := range zones {
			if zone.ID == z.id {
				external, found = zone.ExternalID, true
				break
			}
		}
		if !found {
			return nil, fmt.Errorf(
				"firewall zone %q (%s) not found: %w",
				z.id, z.attr, &unifi.NotFoundError{Type: "FirewallZone", Attr: "id", Value: z.id},
			)
		}
		if external == "" {
			return nil, fmt.Errorf(
				"the controller reports no Integration API ID (external_id) for firewall zone %q "+
					"(%s); the policy order of its zone pairs cannot be managed",
				z.id, z.attr,
			)
		}
		if z.id == p.source {
			p.sourceID = external
		}
		if z.id == p.destination {
			p.destinationID = external
		}
	}

	v2Policies, err := r.client.ListFirewallPolicy(ctx, site)
	if err != nil {
		return nil, fmt.Errorf("could not list firewall policies: %w", err)
	}
	byIndex := map[int64]unifi.FirewallPolicy{}
	for _, v2 := range v2Policies {
		if v2.Source != nil && v2.Destination != nil && v2.Index != nil &&
			v2.Source.ZoneID == p.source && v2.Destination.ZoneID == p.destination {
			byIndex[*v2.Index] = v2
		}
	}

	integration, err := r.client.ListIntegrationFirewallPolicies(ctx, siteID)
	if err != nil {
		return nil, fmt.Errorf("could not list firewall policies from the Integration API: %w", err)
	}
	for _, ip := range integration {
		if ip.Source.ZoneID != p.sourceID || ip.Destination.ZoneID != p.destinationID ||
			ip.Metadata.Origin != "USER_DEFINED" {
			continue
		}
		// The index is per zone pair and the same in both APIs.
		v2, ok := byIndex[ip.Index]
		if !ok {
			return nil, fmt.Errorf(
				"the Integration API lists user-defined firewall policy %q (index %d) in this zone "+
					"pair, but the v2 API has no policy with that index there",
				ip.Name,
				ip.Index,
			)
		}
		p.policies = append(p.policies, orderingPolicy{
			id: v2.ID, name: v2.Name, integrationID: ip.ID,
		})
	}
	return p, nil
}

// withoutIntegrationID reports the user-defined policies of the pair the
// ordering endpoint cannot name. While there is one, the endpoint can neither
// be read (it lists such a policy as "") nor written (it requires every
// policy of the pair), so the pair's order cannot be managed.
func (p *orderingPair) withoutIntegrationID() diag.Diagnostics {
	var diags diag.Diagnostics
	var lines []string
	for _, pol := range p.policies {
		if pol.integrationID == "" {
			lines = append(lines, fmt.Sprintf("  - %s (%q)", pol.id, pol.name))
		}
	}
	if len(lines) == 0 {
		return diags
	}
	diags.AddError(
		"Firewall Policies Without an Integration API ID",
		fmt.Sprintf(
			"The zone pair %s -> %s holds user-defined firewall policies that the controller "+
				"reports without an Integration API ID, typically policies created before the site "+
				"migrated to the zone-based firewall:\n\n%s\n\n"+
				"The policy order is managed through the Integration API, which only knows policies "+
				"by that ID and only accepts an order that lists every user-defined policy of the "+
				"zone pair, so the order of this zone pair can be neither read nor changed. Recreate "+
				"these policies so that the controller assigns them an ID: replace a policy managed "+
				"by unifi_firewall_policy (for example with -replace), or delete it and create it "+
				"again in the UniFi UI. Their IDs then change, so update any reference to them.",
			p.source, p.destination, strings.Join(lines, "\n"),
		),
	)
	return diags
}

// toIntegration translates a planned order to Integration API ids, after
// checking that it lists exactly the user-defined policies of the pair.
func (p *orderingPair) toIntegration(
	before, after []string,
) (*unifi.FirewallPolicyOrdering, diag.Diagnostics) {
	byID := map[string]orderingPolicy{}
	for _, pol := range p.policies {
		byID[pol.id] = pol
	}
	configured := map[string]bool{}
	var foreign []string
	for _, id := range append(append([]string{}, before...), after...) {
		configured[id] = true
		if _, ok := byID[id]; !ok {
			foreign = append(foreign, "  - "+id)
		}
	}
	var missing []string
	for _, pol := range p.policies {
		if !configured[pol.id] {
			missing = append(missing, fmt.Sprintf("  - %s (%q)", pol.id, pol.name))
		}
	}

	var diags diag.Diagnostics
	if len(foreign) > 0 {
		diags.AddError(
			"Firewall Policy Not In Zone Pair",
			fmt.Sprintf(
				"These IDs are not user-defined firewall policies of the zone pair %s -> %s:\n\n%s\n\n"+
					"List only the IDs of unifi_firewall_policy resources (or other user-defined "+
					"policies) whose source and destination zones are this pair. System-defined "+
					"policies cannot be ordered.",
				p.source,
				p.destination,
				strings.Join(foreign, "\n"),
			),
		)
	}
	diags.Append(p.withoutIntegrationID()...)
	if len(missing) > 0 && !diags.HasError() {
		diags.AddError(
			"Firewall Policies Missing From the Ordering",
			fmt.Sprintf(
				"The controller only accepts an order that lists every user-defined policy of the "+
					"zone pair %s -> %s. Add these policies to before_system_defined or "+
					"after_system_defined:\n\n%s",
				p.source, p.destination, strings.Join(missing, "\n"),
			),
		)
	}
	if diags.HasError() {
		return nil, diags
	}

	toIntegration := func(ids []string) []string {
		out := make([]string, len(ids))
		for i, id := range ids {
			out[i] = byID[id].integrationID
		}
		return out
	}
	return &unifi.FirewallPolicyOrdering{
		OrderedFirewallPolicyIDs: unifi.FirewallPolicyOrderedIDs{
			BeforeSystemDefined: toIntegration(before),
			AfterSystemDefined:  toIntegration(after),
		},
	}, nil
}

// setModel stores an order read from the controller in m, as v2 policy ids.
func (p *orderingPair) setModel(
	o *unifi.FirewallPolicyOrdering,
	m *firewallPolicyOrderingModel,
	site string,
) diag.Diagnostics {
	diags := p.withoutIntegrationID()
	if diags.HasError() {
		return diags
	}

	byIntegrationID := map[string]string{}
	for _, pol := range p.policies {
		byIntegrationID[pol.integrationID] = pol.id
	}
	toV2 := func(ids []string) types.List {
		elems := make([]attr.Value, len(ids))
		for i, id := range ids {
			v2, ok := byIntegrationID[id]
			if !ok {
				diags.AddError(
					"Unknown Firewall Policy In Ordering",
					fmt.Sprintf(
						"The controller's order for the zone pair %s -> %s lists policy %q, which is "+
							"not one of the user-defined policies of the pair. Retry; if it persists, "+
							"please report it to the provider developers.",
						p.source,
						p.destination,
						id,
					),
				)
			}
			elems[i] = types.StringValue(v2)
		}
		return types.ListValueMust(types.StringType, elems)
	}

	m.ID = types.StringValue(p.source + ":" + p.destination)
	m.Site = types.StringValue(site)
	m.BeforeSystemDefined = toV2(o.OrderedFirewallPolicyIDs.BeforeSystemDefined)
	m.AfterSystemDefined = toV2(o.OrderedFirewallPolicyIDs.AfterSystemDefined)
	return diags
}

// knownStrings returns the elements of l, and false if l or one of them is
// unknown.
func knownStrings(l types.List) ([]string, bool) {
	if l.IsUnknown() {
		return nil, false
	}
	out := make([]string, 0, len(l.Elements()))
	for _, e := range l.Elements() {
		s, ok := e.(types.String)
		if !ok || s.IsUnknown() {
			return nil, false
		}
		out = append(out, s.ValueString())
	}
	return out, true
}
