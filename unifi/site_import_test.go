package unifi

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/path"
	fwresource "github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// UniFi Network 11 gives sites a UUID _id. Importing by that UUID must set the
// id, not look the UUID up as a site name.
func TestSiteImportStateRecognisesControllerIDs(t *testing.T) {
	ctx := context.Background()
	r := &siteFrameworkResource{}

	schemaResp := &fwresource.SchemaResponse{}
	r.Schema(ctx, fwresource.SchemaRequest{}, schemaResp)
	identityResp := &fwresource.IdentitySchemaResponse{}
	r.IdentitySchema(ctx, fwresource.IdentitySchemaRequest{}, identityResp)

	cases := []struct {
		name     string
		importID string
		wantAttr string
		wantVal  string
	}{
		{"24-hex id", "5fe6261995fe130013456a36", "id", "5fe6261995fe130013456a36"},
		{
			"UUID id",
			"864031f8-6747-498b-9509-7fb704a144a4",
			"id",
			"864031f8-6747-498b-9509-7fb704a144a4",
		},
		{"short name", "ab12cd34", "name", "ab12cd34"},
		{"name prefix", "name=default", "name", "default"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			resp := &fwresource.ImportStateResponse{
				State: tfsdk.State{
					Schema: schemaResp.Schema,
					Raw:    tftypes.NewValue(schemaResp.Schema.Type().TerraformType(ctx), nil),
				},
				Identity: &tfsdk.ResourceIdentity{
					Schema: identityResp.IdentitySchema,
					Raw: tftypes.NewValue(
						identityResp.IdentitySchema.Type().TerraformType(ctx),
						nil,
					),
				},
			}
			r.ImportState(ctx, fwresource.ImportStateRequest{ID: tc.importID}, resp)
			if resp.Diagnostics.HasError() {
				t.Fatalf("unexpected error: %v", resp.Diagnostics)
			}

			other := "name"
			if tc.wantAttr == "name" {
				other = "id"
			}
			var got, notSet types.String
			resp.Diagnostics.Append(resp.State.GetAttribute(ctx, path.Root(tc.wantAttr), &got)...)
			resp.Diagnostics.Append(resp.State.GetAttribute(ctx, path.Root(other), &notSet)...)
			if got.ValueString() != tc.wantVal {
				t.Errorf("state %s = %q, want %q", tc.wantAttr, got.ValueString(), tc.wantVal)
			}
			if !notSet.IsNull() {
				t.Errorf("state %s = %v, want null", other, notSet)
			}
		})
	}
}
