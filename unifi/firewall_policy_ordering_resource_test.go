package unifi

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	fwresource "github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/ubiquiti-community/go-unifi/unifi"
)

// Zone and policy ids of the fake controller: v2 ids (what unifi_firewall_zone
// and unifi_firewall_policy expose) and their Integration API counterparts.
const (
	ordSrcZone   = "000000000000000000000a01"
	ordDstZone   = "000000000000000000000a02"
	ordOtherZone = "000000000000000000000a03"
	ordSrcExt    = "aaaaaaaa-0000-0000-0000-000000000001"
	ordDstExt    = "aaaaaaaa-0000-0000-0000-000000000002"
	ordOtherExt  = "aaaaaaaa-0000-0000-0000-000000000003"

	ordPolA     = "000000000000000000000b01"
	ordPolB     = "000000000000000000000b02"
	ordPolC     = "000000000000000000000b03"
	ordPolOther = "000000000000000000000b04"
	ordPolSys   = "000000000000000000000b05"
	ordPolDer   = "000000000000000000000b06"
	ordIntA     = "c0000000-0000-0000-0000-000000000001"
	ordIntB     = "c0000000-0000-0000-0000-000000000002"
	ordIntC     = "c0000000-0000-0000-0000-000000000003"
	ordIntOther = "c0000000-0000-0000-0000-000000000004"
	ordIntSys   = "c0000000-0000-0000-0000-000000000005"
	ordIntDer   = "c0000000-0000-0000-0000-000000000006"

	ordSitePath = "/proxy/network/integration/v1/sites/11111111-1111-1111-1111-111111111111"
)

// fakeOrderingPolicy is a firewall policy as both APIs see it. integrationID
// "" is served as null, as for a policy created before the zone-based
// firewall migration.
type fakeOrderingPolicy struct {
	id, name, src, dst, integrationID, origin string
	index                                     int64
}

// fakeOrderingController serves the v2 zone and policy listings and the
// Integration API site, policy and ordering endpoints for the zone pair
// ordSrcZone -> ordDstZone. Like the real controller it rejects an ordering
// PUT that does not list every user-defined policy of the pair. It records
// every request after client setup, and the non-GET ones with their query and
// body.
type fakeOrderingController struct {
	mu       sync.Mutex
	policies []fakeOrderingPolicy
	ordering unifi.FirewallPolicyOrdering
	requests []string
	writes   []string
}

func defaultOrderingPolicies() []fakeOrderingPolicy {
	return []fakeOrderingPolicy{
		{ordPolA, "allow-a", ordSrcZone, ordDstZone, ordIntA, "USER_DEFINED", 10000},
		{ordPolB, "block-b", ordSrcZone, ordDstZone, ordIntB, "USER_DEFINED", 10001},
		{ordPolC, "allow-c", ordSrcZone, ordDstZone, ordIntC, "USER_DEFINED", 10002},
		{ordPolDer, "derived", ordSrcZone, ordDstZone, ordIntDer, "DERIVED", 10003},
		{ordPolSys, "system", ordSrcZone, ordDstZone, ordIntSys, "SYSTEM_DEFINED", 2147483647},
		// Same index, other zone pair: the join must not pick it up.
		{ordPolOther, "other-pair", ordSrcZone, ordOtherZone, ordIntOther, "USER_DEFINED", 10000},
	}
}

func newFakeOrderingController(
	t *testing.T,
	policies []fakeOrderingPolicy,
	before, after []string,
) (*firewallPolicyOrderingResource, *fakeOrderingController) {
	t.Helper()
	f := &fakeOrderingController{
		policies: policies,
		ordering: unifi.FirewallPolicyOrdering{
			OrderedFirewallPolicyIDs: unifi.FirewallPolicyOrderedIDs{
				BeforeSystemDefined: before, AfterSystemDefined: after,
			},
		},
	}
	external := map[string]string{
		ordSrcZone: ordSrcExt, ordDstZone: ordDstExt, ordOtherZone: ordOtherExt,
	}
	nullable := func(id string) any {
		if id == "" {
			return nil
		}
		return id
	}
	reply := func(w http.ResponseWriter, v any) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(v)
	}
	orderingDoc := func() any {
		conv := func(ids []string) []any {
			out := []any{}
			for _, id := range ids {
				out = append(out, nullable(id))
			}
			return out
		}
		return map[string]any{"orderedFirewallPolicyIds": map[string]any{
			"beforeSystemDefined": conv(f.ordering.OrderedFirewallPolicyIDs.BeforeSystemDefined),
			"afterSystemDefined":  conv(f.ordering.OrderedFirewallPolicyIDs.AfterSystemDefined),
		}}
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/":
			w.WriteHeader(http.StatusOK) // 200 => new-style (UniFi OS) API
			return
		case r.URL.Path == "/proxy/network/status":
			_, _ = w.Write([]byte(`{"meta":{"server_version":"10.0.0"}}`))
			return
		}
		f.mu.Lock()
		defer f.mu.Unlock()
		b, _ := io.ReadAll(r.Body)
		f.requests = append(f.requests, r.Method+" "+r.URL.Path)
		if r.Method != http.MethodGet {
			f.writes = append(f.writes, r.Method+" "+r.URL.Path+"?"+r.URL.RawQuery+" "+string(b))
		}

		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/proxy/network/integration/v1/sites":
			_, _ = w.Write([]byte(integrationSitesBody))
		case r.Method == http.MethodGet && r.URL.Path == "/proxy/network/v2/api/site/default/firewall/zone":
			zones := []any{}
			for _, id := range []string{ordSrcZone, ordDstZone, ordOtherZone} {
				zones = append(zones, map[string]any{
					"_id": id, "name": "zone-" + id[len(id)-2:], "external_id": external[id],
					"network_ids": []string{},
				})
			}
			reply(w, zones)
		case r.Method == http.MethodGet && r.URL.Path == "/proxy/network/v2/api/site/default/firewall-policies":
			out := []any{}
			for _, p := range f.policies {
				out = append(out, map[string]any{
					"_id": p.id, "name": p.name, "index": p.index,
					"predefined":  p.origin == "SYSTEM_DEFINED",
					"source":      map[string]any{"zone_id": p.src},
					"destination": map[string]any{"zone_id": p.dst},
				})
			}
			reply(w, out)
		case r.Method == http.MethodGet && r.URL.Path == ordSitePath+"/firewall/policies":
			out := []any{}
			for _, p := range f.policies {
				out = append(out, map[string]any{
					"id": nullable(p.integrationID), "name": p.name, "index": p.index,
					"source":      map[string]any{"zoneId": external[p.src]},
					"destination": map[string]any{"zoneId": external[p.dst]},
					"metadata":    map[string]any{"origin": p.origin},
				})
			}
			reply(w, map[string]any{
				"offset": 0, "limit": 200, "count": len(out), "totalCount": len(out), "data": out,
			})
		case r.URL.Path == ordSitePath+"/firewall/policies/ordering":
			if r.URL.Query().Get("sourceFirewallZoneId") != ordSrcExt ||
				r.URL.Query().Get("destinationFirewallZoneId") != ordDstExt {
				w.WriteHeader(http.StatusBadRequest)
				_, _ = w.Write(
					[]byte(`{"statusCode":400,"code":"api.request.argument-type-mismatch"}`),
				)
				return
			}
			if r.Method == http.MethodPut {
				var in unifi.FirewallPolicyOrdering
				_ = json.Unmarshal(b, &in)
				want := map[string]bool{}
				for _, p := range f.policies {
					if p.src == ordSrcZone && p.dst == ordDstZone && p.origin == "USER_DEFINED" {
						want[p.integrationID] = true
					}
				}
				got := map[string]bool{}
				for _, id := range in.PolicyIDs() {
					got[id] = true
				}
				if !reflect.DeepEqual(got, want) || len(in.PolicyIDs()) != len(want) {
					w.WriteHeader(http.StatusBadRequest)
					_, _ = w.Write([]byte(`{"statusCode":400,"code":` +
						`"api.firewall.policy.ordering.not-all-firewall-policies-specified"}`))
					return
				}
				f.ordering = in
			}
			reply(w, orderingDoc())
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)

	apiClient, err := unifi.New(context.Background(), &unifi.Config{
		BaseURL: srv.URL, APIKey: "test-key",
	})
	if err != nil {
		t.Fatalf("creating client against fake controller: %v", err)
	}
	return &firewallPolicyOrderingResource{
		client: &Client{ApiClient: apiClient, Site: "default"},
	}, f
}

func (f *fakeOrderingController) recorded() (requests, writes []string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.requests...), append([]string(nil), f.writes...)
}

func anyList(ids ...string) []any {
	out := []any{}
	for _, id := range ids {
		out = append(out, id)
	}
	return out
}

func orderingAttrs(before, after []any) map[string]any {
	return map[string]any{
		"id":                           ordSrcZone + ":" + ordDstZone,
		"site":                         "default",
		"source_firewall_zone_id":      ordSrcZone,
		"destination_firewall_zone_id": ordDstZone,
		"before_system_defined":        before,
		"after_system_defined":         after,
	}
}

func stateList(t *testing.T, s tfsdk.State, attr string) []string {
	t.Helper()
	var got []string
	if d := s.GetAttribute(context.Background(), path.Root(attr), &got); d.HasError() {
		t.Fatalf("state %s: %v", attr, d)
	}
	return got
}

func diagText(d diag.Diagnostics) string {
	var b strings.Builder
	for _, e := range d {
		b.WriteString(e.Summary() + ": " + e.Detail() + "\n")
	}
	return b.String()
}

func readOrdering(
	t *testing.T,
	r *firewallPolicyOrderingResource,
	state tfsdk.State,
) *fwresource.ReadResponse {
	t.Helper()
	resp := &fwresource.ReadResponse{State: state}
	r.Read(context.Background(), fwresource.ReadRequest{State: state}, resp)
	return resp
}

// applyOrdering runs Create (prior == nil) or Update to the configured order.
func applyOrdering(
	t *testing.T,
	r *firewallPolicyOrderingResource,
	s schema.Schema,
	prior map[string]any,
	before, after []any,
) (tfsdk.State, diag.Diagnostics) {
	t.Helper()
	ctx := context.Background()
	config := map[string]any{
		"source_firewall_zone_id":      ordSrcZone,
		"destination_firewall_zone_id": ordDstZone,
		"before_system_defined":        before,
		"after_system_defined":         after,
	}
	planned := orderingAttrs(before, after)
	if prior == nil {
		planned["id"], planned["site"] = tfUnknown, tfUnknown
		resp := &fwresource.CreateResponse{State: tfState(t, s, nil)}
		r.Create(ctx, fwresource.CreateRequest{
			Plan: tfPlan(t, s, planned), Config: tfConfig(t, s, config),
		}, resp)
		return resp.State, resp.Diagnostics
	}
	resp := &fwresource.UpdateResponse{State: tfState(t, s, prior)}
	r.Update(ctx, fwresource.UpdateRequest{
		Plan: tfPlan(t, s, planned), Config: tfConfig(t, s, config), State: tfState(t, s, prior),
	}, resp)
	return resp.State, resp.Diagnostics
}

// planOrdering runs ModifyPlan for a create (prior == nil) or an update.
func planOrdering(
	t *testing.T,
	r *firewallPolicyOrderingResource,
	s schema.Schema,
	prior map[string]any,
	before, after any,
) diag.Diagnostics {
	t.Helper()
	planned := map[string]any{
		"id":                           tfUnknown,
		"site":                         tfUnknown,
		"source_firewall_zone_id":      ordSrcZone,
		"destination_firewall_zone_id": ordDstZone,
		"before_system_defined":        before,
		"after_system_defined":         after,
	}
	if prior != nil {
		planned["id"], planned["site"] = prior["id"], prior["site"]
	}
	plan := tfPlan(t, s, planned)
	resp := &fwresource.ModifyPlanResponse{Plan: plan}
	r.ModifyPlan(context.Background(), fwresource.ModifyPlanRequest{
		Plan: plan, State: tfState(t, s, prior), Config: tfConfig(t, s, planned),
	}, resp)
	return resp.Diagnostics
}

// Create sends the full order, translated to Integration API ids in the
// configured order, and stores exactly the planned lists, so the next read
// plans no change.
func Test_firewallPolicyOrdering_createSendsFullOrder(t *testing.T) {
	r, f := newFakeOrderingController(
		t, defaultOrderingPolicies(), []string{ordIntA, ordIntB}, []string{ordIntC},
	)
	s := resourceSchema(t, r)

	state, diags := applyOrdering(t, r, s, nil, anyList(ordPolC, ordPolA), anyList(ordPolB))
	if diags.HasError() {
		t.Fatalf("Create: %s", diagText(diags))
	}

	_, writes := f.recorded()
	want := "PUT " + ordSitePath + "/firewall/policies/ordering?" +
		"destinationFirewallZoneId=" + ordDstExt + "&sourceFirewallZoneId=" + ordSrcExt + " " +
		`{"orderedFirewallPolicyIds":{"beforeSystemDefined":["` + ordIntC + `","` + ordIntA +
		`"],"afterSystemDefined":["` + ordIntB + `"]}}`
	if len(writes) != 1 || writes[0] != want {
		t.Fatalf("writes = %q, want only\n%q", writes, want)
	}

	// The planned values are what the apply stores: no "inconsistent result".
	if got := stateList(t, state, "before_system_defined"); !reflect.DeepEqual(
		got,
		[]string{ordPolC, ordPolA},
	) {
		t.Errorf("before_system_defined = %v", got)
	}
	if got := stateList(t, state, "after_system_defined"); !reflect.DeepEqual(
		got,
		[]string{ordPolB},
	) {
		t.Errorf("after_system_defined = %v", got)
	}
	var id, site types.String
	state.GetAttribute(context.Background(), path.Root("id"), &id)
	state.GetAttribute(context.Background(), path.Root("site"), &site)
	if id.ValueString() != ordSrcZone+":"+ordDstZone || site.ValueString() != "default" {
		t.Errorf("id = %s, site = %s", id, site)
	}

	// No perpetual diff: refreshing the applied state leaves it unchanged.
	read := readOrdering(t, r, state)
	if read.Diagnostics.HasError() {
		t.Fatalf("Read: %s", diagText(read.Diagnostics))
	}
	if !read.State.Raw.Equal(state.Raw) {
		t.Errorf("read after apply changed state:\n%s\nwant\n%s", read.State.Raw, state.Raw)
	}
}

func Test_firewallPolicyOrdering_updateReorders(t *testing.T) {
	r, f := newFakeOrderingController(
		t, defaultOrderingPolicies(), []string{ordIntA, ordIntB}, []string{ordIntC},
	)
	s := resourceSchema(t, r)

	prior := orderingAttrs(anyList(ordPolA, ordPolB), anyList(ordPolC))
	state, diags := applyOrdering(t, r, s, prior, anyList(ordPolC, ordPolB, ordPolA), anyList())
	if diags.HasError() {
		t.Fatalf("Update: %s", diagText(diags))
	}
	_, writes := f.recorded()
	if len(writes) != 1 || !strings.Contains(
		writes[0],
		`{"beforeSystemDefined":["`+ordIntC+`","`+ordIntB+`","`+ordIntA+`"],"afterSystemDefined":[]}`,
	) {
		t.Errorf("writes = %q, want one PUT of the new full order", writes)
	}
	if got := stateList(t, state, "after_system_defined"); len(got) != 0 {
		t.Errorf("after_system_defined = %v, want []", got)
	}
}

// Read maps the controller's order back to v2 policy ids; a change made on
// the controller shows up as drift.
func Test_firewallPolicyOrdering_readDetectsDrift(t *testing.T) {
	r, f := newFakeOrderingController(
		t, defaultOrderingPolicies(), []string{ordIntB}, []string{ordIntC, ordIntA},
	)
	s := resourceSchema(t, r)

	resp := readOrdering(
		t, r, tfState(t, s, orderingAttrs(anyList(ordPolA, ordPolB), anyList(ordPolC))),
	)
	if resp.Diagnostics.HasError() {
		t.Fatalf("Read: %s", diagText(resp.Diagnostics))
	}
	if got := stateList(t, resp.State, "before_system_defined"); !reflect.DeepEqual(
		got,
		[]string{ordPolB},
	) {
		t.Errorf("before_system_defined = %v, want [%s]", got, ordPolB)
	}
	if got := stateList(t, resp.State, "after_system_defined"); !reflect.DeepEqual(
		got,
		[]string{ordPolC, ordPolA},
	) {
		t.Errorf("after_system_defined = %v, want [%s %s]", got, ordPolC, ordPolA)
	}
	if _, writes := f.recorded(); len(writes) != 0 {
		t.Errorf("Read sent writes %q", writes)
	}
}

func Test_firewallPolicyOrdering_import(t *testing.T) {
	r, _ := newFakeOrderingController(
		t, defaultOrderingPolicies(), []string{ordIntA, ordIntB}, []string{ordIntC},
	)
	s := resourceSchema(t, r)

	for _, id := range []string{
		ordSrcZone + ":" + ordDstZone,
		"default:" + ordSrcZone + ":" + ordDstZone,
	} {
		imp := &fwresource.ImportStateResponse{State: tfState(t, s, nil)}
		r.ImportState(context.Background(), fwresource.ImportStateRequest{ID: id}, imp)
		if imp.Diagnostics.HasError() {
			t.Fatalf("ImportState(%s): %s", id, diagText(imp.Diagnostics))
		}
		read := readOrdering(t, r, imp.State)
		if read.Diagnostics.HasError() {
			t.Fatalf("Read after import %s: %s", id, diagText(read.Diagnostics))
		}
		want := tfState(t, s, orderingAttrs(anyList(ordPolA, ordPolB), anyList(ordPolC)))
		if !read.State.Raw.Equal(want.Raw) {
			t.Errorf("import %s state:\n%s\nwant\n%s", id, read.State.Raw, want.Raw)
		}
	}

	imp := &fwresource.ImportStateResponse{State: tfState(t, s, nil)}
	r.ImportState(context.Background(), fwresource.ImportStateRequest{ID: ordSrcZone}, imp)
	if !imp.Diagnostics.HasError() {
		t.Error("ImportState accepted an ID without a destination zone")
	}
}

// A zone pair without user-defined policies has an empty order, which
// imports and reads as two empty lists.
func Test_firewallPolicyOrdering_importEmptyPair(t *testing.T) {
	r, _ := newFakeOrderingController(t, defaultOrderingPolicies()[4:5], nil, nil)
	s := resourceSchema(t, r)

	imp := &fwresource.ImportStateResponse{State: tfState(t, s, nil)}
	r.ImportState(
		context.Background(),
		fwresource.ImportStateRequest{ID: ordSrcZone + ":" + ordDstZone},
		imp,
	)
	read := readOrdering(t, r, imp.State)
	if read.Diagnostics.HasError() {
		t.Fatalf("Read: %s", diagText(read.Diagnostics))
	}
	want := tfState(t, s, orderingAttrs(anyList(), anyList()))
	if !read.State.Raw.Equal(want.Raw) {
		t.Errorf("state:\n%s\nwant\n%s", read.State.Raw, want.Raw)
	}
}

// Delete leaves the order on the controller: it sends no request at all.
func Test_firewallPolicyOrdering_deleteSendsNoWrite(t *testing.T) {
	r, f := newFakeOrderingController(
		t, defaultOrderingPolicies(), []string{ordIntA, ordIntB}, []string{ordIntC},
	)
	s := resourceSchema(t, r)

	state := tfState(t, s, orderingAttrs(anyList(ordPolA, ordPolB), anyList(ordPolC)))
	resp := &fwresource.DeleteResponse{State: state}
	r.Delete(context.Background(), fwresource.DeleteRequest{State: state}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("Delete: %s", diagText(resp.Diagnostics))
	}
	if requests, _ := f.recorded(); len(requests) != 0 {
		t.Errorf("Delete sent requests %q, want none", requests)
	}
}

// A user-defined policy without an Integration API id makes the pair
// unmanageable: read, plan and apply fail naming it, and nothing is written.
func Test_firewallPolicyOrdering_policyWithoutIntegrationID(t *testing.T) {
	policies := defaultOrderingPolicies()
	policies[1].integrationID = "" // block-b predates the zone-based firewall
	r, f := newFakeOrderingController(t, policies, []string{ordIntA, ""}, []string{ordIntC})
	s := resourceSchema(t, r)

	check := func(op string, d diag.Diagnostics) {
		t.Helper()
		text := diagText(d)
		if !d.HasError() || !strings.Contains(text, "Without an Integration API ID") ||
			!strings.Contains(text, ordPolB) || !strings.Contains(text, `"block-b"`) ||
			!strings.Contains(text, "Recreate") || strings.Contains(text, ordPolA) {
			t.Errorf("%s diagnostics = %s, want the missing-ID error naming only block-b", op, text)
		}
	}

	imp := &fwresource.ImportStateResponse{State: tfState(t, s, nil)}
	r.ImportState(
		context.Background(),
		fwresource.ImportStateRequest{ID: ordSrcZone + ":" + ordDstZone},
		imp,
	)
	check("Read", readOrdering(t, r, imp.State).Diagnostics)
	all := anyList(ordPolA, ordPolB, ordPolC)
	check("ModifyPlan", planOrdering(t, r, s, nil, all, anyList()))
	_, diags := applyOrdering(t, r, s, nil, all, anyList())
	check("Create", diags)

	if _, writes := f.recorded(); len(writes) != 0 {
		t.Errorf("writes = %q, want none", writes)
	}
}

func Test_firewallPolicyOrdering_rejectsInvalidOrders(t *testing.T) {
	tests := []struct {
		name          string
		before, after []any
		wantSummary   string
		wantIDs       []string
	}{
		{
			name:        "policy of another zone pair",
			before:      anyList(ordPolA, ordPolB, ordPolC, ordPolOther),
			after:       anyList(),
			wantSummary: "Firewall Policy Not In Zone Pair",
			wantIDs:     []string{ordPolOther},
		},
		{
			name:        "system-defined policy",
			before:      anyList(ordPolA, ordPolB, ordPolC),
			after:       anyList(ordPolSys),
			wantSummary: "Firewall Policy Not In Zone Pair",
			wantIDs:     []string{ordPolSys},
		},
		{
			name:        "user-defined policy missing from config",
			before:      anyList(ordPolA),
			after:       anyList(ordPolC),
			wantSummary: "Firewall Policies Missing From the Ordering",
			wantIDs:     []string{ordPolB, `"block-b"`},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r, f := newFakeOrderingController(
				t, defaultOrderingPolicies(), []string{ordIntA, ordIntB}, []string{ordIntC},
			)
			s := resourceSchema(t, r)

			for op, d := range map[string]diag.Diagnostics{
				"ModifyPlan": planOrdering(t, r, s, nil, tt.before, tt.after),
				"Create": func() diag.Diagnostics {
					_, d := applyOrdering(t, r, s, nil, tt.before, tt.after)
					return d
				}(),
			} {
				text := diagText(d)
				if !strings.Contains(text, tt.wantSummary) {
					t.Errorf("%s diagnostics = %s, want %q", op, text, tt.wantSummary)
				}
				for _, id := range tt.wantIDs {
					if !strings.Contains(text, id) {
						t.Errorf("%s diagnostics do not name %s: %s", op, id, text)
					}
				}
			}
			if _, writes := f.recorded(); len(writes) != 0 {
				t.Errorf("writes = %q, want none", writes)
			}
		})
	}
}

func Test_firewallPolicyOrdering_rejectsDuplicates(t *testing.T) {
	r := &firewallPolicyOrderingResource{}
	s := resourceSchema(t, r)

	for name, lists := range map[string][2][]any{
		"within a list":   {anyList(ordPolA, ordPolA), anyList()},
		"across lists":    {anyList(ordPolA), anyList(ordPolB, ordPolA)},
		"unknown is fine": {[]any{ordPolA, tfUnknown}, []any{tfUnknown}},
	} {
		resp := &fwresource.ValidateConfigResponse{}
		r.ValidateConfig(context.Background(), fwresource.ValidateConfigRequest{
			Config: tfConfig(t, s, map[string]any{
				"source_firewall_zone_id":      ordSrcZone,
				"destination_firewall_zone_id": ordDstZone,
				"before_system_defined":        lists[0],
				"after_system_defined":         lists[1],
			}),
		}, resp)
		wantErr := name != "unknown is fine"
		if resp.Diagnostics.HasError() != wantErr ||
			(wantErr && !strings.Contains(diagText(resp.Diagnostics), "Duplicate Firewall Policy ID")) {
			t.Errorf(
				"%s: diagnostics = %s, want error %v",
				name,
				diagText(resp.Diagnostics),
				wantErr,
			)
		}
	}
}

// An unchanged order, or one with ids only known after apply, is not checked
// against the controller at plan time.
func Test_firewallPolicyOrdering_planSkipsControllerWhenNothingToCheck(t *testing.T) {
	r, f := newFakeOrderingController(
		t, defaultOrderingPolicies(), []string{ordIntA, ordIntB}, []string{ordIntC},
	)
	s := resourceSchema(t, r)

	prior := orderingAttrs(anyList(ordPolA, ordPolB), anyList(ordPolC))
	if d := planOrdering(
		t,
		r,
		s,
		prior,
		anyList(ordPolA, ordPolB),
		anyList(ordPolC),
	); d.HasError() {
		t.Errorf("unchanged plan: %s", diagText(d))
	}
	if d := planOrdering(t, r, s, nil, []any{ordPolA, tfUnknown}, anyList(ordPolC)); d.HasError() {
		t.Errorf("plan with unknown id: %s", diagText(d))
	}
	if requests, _ := f.recorded(); len(requests) != 0 {
		t.Errorf("requests = %q, want none", requests)
	}

	// A valid change is checked and passes.
	if d := planOrdering(
		t,
		r,
		s,
		prior,
		anyList(ordPolB, ordPolA, ordPolC),
		anyList(),
	); d.HasError() {
		t.Errorf("valid reorder: %s", diagText(d))
	}
}

// A zone that no longer exists removes the ordering from the state.
func Test_firewallPolicyOrdering_readRemovesWhenZoneGone(t *testing.T) {
	r, _ := newFakeOrderingController(t, defaultOrderingPolicies(), nil, nil)
	s := resourceSchema(t, r)

	attrs := orderingAttrs(anyList(), anyList())
	attrs["destination_firewall_zone_id"] = "000000000000000000000aff"
	resp := readOrdering(t, r, tfState(t, s, attrs))
	if resp.Diagnostics.HasError() {
		t.Fatalf("Read: %s", diagText(resp.Diagnostics))
	}
	if !resp.State.Raw.IsNull() {
		t.Errorf("state = %s, want removed", resp.State.Raw)
	}
}
