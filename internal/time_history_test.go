package internal

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/kdlbs/kandev/pluginsdk"
)

func TestGetMasterTimeHistory_GroupsByMasterTimezoneAndAggregates(t *testing.T) {
	// Monday 2026-12-21 11:00 MSK
	p, now := setupScheduleTestPlugin(t, moscowTime(2026, 12, 21, 11, 0))
	ctx := context.Background()

	// Setup schedule in Europe/Moscow
	sched := DefaultMasterSchedule("default-user", "Europe/Moscow")
	sched.Enabled = false // avoid auto-starting shifts during manual test setup
	if _, err := p.store.UpsertMasterSchedule(ctx, sched); err != nil {
		t.Fatal(err)
	}

	// Setup projects & components
	if err := p.store.UpsertProject(ctx, Project{BlagoID: "7", Title: "Приложение Благорост"}); err != nil {
		t.Fatal(err)
	}
	for _, c := range []Component{
		{BlagoID: "79", ProjectBlagoID: "7", Title: "Конвейер разработки v1"},
		{BlagoID: "68", ProjectBlagoID: "7", Title: "Учёт времени"},
		{BlagoID: "39", ProjectBlagoID: "7", Title: "Каталог"},
	} {
		if err := p.store.UpsertComponent(ctx, c); err != nil {
			t.Fatal(err)
		}
	}
	_ = p.store.UpdateComponentMasterTimeIssue(ctx, "79", "5E3-8")
	_ = p.store.UpdateComponentMasterTimeIssue(ctx, "68", "99D-42")
	_ = p.store.UpdateComponentMasterTimeIssue(ctx, "39", "0C1-20")

	// Day 2026-12-19: manual log at 23:15 MSK (= 20:15 UTC on Dec 19)
	manAt := moscowTime(2026, 12, 19, 23, 15).Format(time.RFC3339)
	if _, err := p.store.CreateMasterTimeLog(ctx, MasterTimeLog{
		ID:               "mt-manual-19",
		ComponentBlagoID: "79",
		UserID:           "default-user",
		BlagoIssueID:     "5E3-8",
		StartedAt:        manAt,
		StoppedAt:        manAt,
		Minutes:          30,
		Note:             "Созвон по архитектуре",
		SyncedToBlago:    true,
	}); err != nil {
		t.Fatal(err)
	}

	// Day 2026-12-20: two finished shifts
	s1Start := moscowTime(2026, 12, 20, 10, 0).Format(time.RFC3339)
	s1Stop := moscowTime(2026, 12, 20, 10, 20).Format(time.RFC3339)
	if _, err := p.store.CreateShift(ctx, MasterShift{
		ID:        "sh-20-1",
		UserID:    "default-user",
		StartedAt: s1Start,
		Source:    "auto",
	}); err != nil {
		t.Fatal(err)
	}
	if err := p.store.FinishShift(ctx, "sh-20-1", s1Stop, 20, "Пауза смены Мастера"); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 3; i++ {
		_ = p.store.RecordShiftActivity(ctx, "sh-20-1", "79")
	}
	_ = p.store.RecordShiftActivity(ctx, "sh-20-1", "68")
	_, _ = p.store.CreateMasterTimeLog(ctx, MasterTimeLog{
		ID: "mt-20-1a", ComponentBlagoID: "79", UserID: "default-user", BlagoIssueID: "5E3-8",
		StartedAt: s1Start, StoppedAt: s1Stop, Minutes: 15, Note: "Пауза смены Мастера", SyncedToBlago: true,
	})
	_, _ = p.store.CreateMasterTimeLog(ctx, MasterTimeLog{
		ID: "mt-20-1b", ComponentBlagoID: "68", UserID: "default-user", BlagoIssueID: "99D-42",
		StartedAt: s1Start, StoppedAt: s1Stop, Minutes: 5, Note: "Пауза смены Мастера", SyncedToBlago: true,
	})

	s2Start := moscowTime(2026, 12, 20, 10, 30).Format(time.RFC3339)
	s2Stop := moscowTime(2026, 12, 20, 17, 0).Format(time.RFC3339)
	if _, err := p.store.CreateShift(ctx, MasterShift{
		ID:        "sh-20-2",
		UserID:    "default-user",
		StartedAt: s2Start,
		Source:    "auto",
	}); err != nil {
		t.Fatal(err)
	}
	if err := p.store.FinishShift(ctx, "sh-20-2", s2Stop, 390, "Автостоп по рабочему графику"); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 6; i++ {
		_ = p.store.RecordShiftActivity(ctx, "sh-20-2", "68")
	}
	for i := 0; i < 4; i++ {
		_ = p.store.RecordShiftActivity(ctx, "sh-20-2", "39")
	}
	_, _ = p.store.CreateMasterTimeLog(ctx, MasterTimeLog{
		ID: "mt-20-2a", ComponentBlagoID: "68", UserID: "default-user", BlagoIssueID: "99D-42",
		StartedAt: s2Start, StoppedAt: s2Stop, Minutes: 234, Note: "Автостоп по рабочему графику", SyncedToBlago: true,
	})
	_, _ = p.store.CreateMasterTimeLog(ctx, MasterTimeLog{
		ID: "mt-20-2b", ComponentBlagoID: "39", UserID: "default-user", BlagoIssueID: "0C1-20",
		StartedAt: s2Start, StoppedAt: s2Stop, Minutes: 156, Note: "Автостоп по рабочему графику", SyncedToBlago: false,
	})

	// Day 2026-12-21: active shift started at 09:00 MSK (120m elapsed at 11:00 MSK)
	s3Start := moscowTime(2026, 12, 21, 9, 0).Format(time.RFC3339)
	s3AutoStop := moscowTime(2026, 12, 21, 17, 0).Format(time.RFC3339)
	if _, err := p.store.CreateShift(ctx, MasterShift{
		ID:         "sh-21-active",
		UserID:     "default-user",
		StartedAt:  s3Start,
		AutoStopAt: s3AutoStop,
		Source:     "auto",
	}); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 3; i++ {
		_ = p.store.RecordShiftActivity(ctx, "sh-21-active", "79")
	}
	_ = p.store.RecordShiftActivity(ctx, "sh-21-active", "68")

	// Also create a shift for another user to verify isolation
	if _, err := p.store.CreateShift(ctx, MasterShift{
		ID:        "sh-other-user",
		UserID:    "other-user",
		StartedAt: s2Start,
		Source:    "manual",
	}); err != nil {
		t.Fatal(err)
	}
	_ = p.store.FinishShift(ctx, "sh-other-user", s2Stop, 100, "")

	_ = now
	hist, err := p.GetMasterTimeHistory(ctx, "default-user", 14, "")
	if err != nil {
		t.Fatalf("GetMasterTimeHistory failed: %v", err)
	}

	if hist.Timezone != "Europe/Moscow" {
		t.Fatalf("Timezone = %q, want Europe/Moscow", hist.Timezone)
	}
	if hist.TodayDate != "2026-12-21" {
		t.Fatalf("TodayDate = %q, want 2026-12-21", hist.TodayDate)
	}
	if len(hist.Days) != 3 {
		t.Fatalf("len(Days) = %d, want 3: %+v", len(hist.Days), hist.Days)
	}

	// Verify day ordering: 2026-12-21 -> 2026-12-20 -> 2026-12-19
	if hist.Days[0].Date != "2026-12-21" || hist.Days[1].Date != "2026-12-20" || hist.Days[2].Date != "2026-12-19" {
		t.Fatalf("unexpected day dates: %s, %s, %s", hist.Days[0].Date, hist.Days[1].Date, hist.Days[2].Date)
	}

	// Today (active shift: 120m -> 90m to #79, 30m to #68)
	today := hist.Days[0]
	if !today.HasActiveShift || today.TotalShiftMinutes != 120 || today.AllocatedMinutes != 120 || today.UnsyncedCount != 0 {
		t.Fatalf("unexpected today summary: %+v", today)
	}
	if len(today.Components) != 2 || today.Components[0].ComponentBlagoID != "79" || today.Components[0].Minutes != 90 || !today.Components[0].HasPending {
		t.Fatalf("unexpected today components: %+v", today.Components)
	}

	// Yesterday (2 shifts: 20m + 390m = 410m, 1 unsynced log of 156m)
	yest := hist.Days[1]
	if yest.TotalShiftMinutes != 410 || yest.AllocatedMinutes != 410 || yest.SyncedMinutes != 254 || yest.UnsyncedCount != 1 || yest.ShiftsCount != 2 {
		t.Fatalf("unexpected yesterday summary: %+v", yest)
	}
	if len(yest.Components) != 3 {
		t.Fatalf("expected 3 components yesterday, got %+v", yest.Components)
	}
	// Highest yesterday component is #68 (5 + 234 = 239m)
	if yest.Components[0].ComponentBlagoID != "68" || yest.Components[0].Minutes != 239 || yest.Components[0].BlagoIssueID != "99D-42" {
		t.Fatalf("unexpected top yesterday component: %+v", yest.Components[0])
	}

	// Dec 19 (manual entry)
	d19 := hist.Days[2]
	if d19.ManualCount != 1 || d19.ShiftsCount != 0 || d19.AllocatedMinutes != 30 || d19.SyncedMinutes != 30 {
		t.Fatalf("unexpected Dec 19 day: %+v", d19)
	}
	if len(d19.Entries) != 1 || d19.Entries[0].Kind != "manual" {
		t.Fatalf("expected manual entry on Dec 19, got %+v", d19.Entries)
	}

	// Overall summary check (30 + 410 + 120 = 560m total, 284m synced, 1 unsynced)
	if hist.Summary.TotalMinutes != 560 || hist.Summary.SyncedMinutes != 284 || hist.Summary.UnsyncedCount != 1 {
		t.Fatalf("unexpected overall summary: %+v", hist.Summary)
	}

	// Filter by component #68
	filtered, err := p.GetMasterTimeHistory(ctx, "default-user", 14, "68")
	if err != nil {
		t.Fatal(err)
	}
	if len(filtered.Days) != 2 {
		t.Fatalf("expected 2 days for component #68, got %d", len(filtered.Days))
	}
	if filtered.Summary.AllocatedMinutes != 269 { // 30m today + 239m yesterday
		t.Fatalf("filtered allocated = %d, want 269", filtered.Summary.AllocatedMinutes)
	}
}

func TestGetMasterTimeHistory_ShiftWithoutActivityAndDaysWindow(t *testing.T) {
	p, _ := setupScheduleTestPlugin(t, moscowTime(2026, 12, 21, 12, 0))
	ctx := context.Background()

	// Shift yesterday with 0 activity
	sYestStart := moscowTime(2026, 12, 20, 9, 0).Format(time.RFC3339)
	sYestStop := moscowTime(2026, 12, 20, 10, 0).Format(time.RFC3339)
	_, _ = p.store.CreateShift(ctx, MasterShift{ID: "sh-empty", UserID: "default-user", StartedAt: sYestStart, Source: "auto"})
	_ = p.store.FinishShift(ctx, "sh-empty", sYestStop, 60, "Автостоп по рабочему графику")

	// Old shift 20 days ago
	sOldStart := moscowTime(2026, 12, 1, 9, 0).Format(time.RFC3339)
	sOldStop := moscowTime(2026, 12, 1, 10, 0).Format(time.RFC3339)
	_, _ = p.store.CreateShift(ctx, MasterShift{ID: "sh-old", UserID: "default-user", StartedAt: sOldStart, Source: "manual"})
	_ = p.store.FinishShift(ctx, "sh-old", sOldStop, 60, "")

	h7, err := p.GetMasterTimeHistory(ctx, "default-user", 7, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(h7.Days) != 1 || h7.Days[0].Date != "2026-12-20" {
		t.Fatalf("days=7 should return only Dec 20, got %+v", h7.Days)
	}
	if h7.Days[0].TotalShiftMinutes != 60 || h7.Days[0].AllocatedMinutes != 0 || h7.Days[0].UnsyncedCount != 0 {
		t.Fatalf("unexpected empty-activity day: %+v", h7.Days[0])
	}

	hAll, err := p.GetMasterTimeHistory(ctx, "default-user", 0, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(hAll.Days) != 2 {
		t.Fatalf("days=0 should return both days, got %d", len(hAll.Days))
	}
}

func TestRetryMasterTimeLogSync_PushesAndIsIdempotent(t *testing.T) {
	p, issueFile, _, _ := setupTestPluginWithFakeBlago(t, `exit 0`, "IN_PROGRESS")
	ctx := context.Background()

	if err := p.store.UpsertComponent(ctx, Component{
		BlagoID:        "79",
		ProjectBlagoID: "7",
		Title:          "Конвейер разработки v1",
	}); err != nil {
		t.Fatal(err)
	}
	_ = p.store.UpdateComponentMasterTimeIssue(ctx, "79", "5E3-13")

	started := moscowTime(2026, 12, 20, 9, 0).Format(time.RFC3339)
	stopped := moscowTime(2026, 12, 20, 9, 45).Format(time.RFC3339)
	_, err := p.store.CreateMasterTimeLog(ctx, MasterTimeLog{
		ID:               "mt-retry-1",
		ComponentBlagoID: "79",
		UserID:           "default-user",
		BlagoIssueID:     "5E3-13",
		StartedAt:        started,
		StoppedAt:        stopped,
		Minutes:          45,
		Note:             "Автостоп по рабочему графику",
		SyncedToBlago:    false,
	})
	if err != nil {
		t.Fatal(err)
	}

	// Retry via fallback op="retry_sync"
	body, _ := json.Marshal(map[string]any{"op": "retry_sync", "log_id": "mt-retry-1"})
	resp, err := p.HandleAction(ctx, &pluginsdk.PluginActionRequest{
		ActionKey: "blago.time.manual",
		Context:   pluginsdk.VerifiedActionContext{ActorID: "default-user"},
		Body:      body,
	})
	if err != nil || resp.Status != 200 {
		t.Fatalf("retry_sync action failed: resp=%+v err=%v", resp, err)
	}

	updated, err := p.store.GetMasterTimeLogByID(ctx, "mt-retry-1")
	if err != nil || !updated.SyncedToBlago {
		t.Fatalf("expected SyncedToBlago=true after retry, got %+v err=%v", updated, err)
	}
	raw1, err := os.ReadFile(issueFile)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw1), "hours: 0.75") {
		t.Fatalf("expected fact_hours 0.75 in issue file, got:\n%s", string(raw1))
	}

	// Second retry must be a no-op (no double counting!)
	if _, err := p.RetryMasterTimeLogSync(ctx, "default-user", "mt-retry-1", ""); err != nil {
		t.Fatalf("idempotent second retry failed: %v", err)
	}
	raw2, err := os.ReadFile(issueFile)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw2), "hours: 0.75") {
		t.Fatalf("expected fact_hours to stay 0.75 on idempotent retry, got:\n%s", string(raw2))
	}
}

func TestHandleAction_TimeHistoryDirectAndFallback(t *testing.T) {
	p, _ := setupScheduleTestPlugin(t, moscowTime(2026, 12, 21, 10, 0))
	ctx := context.Background()

	// Direct action blago.time.history
	body1, _ := json.Marshal(map[string]any{"days": 7})
	resp1, err := p.HandleAction(ctx, &pluginsdk.PluginActionRequest{
		ActionKey: "blago.time.history",
		Context:   pluginsdk.VerifiedActionContext{ActorID: "default-user"},
		Body:      body1,
	})
	if err != nil || resp1.Status != 200 {
		t.Fatalf("blago.time.history failed: resp=%+v err=%v", resp1, err)
	}
	var out1 MasterTimeHistory
	if err := json.Unmarshal(resp1.Body, &out1); err != nil {
		t.Fatalf("unmarshal history failed: %v", err)
	}
	if out1.DaysLimit != 7 || out1.TodayDate != "2026-12-21" {
		t.Fatalf("unexpected direct history response: %+v", out1)
	}

	// Fallback via blago.time.manual with op="history"
	body2, _ := json.Marshal(map[string]any{"op": "history", "days": 14})
	resp2, err := p.HandleAction(ctx, &pluginsdk.PluginActionRequest{
		ActionKey: "blago.time.manual",
		Context:   pluginsdk.VerifiedActionContext{ActorID: "default-user"},
		Body:      body2,
	})
	if err != nil || resp2.Status != 200 {
		t.Fatalf("history via manual op failed: resp=%+v err=%v", resp2, err)
	}
	var out2 MasterTimeHistory
	if err := json.Unmarshal(resp2.Body, &out2); err != nil {
		t.Fatalf("unmarshal fallback history failed: %v", err)
	}
	if out2.DaysLimit != 14 {
		t.Fatalf("expected DaysLimit=14, got %+v", out2)
	}
}
