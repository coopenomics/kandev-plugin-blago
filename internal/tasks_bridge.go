package internal

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unicode"

	"github.com/kdlbs/kandev/pluginsdk"
)

type OpenComponentTaskRequest struct {
	ComponentID  string   `json:"component_id"`
	Op           string   `json:"op"` // "" (legacy direct create) | "prepare" | "bind"
	Title        string   `json:"title"`
	AutoTitle    bool     `json:"auto_title"`
	Description  string   `json:"description"`
	WorkflowID   string   `json:"workflow_id"`
	RepoIDs      []string `json:"repo_ids"`
	SyncSubtasks bool     `json:"sync_subtasks"`
	StartAgent   bool     `json:"start_agent"`
	TaskID       string   `json:"task_id"`
	IssueID      string   `json:"issue_id"`
}

type OpenComponentTaskResult struct {
	Task            *pluginsdk.Task `json:"task"`
	Created         bool            `json:"created"`
	SubtasksCreated int             `json:"subtasks_created"`
}

// PrepareComponentTaskResult carries the Blagorost binding for a native Kandev
// task creation payload. The native dialog creates the task through the
// first-party REST flow, so the plugin prepares the issue and metadata before
// that submit and binds the returned task id afterwards.
type PrepareComponentTaskResult struct {
	IssueID          string         `json:"issue_id"`
	TaskTitle        string         `json:"task_title"`
	TaskDescription  string         `json:"task_description"`
	Metadata         map[string]any `json:"metadata"`
	ComponentBlagoID string         `json:"component_blago_id"`
	ProjectBlagoID   string         `json:"project_blago_id"`
	WorkflowID       string         `json:"workflow_id"`
	WorkflowName     string         `json:"workflow_name,omitempty"`
	RepositoryIDs    []string       `json:"repository_ids,omitempty"`
	Warnings         []string       `json:"warnings,omitempty"`
}

type BindComponentTaskResult struct {
	Status           string `json:"status"`
	TaskID           string `json:"task_id"`
	ComponentBlagoID string `json:"component_blago_id"`
	IssueID          string `json:"issue_id,omitempty"`
}

// PrepareComponentTask creates the linked Blagorost issue for a native Kandev
// task-create dialog submit and returns the enriched title/prompt/metadata.
// The UI attaches this metadata to the native POST /api/v1/tasks payload, so
// agent profile, model, executor, workflow and per-step profile overrides all
// stay owned by the standard task-create flow.
func (p *BlagoPlugin) PrepareComponentTask(ctx context.Context, userID, workspaceID string, req OpenComponentTaskRequest) (*PrepareComponentTaskResult, error) {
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

	repoIDs := uniqueNonEmptyStrings(req.RepoIDs)
	if len(repoIDs) > 0 {
		if err := p.store.UpdateComponentRepos(ctx, comp.BlagoID, repoIDs); err == nil {
			comp.RepoIDs = repoIDs
		}
	}

	workflowID := strings.TrimSpace(req.WorkflowID)
	wfName := ""
	if workflowID == "" {
		wf, werr := p.pickDefaultWorkflow(ctx, workspaceID, false)
		if werr != nil {
			return nil, werr
		}
		workflowID = wf.ID
		wfName = wf.Name
	} else {
		wfName = p.resolveWorkflowName(ctx, workspaceID, workflowID)
	}
	projTitle := ""
	if proj != nil {
		projTitle = proj.Title
	}
	prompt := strings.TrimSpace(req.Description)
	rawTitle := strings.TrimSpace(req.Title)
	manualTitle := rawTitle != ""

	warnings := make([]string, 0, 1)
	linkedIssueID := ""
	if manualTitle {
		issueDesc := formatDefaultIssueDescription(comp, wfName)
		if iid, _, ierr := p.CreateIssueInBlago(ctx, userID, workspaceID, comp.BlagoID, rawTitle, issueDesc, false, ""); ierr == nil && iid != "" {
			linkedIssueID = iid
		} else {
			w := "не удалось создать задачу в Благоросте: "
			if ierr != nil {
				w += ierr.Error()
			} else {
				w += "пустой ID задачи"
			}
			warnings = append(warnings, w)
			log.Printf("[blago-plugin] PrepareComponentTask(%s): %s", comp.BlagoID, w)
		}
	}

	// An empty title keeps the plugin's agent-titling flow: the task starts with
	// the neutral component title and the first message generates a clean
	// Blagorost issue (title + business description) asynchronously.
	taskTitle := truncateTaskTitle(fmt.Sprintf("[#%s] %s", comp.BlagoID, comp.Title))
	if manualTitle {
		taskTitle = formatTaskTitleWithIssue(comp.BlagoID, linkedIssueID, rawTitle)
	}
	descParts := make([]string, 0, 3)
	if linkedIssueID != "" {
		descParts = append(descParts,
			fmt.Sprintf("Задача Благороста **%s**.\nКоммиты оформлять в формате `[%s][@ant] <тип>: <действие> — <зачем>`.", linkedIssueID, linkedIssueID),
		)
	}
	if prompt != "" {
		descParts = append(descParts, prompt)
	}
	descParts = append(descParts, buildComponentTaskDescription(comp, projTitle, ""))
	taskDescription := strings.Join(descParts, "\n\n")

	meta := map[string]any{
		"blago_kind":         "component",
		"blago_component_id": comp.BlagoID,
		"blago_project_id":   comp.ProjectBlagoID,
	}
	if linkedIssueID != "" {
		meta["blago_issue_id"] = linkedIssueID
	}
	if len(repoIDs) > 0 {
		meta["blago_repo_ids"] = repoIDs
	}
	fullMetadata := map[string]any{
		"source":                     "plugin:kandev-plugin-blago",
		"plugin:kandev-plugin-blago": meta,
	}
	return &PrepareComponentTaskResult{
		IssueID:          linkedIssueID,
		TaskTitle:        taskTitle,
		TaskDescription:  taskDescription,
		Metadata:         fullMetadata,
		ComponentBlagoID: comp.BlagoID,
		ProjectBlagoID:   comp.ProjectBlagoID,
		WorkflowID:       workflowID,
		WorkflowName:     wfName,
		RepositoryIDs:    repoIDs,
		Warnings:         warnings,
	}, nil
}

// BindComponentTask links the already-created native task to the component
// and Blagorost issue, then records the launch activity for Master time
// accounting. It is idempotent for retried submits of the same task id.
func (p *BlagoPlugin) BindComponentTask(ctx context.Context, userID, workspaceID string, req OpenComponentTaskRequest) (*BindComponentTaskResult, error) {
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
	taskID := strings.TrimSpace(req.TaskID)
	if taskID == "" {
		return nil, errors.New("task_id обязателен")
	}
	task, err := host.Tasks().Get(ctx, taskID)
	if err != nil || task == nil {
		if err == nil {
			err = errors.New("задача не найдена")
		}
		return nil, fmt.Errorf("задача %s: %w", taskID, err)
	}
	repoIDs := uniqueNonEmptyStrings(req.RepoIDs)
	if len(repoIDs) > 0 {
		if err := p.store.UpdateComponentRepos(ctx, comp.BlagoID, repoIDs); err == nil {
			comp.RepoIDs = repoIDs
		}
	}
	if err := p.store.UpdateComponentRootTask(ctx, comp.BlagoID, taskID); err != nil {
		return nil, err
	}
	_ = p.store.AddComponentTask(ctx, ComponentTask{
		TaskID:           taskID,
		ComponentBlagoID: comp.BlagoID,
		Title:            task.Title,
		WorkflowID:       task.WorkflowID,
	})
	if err := p.store.UpsertTaskLink(ctx, TaskLink{
		Kind:    "component",
		BlagoID: comp.BlagoID,
		TaskID:  taskID,
	}); err != nil {
		return nil, err
	}
	issueID := strings.TrimSpace(req.IssueID)
	if issueID == "" {
		issueID = extractIssueIDFromMetadata(task.Metadata)
	}
	if issueID == "" {
		if ids := extractIssueIDsFromTitle(task.Title); len(ids) > 0 {
			issueID = ids[0]
		}
	}
	if issueID != "" {
		_ = p.store.UpsertTaskLink(ctx, TaskLink{
			Kind:    "issue",
			BlagoID: issueID,
			TaskID:  taskID,
		})
		_ = p.store.BindActiveShiftTaskActivityIssue(ctx, taskID, issueID)
	}
	p.RecordGlobalShiftTaskActivity(ctx, comp.BlagoID, taskID, issueID)
	if issueID == "" && strings.TrimSpace(req.Description) != "" {
		p.scheduleAutoTitle(comp.BlagoID, taskID, strings.TrimSpace(req.Description))
	}
	return &BindComponentTaskResult{
		Status:           "ok",
		TaskID:           taskID,
		ComponentBlagoID: comp.BlagoID,
		IssueID:          issueID,
	}, nil
}

func uniqueNonEmptyStrings(raw []string) []string {
	seen := make(map[string]bool, len(raw))
	out := make([]string, 0, len(raw))
	for _, item := range raw {
		value := strings.TrimSpace(item)
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		out = append(out, value)
	}
	return out
}

type LaunchIssueSubtaskRequest struct {
	IssueID      string `json:"issue_id"`
	ParentTaskID string `json:"parent_task_id"`
	WorkflowID   string `json:"workflow_id"`
	StartAgent   bool   `json:"start_agent"`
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

	primaryRepos, primaryRepo, extraRepos := p.resolvePrimaryAndExtraRepos(ctx, workspaceID, comp.RepoIDs)
	if len(primaryRepos) == 0 {
		return nil, errors.New("выберите хотя бы один репозиторий для компонента")
	}
	extraReposSection := formatExtraReposSection(primaryRepo.Name, extraRepos)

	projTitle := ""
	if proj != nil {
		projTitle = proj.Title
	}
	wfName := p.resolveWorkflowName(ctx, workspaceID, workflowID)

	rawTitle := strings.TrimSpace(req.Title)
	issueTitle := rawTitle
	if issueTitle == "" {
		issueTitle = strings.TrimSpace(comp.Title)
	}
	linkedIssueID := ""
	if issueTitle != "" {
		issueDesc := formatDefaultIssueDescription(comp, wfName)
		if iid, _, ierr := p.CreateIssueInBlago(ctx, userID, workspaceID, comp.BlagoID, issueTitle, issueDesc, false, ""); ierr == nil && iid != "" {
			linkedIssueID = iid
		}
	}

	taskTitle := rawTitle
	if taskTitle == "" {
		taskTitle = truncateTaskTitle(fmt.Sprintf("[#%s] %s", comp.BlagoID, comp.Title))
	} else {
		taskTitle = formatTaskTitleWithIssue(comp.BlagoID, linkedIssueID, taskTitle)
	}
	desc := buildComponentTaskDescription(comp, projTitle, extraReposSection)
	if linkedIssueID != "" {
		desc = fmt.Sprintf("Задача Благороста **%s**.\nКоммиты оформлять в формате `[%s][@ant] <тип>: <действие> — <зачем>`.\n\n%s",
			linkedIssueID, linkedIssueID, desc)
	}
	meta := map[string]any{
		"blago_kind":         "component",
		"blago_component_id": comp.BlagoID,
		"blago_project_id":   comp.ProjectBlagoID,
	}
	if len(extraRepos) > 0 {
		extraIDs := make([]string, 0, len(extraRepos))
		for _, er := range extraRepos {
			extraIDs = append(extraIDs, er.ID)
		}
		meta["blago_extra_repo_ids"] = extraIDs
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
		Repositories: primaryRepos,
		Metadata:     meta,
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
	p.RecordGlobalShiftTaskActivity(ctx, comp.BlagoID, created.ID, linkedIssueID)

	createdSubs := 0
	if req.SyncSubtasks {
		createdSubs, _ = p.syncComponentSubtasksLocked(ctx, userID, workspaceID, comp, created.ID)
	}
	return &OpenComponentTaskResult{
		Task:            created,
		Created:         true,
		SubtasksCreated: createdSubs,
	}, nil
}

func (p *BlagoPlugin) syncComponentSubtasksLocked(ctx context.Context, userID, workspaceID string, comp *Component, rootTaskID string) (int, error) {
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
		if _, cerr := p.createSubtaskForIssue(ctx, workspaceID, comp, rootTaskID, devWf.ID, iss, false); cerr == nil {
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
	return p.createSubtaskForIssue(ctx, workspaceID, comp, parentTaskID, workflowID, *target, req.StartAgent)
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
			// Dispatch auto-titling asynchronously so opening a component on /blago never blocks on LLM calls.
			if t.ArchivedAt == nil {
				defaultTitle := truncateTaskTitle(fmt.Sprintf("[#%s] %s", comp.BlagoID, comp.Title))
				curTitle := strings.TrimSpace(t.Title)
				linkedID := taskIssues[ct.TaskID]
				if needsTaskTitleNormalization(curTitle, defaultTitle, comp.BlagoID, linkedID) {
					p.scheduleAutoTitle(comp.BlagoID, t.ID, "")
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

var (
	utilityTitleTimeout    = 60 * time.Second
	utilityTitleRetryDelay = 2 * time.Second
)

func (p *BlagoPlugin) scheduleAutoTitle(componentBlagoID, taskID, candidateMsg string) {
	if p.Host() == nil || componentBlagoID == "" || taskID == "" {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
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

type utilityAgentInvoker interface {
	InvokeUtilityAgent(ctx context.Context, prompt string, options ...pluginsdk.UtilityAgentOptions) (string, error)
}

func (p *BlagoPlugin) generateTitleViaUtilityAgent(ctx context.Context, host utilityAgentInvoker, taskID, userMsg string) string {
	title, _ := p.generateIssueMetaViaUtilityAgent(ctx, host, taskID, userMsg)
	return title
}

func (p *BlagoPlugin) generateIssueMetaViaUtilityAgent(ctx context.Context, host utilityAgentInvoker, taskID, userMsg string) (string, string) {
	prompt := fmt.Sprintf(
		"Сформулируй по смыслу сообщения пользователя краткий заголовок и чистое деловое описание задачи Благороста на русском языке.\n"+
			"Игнорируй приветствия, вводные слова, оговорки и нецензурную лексику из голосовой диктовки.\n\n"+
			"Верни ответ строго в формате:\n"+
			"Заголовок: <3–7 слов, до 44 символов, с заглавной буквы только первое слово и имена собственные, без кавычек и точки в конце>\n"+
			"Описание:\n"+
			"<1–2 коротких абзаца или маркированный список из 2–5 пунктов: цель задачи, контекст и ожидаемый результат; до 1000 символов, деловой стиль, без заголовков #>\n\n"+
			"Сообщение пользователя:\n%s",
		truncateRunes(userMsg, 3000),
	)
	for attempt := 0; attempt < 2; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return "", ""
			case <-time.After(utilityTitleRetryDelay):
			}
		}
		start := time.Now()
		uCtx, cancel := context.WithTimeout(ctx, utilityTitleTimeout)
		resp, uerr := host.InvokeUtilityAgent(uCtx, prompt)
		cancel()
		if uerr == nil {
			title, desc := parseGeneratedIssueMeta(resp)
			if title != "" {
				return title, desc
			}
			log.Printf("[blago-plugin] autoTitle(%s): utility agent returned empty title (attempt %d, raw=%q)", taskID, attempt+1, truncateRunes(resp, 120))
		} else {
			log.Printf("[blago-plugin] autoTitle(%s): InvokeUtilityAgent failed (attempt %d, elapsed=%s): %v", taskID, attempt+1, time.Since(start).Round(time.Millisecond), uerr)
		}
		// Only retry on fast transient errors (e.g. host utility instance restarting), not after a full timeout.
		if time.Since(start) >= 15*time.Second || ctx.Err() != nil {
			break
		}
	}
	return "", ""
}

func (p *BlagoPlugin) maybeAutoTitleComponentTask(ctx context.Context, comp *Component, t *pluginsdk.Task, candidateMsg string) string {
	host := p.Host()
	if host == nil || comp == nil || t == nil || t.ArchivedAt != nil {
		return ""
	}
	defaultTitle := truncateTaskTitle(fmt.Sprintf("[#%s] %s", comp.BlagoID, comp.Title))
	curTitle := strings.TrimSpace(t.Title)

	existingLink, _ := p.store.GetIssueLinkByTaskID(ctx, t.ID)
	linkedIssueID := ""
	if existingLink != nil {
		linkedIssueID = existingLink.BlagoID
	}

	// If the user or agent explicitly moved the task to another known component in its title
	// (e.g. "[#84][FD9-1] ..." while blago.db still holds stale "[#82][7A2-1]"), rebind the
	// store to the new component/issue instead of overwriting or prepending stale prefixes.
	titleCompIDs, titleIssueIDs, _ := extractLeadingBrackets(curTitle)
	if len(titleCompIDs) == 1 && titleCompIDs[0] != comp.BlagoID {
		if reboundComp, rerr := p.store.GetComponent(ctx, titleCompIDs[0]); rerr == nil && reboundComp != nil {
			comp = reboundComp
			defaultTitle = truncateTaskTitle(fmt.Sprintf("[#%s] %s", comp.BlagoID, comp.Title))
			_ = p.store.AddComponentTask(ctx, ComponentTask{
				TaskID:           t.ID,
				ComponentBlagoID: comp.BlagoID,
				Title:            curTitle,
				WorkflowID:       t.WorkflowID,
			})
			_ = p.store.UpsertTaskLink(ctx, TaskLink{
				Kind:    "component",
				BlagoID: comp.BlagoID,
				TaskID:  t.ID,
			})
			if len(titleIssueIDs) == 1 && titleIssueIDs[0] != "" {
				linkedIssueID = titleIssueIDs[0]
				_ = p.store.UpsertTaskLink(ctx, TaskLink{
					Kind:    "issue",
					BlagoID: linkedIssueID,
					TaskID:  t.ID,
				})
				_ = p.store.BindActiveShiftTaskActivityIssue(ctx, t.ID, linkedIssueID)
			} else {
				linkedIssueID = ""
			}
		}
	}

	isDefault := curTitle == defaultTitle
	wfName := p.resolveWorkflowName(ctx, t.WorkspaceID, t.WorkflowID)
	needsIssue := linkedIssueID == ""
	if !needsTaskTitleNormalization(curTitle, defaultTitle, comp.BlagoID, linkedIssueID) {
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
	var generatedDesc string
	loadFirstUserMsg := func() string {
		if firstUserMsg != "" {
			return firstUserMsg
		}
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
		return firstUserMsg
	}
	if isDefault {
		if loadFirstUserMsg() == "" {
			return ""
		}
		shortTitle, generatedDesc = p.generateIssueMetaViaUtilityAgent(ctx, host, t.ID, firstUserMsg)
		if shortTitle == "" {
			shortTitle = fallbackTitleFromMessage(firstUserMsg)
		}
	} else {
		shortTitle = stripTitleBrackets(curTitle, comp.BlagoID, linkedIssueID)
		if shortTitle == "" {
			shortTitle = curTitle
		}
		if needsIssue && loadFirstUserMsg() != "" {
			_, generatedDesc = p.generateIssueMetaViaUtilityAgent(ctx, host, t.ID, firstUserMsg)
		}
	}
	if shortTitle == "" {
		return ""
	}

	// Re-fetch link & task state in case the user or agent already created an issue or renamed the task
	// while the utility agent was generating the title.
	if freshLink, _ := p.store.GetIssueLinkByTaskID(ctx, t.ID); freshLink != nil && freshLink.BlagoID != "" {
		linkedIssueID = freshLink.BlagoID
		needsIssue = false
	}
	if fresh, ferr := host.Tasks().Get(ctx, t.ID); ferr == nil && fresh != nil {
		t = fresh
		curTitle = strings.TrimSpace(fresh.Title)
		if isDefault && curTitle != defaultTitle {
			if stripped := stripTitleBrackets(curTitle, comp.BlagoID, linkedIssueID); stripped != "" {
				shortTitle = stripped
			}
		}
	}

	if needsIssue {
		if userID := p.activeBlagoUserID(ctx); userID != "" {
			issueDesc := strings.TrimSpace(generatedDesc)
			if issueDesc == "" {
				issueDesc = fallbackDescriptionFromMessage(firstUserMsg)
			}
			if issueDesc == "" {
				issueDesc = formatDefaultIssueDescription(comp, wfName)
			}
			if iid, _, ierr := p.CreateIssueInBlago(ctx, userID, t.WorkspaceID, comp.BlagoID, shortTitle, issueDesc, false, t.ID); ierr == nil && iid != "" {
				linkedIssueID = iid
				_ = p.store.UpsertTaskLink(ctx, TaskLink{
					Kind:    "issue",
					BlagoID: linkedIssueID,
					TaskID:  t.ID,
				})
				_ = p.store.BindActiveShiftTaskActivityIssue(ctx, t.ID, linkedIssueID)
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

var (
	leadingCompBracketRE  = regexp.MustCompile(`^\[#(\d+)\]\s*`)
	leadingIssueBracketRE = regexp.MustCompile(`^\[([A-Z0-9]{2,6}-\d+)\]\s*`)
)

func extractLeadingBrackets(title string) (compIDs []string, issueIDs []string, clean string) {
	s := strings.TrimSpace(title)
	for {
		if m := leadingCompBracketRE.FindStringSubmatchIndex(s); m != nil && m[0] == 0 {
			compIDs = append(compIDs, s[m[2]:m[3]])
			s = strings.TrimSpace(s[m[1]:])
			continue
		}
		if m := leadingIssueBracketRE.FindStringSubmatchIndex(s); m != nil && m[0] == 0 {
			issueIDs = append(issueIDs, s[m[2]:m[3]])
			s = strings.TrimSpace(s[m[1]:])
			continue
		}
		break
	}
	return compIDs, issueIDs, s
}

func needsTaskTitleNormalization(curTitle, defaultTitle, compID, linkedIssueID string) bool {
	curTitle = strings.TrimSpace(curTitle)
	if curTitle == defaultTitle || linkedIssueID == "" {
		return true
	}
	titleCompIDs, titleIssueIDs, _ := extractLeadingBrackets(curTitle)
	if len(titleCompIDs) != 1 || titleCompIDs[0] != compID {
		return true
	}
	if len(titleIssueIDs) != 1 || titleIssueIDs[0] != linkedIssueID {
		return true
	}
	return false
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
		if loc := leadingCompBracketRE.FindStringIndex(trimmed); loc != nil && loc[0] == 0 {
			trimmed = strings.TrimSpace(trimmed[loc[1]:])
		}
		if loc := leadingIssueBracketRE.FindStringIndex(trimmed); loc != nil && loc[0] == 0 {
			trimmed = strings.TrimSpace(trimmed[loc[1]:])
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

func formatDefaultIssueDescription(comp *Component, wfName string) string {
	label := strings.TrimSpace(wfName)
	if label == "" {
		label = "быстрая разработка"
	}
	if comp == nil {
		return fmt.Sprintf("Задача компонента (%s).", label)
	}
	return fmt.Sprintf("Задача компонента #%s «%s» (%s).", comp.BlagoID, comp.Title, label)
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
	compID = strings.TrimSpace(compID)
	issueID = strings.TrimSpace(issueID)
	clean := stripTitleBrackets(title, compID, issueID)
	switch {
	case compID != "" && issueID != "":
		if clean == "" {
			return truncateTaskTitle(fmt.Sprintf("[#%s][%s]", compID, issueID))
		}
		return truncateTaskTitle(fmt.Sprintf("[#%s][%s] %s", compID, issueID, clean))
	case compID != "":
		if clean == "" {
			return truncateTaskTitle(fmt.Sprintf("[#%s]", compID))
		}
		return truncateTaskTitle(fmt.Sprintf("[#%s] %s", compID, clean))
	case issueID != "":
		if clean == "" {
			return truncateTaskTitle(fmt.Sprintf("[%s]", issueID))
		}
		return truncateTaskTitle(fmt.Sprintf("[%s] %s", issueID, clean))
	default:
		return truncateTaskTitle(clean)
	}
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

var autoInjectedWorkflowPromptPrefixes = []string{
	"Реализуй задачу, создай Pull Request",
	"Реализуй утверждённую спецификацию OpenSpec",
	"Сначала проверь соответствие diff открытого PR",
	"Аудит ВСЕГДА проходит через Pull Request",
	"Если правки затронули UI (components/desktop и др.)",
	"Выкати изменения на тестнет",
	"Выкати проверенный релиз в продакшн",
	"Выполни этап ",
	"Выполни задачу по строгому порядку",
}

func isAutoInjectedWorkflowPrompt(txt string) bool {
	trimmed := strings.TrimSpace(txt)
	if trimmed == "" {
		return false
	}
	for _, prefix := range autoInjectedWorkflowPromptPrefixes {
		if strings.HasPrefix(trimmed, prefix) {
			return true
		}
	}
	return false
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
	if isAutoInjectedWorkflowPrompt(txt) {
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

func truncateWords(s string, maxRunes int) string {
	s = strings.Join(strings.Fields(strings.TrimSpace(s)), " ")
	r := []rune(s)
	if len(r) <= maxRunes {
		return s
	}
	cut := string(r[:maxRunes])
	if idx := strings.LastIndex(cut, " "); idx > 0 && len([]rune(cut[:idx])) >= maxRunes/2 {
		cut = strings.TrimSpace(cut[:idx])
	}
	return strings.TrimRight(cut, ",;:-— ")
}

var (
	generatedTitlePrefixRE = regexp.MustCompile(`(?i)^(заголовок|название|тема|задача|title)\s*:\s*`)
	generatedDescMarkerRE  = regexp.MustCompile(`(?i)^(описание|суть|детали|description)\s*:\s*(.*)$`)
)

func stripCodeFences(s string) string {
	lines := strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n")
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		if strings.HasPrefix(strings.TrimSpace(line), "```") {
			continue
		}
		out = append(out, line)
	}
	return strings.TrimSpace(strings.Join(out, "\n"))
}

func cleanGeneratedTitle(s string) string {
	for _, rawLine := range strings.Split(s, "\n") {
		line := strings.TrimSpace(rawLine)
		if line == "" || strings.HasPrefix(line, "```") {
			continue
		}
		line = generatedTitlePrefixRE.ReplaceAllString(line, "")
		line = strings.Trim(line, `"'«»`+"`*#.-•— ")
		line = strings.Join(strings.Fields(line), " ")
		if line != "" {
			return truncateWords(line, 44)
		}
	}
	return ""
}

func cleanGeneratedDescription(s string) string {
	text := stripCodeFences(s)
	if text == "" {
		return ""
	}
	lines := strings.Split(text, "\n")
	cleaned := make([]string, 0, len(lines))
	prevEmpty := false
	for _, raw := range lines {
		l := strings.TrimRight(raw, " \t")
		if strings.TrimSpace(l) == "" {
			if len(cleaned) > 0 && !prevEmpty {
				cleaned = append(cleaned, "")
				prevEmpty = true
			}
			continue
		}
		cleaned = append(cleaned, l)
		prevEmpty = false
	}
	out := strings.TrimSpace(strings.Join(cleaned, "\n"))
	const maxDescRunes = 1500
	r := []rune(out)
	if len(r) <= maxDescRunes {
		return out
	}
	cut := string(r[:maxDescRunes])
	if idx := strings.LastIndex(cut, "\n"); idx > 0 && len([]rune(cut[:idx])) >= maxDescRunes/2 {
		return strings.TrimSpace(cut[:idx])
	}
	if idx := strings.LastIndex(cut, " "); idx > 0 && len([]rune(cut[:idx])) >= maxDescRunes/2 {
		return strings.TrimSpace(cut[:idx]) + "…"
	}
	return strings.TrimSpace(cut) + "…"
}

func parseGeneratedIssueMeta(raw string) (string, string) {
	cleaned := stripCodeFences(raw)
	if cleaned == "" {
		return "", ""
	}
	lines := strings.Split(cleaned, "\n")
	descIdx := -1
	descFirstLine := ""
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if m := generatedDescMarkerRE.FindStringSubmatch(trimmed); len(m) == 3 {
			descIdx = i
			descFirstLine = strings.TrimSpace(m[2])
			break
		}
	}
	if descIdx >= 0 {
		titlePart := strings.Join(lines[:descIdx], "\n")
		descLines := make([]string, 0, len(lines)-descIdx)
		if descFirstLine != "" {
			descLines = append(descLines, descFirstLine)
		}
		if descIdx+1 < len(lines) {
			descLines = append(descLines, lines[descIdx+1:]...)
		}
		return cleanGeneratedTitle(titlePart), cleanGeneratedDescription(strings.Join(descLines, "\n"))
	}

	// Unlabeled multi-line fallback: if line 1 looks like a short title and subsequent lines form body.
	firstIdx := -1
	for i, line := range lines {
		if strings.TrimSpace(line) != "" {
			firstIdx = i
			break
		}
	}
	if firstIdx < 0 {
		return "", ""
	}
	rest := ""
	if firstIdx+1 < len(lines) {
		rest = strings.TrimSpace(strings.Join(lines[firstIdx+1:], "\n"))
	}
	if rest != "" {
		firstLine := strings.TrimSpace(lines[firstIdx])
		// Handle "Заголовок:\n<title>" with no description
		if generatedTitlePrefixRE.MatchString(firstLine) && strings.TrimSpace(generatedTitlePrefixRE.ReplaceAllString(firstLine, "")) == "" {
			return cleanGeneratedTitle(rest), ""
		}
		if len([]rune(firstLine)) <= 80 {
			return cleanGeneratedTitle(firstLine), cleanGeneratedDescription(rest)
		}
	}
	return cleanGeneratedTitle(cleaned), ""
}

func fallbackDescriptionFromMessage(msg string) string {
	s := strings.Join(strings.Fields(strings.TrimSpace(msg)), " ")
	for i := 0; i < 6; i++ {
		next := strings.TrimSpace(conversationalFillerRE.ReplaceAllString(s, ""))
		if next == "" || next == s {
			break
		}
		s = next
	}
	if s == "" {
		return ""
	}
	runes := []rune(s)
	if len(runes) > 0 {
		runes[0] = unicode.ToUpper(runes[0])
		s = string(runes)
	}
	return truncateWords(s, 1000)
}

var conversationalFillerRE = regexp.MustCompile(`(?i)^(слушай|слушайте|привет|здравствуй|здравствуйте|добрый день|доброе утро|добрый вечер|короче говоря|короче|значит|в общем|смотри|смотрите|давай|давайте|пожалуйста|ну|вот|так|ок|окей|ладно|тут|есть еще кое-что|есть ещё кое-что)(?:[\s,:;.!?—-]+|$)`)

func fallbackTitleFromMessage(msg string) string {
	s := strings.Join(strings.Fields(strings.TrimSpace(msg)), " ")
	for i := 0; i < 6; i++ {
		next := strings.TrimSpace(conversationalFillerRE.ReplaceAllString(s, ""))
		if next == "" || next == s {
			break
		}
		s = next
	}
	s = strings.Trim(s, `"'«»`+"`*#.-—,:;!? ")
	if s == "" {
		s = strings.TrimSpace(msg)
	}
	runes := []rune(s)
	if len(runes) > 0 {
		runes[0] = unicode.ToUpper(runes[0])
		s = string(runes)
	}
	return truncateWords(s, 44)
}

func (p *BlagoPlugin) createSubtaskForIssue(
	ctx context.Context,
	workspaceID string,
	comp *Component,
	parentTaskID, workflowID string,
	iss BlagoIssue,
	startAgent bool,
) (*pluginsdk.Task, error) {
	host := p.Host()
	if host == nil {
		return nil, errors.New("plugin host is not connected")
	}
	primaryRepos, primaryRepo, extraRepos := p.resolvePrimaryAndExtraRepos(ctx, workspaceID, comp.RepoIDs)
	extraReposSection := formatExtraReposSection(primaryRepo.Name, extraRepos)
	parentID := parentTaskID
	desc := fmt.Sprintf("Задача Благороста **%s** (компонент #%s «%s»).\n\n%s\n\nКоммиты оформлять в формате `[%s][@ant] <тип>: <действие> — <зачем>`.",
		iss.ID, comp.BlagoID, comp.Title, strings.TrimSpace(iss.Description), iss.ID)
	if extraReposSection != "" {
		desc += "\n\n" + extraReposSection
	}

	meta := map[string]any{
		"blago_kind":         "issue",
		"blago_issue_id":     iss.ID,
		"blago_component_id": comp.BlagoID,
		"blago_project_id":   comp.ProjectBlagoID,
	}
	if len(extraRepos) > 0 {
		extraIDs := make([]string, 0, len(extraRepos))
		for _, er := range extraRepos {
			extraIDs = append(extraIDs, er.ID)
		}
		meta["blago_extra_repo_ids"] = extraIDs
	}

	input := pluginsdk.CreateTaskInput{
		WorkspaceID:  workspaceID,
		WorkflowID:   workflowID,
		ParentID:     &parentID,
		Title:        truncateTaskTitle(fmt.Sprintf("[%s] %s", iss.ID, iss.Title)),
		Description:  desc,
		StartAgent:   startAgent,
		Repositories: primaryRepos,
		Metadata:     meta,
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
	p.RecordGlobalShiftTaskActivity(ctx, comp.BlagoID, created.ID, iss.ID)
	return created, nil
}

func selectDefaultWorkflow(wfs []pluginsdk.Workflow, preferSubtaskWorkflow bool) *pluginsdk.Workflow {
	if len(wfs) == 0 {
		return nil
	}
	if preferSubtaskWorkflow {
		for i := range wfs {
			if strings.Contains(strings.ToLower(wfs[i].Name), "подзадача релиза") {
				return &wfs[i]
			}
		}
		for i := range wfs {
			if strings.EqualFold(wfs[i].Name, "Development") {
				return &wfs[i]
			}
		}
	} else {
		for i := range wfs {
			if strings.Contains(strings.ToLower(wfs[i].Name), "полный релиз") {
				return &wfs[i]
			}
		}
	}
	return &wfs[0]
}

func (p *BlagoPlugin) pickDefaultWorkflow(ctx context.Context, workspaceID string, preferSubtaskWorkflow bool) (*pluginsdk.Workflow, error) {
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
	return selectDefaultWorkflow(wfs, preferSubtaskWorkflow), nil
}

type taskRepoRef struct {
	ID        string
	Name      string
	RemoteURL string
}

func selectPrimaryAndExtraRepos(repoIDs []string, catalog []pluginsdk.Repository) ([]pluginsdk.PluginTaskRepository, taskRepoRef, []taskRepoRef) {
	byID := make(map[string]pluginsdk.Repository, len(catalog))
	for _, r := range catalog {
		if r.ID != "" {
			byID[r.ID] = r
		}
	}
	seen := make(map[string]bool, len(repoIDs))
	ordered := make([]taskRepoRef, 0, len(repoIDs))
	for _, raw := range repoIDs {
		rid := strings.TrimSpace(raw)
		if rid == "" || seen[rid] {
			continue
		}
		seen[rid] = true
		ref := taskRepoRef{ID: rid, Name: rid}
		if r, ok := byID[rid]; ok {
			if strings.TrimSpace(r.Name) != "" {
				ref.Name = strings.TrimSpace(r.Name)
			}
			ref.RemoteURL = strings.TrimSpace(r.RemoteURL)
		}
		ordered = append(ordered, ref)
	}
	if len(ordered) == 0 {
		return nil, taskRepoRef{}, nil
	}
	primary := []pluginsdk.PluginTaskRepository{{RepositoryID: ordered[0].ID}}
	return primary, ordered[0], ordered[1:]
}

func (p *BlagoPlugin) resolvePrimaryAndExtraRepos(ctx context.Context, workspaceID string, repoIDs []string) ([]pluginsdk.PluginTaskRepository, taskRepoRef, []taskRepoRef) {
	var catalog []pluginsdk.Repository
	if host := p.Host(); host != nil && workspaceID != "" {
		if list, _, err := host.Repositories().List(ctx, workspaceID, pluginsdk.Page{Limit: 100}); err == nil {
			catalog = list
		}
	}
	return selectPrimaryAndExtraRepos(repoIDs, catalog)
}

func formatExtraReposSection(primaryName string, extras []taskRepoRef) string {
	if len(extras) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("### Дополнительные репозитории компонента\n")
	if strings.TrimSpace(primaryName) != "" {
		fmt.Fprintf(&b, "К задаче в BLAGODEV прикреплён основной репозиторий `%s` (для локального запуска без worktree).\n", primaryName)
	} else {
		b.WriteString("К задаче в BLAGODEV прикреплён один основной репозиторий (для локального запуска без worktree).\n")
	}
	b.WriteString("Дополнительные репозитории компонента (работай с ними напрямую на диске):\n")
	for _, er := range extras {
		if er.RemoteURL != "" {
			fmt.Fprintf(&b, "- `%s` (%s)\n", er.Name, er.RemoteURL)
		} else {
			fmt.Fprintf(&b, "- `%s`\n", er.Name)
		}
	}
	return strings.TrimSpace(b.String())
}

func buildComponentTaskDescription(comp *Component, projectTitle, extraReposSection string) string {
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
	if strings.TrimSpace(extraReposSection) != "" {
		b.WriteString(strings.TrimSpace(extraReposSection))
		b.WriteString("\n\n")
	}
	b.WriteString("### Инструменты Благороста (MCP)\n")
	b.WriteString("- `get_component` — получить описание, артефакты и задачи компонента.\n")
	b.WriteString("- `search_artifacts` / `read_artifact` / `save_artifact` — работа с PRD, архитектурой, UX и документацией.\n")
	b.WriteString("- `query_project_chat` / `list_project_meetings` — контекст переписки и звонков проекта.\n")
	b.WriteString("- `create_issue` / `sync_subtasks` — создание задач в Благоросте и подзадач в BLAGODEV.\n")
	return b.String()
}

var (
	frontmatterStatusRE = regexp.MustCompile(`(?m)^status:\s*.*$`)
	bracketedIssueIDRE  = regexp.MustCompile(`\[([A-Z0-9]{2,6}-\d+)\]`)
)

type IssueStatusUpdateOptions struct {
	// AllowDoneFallback falls back from DONE to ON_REVIEW when the Blagorost server
	// rejects DONE due to role permissions (e.g. Submaster/executor without Master rights).
	AllowDoneFallback bool
	// IgnoreForbiddenError suppresses permission errors when even the fallback status
	// cannot be set by this user role (used for background automatic event sync).
	IgnoreForbiddenError bool
}

type IssueStatusUpdateResult struct {
	RequestedStatus string
	AppliedStatus   string
	FellBack        bool
	Skipped         bool
	Reason          string
}

func (p *BlagoPlugin) setCachedIssueStatus(userID, issueID, status string) {
	if status == "" {
		return
	}
	p.issuesMu.Lock()
	if list, ok := p.userIssues[userID]; ok {
		for i := range list {
			if list[i].ID == issueID {
				list[i].Status = status
			}
		}
		p.userIssues[userID] = list
	}
	p.issuesMu.Unlock()
}

func (p *BlagoPlugin) blagoStatusForTask(ctx context.Context, t *pluginsdk.Task) string {
	if t == nil {
		return ""
	}
	stepName := p.resolveWorkflowStepName(ctx, t.WorkflowID, t.WorkflowStepID)
	return mapKandevTransitionToBlago("task.state_changed", t.State, stepName)
}

func (p *BlagoPlugin) UpdateIssueStatusInBlago(ctx context.Context, userID, issueID, newStatus string) error {
	_, err := p.UpdateIssueStatusInBlagoWithResult(ctx, userID, issueID, newStatus, IssueStatusUpdateOptions{
		AllowDoneFallback:    true,
		IgnoreForbiddenError: true,
	})
	return err
}

func (p *BlagoPlugin) UpdateIssueStatusInBlagoWithResult(
	ctx context.Context,
	userID, issueID, newStatus string,
	opts IssueStatusUpdateOptions,
) (*IssueStatusUpdateResult, error) {
	target := normalizeBlagoIssueStatus(newStatus)
	if target == "" {
		return nil, fmt.Errorf("некорректный статус задачи Благороста: %q", newStatus)
	}
	tr, acct, err := p.getUserTransport(userID)
	if err != nil {
		return nil, err
	}
	issueFile := findIssueFile(acct.BlagoDir, issueID)
	if issueFile == "" {
		// The issue may exist on the server but not yet be pulled into the local cache
		// (e.g. a status move happened right after issue creation). Pull once and retry.
		if pullErr := tr.Pull(ctx, ""); pullErr != nil {
			log.Printf("kandev-plugin-blago: pull before status sync of %s failed: %v", issueID, pullErr)
		}
		issueFile = findIssueFile(acct.BlagoDir, issueID)
	}
	if issueFile == "" {
		return nil, fmt.Errorf("файл задачи %s не найден в кэше Благороста", issueID)
	}
	rel, err := filepath.Rel(acct.BlagoDir, issueFile)
	if err != nil {
		return nil, err
	}

	res := &IssueStatusUpdateResult{
		RequestedStatus: target,
		AppliedStatus:   target,
	}

	opErr := tr.Run(ctx, func(opCtx context.Context, runCLI func(args ...string) (string, error)) error {
		prevRaw, rerr := os.ReadFile(issueFile)
		if rerr != nil {
			return rerr
		}
		prevStatus := normalizeBlagoIssueStatus(extractFrontmatterStatus(prevRaw))
		rawStatus := extractFrontmatterStatus(prevRaw)
		if rawStatus == target {
			res.AppliedStatus = target
			res.Skipped = true
			p.setCachedIssueStatus(userID, issueID, target)
			return nil
		}

		tryPushStatus := func(status string) error {
			updated := replaceFrontmatterStatus(string(prevRaw), status)
			if err := os.WriteFile(issueFile, []byte(updated), 0o644); err != nil {
				return err
			}
			_, _ = runCLI("remove", "--all")
			if _, err := runCLI("add", rel); err != nil {
				return err
			}
			if _, err := runCLI("push"); err != nil {
				_, _ = runCLI("remove", rel)
				return err
			}
			return nil
		}

		rollback := func() {
			_ = os.WriteFile(issueFile, prevRaw, 0o644)
			_, _ = runCLI("remove", rel)
			if prevStatus != "" {
				p.setCachedIssueStatus(userID, issueID, prevStatus)
			}
		}

		pushErr := tryPushStatus(target)
		if pushErr != nil && isBlagoConflictError(pushErr) {
			// Refresh the single stale issue file from server and retry once
			if _, restErr := runCLI("restore", rel); restErr == nil {
				if refreshedPath := findIssueFile(acct.BlagoDir, issueID); refreshedPath != "" {
					issueFile = refreshedPath
					if newRel, rerr := filepath.Rel(acct.BlagoDir, issueFile); rerr == nil {
						rel = newRel
					}
				}
				if freshRaw, rerr := os.ReadFile(issueFile); rerr == nil {
					prevRaw = freshRaw
					rawStatus = extractFrontmatterStatus(prevRaw)
					prevStatus = normalizeBlagoIssueStatus(rawStatus)
					if rawStatus == target {
						res.AppliedStatus = target
						res.Skipped = true
						p.setCachedIssueStatus(userID, issueID, target)
						return nil
					}
					pushErr = tryPushStatus(target)
				}
			}
		}

		if pushErr == nil {
			res.AppliedStatus = target
			p.setCachedIssueStatus(userID, issueID, target)
			return nil
		}

		if target == "DONE" && opts.AllowDoneFallback && isBlagoStatusPermissionError(pushErr) {
			if rawStatus == "ON_REVIEW" {
				rollback()
				res.AppliedStatus = "ON_REVIEW"
				res.FellBack = true
				res.Reason = "DONE доступен только Мастеру, оставлен статус ON_REVIEW"
				p.setCachedIssueStatus(userID, issueID, "ON_REVIEW")
				log.Printf("kandev-plugin-blago: issue %s: DONE forbidden for user %s, keeping ON_REVIEW", issueID, userID)
				return nil
			}
			fbErr := tryPushStatus("ON_REVIEW")
			if fbErr == nil {
				res.AppliedStatus = "ON_REVIEW"
				res.FellBack = true
				res.Reason = "DONE доступен только Мастеру, выполнен перевод в ON_REVIEW"
				p.setCachedIssueStatus(userID, issueID, "ON_REVIEW")
				log.Printf("kandev-plugin-blago: issue %s: DONE forbidden for user %s, transitioned to ON_REVIEW", issueID, userID)
				return nil
			}
			rollback()
			if opts.IgnoreForbiddenError && isBlagoStatusPermissionError(fbErr) {
				res.AppliedStatus = prevStatus
				res.FellBack = true
				res.Skipped = true
				res.Reason = "недостаточно прав для смены статуса задачи в Благоросте"
				log.Printf("kandev-plugin-blago: issue %s: ON_REVIEW fallback also forbidden for user %s (%v), keeping %s", issueID, userID, fbErr, prevStatus)
				return nil
			}
			return fbErr
		}

		rollback()
		if opts.IgnoreForbiddenError && isBlagoStatusPermissionError(pushErr) {
			res.AppliedStatus = prevStatus
			res.Skipped = true
			res.Reason = "недостаточно прав для смены статуса задачи в Благоросте"
			log.Printf("kandev-plugin-blago: issue %s: status %s forbidden for user %s (%v), keeping %s", issueID, target, userID, pushErr, prevStatus)
			return nil
		}
		return pushErr
	})
	if opErr != nil {
		return res, opErr
	}
	return res, nil
}

func extractFrontmatterStatus(raw []byte) string {
	meta, _ := parseFrontmatter(raw)
	return strings.ToUpper(strings.TrimSpace(metaStr(meta, "status")))
}

func replaceFrontmatterStatus(raw, newStatus string) string {
	bom := ""
	body := raw
	if strings.HasPrefix(body, "\xEF\xBB\xBF") {
		bom = "\xEF\xBB\xBF"
		body = body[3:]
	}
	var startLen int
	var lineSep string
	switch {
	case strings.HasPrefix(body, "---\n"):
		startLen = 4
		lineSep = "\n"
	case strings.HasPrefix(body, "---\r\n"):
		startLen = 5
		lineSep = "\r\n"
	default:
		return raw
	}
	rest := body[startLen:]
	endIdx := strings.Index(rest, "\n---")
	if endIdx < 0 {
		return raw
	}
	fm := rest[:endIdx]
	tail := rest[endIdx:]
	if frontmatterStatusRE.MatchString(fm) {
		fm = frontmatterStatusRE.ReplaceAllString(fm, "status: "+newStatus)
	} else {
		if fm != "" && !strings.HasSuffix(fm, "\n") {
			fm += lineSep
		}
		fm += "status: " + newStatus
	}
	return bom + body[:startLen] + fm + tail
}

func isBlagoStatusPermissionError(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	markers := []string{
		"capital_issue_set_done_forbidden",
		"capital_issue_set_on_review_forbidden",
		"capital_issue_status_change_forbidden",
		"capital_issue_status_transition_forbidden",
		"только мастер проекта может устанавливать статус",
		"у вас нет прав на изменение статуса задачи",
		"запрещен для вашей роли",
		"запрещён для вашей роли",
		"недостаточно прав",
		"forbidden",
		"status code 403",
		"http 403",
	}
	for _, m := range markers {
		if strings.Contains(msg, m) {
			return true
		}
	}
	return false
}

func isBlagoConflictError(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	markers := []string{
		"content_conflict",
		"конфликт редакций",
		"base_rev",
		"не совпадает с каноническим путём",
	}
	for _, m := range markers {
		if strings.Contains(msg, m) {
			return true
		}
	}
	return false
}

var issueIDTokenRE = regexp.MustCompile(`\b[A-Z0-9]{2,6}-\d+\b`)

func (p *BlagoPlugin) CreateIssueInBlago(ctx context.Context, userID, workspaceID, componentID, title, description string, createSubtask bool, linkToTaskID string) (string, *pluginsdk.Task, error) {
	if _, err := p.CheckComponentAccess(ctx, userID, componentID); err != nil {
		return "", nil, err
	}
	linkToTaskID = strings.TrimSpace(linkToTaskID)
	// If this BLAGODEV task is already linked to a Blagorost issue in the SAME component,
	// reuse it to avoid duplicates. When called for a different component (e.g. component was
	// recreated/moved), create the new issue and rebind the task instead of returning a stale ID.
	if !createSubtask && linkToTaskID != "" {
		if existingLink, lerr := p.store.GetIssueLinkByTaskID(ctx, linkToTaskID); lerr == nil && existingLink != nil && existingLink.BlagoID != "" {
			ct, _ := p.store.GetComponentTaskByTaskID(ctx, linkToTaskID)
			sameComponent := ct == nil || ct.ComponentBlagoID == "" || ct.ComponentBlagoID == componentID
			if sameComponent {
				return existingLink.BlagoID, nil, nil
			}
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
	// Refresh index and set the initial status in background so MCP returns immediately.
	// When the issue is created for an existing Kandev task, mirror that task's actual
	// stage instead of blindly forcing IN_PROGRESS (the task may already be DONE).
	go func() {
		bgCtx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		_ = p.indexUserBlagoDir(bgCtx, userID, acct.BlagoDir)
		if issueID != "" {
			targetStatus := "IN_PROGRESS"
			if linkToTaskID != "" && p.Host() != nil {
				if t, terr := p.Host().Tasks().Get(bgCtx, linkToTaskID); terr == nil && t != nil {
					if st := p.blagoStatusForTask(bgCtx, t); st != "" {
						targetStatus = st
					}
				}
			}
			_ = p.UpdateIssueStatusInBlago(bgCtx, userID, issueID, targetStatus)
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
	if componentID != "" {
		_ = p.store.UpsertTaskLink(ctx, TaskLink{
			Kind:    "component",
			BlagoID: componentID,
			TaskID:  taskID,
		})
	}
	_ = p.store.UpsertTaskLink(ctx, TaskLink{
		Kind:    "issue",
		BlagoID: issueID,
		TaskID:  taskID,
	})
	_ = p.store.BindActiveShiftTaskActivityIssue(ctx, taskID, issueID)
	host := p.Host()
	if host == nil {
		if componentID != "" {
			_ = p.store.AddComponentTask(ctx, ComponentTask{
				TaskID:           taskID,
				ComponentBlagoID: componentID,
			})
		}
		return
	}
	if t, err := host.Tasks().Get(ctx, taskID); err == nil && t != nil {
		newTitle := formatTaskTitleWithIssue(componentID, issueID, t.Title)
		if newTitle != "" && newTitle != strings.TrimSpace(t.Title) {
			if _, uerr := host.Tasks().Update(ctx, pluginsdk.UpdateTaskInput{
				ID:    taskID,
				Title: &newTitle,
			}); uerr == nil {
				t.Title = newTitle
			}
		}
		if componentID != "" {
			_ = p.store.AddComponentTask(ctx, ComponentTask{
				TaskID:           taskID,
				ComponentBlagoID: componentID,
				Title:            t.Title,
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

	if ev.EventType == "task.deleted" {
		job := extractTaskDeleteSyncJob(ev, taskID)
		p.scheduleTaskDeleteSync(job)
		return nil
	}

	// Record task-level shift activity at most once per event and schedule auto-titling for component launch tasks
	activityCompID := ""
	activityIssueID := ""
	if issueLink, ilerr := p.store.GetIssueLinkByTaskID(ctx, taskID); ilerr == nil && issueLink != nil {
		activityIssueID = strings.TrimSpace(issueLink.BlagoID)
		if issueLink.ParentID != "" {
			if parentCT, _ := p.store.GetComponentTaskByTaskID(ctx, issueLink.ParentID); parentCT != nil {
				activityCompID = parentCT.ComponentBlagoID
			}
		}
	}
	scheduledAutoTitle := false
	if ct, cerr := p.store.GetComponentTaskByTaskID(ctx, taskID); cerr == nil && ct != nil {
		if activityCompID == "" {
			activityCompID = ct.ComponentBlagoID
		}
		p.scheduleAutoTitle(ct.ComponentBlagoID, taskID, candidateMsg)
		scheduledAutoTitle = true
	}
	if link, err := p.store.GetTaskLinkByTaskID(ctx, taskID); err == nil && link != nil {
		if link.Kind == "component" {
			if activityCompID == "" {
				activityCompID = link.BlagoID
			}
			if !scheduledAutoTitle {
				p.scheduleAutoTitle(link.BlagoID, taskID, candidateMsg)
			}
		} else if link.Kind == "issue" {
			if activityIssueID == "" {
				activityIssueID = strings.TrimSpace(link.BlagoID)
			}
			if activityCompID == "" && link.ParentID != "" {
				if parentCT, _ := p.store.GetComponentTaskByTaskID(ctx, link.ParentID); parentCT != nil {
					activityCompID = parentCT.ComponentBlagoID
				}
			}
		}
	}
	if activityIssueID == "" {
		if meta, ok := ev.Payload["metadata"].(map[string]any); ok {
			activityIssueID = extractIssueIDFromMetadata(meta)
			if activityCompID == "" {
				activityCompID = extractComponentIDFromMetadata(meta)
			}
		}
		if activityIssueID == "" || activityCompID == "" {
			if taskObj, ok := ev.Payload["task"].(map[string]any); ok {
				if meta, okM := taskObj["metadata"].(map[string]any); okM {
					if activityIssueID == "" {
						activityIssueID = extractIssueIDFromMetadata(meta)
					}
					if activityCompID == "" {
						activityCompID = extractComponentIDFromMetadata(meta)
					}
				}
				if activityIssueID == "" {
					if ids := extractIssueIDsFromTitle(firstString(taskObj, "title")); len(ids) > 0 {
						activityIssueID = ids[0]
					}
				}
			}
		}
		if activityIssueID == "" {
			if ids := extractIssueIDsFromTitle(firstString(ev.Payload, "title")); len(ids) > 0 {
				activityIssueID = ids[0]
			}
		}
	}
	if activityCompID != "" || activityIssueID != "" {
		p.RecordGlobalShiftTaskActivity(ctx, activityCompID, taskID, activityIssueID)
	}
	if ev.EventType != "task.moved" && ev.EventType != "task.state_changed" {
		return nil
	}
	job := extractTaskStatusSyncJob(ev, taskID)
	p.scheduleTaskStatusSync(job)
	return nil
}

type taskStatusSyncJob struct {
	EventType      string
	TaskID         string
	State          string
	WorkflowID     string
	WorkflowStepID string
	Title          string
	ActorUserID    string
	AssigneeUserID string
}

func extractTaskStatusSyncJob(ev *pluginsdk.Event, taskID string) taskStatusSyncJob {
	job := taskStatusSyncJob{
		EventType:      ev.EventType,
		TaskID:         taskID,
		State:          firstString(ev.Payload, "new_state", "to_state", "state"),
		WorkflowID:     firstString(ev.Payload, "to_workflow_id", "workflow_id"),
		WorkflowStepID: firstString(ev.Payload, "to_step_id", "workflow_step_id"),
		Title:          firstString(ev.Payload, "title"),
		ActorUserID:    firstString(ev.Payload, "actor_id", "user_id"),
		AssigneeUserID: firstString(ev.Payload, "assignee_user_id"),
	}
	if taskObj, ok := ev.Payload["task"].(map[string]any); ok {
		if job.State == "" {
			job.State = firstString(taskObj, "state")
		}
		if job.WorkflowID == "" {
			job.WorkflowID = firstString(taskObj, "workflow_id")
		}
		if job.WorkflowStepID == "" {
			job.WorkflowStepID = firstString(taskObj, "workflow_step_id")
		}
		if job.Title == "" {
			job.Title = firstString(taskObj, "title")
		}
		if job.AssigneeUserID == "" {
			job.AssigneeUserID = firstString(taskObj, "assignee_user_id")
		}
	}
	return job
}

func (p *BlagoPlugin) scheduleTaskStatusSync(job taskStatusSyncJob) {
	go func() {
		bgCtx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		p.runTaskStatusSync(bgCtx, job)
	}()
}

func (p *BlagoPlugin) runTaskStatusSync(ctx context.Context, job taskStatusSyncJob) {
	var fetchedTask *pluginsdk.Task
	fetchTask := func() *pluginsdk.Task {
		if fetchedTask != nil || p.Host() == nil {
			return fetchedTask
		}
		if t, err := p.Host().Tasks().Get(ctx, job.TaskID); err == nil && t != nil {
			fetchedTask = t
		}
		return fetchedTask
	}

	workflowID := job.WorkflowID
	stepID := job.WorkflowStepID
	state := job.State
	if (workflowID == "" || stepID == "" || state == "") && p.Host() != nil {
		if t := fetchTask(); t != nil {
			if workflowID == "" {
				workflowID = t.WorkflowID
			}
			if stepID == "" {
				stepID = t.WorkflowStepID
			}
			if state == "" {
				state = t.State
			}
		}
	}

	stepName := p.resolveWorkflowStepName(ctx, workflowID, stepID)
	blagoStatus := mapKandevTransitionToBlago(job.EventType, state, stepName)
	if blagoStatus == "" {
		return
	}

	issueID, userID, fromLink := p.resolveTaskIssueAndUser(ctx, job, fetchTask)
	if issueID == "" || userID == "" {
		return
	}

	// Persist discovered title/metadata link once validated against a real Blagorost issue file
	if !fromLink {
		_ = p.store.UpsertTaskLink(ctx, TaskLink{
			Kind:    "issue",
			BlagoID: issueID,
			TaskID:  job.TaskID,
		})
	}

	if p.shouldSkipRecentStatusSync(userID, issueID, blagoStatus) {
		return
	}

	res, err := p.UpdateIssueStatusInBlagoWithResult(ctx, userID, issueID, blagoStatus, IssueStatusUpdateOptions{
		AllowDoneFallback:    true,
		IgnoreForbiddenError: true,
	})
	if err != nil {
		p.clearRecentStatusSync(userID, issueID, blagoStatus)
		log.Printf("kandev-plugin-blago: sync task %s -> issue %s (%s) failed: %v", job.TaskID, issueID, blagoStatus, err)
		return
	}
	if res != nil && !res.Skipped {
		log.Printf("kandev-plugin-blago: synced task %s (%s, step=%q, state=%q) -> issue %s: %s (fallback=%v)",
			job.TaskID, job.EventType, stepName, state, issueID, res.AppliedStatus, res.FellBack)
	}
}

func (p *BlagoPlugin) resolveWorkflowStepName(ctx context.Context, workflowID, stepID string) string {
	host := p.Host()
	if host == nil || workflowID == "" || stepID == "" {
		return ""
	}
	steps, err := host.Workflows().ListSteps(ctx, workflowID)
	if err != nil {
		return ""
	}
	for _, s := range steps {
		if s.ID == stepID {
			return s.Name
		}
	}
	return ""
}

func (p *BlagoPlugin) resolveTaskIssueAndUser(
	ctx context.Context,
	job taskStatusSyncJob,
	fetchTask func() *pluginsdk.Task,
) (issueID, userID string, fromLink bool) {
	accounts, err := p.store.ListActiveUserAccounts(ctx)
	if err != nil || len(accounts) == 0 {
		return "", "", false
	}

	createdBy := ""
	candidateUsers := func() []string {
		if len(accounts) > 1 && job.ActorUserID == "" && job.AssigneeUserID == "" && createdBy == "" {
			if t := fetchTask(); t != nil {
				createdBy = t.CreatedBy
			}
		}
		return []string{job.ActorUserID, job.AssigneeUserID, createdBy}
	}

	// 1. Authoritative link in SQLite task_links. If the local issue file has not
	// been pulled yet, keep the link and use the active account: UpdateIssueStatus
	// will pull the issue before updating its status.
	if link, lerr := p.store.GetIssueLinkByTaskID(ctx, job.TaskID); lerr == nil && link != nil && strings.TrimSpace(link.BlagoID) != "" {
		bid := strings.TrimSpace(link.BlagoID)
		candidatesUserIDs := candidateUsers()
		if uid := pickBlagoUserForIssue(accounts, bid, candidatesUserIDs...); uid != "" {
			return bid, uid, true
		}
		if uid := pickActiveBlagoUserFallback(accounts, candidatesUserIDs...); uid != "" {
			return bid, uid, true
		}
		return "", "", false
	}

	// 2. Structured task metadata (blago_issue_id) is also authoritative enough to
	// fall back to an active account if its local file is not pulled yet.
	// Then all bracketed tokens from title (validated against local files).
	candidates := make([]string, 0, 4)
	seen := map[string]bool{}
	addCandidate := func(id string) {
		id = strings.TrimSpace(id)
		if id != "" && !seen[id] {
			seen[id] = true
			candidates = append(candidates, id)
		}
	}

	metaIssueID := ""
	if t := fetchTask(); t != nil {
		createdBy = t.CreatedBy
		metaIssueID = strings.TrimSpace(extractIssueIDFromMetadata(t.Metadata))
		addCandidate(metaIssueID)
		for _, id := range extractIssueIDsFromTitle(t.Title) {
			addCandidate(id)
		}
	}
	for _, id := range extractIssueIDsFromTitle(job.Title) {
		addCandidate(id)
	}

	users := candidateUsers()
	if metaIssueID != "" {
		if uid := pickBlagoUserForIssue(accounts, metaIssueID, users...); uid != "" {
			return metaIssueID, uid, false
		}
		if uid := pickActiveBlagoUserFallback(accounts, users...); uid != "" {
			return metaIssueID, uid, false
		}
	}
	for _, cid := range candidates {
		if uid := pickBlagoUserForIssue(accounts, cid, users...); uid != "" {
			return cid, uid, false
		}
	}
	return "", "", false
}

func extractIssueIDsFromTitle(title string) []string {
	matches := bracketedIssueIDRE.FindAllStringSubmatch(title, -1)
	if len(matches) == 0 {
		return nil
	}
	out := make([]string, 0, len(matches))
	for _, m := range matches {
		if len(m) >= 2 {
			if id := strings.TrimSpace(m[1]); id != "" {
				out = append(out, id)
			}
		}
	}
	return out
}

func extractIssueIDFromMetadata(meta map[string]any) string {
	if len(meta) == 0 {
		return ""
	}
	if id := firstString(meta, "blago_issue_id"); id != "" {
		return id
	}
	if nested, ok := meta["plugin:kandev-plugin-blago"].(map[string]any); ok {
		if id := firstString(nested, "blago_issue_id"); id != "" {
			return id
		}
	}
	return ""
}

func extractComponentIDFromMetadata(meta map[string]any) string {
	if len(meta) == 0 {
		return ""
	}
	if id := firstString(meta, "blago_component_id"); id != "" {
		return id
	}
	if nested, ok := meta["plugin:kandev-plugin-blago"].(map[string]any); ok {
		return firstString(nested, "blago_component_id")
	}
	return ""
}

func pickActiveBlagoUserFallback(accounts []UserAccount, candidateUserIDs ...string) string {
	byID := make(map[string]UserAccount, len(accounts))
	for _, a := range accounts {
		byID[a.UserID] = a
	}
	seen := map[string]bool{}
	for _, cid := range candidateUserIDs {
		cid = strings.TrimSpace(cid)
		if cid == "" || seen[cid] {
			continue
		}
		seen[cid] = true
		if acct, ok := byID[cid]; ok && acct.SessionStatus == "active" && acct.BlagoDir != "" {
			return acct.UserID
		}
	}
	for _, acct := range accounts {
		if acct.SessionStatus == "active" && acct.BlagoDir != "" {
			return acct.UserID
		}
	}
	return ""
}

func pickBlagoUserForIssue(accounts []UserAccount, issueID string, candidateUserIDs ...string) string {
	byID := make(map[string]UserAccount, len(accounts))
	for _, a := range accounts {
		byID[a.UserID] = a
	}
	seen := map[string]bool{}
	for _, cid := range candidateUserIDs {
		cid = strings.TrimSpace(cid)
		if cid == "" || seen[cid] {
			continue
		}
		seen[cid] = true
		if acct, ok := byID[cid]; ok && findIssueFile(acct.BlagoDir, issueID) != "" {
			return acct.UserID
		}
	}
	for _, acct := range accounts {
		if findIssueFile(acct.BlagoDir, issueID) != "" {
			return acct.UserID
		}
	}
	return ""
}

const statusSyncDedupWindow = 15 * time.Second

func (p *BlagoPlugin) shouldSkipRecentStatusSync(userID, issueID, targetStatus string) bool {
	key := userID + ":" + issueID
	now := time.Now()
	p.statusSyncMu.Lock()
	defer p.statusSyncMu.Unlock()
	if p.statusSyncRecent == nil {
		p.statusSyncRecent = make(map[string]statusSyncRecord)
	}
	if prev, ok := p.statusSyncRecent[key]; ok {
		if prev.status == targetStatus && now.Sub(prev.at) < statusSyncDedupWindow {
			return true
		}
	}
	p.statusSyncRecent[key] = statusSyncRecord{status: targetStatus, at: now}
	return false
}

func (p *BlagoPlugin) clearRecentStatusSync(userID, issueID, targetStatus string) {
	key := userID + ":" + issueID
	p.statusSyncMu.Lock()
	defer p.statusSyncMu.Unlock()
	if prev, ok := p.statusSyncRecent[key]; ok && prev.status == targetStatus {
		delete(p.statusSyncRecent, key)
	}
}

func (p *BlagoPlugin) clearAllRecentStatusSync(issueID string) {
	suffix := ":" + issueID
	p.statusSyncMu.Lock()
	defer p.statusSyncMu.Unlock()
	for k := range p.statusSyncRecent {
		if strings.HasSuffix(k, suffix) {
			delete(p.statusSyncRecent, k)
		}
	}
}

type IssueDeleteOptions struct {
	// IgnoreForbiddenError suppresses permission errors when the user role cannot delete
	// the issue in Blagorost (used for background automatic event sync).
	IgnoreForbiddenError bool
}

type IssueDeleteResult struct {
	IssueID     string
	Deleted     bool
	AlreadyGone bool
	Skipped     bool
	Reason      string
}

type taskDeleteSyncJob struct {
	TaskID         string
	Title          string
	Metadata       map[string]any
	ActorUserID    string
	AssigneeUserID string
	CreatedBy      string
}

func extractTaskDeleteSyncJob(ev *pluginsdk.Event, taskID string) taskDeleteSyncJob {
	job := taskDeleteSyncJob{
		TaskID:         taskID,
		Title:          firstString(ev.Payload, "title"),
		ActorUserID:    firstString(ev.Payload, "actor_id", "user_id"),
		AssigneeUserID: firstString(ev.Payload, "assignee_user_id"),
		CreatedBy:      firstString(ev.Payload, "created_by"),
	}
	if meta, ok := ev.Payload["metadata"].(map[string]any); ok {
		job.Metadata = meta
	}
	if taskObj, ok := ev.Payload["task"].(map[string]any); ok {
		if job.Title == "" {
			job.Title = firstString(taskObj, "title")
		}
		if job.AssigneeUserID == "" {
			job.AssigneeUserID = firstString(taskObj, "assignee_user_id")
		}
		if job.CreatedBy == "" {
			job.CreatedBy = firstString(taskObj, "created_by")
		}
		if job.Metadata == nil {
			if meta, ok := taskObj["metadata"].(map[string]any); ok {
				job.Metadata = meta
			}
		}
	}
	return job
}

func (p *BlagoPlugin) scheduleTaskDeleteSync(job taskDeleteSyncJob) {
	go func() {
		bgCtx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		p.runTaskDeleteSync(bgCtx, job)
	}()
}

func (p *BlagoPlugin) runTaskDeleteSync(ctx context.Context, job taskDeleteSyncJob) {
	issueID, userID := p.resolveDeleteIssueAndUser(ctx, job)

	// Always clean up dead local links and active shift activity for the deleted BLAGODEV task.
	_ = p.store.DeleteTaskLinksByTaskID(ctx, job.TaskID)
	_ = p.store.DeleteComponentTask(ctx, job.TaskID)
	_ = p.store.DeleteActiveShiftActivityForTaskOrIssue(ctx, job.TaskID, issueID)

	if issueID == "" || userID == "" {
		return
	}
	if p.isProtectedMasterTimeIssue(ctx, userID, issueID) {
		log.Printf("kandev-plugin-blago: skipping Blagorost delete for protected master time issue %s (task %s)", issueID, job.TaskID)
		return
	}
	if !p.acquireIssueDelete(issueID) {
		return
	}
	defer p.releaseIssueDelete(issueID)

	res, err := p.DeleteIssueInBlagoWithResult(ctx, userID, issueID, IssueDeleteOptions{
		IgnoreForbiddenError: true,
	})
	if err != nil {
		log.Printf("kandev-plugin-blago: delete Blagorost issue %s for deleted task %s failed: %v", issueID, job.TaskID, err)
		return
	}
	if res == nil {
		return
	}
	switch {
	case res.Deleted:
		log.Printf("kandev-plugin-blago: deleted Blagorost issue %s after BLAGODEV task %s deletion", issueID, job.TaskID)
	case res.AlreadyGone:
		log.Printf("kandev-plugin-blago: Blagorost issue %s already absent for deleted task %s", issueID, job.TaskID)
	case res.Skipped:
		log.Printf("kandev-plugin-blago: skipped Blagorost delete for issue %s (task %s): %s", issueID, job.TaskID, res.Reason)
	}
}

func (p *BlagoPlugin) resolveDeleteIssueAndUser(ctx context.Context, job taskDeleteSyncJob) (issueID, userID string) {
	accounts, err := p.store.ListActiveUserAccounts(ctx)
	if err != nil || len(accounts) == 0 {
		return "", ""
	}
	users := []string{job.ActorUserID, job.AssigneeUserID, job.CreatedBy}

	// 1. Authoritative link in SQLite task_links
	if link, lerr := p.store.GetIssueLinkByTaskID(ctx, job.TaskID); lerr == nil && link != nil && strings.TrimSpace(link.BlagoID) != "" {
		bid := strings.TrimSpace(link.BlagoID)
		uid := pickBlagoUserForIssue(accounts, bid, users...)
		if uid == "" {
			uid = pickBlagoUserByCandidates(accounts, users...)
		}
		return bid, uid
	}

	// 2. Structured task metadata from task.deleted payload
	if metaID := extractIssueIDFromMetadata(job.Metadata); metaID != "" {
		if !p.isIssueLinkedToOtherTask(ctx, metaID, job.TaskID) {
			uid := pickBlagoUserForIssue(accounts, metaID, users...)
			if uid == "" {
				uid = pickBlagoUserByCandidates(accounts, users...)
			}
			return metaID, uid
		}
	}

	// 3. Bracketed [ID] tokens from task title — require a real local issue file to avoid false positives
	for _, cid := range extractIssueIDsFromTitle(job.Title) {
		if p.isIssueLinkedToOtherTask(ctx, cid, job.TaskID) {
			continue
		}
		if uid := pickBlagoUserForIssue(accounts, cid, users...); uid != "" {
			return cid, uid
		}
	}
	return "", ""
}

func (p *BlagoPlugin) isIssueLinkedToOtherTask(ctx context.Context, issueID, taskID string) bool {
	if link, err := p.store.GetTaskLink(ctx, "issue", issueID); err == nil && link != nil {
		otherID := strings.TrimSpace(link.TaskID)
		if otherID != "" && otherID != taskID {
			return true
		}
	}
	return false
}

func pickBlagoUserByCandidates(accounts []UserAccount, candidateUserIDs ...string) string {
	if len(accounts) == 0 {
		return ""
	}
	byID := make(map[string]UserAccount, len(accounts))
	for _, a := range accounts {
		byID[a.UserID] = a
	}
	for _, cid := range candidateUserIDs {
		cid = strings.TrimSpace(cid)
		if cid == "" {
			continue
		}
		if acct, ok := byID[cid]; ok {
			return acct.UserID
		}
	}
	return accounts[0].UserID
}

func (p *BlagoPlugin) isProtectedMasterTimeIssue(ctx context.Context, userID, issueID string) bool {
	if p.store.IsMasterTimeIssue(ctx, issueID) {
		return true
	}
	for _, iss := range p.getIssuesForUser(userID) {
		if iss.ID == issueID && isMasterTimeIssueTitle(iss.Title) {
			return true
		}
	}
	if acct, err := p.store.GetUserAccount(ctx, userID); err == nil && acct != nil && acct.BlagoDir != "" {
		if issueFile := findIssueFile(acct.BlagoDir, issueID); issueFile != "" {
			if raw, rerr := os.ReadFile(issueFile); rerr == nil {
				if isMasterTimeIssueTitle(extractFrontmatterTitle(raw)) {
					return true
				}
			}
		}
	}
	return false
}

func isMasterTimeIssueTitle(title string) bool {
	return strings.Contains(title, "Управление производством") || strings.Contains(title, "[MASTER]")
}

func extractFrontmatterTitle(raw []byte) string {
	meta, _ := parseFrontmatter(raw)
	return metaStr(meta, "title")
}

func (p *BlagoPlugin) acquireIssueDelete(issueID string) bool {
	p.deletingMu.Lock()
	defer p.deletingMu.Unlock()
	if p.deletingIssues == nil {
		p.deletingIssues = make(map[string]bool)
	}
	if p.deletingIssues[issueID] {
		return false
	}
	p.deletingIssues[issueID] = true
	return true
}

func (p *BlagoPlugin) releaseIssueDelete(issueID string) {
	p.deletingMu.Lock()
	defer p.deletingMu.Unlock()
	delete(p.deletingIssues, issueID)
}

func (p *BlagoPlugin) removeCachedIssue(issueID string) {
	if issueID == "" {
		return
	}
	p.issuesMu.Lock()
	for uid, list := range p.userIssues {
		filtered := list[:0]
		changed := false
		for _, iss := range list {
			if iss.ID == issueID {
				changed = true
				continue
			}
			filtered = append(filtered, iss)
		}
		if changed {
			cp := make([]BlagoIssue, len(filtered))
			copy(cp, filtered)
			p.userIssues[uid] = cp
		}
	}
	p.issuesMu.Unlock()
}

func (p *BlagoPlugin) DeleteIssueInBlago(ctx context.Context, userID, issueID string) error {
	_, err := p.DeleteIssueInBlagoWithResult(ctx, userID, issueID, IssueDeleteOptions{
		IgnoreForbiddenError: true,
	})
	return err
}

func (p *BlagoPlugin) DeleteIssueInBlagoWithResult(
	ctx context.Context,
	userID, issueID string,
	opts IssueDeleteOptions,
) (*IssueDeleteResult, error) {
	issueID = strings.TrimSpace(issueID)
	if issueID == "" {
		return nil, errors.New("не указан ID задачи Благороста")
	}
	tr, acct, err := p.getUserTransport(userID)
	if err != nil {
		return nil, err
	}
	res := &IssueDeleteResult{IssueID: issueID}

	opErr := tr.Run(ctx, func(opCtx context.Context, runCLI func(args ...string) (string, error)) error {
		target := issueID
		if issueFile := findIssueFile(acct.BlagoDir, issueID); issueFile != "" {
			if raw, rerr := os.ReadFile(issueFile); rerr == nil && isMasterTimeIssueTitle(extractFrontmatterTitle(raw)) {
				res.Skipped = true
				res.Reason = "техническая задача учёта времени Мастера защищена от удаления"
				return nil
			}
			if rel, rerr := filepath.Rel(acct.BlagoDir, issueFile); rerr == nil && rel != "" {
				target = rel
			}
		}

		_, delErr := runCLI("del", "issue", "--force", target)
		if delErr == nil {
			res.Deleted = true
			p.removeCachedIssue(issueID)
			p.clearAllRecentStatusSync(issueID)
			return nil
		}
		if isBlagoNotFoundError(delErr) {
			res.AlreadyGone = true
			res.Reason = "задача уже отсутствует в Благоросте"
			p.removeCachedIssue(issueID)
			p.clearAllRecentStatusSync(issueID)
			return nil
		}
		if isBlagoDeletePermissionError(delErr) {
			res.Skipped = true
			res.Reason = "недостаточно прав для удаления задачи в Благоросте"
			if opts.IgnoreForbiddenError {
				return nil
			}
			return delErr
		}
		return delErr
	})
	if opErr != nil {
		return res, opErr
	}
	return res, nil
}

func isBlagoNotFoundError(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	markers := []string{
		"не найдено в индексе",
		"не найдена",
		"не найдено",
		"not found",
		"issue_not_found",
		"capital_issue_not_found",
		"status code 404",
		"http 404",
	}
	for _, m := range markers {
		if strings.Contains(msg, m) {
			return true
		}
	}
	return false
}

func isBlagoDeletePermissionError(err error) bool {
	if isBlagoStatusPermissionError(err) {
		return true
	}
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	markers := []string{
		"delete_forbidden",
		"capital_issue_delete_forbidden",
		"удаление запрещено",
		"нет прав на удаление",
		"только мастер",
		"только автор",
	}
	for _, m := range markers {
		if strings.Contains(msg, m) {
			return true
		}
	}
	return false
}

func normalizeBlagoIssueStatus(status string) string {
	switch strings.ToUpper(strings.TrimSpace(status)) {
	case "BACKLOG":
		return "BACKLOG"
	case "TODO", "PENDING":
		return "TODO"
	case "IN_PROGRESS", "RUNNING", "WORKING", "STARTED":
		return "IN_PROGRESS"
	case "ON_REVIEW", "IN_REVIEW", "REVIEW":
		return "ON_REVIEW"
	case "DONE", "COMPLETED", "FINISHED":
		return "DONE"
	case "CANCELED", "CANCELLED":
		return "CANCELED"
	default:
		return ""
	}
}

func mapKandevStateToBlago(state string) string {
	return normalizeBlagoIssueStatus(state)
}

func isDoneStepName(stepName string) bool {
	low := strings.ToLower(strings.TrimSpace(stepName))
	if low == "" {
		return false
	}
	return low == "done" ||
		low == "готово" ||
		low == "выполнено" ||
		low == "завершено" ||
		low == "completed" ||
		strings.HasPrefix(low, "готово ") ||
		strings.HasPrefix(low, "done ")
}

func isCanceledStepName(stepName string) bool {
	low := strings.ToLower(strings.TrimSpace(stepName))
	if low == "" {
		return false
	}
	return strings.Contains(low, "cancel") || strings.Contains(low, "отмен")
}

func isReviewStepName(stepName string) bool {
	low := strings.ToLower(strings.TrimSpace(stepName))
	if low == "" {
		return false
	}
	return strings.Contains(low, "review") ||
		strings.Contains(low, "ревью") ||
		strings.Contains(low, "аудит") ||
		strings.Contains(low, "одобрен") ||
		strings.Contains(low, "проверк")
}

func isBacklogStepName(stepName string) bool {
	low := strings.ToLower(strings.TrimSpace(stepName))
	if low == "" {
		return false
	}
	return strings.Contains(low, "backlog") || strings.Contains(low, "бэклог")
}

func mapKandevTransitionToBlago(eventType, state, stepName string) string {
	stateNorm := mapKandevStateToBlago(state)

	if stateNorm == "DONE" || isDoneStepName(stepName) {
		return "DONE"
	}
	if stateNorm == "CANCELED" || isCanceledStepName(stepName) {
		return "CANCELED"
	}
	if stateNorm == "ON_REVIEW" || isReviewStepName(stepName) {
		return "ON_REVIEW"
	}
	if eventType == "task.moved" && strings.TrimSpace(stepName) != "" {
		if isBacklogStepName(stepName) {
			return "BACKLOG"
		}
		return "IN_PROGRESS"
	}
	if stateNorm == "IN_PROGRESS" {
		return "IN_PROGRESS"
	}
	if stateNorm == "TODO" {
		if isBacklogStepName(stepName) {
			return "BACKLOG"
		}
		if strings.TrimSpace(stepName) != "" {
			return "IN_PROGRESS"
		}
		return "TODO"
	}
	return ""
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
