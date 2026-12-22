package internal

type Project struct {
	BlagoID     string      `json:"blago_id"`
	BlagoHash   string      `json:"blago_hash"`
	Title       string      `json:"title"`
	Description string      `json:"description"`
	Status      string      `json:"status"`
	Slug        string      `json:"slug"`
	DirPath     string      `json:"dir_path"`
	UpdatedAt   string      `json:"updated_at"`
	Components  []Component `json:"components,omitempty"`
}

type Component struct {
	BlagoID           string   `json:"blago_id"`
	BlagoHash         string   `json:"blago_hash"`
	ProjectBlagoID    string   `json:"project_blago_id"`
	Title             string   `json:"title"`
	Description       string   `json:"description"`
	Status            string   `json:"status"`
	Slug              string   `json:"slug"`
	DirPath           string   `json:"dir_path"`
	RepoIDs           []string `json:"repo_ids"`
	RootTaskID        string   `json:"root_task_id,omitempty"`
	MasterTimeIssueID string   `json:"master_time_issue_id,omitempty"`
	UpdatedAt         string   `json:"updated_at"`
}

type Artifact struct {
	ID            string `json:"id"`
	Scope         string `json:"scope"` // "project" | "component"
	ScopeID       string `json:"scope_id"`
	BlagoReqID    string `json:"blago_req_id,omitempty"`
	Kind          string `json:"kind"` // prd | arch | ux | bpmn | mermaid | file | other
	Title         string `json:"title"`
	FilePath      string `json:"file_path"`
	PublishMode   string `json:"publish_mode"`   // manual | auto
	PublishStatus string `json:"publish_status"` // published | pending_approval
	Content       string `json:"content,omitempty"`
	UpdatedAt     string `json:"updated_at"`
}

type BlagoIssue struct {
	ID          string `json:"id"`
	Hash        string `json:"hash,omitempty"`
	Title       string `json:"title"`
	Status      string `json:"status"`
	ProjectID   string `json:"project_id"`
	ComponentID string `json:"component_id"`
	FilePath    string `json:"file_path"`
	Description string `json:"description,omitempty"`
	SubtaskID   string `json:"subtask_id,omitempty"`
}

type BlagoSnapshot struct {
	Projects   []Project
	Components []Component
	Artifacts  []Artifact
	Issues     []BlagoIssue
}

type UserAccount struct {
	UserID              string   `json:"user_id"`
	BlagoUsername       string   `json:"blago_username"`
	BlagoCoopname       string   `json:"blago_coopname"`
	BlagoEnv            string   `json:"blago_env"`
	BlagoDir            string   `json:"blago_dir"`
	SessionStatus       string   `json:"session_status"` // active | expired | unlinked
	AllowedProjectIDs   []string `json:"allowed_project_ids"`
	AllowedComponentIDs []string `json:"allowed_component_ids"`
	LastPullAt          string   `json:"last_pull_at,omitempty"`
	LastError           string   `json:"last_error,omitempty"`
	LinkedAt            string   `json:"linked_at"`
	UpdatedAt           string   `json:"updated_at"`
}

type MasterTimeLog struct {
	ID               string `json:"id"`
	ComponentBlagoID string `json:"component_blago_id"`
	UserID           string `json:"user_id"`
	TaskID           string `json:"task_id,omitempty"`
	BlagoIssueID     string `json:"blago_issue_id"`
	BlagoIssueTitle  string `json:"blago_issue_title,omitempty"`
	BlagoIssueStatus string `json:"blago_issue_status,omitempty"`
	StartedAt        string `json:"started_at"`
	StoppedAt        string `json:"stopped_at"`
	Minutes          int    `json:"minutes"`
	Note             string `json:"note"`
	SyncedToBlago    bool   `json:"synced_to_blago"`
}

type MasterIssueTimeSummary struct {
	BlagoIssueID     string  `json:"blago_issue_id"`
	BlagoIssueTitle  string  `json:"blago_issue_title,omitempty"`
	BlagoIssueStatus string  `json:"blago_issue_status,omitempty"`
	Minutes          int     `json:"minutes"`
	Hours            float64 `json:"hours"`
	SyncedMinutes    int     `json:"synced_minutes"`
	UnsyncedCount    int     `json:"unsynced_count"`
}

type MasterTimeSummary struct {
	ComponentBlagoID  string                   `json:"component_blago_id"`
	MasterTimeIssueID string                   `json:"master_time_issue_id,omitempty"`
	ActiveLog         *MasterTimeLog           `json:"active_log"`
	TotalMinutes      int                      `json:"total_minutes"`
	ByIssue           []MasterIssueTimeSummary `json:"by_issue,omitempty"`
	Logs              []MasterTimeLog          `json:"logs"`
}

type GlobalActiveTimer struct {
	ActiveLog          *MasterTimeLog      `json:"active_log,omitempty"`
	ActiveShift        *MasterShift        `json:"active_shift,omitempty"`
	Activities         []ShiftActivityItem `json:"activities,omitempty"`
	ComponentTitle     string              `json:"component_title,omitempty"`
	ProjectBlagoID     string              `json:"project_blago_id,omitempty"`
	ProjectTitle       string              `json:"project_title,omitempty"`
	Schedule           *MasterSchedule     `json:"schedule,omitempty"`
	ScheduleConfigured bool                `json:"schedule_configured"`
	WorkedTodayMinutes int                 `json:"worked_today_minutes"`
	IsPaused           bool                `json:"is_paused"`
	InWorkWindow       bool                `json:"in_work_window"`
	CurrentWindowEnd   string              `json:"current_window_end,omitempty"`
	NextAutoStartAt    string              `json:"next_auto_start_at,omitempty"`
	DailyLimitReached  bool                `json:"daily_limit_reached"`
}

type MasterScheduleDay struct {
	Enabled bool   `json:"enabled"`
	Start   string `json:"start"` // "HH:MM"
	End     string `json:"end"`   // "HH:MM"
}

type MasterSchedule struct {
	UserID          string                       `json:"user_id"`
	Enabled         bool                         `json:"enabled"`
	Timezone        string                       `json:"timezone"`
	MaxDailyMinutes int                          `json:"max_daily_minutes"`
	Days            map[string]MasterScheduleDay `json:"days"`
	PausedUntil     string                       `json:"paused_until,omitempty"`
	UpdatedAt       string                       `json:"updated_at,omitempty"`
}

type MasterShift struct {
	ID           string `json:"id"`
	UserID       string `json:"user_id"`
	StartedAt    string `json:"started_at"`
	StoppedAt    string `json:"stopped_at,omitempty"`
	AutoStopAt   string `json:"auto_stop_at,omitempty"`
	Source       string `json:"source,omitempty"` // "auto" | "manual"
	TotalMinutes int    `json:"total_minutes"`
	Note         string `json:"note,omitempty"`
}

type ShiftActivityItem struct {
	ActivityKey      string `json:"activity_key,omitempty"`
	ComponentBlagoID string `json:"component_blago_id"`
	ComponentTitle   string `json:"component_title,omitempty"`
	TaskID           string `json:"task_id,omitempty"`
	BlagoIssueID     string `json:"blago_issue_id,omitempty"`
	BlagoIssueTitle  string `json:"blago_issue_title,omitempty"`
	BlagoIssueStatus string `json:"blago_issue_status,omitempty"`
	EventsCount      int    `json:"events_count"`
	Minutes          int    `json:"minutes,omitempty"`
	LastEventAt      string `json:"last_event_at,omitempty"`
}

type ShiftStopResult struct {
	Shift        *MasterShift        `json:"shift"`
	TotalMinutes int                 `json:"total_minutes"`
	Allocations  []ShiftActivityItem `json:"allocations"`
}

type ShiftPauseResult struct {
	StopResult *ShiftStopResult   `json:"stop_result,omitempty"`
	Timer      *GlobalActiveTimer `json:"timer"`
}

type MasterHistoryAllocation struct {
	LogID            string  `json:"log_id,omitempty"`
	ComponentBlagoID string  `json:"component_blago_id"`
	ComponentTitle   string  `json:"component_title,omitempty"`
	ProjectBlagoID   string  `json:"project_blago_id,omitempty"`
	ProjectTitle     string  `json:"project_title,omitempty"`
	TaskID           string  `json:"task_id,omitempty"`
	BlagoIssueID     string  `json:"blago_issue_id,omitempty"`
	BlagoIssueTitle  string  `json:"blago_issue_title,omitempty"`
	BlagoIssueStatus string  `json:"blago_issue_status,omitempty"`
	Minutes          int     `json:"minutes"`
	Hours            float64 `json:"hours"`
	EventsCount      int     `json:"events_count,omitempty"`
	Percent          int     `json:"percent,omitempty"`
	SyncedToBlago    bool    `json:"synced_to_blago"`
	Pending          bool    `json:"pending,omitempty"`
	Note             string  `json:"note,omitempty"`
}

type MasterHistoryEntry struct {
	ID               string                    `json:"id"`
	Kind             string                    `json:"kind"`             // "shift" | "manual" | "component_timer"
	Source           string                    `json:"source,omitempty"` // "auto" | "manual"
	StartedAt        string                    `json:"started_at"`
	StoppedAt        string                    `json:"stopped_at,omitempty"`
	AutoStopAt       string                    `json:"auto_stop_at,omitempty"`
	Active           bool                      `json:"active,omitempty"`
	TotalMinutes     int                       `json:"total_minutes"`
	AllocatedMinutes int                       `json:"allocated_minutes"`
	SyncedMinutes    int                       `json:"synced_minutes"`
	UnsyncedCount    int                       `json:"unsynced_count"`
	Note             string                    `json:"note,omitempty"`
	Allocations      []MasterHistoryAllocation `json:"allocations"`
}

type MasterHistoryComponentSummary struct {
	ComponentBlagoID string  `json:"component_blago_id"`
	ComponentTitle   string  `json:"component_title,omitempty"`
	ProjectBlagoID   string  `json:"project_blago_id,omitempty"`
	ProjectTitle     string  `json:"project_title,omitempty"`
	BlagoIssueID     string  `json:"blago_issue_id,omitempty"`
	Minutes          int     `json:"minutes"`
	Hours            float64 `json:"hours"`
	Percent          int     `json:"percent"`
	EventsCount      int     `json:"events_count,omitempty"`
	SyncedMinutes    int     `json:"synced_minutes"`
	UnsyncedCount    int     `json:"unsynced_count"`
	HasPending       bool    `json:"has_pending,omitempty"`
}

type MasterHistoryIssueSummary struct {
	BlagoIssueID     string  `json:"blago_issue_id"`
	BlagoIssueTitle  string  `json:"blago_issue_title,omitempty"`
	BlagoIssueStatus string  `json:"blago_issue_status,omitempty"`
	ComponentBlagoID string  `json:"component_blago_id"`
	ComponentTitle   string  `json:"component_title,omitempty"`
	ProjectBlagoID   string  `json:"project_blago_id,omitempty"`
	ProjectTitle     string  `json:"project_title,omitempty"`
	Minutes          int     `json:"minutes"`
	Hours            float64 `json:"hours"`
	Percent          int     `json:"percent"`
	EventsCount      int     `json:"events_count,omitempty"`
	SyncedMinutes    int     `json:"synced_minutes"`
	UnsyncedCount    int     `json:"unsynced_count"`
	HasPending       bool    `json:"has_pending,omitempty"`
}

type MasterHistoryIssueOption struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Status      string `json:"status"`
	ComponentID string `json:"component_id"`
}

type MasterTimeHistoryDay struct {
	Date              string                          `json:"date"`
	TotalShiftMinutes int                             `json:"total_shift_minutes"`
	AllocatedMinutes  int                             `json:"allocated_minutes"`
	SyncedMinutes     int                             `json:"synced_minutes"`
	UnsyncedCount     int                             `json:"unsynced_count"`
	ShiftsCount       int                             `json:"shifts_count"`
	ManualCount       int                             `json:"manual_count"`
	HasActiveShift    bool                            `json:"has_active_shift,omitempty"`
	Components        []MasterHistoryComponentSummary `json:"components"`
	Issues            []MasterHistoryIssueSummary     `json:"issues"`
	Entries           []MasterHistoryEntry            `json:"entries"`
}

type MasterTimeHistorySummary struct {
	TotalDays        int                             `json:"total_days"`
	TotalShifts      int                             `json:"total_shifts"`
	TotalManual      int                             `json:"total_manual"`
	TotalMinutes     int                             `json:"total_minutes"`
	AllocatedMinutes int                             `json:"allocated_minutes"`
	SyncedMinutes    int                             `json:"synced_minutes"`
	UnsyncedCount    int                             `json:"unsynced_count"`
	ByComponent      []MasterHistoryComponentSummary `json:"by_component"`
	ByIssue          []MasterHistoryIssueSummary     `json:"by_issue"`
}

type MasterTimeHistory struct {
	Timezone     string                     `json:"timezone"`
	TodayDate    string                     `json:"today_date"`
	DaysLimit    int                        `json:"days_limit"`
	Summary      MasterTimeHistorySummary   `json:"summary"`
	Days         []MasterTimeHistoryDay     `json:"days"`
	IssueOptions []MasterHistoryIssueOption `json:"issue_options,omitempty"`
}

type ChatMessageFile struct {
	Date    string `json:"date"`
	File    string `json:"file"`
	Content string `json:"content"`
}

type MeetingEntry struct {
	Name      string `json:"name"`
	Date      string `json:"date"`
	IsMemo    bool   `json:"is_memo"`
	SizeBytes int64  `json:"size_bytes"`
	Content   string `json:"content,omitempty"`
}

type TaskLink struct {
	Kind      string `json:"kind"` // "component" | "issue"
	BlagoID   string `json:"blago_id"`
	TaskID    string `json:"task_id"`
	ParentID  string `json:"parent_id,omitempty"`
	UpdatedAt string `json:"updated_at"`
}

type ComponentTask struct {
	TaskID           string `json:"task_id"`
	ComponentBlagoID string `json:"component_blago_id"`
	BlagoIssueID     string `json:"blago_issue_id,omitempty"`
	Title            string `json:"title"`
	WorkflowID       string `json:"workflow_id"`
	WorkflowName     string `json:"workflow_name,omitempty"`
	StepName         string `json:"step_name,omitempty"`
	State            string `json:"state,omitempty"`
	Archived         bool   `json:"archived,omitempty"`
	CreatedAt        string `json:"created_at"`
}
