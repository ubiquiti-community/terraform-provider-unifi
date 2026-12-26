package unifi

import (
	"context"
	"encoding/json"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/ubiquiti-community/go-unifi/unifi"
)

func int64Set(t *testing.T, ids ...int64) types.Set {
	t.Helper()
	vals := make([]attr.Value, len(ids))
	for i, id := range ids {
		vals[i] = types.Int64Value(id)
	}
	s, d := types.SetValue(types.Int64Type, vals)
	if d.HasError() {
		t.Fatalf("building set: %v", d)
	}
	return s
}

func appTestStrList(v ...string) types.List {
	l, _ := types.ListValueFrom(context.Background(), types.StringType, v)
	return l
}

func firewallPolicyAppEndpoint(
	zone, target string,
	appIDs, categoryIDs types.Set,
) firewallPolicyEndpointModel {
	return firewallPolicyEndpointModel{
		ZoneID:                types.StringValue(zone),
		MatchingTarget:        types.StringValue(target),
		MatchingTargetType:    types.StringNull(),
		NetworkIDs:            types.ListNull(types.StringType),
		ClientMACs:            types.ListNull(types.StringType),
		MACs:                  types.ListNull(types.StringType),
		IPs:                   types.ListNull(types.StringType),
		WebDomains:            types.ListNull(types.StringType),
		Regions:               types.ListNull(types.StringType),
		AppIDs:                appIDs,
		AppCategoryIDs:        categoryIDs,
		PortMatchingType:      types.StringValue("ANY"),
		MatchOppositeIPs:      types.BoolValue(false),
		MatchOppositeNetworks: types.BoolValue(false),
		MatchOppositePorts:    types.BoolValue(false),
		MatchOppositeIID:      types.BoolValue(false),
		MatchMAC:              types.BoolValue(false),
	}
}

func firewallPolicyAppModel(t *testing.T, dst firewallPolicyEndpointModel) firewallPolicyModel {
	t.Helper()
	ctx := context.Background()
	none := types.SetNull(types.Int64Type)
	obj := func(m firewallPolicyEndpointModel) types.Object {
		o, d := types.ObjectValueFrom(ctx, firewallPolicyEndpointModel{}.AttributeTypes(), m)
		if d.HasError() {
			t.Fatalf("building endpoint: %v", d)
		}
		return o
	}
	return firewallPolicyModel{
		Name:             types.StringValue("block-doh"),
		Action:           types.StringValue("BLOCK"),
		Enabled:          types.BoolValue(true),
		Protocol:         types.StringValue("all"),
		ConnectionStates: types.ListNull(types.StringType),
		ICMP:             types.ObjectNull(firewallPolicyICMPModel{}.AttributeTypes()),
		Source:           obj(firewallPolicyAppEndpoint("z1", "ANY", none, none)),
		Destination:      obj(dst),
	}
}

// destinationJSON serializes the policy the way the client sends it and
// returns the destination object, so the test checks the wire keys and not
// only the Go struct.
func destinationJSON(t *testing.T, fp *unifi.FirewallPolicy) map[string]any {
	t.Helper()
	raw, err := json.Marshal(fp)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var out struct {
		Destination map[string]any `json:"destination"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	return out.Destination
}

func sortedNumbers(v any) []float64 {
	items, _ := v.([]any)
	out := make([]float64, 0, len(items))
	for _, item := range items {
		n, _ := item.(float64)
		out = append(out, n)
	}
	sort.Float64s(out)
	return out
}

func TestFirewallPolicyAppTargetsJSON(t *testing.T) {
	ctx := context.Background()
	none := types.SetNull(types.Int64Type)

	tests := []struct {
		name       string
		dst        firewallPolicyEndpointModel
		wantTarget string
		wantKey    string
		wantIDs    []float64
		absentKey  string
	}{
		{
			name:       "APP",
			dst:        firewallPolicyAppEndpoint("z2", "APP", int64Set(t, 1310919), none),
			wantTarget: "APP",
			wantKey:    "app_ids",
			wantIDs:    []float64{1310919},
			absentKey:  "app_category_ids",
		},
		{
			name:       "APP_CATEGORY",
			dst:        firewallPolicyAppEndpoint("z2", "APP_CATEGORY", none, int64Set(t, 4, 18)),
			wantTarget: "APP_CATEGORY",
			wantKey:    "app_category_ids",
			wantIDs:    []float64{4, 18},
			absentKey:  "app_ids",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fp, diags := modelToFirewallPolicy(ctx, firewallPolicyAppModel(t, tt.dst))
			if diags.HasError() {
				t.Fatalf("conversion: %v", diags)
			}
			dst := destinationJSON(t, fp)
			if dst["matching_target"] != tt.wantTarget {
				t.Errorf("matching_target = %v, want %s", dst["matching_target"], tt.wantTarget)
			}
			if got := sortedNumbers(dst[tt.wantKey]); !reflect.DeepEqual(got, tt.wantIDs) {
				t.Errorf("%s = %v, want %v", tt.wantKey, dst[tt.wantKey], tt.wantIDs)
			}
			if _, present := dst[tt.absentKey]; present {
				t.Errorf("%s must be omitted, got %v", tt.absentKey, dst[tt.absentKey])
			}
		})
	}

	t.Run("IP leaves both keys off the request", func(t *testing.T) {
		ip := firewallPolicyAppEndpoint("z2", "IP", none, none)
		ip.IPs = appTestStrList("10.0.0.1")
		fp, diags := modelToFirewallPolicy(ctx, firewallPolicyAppModel(t, ip))
		if diags.HasError() {
			t.Fatalf("conversion: %v", diags)
		}
		dst := destinationJSON(t, fp)
		for _, key := range []string{"app_ids", "app_category_ids"} {
			if _, present := dst[key]; present {
				t.Errorf("%s must be omitted, got %v", key, dst[key])
			}
		}
		if dst["matching_target"] != "IP" || !reflect.DeepEqual(dst["ips"], []any{"10.0.0.1"}) {
			t.Errorf("IP destination changed: %v", dst)
		}
	})
}

func TestFirewallPolicyAppTargetsRoundTrip(t *testing.T) {
	ctx := context.Background()
	none := types.SetNull(types.Int64Type)

	t.Run("destination: app IDs go to the API and come back", func(t *testing.T) {
		var diags diag.Diagnostics
		m := firewallPolicyAppEndpoint("z2", "APP", int64Set(t, 1310919), none)
		dst := endpointModelToDestination(ctx, m, &diags)
		if diags.HasError() {
			t.Fatalf("to API: %v", diags)
		}
		if !reflect.DeepEqual(dst.AppIDs, []int64{1310919}) || dst.AppCategoryIDs != nil {
			t.Errorf("AppIDs = %v, AppCategoryIDs = %v", dst.AppIDs, dst.AppCategoryIDs)
		}
		back := apiDestinationToEndpointModel(ctx, dst, &diags)
		if diags.HasError() {
			t.Fatalf("from API: %v", diags)
		}
		if !back.AppIDs.Equal(m.AppIDs) {
			t.Errorf("AppIDs = %v, want %v", back.AppIDs, m.AppIDs)
		}
		if !back.AppCategoryIDs.IsNull() {
			t.Errorf("AppCategoryIDs = %v, want null", back.AppCategoryIDs)
		}
	})

	t.Run("destination: category IDs go to the API and come back", func(t *testing.T) {
		var diags diag.Diagnostics
		m := firewallPolicyAppEndpoint("z2", "APP_CATEGORY", none, int64Set(t, 4, 18))
		dst := endpointModelToDestination(ctx, m, &diags)
		if len(dst.AppCategoryIDs) != 2 || dst.AppIDs != nil {
			t.Errorf("AppIDs = %v, AppCategoryIDs = %v", dst.AppIDs, dst.AppCategoryIDs)
		}
		back := apiDestinationToEndpointModel(ctx, dst, &diags)
		if !back.AppCategoryIDs.Equal(m.AppCategoryIDs) || !back.AppIDs.IsNull() {
			t.Errorf("AppIDs = %v, AppCategoryIDs = %v", back.AppIDs, back.AppCategoryIDs)
		}
	})

	t.Run("an empty controller list reads back as null", func(t *testing.T) {
		var diags diag.Diagnostics
		back := apiDestinationToEndpointModel(ctx, &unifi.FirewallPolicyDestination{
			MatchingTarget: "ANY",
			AppIDs:         []int64{},
		}, &diags)
		if !back.AppIDs.IsNull() || !back.AppCategoryIDs.IsNull() {
			t.Errorf("AppIDs = %v, AppCategoryIDs = %v, want null",
				back.AppIDs, back.AppCategoryIDs)
		}
	})

	t.Run("source never carries app IDs", func(t *testing.T) {
		var diags diag.Diagnostics
		back := apiSourceToEndpointModel(
			ctx, &unifi.FirewallPolicySource{MatchingTarget: "ANY"}, &diags,
		)
		if !back.AppIDs.IsNull() || !back.AppCategoryIDs.IsNull() {
			t.Errorf("AppIDs = %v, AppCategoryIDs = %v, want null",
				back.AppIDs, back.AppCategoryIDs)
		}
	})
}

func TestFirewallPolicyAppTargetsSchema(t *testing.T) {
	ctx := context.Background()
	var resp resource.SchemaResponse
	(&firewallPolicyResource{}).Schema(ctx, resource.SchemaRequest{}, &resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("schema diagnostics: %v", resp.Diagnostics)
	}
	dst, ok := resp.Schema.Attributes["destination"].(schema.SingleNestedAttribute)
	if !ok {
		t.Fatalf("destination is not a nested attribute")
	}

	target, ok := dst.Attributes["matching_target"].(schema.StringAttribute)
	if !ok {
		t.Fatalf("matching_target is not a string attribute")
	}
	for value, accepted := range map[string]bool{
		"APP": true, "APP_CATEGORY": true, "IID": true, "BOGUS": false,
	} {
		r := &validator.StringResponse{}
		for _, v := range target.Validators {
			v.ValidateString(ctx, validator.StringRequest{
				Path:        path.Root("destination").AtName("matching_target"),
				ConfigValue: types.StringValue(value),
			}, r)
		}
		if got := !r.Diagnostics.HasError(); got != accepted {
			t.Errorf("matching_target %q accepted = %v, want %v", value, got, accepted)
		}
	}

	for _, name := range []string{"app_ids", "app_category_ids"} {
		a, ok := dst.Attributes[name].(schema.SetAttribute)
		if !ok || a.ElementType != types.Int64Type || !a.Optional || a.Computed {
			t.Errorf("%s = %+v, want an optional, non computed set of numbers",
				name, dst.Attributes[name])
		}
	}
}

func TestFirewallPolicyAppEndpointValidator(t *testing.T) {
	ctx := context.Background()
	none := types.SetNull(types.Int64Type)

	tests := []struct {
		name    string
		source  bool
		model   func(t *testing.T) firewallPolicyEndpointModel
		wantErr string
	}{
		{
			name: "APP with app_ids",
			model: func(t *testing.T) firewallPolicyEndpointModel {
				return firewallPolicyAppEndpoint("z", "APP", int64Set(t, 1), none)
			},
		},
		{
			name: "APP_CATEGORY with app_category_ids",
			model: func(t *testing.T) firewallPolicyEndpointModel {
				return firewallPolicyAppEndpoint("z", "APP_CATEGORY", none, int64Set(t, 1))
			},
		},
		{
			name: "APP without app_ids",
			model: func(t *testing.T) firewallPolicyEndpointModel {
				return firewallPolicyAppEndpoint("z", "APP", none, none)
			},
			wantErr: "Missing App IDs",
		},
		{
			name: "APP_CATEGORY without app_category_ids",
			model: func(t *testing.T) firewallPolicyEndpointModel {
				return firewallPolicyAppEndpoint("z", "APP_CATEGORY", none, none)
			},
			wantErr: "Missing App IDs",
		},
		{
			name: "APP with app_category_ids",
			model: func(t *testing.T) firewallPolicyEndpointModel {
				return firewallPolicyAppEndpoint("z", "APP", int64Set(t, 1), int64Set(t, 2))
			},
			wantErr: "App List Without Its Target",
		},
		{
			name: "ANY with app_ids",
			model: func(t *testing.T) firewallPolicyEndpointModel {
				return firewallPolicyAppEndpoint("z", "ANY", int64Set(t, 1), none)
			},
			wantErr: "App List Without Its Target",
		},
		{
			name: "APP with ips",
			model: func(t *testing.T) firewallPolicyEndpointModel {
				m := firewallPolicyAppEndpoint("z", "APP", int64Set(t, 1), none)
				m.IPs = appTestStrList("10.0.0.1")
				return m
			},
			wantErr: "Conflicting Matching Target Attribute",
		},
		{
			name: "IP with ips and no app lists",
			model: func(t *testing.T) firewallPolicyEndpointModel {
				m := firewallPolicyAppEndpoint("z", "IP", none, none)
				m.IPs = appTestStrList("10.0.0.1")
				return m
			},
		},
		{
			name:   "source with APP",
			source: true,
			model: func(t *testing.T) firewallPolicyEndpointModel {
				return firewallPolicyAppEndpoint("z", "APP", int64Set(t, 1), none)
			},
			wantErr: "App Target On Source",
		},
		{
			name:   "source with app_ids",
			source: true,
			model: func(t *testing.T) firewallPolicyEndpointModel {
				return firewallPolicyAppEndpoint("z", "ANY", int64Set(t, 1), none)
			},
			wantErr: "App Matching On Source",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			obj, d := types.ObjectValueFrom(
				ctx, firewallPolicyEndpointModel{}.AttributeTypes(), tt.model(t),
			)
			if d.HasError() {
				t.Fatalf("building object: %v", d)
			}
			resp := &validator.ObjectResponse{}
			firewallPolicyEndpointValidator{source: tt.source}.ValidateObject(
				ctx,
				validator.ObjectRequest{Path: path.Root("destination"), ConfigValue: obj},
				resp,
			)
			if tt.wantErr == "" {
				if resp.Diagnostics.HasError() {
					t.Errorf("unexpected error: %v", resp.Diagnostics)
				}
				return
			}
			if !resp.Diagnostics.HasError() {
				t.Fatalf("expected %q, got no error", tt.wantErr)
			}
			if got := resp.Diagnostics.Errors()[0].Summary(); !strings.Contains(got, tt.wantErr) {
				t.Errorf("error = %q, want %q", got, tt.wantErr)
			}
		})
	}
}
