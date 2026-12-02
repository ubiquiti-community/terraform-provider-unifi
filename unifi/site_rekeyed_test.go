package unifi

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// UniFi Network 11 gives every site a UUID _id. A site stored under its
// pre-11 ObjectID must be found again by its short name, which survives the
// upgrade, instead of being dropped and created a second time.
func TestSiteReadFindsRekeyedSiteByName(t *testing.T) {
	ctx := context.Background()
	const (
		objectID = "0123456789abcdef01234567"
		uuid     = "864031f8-6747-498b-9509-7fb704a144a4"
	)
	cases := []struct {
		name   string
		sites  string
		wantID string // "" means the resource is removed
	}{
		{
			name:   "re-keyed to a UUID",
			sites:  `{"meta":{"rc":"ok"},"data":[{"_id":"` + uuid + `","name":"ab12cd34","desc":"Branch"}]}`,
			wantID: uuid,
		},
		{
			name:  "name taken by another ObjectID",
			sites: `{"meta":{"rc":"ok"},"data":[{"_id":"89abcdef0123456789abcdef","name":"ab12cd34","desc":"Branch"}]}`,
		},
		{
			name:  "deleted",
			sites: `{"meta":{"rc":"ok"},"data":[{"_id":"` + uuid + `","name":"default","desc":"Default"}]}`,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := newConfiguredProviderServer(t, newFakeController(t, map[string]string{
				"/api/self/sites": tc.sites,
			}))
			schemas, err := srv.GetProviderSchema(ctx, &tfprotov6.GetProviderSchemaRequest{})
			if err != nil {
				t.Fatalf("GetProviderSchema: %v", err)
			}
			stateType := schemas.ResourceSchemas["unifi_site"].ValueType()
			state, err := tfprotov6.NewDynamicValue(stateType, objectWithNulls(t, stateType,
				map[string]tftypes.Value{
					"id":          tftypes.NewValue(tftypes.String, objectID),
					"name":        tftypes.NewValue(tftypes.String, "ab12cd34"),
					"description": tftypes.NewValue(tftypes.String, "Branch"),
				}))
			if err != nil {
				t.Fatalf("state: %v", err)
			}
			read, err := srv.ReadResource(ctx, &tfprotov6.ReadResourceRequest{
				TypeName:     "unifi_site",
				CurrentState: &state,
			})
			if err != nil {
				t.Fatalf("ReadResource: %v", err)
			}
			failOnErrorDiagnostics(t, "read", read.Diagnostics)
			got, err := read.NewState.Unmarshal(stateType)
			if err != nil {
				t.Fatalf("new state: %v", err)
			}
			if tc.wantID == "" {
				if !got.IsNull() {
					t.Errorf("new state = %v, want the site removed", got)
				}
				return
			}
			if got.IsNull() {
				t.Fatal("Read dropped a site that still exists under its new ID")
			}
			var attrs map[string]tftypes.Value
			if err := got.As(&attrs); err != nil {
				t.Fatalf("state attributes: %v", err)
			}
			var id string
			if err := attrs["id"].As(&id); err != nil {
				t.Fatalf("id: %v", err)
			}
			if id != tc.wantID {
				t.Errorf("id = %q, want %q", id, tc.wantID)
			}
		})
	}
}
