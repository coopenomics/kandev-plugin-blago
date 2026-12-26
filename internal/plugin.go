package internal

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/kdlbs/kandev/pluginsdk"
)

type BlagoPlugin struct {
	pluginsdk.UnimplementedPlugin

	dataDir  string
	blagoBin string
	store    *Store

	transportsMu sync.Mutex
	transports   map[string]*CLITransport

	pendingMu     sync.Mutex
	pendingLogins map[string]*pendingPTYLogin

	syncingMu sync.Mutex
	syncing   map[string]bool

	issuesMu   sync.RWMutex
	userIssues map[string][]BlagoIssue

	autoTitlingMu sync.Mutex
	autoTitling   map[string]bool

	statusSyncMu     sync.Mutex
	statusSyncRecent map[string]statusSyncRecord

	deletingMu     sync.Mutex
	deletingIssues map[string]bool

	syncingLogsMu sync.Mutex
	syncingLogs   map[string]bool

	shiftMu sync.Mutex
	nowFn   func() time.Time

	stopBg chan struct{}
}

type statusSyncRecord struct {
	status string
	at     time.Time
}

var (
	_ pluginsdk.Plugin          = (*BlagoPlugin)(nil)
	_ pluginsdk.ActionHandler   = (*BlagoPlugin)(nil)
	_ pluginsdk.AgentToolPlugin = (*BlagoPlugin)(nil)
)

func NewBlagoPlugin(dataDir string) (*BlagoPlugin, error) {
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return nil, err
	}
	store, err := OpenStore(dataDir)
	if err != nil {
		return nil, err
	}
	blagoBin := os.Getenv("BLAGO_BIN")
	if strings.TrimSpace(blagoBin) == "" {
		blagoBin = "blago"
	}
	p := &BlagoPlugin{
		dataDir:       dataDir,
		blagoBin:      blagoBin,
		store:         store,
		transports:    make(map[string]*CLITransport),
		pendingLogins: make(map[string]*pendingPTYLogin),
		syncing:       make(map[string]bool),
		userIssues:       make(map[string][]BlagoIssue),
		autoTitling:      make(map[string]bool),
		statusSyncRecent: make(map[string]statusSyncRecord),
		deletingIssues:   make(map[string]bool),
		syncingLogs:      make(map[string]bool),
		stopBg:           make(chan struct{}),
	}
	go p.backgroundSyncLoop()
	go p.scheduleLoop()
	return p, nil
}

func (p *BlagoPlugin) Close() {
	close(p.stopBg)
	p.transportsMu.Lock()
	for id, tr := range p.transports {
		tr.Close()
		delete(p.transports, id)
	}
	p.transportsMu.Unlock()
	_ = p.store.Close()
}

func (p *BlagoPlugin) backgroundSyncLoop() {
	// Warm local index on startup without waiting for blago pull
	if accts, err := p.store.ListActiveUserAccounts(context.Background()); err == nil {
		for _, a := range accts {
			if a.BlagoDir != "" {
				_ = p.indexUserBlagoDir(context.Background(), a.UserID, a.BlagoDir)
			}
		}
	}
	ticker := time.NewTicker(5 * time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-p.stopBg:
			return
		case <-ticker.C:
			accts, err := p.store.ListActiveUserAccounts(context.Background())
			if err != nil {
				continue
			}
			for _, a := range accts {
				p.TriggerUserSyncAsync(a.UserID)
			}
		}
	}
}

func (p *BlagoPlugin) OnEvent(ctx context.Context, e *pluginsdk.Event) error {
	if e == nil {
		return nil
	}
	if strings.HasPrefix(e.EventType, "task.") ||
		strings.HasPrefix(e.EventType, "task_session.") ||
		strings.HasPrefix(e.EventType, "message.") {
		return p.HandleTaskEvent(ctx, e)
	}
	return nil
}

func (p *BlagoPlugin) HandleAction(ctx context.Context, req *pluginsdk.PluginActionRequest) (*pluginsdk.PluginActionResponse, error) {
	actorID := strings.TrimSpace(req.Context.ActorID)
	if actorID == "" {
		actorID = "default-user"
	}
	workspaceID := strings.TrimSpace(req.Context.WorkspaceID)

	var body map[string]any
	if len(req.Body) > 0 {
		_ = json.Unmarshal(req.Body, &body)
	}
	if body == nil {
		body = map[string]any{}
	}

	switch req.ActionKey {
	case "blago.me":
		acct, err := p.store.GetUserAccount(ctx, actorID)
		if err != nil {
			return jsonError(500, err.Error()), nil
		}
		return jsonOK(map[string]any{
			"account":          acct,
			"linked":           acct != nil && acct.SessionStatus == "active",
			"sync_in_progress": p.isSyncing(actorID),
		}), nil

	case "blago.login":
		res, err := p.StartUserBlagoLogin(
			ctx,
			actorID,
			firstString(body, "email"),
			firstString(body, "password"),
			firstString(body, "coopname"),
			firstString(body, "env"),
		)
		if err != nil {
			return jsonError(400, err.Error()), nil
		}
		return jsonOK(res), nil

	case "blago.login2fa":
		res, err := p.SubmitUserBlago2FA(
			ctx,
			actorID,
			firstString(body, "challenge_id"),
			firstString(body, "code"),
		)
		if err != nil {
			return jsonError(400, err.Error()), nil
		}
		return jsonOK(res), nil

	case "blago.logout":
		if err := p.LogoutUser(ctx, actorID); err != nil {
			return jsonError(500, err.Error()), nil
		}
		return jsonOK(map[string]any{"status": "ok"}), nil

	case "blago.sync":
		acct, err := p.store.GetUserAccount(ctx, actorID)
		if err != nil || acct == nil || acct.SessionStatus != "active" {
			return jsonError(401, "сначала войдите в Благорост"), nil
		}
		started := p.TriggerUserSyncAsync(actorID)
		return jsonOK(map[string]any{
			"status":           "syncing",
			"started":          started,
			"sync_in_progress": true,
		}), nil

	case "blago.catalog":
		return p.handleCatalogAction(ctx, workspaceID)

	case "blago.projects":
		acct, err := p.store.GetUserAccount(ctx, actorID)
		if err != nil {
			return jsonError(500, err.Error()), nil
		}
		if acct == nil || acct.SessionStatus != "active" {
			return jsonOK(map[string]any{"projects": []Project{}, "linked": false}), nil
		}
		all, err := p.store.ListProjects(ctx, true)
		if err != nil {
			return jsonError(500, err.Error()), nil
		}
		filtered := p.FilterProjectsForUser(acct, all)
		return jsonOK(map[string]any{
			"projects":         filtered,
			"linked":           true,
			"sync_in_progress": p.isSyncing(actorID),
		}), nil

	case "blago.component":
		compID := firstString(body, "component_id")
		if _, err := p.CheckComponentAccess(ctx, actorID, compID); err != nil {
			return jsonError(403, err.Error()), nil
		}
		// Lazy-load a single issue's full markdown description without inflating the list payload
		if issueID := firstString(body, "issue_id"); issueID != "" {
			for _, iss := range p.getComponentIssues(ctx, actorID, compID) {
				if iss.ID == issueID {
					return jsonOK(map[string]any{"issue": iss}), nil
				}
			}
			return jsonError(404, "задача не найдена"), nil
		}
		comp, err := p.store.GetComponent(ctx, compID)
		if err != nil || comp == nil {
			return jsonError(404, "компонент не найден"), nil
		}
		proj, _ := p.store.GetProject(ctx, comp.ProjectBlagoID)
		compArts, _ := p.store.ListArtifacts(ctx, "component", compID)
		projArts, _ := p.store.ListArtifacts(ctx, "project", comp.ProjectBlagoID)
		for i := range compArts {
			compArts[i].Content = ""
		}
		for i := range projArts {
			projArts[i].Content = ""
		}
		compTasks, _ := p.listHydratedComponentTasks(ctx, workspaceID, comp)
		issues := p.getComponentIssues(ctx, actorID, compID)
		for i := range issues {
			issues[i].Description = ""
		}
		timeSummary, _ := p.GetMasterTimeSummary(ctx, actorID, compID)
		var rootTask *pluginsdk.Task
		if p.Host() != nil {
			for _, ct := range compTasks {
				if !ct.Archived {
					if t, terr := p.Host().Tasks().Get(ctx, ct.TaskID); terr == nil {
						rootTask = t
						break
					}
				}
			}
		}
		return jsonOK(map[string]any{
			"component":           comp,
			"project":             proj,
			"artifacts":           compArts,
			"project_artifacts":   projArts,
			"issues":              issues,
			"root_task":           rootTask,
			"component_tasks":     compTasks,
			"master_time_summary": timeSummary,
		}), nil

	case "blago.component.repos":
		compID := firstString(body, "component_id")
		if _, err := p.CheckComponentAccess(ctx, actorID, compID); err != nil {
			return jsonError(403, err.Error()), nil
		}
		repoIDs := extractStringSlice(body, "repo_ids")
		if err := p.store.UpdateComponentRepos(ctx, compID, repoIDs); err != nil {
			return jsonError(500, err.Error()), nil
		}
		return jsonOK(map[string]any{"status": "ok", "repo_ids": repoIDs}), nil

	case "blago.component.create_version":
		var vReq CreateComponentVersionRequest
		_ = json.Unmarshal(req.Body, &vReq)
		res, err := p.CreateComponentVersion(ctx, actorID, vReq)
		if err != nil {
			return jsonError(400, err.Error()), nil
		}
		return jsonOK(res), nil

	case "blago.component.version_check":
		var cReq CheckReleaseVersionRequest
		_ = json.Unmarshal(req.Body, &cReq)
		res, err := p.CheckReleaseVersion(ctx, actorID, cReq)
		if err != nil {
			return jsonError(400, err.Error()), nil
		}
		return jsonOK(res), nil

	case "blago.component.open_task":
		var openReq OpenComponentTaskRequest
		_ = json.Unmarshal(req.Body, &openReq)
		switch strings.ToLower(strings.TrimSpace(openReq.Op)) {
		case "prepare":
			res, err := p.PrepareComponentTask(ctx, actorID, workspaceID, openReq)
			if err != nil {
				return jsonError(400, err.Error()), nil
			}
			return jsonOK(res), nil
		case "bind":
			res, err := p.BindComponentTask(ctx, actorID, workspaceID, openReq)
			if err != nil {
				return jsonError(400, err.Error()), nil
			}
			return jsonOK(res), nil
		default:
			res, err := p.OpenOrCreateComponentTask(ctx, actorID, workspaceID, openReq)
			if err != nil {
				return jsonError(400, err.Error()), nil
			}
			return jsonOK(res), nil
		}

	case "blago.issue.launch":
		var launchReq LaunchIssueSubtaskRequest
		_ = json.Unmarshal(req.Body, &launchReq)
		task, err := p.LaunchIssueSubtask(ctx, actorID, workspaceID, launchReq)
		if err != nil {
			return jsonError(400, err.Error()), nil
		}
		return jsonOK(map[string]any{"task": task}), nil

	case "blago.issue.status":
		issueID := firstString(body, "issue_id")
		status := firstString(body, "status")
		res, err := p.UpdateIssueStatusInBlagoWithResult(ctx, actorID, issueID, status, IssueStatusUpdateOptions{
			AllowDoneFallback:    true,
			IgnoreForbiddenError: false,
		})
		if err != nil {
			return jsonError(400, err.Error()), nil
		}
		return jsonOK(map[string]any{
			"status":         "ok",
			"applied_status": res.AppliedStatus,
			"fallback":       res.FellBack,
			"reason":         res.Reason,
		}), nil

	case "blago.artifact.get":
		artID := firstString(body, "artifact_id")
		art, err := p.store.GetArtifact(ctx, artID)
		if err != nil || art == nil {
			return jsonError(404, "артефакт не найден"), nil
		}
		if art.Scope == "project" {
			if _, err := p.CheckProjectAccess(ctx, actorID, art.ScopeID); err != nil {
				return jsonError(403, err.Error()), nil
			}
		} else {
			if _, err := p.CheckComponentAccess(ctx, actorID, art.ScopeID); err != nil {
				return jsonError(403, err.Error()), nil
			}
		}
		return jsonOK(art), nil

	case "blago.artifact.save":
		var saveReq SaveArtifactRequest
		_ = json.Unmarshal(req.Body, &saveReq)
		art, err := p.SaveArtifact(ctx, actorID, saveReq)
		if err != nil {
			return jsonError(400, err.Error()), nil
		}
		return jsonOK(art), nil

	case "blago.artifact.publish":
		artID := firstString(body, "artifact_id")
		art, err := p.PublishArtifact(ctx, actorID, artID)
		if err != nil {
			return jsonError(400, err.Error()), nil
		}
		return jsonOK(art), nil

	case "blago.context.chat":
		projID := firstString(body, "project_id")
		days := extractInt(body, "days", 14)
		query := firstString(body, "query")
		files, err := p.QueryProjectChat(ctx, actorID, projID, days, query)
		if err != nil {
			return jsonError(400, err.Error()), nil
		}
		return jsonOK(map[string]any{"files": files}), nil

	case "blago.context.meetings":
		projID := firstString(body, "project_id")
		meetingName := firstString(body, "meeting_name")
		items, err := p.ListProjectMeetings(ctx, actorID, projID, meetingName)
		if err != nil {
			return jsonError(400, err.Error()), nil
		}
		return jsonOK(map[string]any{"meetings": items}), nil

	case "blago.time.active":
		res, err := p.GetGlobalActiveTimer(ctx, actorID)
		if err != nil {
			return jsonError(500, err.Error()), nil
		}
		return jsonOK(res), nil

	case "blago.time.get":
		compID := firstString(body, "component_id")
		res, err := p.GetMasterTimeSummary(ctx, actorID, compID)
		if err != nil {
			return jsonError(400, err.Error()), nil
		}
		return jsonOK(res), nil

	case "blago.time.start":
		compID := firstString(body, "component_id")
		issueID := firstString(body, "issue_id")
		if compID == "" || compID == "__global__" {
			res, err := p.StartGlobalShift(ctx, actorID)
			if err != nil {
				return jsonError(400, err.Error()), nil
			}
			return jsonOK(res), nil
		}
		res, err := p.StartMasterTimer(ctx, actorID, compID, issueID)
		if err != nil {
			return jsonError(400, err.Error()), nil
		}
		return jsonOK(res), nil

	case "blago.time.stop":
		compID := firstString(body, "component_id")
		note := firstString(body, "note")
		if compID == "" || compID == "__global__" {
			res, err := p.StopGlobalShift(ctx, actorID, note)
			if err != nil {
				return jsonError(400, err.Error()), nil
			}
			return jsonOK(res), nil
		}
		res, err := p.StopMasterTimer(ctx, actorID, compID, note)
		if err != nil {
			return jsonError(400, err.Error()), nil
		}
		return jsonOK(res), nil

	case "blago.time.manual":
		if op := strings.TrimSpace(firstString(body, "op")); op != "" {
			return p.handleTimeScheduleOp(ctx, actorID, op, req.Body, body)
		}
		compID := firstString(body, "component_id")
		issueID := firstString(body, "issue_id")
		minutes := extractInt(body, "minutes", 0)
		note := firstString(body, "note")
		res, err := p.LogManualMasterTime(ctx, actorID, compID, issueID, minutes, note)
		if err != nil {
			return jsonError(400, err.Error()), nil
		}
		return jsonOK(res), nil

	case "blago.time.schedule.get":
		return p.handleTimeScheduleOp(ctx, actorID, "schedule_get", req.Body, body)

	case "blago.time.schedule.set":
		return p.handleTimeScheduleOp(ctx, actorID, "schedule_set", req.Body, body)

	case "blago.time.pause":
		return p.handleTimeScheduleOp(ctx, actorID, "pause", req.Body, body)

	case "blago.time.resume":
		return p.handleTimeScheduleOp(ctx, actorID, "resume", req.Body, body)

	case "blago.time.history":
		return p.handleTimeScheduleOp(ctx, actorID, "history", req.Body, body)

	case "blago.time.retry_sync":
		return p.handleTimeScheduleOp(ctx, actorID, "retry_sync", req.Body, body)

	default:
		return jsonError(404, "unknown action: "+req.ActionKey), nil
	}
}

func (p *BlagoPlugin) handleTimeScheduleOp(
	ctx context.Context,
	actorID, op string,
	rawBody []byte,
	body map[string]any,
) (*pluginsdk.PluginActionResponse, error) {
	switch op {
	case "schedule_get":
		sched, err := p.GetMasterSchedule(ctx, actorID)
		if err != nil {
			return jsonError(500, err.Error()), nil
		}
		def := DefaultMasterSchedule(actorID, firstString(body, "timezone"))
		return jsonOK(map[string]any{
			"schedule":         sched,
			"configured":       sched != nil,
			"default_schedule": def,
		}), nil

	case "schedule_set":
		var payload struct {
			Enabled         bool                         `json:"enabled"`
			Timezone        string                       `json:"timezone"`
			MaxDailyMinutes int                          `json:"max_daily_minutes"`
			Days            map[string]MasterScheduleDay `json:"days"`
			ClearPause      bool                         `json:"clear_pause"`
		}
		if err := json.Unmarshal(rawBody, &payload); err != nil {
			return jsonError(400, "некорректный формат графика"), nil
		}
		saved, timer, err := p.SaveMasterSchedule(ctx, actorID, MasterSchedule{
			UserID:          actorID,
			Enabled:         payload.Enabled,
			Timezone:        payload.Timezone,
			MaxDailyMinutes: payload.MaxDailyMinutes,
			Days:            payload.Days,
		}, payload.ClearPause)
		if err != nil {
			return jsonError(400, err.Error()), nil
		}
		return jsonOK(map[string]any{
			"schedule": saved,
			"timer":    timer,
		}), nil

	case "pause":
		mode := firstString(body, "mode")
		note := firstString(body, "note")
		res, err := p.PauseGlobalShift(ctx, actorID, mode, note)
		if err != nil {
			return jsonError(400, err.Error()), nil
		}
		return jsonOK(res), nil

	case "resume":
		startNow, _ := body["start_now"].(bool)
		res, err := p.ResumeGlobalShift(ctx, actorID, startNow)
		if err != nil {
			return jsonError(400, err.Error()), nil
		}
		return jsonOK(res), nil

	case "history":
		days := extractInt(body, "days", 14)
		compID := strings.TrimSpace(firstString(body, "component_id"))
		res, err := p.GetMasterTimeHistory(ctx, actorID, days, compID)
		if err != nil {
			return jsonError(500, err.Error()), nil
		}
		return jsonOK(res), nil

	case "retry_sync":
		logID := strings.TrimSpace(firstString(body, "log_id"))
		if logID == "" {
			return jsonError(400, "укажите log_id"), nil
		}
		issueID := strings.TrimSpace(firstString(body, "issue_id"))
		res, err := p.RetryMasterTimeLogSync(ctx, actorID, logID, issueID)
		if err != nil {
			return jsonError(400, err.Error()), nil
		}
		return jsonOK(map[string]any{"log": res}), nil

	default:
		return jsonError(400, "unknown time op: "+op), nil
	}
}

func (p *BlagoPlugin) handleCatalogAction(ctx context.Context, workspaceID string) (*pluginsdk.PluginActionResponse, error) {
	host := p.Host()
	if host == nil {
		return jsonError(500, "plugin host not connected"), nil
	}
	wfs, _, _ := host.Workflows().List(ctx, workspaceID, pluginsdk.Page{Limit: 100})
	repos, _, _ := host.Repositories().List(ctx, workspaceID, pluginsdk.Page{Limit: 100})
	return jsonOK(map[string]any{
		"workflows":    wfs,
		"repositories": repos,
	}), nil
}

func (p *BlagoPlugin) InvokeAgentTool(ctx context.Context, req *pluginsdk.AgentToolRequest) (*pluginsdk.AgentToolResult, error) {
	args := req.Arguments
	if args == nil {
		args = map[string]any{}
	}
	// Resolve active Blagorost user (for single-operator workspace, pick first active account)
	userID := "default-user"
	if accts, err := p.store.ListActiveUserAccounts(ctx); err == nil && len(accts) > 0 {
		userID = accts[0].UserID
	}

	switch req.Name {
	case "list_projects":
		includeComps := true
		if v, ok := args["include_components"].(bool); ok {
			includeComps = v
		}
		projs, err := p.store.ListProjects(ctx, includeComps)
		if err != nil {
			return toolError(err.Error()), nil
		}
		return toolJSON(map[string]any{"projects": projs}), nil

	case "get_component":
		compID := firstString(args, "component_id")
		comp, err := p.store.GetComponent(ctx, compID)
		if err != nil || comp == nil {
			return toolError(fmt.Sprintf("component %s not found", compID)), nil
		}
		arts, _ := p.store.ListArtifacts(ctx, "component", compID)
		issues := p.getComponentIssues(ctx, userID, compID)
		return toolJSON(map[string]any{
			"component": comp,
			"artifacts": arts,
			"issues":    issues,
		}), nil

	case "search_artifacts":
		query := strings.ToLower(firstString(args, "query"))
		projID := firstString(args, "project_id")
		compID := firstString(args, "component_id")
		var arts []Artifact
		if compID != "" {
			arts, _ = p.store.ListArtifacts(ctx, "component", compID)
		} else if projID != "" {
			arts, _ = p.store.ListArtifacts(ctx, "project", projID)
		} else {
			arts, _ = p.store.ListArtifacts(ctx, "", "")
		}
		matches := make([]map[string]any, 0)
		for _, a := range arts {
			if query == "" || strings.Contains(strings.ToLower(a.Title), query) || strings.Contains(strings.ToLower(a.Content), query) {
				matches = append(matches, map[string]any{
					"id":             a.ID,
					"scope":          a.Scope,
					"scope_id":       a.ScopeID,
					"kind":           a.Kind,
					"title":          a.Title,
					"publish_status": a.PublishStatus,
				})
			}
		}
		return toolJSON(map[string]any{"artifacts": matches}), nil

	case "read_artifact":
		artID := firstString(args, "artifact_id")
		art, err := p.store.GetArtifact(ctx, artID)
		if err != nil || art == nil {
			return toolError(fmt.Sprintf("artifact %s not found", artID)), nil
		}
		return toolJSON(art), nil

	case "save_artifact":
		art, err := p.SaveArtifact(ctx, userID, SaveArtifactRequest{
			Scope:       firstString(args, "scope"),
			TargetID:    firstString(args, "target_id"),
			Title:       firstString(args, "title"),
			Content:     firstString(args, "content"),
			Filename:    firstString(args, "filename"),
			Kind:        firstString(args, "kind"),
			PublishMode: firstString(args, "publish_mode"),
		})
		if err != nil {
			return toolError(err.Error()), nil
		}
		return toolJSON(art), nil

	case "query_project_chat":
		projID := firstString(args, "project_id")
		days := extractInt(args, "days", 14)
		query := firstString(args, "query")
		files, err := p.QueryProjectChat(ctx, userID, projID, days, query)
		if err != nil {
			return toolError(err.Error()), nil
		}
		return toolJSON(map[string]any{"files": files}), nil

	case "list_project_meetings":
		projID := firstString(args, "project_id")
		name := firstString(args, "meeting_name")
		items, err := p.ListProjectMeetings(ctx, userID, projID, name)
		if err != nil {
			return toolError(err.Error()), nil
		}
		return toolJSON(map[string]any{"meetings": items}), nil

	case "create_issue":
		compID := firstString(args, "component_id")
		title := firstString(args, "title")
		desc := firstString(args, "description")
		createSub, _ := args["create_subtask"].(bool)
		linkTaskID := ""
		if !createSub {
			linkTaskID = strings.TrimSpace(req.Context.TaskID)
		}
		issueID, sub, err := p.CreateIssueInBlago(ctx, userID, req.Context.WorkspaceID, compID, title, desc, createSub, linkTaskID)
		if err != nil {
			return toolError(err.Error()), nil
		}
		return toolJSON(map[string]any{
			"issue_id":       issueID,
			"subtask_id":     taskIDOrEmpty(sub),
			"linked_task_id": linkTaskID,
		}), nil

	case "sync_subtasks":
		compID := firstString(args, "component_id")
		comp, err := p.store.GetComponent(ctx, compID)
		if err != nil || comp == nil {
			return toolError(fmt.Sprintf("component %s not found", compID)), nil
		}
		if comp.RootTaskID == "" {
			return toolError("component has no linked BLAGODEV root task yet"), nil
		}
		n, err := p.syncComponentSubtasksLocked(ctx, userID, req.Context.WorkspaceID, comp, comp.RootTaskID)
		if err != nil {
			return toolError(err.Error()), nil
		}
		return toolJSON(map[string]any{"subtasks_created": n, "root_task_id": comp.RootTaskID}), nil

	case "create_component_version":
		var vReq CreateComponentVersionRequest
		raw, _ := json.Marshal(args)
		_ = json.Unmarshal(raw, &vReq)
		res, err := p.CreateComponentVersion(ctx, userID, vReq)
		if err != nil {
			return toolError(err.Error()), nil
		}
		return toolJSON(res), nil

	case "check_release_version":
		var cReq CheckReleaseVersionRequest
		raw, _ := json.Marshal(args)
		_ = json.Unmarshal(raw, &cReq)
		res, err := p.CheckReleaseVersion(ctx, userID, cReq)
		if err != nil {
			return toolError(err.Error()), nil
		}
		return toolJSON(res), nil

	default:
		return toolError("unknown tool: " + req.Name), nil
	}
}

func taskIDOrEmpty(t *pluginsdk.Task) string {
	if t == nil {
		return ""
	}
	return t.ID
}

func jsonOK(v any) *pluginsdk.PluginActionResponse {
	b, _ := json.Marshal(v)
	return &pluginsdk.PluginActionResponse{
		Status:  200,
		Headers: map[string]string{"Content-Type": "application/json"},
		Body:    b,
	}
}

func jsonError(status int, msg string) *pluginsdk.PluginActionResponse {
	b, _ := json.Marshal(map[string]any{"error": msg})
	return &pluginsdk.PluginActionResponse{
		Status:  status,
		Headers: map[string]string{"Content-Type": "application/json"},
		Body:    b,
	}
}

func toolJSON(v any) *pluginsdk.AgentToolResult {
	b, _ := json.MarshalIndent(v, "", "  ")
	var structured map[string]any
	_ = json.Unmarshal(b, &structured)
	return &pluginsdk.AgentToolResult{
		Text:              string(b),
		StructuredContent: structured,
	}
}

func toolError(msg string) *pluginsdk.AgentToolResult {
	return &pluginsdk.AgentToolResult{
		Text:    msg,
		IsError: true,
	}
}

func extractStringSlice(m map[string]any, key string) []string {
	raw, ok := m[key]
	if !ok || raw == nil {
		return nil
	}
	arr, ok := raw.([]any)
	if !ok {
		return nil
	}
	out := make([]string, 0, len(arr))
	for _, item := range arr {
		if s := strings.TrimSpace(fmt.Sprint(item)); s != "" {
			out = append(out, s)
		}
	}
	return out
}

func extractInt(m map[string]any, key string, fallback int) int {
	raw, ok := m[key]
	if !ok || raw == nil {
		return fallback
	}
	switch v := raw.(type) {
	case float64:
		return int(v)
	case int:
		return v
	default:
		return fallback
	}
}
