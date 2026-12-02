package unifi

import (
	"context"
	"maps"
	"strings"
	"testing"

	fwresource "github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// proposedFromConfig mimics the proposed new state Terraform core builds: a
// leaf the configuration leaves null keeps its prior value, a configured one
// takes the configuration.
func proposedFromConfig(prior, config tftypes.Value) tftypes.Value {
	if config.IsNull() {
		return prior
	}
	if !config.Type().Is(tftypes.Object{}) || prior.IsNull() {
		return config
	}
	var p, c map[string]tftypes.Value
	if prior.As(&p) != nil || config.As(&c) != nil {
		return config
	}
	out := make(map[string]tftypes.Value, len(c))
	for name, cv := range c {
		out[name] = proposedFromConfig(p[name], cv)
	}
	return tftypes.NewValue(config.Type(), out)
}

// setLeaf returns v with the attribute at path replaced.
func setLeaf(t *testing.T, v, val tftypes.Value, path ...string) tftypes.Value {
	t.Helper()
	var attrs map[string]tftypes.Value
	if err := v.As(&attrs); err != nil {
		t.Fatalf("as object at %v: %v", path, err)
	}
	attrs = maps.Clone(attrs)
	if len(path) == 1 {
		attrs[path[0]] = val
	} else {
		attrs[path[0]] = setLeaf(t, attrs[path[0]], val, path[1:]...)
	}
	return tftypes.NewValue(v.Type(), attrs)
}

// inconsistentLeaves lists the leaves where a known planned value differs from
// the value Update returned, which Terraform reports as "inconsistent result
// after apply". The top-level sections in skip are not compared.
func inconsistentLeaves(planned, applied tftypes.Value, path string, skip map[string]bool) []string {
	if !planned.IsKnown() {
		return nil
	}
	var p, a map[string]tftypes.Value
	if !planned.IsNull() && !applied.IsNull() && planned.As(&p) == nil && applied.As(&a) == nil &&
		planned.Type().Is(tftypes.Object{}) {
		var out []string
		for name, pv := range p {
			if path == "" && skip[name] {
				continue
			}
			out = append(out, inconsistentLeaves(pv, a[name], path+"."+name, skip)...)
		}
		return out
	}
	if !planned.Equal(applied) {
		return []string{path + ": planned " + planned.String() + ", applied " + applied.String()}
	}
	return nil
}

// An update that changes only ips and usg must return the planned value for
// every section it did not write, mgmt included, whatever the controller's
// mgmt document and the configured ssh block look like (#724).
func TestSettingUpdateKeepsUnwrittenSectionsConsistent(t *testing.T) {
	ctx := context.Background()

	mgmtDocs := map[string]string{
		"no keys, empty username": `{"key":"mgmt","advanced_feature_enabled":true,"auto_upgrade":true,
			"auto_upgrade_hour":3,"debug_tools_enabled":false,"direct_connect_enabled":false,
			"unifi_idp_enabled":true,"wifiman_enabled":true,"x_ssh_enabled":false,
			"x_ssh_username":"","x_ssh_auth_password_enabled":false,"x_ssh_keys":[]}`,
		"keys present": `{"key":"mgmt","advanced_feature_enabled":true,"auto_upgrade":true,
			"auto_upgrade_hour":3,"debug_tools_enabled":false,"direct_connect_enabled":false,
			"unifi_idp_enabled":true,"wifiman_enabled":true,"x_ssh_enabled":true,
			"x_ssh_username":"admin","x_ssh_auth_password_enabled":true,
			"x_ssh_keys":[{"name":"k","type":"ssh-ed25519","key":"AAAA","comment":"c"}],
			"x_ssh_password":"hash"}`,
		"fields absent": `{"key":"mgmt","advanced_feature_enabled":true}`,
	}
	null := func(typ tftypes.Type) tftypes.Value { return tftypes.NewValue(typ, nil) }

	for docName, mgmtDoc := range mgmtDocs {
		for _, section := range []string{"ips", "usg", "both"} {
			for _, sshCfg := range []string{"full", "nulls", "empty keys", "empty username", "absent"} {
				if docName == "keys present" && (sshCfg == "empty keys" || sshCfg == "empty username") {
					// Those configurations differ from the controller, so mgmt
					// would be written; they are not an unchanged mgmt.
					continue
				}
				t.Run(docName+"/"+section+"/ssh "+sshCfg, func(t *testing.T) {
					docs := maps.Clone(fakeSettingDocuments)
					docs["mgmt"] = mgmtDoc
					docs["ips"] = allSettingDocuments["ips"]
					fc := &fakeSettingController{docs: docs}
					r := &settingResource{client: newSettingFakeControllerClient(t, fc)}
					var schemaResp fwresource.SchemaResponse
					r.Schema(ctx, fwresource.SchemaRequest{}, &schemaResp)
					s := schemaResp.Schema

					imp := importSettings(ctx, t, r, false)
					if imp.Diagnostics.HasError() {
						t.Fatalf("import: %v", imp.Diagnostics)
					}
					readResp := &fwresource.ReadResponse{State: imp.State, Identity: imp.Identity}
					r.Read(ctx, fwresource.ReadRequest{State: imp.State, Identity: imp.Identity}, readResp)
					if readResp.Diagnostics.HasError() {
						t.Fatalf("read: %v", readResp.Diagnostics)
					}
					prior := readResp.State.Raw
					var priorAttrs map[string]tftypes.Value
					if err := prior.As(&priorAttrs); err != nil {
						t.Fatal(err)
					}

					// The imported mgmt as the configuration generated from it,
					// ssh varied, and a change to ips and/or usg.
					cfg := make(map[string]tftypes.Value, len(priorAttrs))
					for k, v := range priorAttrs {
						cfg[k] = null(v.Type())
					}
					mgmtCfg := priorAttrs["mgmt"]
					if !mgmtCfg.IsNull() {
						sshType := mgmtCfg.Type().(tftypes.Object).AttributeTypes["ssh"]
						sshAttrTypes := sshType.(tftypes.Object).AttributeTypes
						switch sshCfg {
						case "nulls":
							for _, leaf := range []string{"keys", "username", "password"} {
								mgmtCfg = setLeaf(t, mgmtCfg, null(sshAttrTypes[leaf]), "ssh", leaf)
							}
						case "empty keys":
							mgmtCfg = setLeaf(t, mgmtCfg,
								tftypes.NewValue(sshAttrTypes["keys"], []tftypes.Value{}), "ssh", "keys")
						case "empty username":
							mgmtCfg = setLeaf(t, mgmtCfg,
								tftypes.NewValue(tftypes.String, ""), "ssh", "username")
						case "absent":
							mgmtCfg = setLeaf(t, mgmtCfg, null(sshType), "ssh")
						}
					}
					cfg["mgmt"] = mgmtCfg
					if section == "ips" || section == "both" {
						cfg["ips"] = setLeaf(
							t, priorAttrs["ips"], tftypes.NewValue(tftypes.String, "ips"), "ips_mode")
					}
					if section == "usg" || section == "both" {
						cfg["usg"] = setLeaf(
							t, priorAttrs["usg"], tftypes.NewValue(tftypes.Bool, false), "ftp_module")
					}
					config := tftypes.NewValue(prior.Type(), cfg)
					proposed := proposedFromConfig(prior, config)
					planned := planResourceChange(t, "unifi_setting", s, prior, proposed, config)

					updateResp := &fwresource.UpdateResponse{
						State: readResp.State, Identity: readResp.Identity,
					}
					r.Update(ctx, fwresource.UpdateRequest{
						State:    readResp.State,
						Plan:     tfsdk.Plan{Raw: planned, Schema: s},
						Config:   tfsdk.Config{Raw: config, Schema: s},
						Identity: readResp.Identity,
					}, updateResp)
					if updateResp.Diagnostics.HasError() {
						t.Fatalf("Update: %v", updateResp.Diagnostics)
					}
					// The fake does not store the ips and usg writes, so only the
					// sections Update did not write are compared.
					bad := inconsistentLeaves(
						planned, updateResp.State.Raw, "", map[string]bool{"ips": true, "usg": true})
					if len(bad) != 0 {
						t.Errorf("Update returned a value other than the plan:\n%s",
							strings.Join(bad, "\n"))
					}
				})
			}
		}
	}
}
