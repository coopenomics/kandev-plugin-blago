package internal

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/kdlbs/kandev/pluginsdk"
)

func TestNormalizeBlagoIssueStatus(t *testing.T) {
	cases := map[string]string{
		"backlog":     "BACKLOG",
		"TODO":        "TODO",
		"pending":     "TODO",
		"in_progress": "IN_PROGRESS",
		"running":     "IN_PROGRESS",
		"review":      "ON_REVIEW",
		"IN_REVIEW":   "ON_REVIEW",
		"on_review":   "ON_REVIEW",
		"completed":   "DONE",
		"DONE":        "DONE",
		"cancelled":   "CANCELED",
		"CANCELED":    "CANCELED",
		"failed":      "",
		"unknown":     "",
	}
	for in, want := range cases {
		if got := normalizeBlagoIssueStatus(in); got != want {
			t.Errorf("normalizeBlagoIssueStatus(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestMapKandevTransitionToBlago(t *testing.T) {
	tests := []struct {
		name      string
		eventType string
		state     string
		stepName  string
		want      string
	}{
		// Development workflow
		{"dev done state", "task.state_changed", "COMPLETED", "Done", "DONE"},
		{"dev done step even if failed", "task.moved", "FAILED", "Done", "DONE"},
		{"dev review step", "task.moved", "TODO", "Review", "ON_REVIEW"},
		{"dev in progress", "task.moved", "IN_PROGRESS", "In Progress", "IN_PROGRESS"},
		{"dev backlog", "task.moved", "TODO", "Backlog", "BACKLOG"},

		// Full release & Fast dev workflows
		{"fast dev gotovo", "task.moved", "COMPLETED", "Готово", "DONE"},
		{"fast dev gotovo without state", "task.moved", "", "Готово", "DONE"},
		{"fast dev audit", "task.moved", "TODO", "Аудит", "ON_REVIEW"},
		{"full release approval", "task.moved", "TODO", "Одобрение", "ON_REVIEW"},
		{"fast dev active step on turn", "task.state_changed", "REVIEW", "Дев (PR + CI)", "ON_REVIEW"},
		{"fast dev reopen from done to dev", "task.moved", "TODO", "Дев (PR + CI)", "IN_PROGRESS"},
		{"fast dev move to prod", "task.moved", "TODO", "Прод", "IN_PROGRESS"},
		{"full release move to prd", "task.moved", "TODO", "PRD", "IN_PROGRESS"},
		{"canceled state", "task.state_changed", "CANCELLED", "Дев (PR + CI)", "CANCELED"},
		{"failed state without done step is noop", "task.state_changed", "FAILED", "Дев (PR + CI)", ""},

		// OpenSpec workflow ("По спецификации (OpenSpec → Прод)")
		{"openspec backlog", "task.moved", "TODO", "Backlog", "BACKLOG"},
		{"openspec spec", "task.moved", "TODO", "Спецификация", "IN_PROGRESS"},
		{"openspec dev", "task.moved", "TODO", "Дев (PR + CI)", "IN_PROGRESS"},
		{"openspec audit", "task.moved", "TODO", "Аудит", "ON_REVIEW"},
		{"double audit 1", "task.moved", "TODO", "Аудит 1", "ON_REVIEW"},
		{"double audit 2", "task.moved", "TODO", "Аудит 2", "ON_REVIEW"},
		{"openspec testnet", "task.moved", "TODO", "Тестнет", "IN_PROGRESS"},
		{"openspec prod", "task.moved", "TODO", "Прод", "IN_PROGRESS"},
		{"openspec done", "task.moved", "COMPLETED", "Готово", "DONE"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := mapKandevTransitionToBlago(tc.eventType, tc.state, tc.stepName); got != tc.want {
				t.Fatalf("mapKandevTransitionToBlago(%q, %q, %q) = %q, want %q",
					tc.eventType, tc.state, tc.stepName, got, tc.want)
			}
		})
	}
}

func TestSelectDefaultWorkflow(t *testing.T) {
	allWfs := []pluginsdk.Workflow{
		{ID: "wf-dev", Name: "Development"},
		{ID: "wf-full", Name: "Полный релиз (BMAD → Прод)"},
		{ID: "wf-sub", Name: "Подзадача релиза (Авто-аудит)"},
	}
	if got := selectDefaultWorkflow(allWfs, true); got == nil || got.ID != "wf-sub" {
		t.Fatalf("preferSubtask=true with release subtask wf = %+v, want wf-sub", got)
	}
	if got := selectDefaultWorkflow(allWfs, false); got == nil || got.ID != "wf-full" {
		t.Fatalf("preferSubtask=false = %+v, want wf-full", got)
	}

	noSubWfs := []pluginsdk.Workflow{
		{ID: "wf-full", Name: "Полный релиз (BMAD → Прод)"},
		{ID: "wf-dev", Name: "Development"},
	}
	if got := selectDefaultWorkflow(noSubWfs, true); got == nil || got.ID != "wf-dev" {
		t.Fatalf("preferSubtask=true fallback = %+v, want wf-dev", got)
	}
}

func TestReplaceFrontmatterStatusDoesNotTouchBody(t *testing.T) {
	raw := "---\ntype: issue\nid: 5E3-13\nstatus: IN_PROGRESS\n---\n\nОписание:\nstatus: should_stay_untouched\n"
	got := replaceFrontmatterStatus(raw, "DONE")
	if !strings.Contains(got, "\nstatus: DONE\n---") {
		t.Fatalf("frontmatter status was not updated:\n%s", got)
	}
	if !strings.Contains(got, "\nstatus: should_stay_untouched\n") {
		t.Fatalf("body status line was corrupted:\n%s", got)
	}
}

func TestFindIssueFileExactPrefix(t *testing.T) {
	dir := t.TempDir()
	issuesDir := filepath.Join(dir, "7-proj", "components", "79-comp", "issues")
	if err := os.MkdirAll(issuesDir, 0o755); err != nil {
		t.Fatal(err)
	}
	f10 := filepath.Join(issuesDir, "5E3-10-other.md")
	if err := os.WriteFile(f10, []byte("---\nid: 5E3-10\nstatus: TODO\n---\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if found := findIssueFile(dir, "5E3-1"); found != "" {
		t.Fatalf("findIssueFile(5E3-1) matched %q, want empty", found)
	}
	if found := findIssueFile(dir, "5E3-10"); found != f10 {
		t.Fatalf("findIssueFile(5E3-10) = %q, want %q", found, f10)
	}
}

func setupTestPluginWithFakeBlago(t *testing.T, blagoScript string, initialStatus string) (*BlagoPlugin, string, string, string) {
	t.Helper()
	root := t.TempDir()
	dataDir := filepath.Join(root, "data")
	userDir := filepath.Join(dataDir, "blago-users", "default-user")
	issuesDir := filepath.Join(userDir, "7-proj", "components", "79-comp", "issues")
	if err := os.MkdirAll(issuesDir, 0o755); err != nil {
		t.Fatal(err)
	}
	issuePath := filepath.Join(issuesDir, "5E3-13-auto-close.md")
	content := "---\ntype: issue\nid: 5E3-13\ntitle: Тест\nstatus: " + initialStatus + "\n---\n\nТело задачи\n"
	if err := os.WriteFile(issuePath, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	logPath := filepath.Join(root, "blago.log")
	binPath := filepath.Join(root, "fake-blago.sh")
	script := "#!/bin/sh\nset -eu\necho \"$*\" >> \"" + logPath + "\"\n" + blagoScript + "\n"
	if err := os.WriteFile(binPath, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}

	store, err := OpenStore(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })

	_, err = store.UpsertUserAccount(context.Background(), UserAccount{
		UserID:        "default-user",
		BlagoUsername: "ant",
		BlagoCoopname: "voskhod",
		BlagoEnv:      "production",
		BlagoDir:      userDir,
		SessionStatus: "active",
	})
	if err != nil {
		t.Fatal(err)
	}

	p := &BlagoPlugin{
		dataDir:          dataDir,
		blagoBin:         binPath,
		store:            store,
		transports:       make(map[string]*CLITransport),
		pendingLogins:    make(map[string]*pendingPTYLogin),
		syncing:          make(map[string]bool),
		userIssues:       map[string][]BlagoIssue{"default-user": {{ID: "5E3-13", Status: initialStatus, ComponentID: "79", FilePath: issuePath}}},
		autoTitling:      make(map[string]bool),
		statusSyncRecent: make(map[string]statusSyncRecord),
		syncingLogs:      make(map[string]bool),
		stopBg:           make(chan struct{}),
	}
	t.Cleanup(func() { p.Close() })
	return p, issuePath, logPath, userDir
}

func TestUpdateIssueStatusInBlago_MasterDone(t *testing.T) {
	p, issuePath, logPath, _ := setupTestPluginWithFakeBlago(t, `exit 0`, "IN_PROGRESS")

	res, err := p.UpdateIssueStatusInBlagoWithResult(context.Background(), "default-user", "5E3-13", "DONE", IssueStatusUpdateOptions{
		AllowDoneFallback:    true,
		IgnoreForbiddenError: true,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.AppliedStatus != "DONE" || res.FellBack {
		t.Fatalf("got %+v, want AppliedStatus=DONE FellBack=false", res)
	}
	raw, _ := os.ReadFile(issuePath)
	if st := extractFrontmatterStatus(raw); st != "DONE" {
		t.Fatalf("file status = %q, want DONE", st)
	}
	logBytes, _ := os.ReadFile(logPath)
	logStr := string(logBytes)
	if !strings.Contains(logStr, "remove --all") || !strings.Contains(logStr, "add ") || !strings.Contains(logStr, "\npush\n") {
		t.Fatalf("unexpected blago CLI sequence:\n%s", logStr)
	}
}

func TestUpdateIssueStatusInBlago_NonMasterFallbackToOnReview(t *testing.T) {
	fakeScript := `
if [ "$1" = "push" ]; then
  if grep -q "^status: DONE$" 7-proj/components/79-comp/issues/5E3-13-auto-close.md; then
    echo 'CAPITAL_ISSUE_SET_DONE_FORBIDDEN: Только мастер проекта может устанавливать статус "Выполнена"' >&2
    exit 1
  fi
fi
exit 0
`
	p, issuePath, _, _ := setupTestPluginWithFakeBlago(t, fakeScript, "IN_PROGRESS")

	res, err := p.UpdateIssueStatusInBlagoWithResult(context.Background(), "default-user", "5E3-13", "DONE", IssueStatusUpdateOptions{
		AllowDoneFallback:    true,
		IgnoreForbiddenError: true,
	})
	if err != nil {
		t.Fatalf("unexpected error on non-master fallback: %v", err)
	}
	if res.AppliedStatus != "ON_REVIEW" || !res.FellBack {
		t.Fatalf("got %+v, want AppliedStatus=ON_REVIEW FellBack=true", res)
	}
	raw, _ := os.ReadFile(issuePath)
	if st := extractFrontmatterStatus(raw); st != "ON_REVIEW" {
		t.Fatalf("file status = %q, want ON_REVIEW", st)
	}
	if got := p.userIssues["default-user"][0].Status; got != "ON_REVIEW" {
		t.Fatalf("cached status = %q, want ON_REVIEW", got)
	}
}

func TestUpdateIssueStatusInBlago_AlreadyOnReviewNonMaster(t *testing.T) {
	fakeScript := `
if [ "$1" = "push" ]; then
  echo 'CAPITAL_ISSUE_SET_DONE_FORBIDDEN' >&2
  exit 1
fi
exit 0
`
	p, issuePath, logPath, _ := setupTestPluginWithFakeBlago(t, fakeScript, "ON_REVIEW")

	res, err := p.UpdateIssueStatusInBlagoWithResult(context.Background(), "default-user", "5E3-13", "DONE", IssueStatusUpdateOptions{
		AllowDoneFallback:    true,
		IgnoreForbiddenError: true,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.AppliedStatus != "ON_REVIEW" || !res.FellBack {
		t.Fatalf("got %+v, want AppliedStatus=ON_REVIEW FellBack=true", res)
	}
	raw, _ := os.ReadFile(issuePath)
	if st := extractFrontmatterStatus(raw); st != "ON_REVIEW" {
		t.Fatalf("file status = %q, want ON_REVIEW", st)
	}
	logBytes, _ := os.ReadFile(logPath)
	if count := strings.Count(string(logBytes), "\npush\n"); count != 1 {
		t.Fatalf("expected exactly 1 push attempt (no redundant ON_REVIEW push), got %d:\n%s", count, string(logBytes))
	}
}

func TestUpdateIssueStatusInBlago_CreatorForbiddenRollback(t *testing.T) {
	fakeScript := `
if [ "$1" = "push" ]; then
  echo 'CAPITAL_ISSUE_STATUS_CHANGE_FORBIDDEN: У вас нет прав на изменение статуса задачи' >&2
  exit 1
fi
exit 0
`
	p, issuePath, _, _ := setupTestPluginWithFakeBlago(t, fakeScript, "IN_PROGRESS")

	// Background sync must swallow forbidden cleanly and rollback file
	res, err := p.UpdateIssueStatusInBlagoWithResult(context.Background(), "default-user", "5E3-13", "DONE", IssueStatusUpdateOptions{
		AllowDoneFallback:    true,
		IgnoreForbiddenError: true,
	})
	if err != nil {
		t.Fatalf("background sync should not return forbidden error, got: %v", err)
	}
	if !res.Skipped || res.AppliedStatus != "IN_PROGRESS" {
		t.Fatalf("got %+v, want Skipped=true AppliedStatus=IN_PROGRESS", res)
	}
	raw, _ := os.ReadFile(issuePath)
	if st := extractFrontmatterStatus(raw); st != "IN_PROGRESS" {
		t.Fatalf("file should be rolled back to IN_PROGRESS, got %q", st)
	}

	// Manual UI action must return the forbidden error after rolling back
	_, err = p.UpdateIssueStatusInBlagoWithResult(context.Background(), "default-user", "5E3-13", "DONE", IssueStatusUpdateOptions{
		AllowDoneFallback:    true,
		IgnoreForbiddenError: false,
	})
	if err == nil {
		t.Fatal("manual UI action expected error when user has no permission at all")
	}
	raw, _ = os.ReadFile(issuePath)
	if st := extractFrontmatterStatus(raw); st != "IN_PROGRESS" {
		t.Fatalf("file should stay rolled back to IN_PROGRESS, got %q", st)
	}
}

func TestUpdateIssueStatusInBlago_NetworkErrorRollback(t *testing.T) {
	fakeScript := `
if [ "$1" = "push" ]; then
  echo 'dial tcp: connection refused' >&2
  exit 1
fi
exit 0
`
	p, issuePath, logPath, _ := setupTestPluginWithFakeBlago(t, fakeScript, "IN_PROGRESS")

	_, err := p.UpdateIssueStatusInBlagoWithResult(context.Background(), "default-user", "5E3-13", "DONE", IssueStatusUpdateOptions{
		AllowDoneFallback:    true,
		IgnoreForbiddenError: true,
	})
	if err == nil {
		t.Fatal("expected network error")
	}
	raw, _ := os.ReadFile(issuePath)
	if st := extractFrontmatterStatus(raw); st != "IN_PROGRESS" {
		t.Fatalf("file should be rolled back to IN_PROGRESS, got %q", st)
	}
	logBytes, _ := os.ReadFile(logPath)
	if !strings.Contains(string(logBytes), "remove 7-proj/components/79-comp/issues/5E3-13-auto-close.md") {
		t.Fatalf("expected failed file to be unstaged, log:\n%s", string(logBytes))
	}
}

func TestRunTaskStatusSync_TitleFallbackAndDedup(t *testing.T) {
	p, issuePath, logPath, _ := setupTestPluginWithFakeBlago(t, `exit 0`, "IN_PROGRESS")

	job := taskStatusSyncJob{
		EventType: "task.state_changed",
		TaskID:    "task-uuid-1",
		State:     "COMPLETED",
		Title:     "[#79][5E3-13] Автозакрытие задач Благороста",
	}
	p.runTaskStatusSync(context.Background(), job)

	raw, _ := os.ReadFile(issuePath)
	if st := extractFrontmatterStatus(raw); st != "DONE" {
		t.Fatalf("file status = %q, want DONE", st)
	}
	// Link should now be persisted in task_links
	link, err := p.store.GetIssueLinkByTaskID(context.Background(), "task-uuid-1")
	if err != nil || link == nil || link.BlagoID != "5E3-13" {
		t.Fatalf("expected persisted issue link to 5E3-13, got link=%+v err=%v", link, err)
	}

	// Second event (task.moved right after task.state_changed) must be deduplicated
	p.runTaskStatusSync(context.Background(), taskStatusSyncJob{
		EventType: "task.moved",
		TaskID:    "task-uuid-1",
		State:     "COMPLETED",
		Title:     "[#79][5E3-13] Автозакрытие задач Благороста",
	})
	logBytes, _ := os.ReadFile(logPath)
	if count := strings.Count(string(logBytes), "\npush\n"); count != 1 {
		t.Fatalf("expected 1 push due to dedup, got %d:\n%s", count, string(logBytes))
	}

	// Verify statusSyncRecent does not block a different transition (e.g. reopen to IN_PROGRESS)
	p.runTaskStatusSync(context.Background(), taskStatusSyncJob{
		EventType: "task.state_changed",
		TaskID:    "task-uuid-1",
		State:     "IN_PROGRESS",
	})
	raw, _ = os.ReadFile(issuePath)
	if st := extractFrontmatterStatus(raw); st != "IN_PROGRESS" {
		t.Fatalf("reopened file status = %q, want IN_PROGRESS", st)
	}
}

func TestUpdateIssueStatusInBlago_ConflictRestoreAndRetry(t *testing.T) {
	fakeScript := `
STATE_FILE=".push_count"
if [ "$1" = "restore" ]; then
  cat > 7-proj/components/79-comp/issues/5E3-13-auto-close.md <<'EOF'
---
type: issue
id: 5E3-13
title: Обновлённый заголовок с сервера
status: IN_PROGRESS
---

Обновлённое тело с сервера
EOF
  exit 0
fi
if [ "$1" = "push" ]; then
  COUNT=0
  if [ -f "$STATE_FILE" ]; then COUNT=$(cat "$STATE_FILE"); fi
  COUNT=$((COUNT + 1))
  echo "$COUNT" > "$STATE_FILE"
  if [ "$COUNT" -eq 1 ]; then
    echo 'CONTENT_CONFLICT: Конфликт редакций (base_rev устарел)' >&2
    exit 1
  fi
fi
exit 0
`
	p, issuePath, logPath, _ := setupTestPluginWithFakeBlago(t, fakeScript, "IN_PROGRESS")

	res, err := p.UpdateIssueStatusInBlagoWithResult(context.Background(), "default-user", "5E3-13", "DONE", IssueStatusUpdateOptions{
		AllowDoneFallback:    true,
		IgnoreForbiddenError: true,
	})
	if err != nil {
		t.Fatalf("expected conflict restore + retry to succeed, got error: %v", err)
	}
	if res.AppliedStatus != "DONE" || res.FellBack {
		t.Fatalf("got %+v, want AppliedStatus=DONE FellBack=false", res)
	}
	raw, _ := os.ReadFile(issuePath)
	if st := extractFrontmatterStatus(raw); st != "DONE" {
		t.Fatalf("file status = %q, want DONE", st)
	}
	if !strings.Contains(string(raw), "Обновлённое тело с сервера") {
		t.Fatalf("expected restored server body to be preserved:\n%s", string(raw))
	}
	logBytes, _ := os.ReadFile(logPath)
	if !strings.Contains(string(logBytes), "restore 7-proj/components/79-comp/issues/5E3-13-auto-close.md") {
		t.Fatalf("expected blago restore to be called on conflict, log:\n%s", string(logBytes))
	}
}

func TestRunTaskStatusSync_MultiBracketTitleSkipsUnknownPrefix(t *testing.T) {
	p, issuePath, _, _ := setupTestPluginWithFakeBlago(t, `exit 0`, "IN_PROGRESS")

	p.runTaskStatusSync(context.Background(), taskStatusSyncJob{
		EventType: "task.state_changed",
		TaskID:    "task-uuid-multi",
		State:     "COMPLETED",
		Title:     "[HTTP-200][5E3-13] Fix proxy timeout",
	})

	raw, _ := os.ReadFile(issuePath)
	if st := extractFrontmatterStatus(raw); st != "DONE" {
		t.Fatalf("file status = %q, want DONE", st)
	}
	link, err := p.store.GetIssueLinkByTaskID(context.Background(), "task-uuid-multi")
	if err != nil || link == nil || link.BlagoID != "5E3-13" {
		t.Fatalf("expected link to 5E3-13, got link=%+v err=%v", link, err)
	}
}

func TestRunTaskStatusSync_PullsMissingIssueFileAndSyncsFromLink(t *testing.T) {
	fakeScript := `
if [ "$1" = "pull" ]; then
  mkdir -p 7-proj/components/79-comp/issues
  cat > 7-proj/components/79-comp/issues/5E3-13-auto-close.md <<'EOF'
---
type: issue
id: 5E3-13
title: Тест
status: BACKLOG
---

Тело задачи
EOF
  exit 0
fi
exit 0
`
	p, issuePath, logPath, _ := setupTestPluginWithFakeBlago(t, fakeScript, "BACKLOG")
	ctx := context.Background()
	if err := os.Remove(issuePath); err != nil {
		t.Fatal(err)
	}
	if err := p.store.UpsertTaskLink(ctx, TaskLink{
		Kind:    "issue",
		BlagoID: "5E3-13",
		TaskID:  "task-missing-file",
	}); err != nil {
		t.Fatal(err)
	}

	p.runTaskStatusSync(ctx, taskStatusSyncJob{
		EventType: "task.moved",
		TaskID:    "task-missing-file",
		State:     "COMPLETED",
	})

	raw, err := os.ReadFile(issuePath)
	if err != nil {
		t.Fatalf("issue file was not restored by pull: %v", err)
	}
	if st := extractFrontmatterStatus(raw); st != "DONE" {
		t.Fatalf("file status = %q, want DONE", st)
	}
	logBytes, _ := os.ReadFile(logPath)
	lines := strings.Split(string(logBytes), "\n")
	if len(lines) == 0 || lines[0] != "pull" {
		t.Fatalf("expected blago pull before status update, log:\n%s", string(logBytes))
	}
}

func TestHandleTaskEvent_ArchiveDoesNotMarkIssueDone(t *testing.T) {
	p, issuePath, logPath, _ := setupTestPluginWithFakeBlago(t, `exit 0`, "IN_PROGRESS")
	ctx := context.Background()
	if err := p.store.UpsertTaskLink(ctx, TaskLink{
		Kind:    "issue",
		BlagoID: "5E3-13",
		TaskID:  "task-arch-1",
	}); err != nil {
		t.Fatal(err)
	}
	err := p.HandleTaskEvent(ctx, &pluginsdk.Event{
		EventType: "task.updated",
		Payload: map[string]any{
			"task_id":  "task-arch-1",
			"archived": true,
			"state":    "COMPLETED",
		},
	})
	if err != nil {
		t.Fatalf("HandleTaskEvent error: %v", err)
	}
	time.Sleep(100 * time.Millisecond)
	raw, _ := os.ReadFile(issuePath)
	if st := extractFrontmatterStatus(raw); st != "IN_PROGRESS" {
		t.Fatalf("archive must not change issue status, got %q", st)
	}
	logBytes, _ := os.ReadFile(logPath)
	if strings.Contains(string(logBytes), "\npush\n") {
		t.Fatalf("archive must not push status to Blago, log:\n%s", string(logBytes))
	}
}

func TestScanBlagoDir_NormalizesLegacyStatuses(t *testing.T) {
	dir := t.TempDir()
	compDir := filepath.Join(dir, "7-proj", "components", "79-comp")
	issuesDir := filepath.Join(compDir, "issues")
	if err := os.MkdirAll(issuesDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "7-proj", "project.md"), []byte("---\nid: 7\ntitle: Proj\n---\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(compDir, "component.md"), []byte("---\nid: 79\ntitle: Comp\n---\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(issuesDir, "5E3-12-legacy.md"), []byte("---\nid: 5E3-12\ntitle: Legacy\nstatus: IN_REVIEW\n---\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(issuesDir, "5E3-14-canceled.md"), []byte("---\nid: 5E3-14\ntitle: Canceled\nstatus: CANCELLED\n---\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	snap, err := ScanBlagoDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, iss := range snap.Issues {
		got[iss.ID] = iss.Status
	}
	if got["5E3-12"] != "ON_REVIEW" {
		t.Fatalf("5E3-12 status = %q, want ON_REVIEW", got["5E3-12"])
	}
	if got["5E3-14"] != "CANCELED" {
		t.Fatalf("5E3-14 status = %q, want CANCELED", got["5E3-14"])
	}
}

func TestPickBlagoUserForIssue_PrefersActorOverDefault(t *testing.T) {
	masterDir := t.TempDir()
	devDir := t.TempDir()
	for _, d := range []string{masterDir, devDir} {
		issDir := filepath.Join(d, "7-proj", "components", "79-comp", "issues")
		if err := os.MkdirAll(issDir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(issDir, "5E3-13-test.md"), []byte("---\nid: 5E3-13\nstatus: IN_PROGRESS\n---\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	accounts := []UserAccount{
		{UserID: "user-master", BlagoDir: masterDir},
		{UserID: "user-submaster", BlagoDir: devDir},
	}
	if got := pickBlagoUserForIssue(accounts, "5E3-13", "", "user-submaster"); got != "user-submaster" {
		t.Fatalf("pickBlagoUserForIssue = %q, want user-submaster", got)
	}
	if got := pickBlagoUserForIssue(accounts, "5E3-13", "", ""); got != "user-master" {
		t.Fatalf("pickBlagoUserForIssue fallback = %q, want user-master", got)
	}
}

func TestExtractTaskDeleteSyncJob(t *testing.T) {
	ev := &pluginsdk.Event{
		EventType: "task.deleted",
		Payload: map[string]any{
			"task_id":          "task-123",
			"title":            "[#79][5E3-14] Тест удаления",
			"assignee_user_id": "user-2",
			"metadata": map[string]any{
				"plugin:kandev-plugin-blago": map[string]any{
					"blago_issue_id": "5E3-14",
				},
			},
		},
	}
	job := extractTaskDeleteSyncJob(ev, "task-123")
	if job.TaskID != "task-123" || job.Title != "[#79][5E3-14] Тест удаления" || job.AssigneeUserID != "user-2" {
		t.Fatalf("unexpected extracted job: %+v", job)
	}
	if got := extractIssueIDFromMetadata(job.Metadata); got != "5E3-14" {
		t.Fatalf("metadata issue id = %q, want 5E3-14", got)
	}
}

func TestRunTaskDeleteSync_LinkedTaskDeletesInBlagoAndCleansStore(t *testing.T) {
	p, _, logPath, _ := setupTestPluginWithFakeBlago(t, `exit 0`, "IN_PROGRESS")
	ctx := context.Background()

	if err := p.store.UpsertComponent(ctx, Component{
		BlagoID:        "79",
		ProjectBlagoID: "7",
		Title:          "Конвейер разработки v1",
	}); err != nil {
		t.Fatal(err)
	}
	if err := p.store.UpdateComponentRootTask(ctx, "79", "task-del-1"); err != nil {
		t.Fatal(err)
	}
	if err := p.store.AddComponentTask(ctx, ComponentTask{
		TaskID:           "task-del-1",
		ComponentBlagoID: "79",
		Title:            "[#79][5E3-13] Удаляемая задача",
	}); err != nil {
		t.Fatal(err)
	}
	if err := p.store.UpsertTaskLink(ctx, TaskLink{
		Kind:    "issue",
		BlagoID: "5E3-13",
		TaskID:  "task-del-1",
	}); err != nil {
		t.Fatal(err)
	}

	p.runTaskDeleteSync(ctx, taskDeleteSyncJob{
		TaskID: "task-del-1",
		Title:  "[#79][5E3-13] Удаляемая задача",
	})

	logBytes, _ := os.ReadFile(logPath)
	wantCmd := "del issue --force 7-proj/components/79-comp/issues/5E3-13-auto-close.md"
	if !strings.Contains(string(logBytes), wantCmd) {
		t.Fatalf("expected blago CLI call %q, got log:\n%s", wantCmd, string(logBytes))
	}
	if len(p.userIssues["default-user"]) != 0 {
		t.Fatalf("expected issue 5E3-13 to be removed from userIssues cache, got %+v", p.userIssues["default-user"])
	}
	if link, _ := p.store.GetIssueLinkByTaskID(ctx, "task-del-1"); link != nil {
		t.Fatalf("expected issue task_link to be removed, got %+v", link)
	}
	if ct, _ := p.store.GetComponentTaskByTaskID(ctx, "task-del-1"); ct != nil {
		t.Fatalf("expected component_task to be removed, got %+v", ct)
	}
	if comp, err := p.store.GetComponent(ctx, "79"); err != nil || comp.RootTaskID != "" {
		t.Fatalf("expected component root_task_id to be cleared, got comp=%+v err=%v", comp, err)
	}
}

func TestRunTaskDeleteSync_MetadataFallback(t *testing.T) {
	p, _, logPath, _ := setupTestPluginWithFakeBlago(t, `exit 0`, "IN_PROGRESS")

	p.runTaskDeleteSync(context.Background(), taskDeleteSyncJob{
		TaskID: "task-meta-only",
		Title:  "Без префикса в заголовке",
		Metadata: map[string]any{
			"plugin:kandev-plugin-blago": map[string]any{
				"blago_issue_id": "5E3-13",
			},
		},
	})

	logBytes, _ := os.ReadFile(logPath)
	if !strings.Contains(string(logBytes), "del issue --force 7-proj/components/79-comp/issues/5E3-13-auto-close.md") {
		t.Fatalf("expected metadata-resolved delete, log:\n%s", string(logBytes))
	}
	if len(p.userIssues["default-user"]) != 0 {
		t.Fatalf("expected cached issue to be removed")
	}
}

func TestRunTaskDeleteSync_SkipsWhenIssueReownedByAnotherTask(t *testing.T) {
	p, _, logPath, _ := setupTestPluginWithFakeBlago(t, `exit 0`, "IN_PROGRESS")
	ctx := context.Background()

	if err := p.store.UpsertTaskLink(ctx, TaskLink{
		Kind:    "issue",
		BlagoID: "5E3-13",
		TaskID:  "task-other-live",
	}); err != nil {
		t.Fatal(err)
	}

	// Deleting an old duplicate whose title/metadata still mentions 5E3-13 must NOT delete 5E3-13.
	p.runTaskDeleteSync(ctx, taskDeleteSyncJob{
		TaskID: "task-old-dup",
		Title:  "[#79][5E3-13] Старый дубль",
		Metadata: map[string]any{
			"blago_issue_id": "5E3-13",
		},
	})

	logBytes, _ := os.ReadFile(logPath)
	if strings.TrimSpace(string(logBytes)) != "" {
		t.Fatalf("expected no blago CLI calls when issue belongs to another task, got:\n%s", string(logBytes))
	}
	if len(p.userIssues["default-user"]) != 1 {
		t.Fatalf("expected cached issue 5E3-13 to remain intact")
	}
	if link, _ := p.store.GetTaskLink(ctx, "issue", "5E3-13"); link == nil || link.TaskID != "task-other-live" {
		t.Fatalf("expected live link to task-other-live to remain intact, got %+v", link)
	}
}

func TestRunTaskDeleteSync_ComponentTaskWithoutIssueDoesNotDeleteInBlago(t *testing.T) {
	p, _, logPath, _ := setupTestPluginWithFakeBlago(t, `exit 0`, "IN_PROGRESS")
	ctx := context.Background()

	if err := p.store.UpsertComponent(ctx, Component{
		BlagoID:        "79",
		ProjectBlagoID: "7",
		Title:          "Конвейер разработки v1",
	}); err != nil {
		t.Fatal(err)
	}
	if err := p.store.UpdateComponentRootTask(ctx, "79", "task-root-only"); err != nil {
		t.Fatal(err)
	}
	if err := p.store.AddComponentTask(ctx, ComponentTask{
		TaskID:           "task-root-only",
		ComponentBlagoID: "79",
		Title:            "[#79] Конвейер разработки v1",
	}); err != nil {
		t.Fatal(err)
	}

	p.runTaskDeleteSync(ctx, taskDeleteSyncJob{
		TaskID: "task-root-only",
		Title:  "[#79] Конвейер разработки v1",
		Metadata: map[string]any{
			"blago_kind":         "component",
			"blago_component_id": "79",
		},
	})

	logBytes, _ := os.ReadFile(logPath)
	if strings.TrimSpace(string(logBytes)) != "" {
		t.Fatalf("expected no blago delete for root component task without issue, got:\n%s", string(logBytes))
	}
	if len(p.userIssues["default-user"]) != 1 {
		t.Fatalf("expected unrelated issue in cache to stay untouched")
	}
	if ct, _ := p.store.GetComponentTaskByTaskID(ctx, "task-root-only"); ct != nil {
		t.Fatalf("expected component_task to be deleted, got %+v", ct)
	}
}

func TestRunTaskDeleteSync_ProtectedMasterTimeIssueSkipped(t *testing.T) {
	p, _, logPath, _ := setupTestPluginWithFakeBlago(t, `exit 0`, "IN_PROGRESS")
	ctx := context.Background()

	if err := p.store.UpsertComponent(ctx, Component{
		BlagoID:        "79",
		ProjectBlagoID: "7",
		Title:          "Конвейер разработки v1",
	}); err != nil {
		t.Fatal(err)
	}
	if err := p.store.UpdateComponentMasterTimeIssue(ctx, "79", "5E3-13"); err != nil {
		t.Fatal(err)
	}
	if err := p.store.UpsertTaskLink(ctx, TaskLink{
		Kind:    "issue",
		BlagoID: "5E3-13",
		TaskID:  "task-master-link",
	}); err != nil {
		t.Fatal(err)
	}

	p.runTaskDeleteSync(ctx, taskDeleteSyncJob{
		TaskID: "task-master-link",
		Title:  "[5E3-13] Управление производством: Конвейер разработки v1",
	})

	logBytes, _ := os.ReadFile(logPath)
	if strings.TrimSpace(string(logBytes)) != "" {
		t.Fatalf("expected master time issue to be protected from deletion, got:\n%s", string(logBytes))
	}
	if len(p.userIssues["default-user"]) != 1 {
		t.Fatalf("expected master time issue to stay in cache")
	}
}

func TestDeleteIssueInBlago_PermissionForbiddenKeepsCache(t *testing.T) {
	fakeScript := `
if [ "$1" = "del" ]; then
  echo 'CAPITAL_ISSUE_DELETE_FORBIDDEN: Недостаточно прав для удаления задачи' >&2
  exit 1
fi
exit 0
`
	p, _, _, _ := setupTestPluginWithFakeBlago(t, fakeScript, "IN_PROGRESS")

	// Background sync ignores forbidden cleanly and keeps cached issue intact
	res, err := p.DeleteIssueInBlagoWithResult(context.Background(), "default-user", "5E3-13", IssueDeleteOptions{
		IgnoreForbiddenError: true,
	})
	if err != nil {
		t.Fatalf("expected background delete to ignore forbidden error, got: %v", err)
	}
	if !res.Skipped || res.Deleted {
		t.Fatalf("got %+v, want Skipped=true Deleted=false", res)
	}
	if len(p.userIssues["default-user"]) != 1 {
		t.Fatalf("expected issue to stay in cache after forbidden error")
	}

	// Explicit mode surfaces the error
	_, err = p.DeleteIssueInBlagoWithResult(context.Background(), "default-user", "5E3-13", IssueDeleteOptions{
		IgnoreForbiddenError: false,
	})
	if err == nil {
		t.Fatal("expected error when IgnoreForbiddenError=false")
	}
}

func TestDeleteIssueInBlago_AlreadyGoneIdempotent(t *testing.T) {
	fakeScript := `
if [ "$1" = "del" ]; then
  echo 'Не найдено в индексе и pending-create: 5E3-13' >&2
  exit 1
fi
exit 0
`
	p, _, _, _ := setupTestPluginWithFakeBlago(t, fakeScript, "IN_PROGRESS")

	res, err := p.DeleteIssueInBlagoWithResult(context.Background(), "default-user", "5E3-13", IssueDeleteOptions{
		IgnoreForbiddenError: true,
	})
	if err != nil {
		t.Fatalf("expected already-gone delete to succeed idempotently, got: %v", err)
	}
	if !res.AlreadyGone || res.Deleted {
		t.Fatalf("got %+v, want AlreadyGone=true Deleted=false", res)
	}
	if len(p.userIssues["default-user"]) != 0 {
		t.Fatalf("expected already-gone issue to be removed from cache")
	}
}

type fakeUtilityInvoker struct {
	calls     int
	responses []string
	errs      []error
}

func (f *fakeUtilityInvoker) InvokeUtilityAgent(_ context.Context, _ string, _ ...pluginsdk.UtilityAgentOptions) (string, error) {
	idx := f.calls
	f.calls++
	var resp string
	var err error
	if idx < len(f.responses) {
		resp = f.responses[idx]
	}
	if idx < len(f.errs) {
		err = f.errs[idx]
	}
	return resp, err
}

func TestCleanGeneratedTitle(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"\n```\nЗаголовок: График таймера Мастера.\n```", "График таймера Мастера"},
		{"Заголовок:\nГрафик таймера Мастера", "График таймера Мастера"},
		{"«Автостоп таймера по расписанию»", "Автостоп таймера по расписанию"},
		{"Название: Очень длинный заголовок задачи который должен обрезаться ровно по границе слова без обрывов", "Очень длинный заголовок задачи который"},
	}
	for _, tc := range cases {
		got := cleanGeneratedTitle(tc.in)
		if got != tc.want {
			t.Errorf("cleanGeneratedTitle(%q) = %q, want %q", tc.in, got, tc.want)
		}
		if len([]rune(got)) > 44 {
			t.Errorf("cleanGeneratedTitle(%q) exceeded 44 runes: %d (%q)", tc.in, len([]rune(got)), got)
		}
	}
}

func TestFallbackTitleFromMessage_StripsConversationalFillers(t *testing.T) {
	msg := "Слушай, ну короче, нужно настроить календарь рабочего времени для таймера Мастера и выпустить релиз"
	got := fallbackTitleFromMessage(msg)
	want := "Нужно настроить календарь рабочего времени"
	if got != want {
		t.Fatalf("fallbackTitleFromMessage() = %q, want %q", got, want)
	}
	if len([]rune(got)) > 44 {
		t.Fatalf("fallback title too long (%d runes): %q", len([]rune(got)), got)
	}
}

func TestGenerateTitleViaUtilityAgent_RetriesTransientFailure(t *testing.T) {
	oldTimeout := utilityTitleTimeout
	oldDelay := utilityTitleRetryDelay
	utilityTitleTimeout = 2 * time.Second
	utilityTitleRetryDelay = 10 * time.Millisecond
	t.Cleanup(func() {
		utilityTitleTimeout = oldTimeout
		utilityTitleRetryDelay = oldDelay
	})

	p, _, _, _ := setupTestPluginWithFakeBlago(t, `exit 0`, "IN_PROGRESS")
	inv := &fakeUtilityInvoker{
		errs:      []error{errors.New("host utility recreating"), nil},
		responses: []string{"", "График работы и автостоп таймера Мастера"},
	}

	got := p.generateTitleViaUtilityAgent(context.Background(), inv, "task-1", "Слушай, сделай календарь для таймера")
	if inv.calls != 2 {
		t.Fatalf("expected 2 attempts after transient error, got %d", inv.calls)
	}
	if got != "График работы и автостоп таймера Мастера" {
		t.Fatalf("unexpected title: %q", got)
	}
}

func TestSelectPrimaryAndExtraRepos(t *testing.T) {
	catalog := []pluginsdk.Repository{
		{ID: "r1", Name: "mono-ai-5", RemoteURL: "https://git.example/mono.git"},
		{ID: "r2", Name: "app-marketplace", RemoteURL: "https://git.example/app-marketplace.git"},
		{ID: "r3", Name: "playbooks"},
	}

	primaryList, primary, extras := selectPrimaryAndExtraRepos([]string{"r1", "r2", "r1", " ", "r3"}, catalog)
	if len(primaryList) != 1 || primaryList[0].RepositoryID != "r1" {
		t.Fatalf("expected exactly 1 primary repo r1, got %+v", primaryList)
	}
	if primary.ID != "r1" || primary.Name != "mono-ai-5" {
		t.Fatalf("unexpected primary ref: %+v", primary)
	}
	if len(extras) != 2 || extras[0].Name != "app-marketplace" || extras[1].Name != "playbooks" {
		t.Fatalf("unexpected extras: %+v", extras)
	}

	section := formatExtraReposSection(primary.Name, extras)
	if !strings.Contains(section, "`mono-ai-5`") || !strings.Contains(section, "`app-marketplace` (https://git.example/app-marketplace.git)") {
		t.Fatalf("unexpected extra repos section:\n%s", section)
	}

	// Ensure extractCleanUserMessage still strips the full brief when extra repos section is present
	comp := &Component{BlagoID: "68", Title: "Маркетплейс", Description: "Описание компонента."}
	desc := buildComponentTaskDescription(comp, "Кооператив", section)
	rawMsg := desc + "\n\nНужно починить оплату паевого взноса"
	if got := extractCleanUserMessage(rawMsg, desc); got != "Нужно починить оплату паевого взноса" {
		t.Fatalf("extractCleanUserMessage with desc = %q", got)
	}
	if got := extractCleanUserMessage(rawMsg, ""); got != "Нужно починить оплату паевого взноса" {
		t.Fatalf("extractCleanUserMessage resilient fallback = %q", got)
	}
}

func TestParseGeneratedIssueMeta(t *testing.T) {
	t.Run("structured title and description", func(t *testing.T) {
		raw := "```\nЗаголовок: Распределение времени по задачам.\nОписание:\nПеревести учёт времени Мастера на реальные задачи Благороста.\n\n- Убрать служебные задачи.\n- Показывать задачи в истории.\n```"
		title, desc := parseGeneratedIssueMeta(raw)
		if title != "Распределение времени по задачам" {
			t.Fatalf("title = %q", title)
		}
		if !strings.Contains(desc, "Перевести учёт времени Мастера") || !strings.Contains(desc, "- Показывать задачи в истории.") {
			t.Fatalf("unexpected desc:\n%s", desc)
		}
	})

	t.Run("inline description on marker line", func(t *testing.T) {
		raw := "Заголовок: Чистое описание задач\nОписание: Генерировать краткое описание задачи вместо сырой диктовки."
		title, desc := parseGeneratedIssueMeta(raw)
		if title != "Чистое описание задач" {
			t.Fatalf("title = %q", title)
		}
		if desc != "Генерировать краткое описание задачи вместо сырой диктовки." {
			t.Fatalf("desc = %q", desc)
		}
	})

	t.Run("single line title without description", func(t *testing.T) {
		title, desc := parseGeneratedIssueMeta("График работы и автостоп таймера Мастера")
		if title != "График работы и автостоп таймера Мастера" || desc != "" {
			t.Fatalf("got title=%q desc=%q", title, desc)
		}
	})

	t.Run("title prefix on separate line without description", func(t *testing.T) {
		title, desc := parseGeneratedIssueMeta("Заголовок:\nГрафик таймера Мастера")
		if title != "График таймера Мастера" || desc != "" {
			t.Fatalf("got title=%q desc=%q", title, desc)
		}
	})
}

func TestGenerateIssueMetaViaUtilityAgent_ReturnsTitleAndCleanDescription(t *testing.T) {
	p, _, _, _ := setupTestPluginWithFakeBlago(t, `exit 0`, "IN_PROGRESS")
	inv := &fakeUtilityInvoker{
		responses: []string{
			"Заголовок: Учёт времени по рабочим задачам\nОписание:\nПеревести распределение смен Мастера со служебных задач на реальные задачи Благороста.\n- Показывать задачи в тултипе таймера и истории.",
		},
	}
	title, desc := p.generateIssueMetaViaUtilityAgent(context.Background(), inv, "task-1", "Слушай, короче, надо поправить таймер")
	if title != "Учёт времени по рабочим задачам" {
		t.Fatalf("title = %q", title)
	}
	if !strings.Contains(desc, "Перевести распределение смен Мастера") {
		t.Fatalf("unexpected desc = %q", desc)
	}
}

func TestFallbackDescriptionFromMessage_CleanBoundary(t *testing.T) {
	msg := "Слушай, ну короче, нужно перевести учёт времени Мастера на реальные задачи Благороста."
	got := fallbackDescriptionFromMessage(msg)
	want := "Нужно перевести учёт времени Мастера на реальные задачи Благороста."
	if got != want {
		t.Fatalf("fallbackDescriptionFromMessage() = %q, want %q", got, want)
	}
}

type pluginTestHost struct {
	pluginsdk.UnimplementedHostData
	tasks     map[string]pluginsdk.Task
	workflows []pluginsdk.Workflow
}

func (h *pluginTestHost) GetState(context.Context, string, string, string) (map[string]any, bool, error) {
	return nil, false, nil
}
func (h *pluginTestHost) SetState(context.Context, string, string, string, map[string]any) error {
	return nil
}
func (h *pluginTestHost) DeleteState(context.Context, string, string, string) error { return nil }
func (h *pluginTestHost) ListState(context.Context, string, string) ([]pluginsdk.StateEntry, error) {
	return nil, nil
}
func (h *pluginTestHost) GetConfig(context.Context) (map[string]any, error) { return nil, nil }
func (h *pluginTestHost) RevealSecret(context.Context, string) (string, error) {
	return "", nil
}
func (h *pluginTestHost) GetSecret(context.Context, string) (string, bool, error) {
	return "", false, nil
}
func (h *pluginTestHost) SetSecret(context.Context, string, string) error { return nil }
func (h *pluginTestHost) DeleteSecret(context.Context, string) error      { return nil }
func (h *pluginTestHost) EmitEvent(context.Context, string, map[string]any) error {
	return nil
}
func (h *pluginTestHost) Tasks() pluginsdk.TaskReader { return pluginTestTaskReader{h} }
func (h *pluginTestHost) Workflows() pluginsdk.WorkflowReader {
	return pluginTestWorkflowReader{h}
}

type pluginTestTaskReader struct{ h *pluginTestHost }

func (r pluginTestTaskReader) List(context.Context, pluginsdk.TaskFilter, pluginsdk.Page) ([]pluginsdk.Task, *pluginsdk.PageInfo, error) {
	return nil, nil, errors.New("not implemented")
}
func (r pluginTestTaskReader) Get(_ context.Context, id string) (*pluginsdk.Task, error) {
	task, ok := r.h.tasks[id]
	if !ok {
		return nil, errors.New("task not found")
	}
	copy := task
	return &copy, nil
}
func (r pluginTestTaskReader) Create(context.Context, pluginsdk.CreateTaskInput) (*pluginsdk.Task, error) {
	return nil, errors.New("not implemented")
}
func (r pluginTestTaskReader) Update(_ context.Context, input pluginsdk.UpdateTaskInput) (*pluginsdk.Task, error) {
	if r.h.tasks == nil {
		return nil, errors.New("not implemented")
	}
	task, ok := r.h.tasks[input.ID]
	if !ok {
		return nil, errors.New("task not found")
	}
	if input.Title != nil {
		task.Title = *input.Title
	}
	r.h.tasks[input.ID] = task
	copy := task
	return &copy, nil
}
func (r pluginTestTaskReader) Move(context.Context, pluginsdk.MoveTaskInput) (*pluginsdk.MoveTaskOutcome, error) {
	return nil, errors.New("not implemented")
}

type pluginTestWorkflowReader struct{ h *pluginTestHost }

func (r pluginTestWorkflowReader) List(context.Context, string, pluginsdk.Page) ([]pluginsdk.Workflow, *pluginsdk.PageInfo, error) {
	return r.h.workflows, nil, nil
}
func (r pluginTestWorkflowReader) ListSteps(context.Context, string) ([]pluginsdk.WorkflowStep, error) {
	return nil, nil
}

func setupComponentBridgeTest(t *testing.T, host *pluginTestHost) *BlagoPlugin {
	t.Helper()
	p, _, _, _ := setupTestPluginWithFakeBlago(t, `echo 5E3-77`, "IN_PROGRESS")
	ctx := context.Background()
	if err := p.store.UpdateUserAccess(ctx, "default-user", []string{"7"}, []string{"79"}, ""); err != nil {
		t.Fatal(err)
	}
	if err := p.store.UpsertProject(ctx, Project{BlagoID: "7", Title: "Приложение Благорост"}); err != nil {
		t.Fatal(err)
	}
	if err := p.store.UpsertComponent(ctx, Component{
		BlagoID:        "79",
		ProjectBlagoID: "7",
		Title:          "Конвейер разработки v1",
		Description:    "Описание компонента.",
	}); err != nil {
		t.Fatal(err)
	}
	p.SetHost(host)
	return p
}

func TestPrepareComponentTask_FastDevCreatesIssueAndPrompt(t *testing.T) {
	host := &pluginTestHost{workflows: []pluginsdk.Workflow{{
		ID: "wf-fast", WorkspaceID: "ws-1", Name: "Быстрая разработка (Дев → Прод)",
	}}}
	p := setupComponentBridgeTest(t, host)
	ctx := context.Background()

	res, err := p.PrepareComponentTask(ctx, "default-user", "ws-1", OpenComponentTaskRequest{
		ComponentID: "79",
		Op:          "prepare",
		Title:       "Выбор провайдера модели",
		Description: "Слушай, ну короче, нужно выбрать провайдера модели при создании задачи",
		WorkflowID:  "wf-fast",
		RepoIDs:     []string{"repo-1", "repo-1", " "},
	})
	if err != nil {
		t.Fatalf("PrepareComponentTask error: %v", err)
	}
	if res.IssueID != "5E3-77" {
		t.Fatalf("issue id = %q, want 5E3-77", res.IssueID)
	}
	if res.TaskTitle != "[#79][5E3-77] Выбор провайдера модели" {
		t.Fatalf("task title = %q, want formatted issue title", res.TaskTitle)
	}
	if !strings.Contains(res.TaskDescription, "Задача Благороста **5E3-77**.") ||
		!strings.Contains(res.TaskDescription, "[5E3-77][@ant]") ||
		!strings.Contains(res.TaskDescription, "Слушай, ну короче, нужно выбрать провайдера") ||
		!strings.Contains(res.TaskDescription, "Компонент Благороста **#79") {
		t.Fatalf("task description missing expected sections:\n%s", res.TaskDescription)
	}
	if res.Metadata["source"] != "plugin:kandev-plugin-blago" {
		t.Fatalf("metadata source = %#v", res.Metadata["source"])
	}
	nested, _ := res.Metadata["plugin:kandev-plugin-blago"].(map[string]any)
	if nested["blago_issue_id"] != "5E3-77" || nested["blago_component_id"] != "79" || nested["blago_project_id"] != "7" {
		t.Fatalf("unexpected plugin metadata: %#v", nested)
	}
	comp, err := p.store.GetComponent(ctx, "79")
	if err != nil || comp == nil {
		t.Fatalf("GetComponent: %v", err)
	}
	if len(comp.RepoIDs) != 1 || comp.RepoIDs[0] != "repo-1" {
		t.Fatalf("component repos = %#v, want [repo-1]", comp.RepoIDs)
	}
}

func TestPrepareComponentTask_AutoTitleDefersIssueUntilFirstMessage(t *testing.T) {
	host := &pluginTestHost{workflows: []pluginsdk.Workflow{{
		ID: "wf-fast", WorkspaceID: "ws-1", Name: "Быстрая разработка (Дев → Прод)",
	}}}
	p, _, logs, _ := setupTestPluginWithFakeBlago(t, `echo SHOULD_NOT_RUN`, "IN_PROGRESS")
	ctx := context.Background()
	if err := p.store.UpdateUserAccess(ctx, "default-user", []string{"7"}, []string{"79"}, ""); err != nil {
		t.Fatal(err)
	}
	if err := p.store.UpsertComponent(ctx, Component{
		BlagoID: "79", ProjectBlagoID: "7", Title: "Конвейер разработки v1", Description: "Описание компонента.",
	}); err != nil {
		t.Fatal(err)
	}
	p.SetHost(host)

	res, err := p.PrepareComponentTask(ctx, "default-user", "ws-1", OpenComponentTaskRequest{
		ComponentID: "79",
		Op:          "prepare",
		AutoTitle:   true,
		Description: "Слушай, ну короче, нужно выбрать провайдера модели при создании задачи",
		WorkflowID:  "wf-fast",
		RepoIDs:     []string{"repo-1"},
	})
	if err != nil {
		t.Fatalf("PrepareComponentTask error: %v", err)
	}
	if res.IssueID != "" {
		t.Fatalf("auto-title mode should defer issue creation, got %q", res.IssueID)
	}
	if res.TaskTitle != "[#79] Конвейер разработки v1" {
		t.Fatalf("auto-title task title = %q", res.TaskTitle)
	}
	if !strings.Contains(res.TaskDescription, "Слушай, ну короче, нужно выбрать провайдера") ||
		!strings.Contains(res.TaskDescription, "Компонент Благороста **#79") {
		t.Fatalf("auto-title task description missing prompt or component brief:\n%s", res.TaskDescription)
	}
	if strings.Contains(res.TaskDescription, "Задача Благороста") {
		t.Fatalf("auto-title description should not pre-claim issue id:\n%s", res.TaskDescription)
	}
	rawLog, _ := os.ReadFile(logs)
	if strings.Contains(string(rawLog), "create issue") || strings.Contains(string(rawLog), "SHOULD_NOT_RUN") {
		t.Fatalf("auto-title mode must not create issue synchronously, log:\n%s", string(rawLog))
	}
}

func TestPrepareComponentTask_FullReleaseAlsoCreatesLinkedIssue(t *testing.T) {
	host := &pluginTestHost{workflows: []pluginsdk.Workflow{{
		ID: "wf-full", WorkspaceID: "ws-1", Name: "Полный релиз (BMAD → Прод)",
	}}}
	p, _, logs, _ := setupTestPluginWithFakeBlago(t, `echo 5E3-91`, "IN_PROGRESS")
	ctx := context.Background()
	if err := p.store.UpdateUserAccess(ctx, "default-user", []string{"7"}, []string{"79"}, ""); err != nil {
		t.Fatal(err)
	}
	if err := p.store.UpsertComponent(ctx, Component{BlagoID: "79", ProjectBlagoID: "7", Title: "Конвейер разработки v1"}); err != nil {
		t.Fatal(err)
	}
	p.SetHost(host)
	res, err := p.PrepareComponentTask(ctx, "default-user", "ws-1", OpenComponentTaskRequest{
		ComponentID: "79",
		Op:          "prepare",
		Title:       "Подготовить полный релиз",
		Description: "Сделай полный цикл",
		WorkflowID:  "wf-full",
		RepoIDs:     []string{"repo-1"},
	})
	if err != nil {
		t.Fatalf("PrepareComponentTask error: %v", err)
	}
	if res.IssueID != "5E3-91" {
		t.Fatalf("full release must create and link an issue, got %q", res.IssueID)
	}
	if res.TaskTitle != "[#79][5E3-91] Подготовить полный релиз" {
		t.Fatalf("task title = %q", res.TaskTitle)
	}
	if !strings.Contains(res.TaskDescription, "Задача Благороста **5E3-91**.") {
		t.Fatalf("full release description should mention linked issue:\n%s", res.TaskDescription)
	}
	nested, _ := res.Metadata["plugin:kandev-plugin-blago"].(map[string]any)
	if nested["blago_issue_id"] != "5E3-91" {
		t.Fatalf("plugin metadata blago_issue_id = %#v, want 5E3-91", nested["blago_issue_id"])
	}
	rawLog, _ := os.ReadFile(logs)
	if !strings.Contains(string(rawLog), "create issue") {
		t.Fatalf("full release must call create issue, log:\n%s", string(rawLog))
	}
}

func TestBindComponentTask_LinksTaskIssueAndComponent(t *testing.T) {
	host := &pluginTestHost{
		workflows: []pluginsdk.Workflow{{ID: "wf-fast", WorkspaceID: "ws-1", Name: "Быстрая разработка"}},
		tasks: map[string]pluginsdk.Task{
			"task-native-1": {
				ID:             "task-native-1",
				WorkspaceID:    "ws-1",
				WorkflowID:     "wf-fast",
				Title:          "[#79][5E3-77] Выбор провайдера",
				WorkflowStepID: "step-1",
				Metadata: map[string]any{
					"plugin:kandev-plugin-blago": map[string]any{
						"blago_component_id": "79",
						"blago_issue_id":     "5E3-77",
					},
				},
			},
		},
	}
	p := setupComponentBridgeTest(t, host)
	ctx := context.Background()

	res, err := p.BindComponentTask(ctx, "default-user", "ws-1", OpenComponentTaskRequest{
		ComponentID: "79",
		Op:          "bind",
		TaskID:      "task-native-1",
		IssueID:     "5E3-77",
		RepoIDs:     []string{"repo-1"},
	})
	if err != nil {
		t.Fatalf("BindComponentTask error: %v", err)
	}
	if res.Status != "ok" || res.IssueID != "5E3-77" || res.ComponentBlagoID != "79" {
		t.Fatalf("unexpected bind result: %+v", res)
	}
	compLink, err := p.store.GetTaskLink(ctx, "component", "79")
	if err != nil || compLink.TaskID != "task-native-1" {
		t.Fatalf("component link = %+v err=%v", compLink, err)
	}
	issueLink, err := p.store.GetTaskLink(ctx, "issue", "5E3-77")
	if err != nil || issueLink.TaskID != "task-native-1" {
		t.Fatalf("issue link = %+v err=%v", issueLink, err)
	}
	comp, _ := p.store.GetComponent(ctx, "79")
	if comp == nil || comp.RootTaskID != "task-native-1" || len(comp.RepoIDs) != 1 || comp.RepoIDs[0] != "repo-1" {
		t.Fatalf("component after bind = %+v", comp)
	}
	ct, err := p.store.GetComponentTaskByTaskID(ctx, "task-native-1")
	if err != nil || ct == nil || ct.ComponentBlagoID != "79" {
		t.Fatalf("component task = %+v err=%v", ct, err)
	}
	if _, err := p.BindComponentTask(ctx, "default-user", "ws-1", OpenComponentTaskRequest{
		ComponentID: "79",
		Op:          "bind",
		TaskID:      "task-native-1",
		IssueID:     "5E3-77",
		RepoIDs:     []string{"repo-1"},
	}); err != nil {
		t.Fatalf("idempotent retry BindComponentTask error: %v", err)
	}
}

func TestPrepareComponentTask_OpenSpecWorkflowCreatesSingleIssue(t *testing.T) {
	host := &pluginTestHost{workflows: []pluginsdk.Workflow{{
		ID: "wf-openspec", WorkspaceID: "ws-1", Name: "По спецификации (OpenSpec → Прод)",
	}}}
	p, _, logs, _ := setupTestPluginWithFakeBlago(t, `echo 5E3-88`, "IN_PROGRESS")
	ctx := context.Background()
	if err := p.store.UpdateUserAccess(ctx, "default-user", []string{"7"}, []string{"79"}, ""); err != nil {
		t.Fatal(err)
	}
	if err := p.store.UpsertProject(ctx, Project{BlagoID: "7", Title: "Приложение Благорост"}); err != nil {
		t.Fatal(err)
	}
	if err := p.store.UpsertComponent(ctx, Component{
		BlagoID:        "79",
		ProjectBlagoID: "7",
		Title:          "Конвейер разработки v1",
		Description:    "Описание компонента.",
	}); err != nil {
		t.Fatal(err)
	}
	p.SetHost(host)

	res, err := p.PrepareComponentTask(ctx, "default-user", "ws-1", OpenComponentTaskRequest{
		ComponentID: "79",
		Op:          "prepare",
		Title:       "Внедрение OpenSpec",
		Description: "Инициализировать OpenSpec и оформить контракт task-sync",
		WorkflowID:  "wf-openspec",
		RepoIDs:     []string{"repo-1"},
	})
	if err != nil {
		t.Fatalf("PrepareComponentTask error: %v", err)
	}
	if res.IssueID != "5E3-88" {
		t.Fatalf("issue id = %q, want 5E3-88", res.IssueID)
	}
	if res.TaskTitle != "[#79][5E3-88] Внедрение OpenSpec" {
		t.Fatalf("task title = %q, want formatted OpenSpec title", res.TaskTitle)
	}
	if !strings.Contains(res.TaskDescription, "Задача Благороста **5E3-88**.") ||
		!strings.Contains(res.TaskDescription, "[5E3-88][@ant]") {
		t.Fatalf("task description missing BLAGO-ID or commit format:\n%s", res.TaskDescription)
	}
	nested, _ := res.Metadata["plugin:kandev-plugin-blago"].(map[string]any)
	if nested["blago_issue_id"] != "5E3-88" {
		t.Fatalf("plugin metadata blago_issue_id = %#v, want 5E3-88", nested["blago_issue_id"])
	}
	rawLog, _ := os.ReadFile(logs)
	if !strings.Contains(string(rawLog), "По спецификации (OpenSpec → Прод)") {
		t.Fatalf("blago create issue log missing workflow name:\n%s", string(rawLog))
	}
}

func TestFormatDefaultIssueDescription(t *testing.T) {
	comp := &Component{BlagoID: "79", Title: "Конвейер разработки v1"}
	gotOpenSpec := formatDefaultIssueDescription(comp, "По спецификации (OpenSpec → Прод)")
	wantOpenSpec := "Задача компонента #79 «Конвейер разработки v1» (По спецификации (OpenSpec → Прод))."
	if gotOpenSpec != wantOpenSpec {
		t.Fatalf("formatDefaultIssueDescription(openspec) = %q, want %q", gotOpenSpec, wantOpenSpec)
	}
	gotFallback := formatDefaultIssueDescription(comp, "  ")
	wantFallback := "Задача компонента #79 «Конвейер разработки v1» (быстрая разработка)."
	if gotFallback != wantFallback {
		t.Fatalf("formatDefaultIssueDescription(empty) = %q, want %q", gotFallback, wantFallback)
	}
	gotNil := formatDefaultIssueDescription(nil, "Development")
	wantNil := "Задача компонента (Development)."
	if gotNil != wantNil {
		t.Fatalf("formatDefaultIssueDescription(nil) = %q, want %q", gotNil, wantNil)
	}
}

func TestExtractCleanUserMessage_SkipsOpenSpecStepPrompts(t *testing.T) {
	prompts := []string{
		"Выполни этап спецификации по OpenSpec до написания кода:\n1. Прочитай AGENTS.md",
		"Реализуй утверждённую спецификацию OpenSpec из `openspec/changes/5e3-19-openspec-pilot/` строго по `specs/` и `tasks.md`.",
		"Сначала проверь соответствие diff открытого PR утверждённой дельта-спецификации.",
		"Аудит ВСЕГДА проходит через Pull Request, чтобы система отслеживала PR, CI и ревью.",
		"Если правки затронули UI (components/desktop и др.), перед сдачей на контроль пройди изменённый сценарий.",
		"Выкати изменения на тестнет и убедись, что сборка, деплой и функциональность работают.",
		"Выкати проверенный релиз в продакшн. Перед стартом убедись, что версия проверена на тестнете.",
		"<kandev-system>hidden</kandev-system>\n## Workflow instructions\nrules\n<!-- /workflow-instructions -->\n\nРеализуй утверждённую спецификацию OpenSpec из папки.",
	}
	for _, p := range prompts {
		if got := extractCleanUserMessage(p, ""); got != "" {
			t.Errorf("extractCleanUserMessage(%q) = %q, want empty", p, got)
		}
	}

	userMsg := "Нужно добавить фильтрацию автопромптов этапов OpenSpec"
	if got := extractCleanUserMessage(userMsg, ""); got != userMsg {
		t.Fatalf("extractCleanUserMessage(userMsg) = %q, want %q", got, userMsg)
	}
}

func TestFormatTaskTitleWithIssue_StripsForeignAndDuplicateBrackets(t *testing.T) {
	cases := []struct {
		name    string
		compID  string
		issueID string
		title   string
		want    string
	}{
		{
			name:    "plain title",
			compID:  "84",
			issueID: "FD9-1",
			title:   "Управление версиями",
			want:    "[#84][FD9-1] Управление версиями",
		},
		{
			name:    "replaces foreign component and issue prefix instead of stacking",
			compID:  "84",
			issueID: "FD9-1",
			title:   "[#82][7A2-1] Управление версиями",
			want:    "[#84][FD9-1] Управление версиями",
		},
		{
			name:    "collapses already duplicated prefixes",
			compID:  "84",
			issueID: "FD9-1",
			title:   "[#82][7A2-1] [#84][FD9-1] Управление версиями",
			want:    "[#84][FD9-1] Управление версиями",
		},
		{
			name:    "idempotent on canonical title",
			compID:  "84",
			issueID: "FD9-1",
			title:   "[#84][FD9-1] Управление версиями",
			want:    "[#84][FD9-1] Управление версиями",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := formatTaskTitleWithIssue(tc.compID, tc.issueID, tc.title); got != tc.want {
				t.Fatalf("formatTaskTitleWithIssue(%q, %q, %q) = %q, want %q", tc.compID, tc.issueID, tc.title, got, tc.want)
			}
		})
	}
}

func TestCreateIssueInBlago_RebindsWhenComponentChanges(t *testing.T) {
	host := &pluginTestHost{
		workflows: []pluginsdk.Workflow{{ID: "wf-1", WorkspaceID: "ws-1", Name: "По спецификации"}},
		tasks: map[string]pluginsdk.Task{
			"task-rebind-1": {
				ID:          "task-rebind-1",
				WorkspaceID: "ws-1",
				WorkflowID:  "wf-1",
				Title:       "[#82][7A2-1] Управление версиями",
			},
		},
	}
	p, _, _, _ := setupTestPluginWithFakeBlago(t, `echo FD9-1`, "IN_PROGRESS")
	ctx := context.Background()
	if err := p.store.UpdateUserAccess(ctx, "default-user", []string{"7"}, []string{"82", "84"}, ""); err != nil {
		t.Fatal(err)
	}
	if err := p.store.UpsertComponent(ctx, Component{BlagoID: "82", ProjectBlagoID: "7", Title: "Конвейер разработки v1.1"}); err != nil {
		t.Fatal(err)
	}
	if err := p.store.UpsertComponent(ctx, Component{BlagoID: "84", ProjectBlagoID: "7", Title: "Конвейер разработки v1.1"}); err != nil {
		t.Fatal(err)
	}
	if err := p.store.AddComponentTask(ctx, ComponentTask{TaskID: "task-rebind-1", ComponentBlagoID: "82", Title: "[#82][7A2-1] Управление версиями", WorkflowID: "wf-1"}); err != nil {
		t.Fatal(err)
	}
	if err := p.store.UpsertTaskLink(ctx, TaskLink{Kind: "component", BlagoID: "82", TaskID: "task-rebind-1"}); err != nil {
		t.Fatal(err)
	}
	if err := p.store.UpsertTaskLink(ctx, TaskLink{Kind: "issue", BlagoID: "7A2-1", TaskID: "task-rebind-1"}); err != nil {
		t.Fatal(err)
	}
	p.SetHost(host)

	gotIssueID, _, err := p.CreateIssueInBlago(ctx, "default-user", "ws-1", "84", "Управление версиями", "Описание", false, "task-rebind-1")
	if err != nil {
		t.Fatalf("CreateIssueInBlago error: %v", err)
	}
	if gotIssueID != "FD9-1" {
		t.Fatalf("issue id = %q, want FD9-1 (must not reuse 7A2-1 from component 82)", gotIssueID)
	}
	if got := host.tasks["task-rebind-1"].Title; got != "[#84][FD9-1] Управление версиями" {
		t.Fatalf("task title = %q, want single clean prefix", got)
	}
	ct, _ := p.store.GetComponentTaskByTaskID(ctx, "task-rebind-1")
	if ct == nil || ct.ComponentBlagoID != "84" {
		t.Fatalf("component_task = %+v, want component 84", ct)
	}
	if oldLink, _ := p.store.GetTaskLink(ctx, "issue", "7A2-1"); oldLink != nil {
		t.Fatalf("stale issue link 7A2-1 should have been removed, got %+v", oldLink)
	}
	if oldCompLink, _ := p.store.GetTaskLink(ctx, "component", "82"); oldCompLink != nil {
		t.Fatalf("stale component link 82 should have been removed, got %+v", oldCompLink)
	}
	newLink, _ := p.store.GetIssueLinkByTaskID(ctx, "task-rebind-1")
	if newLink == nil || newLink.BlagoID != "FD9-1" {
		t.Fatalf("issue link = %+v, want FD9-1", newLink)
	}
}

func TestMaybeAutoTitleComponentTask_RespectsManualRebindInTitle(t *testing.T) {
	host := &pluginTestHost{
		workflows: []pluginsdk.Workflow{{ID: "wf-1", WorkspaceID: "ws-1", Name: "По спецификации"}},
		tasks: map[string]pluginsdk.Task{
			"task-manual-rebind": {
				ID:          "task-manual-rebind",
				WorkspaceID: "ws-1",
				WorkflowID:  "wf-1",
				Title:       "[#84][FD9-1] Управление версиями",
			},
		},
	}
	p, _, _, _ := setupTestPluginWithFakeBlago(t, `echo SHOULD_NOT_RUN`, "IN_PROGRESS")
	ctx := context.Background()
	comp82 := Component{BlagoID: "82", ProjectBlagoID: "7", Title: "Конвейер разработки v1.1"}
	comp84 := Component{BlagoID: "84", ProjectBlagoID: "7", Title: "Конвейер разработки v1.1"}
	_ = p.store.UpsertComponent(ctx, comp82)
	_ = p.store.UpsertComponent(ctx, comp84)
	_ = p.store.AddComponentTask(ctx, ComponentTask{TaskID: "task-manual-rebind", ComponentBlagoID: "82", Title: "[#82][7A2-1] Управление версиями", WorkflowID: "wf-1"})
	_ = p.store.UpsertTaskLink(ctx, TaskLink{Kind: "component", BlagoID: "82", TaskID: "task-manual-rebind"})
	_ = p.store.UpsertTaskLink(ctx, TaskLink{Kind: "issue", BlagoID: "7A2-1", TaskID: "task-manual-rebind"})
	p.SetHost(host)

	taskCopy := host.tasks["task-manual-rebind"]
	updated := p.maybeAutoTitleComponentTask(ctx, &comp82, &taskCopy, "")
	if updated != "" {
		t.Fatalf("expected no title overwrite when manually rebound to #84/FD9-1, got %q", updated)
	}
	if got := host.tasks["task-manual-rebind"].Title; got != "[#84][FD9-1] Управление версиями" {
		t.Fatalf("title mutated to %q", got)
	}
	ct, _ := p.store.GetComponentTaskByTaskID(ctx, "task-manual-rebind")
	if ct == nil || ct.ComponentBlagoID != "84" {
		t.Fatalf("expected component_task rebound to 84, got %+v", ct)
	}
	link, _ := p.store.GetIssueLinkByTaskID(ctx, "task-manual-rebind")
	if link == nil || link.BlagoID != "FD9-1" {
		t.Fatalf("expected issue link rebound to FD9-1, got %+v", link)
	}
	if oldLink, _ := p.store.GetTaskLink(ctx, "issue", "7A2-1"); oldLink != nil {
		t.Fatalf("expected stale 7A2-1 link deleted, got %+v", oldLink)
	}
}
