package unifi

import (
	"context"
	"maps"
	"reflect"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	fwresource "github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
)

// storedSuperMgmt is a super_mgmt document with fields no block models set to
// non-zero values: plain bools without omitempty, a secret, and a key go-unifi
// does not know.
func storedSuperMgmt() []map[string]any {
	return append(storedSettingKeys(), map[string]any{
		"key":                  "super_mgmt",
		"autobackup_enabled":   true,
		"autobackup_cron_expr": "0 1 * * *",
		"autobackup_timezone":  "UTC",
		"autobackup_max_files": 3,
		"autobackup_days":      0,
		"autobackup_post_actions": []any{
			"copy_local",
		},
		"data_retention_setting_preference":               "auto",
		"data_retention_time_in_hours_for_5minutes_scale": 24,
		"data_retention_time_in_hours_for_hourly_scale":   168,
		"data_retention_time_in_hours_for_daily_scale":    2160,
		"data_retention_time_in_hours_for_monthly_scale":  8760,
		"data_retention_time_in_hours_for_others":         2160,
		"time_series_per_client_stats_enabled":            true,
		"enable_analytics":                                true,
		"multiple_sites_enabled":                          true,
		"backup_to_cloud_enabled":                         true,
		"discoverable":                                    true,
		"x_ssh_password":                                  "unmodeled-secret",
		"live_updates":                                    "kept",
	})
}

func autoBackupOf(t *testing.T, obj types.Object) settingAutoBackupModel {
	t.Helper()
	if obj.IsNull() || obj.IsUnknown() {
		t.Fatalf("auto_backup = %v, want a value", obj)
	}
	var m settingAutoBackupModel
	if d := obj.As(context.Background(), &m, basetypes.ObjectAsOptions{}); d.HasError() {
		t.Fatalf("auto_backup: %v", d)
	}
	return m
}

func dataRetentionOf(t *testing.T, obj types.Object) settingDataRetentionModel {
	t.Helper()
	if obj.IsNull() || obj.IsUnknown() {
		t.Fatalf("data_retention = %v, want a value", obj)
	}
	var m settingDataRetentionModel
	if d := obj.As(context.Background(), &m, basetypes.ObjectAsOptions{}); d.HasError() {
		t.Fatalf("data_retention: %v", d)
	}
	return m
}

// autoBackupConfig sets the given leaves and leaves the rest unknown, as a
// plan does for Optional+Computed leaves the configuration omits.
func autoBackupConfig(set map[string]any) map[string]any {
	m := map[string]any{}
	for k := range autoBackupAttrTypes {
		m[k] = tfUnknown
	}
	maps.Copy(m, set)
	return map[string]any{"auto_backup": m}
}

func dataRetentionConfig(set map[string]any) map[string]any {
	m := map[string]any{}
	for k := range dataRetentionAttrTypes {
		m[k] = tfUnknown
	}
	maps.Copy(m, set)
	return map[string]any{"data_retention": m}
}

// auto_backup and data_retention write only the super_mgmt keys they change,
// on top of the stored document, so unmodelled plain bools are never sent as
// false and secrets and unknown keys are never sent. Unset, nothing is
// written.
func TestSettingSuperMgmtWritesOnlyChangedKeys(t *testing.T) {
	t.Run("unset", func(t *testing.T) {
		r, puts := newSettingsFakeController(t, storedSuperMgmt())
		created := settingCreate(t, r, map[string]any{})
		if got := puts(); len(got) != 0 {
			t.Errorf("create without the blocks wrote %v", got)
		}
		state := stateModel(t, created)
		if !state.AutoBackup.IsNull() || !state.DataRetention.IsNull() {
			t.Errorf("auto_backup = %v, data_retention = %v, want null",
				state.AutoBackup, state.DataRetention)
		}
	})

	t.Run("auto_backup", func(t *testing.T) {
		r, puts := newSettingsFakeController(t, storedSuperMgmt())
		created := settingCreate(t, r, autoBackupConfig(map[string]any{
			"cron_expr": "0 2 * * *", "max_files": 5,
		}))
		want := map[string]map[string]any{"super_mgmt": {
			"key": "super_mgmt", "autobackup_cron_expr": "0 2 * * *",
			"autobackup_max_files": float64(5),
		}}
		if got := puts(); !reflect.DeepEqual(got, want) {
			t.Errorf("create wrote %v, want %v", got, want)
		}
		ab := autoBackupOf(t, stateModel(t, created).AutoBackup)
		if ab.CronExpr.ValueString() != "0 2 * * *" || ab.MaxFiles.ValueInt64() != 5 ||
			!ab.Enabled.ValueBool() || ab.Timezone.ValueString() != "UTC" ||
			ab.HistoryDays.ValueInt64() != 0 ||
			!ab.PostActions.Equal(types.ListValueMust(types.StringType,
				[]attr.Value{types.StringValue("copy_local")})) {
			t.Errorf("auto_backup state = %+v", ab)
		}
		if s := stateModel(t, created); !s.DataRetention.IsNull() {
			t.Errorf("data_retention = %v, want null: not configured", s.DataRetention)
		}

		settingUpdate(t, r, *created, autoBackupConfig(map[string]any{
			"cron_expr": "0 2 * * *", "max_files": 5,
		}))
		if got := puts(); len(got) != 0 {
			t.Errorf("unchanged update wrote %v", got)
		}

		settingUpdate(t, r, *created, autoBackupConfig(map[string]any{
			"enabled": false, "timezone": "Europe/Berlin", "history_days": 7,
			"post_actions": []any{"copy_local", "copy_cloud"},
		}))
		want = map[string]map[string]any{"super_mgmt": {
			"key": "super_mgmt", "autobackup_enabled": false,
			"autobackup_timezone": "Europe/Berlin", "autobackup_days": float64(7),
			"autobackup_post_actions": []any{"copy_local", "copy_cloud"},
		}}
		if got := puts(); !reflect.DeepEqual(got, want) {
			t.Errorf("update wrote %v, want %v", got, want)
		}
	})

	t.Run("data_retention", func(t *testing.T) {
		r, puts := newSettingsFakeController(t, storedSuperMgmt())
		created := settingCreate(t, r, dataRetentionConfig(map[string]any{
			"setting_preference": "manual", "daily_scale_hours": 720,
			"per_client_stats_enabled": false,
		}))
		want := map[string]map[string]any{"super_mgmt": {
			"key": "super_mgmt", "data_retention_setting_preference": "manual",
			"data_retention_time_in_hours_for_daily_scale": float64(720),
			"time_series_per_client_stats_enabled":         false,
		}}
		if got := puts(); !reflect.DeepEqual(got, want) {
			t.Errorf("create wrote %v, want %v", got, want)
		}
		dr := dataRetentionOf(t, stateModel(t, created).DataRetention)
		if dr.SettingPreference.ValueString() != "manual" ||
			dr.FiveMinuteScaleHours.ValueInt64() != 24 ||
			dr.HourlyScaleHours.ValueInt64() != 168 ||
			dr.DailyScaleHours.ValueInt64() != 720 ||
			dr.MonthlyScaleHours.ValueInt64() != 8760 ||
			dr.OtherHours.ValueInt64() != 2160 || dr.PerClientStatsEnabled.ValueBool() {
			t.Errorf("data_retention state = %+v", dr)
		}
		if s := stateModel(t, created); !s.AutoBackup.IsNull() {
			t.Errorf("auto_backup = %v, want null: not configured", s.AutoBackup)
		}

		settingUpdate(t, r, *created, dataRetentionConfig(map[string]any{
			"five_minute_scale_hours": 48, "hourly_scale_hours": 336,
			"monthly_scale_hours": 17520, "other_hours": 720,
		}))
		want = map[string]map[string]any{"super_mgmt": {
			"key": "super_mgmt",
			"data_retention_time_in_hours_for_5minutes_scale": float64(48),
			"data_retention_time_in_hours_for_hourly_scale":   float64(336),
			"data_retention_time_in_hours_for_monthly_scale":  float64(17520),
			"data_retention_time_in_hours_for_others":         float64(720),
		}}
		if got := puts(); !reflect.DeepEqual(got, want) {
			t.Errorf("update wrote %v, want %v", got, want)
		}
	})

	// Both blocks write the same document, one after the other; neither
	// undoes the other.
	t.Run("both", func(t *testing.T) {
		r, _ := newSettingsFakeController(t, storedSuperMgmt())
		attrs := autoBackupConfig(map[string]any{"max_files": 9})
		maps.Copy(attrs, dataRetentionConfig(map[string]any{"setting_preference": "manual"}))
		state := stateModel(t, settingCreate(t, r, attrs))
		if got := autoBackupOf(t, state.AutoBackup).MaxFiles.ValueInt64(); got != 9 {
			t.Errorf("auto_backup.max_files = %d, want 9", got)
		}
		if got := dataRetentionOf(
			t,
			state.DataRetention,
		).SettingPreference.ValueString(); got != "manual" {
			t.Errorf("data_retention.setting_preference = %q, want manual", got)
		}
	})
}

// Import populates both blocks from super_mgmt, a refresh reads values changed
// on the controller, and a configuration that leaves the blocks out does not
// write the imported values back.
func TestSettingSuperMgmtImportAndRead(t *testing.T) {
	ctx := context.Background()
	fc := &fakeSettingController{docs: maps.Clone(allSettingDocuments)}
	r := &settingResource{client: newSettingFakeControllerClient(t, fc)}

	imported := importSettings(ctx, t, r, false)
	if imported.Diagnostics.HasError() {
		t.Fatalf("ImportState: %v", imported.Diagnostics)
	}
	var state settingResourceModel
	if d := imported.State.Get(ctx, &state); d.HasError() {
		t.Fatalf("reading imported state: %v", d)
	}
	if got := autoBackupOf(t, state.AutoBackup).CronExpr.ValueString(); got != "0 1 * * *" {
		t.Errorf("imported auto_backup.cron_expr = %q, want 0 1 * * *", got)
	}
	if got := dataRetentionOf(t, state.DataRetention).HourlyScaleHours.ValueInt64(); got != 168 {
		t.Errorf("imported data_retention.hourly_scale_hours = %d, want 168", got)
	}

	fc.docs["super_mgmt"] = `{"key":"super_mgmt","autobackup_enabled":false,
		"autobackup_cron_expr":"0 3 * * 0","data_retention_setting_preference":"manual",
		"data_retention_time_in_hours_for_hourly_scale":72}`
	readResp := &fwresource.ReadResponse{State: imported.State, Identity: imported.Identity}
	r.Read(
		ctx,
		fwresource.ReadRequest{State: imported.State, Identity: imported.Identity},
		readResp,
	)
	if readResp.Diagnostics.HasError() {
		t.Fatalf("Read: %v", readResp.Diagnostics)
	}
	var refreshed settingResourceModel
	if d := readResp.State.Get(ctx, &refreshed); d.HasError() {
		t.Fatal(d)
	}
	ab := autoBackupOf(t, refreshed.AutoBackup)
	if ab.Enabled.ValueBool() || ab.CronExpr.ValueString() != "0 3 * * 0" ||
		!ab.MaxFiles.IsNull() || !ab.PostActions.IsNull() {
		t.Errorf("refreshed auto_backup = %+v", ab)
	}
	dr := dataRetentionOf(t, refreshed.DataRetention)
	if dr.SettingPreference.ValueString() != "manual" || dr.HourlyScaleHours.ValueInt64() != 72 {
		t.Errorf("refreshed data_retention = %+v", dr)
	}

	// The plan differs from state in both blocks, but the configuration omits
	// them.
	plan := refreshed
	ab.Enabled = types.BoolValue(true)
	dr.HourlyScaleHours = types.Int64Value(168)
	abObj, d := types.ObjectValueFrom(ctx, autoBackupAttrTypes, ab)
	if d.HasError() {
		t.Fatal(d)
	}
	drObj, d := types.ObjectValueFrom(ctx, dataRetentionAttrTypes, dr)
	if d.HasError() {
		t.Fatal(d)
	}
	plan.AutoBackup, plan.DataRetention = abObj, drObj
	config := plan
	config.AutoBackup = types.ObjectNull(autoBackupAttrTypes)
	config.DataRetention = types.ObjectNull(dataRetentionAttrTypes)
	planned := tfsdk.Plan{Schema: readResp.State.Schema}
	if d := planned.Set(ctx, &plan); d.HasError() {
		t.Fatalf("building plan: %v", d)
	}
	configPlan := tfsdk.Plan{Schema: readResp.State.Schema}
	if d := configPlan.Set(ctx, &config); d.HasError() {
		t.Fatalf("building config: %v", d)
	}

	fc.puts = nil
	updateResp := &fwresource.UpdateResponse{State: readResp.State, Identity: readResp.Identity}
	r.Update(ctx, fwresource.UpdateRequest{
		State: readResp.State, Plan: planned, Config: tfsdk.Config(configPlan),
		Identity: readResp.Identity,
	}, updateResp)
	if updateResp.Diagnostics.HasError() {
		t.Fatalf("Update: %v", updateResp.Diagnostics)
	}
	if len(fc.puts) != 0 {
		t.Errorf("update wrote %v, want nothing: the blocks are not configured", fc.puts)
	}
}
