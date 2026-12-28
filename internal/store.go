package internal

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"
	_ "modernc.org/sqlite"
)

var (
	ErrNotFound     = errors.New("not found")
	ErrAccessDenied = errors.New("access denied")
)

type Store struct {
	db *sql.DB
}

const schemaSQL = `
CREATE TABLE IF NOT EXISTS projects (
	blago_id TEXT PRIMARY KEY,
	blago_hash TEXT NOT NULL DEFAULT '',
	title TEXT NOT NULL,
	description TEXT NOT NULL DEFAULT '',
	status TEXT NOT NULL DEFAULT 'ACTIVE',
	slug TEXT NOT NULL DEFAULT '',
	dir_path TEXT NOT NULL DEFAULT '',
	updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS components (
	blago_id TEXT PRIMARY KEY,
	blago_hash TEXT NOT NULL DEFAULT '',
	project_blago_id TEXT NOT NULL,
	title TEXT NOT NULL,
	description TEXT NOT NULL DEFAULT '',
	status TEXT NOT NULL DEFAULT 'ACTIVE',
	slug TEXT NOT NULL DEFAULT '',
	dir_path TEXT NOT NULL DEFAULT '',
	repo_ids_json TEXT NOT NULL DEFAULT '[]',
	root_task_id TEXT NOT NULL DEFAULT '',
	master_time_issue_id TEXT NOT NULL DEFAULT '',
	updated_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_components_project ON components(project_blago_id);

CREATE TABLE IF NOT EXISTS artifacts (
	id TEXT PRIMARY KEY,
	scope TEXT NOT NULL,
	scope_id TEXT NOT NULL,
	blago_req_id TEXT NOT NULL DEFAULT '',
	kind TEXT NOT NULL DEFAULT 'other',
	title TEXT NOT NULL,
	file_path TEXT NOT NULL UNIQUE,
	publish_mode TEXT NOT NULL DEFAULT 'manual',
	publish_status TEXT NOT NULL DEFAULT 'published',
	updated_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_artifacts_scope ON artifacts(scope, scope_id);

CREATE TABLE IF NOT EXISTS user_accounts (
	user_id TEXT PRIMARY KEY,
	blago_username TEXT NOT NULL DEFAULT '',
	blago_coopname TEXT NOT NULL DEFAULT 'voskhod',
	blago_env TEXT NOT NULL DEFAULT 'production',
	blago_dir TEXT NOT NULL DEFAULT '',
	session_status TEXT NOT NULL DEFAULT 'unlinked',
	allowed_project_ids TEXT NOT NULL DEFAULT '[]',
	allowed_component_ids TEXT NOT NULL DEFAULT '[]',
	last_pull_at TEXT NOT NULL DEFAULT '',
	last_error TEXT NOT NULL DEFAULT '',
	linked_at TEXT NOT NULL DEFAULT '',
	updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS master_time_logs (
	id TEXT PRIMARY KEY,
	component_blago_id TEXT NOT NULL,
	user_id TEXT NOT NULL DEFAULT '',
	task_id TEXT NOT NULL DEFAULT '',
	blago_issue_id TEXT NOT NULL DEFAULT '',
	started_at TEXT NOT NULL,
	stopped_at TEXT NOT NULL DEFAULT '',
	minutes INTEGER NOT NULL DEFAULT 0,
	note TEXT NOT NULL DEFAULT '',
	synced_to_blago INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX IF NOT EXISTS idx_master_time_comp ON master_time_logs(component_blago_id);
CREATE INDEX IF NOT EXISTS idx_master_time_user_started ON master_time_logs(user_id, started_at);

CREATE TABLE IF NOT EXISTS task_links (
	kind TEXT NOT NULL,
	blago_id TEXT NOT NULL,
	task_id TEXT NOT NULL,
	parent_id TEXT NOT NULL DEFAULT '',
	updated_at TEXT NOT NULL,
	PRIMARY KEY (kind, blago_id)
);
CREATE INDEX IF NOT EXISTS idx_task_links_task ON task_links(task_id);

CREATE TABLE IF NOT EXISTS component_tasks (
	task_id TEXT PRIMARY KEY,
	component_blago_id TEXT NOT NULL,
	title TEXT NOT NULL DEFAULT '',
	workflow_id TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_component_tasks_comp ON component_tasks(component_blago_id);

CREATE TABLE IF NOT EXISTS master_shifts (
	id TEXT PRIMARY KEY,
	user_id TEXT NOT NULL,
	started_at TEXT NOT NULL,
	stopped_at TEXT NOT NULL DEFAULT '',
	auto_stop_at TEXT NOT NULL DEFAULT '',
	source TEXT NOT NULL DEFAULT 'manual',
	total_minutes INTEGER NOT NULL DEFAULT 0,
	note TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS idx_master_shifts_user ON master_shifts(user_id, stopped_at);
CREATE INDEX IF NOT EXISTS idx_master_shifts_user_started ON master_shifts(user_id, started_at);

CREATE TABLE IF NOT EXISTS master_shift_activity (
	shift_id TEXT NOT NULL,
	component_blago_id TEXT NOT NULL,
	events_count INTEGER NOT NULL DEFAULT 1,
	last_event_at TEXT NOT NULL,
	PRIMARY KEY (shift_id, component_blago_id)
);

CREATE TABLE IF NOT EXISTS master_shift_task_activity (
	shift_id TEXT NOT NULL,
	activity_key TEXT NOT NULL,
	component_blago_id TEXT NOT NULL,
	task_id TEXT NOT NULL DEFAULT '',
	blago_issue_id TEXT NOT NULL DEFAULT '',
	events_count INTEGER NOT NULL DEFAULT 1,
	last_event_at TEXT NOT NULL,
	PRIMARY KEY (shift_id, activity_key)
);
CREATE INDEX IF NOT EXISTS idx_master_shift_task_act_shift ON master_shift_task_activity(shift_id);

CREATE TABLE IF NOT EXISTS master_schedules (
	user_id TEXT PRIMARY KEY,
	enabled INTEGER NOT NULL DEFAULT 1,
	timezone TEXT NOT NULL DEFAULT 'Europe/Moscow',
	max_daily_minutes INTEGER NOT NULL DEFAULT 480,
	days_json TEXT NOT NULL DEFAULT '{}',
	paused_until TEXT NOT NULL DEFAULT '',
	updated_at TEXT NOT NULL
);
`

func OpenStore(dataDir string) (*Store, error) {
	dbPath := filepath.Join(dataDir, "blago.db")
	db, err := sql.Open("sqlite", dbPath+"?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)")
	if err != nil {
		return nil, fmt.Errorf("open sqlite %s: %w", dbPath, err)
	}
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(schemaSQL); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("init schema: %w", err)
	}
	if err := ensureTableColumn(db, "master_shifts", "auto_stop_at", "TEXT NOT NULL DEFAULT ''"); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("migrate master_shifts.auto_stop_at: %w", err)
	}
	if err := ensureTableColumn(db, "master_shifts", "source", "TEXT NOT NULL DEFAULT 'manual'"); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("migrate master_shifts.source: %w", err)
	}
	if err := ensureTableColumn(db, "master_time_logs", "task_id", "TEXT NOT NULL DEFAULT ''"); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("migrate master_time_logs.task_id: %w", err)
	}
	return &Store{db: db}, nil
}

func ensureTableColumn(db *sql.DB, table, column, colDef string) error {
	rows, err := db.Query(fmt.Sprintf("PRAGMA table_info(%s)", table))
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var cid int
		var name, ctype string
		var notnull, pk int
		var dflt sql.NullString
		if err := rows.Scan(&cid, &name, &ctype, &notnull, &dflt, &pk); err != nil {
			return err
		}
		if name == column {
			return nil
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	_, err = db.Exec(fmt.Sprintf("ALTER TABLE %s ADD COLUMN %s %s", table, column, colDef))
	return err
}

func (s *Store) Close() error {
	if s == nil || s.db == nil {
		return nil
	}
	return s.db.Close()
}

func (s *Store) UpsertProject(ctx context.Context, p Project) error {
	now := time.Now().UTC().Format(time.RFC3339)
	if p.UpdatedAt == "" {
		p.UpdatedAt = now
	}
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO projects (blago_id, blago_hash, title, description, status, slug, dir_path, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(blago_id) DO UPDATE SET
			blago_hash = excluded.blago_hash,
			title = excluded.title,
			description = excluded.description,
			status = excluded.status,
			slug = excluded.slug,
			dir_path = excluded.dir_path,
			updated_at = excluded.updated_at
	`, p.BlagoID, p.BlagoHash, p.Title, p.Description, p.Status, p.Slug, p.DirPath, p.UpdatedAt)
	return err
}

func (s *Store) UpsertComponent(ctx context.Context, c Component) error {
	now := time.Now().UTC().Format(time.RFC3339)
	if c.UpdatedAt == "" {
		c.UpdatedAt = now
	}
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO components (blago_id, blago_hash, project_blago_id, title, description, status, slug, dir_path, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(blago_id) DO UPDATE SET
			blago_hash = excluded.blago_hash,
			project_blago_id = excluded.project_blago_id,
			title = excluded.title,
			description = excluded.description,
			status = excluded.status,
			slug = excluded.slug,
			dir_path = excluded.dir_path,
			updated_at = excluded.updated_at
	`, c.BlagoID, c.BlagoHash, c.ProjectBlagoID, c.Title, c.Description, c.Status, c.Slug, c.DirPath, c.UpdatedAt)
	return err
}

func (s *Store) ListProjects(ctx context.Context, includeComponents bool) ([]Project, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT blago_id, blago_hash, title, description, status, slug, dir_path, updated_at
		FROM projects ORDER BY CAST(blago_id AS INTEGER), title
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Project
	for rows.Next() {
		var p Project
		if err := rows.Scan(&p.BlagoID, &p.BlagoHash, &p.Title, &p.Description, &p.Status, &p.Slug, &p.DirPath, &p.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	if includeComponents && len(out) > 0 {
		comps, err := s.ListComponents(ctx, "")
		if err == nil {
			byProj := map[string][]Component{}
			for _, c := range comps {
				byProj[c.ProjectBlagoID] = append(byProj[c.ProjectBlagoID], c)
			}
			for i := range out {
				out[i].Components = byProj[out[i].BlagoID]
				if out[i].Components == nil {
					out[i].Components = []Component{}
				}
			}
		}
	}
	if out == nil {
		out = []Project{}
	}
	return out, nil
}

func (s *Store) GetProject(ctx context.Context, blagoID string) (*Project, error) {
	var p Project
	err := s.db.QueryRowContext(ctx, `
		SELECT blago_id, blago_hash, title, description, status, slug, dir_path, updated_at
		FROM projects WHERE blago_id = ?
	`, blagoID).Scan(&p.BlagoID, &p.BlagoHash, &p.Title, &p.Description, &p.Status, &p.Slug, &p.DirPath, &p.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	p.Components, _ = s.ListComponents(ctx, blagoID)
	return &p, nil
}

func (s *Store) ListComponents(ctx context.Context, projectBlagoID string) ([]Component, error) {
	q := `SELECT blago_id, blago_hash, project_blago_id, title, description, status, slug, dir_path, repo_ids_json, root_task_id, master_time_issue_id, updated_at FROM components`
	var args []any
	if strings.TrimSpace(projectBlagoID) != "" {
		q += ` WHERE project_blago_id = ?`
		args = append(args, projectBlagoID)
	}
	q += ` ORDER BY CAST(blago_id AS INTEGER), title`
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Component
	for rows.Next() {
		var c Component
		var repoJSON string
		if err := rows.Scan(&c.BlagoID, &c.BlagoHash, &c.ProjectBlagoID, &c.Title, &c.Description, &c.Status, &c.Slug, &c.DirPath, &repoJSON, &c.RootTaskID, &c.MasterTimeIssueID, &c.UpdatedAt); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(repoJSON), &c.RepoIDs)
		if c.RepoIDs == nil {
			c.RepoIDs = []string{}
		}
		out = append(out, c)
	}
	if out == nil {
		out = []Component{}
	}
	return out, nil
}

func (s *Store) GetComponent(ctx context.Context, blagoID string) (*Component, error) {
	var c Component
	var repoJSON string
	err := s.db.QueryRowContext(ctx, `
		SELECT blago_id, blago_hash, project_blago_id, title, description, status, slug, dir_path, repo_ids_json, root_task_id, master_time_issue_id, updated_at
		FROM components WHERE blago_id = ?
	`, blagoID).Scan(&c.BlagoID, &c.BlagoHash, &c.ProjectBlagoID, &c.Title, &c.Description, &c.Status, &c.Slug, &c.DirPath, &repoJSON, &c.RootTaskID, &c.MasterTimeIssueID, &c.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	_ = json.Unmarshal([]byte(repoJSON), &c.RepoIDs)
	if c.RepoIDs == nil {
		c.RepoIDs = []string{}
	}
	return &c, nil
}

func (s *Store) UpdateComponentRepos(ctx context.Context, blagoID string, repoIDs []string) error {
	if repoIDs == nil {
		repoIDs = []string{}
	}
	b, _ := json.Marshal(repoIDs)
	_, err := s.db.ExecContext(ctx, `UPDATE components SET repo_ids_json = ?, updated_at = ? WHERE blago_id = ?`,
		string(b), time.Now().UTC().Format(time.RFC3339), blagoID)
	return err
}

func (s *Store) UpdateComponentRootTask(ctx context.Context, blagoID, taskID string) error {
	now := time.Now().UTC().Format(time.RFC3339)
	if _, err := s.db.ExecContext(ctx, `UPDATE components SET root_task_id = ?, updated_at = ? WHERE blago_id = ?`, taskID, now, blagoID); err != nil {
		return err
	}
	return s.UpsertTaskLink(ctx, TaskLink{Kind: "component", BlagoID: blagoID, TaskID: taskID, UpdatedAt: now})
}

func (s *Store) UpdateComponentMasterTimeIssue(ctx context.Context, blagoID, issueID string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE components SET master_time_issue_id = ?, updated_at = ? WHERE blago_id = ?`,
		issueID, time.Now().UTC().Format(time.RFC3339), blagoID)
	return err
}

func (s *Store) IsMasterTimeIssue(ctx context.Context, issueID string) bool {
	issueID = strings.TrimSpace(issueID)
	if issueID == "" {
		return false
	}
	var dummy int
	err := s.db.QueryRowContext(ctx, `SELECT 1 FROM components WHERE master_time_issue_id = ? LIMIT 1`, issueID).Scan(&dummy)
	return err == nil
}

func (s *Store) UpsertArtifact(ctx context.Context, a Artifact) error {
	if a.ID == "" {
		a.ID = uuid.NewString()
	}
	if a.UpdatedAt == "" {
		a.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	}
	if a.PublishMode == "" {
		a.PublishMode = "manual"
	}
	if a.PublishStatus == "" {
		a.PublishStatus = "published"
	}
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO artifacts (id, scope, scope_id, blago_req_id, kind, title, file_path, publish_mode, publish_status, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(file_path) DO UPDATE SET
			blago_req_id = CASE WHEN excluded.blago_req_id != '' THEN excluded.blago_req_id ELSE artifacts.blago_req_id END,
			kind = excluded.kind,
			title = excluded.title,
			publish_status = excluded.publish_status,
			updated_at = excluded.updated_at
	`, a.ID, a.Scope, a.ScopeID, a.BlagoReqID, a.Kind, a.Title, a.FilePath, a.PublishMode, a.PublishStatus, a.UpdatedAt)
	return err
}

func (s *Store) ListArtifacts(ctx context.Context, scope, scopeID string) ([]Artifact, error) {
	q := `SELECT id, scope, scope_id, blago_req_id, kind, title, file_path, publish_mode, publish_status, updated_at FROM artifacts WHERE 1=1`
	var args []any
	if scope != "" {
		q += ` AND scope = ?`
		args = append(args, scope)
	}
	if scopeID != "" {
		q += ` AND scope_id = ?`
		args = append(args, scopeID)
	}
	q += ` ORDER BY updated_at DESC, title ASC`
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Artifact
	for rows.Next() {
		var a Artifact
		if err := rows.Scan(&a.ID, &a.Scope, &a.ScopeID, &a.BlagoReqID, &a.Kind, &a.Title, &a.FilePath, &a.PublishMode, &a.PublishStatus, &a.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	if out == nil {
		out = []Artifact{}
	}
	return out, nil
}

func (s *Store) GetArtifact(ctx context.Context, idOrReqID string) (*Artifact, error) {
	var a Artifact
	err := s.db.QueryRowContext(ctx, `
		SELECT id, scope, scope_id, blago_req_id, kind, title, file_path, publish_mode, publish_status, updated_at
		FROM artifacts WHERE id = ? OR blago_req_id = ? LIMIT 1
	`, idOrReqID, idOrReqID).Scan(&a.ID, &a.Scope, &a.ScopeID, &a.BlagoReqID, &a.Kind, &a.Title, &a.FilePath, &a.PublishMode, &a.PublishStatus, &a.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &a, nil
}

func (s *Store) UpdateArtifactPublishStatus(ctx context.Context, id, status, blagoReqID string) error {
	_, err := s.db.ExecContext(ctx, `
		UPDATE artifacts SET publish_status = ?, blago_req_id = CASE WHEN ? != '' THEN ? ELSE blago_req_id END, updated_at = ?
		WHERE id = ?
	`, status, blagoReqID, blagoReqID, time.Now().UTC().Format(time.RFC3339), id)
	return err
}

// --- User Accounts ---

func (s *Store) GetUserAccount(ctx context.Context, userID string) (*UserAccount, error) {
	var u UserAccount
	var pJSON, cJSON string
	err := s.db.QueryRowContext(ctx, `
		SELECT user_id, blago_username, blago_coopname, blago_env, blago_dir, session_status,
		       allowed_project_ids, allowed_component_ids, last_pull_at, last_error, linked_at, updated_at
		FROM user_accounts WHERE user_id = ?
	`, userID).Scan(&u.UserID, &u.BlagoUsername, &u.BlagoCoopname, &u.BlagoEnv, &u.BlagoDir, &u.SessionStatus,
		&pJSON, &cJSON, &u.LastPullAt, &u.LastError, &u.LinkedAt, &u.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	_ = json.Unmarshal([]byte(pJSON), &u.AllowedProjectIDs)
	_ = json.Unmarshal([]byte(cJSON), &u.AllowedComponentIDs)
	return &u, nil
}

func (s *Store) ListActiveUserAccounts(ctx context.Context) ([]UserAccount, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT user_id, blago_username, blago_coopname, blago_env, blago_dir, session_status,
		       allowed_project_ids, allowed_component_ids, last_pull_at, last_error, linked_at, updated_at
		FROM user_accounts WHERE session_status = 'active' AND blago_dir != ''
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []UserAccount
	for rows.Next() {
		var u UserAccount
		var pJSON, cJSON string
		if err := rows.Scan(&u.UserID, &u.BlagoUsername, &u.BlagoCoopname, &u.BlagoEnv, &u.BlagoDir, &u.SessionStatus,
			&pJSON, &cJSON, &u.LastPullAt, &u.LastError, &u.LinkedAt, &u.UpdatedAt); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(pJSON), &u.AllowedProjectIDs)
		_ = json.Unmarshal([]byte(cJSON), &u.AllowedComponentIDs)
		out = append(out, u)
	}
	return out, nil
}

func (s *Store) UpsertUserAccount(ctx context.Context, u UserAccount) (*UserAccount, error) {
	now := time.Now().UTC().Format(time.RFC3339)
	if u.LinkedAt == "" {
		u.LinkedAt = now
	}
	u.UpdatedAt = now
	if u.BlagoCoopname == "" {
		u.BlagoCoopname = "voskhod"
	}
	if u.BlagoEnv == "" {
		u.BlagoEnv = "production"
	}
	if u.SessionStatus == "" {
		u.SessionStatus = "active"
	}
	pJSON, _ := json.Marshal(u.AllowedProjectIDs)
	if u.AllowedProjectIDs == nil {
		pJSON = []byte("[]")
	}
	cJSON, _ := json.Marshal(u.AllowedComponentIDs)
	if u.AllowedComponentIDs == nil {
		cJSON = []byte("[]")
	}
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO user_accounts (
			user_id, blago_username, blago_coopname, blago_env, blago_dir, session_status,
			allowed_project_ids, allowed_component_ids, last_pull_at, last_error, linked_at, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(user_id) DO UPDATE SET
			blago_username = excluded.blago_username,
			blago_coopname = excluded.blago_coopname,
			blago_env = excluded.blago_env,
			blago_dir = excluded.blago_dir,
			session_status = excluded.session_status,
			last_error = excluded.last_error,
			updated_at = excluded.updated_at
	`, u.UserID, u.BlagoUsername, u.BlagoCoopname, u.BlagoEnv, u.BlagoDir, u.SessionStatus,
		string(pJSON), string(cJSON), u.LastPullAt, u.LastError, u.LinkedAt, u.UpdatedAt)
	if err != nil {
		return nil, err
	}
	return s.GetUserAccount(ctx, u.UserID)
}

func (s *Store) UpdateUserAccess(ctx context.Context, userID string, projIDs, compIDs []string, lastErr string) error {
	now := time.Now().UTC().Format(time.RFC3339)
	pJSON, _ := json.Marshal(projIDs)
	if projIDs == nil {
		pJSON = []byte("[]")
	}
	cJSON, _ := json.Marshal(compIDs)
	if compIDs == nil {
		cJSON = []byte("[]")
	}
	_, err := s.db.ExecContext(ctx, `
		UPDATE user_accounts
		SET allowed_project_ids = ?, allowed_component_ids = ?, last_pull_at = ?, last_error = ?, updated_at = ?
		WHERE user_id = ?
	`, string(pJSON), string(cJSON), now, lastErr, now, userID)
	return err
}

func (s *Store) MarkUserSessionStatus(ctx context.Context, userID, status string) error {
	now := time.Now().UTC().Format(time.RFC3339)
	if status == "unlinked" {
		_, err := s.db.ExecContext(ctx, `
			UPDATE user_accounts SET session_status = ?, allowed_project_ids = '[]', allowed_component_ids = '[]', last_error = '', updated_at = ?
			WHERE user_id = ?
		`, status, now, userID)
		return err
	}
	_, err := s.db.ExecContext(ctx, `UPDATE user_accounts SET session_status = ?, updated_at = ? WHERE user_id = ?`, status, now, userID)
	return err
}

// --- Master Time Logs ---

func (s *Store) CreateMasterTimeLog(ctx context.Context, l MasterTimeLog) (*MasterTimeLog, error) {
	if l.ID == "" {
		l.ID = uuid.NewString()
	}
	synced := 0
	if l.SyncedToBlago {
		synced = 1
	}
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO master_time_logs (id, component_blago_id, user_id, task_id, blago_issue_id, started_at, stopped_at, minutes, note, synced_to_blago)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, l.ID, l.ComponentBlagoID, l.UserID, l.TaskID, l.BlagoIssueID, l.StartedAt, l.StoppedAt, l.Minutes, l.Note, synced)
	if err != nil {
		return nil, err
	}
	return &l, nil
}

func (s *Store) FinishMasterTimeLog(ctx context.Context, id, issueID, stoppedAt string, minutes int, note string, synced bool) error {
	syncInt := 0
	if synced {
		syncInt = 1
	}
	_, err := s.db.ExecContext(ctx, `
		UPDATE master_time_logs SET blago_issue_id = ?, stopped_at = ?, minutes = ?, note = ?, synced_to_blago = ?
		WHERE id = ?
	`, issueID, stoppedAt, minutes, note, syncInt, id)
	return err
}

func (s *Store) UpdateMasterTimeLogSync(ctx context.Context, id, issueID string, synced bool) error {
	syncInt := 0
	if synced {
		syncInt = 1
	}
	_, err := s.db.ExecContext(ctx, `
		UPDATE master_time_logs SET blago_issue_id = ?, synced_to_blago = ?
		WHERE id = ?
	`, issueID, syncInt, id)
	return err
}

func (s *Store) ListMasterTimeLogs(ctx context.Context, componentBlagoID string) ([]MasterTimeLog, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, component_blago_id, user_id, task_id, blago_issue_id, started_at, stopped_at, minutes, note, synced_to_blago
		FROM master_time_logs WHERE component_blago_id = ? ORDER BY started_at DESC
	`, componentBlagoID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []MasterTimeLog
	for rows.Next() {
		var l MasterTimeLog
		var syncInt int
		if err := rows.Scan(&l.ID, &l.ComponentBlagoID, &l.UserID, &l.TaskID, &l.BlagoIssueID, &l.StartedAt, &l.StoppedAt, &l.Minutes, &l.Note, &syncInt); err != nil {
			return nil, err
		}
		l.SyncedToBlago = syncInt == 1
		out = append(out, l)
	}
	if out == nil {
		out = []MasterTimeLog{}
	}
	return out, nil
}

func (s *Store) GetActiveMasterTimeLog(ctx context.Context, componentBlagoID string) (*MasterTimeLog, error) {
	q := `SELECT id, component_blago_id, user_id, task_id, blago_issue_id, started_at, stopped_at, minutes, note, synced_to_blago FROM master_time_logs WHERE stopped_at = ''`
	var args []any
	if componentBlagoID != "" {
		q += ` AND component_blago_id = ?`
		args = append(args, componentBlagoID)
	}
	q += ` ORDER BY started_at DESC LIMIT 1`
	var l MasterTimeLog
	var syncInt int
	err := s.db.QueryRowContext(ctx, q, args...).Scan(&l.ID, &l.ComponentBlagoID, &l.UserID, &l.TaskID, &l.BlagoIssueID, &l.StartedAt, &l.StoppedAt, &l.Minutes, &l.Note, &syncInt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	l.SyncedToBlago = syncInt == 1
	return &l, nil
}

func (s *Store) GetMasterTimeLogByID(ctx context.Context, id string) (*MasterTimeLog, error) {
	var l MasterTimeLog
	var syncInt int
	err := s.db.QueryRowContext(ctx, `
		SELECT id, component_blago_id, user_id, task_id, blago_issue_id, started_at, stopped_at, minutes, note, synced_to_blago
		FROM master_time_logs WHERE id = ?
	`, id).Scan(&l.ID, &l.ComponentBlagoID, &l.UserID, &l.TaskID, &l.BlagoIssueID, &l.StartedAt, &l.StoppedAt, &l.Minutes, &l.Note, &syncInt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	l.SyncedToBlago = syncInt == 1
	return &l, nil
}

func (s *Store) ListMasterTimeLogsByUser(ctx context.Context, userID, sinceRFC3339 string, limit int) ([]MasterTimeLog, error) {
	q := `SELECT id, component_blago_id, user_id, task_id, blago_issue_id, started_at, stopped_at, minutes, note, synced_to_blago FROM master_time_logs WHERE user_id = ?`
	args := []any{userID}
	if sinceRFC3339 != "" {
		q += ` AND (started_at >= ? OR stopped_at = '')`
		args = append(args, sinceRFC3339)
	}
	q += ` ORDER BY started_at DESC, id DESC`
	if limit > 0 {
		q += ` LIMIT ?`
		args = append(args, limit)
	}
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]MasterTimeLog, 0)
	for rows.Next() {
		var l MasterTimeLog
		var syncInt int
		if err := rows.Scan(&l.ID, &l.ComponentBlagoID, &l.UserID, &l.TaskID, &l.BlagoIssueID, &l.StartedAt, &l.StoppedAt, &l.Minutes, &l.Note, &syncInt); err != nil {
			return nil, err
		}
		l.SyncedToBlago = syncInt == 1
		out = append(out, l)
	}
	return out, rows.Err()
}

// --- Task Links (Component <-> Root Task, Issue <-> Subtask) ---

func (s *Store) UpsertTaskLink(ctx context.Context, link TaskLink) error {
	if link.UpdatedAt == "" {
		link.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	}
	if link.TaskID != "" && (link.Kind == "issue" || link.Kind == "component") {
		if _, err := s.db.ExecContext(ctx, `
			DELETE FROM task_links
			WHERE kind = ? AND task_id = ? AND blago_id != ?
		`, link.Kind, link.TaskID, link.BlagoID); err != nil {
			return err
		}
	}
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO task_links (kind, blago_id, task_id, parent_id, updated_at)
		VALUES (?, ?, ?, ?, ?)
		ON CONFLICT(kind, blago_id) DO UPDATE SET
			task_id = excluded.task_id,
			parent_id = excluded.parent_id,
			updated_at = excluded.updated_at
	`, link.Kind, link.BlagoID, link.TaskID, link.ParentID, link.UpdatedAt)
	return err
}

func (s *Store) GetTaskLink(ctx context.Context, kind, blagoID string) (*TaskLink, error) {
	var l TaskLink
	err := s.db.QueryRowContext(ctx, `
		SELECT kind, blago_id, task_id, parent_id, updated_at
		FROM task_links WHERE kind = ? AND blago_id = ?
	`, kind, blagoID).Scan(&l.Kind, &l.BlagoID, &l.TaskID, &l.ParentID, &l.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &l, nil
}

func (s *Store) GetTaskLinkByTaskID(ctx context.Context, taskID string) (*TaskLink, error) {
	var l TaskLink
	err := s.db.QueryRowContext(ctx, `
		SELECT kind, blago_id, task_id, parent_id, updated_at
		FROM task_links WHERE task_id = ?
		ORDER BY CASE WHEN kind = 'issue' THEN 0 ELSE 1 END, updated_at DESC
		LIMIT 1
	`, taskID).Scan(&l.Kind, &l.BlagoID, &l.TaskID, &l.ParentID, &l.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &l, nil
}

func (s *Store) GetIssueLinkByTaskID(ctx context.Context, taskID string) (*TaskLink, error) {
	var l TaskLink
	err := s.db.QueryRowContext(ctx, `
		SELECT kind, blago_id, task_id, parent_id, updated_at
		FROM task_links WHERE kind = 'issue' AND task_id = ?
		ORDER BY updated_at DESC LIMIT 1
	`, taskID).Scan(&l.Kind, &l.BlagoID, &l.TaskID, &l.ParentID, &l.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &l, nil
}

func (s *Store) ListIssueLinksMap(ctx context.Context) map[string]string {
	out := map[string]string{}
	rows, err := s.db.QueryContext(ctx, `SELECT blago_id, task_id FROM task_links WHERE kind = 'issue'`)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var bid, tid string
		if rows.Scan(&bid, &tid) == nil {
			out[bid] = tid
		}
	}
	return out
}

func (s *Store) ListTaskIssueIDsMap(ctx context.Context) map[string]string {
	out := map[string]string{}
	rows, err := s.db.QueryContext(ctx, `SELECT task_id, blago_id FROM task_links WHERE kind = 'issue'`)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var tid, bid string
		if rows.Scan(&tid, &bid) == nil {
			out[tid] = bid
		}
	}
	return out
}

func (s *Store) AddComponentTask(ctx context.Context, ct ComponentTask) error {
	if ct.CreatedAt == "" {
		ct.CreatedAt = time.Now().UTC().Format(time.RFC3339)
	}
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO component_tasks (task_id, component_blago_id, title, workflow_id, created_at)
		VALUES (?, ?, ?, ?, ?)
		ON CONFLICT(task_id) DO UPDATE SET
			component_blago_id = CASE WHEN excluded.component_blago_id != '' THEN excluded.component_blago_id ELSE component_tasks.component_blago_id END,
			title = CASE WHEN excluded.title != '' THEN excluded.title ELSE component_tasks.title END,
			workflow_id = CASE WHEN excluded.workflow_id != '' THEN excluded.workflow_id ELSE component_tasks.workflow_id END
	`, ct.TaskID, ct.ComponentBlagoID, ct.Title, ct.WorkflowID, ct.CreatedAt)
	return err
}

func (s *Store) ListComponentTasks(ctx context.Context, componentBlagoID string) ([]ComponentTask, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT task_id, component_blago_id, title, workflow_id, created_at
		FROM component_tasks
		WHERE component_blago_id = ?
		ORDER BY created_at DESC
	`, componentBlagoID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]ComponentTask, 0)
	for rows.Next() {
		var ct ComponentTask
		if err := rows.Scan(&ct.TaskID, &ct.ComponentBlagoID, &ct.Title, &ct.WorkflowID, &ct.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, ct)
	}
	return out, rows.Err()
}

func (s *Store) GetComponentTaskByTaskID(ctx context.Context, taskID string) (*ComponentTask, error) {
	var ct ComponentTask
	err := s.db.QueryRowContext(ctx, `
		SELECT task_id, component_blago_id, title, workflow_id, created_at
		FROM component_tasks WHERE task_id = ?
	`, taskID).Scan(&ct.TaskID, &ct.ComponentBlagoID, &ct.Title, &ct.WorkflowID, &ct.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &ct, nil
}

func (s *Store) DeleteTaskLinksByTaskID(ctx context.Context, taskID string) error {
	taskID = strings.TrimSpace(taskID)
	if taskID == "" {
		return nil
	}
	_, err := s.db.ExecContext(ctx, `DELETE FROM task_links WHERE task_id = ?`, taskID)
	return err
}

func (s *Store) DeleteComponentTask(ctx context.Context, taskID string) error {
	taskID = strings.TrimSpace(taskID)
	if taskID == "" {
		return nil
	}
	if _, err := s.db.ExecContext(ctx, `DELETE FROM component_tasks WHERE task_id = ?`, taskID); err != nil {
		return err
	}
	_, err := s.db.ExecContext(ctx, `UPDATE components SET root_task_id = '' WHERE root_task_id = ?`, taskID)
	return err
}

func (s *Store) GetActiveShift(ctx context.Context, userID string) (*MasterShift, error) {
	var sh MasterShift
	var row *sql.Row
	if userID != "" {
		row = s.db.QueryRowContext(ctx, `
			SELECT id, user_id, started_at, stopped_at, auto_stop_at, source, total_minutes, note
			FROM master_shifts WHERE user_id = ? AND stopped_at = ''
			ORDER BY started_at DESC LIMIT 1
		`, userID)
	} else {
		row = s.db.QueryRowContext(ctx, `
			SELECT id, user_id, started_at, stopped_at, auto_stop_at, source, total_minutes, note
			FROM master_shifts WHERE stopped_at = ''
			ORDER BY started_at DESC LIMIT 1
		`)
	}
	err := row.Scan(&sh.ID, &sh.UserID, &sh.StartedAt, &sh.StoppedAt, &sh.AutoStopAt, &sh.Source, &sh.TotalMinutes, &sh.Note)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &sh, nil
}

func (s *Store) ListActiveShifts(ctx context.Context) ([]MasterShift, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, user_id, started_at, stopped_at, auto_stop_at, source, total_minutes, note
		FROM master_shifts WHERE stopped_at = ''
		ORDER BY started_at ASC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]MasterShift, 0)
	for rows.Next() {
		var sh MasterShift
		if err := rows.Scan(&sh.ID, &sh.UserID, &sh.StartedAt, &sh.StoppedAt, &sh.AutoStopAt, &sh.Source, &sh.TotalMinutes, &sh.Note); err != nil {
			return nil, err
		}
		out = append(out, sh)
	}
	return out, rows.Err()
}

func (s *Store) CreateShift(ctx context.Context, sh MasterShift) (*MasterShift, error) {
	if sh.ID == "" {
		sh.ID = "sh-" + uuid.NewString()
	}
	if sh.Source == "" {
		sh.Source = "manual"
	}
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO master_shifts (id, user_id, started_at, stopped_at, auto_stop_at, source, total_minutes, note)
		VALUES (?, ?, ?, '', ?, ?, 0, '')
	`, sh.ID, sh.UserID, sh.StartedAt, sh.AutoStopAt, sh.Source)
	if err != nil {
		return nil, err
	}
	return &sh, nil
}

func (s *Store) UpdateShiftAutoStop(ctx context.Context, shiftID, autoStopAt string) error {
	_, err := s.db.ExecContext(ctx, `
		UPDATE master_shifts SET auto_stop_at = ? WHERE id = ? AND stopped_at = ''
	`, autoStopAt, shiftID)
	return err
}

func (s *Store) FinishShift(ctx context.Context, shiftID, stoppedAt string, totalMinutes int, note string) error {
	_, err := s.db.ExecContext(ctx, `
		UPDATE master_shifts SET stopped_at = ?, total_minutes = ?, note = ? WHERE id = ?
	`, stoppedAt, totalMinutes, note, shiftID)
	return err
}

func (s *Store) SumFinishedShiftMinutesInRange(ctx context.Context, userID, startRFC3339, endRFC3339 string) (int, error) {
	var total sql.NullInt64
	err := s.db.QueryRowContext(ctx, `
		SELECT COALESCE(SUM(total_minutes), 0)
		FROM master_shifts
		WHERE user_id = ? AND stopped_at != '' AND started_at >= ? AND started_at < ?
	`, userID, startRFC3339, endRFC3339).Scan(&total)
	if err != nil {
		return 0, err
	}
	return int(total.Int64), nil
}

func (s *Store) GetMasterSchedule(ctx context.Context, userID string) (*MasterSchedule, error) {
	var sched MasterSchedule
	var enabledInt int
	var daysJSON string
	err := s.db.QueryRowContext(ctx, `
		SELECT user_id, enabled, timezone, max_daily_minutes, days_json, paused_until, updated_at
		FROM master_schedules WHERE user_id = ?
	`, userID).Scan(&sched.UserID, &enabledInt, &sched.Timezone, &sched.MaxDailyMinutes, &daysJSON, &sched.PausedUntil, &sched.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	sched.Enabled = enabledInt == 1
	sched.Days = make(map[string]MasterScheduleDay)
	_ = json.Unmarshal([]byte(daysJSON), &sched.Days)
	return &sched, nil
}

func (s *Store) UpsertMasterSchedule(ctx context.Context, sched MasterSchedule) (*MasterSchedule, error) {
	if sched.UpdatedAt == "" {
		sched.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	}
	if sched.Days == nil {
		sched.Days = map[string]MasterScheduleDay{}
	}
	daysBytes, err := json.Marshal(sched.Days)
	if err != nil {
		return nil, err
	}
	enabledInt := 0
	if sched.Enabled {
		enabledInt = 1
	}
	_, err = s.db.ExecContext(ctx, `
		INSERT INTO master_schedules (user_id, enabled, timezone, max_daily_minutes, days_json, paused_until, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(user_id) DO UPDATE SET
			enabled = excluded.enabled,
			timezone = excluded.timezone,
			max_daily_minutes = excluded.max_daily_minutes,
			days_json = excluded.days_json,
			paused_until = excluded.paused_until,
			updated_at = excluded.updated_at
	`, sched.UserID, enabledInt, sched.Timezone, sched.MaxDailyMinutes, string(daysBytes), sched.PausedUntil, sched.UpdatedAt)
	if err != nil {
		return nil, err
	}
	return s.GetMasterSchedule(ctx, sched.UserID)
}

func (s *Store) ListMasterSchedules(ctx context.Context) ([]MasterSchedule, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT user_id, enabled, timezone, max_daily_minutes, days_json, paused_until, updated_at
		FROM master_schedules
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]MasterSchedule, 0)
	for rows.Next() {
		var sched MasterSchedule
		var enabledInt int
		var daysJSON string
		if err := rows.Scan(&sched.UserID, &enabledInt, &sched.Timezone, &sched.MaxDailyMinutes, &daysJSON, &sched.PausedUntil, &sched.UpdatedAt); err != nil {
			return nil, err
		}
		sched.Enabled = enabledInt == 1
		sched.Days = make(map[string]MasterScheduleDay)
		_ = json.Unmarshal([]byte(daysJSON), &sched.Days)
		out = append(out, sched)
	}
	return out, rows.Err()
}

func shiftActivityKey(componentBlagoID, taskID, blagoIssueID string) string {
	if id := strings.TrimSpace(blagoIssueID); id != "" {
		return "issue:" + id
	}
	if tid := strings.TrimSpace(taskID); tid != "" {
		return "task:" + tid
	}
	return "comp:" + strings.TrimSpace(componentBlagoID)
}

func (s *Store) RecordShiftActivity(ctx context.Context, shiftID, componentBlagoID string) error {
	return s.RecordShiftTaskActivity(ctx, shiftID, componentBlagoID, "", "")
}

func (s *Store) RecordShiftTaskActivity(ctx context.Context, shiftID, componentBlagoID, taskID, blagoIssueID string) error {
	componentBlagoID = strings.TrimSpace(componentBlagoID)
	taskID = strings.TrimSpace(taskID)
	blagoIssueID = strings.TrimSpace(blagoIssueID)
	key := shiftActivityKey(componentBlagoID, taskID, blagoIssueID)
	if key == "comp:" {
		return nil
	}
	now := time.Now().UTC().Format(time.RFC3339)
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO master_shift_task_activity (shift_id, activity_key, component_blago_id, task_id, blago_issue_id, events_count, last_event_at)
		VALUES (?, ?, ?, ?, ?, 1, ?)
		ON CONFLICT(shift_id, activity_key) DO UPDATE SET
			events_count = master_shift_task_activity.events_count + 1,
			last_event_at = excluded.last_event_at,
			component_blago_id = CASE WHEN excluded.component_blago_id != '' THEN excluded.component_blago_id ELSE master_shift_task_activity.component_blago_id END,
			task_id = CASE WHEN excluded.task_id != '' THEN excluded.task_id ELSE master_shift_task_activity.task_id END,
			blago_issue_id = CASE WHEN excluded.blago_issue_id != '' THEN excluded.blago_issue_id ELSE master_shift_task_activity.blago_issue_id END
	`, shiftID, key, componentBlagoID, taskID, blagoIssueID, now)
	return err
}

func (s *Store) BindActiveShiftTaskActivityIssue(ctx context.Context, taskID, blagoIssueID string) error {
	taskID = strings.TrimSpace(taskID)
	blagoIssueID = strings.TrimSpace(blagoIssueID)
	if taskID == "" || blagoIssueID == "" {
		return nil
	}
	_, err := s.db.ExecContext(ctx, `
		UPDATE master_shift_task_activity
		SET blago_issue_id = ?
		WHERE task_id = ? AND blago_issue_id = ''
		  AND shift_id IN (SELECT id FROM master_shifts WHERE stopped_at = '')
	`, blagoIssueID, taskID)
	return err
}

func (s *Store) DeleteActiveShiftActivityForTaskOrIssue(ctx context.Context, taskID, blagoIssueID string) error {
	taskID = strings.TrimSpace(taskID)
	blagoIssueID = strings.TrimSpace(blagoIssueID)
	if taskID == "" && blagoIssueID == "" {
		return nil
	}
	var conds []string
	var args []any
	if taskID != "" {
		conds = append(conds, "task_id = ?")
		args = append(args, taskID)
	}
	if blagoIssueID != "" {
		conds = append(conds, "blago_issue_id = ?")
		args = append(args, blagoIssueID)
	}
	q := fmt.Sprintf(`
		DELETE FROM master_shift_task_activity
		WHERE (%s)
		  AND shift_id IN (SELECT id FROM master_shifts WHERE stopped_at = '')
	`, strings.Join(conds, " OR "))
	_, err := s.db.ExecContext(ctx, q, args...)
	return err
}

func (s *Store) ListShiftActivity(ctx context.Context, shiftID string) ([]ShiftActivityItem, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT activity_key, component_blago_id, task_id, blago_issue_id, events_count, last_event_at
		FROM master_shift_task_activity
		WHERE shift_id = ?
		ORDER BY events_count DESC, last_event_at DESC
	`, shiftID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]ShiftActivityItem, 0)
	for rows.Next() {
		var item ShiftActivityItem
		if err := rows.Scan(&item.ActivityKey, &item.ComponentBlagoID, &item.TaskID, &item.BlagoIssueID, &item.EventsCount, &item.LastEventAt); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(out) > 0 {
		return out, nil
	}
	// Legacy fallback for historical shifts recorded before task-level activity table existed.
	legRows, err := s.db.QueryContext(ctx, `
		SELECT component_blago_id, events_count, last_event_at
		FROM master_shift_activity
		WHERE shift_id = ?
		ORDER BY events_count DESC, last_event_at DESC
	`, shiftID)
	if err != nil {
		return nil, err
	}
	defer legRows.Close()
	for legRows.Next() {
		var item ShiftActivityItem
		if err := legRows.Scan(&item.ComponentBlagoID, &item.EventsCount, &item.LastEventAt); err != nil {
			return nil, err
		}
		item.ActivityKey = "comp:" + item.ComponentBlagoID
		out = append(out, item)
	}
	return out, legRows.Err()
}

func (s *Store) ListShiftsByUser(ctx context.Context, userID, sinceRFC3339 string, limit int) ([]MasterShift, error) {
	q := `SELECT id, user_id, started_at, stopped_at, auto_stop_at, source, total_minutes, note FROM master_shifts WHERE user_id = ?`
	args := []any{userID}
	if sinceRFC3339 != "" {
		q += ` AND (started_at >= ? OR stopped_at = '')`
		args = append(args, sinceRFC3339)
	}
	q += ` ORDER BY started_at DESC`
	if limit > 0 {
		q += ` LIMIT ?`
		args = append(args, limit)
	}
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]MasterShift, 0)
	for rows.Next() {
		var sh MasterShift
		if err := rows.Scan(&sh.ID, &sh.UserID, &sh.StartedAt, &sh.StoppedAt, &sh.AutoStopAt, &sh.Source, &sh.TotalMinutes, &sh.Note); err != nil {
			return nil, err
		}
		out = append(out, sh)
	}
	return out, rows.Err()
}

func (s *Store) ListShiftActivitiesForShifts(ctx context.Context, shiftIDs []string) (map[string][]ShiftActivityItem, error) {
	out := make(map[string][]ShiftActivityItem, len(shiftIDs))
	if len(shiftIDs) == 0 {
		return out, nil
	}
	const chunkSize = 200
	for start := 0; start < len(shiftIDs); start += chunkSize {
		end := start + chunkSize
		if end > len(shiftIDs) {
			end = len(shiftIDs)
		}
		chunk := shiftIDs[start:end]
		placeholders := make([]string, len(chunk))
		args := make([]any, len(chunk))
		for i, id := range chunk {
			placeholders[i] = "?"
			args[i] = id
		}
		inClause := strings.Join(placeholders, ",")

		q := fmt.Sprintf(`
			SELECT shift_id, activity_key, component_blago_id, task_id, blago_issue_id, events_count, last_event_at
			FROM master_shift_task_activity
			WHERE shift_id IN (%s)
			ORDER BY events_count DESC, last_event_at DESC
		`, inClause)
		rows, err := s.db.QueryContext(ctx, q, args...)
		if err != nil {
			return nil, err
		}
		hasTaskAct := make(map[string]bool)
		for rows.Next() {
			var sid string
			var item ShiftActivityItem
			if err := rows.Scan(&sid, &item.ActivityKey, &item.ComponentBlagoID, &item.TaskID, &item.BlagoIssueID, &item.EventsCount, &item.LastEventAt); err != nil {
				_ = rows.Close()
				return nil, err
			}
			hasTaskAct[sid] = true
			out[sid] = append(out[sid], item)
		}
		if err := rows.Err(); err != nil {
			_ = rows.Close()
			return nil, err
		}
		_ = rows.Close()

		// Legacy fallback for older shifts that only exist in master_shift_activity.
		missing := make([]any, 0)
		missingPH := make([]string, 0)
		for _, sid := range chunk {
			if !hasTaskAct[sid] {
				missing = append(missing, sid)
				missingPH = append(missingPH, "?")
			}
		}
		if len(missing) == 0 {
			continue
		}
		legQ := fmt.Sprintf(`
			SELECT shift_id, component_blago_id, events_count, last_event_at
			FROM master_shift_activity
			WHERE shift_id IN (%s)
			ORDER BY events_count DESC, last_event_at DESC
		`, strings.Join(missingPH, ","))
		legRows, err := s.db.QueryContext(ctx, legQ, missing...)
		if err != nil {
			return nil, err
		}
		for legRows.Next() {
			var sid string
			var item ShiftActivityItem
			if err := legRows.Scan(&sid, &item.ComponentBlagoID, &item.EventsCount, &item.LastEventAt); err != nil {
				_ = legRows.Close()
				return nil, err
			}
			item.ActivityKey = "comp:" + item.ComponentBlagoID
			out[sid] = append(out[sid], item)
		}
		if err := legRows.Err(); err != nil {
			_ = legRows.Close()
			return nil, err
		}
		_ = legRows.Close()
	}
	return out, nil
}
