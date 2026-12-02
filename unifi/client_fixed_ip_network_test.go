package unifi

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/ubiquiti-community/go-unifi/unifi"
)

// The reservation network (network_id on the controller) is separate from the
// network override mapped to the network_id attribute.
func TestClientToModel_FixedIPNetwork(t *testing.T) {
	r := &clientResource{}
	var model clientResourceModel
	diags := r.clientToModel(context.Background(), &unifi.Client{
		MAC:                      "02:00:00:00:00:02",
		NetworkID:                "net-reservation",
		VirtualNetworkOverrideID: "net-override",
	}, &model, "default")
	if diags.HasError() {
		t.Fatalf("clientToModel: %v", diags)
	}
	if model.FixedIPNetwork.ValueString() != "net-reservation" {
		t.Errorf("fixed_ip_network_id = %v, want net-reservation", model.FixedIPNetwork)
	}
	if !model.NetworkID.IsNull() {
		t.Errorf("network_id = %v, want null while the override is disabled", model.NetworkID)
	}

	var empty clientResourceModel
	diags = r.clientToModel(
		context.Background(),
		&unifi.Client{MAC: "02:00:00:00:00:02"},
		&empty,
		"default",
	)
	if diags.HasError() {
		t.Fatalf("clientToModel: %v", diags)
	}
	if !empty.FixedIPNetwork.IsNull() {
		t.Errorf("fixed_ip_network_id = %v, want null", empty.FixedIPNetwork)
	}
}

func TestClientPlanToClient_FixedIPNetwork(t *testing.T) {
	r := &clientResource{}
	build := func(v types.String) *unifi.Client {
		t.Helper()
		plan := clientResourceModel{
			Name:           types.StringValue("c"),
			FixedIPNetwork: v,
		}
		got, diags := r.planToClient(context.Background(), "default", plan)
		if diags.HasError() {
			t.Fatalf("planToClient: %v", diags)
		}
		return got
	}
	if got := build(types.StringValue("net-1")).NetworkID; got != "net-1" {
		t.Errorf("NetworkID = %q, want net-1", got)
	}
	if got := build(types.StringUnknown()).NetworkID; got != "" {
		t.Errorf("unknown: NetworkID = %q, want it omitted", got)
	}
	if got := build(types.StringNull()).NetworkID; got != "" {
		t.Errorf("null: NetworkID = %q, want it omitted", got)
	}
}

func TestClientMergeClient_FixedIPNetwork(t *testing.T) {
	r := &clientResource{}
	existing := &unifi.Client{MAC: "02:00:00:00:00:02", NetworkID: "net-old"}

	if got := r.mergeClient(existing, &unifi.Client{NetworkID: "net-new"}).NetworkID; got != "net-new" {
		t.Errorf("planned network: got %q, want net-new", got)
	}
	if got := r.mergeClient(existing, &unifi.Client{}).NetworkID; got != "net-old" {
		t.Errorf("no planned network: got %q, want the existing net-old", got)
	}
}
