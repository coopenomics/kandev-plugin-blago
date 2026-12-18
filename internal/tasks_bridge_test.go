package internal

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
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
