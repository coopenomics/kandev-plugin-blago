package internal

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/kdlbs/kandev/pluginsdk"
)

type OpenComponentTaskRequest struct {
	ComponentID    string   `json:"component_id"`
	Title          string   `json:"title"`
	WorkflowID     string   `json:"workflow_id"`
	AgentProfileID string   `json:"agent_profile_id"`
	RepoIDs        []string `json:"repo_ids"`
	SyncSubtasks   bool     `json:"sync_subtasks"`
	StartAgent     bool     `json:"start_agent"`
}

type OpenComponentTaskResult struct {
	Task            *pluginsdk.Task `json:"task"`
	Created         bool            `json:"created"`
	SubtasksCreated int             `json:"subtasks_created"`
}

type LaunchIssueSubtaskRequest struct {
	IssueID        string `json:"issue_id"`
	ParentTaskID   string `json:"parent_task_id"`
	WorkflowID     string `json:"workflow_id"`
	AgentProfileID string `json:"agent_profile_id"`
	StartAgent     bool   `json:"start_agent"`
}

type SaveArtifactRequest struct {
	Scope       string `json:"scope"` // "project" | "component"
	TargetID    string `json:"target_id"`
	Title       string `json:"title"`
	Content     string `json:"content"`
	Filename    string `json:"filename"`
	Kind        string `json:"kind"`
	PublishMode string `json:"publish_mode"` // "manual" | "auto"
}

func (p *BlagoPlugin) OpenOrCreateComponentTask(ctx context.Context, userID, workspaceID string, req OpenComponentTaskRequest) (*OpenComponentTaskResult, error) {
	if _, err := p.CheckComponentAccess(ctx, userID, req.ComponentID); err != nil {
		return nil, err
	}
	host := p.Host()
	if host == nil {
		return nil, errors.New("plugin host is not connected")
	}
	comp, err := p.store.GetComponent(ctx, req.ComponentID)
	if err != nil || comp == nil {
		return nil, fmt.Errorf("компонент #%s не найден", req.ComponentID)
	}
	proj, _ := p.store.GetProject(ctx, comp.ProjectBlagoID)

	if len(req.RepoIDs) > 0 {
		if err := p.store.UpdateComponentRepos(ctx, comp.BlagoID, req.RepoIDs); err == nil {
			comp.RepoIDs = req.RepoIDs
		}
	}

	if len(comp.RepoIDs) == 0 {
		return nil, errors.New("выберите хотя бы один репозиторий для компонента")
	}
	workflowID := strings.TrimSpace(req.WorkflowID)
	if workflowID == "" {
		wf, werr := p.pickDefaultWorkflow(ctx, workspaceID, false)
		if werr != nil {
			return nil, werr
		}
		workflowID = wf.ID
	}

	repos := make([]pluginsdk.PluginTaskRepository, 0, len(comp.RepoIDs))
	for _, rid := range comp.RepoIDs {
		rid = strings.TrimSpace(rid)
		if rid != "" {
			repos = append(repos, pluginsdk.PluginTaskRepository{RepositoryID: rid})
		}
	}

	projTitle := ""
	if proj != nil {
		projTitle = proj.Title
	}
	wfName := p.resolveWorkflowName(ctx, workspaceID, workflowID)
	isFastDev := !isFullReleaseWorkflowName(wfName)

	rawTitle := strings.TrimSpace(req.Title)
	linkedIssueID := ""
	if isFastDev && rawTitle != "" {
		issueDesc := fmt.Sprintf("Задача компонента #%s «%s» (быстрая разработка).", comp.BlagoID, comp.Title)
		if iid, _, ierr := p.CreateIssueInBlago(ctx, userID, workspaceID, comp.BlagoID, rawTitle, issueDesc, false, ""); ierr == nil && iid != "" {
			linkedIssueID = iid
		}
	}

	taskTitle := rawTitle
	if taskTitle == "" {
		taskTitle = truncateTaskTitle(fmt.Sprintf("[#%s] %s", comp.BlagoID, comp.Title))
	} else {
		taskTitle = formatTaskTitleWithIssue(comp.BlagoID, linkedIssueID, taskTitle)
	}
	desc := buildComponentTaskDescription(comp, projTitle)
	if linkedIssueID != "" {
		desc = fmt.Sprintf("Задача Благороста **%s**.\nКоммиты оформлять в формате `[%s][@ant] <тип>: <действие> — <зачем>`.\n\n%s",
			linkedIssueID, linkedIssueID, desc)
	}
	meta := map[string]any{
		"blago_kind":         "component",
		"blago_component_id": comp.BlagoID,
		"blago_project_id":   comp.ProjectBlagoID,
	}
	if linkedIssueID != "" {
		meta["blago_issue_id"] = linkedIssueID
	}
	input := pluginsdk.CreateTaskInput{
		WorkspaceID:  workspaceID,
		WorkflowID:   workflowID,
		Title:        taskTitle,
		Description:  desc,
		StartAgent:   req.StartAgent,
		Repositories: repos,
		Metadata:     meta,
	}
	if strings.TrimSpace(req.AgentProfileID) != "" {
		ap := strings.TrimSpace(req.AgentProfileID)
		input.Launch = &pluginsdk.PluginTaskLaunchOptions{AgentProfileID: &ap}
	}

	created, err := host.Tasks().Create(ctx, input)
	if err != nil {
		return nil, fmt.Errorf("create component task: %w", err)
	}
	_ = p.store.UpdateComponentRootTask(ctx, comp.BlagoID, created.ID)
	_ = p.store.AddComponentTask(ctx, ComponentTask{
		TaskID:           created.ID,
		ComponentBlagoID: comp.BlagoID,
		Title:            created.Title,
		WorkflowID:       workflowID,
	})
	_ = p.store.UpsertTaskLink(ctx, TaskLink{
		Kind:    "component",
		BlagoID: comp.BlagoID,
		TaskID:  created.ID,
	})
	if linkedIssueID != "" {
		_ = p.store.UpsertTaskLink(ctx, TaskLink{
			Kind:    "issue",
			BlagoID: linkedIssueID,
			TaskID:  created.ID,
		})
	}
	p.RecordGlobalShiftActivity(ctx, comp.BlagoID)

	createdSubs := 0
	if req.SyncSubtasks {
		createdSubs, _ = p.syncComponentSubtasksLocked(ctx, userID, workspaceID, comp, created.ID, req.AgentProfileID)
	}
	return &OpenComponentTaskResult{
		Task:            created,
		Created:         true,
		SubtasksCreated: createdSubs,
	}, nil
}

func (p *BlagoPlugin) syncComponentSubtasksLocked(ctx context.Context, userID, workspaceID string, comp *Component, rootTaskID, agentProfileID string) (int, error) {
	issues := p.getComponentIssues(ctx, userID, comp.BlagoID)
	devWf, err := p.pickDefaultWorkflow(ctx, workspaceID, true)
	if err != nil {
		return 0, err
	}
	count := 0
	for _, iss := range issues {
		if iss.SubtaskID != "" {
			continue
		}
		if isClosedBlagoStatus(iss.Status) {
			continue
		}
		if strings.Contains(iss.Title, "Управление производством") || strings.Contains(iss.Title, "[MASTER]") {
			continue
		}
		if _, cerr := p.createSubtaskForIssue(ctx, workspaceID, comp, rootTaskID, devWf.ID, agentProfileID, iss, false); cerr == nil {
			count++
		}
	}
	return count, nil
}

func (p *BlagoPlugin) LaunchIssueSubtask(ctx context.Context, userID, workspaceID string, req LaunchIssueSubtaskRequest) (*pluginsdk.Task, error) {
	host := p.Host()
	if host == nil {
		return nil, errors.New("plugin host is not connected")
	}
	var target *BlagoIssue
	for _, iss := range p.getIssuesForUser(userID) {
		if iss.ID == req.IssueID {
			cp := iss
			target = &cp
			break
		}
	}
	if target == nil {
		return nil, fmt.Errorf("задача %s не найдена в кэше Благороста", req.IssueID)
	}
	if _, err := p.CheckComponentAccess(ctx, userID, target.ComponentID); err != nil {
		return nil, err
	}
	if link, _ := p.store.GetTaskLink(ctx, "issue", target.ID); link != nil && link.TaskID != "" {
		if existing, gerr := host.Tasks().Get(ctx, link.TaskID); gerr == nil && existing != nil && existing.ArchivedAt == nil {
			return existing, nil
		}
	}
	comp, err := p.store.GetComponent(ctx, target.ComponentID)
	if err != nil || comp == nil {
		return nil, fmt.Errorf("компонент #%s не найден", target.ComponentID)
	}
	parentTaskID := strings.TrimSpace(req.ParentTaskID)
	if parentTaskID == "" {
		if tasks, _ := p.listHydratedComponentTasks(ctx, workspaceID, comp); len(tasks) > 0 {
			for _, ct := range tasks {
				if !ct.Archived {
					parentTaskID = ct.TaskID
					break
				}
			}
		}
	}
	if parentTaskID == "" {
		parentTaskID = comp.RootTaskID
	}
	if parentTaskID == "" {
		return nil, errors.New("сначала создайте запуск компонента (нажмите «+ Новый запуск»)")
	}
	workflowID := strings.TrimSpace(req.WorkflowID)
	if workflowID == "" {
		wf, werr := p.pickDefaultWorkflow(ctx, workspaceID, true)
		if werr != nil {
			return nil, werr
		}
		workflowID = wf.ID
	}
	return p.createSubtaskForIssue(ctx, workspaceID, comp, parentTaskID, workflowID, req.AgentProfileID, *target, req.StartAgent)
}

func (p *BlagoPlugin) listHydratedComponentTasks(ctx context.Context, workspaceID string, comp *Component) ([]ComponentTask, error) {
	stored, err := p.store.ListComponentTasks(ctx, comp.BlagoID)
	if err != nil {
		return nil, err
	}
	seen := make(map[string]bool, len(stored))
	for _, ct := range stored {
		seen[ct.TaskID] = true
	}
	if comp.RootTaskID != "" && !seen[comp.RootTaskID] {
		stored = append([]ComponentTask{{
			TaskID:           comp.RootTaskID,
			ComponentBlagoID: comp.BlagoID,
			Title:            fmt.Sprintf("[#%s] %s", comp.BlagoID, comp.Title),
		}}, stored...)
	}

	wfNames := map[string]string{}
	stepNames := map[string]string{}
	host := p.Host()
	if host != nil && workspaceID != "" {
		if wfs, _, werr := host.Workflows().List(ctx, workspaceID, pluginsdk.Page{Limit: 100}); werr == nil {
			for _, w := range wfs {
				wfNames[w.ID] = w.Name
			}
		}
	}

	taskIssues := p.store.ListTaskIssueIDsMap(ctx)
	out := make([]ComponentTask, 0, len(stored))
	loadedWfSteps := map[string]bool{}
	for _, ct := range stored {
		if host != nil {
			t, gerr := host.Tasks().Get(ctx, ct.TaskID)
			if gerr != nil || t == nil {
				continue
			}
			// Auto-title generic component tasks from first user message if possible
			if updatedTitle := p.maybeAutoTitleComponentTask(ctx, comp, t, ""); updatedTitle != "" {
				t.Title = updatedTitle
				if issLink, lerr := p.store.GetIssueLinkByTaskID(ctx, ct.TaskID); lerr == nil && issLink != nil {
					taskIssues[ct.TaskID] = issLink.BlagoID
				}
			}
			ct.Title = t.Title
			ct.WorkflowID = t.WorkflowID
			ct.State = t.State
			ct.Archived = t.ArchivedAt != nil
			if ct.CreatedAt == "" {
				ct.CreatedAt = t.CreatedAt
			}
			if t.WorkflowID != "" && t.WorkflowStepID != "" && !loadedWfSteps[t.WorkflowID] {
				loadedWfSteps[t.WorkflowID] = true
				if steps, serr := host.Workflows().ListSteps(ctx, t.WorkflowID); serr == nil {
					for _, s := range steps {
						stepNames[s.ID] = s.Name
					}
				}
			}
			if sname, ok := stepNames[t.WorkflowStepID]; ok {
				ct.StepName = sname
			}
		}
		if name, ok := wfNames[ct.WorkflowID]; ok {
			ct.WorkflowName = name
		}
		if bid, ok := taskIssues[ct.TaskID]; ok {
			ct.BlagoIssueID = bid
		}
		out = append(out, ct)
	}
	return out, nil
}

func (p *BlagoPlugin) scheduleAutoTitle(componentBlagoID, taskID, candidateMsg string) {
	if p.Host() == nil || componentBlagoID == "" || taskID == "" {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		comp, cerr := p.store.GetComponent(ctx, componentBlagoID)
		if cerr != nil || comp == nil {
			return
		}
		t, gerr := p.Host().Tasks().Get(ctx, taskID)
		if gerr != nil || t == nil {
			return
		}
		_ = p.maybeAutoTitleComponentTask(ctx, comp, t, candidateMsg)
	}()
}

func (p *BlagoPlugin) maybeAutoTitleComponentTask(ctx context.Context, comp *Component, t *pluginsdk.Task, candidateMsg string) string {
	host := p.Host()
	if host == nil || comp == nil || t == nil || t.ArchivedAt != nil {
		return ""
	}
	defaultTitle := truncateTaskTitle(fmt.Sprintf("[#%s] %s", comp.BlagoID, comp.Title))
	curTitle := strings.TrimSpace(t.Title)
	isDefault := curTitle == defaultTitle

	existingLink, _ := p.store.GetIssueLinkByTaskID(ctx, t.ID)
	linkedIssueID := ""
	if existingLink != nil {
		linkedIssueID = existingLink.BlagoID
	}

	wfName := p.resolveWorkflowName(ctx, t.WorkspaceID, t.WorkflowID)
	isFastDev := !isFullReleaseWorkflowName(wfName)
	needsIssue := isFastDev && linkedIssueID == ""
	hasCompPrefix := strings.Contains(curTitle, "[#"+comp.BlagoID+"]")
	hasIssuePrefix := linkedIssueID == "" || strings.Contains(curTitle, "["+linkedIssueID+"]")
	if !isDefault && !needsIssue && hasCompPrefix && hasIssuePrefix {
		return ""
	}

	p.autoTitlingMu.Lock()
	if p.autoTitling[t.ID] {
		p.autoTitlingMu.Unlock()
		return ""
	}
	p.autoTitling[t.ID] = true
	p.autoTitlingMu.Unlock()
	defer func() {
		p.autoTitlingMu.Lock()
		delete(p.autoTitling, t.ID)
		p.autoTitlingMu.Unlock()
	}()

	var shortTitle string
	var firstUserMsg string
	if isDefault {
		firstUserMsg = extractCleanUserMessage(candidateMsg, t.Description)
		if firstUserMsg == "" {
			msgs, _, err := host.Messages().List(ctx, pluginsdk.MessageFilter{
				TaskIDs: []string{t.ID},
				Types:   []string{"message"},
			}, pluginsdk.Page{Limit: 15})
			if err != nil || len(msgs) == 0 {
				return ""
			}
			for _, m := range msgs {
				if m.AuthorType != "user" || strings.HasPrefix(m.Source, "plugin:") {
					continue
				}
				if cleaned := extractCleanUserMessage(m.Content, t.Description); cleaned != "" {
					firstUserMsg = cleaned
					break
				}
			}
		}
		if firstUserMsg == "" {
			return ""
		}
		prompt := fmt.Sprintf(
			"Сформулируй короткий заголовок задачи на русском языке (4-7 слов, с заглавной буквы только первое слово и имена собственные, без кавычек, без точки в конце, без префиксов и номеров) по этому сообщению пользователя:\n\n%s",
			truncateRunes(firstUserMsg, 600),
		)
		uCtx, cancel := context.WithTimeout(ctx, 12*time.Second)
		resp, uerr := host.InvokeUtilityAgent(uCtx, prompt)
		cancel()
		if uerr == nil {
			shortTitle = cleanGeneratedTitle(resp)
		}
		if shortTitle == "" {
			shortTitle = cleanGeneratedTitle(truncateRunes(firstUserMsg, 44))
		}
	} else {
		shortTitle = stripTitleBrackets(curTitle, comp.BlagoID, linkedIssueID)
		if shortTitle == "" {
			shortTitle = curTitle
		}
	}
	if shortTitle == "" {
		return ""
	}

	if needsIssue {
		if userID := p.activeBlagoUserID(ctx); userID != "" {
			issueDesc := truncateRunes(firstUserMsg, 2000)
			if issueDesc == "" {
				issueDesc = fmt.Sprintf("Задача компонента #%s «%s» (быстрая разработка).", comp.BlagoID, comp.Title)
			}
			if iid, _, ierr := p.CreateIssueInBlago(ctx, userID, t.WorkspaceID, comp.BlagoID, shortTitle, issueDesc, false, ""); ierr == nil && iid != "" {
				linkedIssueID = iid
				_ = p.store.UpsertTaskLink(ctx, TaskLink{
					Kind:    "issue",
					BlagoID: linkedIssueID,
					TaskID:  t.ID,
				})
			}
		}
	}

	newTitle := formatTaskTitleWithIssue(comp.BlagoID, linkedIssueID, shortTitle)
	if newTitle == "" || newTitle == curTitle {
		return ""
	}
	if _, uerr := host.Tasks().Update(ctx, pluginsdk.UpdateTaskInput{
		ID:    t.ID,
		Title: &newTitle,
	}); uerr != nil {
		return ""
	}
	_ = p.store.AddComponentTask(ctx, ComponentTask{
		TaskID:           t.ID,
		ComponentBlagoID: comp.BlagoID,
		Title:            newTitle,
		WorkflowID:       t.WorkflowID,
	})
	return newTitle
}

func stripTitleBrackets(title, compID, issueID string) string {
	s := strings.TrimSpace(title)
	for {
		trimmed := s
		if compID != "" && strings.HasPrefix(trimmed, "[#"+compID+"]") {
			trimmed = strings.TrimSpace(strings.TrimPrefix(trimmed, "[#"+compID+"]"))
		}
		if issueID != "" && strings.HasPrefix(trimmed, "["+issueID+"]") {
			trimmed = strings.TrimSpace(strings.TrimPrefix(trimmed, "["+issueID+"]"))
		}
		if trimmed == s {
			break
		}
		s = trimmed
	}
	return s
}

func isFullReleaseWorkflowName(name string) bool {
	low := strings.ToLower(strings.TrimSpace(name))
	return strings.Contains(low, "полный") || strings.Contains(low, "bmad") || strings.Contains(low, "релиз")
}

func (p *BlagoPlugin) resolveWorkflowName(ctx context.Context, workspaceID, workflowID string) string {
	host := p.Host()
	if host == nil || workspaceID == "" || workflowID == "" {
		return ""
	}
	wfs, _, err := host.Workflows().List(ctx, workspaceID, pluginsdk.Page{Limit: 100})
	if err != nil {
		return ""
	}
	for _, w := range wfs {
		if w.ID == workflowID {
			return w.Name
		}
	}
	return ""
}

func (p *BlagoPlugin) activeBlagoUserID(ctx context.Context) string {
	accts, err := p.store.ListActiveUserAccounts(ctx)
	if err != nil || len(accts) == 0 {
		return ""
	}
	return accts[0].UserID
}

const kandevTaskTitleMaxRunes = 60

func truncateTaskTitle(s string) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) <= kandevTaskTitleMaxRunes {
		return string(r)
	}
	return string(r[:kandevTaskTitleMaxRunes-1]) + "…"
}

func formatTaskTitleWithIssue(compID, issueID, title string) string {
	t := strings.TrimSpace(title)
	if issueID != "" && !strings.Contains(t, issueID) {
		if strings.HasPrefix(t, "[#"+compID+"]") {
			rest := strings.TrimSpace(strings.TrimPrefix(t, "[#"+compID+"]"))
			return truncateTaskTitle(fmt.Sprintf("[#%s][%s] %s", compID, issueID, rest))
		}
		return truncateTaskTitle(fmt.Sprintf("[#%s][%s] %s", compID, issueID, t))
	}
	if !strings.Contains(t, "#"+compID) {
		return truncateTaskTitle(fmt.Sprintf("[#%s] %s", compID, t))
	}
	return truncateTaskTitle(t)
}

var (
	kandevSystemTagRE      = regexp.MustCompile(`(?s)<kandev-system>.*?</kandev-system>`)
	workflowInstructionsRE = regexp.MustCompile(`(?s)## Workflow instructions.*?<!--\s*/workflow-instructions\s*-->`)
)

func stripKandevSystemTags(s string) string {
	s = workflowInstructionsRE.ReplaceAllString(s, "")
	s = kandevSystemTagRE.ReplaceAllString(s, "")
	return strings.TrimSpace(s)
}

func extractCleanUserMessage(rawContent, taskDescription string) string {
	txt := stripKandevSystemTags(rawContent)
	if txt == "" {
		return ""
	}
	desc := strings.TrimSpace(taskDescription)
	if desc != "" && strings.HasPrefix(txt, desc) {
		txt = strings.TrimSpace(txt[len(desc):])
	}
	// Resilient fallback when Kandev prepends the component brief + MCP tools block to the first user message
	if strings.HasPrefix(txt, "Компонент Благороста **#") {
		if idx := strings.Index(txt, "### Инструменты Благороста (MCP)"); idx >= 0 {
			afterMCP := txt[idx:]
			if sep := strings.Index(afterMCP, "\n\n"); sep >= 0 {
				txt = strings.TrimSpace(afterMCP[sep+2:])
			} else if sep := strings.Index(afterMCP, "\r\n\r\n"); sep >= 0 {
				txt = strings.TrimSpace(afterMCP[sep+4:])
			} else {
				return ""
			}
		}
	}
	if txt == "" {
		return ""
	}
	// Skip auto-injected workflow step prompts
	if strings.HasPrefix(txt, "Реализуй задачу, создай Pull Request") ||
		strings.HasPrefix(txt, "Выполни этап ") ||
		strings.HasPrefix(txt, "Выполни задачу по строгому порядку") {
		return ""
	}
	return txt
}

func truncateRunes(s string, max int) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) <= max {
		return string(r)
	}
	return string(r[:max])
}

func cleanGeneratedTitle(s string) string {
	s = strings.TrimSpace(s)
	if idx := strings.IndexAny(s, "\r\n"); idx >= 0 {
		s = s[:idx]
	}
	s = strings.Trim(s, `"'«»`+"`*#.- ")
	s = strings.Join(strings.Fields(s), " ")
	return truncateRunes(s, 44)
}

func (p *BlagoPlugin) createSubtaskForIssue(
	ctx context.Context,
	workspaceID string,
	comp *Component,
	parentTaskID, workflowID, agentProfileID string,
	iss BlagoIssue,
	startAgent bool,
) (*pluginsdk.Task, error) {
	host := p.Host()
	if host == nil {
		return nil, errors.New("plugin host is not connected")
	}
	repos := make([]pluginsdk.PluginTaskRepository, 0, len(comp.RepoIDs))
	for _, rid := range comp.RepoIDs {
		if rid != "" {
			repos = append(repos, pluginsdk.PluginTaskRepository{RepositoryID: rid})
		}
	}
	parentID := parentTaskID
	desc := fmt.Sprintf("Задача Благороста **%s** (компонент #%s «%s»).\n\n%s\n\nКоммиты оформлять в формате `[%s][@ant] <тип>: <действие> — <зачем>`.",
		iss.ID, comp.BlagoID, comp.Title, strings.TrimSpace(iss.Description), iss.ID)

	input := pluginsdk.CreateTaskInput{
		WorkspaceID:  workspaceID,
		WorkflowID:   workflowID,
		ParentID:     &parentID,
		Title:        truncateTaskTitle(fmt.Sprintf("[%s] %s", iss.ID, iss.Title)),
		Description:  desc,
		StartAgent:   startAgent,
		Repositories: repos,
		Metadata: map[string]any{
			"blago_kind":         "issue",
			"blago_issue_id":     iss.ID,
			"blago_component_id": comp.BlagoID,
			"blago_project_id":   comp.ProjectBlagoID,
		},
	}
	if strings.TrimSpace(agentProfileID) != "" {
		ap := strings.TrimSpace(agentProfileID)
		input.Launch = &pluginsdk.PluginTaskLaunchOptions{AgentProfileID: &ap}
	}
	created, err := host.Tasks().Create(ctx, input)
	if err != nil {
		return nil, fmt.Errorf("create subtask for %s: %w", iss.ID, err)
	}
	_ = p.store.UpsertTaskLink(ctx, TaskLink{
		Kind:     "issue",
		BlagoID:  iss.ID,
		TaskID:   created.ID,
		ParentID: parentTaskID,
	})
	p.RecordGlobalShiftActivity(ctx, comp.BlagoID)
	return created, nil
}

func (p *BlagoPlugin) pickDefaultWorkflow(ctx context.Context, workspaceID string, preferDevelopment bool) (*pluginsdk.Workflow, error) {
	host := p.Host()
	if host == nil {
		return nil, errors.New("plugin host is not connected")
	}
	wfs, _, err := host.Workflows().List(ctx, workspaceID, pluginsdk.Page{Limit: 50})
	if err != nil {
		return nil, fmt.Errorf("list workflows: %w", err)
	}
	if len(wfs) == 0 {
		return nil, errors.New("в воркспейсе нет доступных Workflows")
	}
	if preferDevelopment {
		for i := range wfs {
			if strings.EqualFold(wfs[i].Name, "Development") {
				return &wfs[i], nil
			}
		}
	} else {
		for i := range wfs {
			if strings.Contains(strings.ToLower(wfs[i].Name), "полный релиз") {
				return &wfs[i], nil
			}
		}
	}
	return &wfs[0], nil
}

func buildComponentTaskDescription(comp *Component, projectTitle string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Компонент Благороста **#%s — %s**", comp.BlagoID, comp.Title)
	if projectTitle != "" {
		fmt.Fprintf(&b, " (проект «%s»)", projectTitle)
	}
	b.WriteString(".\n\n")
	if strings.TrimSpace(comp.Description) != "" {
		b.WriteString(strings.TrimSpace(comp.Description))
		b.WriteString("\n\n")
	}
	b.WriteString("### Инструменты Благороста (MCP)\n")
	b.WriteString("- `get_component` — получить описание, артефакты и задачи компонента.\n")
	b.WriteString("- `search_artifacts` / `read_artifact` / `save_artifact` — работа с PRD, архитектурой, UX и документацией.\n")
	b.WriteString("- `query_project_chat` / `list_project_meetings` — контекст переписки и звонков проекта.\n")
	b.WriteString("- `create_issue` / `sync_subtasks` — создание задач в Благоросте и подзадач в BLAGODEV.\n")
	return b.String()
}

var frontmatterStatusRE = regexp.MustCompile(`(?m)^status:\s*.*$`)

func (p *BlagoPlugin) UpdateIssueStatusInBlago(ctx context.Context, userID, issueID, newStatus string) error {
	newStatus = strings.ToUpper(strings.TrimSpace(newStatus))
	if newStatus == "" {
		return errors.New("status обязателен")
	}
	tr, acct, err := p.getUserTransport(userID)
	if err != nil {
		return err
	}
	issueFile := findIssueFile(acct.BlagoDir, issueID)
	if issueFile == "" {
		return fmt.Errorf("файл задачи %s не найден в кэше Благороста", issueID)
	}
	raw, err := os.ReadFile(issueFile)
	if err != nil {
		return err
	}
	updated := frontmatterStatusRE.ReplaceAllString(string(raw), "status: "+newStatus)
	if updated == string(raw) {
		return nil
	}
	if err := os.WriteFile(issueFile, []byte(updated), 0o644); err != nil {
		return err
	}
	// Update in-memory cache immediately
	p.issuesMu.Lock()
	if list, ok := p.userIssues[userID]; ok {
		for i := range list {
			if list[i].ID == issueID {
				list[i].Status = newStatus
			}
		}
		p.userIssues[userID] = list
	}
	p.issuesMu.Unlock()

	rel, err := filepath.Rel(acct.BlagoDir, issueFile)
	if err != nil {
		return err
	}
	go func() {
		pctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		_ = tr.PushPaths(pctx, []string{rel})
	}()
	return nil
}

var issueIDTokenRE = regexp.MustCompile(`\b[A-Z0-9]{2,6}-\d+\b`)

func (p *BlagoPlugin) CreateIssueInBlago(ctx context.Context, userID, workspaceID, componentID, title, description string, createSubtask bool, linkToTaskID string) (string, *pluginsdk.Task, error) {
	if _, err := p.CheckComponentAccess(ctx, userID, componentID); err != nil {
		return "", nil, err
	}
	linkToTaskID = strings.TrimSpace(linkToTaskID)
	// If this BLAGODEV task is already linked to a Blagorost issue, reuse it to avoid duplicates.
	if !createSubtask && linkToTaskID != "" {
		if existingLink, lerr := p.store.GetIssueLinkByTaskID(ctx, linkToTaskID); lerr == nil && existingLink != nil && existingLink.BlagoID != "" {
			return existingLink.BlagoID, nil, nil
		}
	}
	// Idempotency guard: if an issue with the exact same title already exists in this component, link & return it instead of creating a duplicate.
	normTitle := strings.ToLower(strings.TrimSpace(title))
	for _, existing := range p.getComponentIssues(ctx, userID, componentID) {
		if strings.ToLower(strings.TrimSpace(existing.Title)) == normTitle && existing.ID != "" {
			if !createSubtask && linkToTaskID != "" {
				p.linkIssueToTask(ctx, componentID, existing.ID, linkToTaskID)
			}
			return existing.ID, nil, nil
		}
	}
	tr, acct, err := p.getUserTransport(userID)
	if err != nil {
		return "", nil, err
	}
	rawOut, err := tr.CreateIssue(ctx, componentID, title, description)
	if err != nil {
		return "", nil, err
	}
	issueID := issueIDTokenRE.FindString(rawOut)
	if issueID == "" {
		issueID = strings.TrimSpace(rawOut)
	}
	if !createSubtask && linkToTaskID != "" && issueID != "" {
		p.linkIssueToTask(ctx, componentID, issueID, linkToTaskID)
	}
	// Refresh index and move newly created issue to IN_PROGRESS in background so MCP returns immediately
	go func() {
		bgCtx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		_ = p.indexUserBlagoDir(bgCtx, userID, acct.BlagoDir)
		if issueID != "" {
			_ = p.UpdateIssueStatusInBlago(bgCtx, userID, issueID, "IN_PROGRESS")
		}
	}()

	var sub *pluginsdk.Task
	if createSubtask && issueID != "" && workspaceID != "" {
		if created, serr := p.LaunchIssueSubtask(ctx, userID, workspaceID, LaunchIssueSubtaskRequest{
			IssueID:    issueID,
			StartAgent: false,
		}); serr == nil {
			sub = created
		}
	}
	return issueID, sub, nil
}

func (p *BlagoPlugin) linkIssueToTask(ctx context.Context, componentID, issueID, taskID string) {
	if issueID == "" || taskID == "" {
		return
	}
	_ = p.store.UpsertTaskLink(ctx, TaskLink{
		Kind:    "issue",
		BlagoID: issueID,
		TaskID:  taskID,
	})
	host := p.Host()
	if host == nil {
		return
	}
	if t, err := host.Tasks().Get(ctx, taskID); err == nil && t != nil && !strings.Contains(t.Title, issueID) {
		newTitle := formatTaskTitleWithIssue(componentID, issueID, t.Title)
		if _, uerr := host.Tasks().Update(ctx, pluginsdk.UpdateTaskInput{
			ID:    taskID,
			Title: &newTitle,
		}); uerr == nil {
			_ = p.store.AddComponentTask(ctx, ComponentTask{
				TaskID:           taskID,
				ComponentBlagoID: componentID,
				Title:            newTitle,
				WorkflowID:       t.WorkflowID,
			})
		}
	}
}

func (p *BlagoPlugin) SaveArtifact(ctx context.Context, userID string, req SaveArtifactRequest) (*Artifact, error) {
	if req.Scope != "project" && req.Scope != "component" {
		return nil, errors.New("scope должен быть 'project' или 'component'")
	}
	var acct *UserAccount
	var err error
	var baseDir string
	if req.Scope == "project" {
		acct, err = p.CheckProjectAccess(ctx, userID, req.TargetID)
		if err != nil {
			return nil, err
		}
		baseDir, err = p.resolveProjectDirForUser(ctx, userID, req.TargetID)
		if err != nil {
			return nil, err
		}
	} else {
		acct, err = p.CheckComponentAccess(ctx, userID, req.TargetID)
		if err != nil {
			return nil, err
		}
		comp, cerr := p.store.GetComponent(ctx, req.TargetID)
		if cerr != nil || comp == nil {
			return nil, fmt.Errorf("компонент #%s не найден", req.TargetID)
		}
		projDir, perr := p.resolveProjectDirForUser(ctx, userID, comp.ProjectBlagoID)
		if perr != nil {
			return nil, perr
		}
		baseDir = filepath.Join(projDir, "components", comp.Slug)
	}

	reqDir := filepath.Join(baseDir, "requirements")
	if err := os.MkdirAll(reqDir, 0o755); err != nil {
		return nil, err
	}
	filename := strings.TrimSpace(req.Filename)
	if filename == "" {
		filename = slugifyFilename(req.Title) + ".md"
	}
	if !strings.HasSuffix(filename, ".md") {
		filename += ".md"
	}
	fullPath := filepath.Join(reqDir, filepath.Base(filename))
	body := req.Content
	if !strings.HasPrefix(strings.TrimSpace(body), "---") {
		body = fmt.Sprintf("---\ntitle: %q\ntype: %s\n---\n\n%s\n", req.Title, defaultStr(req.Kind, "doc"), body)
	}
	if err := os.WriteFile(fullPath, []byte(body), 0o644); err != nil {
		return nil, err
	}
	publishMode := req.PublishMode
	if publishMode != "auto" {
		publishMode = "manual"
	}
	publishStatus := "pending_approval"
	if publishMode == "auto" {
		if tr, _, terr := p.getUserTransport(userID); terr == nil {
			if rel, rerr := filepath.Rel(acct.BlagoDir, fullPath); rerr == nil {
				if perr := tr.PushPaths(ctx, []string{rel}); perr == nil {
					publishStatus = "published"
				}
			}
		}
	}
	art := Artifact{
		ID:            fmt.Sprintf("%s:%s:%s", req.Scope, req.TargetID, filepath.Base(fullPath)),
		Scope:         req.Scope,
		ScopeID:       req.TargetID,
		Kind:          classifyArtifactKind(fullPath, req.Title, req.Kind),
		Title:         req.Title,
		FilePath:      fullPath,
		PublishMode:   publishMode,
		PublishStatus: publishStatus,
		Content:       req.Content,
		UpdatedAt:     time.Now().UTC().Format(time.RFC3339),
	}
	if err := p.store.UpsertArtifact(ctx, art); err != nil {
		return nil, err
	}
	return &art, nil
}

func (p *BlagoPlugin) PublishArtifact(ctx context.Context, userID, artifactID string) (*Artifact, error) {
	art, err := p.store.GetArtifact(ctx, artifactID)
	if err != nil || art == nil {
		return nil, fmt.Errorf("артефакт %s не найден", artifactID)
	}
	if art.Scope == "project" {
		if _, err := p.CheckProjectAccess(ctx, userID, art.ScopeID); err != nil {
			return nil, err
		}
	} else {
		if _, err := p.CheckComponentAccess(ctx, userID, art.ScopeID); err != nil {
			return nil, err
		}
	}
	tr, acct, err := p.getUserTransport(userID)
	if err != nil {
		return nil, err
	}
	rel, err := filepath.Rel(acct.BlagoDir, art.FilePath)
	if err != nil {
		return nil, err
	}
	if err := tr.PushPaths(ctx, []string{rel}); err != nil {
		return nil, err
	}
	_ = p.store.UpdateArtifactPublishStatus(ctx, art.ID, "published", art.BlagoReqID)
	art.PublishStatus = "published"
	return art, nil
}

func (p *BlagoPlugin) HandleTaskEvent(ctx context.Context, ev *pluginsdk.Event) error {
	if ev == nil || ev.Payload == nil {
		return nil
	}
	isMessageEvent := strings.HasPrefix(ev.EventType, "message.")
	candidateMsg := ""
	if isMessageEvent {
		msgType := strings.ToLower(strings.TrimSpace(firstString(ev.Payload, "type")))
		if msgType != "" && msgType != "message" {
			return nil
		}
		authorType := strings.ToLower(strings.TrimSpace(firstString(ev.Payload, "author_type")))
		if authorType != "user" {
			return nil
		}
		candidateMsg = firstString(ev.Payload, "content")
	}

	taskID := firstString(ev.Payload, "task_id")
	if taskID == "" && strings.HasPrefix(ev.EventType, "task.") {
		taskID = firstString(ev.Payload, "id")
	}
	if taskID == "" {
		if taskObj, ok := ev.Payload["task"].(map[string]any); ok {
			taskID = firstString(taskObj, "id")
		}
	}
	if taskID == "" {
		return nil
	}

	// Record shift activity at most once per event and schedule auto-titling for component launch tasks
	recordedComp := false
	if ct, cerr := p.store.GetComponentTaskByTaskID(ctx, taskID); cerr == nil && ct != nil {
		p.RecordGlobalShiftActivity(ctx, ct.ComponentBlagoID)
		recordedComp = true
		p.scheduleAutoTitle(ct.ComponentBlagoID, taskID, candidateMsg)
	}
	link, err := p.store.GetTaskLinkByTaskID(ctx, taskID)
	if err == nil && link != nil && !recordedComp {
		if link.Kind == "component" {
			p.RecordGlobalShiftActivity(ctx, link.BlagoID)
			p.scheduleAutoTitle(link.BlagoID, taskID, candidateMsg)
		} else if link.Kind == "issue" && link.ParentID != "" {
			if parentCT, _ := p.store.GetComponentTaskByTaskID(ctx, link.ParentID); parentCT != nil {
				p.RecordGlobalShiftActivity(ctx, parentCT.ComponentBlagoID)
			}
		}
	}
	if !strings.HasPrefix(ev.EventType, "task.") || err != nil || link == nil || link.Kind != "issue" {
		return nil
	}
	state := firstString(ev.Payload, "state", "new_state", "to_state")
	if state == "" {
		if taskObj, ok := ev.Payload["task"].(map[string]any); ok {
			state = firstString(taskObj, "state")
		}
	}
	blagoStatus := mapKandevStateToBlago(state)
	if blagoStatus == "" {
		return nil
	}
	accounts, err := p.store.ListActiveUserAccounts(ctx)
	if err != nil || len(accounts) == 0 {
		return nil
	}
	_ = p.UpdateIssueStatusInBlago(ctx, accounts[0].UserID, link.BlagoID, blagoStatus)
	return nil
}

func mapKandevStateToBlago(state string) string {
	switch strings.ToLower(strings.TrimSpace(state)) {
	case "completed", "done":
		return "DONE"
	case "in_progress", "running", "working", "started":
		return "IN_PROGRESS"
	case "review", "in_review":
		return "IN_REVIEW"
	case "cancelled", "canceled":
		return "CANCELLED"
	case "backlog", "todo", "pending":
		return "TODO"
	default:
		return ""
	}
}

func isClosedBlagoStatus(status string) bool {
	switch strings.ToUpper(strings.TrimSpace(status)) {
	case "DONE", "COMPLETED", "CLOSED", "CANCELLED", "CANCELED":
		return true
	default:
		return false
	}
}

var nonSlugRE = regexp.MustCompile(`[^a-zA-Z0-9а-яА-ЯёЁ_-]+`)

func slugifyFilename(title string) string {
	s := strings.Trim(nonSlugRE.ReplaceAllString(strings.ToLower(strings.TrimSpace(title)), "-"), "-")
	if s == "" {
		return fmt.Sprintf("artifact-%d", time.Now().Unix())
	}
	if len([]rune(s)) > 48 {
		s = string([]rune(s)[:48])
	}
	return s
}

func defaultStr(s, fallback string) string {
	if strings.TrimSpace(s) == "" {
		return fallback
	}
	return s
}
