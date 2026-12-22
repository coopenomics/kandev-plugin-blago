package internal

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/kdlbs/kandev/pluginsdk"
)

func TestTaskLevelShiftAllocation_SplitsBetweenWorkIssuesWithoutMasterIssue(t *testing.T) {
	p, _, _, userDir := setupTestPluginWithFakeBlago(t, `exit 0`, "IN_PROGRESS")
	cur := moscowTime(2026, 12, 22, 9, 0)
	p.nowFn = func() time.Time { return cur }
	ctx := context.Background()

	issuesDir := filepath.Join(userDir, "7-proj", "components", "79-comp", "issues")
	f17 := filepath.Join(issuesDir, "5E3-17-task-time.md")
	f16 := filepath.Join(issuesDir, "5E3-16-history.md")
	f8 := filepath.Join(issuesDir, "5E3-8-master.md")
	for _, item := range []struct {
		path string
		body string
	}{
		{f17, "---\ntype: issue\nid: 5E3-17\ntitle: Учёт времени по задачам\nstatus: IN_PROGRESS\n---\n"},
		{f16, "---\ntype: issue\nid: 5E3-16\ntitle: История распределения\nstatus: DONE\n---\n"},
		{f8, "---\ntype: issue\nid: 5E3-8\ntitle: Управление производством: Конвейер разработки v1\nstatus: BACKLOG\n---\n"},
	} {
		if err := os.WriteFile(item.path, []byte(item.body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	p.issuesMu.Lock()
	p.userIssues["default-user"] = []BlagoIssue{
		{ID: "5E3-17", Title: "Учёт времени по задачам", Status: "IN_PROGRESS", ComponentID: "79", FilePath: f17},
		{ID: "5E3-16", Title: "История распределения", Status: "DONE", ComponentID: "79", FilePath: f16},
		{ID: "5E3-8", Title: "Управление производством: Конвейер разработки v1", Status: "BACKLOG", ComponentID: "79", FilePath: f8},
	}
	p.issuesMu.Unlock()

	if err := p.store.UpsertProject(ctx, Project{BlagoID: "7", Title: "Приложение Благорост"}); err != nil {
		t.Fatal(err)
	}
	if err := p.store.UpsertComponent(ctx, Component{BlagoID: "79", ProjectBlagoID: "7", Title: "Конвейер разработки v1"}); err != nil {
		t.Fatal(err)
	}
	// Legacy master_time_issue_id must be completely ignored now
	_ = p.store.UpdateComponentMasterTimeIssue(ctx, "79", "5E3-8")

	sched := DefaultMasterSchedule("default-user", "Europe/Moscow")
	if _, _, err := p.SaveMasterSchedule(ctx, "default-user", sched, false); err != nil {
		t.Fatal(err)
	}

	// 3 events on 5E3-17, 1 event on 5E3-16 -> 75% / 25%
	for i := 0; i < 3; i++ {
		p.RecordGlobalShiftTaskActivity(ctx, "79", "task-17", "5E3-17")
	}
	p.RecordGlobalShiftTaskActivity(ctx, "79", "task-16", "5E3-16")

	// 11:00 MSK (120 min elapsed): active timer must show exact Blagorost issues
	cur = moscowTime(2026, 12, 22, 11, 0)
	active, err := p.GetGlobalActiveTimer(ctx, "default-user")
	if err != nil {
		t.Fatal(err)
	}
	if len(active.Activities) != 2 {
		t.Fatalf("expected 2 issue activities, got %+v", active.Activities)
	}
	if active.Activities[0].BlagoIssueID != "5E3-17" || active.Activities[0].Minutes != 90 || active.Activities[0].BlagoIssueTitle != "Учёт времени по задачам" || active.Activities[0].BlagoIssueStatus != "IN_PROGRESS" {
		t.Fatalf("unexpected top activity: %+v", active.Activities[0])
	}
	if active.Activities[1].BlagoIssueID != "5E3-16" || active.Activities[1].Minutes != 30 || active.Activities[1].BlagoIssueStatus != "DONE" {
		t.Fatalf("unexpected second activity: %+v", active.Activities[1])
	}

	// Stop shift -> logs created directly for 5E3-17 (90m) and 5E3-16 (30m), NOT 5E3-8
	stopRes, err := p.StopGlobalShift(ctx, "default-user", "Проверка по задачам")
	if err != nil {
		t.Fatal(err)
	}
	if stopRes.TotalMinutes != 120 || len(stopRes.Allocations) != 2 {
		t.Fatalf("unexpected stop result: %+v", stopRes)
	}

	// Wait briefly for async push goroutines
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		logs, _ := p.store.ListMasterTimeLogs(ctx, "79")
		if len(logs) == 2 && logs[0].SyncedToBlago && logs[1].SyncedToBlago {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}

	logs, err := p.store.ListMasterTimeLogs(ctx, "79")
	if err != nil || len(logs) != 2 {
		t.Fatalf("expected 2 MasterTimeLogs, got %+v err=%v", logs, err)
	}
	byID := map[string]MasterTimeLog{}
	for _, l := range logs {
		byID[l.BlagoIssueID] = l
	}
	if byID["5E3-17"].Minutes != 90 || !byID["5E3-17"].SyncedToBlago {
		t.Fatalf("expected 90m synced to 5E3-17, got %+v", byID["5E3-17"])
	}
	if byID["5E3-16"].Minutes != 30 || !byID["5E3-16"].SyncedToBlago {
		t.Fatalf("expected 30m synced to 5E3-16, got %+v", byID["5E3-16"])
	}
	if _, touchedMaster := byID["5E3-8"]; touchedMaster {
		t.Fatalf("legacy master time issue 5E3-8 must never receive new allocations")
	}

	raw17, _ := os.ReadFile(f17)
	raw16, _ := os.ReadFile(f16)
	raw8, _ := os.ReadFile(f8)
	if !strings.Contains(string(raw17), "hours: 1.5") {
		t.Fatalf("expected 1.5h in 5E3-17 file, got:\n%s", string(raw17))
	}
	if !strings.Contains(string(raw16), "hours: 0.5") {
		t.Fatalf("expected 0.5h in 5E3-16 file, got:\n%s", string(raw16))
	}
	if strings.Contains(string(raw8), "fact_hours") {
		t.Fatalf("5E3-8 file must remain untouched, got:\n%s", string(raw8))
	}

	// History exposes ByIssue and day.Issues with titles and statuses
	hist, err := p.GetMasterTimeHistory(ctx, "default-user", 7, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(hist.Summary.ByIssue) != 2 || hist.Summary.ByIssue[0].BlagoIssueID != "5E3-17" || hist.Summary.ByIssue[0].Minutes != 90 {
		t.Fatalf("unexpected Summary.ByIssue: %+v", hist.Summary.ByIssue)
	}
	if len(hist.Days) != 1 || len(hist.Days[0].Issues) != 2 || hist.Days[0].Issues[1].BlagoIssueStatus != "DONE" {
		t.Fatalf("unexpected day.Issues: %+v", hist.Days)
	}
}

func TestTaskLevelShiftAllocation_RedistributesUnlinkedCardToActiveShiftIssues(t *testing.T) {
	p, _ := setupScheduleTestPlugin(t, moscowTime(2026, 12, 22, 9, 0))
	ctx := context.Background()

	_ = p.store.UpsertComponent(ctx, Component{BlagoID: "68", ProjectBlagoID: "7", Title: "Учёт времени"})
	_ = p.store.UpsertComponent(ctx, Component{BlagoID: "39", ProjectBlagoID: "7", Title: "Каталог"})
	p.issuesMu.Lock()
	p.userIssues["default-user"] = []BlagoIssue{
		{ID: "5E3-17", Title: "Задача А", Status: "IN_PROGRESS", ComponentID: "79"},
		{ID: "99D-10", Title: "Задача Б", Status: "IN_PROGRESS", ComponentID: "68"},
	}
	p.issuesMu.Unlock()

	// Case 1: unlinked card in #79 (2 events) + 5E3-17 in #79 (2 events) + 99D-10 in #68 (4 events)
	// Expected: unlinked events in #79 roll into 5E3-17 -> 5E3-17 has 4 events (50%), 99D-10 has 4 events (50%).
	// Also unlinked card in #39 (3 events, no issues in #39) -> remaining active shift issues absorb 100% of shift time.
	raw := []ShiftActivityItem{
		{ActivityKey: "task:t-unlinked-79", ComponentBlagoID: "79", TaskID: "t-unlinked-79", EventsCount: 2},
		{ActivityKey: "issue:5E3-17", ComponentBlagoID: "79", TaskID: "t-17", BlagoIssueID: "5E3-17", EventsCount: 2},
		{ActivityKey: "issue:99D-10", ComponentBlagoID: "68", TaskID: "t-10", BlagoIssueID: "99D-10", EventsCount: 4},
		{ActivityKey: "task:t-unlinked-39", ComponentBlagoID: "39", TaskID: "t-unlinked-39", EventsCount: 3},
	}
	resolved := p.resolveShiftActivities(ctx, "default-user", raw)
	if len(resolved) != 2 {
		t.Fatalf("expected 2 resolved work issues, got %+v", resolved)
	}
	allocateShiftMinutes(100, resolved)
	byIssue := map[string]ShiftActivityItem{}
	for _, r := range resolved {
		byIssue[r.BlagoIssueID] = r
	}
	if byIssue["5E3-17"].EventsCount != 4 || byIssue["5E3-17"].Minutes != 50 {
		t.Fatalf("expected 5E3-17 to absorb #79 unlinked events (4 events, 50m), got %+v", byIssue["5E3-17"])
	}
	if byIssue["99D-10"].EventsCount != 4 || byIssue["99D-10"].Minutes != 50 {
		t.Fatalf("expected 99D-10 to get 4 events and 50m, got %+v", byIssue["99D-10"])
	}
}

func TestTaskLevelShiftAllocation_AllUnlinkedSavesForManualAssignAndRetry(t *testing.T) {
	p, issueFile, _, _ := setupTestPluginWithFakeBlago(t, `exit 0`, "IN_PROGRESS")
	cur := moscowTime(2026, 12, 22, 9, 0)
	p.nowFn = func() time.Time { return cur }
	ctx := context.Background()

	_ = p.store.UpsertComponent(ctx, Component{BlagoID: "79", ProjectBlagoID: "7", Title: "Конвейер разработки v1"})
	sched := DefaultMasterSchedule("default-user", "Europe/Moscow")
	if _, _, err := p.SaveMasterSchedule(ctx, "default-user", sched, false); err != nil {
		t.Fatal(err)
	}

	// Only unlinked card activity during the entire shift
	p.RecordGlobalShiftTaskActivity(ctx, "79", "task-unlinked-only", "")

	cur = moscowTime(2026, 12, 22, 10, 0)
	stopRes, err := p.StopGlobalShift(ctx, "default-user", "Координация без задачи")
	if err != nil {
		t.Fatal(err)
	}
	if stopRes.TotalMinutes != 60 || len(stopRes.Allocations) != 1 || stopRes.Allocations[0].BlagoIssueID != "" {
		t.Fatalf("expected 1 unassigned allocation for 60m, got %+v", stopRes)
	}

	logs, err := p.store.ListMasterTimeLogs(ctx, "79")
	if err != nil || len(logs) != 1 {
		t.Fatalf("expected 1 unsynced MasterTimeLog, got %+v err=%v", logs, err)
	}
	if logs[0].BlagoIssueID != "" || logs[0].SyncedToBlago || logs[0].Minutes != 60 {
		t.Fatalf("expected unassigned unsynced 60m log, got %+v", logs[0])
	}

	// History must provide IssueOptions so user can assign the unsynced log to 5E3-13
	hist, err := p.GetMasterTimeHistory(ctx, "default-user", 7, "")
	if err != nil {
		t.Fatal(err)
	}
	if hist.Summary.UnsyncedCount != 1 || len(hist.IssueOptions) == 0 || hist.IssueOptions[0].ID != "5E3-13" {
		t.Fatalf("expected IssueOptions with 5E3-13 for unsynced log, got summary=%+v options=%+v", hist.Summary, hist.IssueOptions)
	}

	// Retry without issue_id fails cleanly
	if _, err := p.RetryMasterTimeLogSync(ctx, "default-user", logs[0].ID, ""); err == nil {
		t.Fatal("expected retry without issue_id to fail")
	}

	// Retry with issue_id="5E3-13" assigns and pushes
	body, _ := json.Marshal(map[string]any{"op": "retry_sync", "log_id": logs[0].ID, "issue_id": "5E3-13"})
	resp, err := p.HandleAction(ctx, &pluginsdk.PluginActionRequest{
		ActionKey: "blago.time.manual",
		Context:   pluginsdk.VerifiedActionContext{ActorID: "default-user"},
		Body:      body,
	})
	if err != nil || resp.Status != 200 {
		t.Fatalf("retry_sync with issue_id failed: resp=%+v err=%v", resp, err)
	}
	updated, err := p.store.GetMasterTimeLogByID(ctx, logs[0].ID)
	if err != nil || !updated.SyncedToBlago || updated.BlagoIssueID != "5E3-13" {
		t.Fatalf("expected log synced to 5E3-13, got %+v err=%v", updated, err)
	}
	raw, _ := os.ReadFile(issueFile)
	if !strings.Contains(string(raw), "hours: 1") {
		t.Fatalf("expected 1h in 5E3-13 file, got:\n%s", string(raw))
	}
}

func TestTaskLevelShiftAllocation_LateBindAndDeleteCleanup(t *testing.T) {
	p, _ := setupScheduleTestPlugin(t, moscowTime(2026, 12, 22, 9, 0))
	ctx := context.Background()

	sched := DefaultMasterSchedule("default-user", "Europe/Moscow")
	if _, _, err := p.SaveMasterSchedule(ctx, "default-user", sched, false); err != nil {
		t.Fatal(err)
	}

	// Record events on task-a before issue is linked, plus events on task-del that gets deleted
	p.RecordGlobalShiftTaskActivity(ctx, "79", "task-a", "")
	p.RecordGlobalShiftTaskActivity(ctx, "79", "task-del", "5E3-99")

	// Late bind task-a -> 5E3-13 and delete task-del
	if err := p.store.BindActiveShiftTaskActivityIssue(ctx, "task-a", "5E3-13"); err != nil {
		t.Fatal(err)
	}
	if err := p.store.DeleteActiveShiftActivityForTaskOrIssue(ctx, "task-del", "5E3-99"); err != nil {
		t.Fatal(err)
	}

	active, err := p.GetGlobalActiveTimer(ctx, "default-user")
	if err != nil {
		t.Fatal(err)
	}
	if len(active.Activities) != 1 || active.Activities[0].BlagoIssueID != "5E3-13" {
		t.Fatalf("expected only 5E3-13 after late bind and delete cleanup, got %+v", active.Activities)
	}
}

func TestPushMasterTimeSync_RetriesOnceOnContentConflict(t *testing.T) {
	// Fake blago fails the first push with CONTENT_CONFLICT, succeeds on restore, then succeeds on second push.
	marker := filepath.Join(t.TempDir(), "conflict-once")
	script := `
if [ "$1" = "push" ]; then
  if [ ! -f "` + marker + `" ]; then
    touch "` + marker + `"
    echo "CONTENT_CONFLICT: base_rev mismatch" >&2
    exit 1
  fi
fi
exit 0
`
	p, issueFile, logPath, _ := setupTestPluginWithFakeBlago(t, script, "DONE")
	ctx := context.Background()
	_ = p.store.UpsertComponent(ctx, Component{BlagoID: "79", ProjectBlagoID: "7", Title: "Конвейер разработки v1"})

	started := moscowTime(2026, 12, 22, 9, 0).Format(time.RFC3339)
	stopped := moscowTime(2026, 12, 22, 9, 45).Format(time.RFC3339)
	if _, err := p.store.CreateMasterTimeLog(ctx, MasterTimeLog{
		ID:               "mt-conflict-1",
		ComponentBlagoID: "79",
		UserID:           "default-user",
		BlagoIssueID:     "5E3-13",
		StartedAt:        started,
		StoppedAt:        stopped,
		Minutes:          45,
		Note:             "Тест конфликта",
		SyncedToBlago:    false,
	}); err != nil {
		t.Fatal(err)
	}

	res, err := p.RetryMasterTimeLogSync(ctx, "default-user", "mt-conflict-1", "")
	if err != nil || !res.SyncedToBlago {
		t.Fatalf("expected conflict retry to succeed, got res=%+v err=%v", res, err)
	}
	raw, _ := os.ReadFile(issueFile)
	if !strings.Contains(string(raw), "hours: 0.75") {
		t.Fatalf("expected exact 0.75h (not doubled) after conflict retry, got:\n%s", string(raw))
	}
	cliLog, _ := os.ReadFile(logPath)
	if !strings.Contains(string(cliLog), "restore ") {
		t.Fatalf("expected blago restore on CONTENT_CONFLICT, log:\n%s", string(cliLog))
	}
}

func TestLogManualMasterTime_RequiresWorkIssueAndComputesByIssue(t *testing.T) {
	p, _, _, _ := setupTestPluginWithFakeBlago(t, `exit 0`, "IN_PROGRESS")
	ctx := context.Background()
	_ = p.store.UpsertComponent(ctx, Component{BlagoID: "79", ProjectBlagoID: "7", Title: "Конвейер разработки v1"})
	if err := p.store.UpdateUserAccess(ctx, "default-user", []string{"7"}, []string{"79"}, ""); err != nil {
		t.Fatal(err)
	}

	if _, err := p.LogManualMasterTime(ctx, "default-user", "79", "", 30, "Без задачи"); err == nil {
		t.Fatal("expected LogManualMasterTime without issue_id to fail")
	}

	summary, err := p.LogManualMasterTime(ctx, "default-user", "79", "5E3-13", 45, "Разбор")
	if err != nil {
		t.Fatalf("LogManualMasterTime failed: %v", err)
	}
	if summary.TotalMinutes != 45 || len(summary.ByIssue) != 1 || summary.ByIssue[0].BlagoIssueID != "5E3-13" || summary.ByIssue[0].Minutes != 45 {
		t.Fatalf("unexpected MasterTimeSummary: %+v", summary)
	}
}
