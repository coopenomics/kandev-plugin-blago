package internal

import (
	"context"
	"database/sql"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/kdlbs/kandev/pluginsdk"
	_ "modernc.org/sqlite"
)

func setupScheduleTestPlugin(t *testing.T, startNow time.Time) (*BlagoPlugin, *time.Time) {
	t.Helper()
	p, _, _, _ := setupTestPluginWithFakeBlago(t, `exit 0`, "IN_PROGRESS")
	cur := startNow.UTC()
	p.nowFn = func() time.Time { return cur }
	if err := p.store.UpsertComponent(context.Background(), Component{
		BlagoID:        "79",
		ProjectBlagoID: "7",
		Title:          "Конвейер разработки v1",
	}); err != nil {
		t.Fatal(err)
	}
	return p, &cur
}

func moscowTime(year int, month time.Month, day, hour, min int) time.Time {
	loc, err := time.LoadLocation("Europe/Moscow")
	if err != nil {
		panic(err)
	}
	return time.Date(year, month, day, hour, min, 0, 0, loc).UTC()
}

func TestValidateAndNormalizeSchedule(t *testing.T) {
	// Valid default schedule
	def := DefaultMasterSchedule("u1", "Europe/Moscow")
	got, err := ValidateAndNormalizeSchedule(def)
	if err != nil {
		t.Fatalf("expected valid default schedule, got error: %v", err)
	}
	if got.Timezone != "Europe/Moscow" || got.MaxDailyMinutes != 480 || !got.Days["mon"].Enabled {
		t.Fatalf("unexpected normalized schedule: %+v", got)
	}

	// End <= Start rejected
	badEnd := DefaultMasterSchedule("u1", "Europe/Moscow")
	badEnd.Days["mon"] = MasterScheduleDay{Enabled: true, Start: "18:00", End: "09:00"}
	if _, err := ValidateAndNormalizeSchedule(badEnd); err == nil {
		t.Fatal("expected error when end <= start")
	}

	// Invalid timezone rejected
	badTZ := DefaultMasterSchedule("u1", "Mars/Phobos")
	badTZ.Timezone = "Mars/Phobos"
	if _, err := ValidateAndNormalizeSchedule(badTZ); err == nil {
		t.Fatal("expected error for unknown timezone")
	}

	// Enabled auto-mode with zero enabled days rejected
	noDays := MasterSchedule{
		UserID:          "u1",
		Enabled:         true,
		Timezone:        "Europe/Moscow",
		MaxDailyMinutes: 480,
		Days:            map[string]MasterScheduleDay{},
	}
	if _, err := ValidateAndNormalizeSchedule(noDays); err == nil {
		t.Fatal("expected error for auto-mode with no enabled days")
	}

	// Out-of-range max_daily_minutes rejected
	badMax := DefaultMasterSchedule("u1", "Europe/Moscow")
	badMax.MaxDailyMinutes = 2000
	if _, err := ValidateAndNormalizeSchedule(badMax); err == nil {
		t.Fatal("expected error for max_daily_minutes > 1440")
	}
}

func TestStartGlobalShift_RequiresConfiguredSchedule(t *testing.T) {
	// Monday 2026-12-21 10:00 MSK
	p, _ := setupScheduleTestPlugin(t, moscowTime(2026, 12, 21, 10, 0))
	ctx := context.Background()

	if _, err := p.StartGlobalShift(ctx, "default-user"); err == nil {
		t.Fatal("expected StartGlobalShift to fail before schedule is configured")
	}
}

func TestAutoStartAndExactAutoStopEvenWhenLate(t *testing.T) {
	// Monday 2026-12-21 08:55 MSK (before 09:00 window)
	p, now := setupScheduleTestPlugin(t, moscowTime(2026, 12, 21, 8, 55))
	ctx := context.Background()

	sched := DefaultMasterSchedule("default-user", "Europe/Moscow")
	sched.MaxDailyMinutes = 0 // limited only by 09:00–18:00 window (540m)
	_, timer, err := p.SaveMasterSchedule(ctx, "default-user", sched, false)
	if err != nil {
		t.Fatalf("SaveMasterSchedule failed: %v", err)
	}
	if timer.ActiveShift != nil {
		t.Fatalf("expected no active shift before 09:00, got %+v", timer.ActiveShift)
	}

	// 09:00 MSK -> auto-start!
	*now = moscowTime(2026, 12, 21, 9, 0)
	p.ReconcileAllSchedules(ctx)

	sh, err := p.store.GetActiveShift(ctx, "default-user")
	if err != nil || sh == nil {
		t.Fatalf("expected shift to auto-start at 09:00 MSK, got sh=%+v err=%v", sh, err)
	}
	if sh.Source != "auto" {
		t.Fatalf("shift.Source = %q, want auto", sh.Source)
	}
	wantStop := moscowTime(2026, 12, 21, 18, 0).Format(time.RFC3339)
	if sh.AutoStopAt != wantStop {
		t.Fatalf("shift.AutoStopAt = %q, want %q", sh.AutoStopAt, wantStop)
	}

	// Record component activity during the shift
	p.RecordGlobalShiftActivity(ctx, "79")

	// Simulate server being offline overnight until Tuesday 08:30 MSK!
	// Auto-stop MUST close the shift at exact 18:00 MSK (540 min), NOT 23.5 hours!
	*now = moscowTime(2026, 12, 22, 8, 30)
	p.ReconcileAllSchedules(ctx)

	if active, _ := p.store.GetActiveShift(ctx, "default-user"); active != nil {
		t.Fatalf("expected expired shift to be stopped, still active: %+v", active)
	}

	// Verify exact 540 minutes were recorded on Monday (NOT 1410 min)
	loc, _ := time.LoadLocation("Europe/Moscow")
	monMins := p.workedTodayMinutesLocked(ctx, "default-user", loc, moscowTime(2026, 12, 21, 12, 0))
	if monMins != 540 {
		t.Fatalf("Monday worked minutes = %d, want exact 540", monMins)
	}
	logs, err := p.store.ListMasterTimeLogs(ctx, "79")
	if err != nil || len(logs) != 1 || logs[0].Minutes != 540 {
		t.Fatalf("expected 1 MasterTimeLog with 540 minutes, got %+v (err=%v)", logs, err)
	}
}

func TestDailyLimitCapsShiftBeforeWindowEnd(t *testing.T) {
	// Monday 2026-12-21 09:00 MSK; window 09:00–18:00 (9h), daily limit 8h (480m)
	p, now := setupScheduleTestPlugin(t, moscowTime(2026, 12, 21, 9, 0))
	ctx := context.Background()

	sched := DefaultMasterSchedule("default-user", "Europe/Moscow")
	sched.MaxDailyMinutes = 480
	_, timer, err := p.SaveMasterSchedule(ctx, "default-user", sched, false)
	if err != nil {
		t.Fatalf("SaveMasterSchedule failed: %v", err)
	}
	if timer.ActiveShift == nil {
		t.Fatal("expected shift to auto-start immediately inside 09:00–18:00")
	}
	wantStop := moscowTime(2026, 12, 21, 17, 0).Format(time.RFC3339)
	if timer.ActiveShift.AutoStopAt != wantStop {
		t.Fatalf("AutoStopAt = %q, want %q (09:00 + 8h limit)", timer.ActiveShift.AutoStopAt, wantStop)
	}

	// Advance to 17:05 MSK -> shift auto-stops at 17:00 and does NOT restart at 17:05 (limit reached)
	*now = moscowTime(2026, 12, 21, 17, 5)
	p.ReconcileAllSchedules(ctx)

	timer2, err := p.GetGlobalActiveTimer(ctx, "default-user")
	if err != nil {
		t.Fatal(err)
	}
	if timer2.ActiveShift != nil {
		t.Fatalf("expected no restart after daily limit reached, got %+v", timer2.ActiveShift)
	}
	if !timer2.DailyLimitReached || timer2.WorkedTodayMinutes != 480 {
		t.Fatalf("expected DailyLimitReached=true WorkedTodayMinutes=480, got %+v", timer2)
	}

	// Manual start should also be rejected once daily limit is reached
	if _, err := p.StartGlobalShift(ctx, "default-user"); err == nil {
		t.Fatal("expected StartGlobalShift to fail when daily limit is reached")
	}
}

func TestPausePreventsRestartTodayAndAutoResumesNextWorkday(t *testing.T) {
	// Monday 2026-12-21 09:00 MSK
	p, now := setupScheduleTestPlugin(t, moscowTime(2026, 12, 21, 9, 0))
	ctx := context.Background()

	sched := DefaultMasterSchedule("default-user", "Europe/Moscow")
	sched.MaxDailyMinutes = 480
	if _, _, err := p.SaveMasterSchedule(ctx, "default-user", sched, false); err != nil {
		t.Fatal(err)
	}
	p.RecordGlobalShiftActivity(ctx, "79")

	// At 11:00 MSK (120m worked), user clicks Pause
	*now = moscowTime(2026, 12, 21, 11, 0)
	pauseRes, err := p.PauseGlobalShift(ctx, "default-user", "today", "")
	if err != nil {
		t.Fatalf("PauseGlobalShift failed: %v", err)
	}
	if pauseRes.StopResult == nil || pauseRes.StopResult.TotalMinutes != 120 {
		t.Fatalf("expected 120m stop result on pause, got %+v", pauseRes.StopResult)
	}
	if !pauseRes.Timer.IsPaused || pauseRes.Timer.ActiveShift != nil {
		t.Fatalf("expected timer paused with no active shift, got %+v", pauseRes.Timer)
	}

	// At 13:00 MSK, scheduler ticks: must STAY paused (not auto-restart!)
	*now = moscowTime(2026, 12, 21, 13, 0)
	p.ReconcileAllSchedules(ctx)
	if sh, _ := p.store.GetActiveShift(ctx, "default-user"); sh != nil {
		t.Fatalf("shift should remain paused at 13:00 MSK, got %+v", sh)
	}

	// User manually resumes at 14:00 MSK -> remaining daily budget is 480 - 120 = 360m (until 20:00),
	// capped by window end 18:00 MSK!
	*now = moscowTime(2026, 12, 21, 14, 0)
	resumed, err := p.ResumeGlobalShift(ctx, "default-user", true)
	if err != nil {
		t.Fatalf("ResumeGlobalShift failed: %v", err)
	}
	if resumed.ActiveShift == nil || resumed.IsPaused {
		t.Fatalf("expected active unpaused shift after resume, got %+v", resumed)
	}
	wantStop := moscowTime(2026, 12, 21, 18, 0).Format(time.RFC3339)
	if resumed.ActiveShift.AutoStopAt != wantStop {
		t.Fatalf("resumed AutoStopAt = %q, want %q", resumed.ActiveShift.AutoStopAt, wantStop)
	}

	// Pause again at 15:00 MSK and leave it paused for rest of Monday
	*now = moscowTime(2026, 12, 21, 15, 0)
	if _, err := p.PauseGlobalShift(ctx, "default-user", "today", ""); err != nil {
		t.Fatal(err)
	}

	// Tuesday 2026-12-22 09:00 MSK -> pause expired at Monday 18:00, MUST auto-start Tuesday shift!
	*now = moscowTime(2026, 12, 22, 9, 0)
	p.ReconcileAllSchedules(ctx)
	tueShift, _ := p.store.GetActiveShift(ctx, "default-user")
	if tueShift == nil {
		t.Fatal("expected Tuesday shift to auto-start at 09:00 MSK after Monday pause expired")
	}
}

func TestStopGlobalShiftInsideWindowPausesAutoRestart(t *testing.T) {
	// Monday 2026-12-21 10:00 MSK
	p, now := setupScheduleTestPlugin(t, moscowTime(2026, 12, 21, 10, 0))
	ctx := context.Background()

	sched := DefaultMasterSchedule("default-user", "Europe/Moscow")
	if _, _, err := p.SaveMasterSchedule(ctx, "default-user", sched, false); err != nil {
		t.Fatal(err)
	}

	*now = moscowTime(2026, 12, 21, 12, 0)
	if _, err := p.StopGlobalShift(ctx, "default-user", "Выхожу раньше"); err != nil {
		t.Fatal(err)
	}

	// 30 seconds later, reconciler must NOT restart the shift
	*now = moscowTime(2026, 12, 21, 12, 1)
	p.ReconcileAllSchedules(ctx)
	if sh, _ := p.store.GetActiveShift(ctx, "default-user"); sh != nil {
		t.Fatalf("StopGlobalShift inside window should pause auto-restart, got active shift %+v", sh)
	}
}

func TestOpenStore_MigratesLegacyMasterShiftsTable(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "blago.db")
	rawDB, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	_, err = rawDB.Exec(`
		CREATE TABLE master_shifts (
			id TEXT PRIMARY KEY,
			user_id TEXT NOT NULL,
			started_at TEXT NOT NULL,
			stopped_at TEXT NOT NULL DEFAULT '',
			total_minutes INTEGER NOT NULL DEFAULT 0,
			note TEXT NOT NULL DEFAULT ''
		);
		INSERT INTO master_shifts (id, user_id, started_at, stopped_at, total_minutes, note)
		VALUES ('sh-legacy', 'u1', '2026-12-19T09:00:00Z', '', 0, '');
	`)
	if err != nil {
		t.Fatal(err)
	}
	_ = rawDB.Close()

	store, err := OpenStore(dir)
	if err != nil {
		t.Fatalf("OpenStore on legacy DB failed: %v", err)
	}
	defer store.Close()

	sh, err := store.GetActiveShift(context.Background(), "u1")
	if err != nil || sh == nil || sh.ID != "sh-legacy" {
		t.Fatalf("expected legacy shift to load cleanly after migration, got sh=%+v err=%v", sh, err)
	}
	if !strings.EqualFold(sh.Source, "manual") {
		t.Fatalf("legacy shift Source = %q, want manual", sh.Source)
	}
}

func TestHandleAction_TimeScheduleFallbackViaManualOp(t *testing.T) {
	p, _ := setupScheduleTestPlugin(t, moscowTime(2026, 12, 21, 10, 0))
	ctx := context.Background()

	// Save schedule via blago.time.manual fallback op="schedule_set"
	setBody, _ := json.Marshal(map[string]any{
		"op":                "schedule_set",
		"enabled":           true,
		"timezone":          "Europe/Moscow",
		"max_daily_minutes": 480,
		"days":              DefaultMasterSchedule("default-user", "Europe/Moscow").Days,
	})
	resp, err := p.HandleAction(ctx, &pluginsdk.PluginActionRequest{
		ActionKey: "blago.time.manual",
		Context:   pluginsdk.VerifiedActionContext{ActorID: "default-user"},
		Body:      setBody,
	})
	if err != nil || resp.Status != 200 {
		t.Fatalf("schedule_set via manual op failed: resp=%+v err=%v", resp, err)
	}

	// Pause via blago.time.manual fallback op="pause"
	pauseBody, _ := json.Marshal(map[string]any{"op": "pause", "mode": "today"})
	resp, err = p.HandleAction(ctx, &pluginsdk.PluginActionRequest{
		ActionKey: "blago.time.manual",
		Context:   pluginsdk.VerifiedActionContext{ActorID: "default-user"},
		Body:      pauseBody,
	})
	if err != nil || resp.Status != 200 {
		t.Fatalf("pause via manual op failed: resp=%+v err=%v", resp, err)
	}

	// Resume via dedicated blago.time.resume action
	resumeBody, _ := json.Marshal(map[string]any{"start_now": true})
	resp, err = p.HandleAction(ctx, &pluginsdk.PluginActionRequest{
		ActionKey: "blago.time.resume",
		Context:   pluginsdk.VerifiedActionContext{ActorID: "default-user"},
		Body:      resumeBody,
	})
	if err != nil || resp.Status != 200 {
		t.Fatalf("blago.time.resume failed: resp=%+v err=%v", resp, err)
	}
}

func TestPauseGlobalShift_CapsOvertimeAtAutoStopAt(t *testing.T) {
	// Monday 2026-12-21 09:00 MSK; window 09:00-18:00, daily limit 8h (auto_stop_at = 17:00)
	p, now := setupScheduleTestPlugin(t, moscowTime(2026, 12, 21, 9, 0))
	ctx := context.Background()

	sched := DefaultMasterSchedule("default-user", "Europe/Moscow")
	sched.MaxDailyMinutes = 480
	if _, _, err := p.SaveMasterSchedule(ctx, "default-user", sched, false); err != nil {
		t.Fatal(err)
	}
	p.RecordGlobalShiftActivity(ctx, "79")

	// Simulate server waking up Tuesday 08:30 MSK and user clicking Pause before the 30s ticker ran
	*now = moscowTime(2026, 12, 22, 8, 30)
	pauseRes, err := p.PauseGlobalShift(ctx, "default-user", "today", "")
	if err != nil {
		t.Fatalf("PauseGlobalShift failed: %v", err)
	}
	if pauseRes.StopResult == nil || pauseRes.StopResult.TotalMinutes != 480 {
		t.Fatalf("expected overtime capped at 480m, got %+v", pauseRes.StopResult)
	}
	wantStop := moscowTime(2026, 12, 21, 17, 0).Format(time.RFC3339)
	if pauseRes.StopResult.Shift.StoppedAt != wantStop {
		t.Fatalf("Shift.StoppedAt = %q, want %q", pauseRes.StopResult.Shift.StoppedAt, wantStop)
	}
	// Stopping yesterday's stale shift before Tuesday's window must NOT pause Tuesday
	if pauseRes.Timer.IsPaused {
		t.Fatalf("expected Tuesday not to be paused after closing stale Monday shift, got %+v", pauseRes.Timer)
	}
	// Tuesday 09:00 MSK -> auto-starts normally
	*now = moscowTime(2026, 12, 22, 9, 0)
	p.ReconcileAllSchedules(ctx)
	if sh, _ := p.store.GetActiveShift(ctx, "default-user"); sh == nil {
		t.Fatal("expected Tuesday shift to auto-start at 09:00 MSK")
	}
}

func TestPauseGlobalShift_ManualModeDoesNotStickPaused(t *testing.T) {
	// Monday 2026-12-21 10:00 MSK
	p, now := setupScheduleTestPlugin(t, moscowTime(2026, 12, 21, 10, 0))
	ctx := context.Background()

	sched := DefaultMasterSchedule("default-user", "Europe/Moscow")
	sched.Enabled = false
	sched.MaxDailyMinutes = 480
	if _, _, err := p.SaveMasterSchedule(ctx, "default-user", sched, false); err != nil {
		t.Fatal(err)
	}
	if _, err := p.StartGlobalShift(ctx, "default-user"); err != nil {
		t.Fatalf("StartGlobalShift failed: %v", err)
	}

	*now = moscowTime(2026, 12, 21, 11, 0)
	pauseRes, err := p.PauseGlobalShift(ctx, "default-user", "today", "")
	if err != nil {
		t.Fatalf("PauseGlobalShift in manual mode failed: %v", err)
	}
	if pauseRes.Timer.IsPaused {
		t.Fatalf("manual mode must not become paused after stopping shift, got %+v", pauseRes.Timer)
	}
	if pauseRes.Timer.Schedule != nil && pauseRes.Timer.Schedule.PausedUntil != "" {
		t.Fatalf("expected empty PausedUntil in manual mode, got %q", pauseRes.Timer.Schedule.PausedUntil)
	}
}

func TestDailyLimitAutoStop_RecordsLimitNoteAndExactLogStoppedAt(t *testing.T) {
	// Monday 2026-12-21 09:00 MSK; window 09:00-18:00, limit 8h -> auto-stop at 17:00
	p, now := setupScheduleTestPlugin(t, moscowTime(2026, 12, 21, 9, 0))
	ctx := context.Background()

	sched := DefaultMasterSchedule("default-user", "Europe/Moscow")
	sched.MaxDailyMinutes = 480
	if _, _, err := p.SaveMasterSchedule(ctx, "default-user", sched, false); err != nil {
		t.Fatal(err)
	}
	p.RecordGlobalShiftActivity(ctx, "79")

	// Server offline until Tuesday 08:30 MSK
	*now = moscowTime(2026, 12, 22, 8, 30)
	p.ReconcileAllSchedules(ctx)

	logs, err := p.store.ListMasterTimeLogs(ctx, "79")
	if err != nil || len(logs) != 1 {
		t.Fatalf("expected 1 MasterTimeLog, got %+v (err=%v)", logs, err)
	}
	if logs[0].Note != "Автостоп по дневному лимиту" {
		t.Fatalf("MasterTimeLog.Note = %q, want %q", logs[0].Note, "Автостоп по дневному лимиту")
	}
	wantStop := moscowTime(2026, 12, 21, 17, 0).Format(time.RFC3339)
	if logs[0].StoppedAt != wantStop {
		t.Fatalf("MasterTimeLog.StoppedAt = %q, want %q", logs[0].StoppedAt, wantStop)
	}
}
