package internal

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"gopkg.in/yaml.v3"
)

func (p *BlagoPlugin) GetGlobalActiveTimer(ctx context.Context, userID string) (*GlobalActiveTimer, error) {
	now := p.nowUTC()
	p.shiftMu.Lock()
	if userID != "" {
		p.reconcileUserScheduleLocked(ctx, userID, now)
	}
	sched, _ := p.store.GetMasterSchedule(ctx, userID)
	sh, shErr := p.store.GetActiveShift(ctx, userID)
	var acts []ShiftActivityItem
	if shErr == nil && sh != nil {
		acts, _ = p.store.ListShiftActivity(ctx, sh.ID)
	}
	loc := loadScheduleLocation(sched)
	workedToday := 0
	if userID != "" {
		workedToday = p.workedTodayMinutesLocked(ctx, userID, loc, now)
	}
	p.shiftMu.Unlock()

	res := &GlobalActiveTimer{
		Schedule:           sched,
		ScheduleConfigured: sched != nil,
		WorkedTodayMinutes: workedToday,
		IsPaused:           isSchedulePaused(sched, now),
	}
	if sched != nil {
		inWin, _, winEnd, _ := evalScheduleWindow(sched, now)
		res.InWorkWindow = inWin
		if inWin && !winEnd.IsZero() {
			res.CurrentWindowEnd = winEnd.UTC().Format(time.RFC3339)
		}
		if sched.MaxDailyMinutes > 0 && workedToday >= sched.MaxDailyMinutes && sh == nil {
			res.DailyLimitReached = true
		}
		res.NextAutoStartAt = nextAutoStartTime(sched, now, workedToday)
	}
	if sh != nil {
		res.ActiveShift = sh
		resolvedActs := p.resolveShiftActivities(ctx, userID, acts)
		allocateShiftMinutes(elapsedShiftMinutes(sh.StartedAt, now), resolvedActs)
		res.Activities = resolvedActs
	}
	if active, err := p.store.GetActiveMasterTimeLog(ctx, ""); err == nil && active != nil {
		res.ActiveLog = active
		if comp, err := p.store.GetComponent(ctx, active.ComponentBlagoID); err == nil && comp != nil {
			res.ComponentTitle = comp.Title
			res.ProjectBlagoID = comp.ProjectBlagoID
			if proj, err := p.store.GetProject(ctx, comp.ProjectBlagoID); err == nil && proj != nil {
				res.ProjectTitle = proj.Title
			}
		}
	}
	return res, nil
}

func (p *BlagoPlugin) StartGlobalShift(ctx context.Context, userID string) (*GlobalActiveTimer, error) {
	now := p.nowUTC()
	p.shiftMu.Lock()
	p.reconcileUserScheduleLocked(ctx, userID, now)
	if existing, _ := p.store.GetActiveShift(ctx, userID); existing != nil {
		p.shiftMu.Unlock()
		return p.GetGlobalActiveTimer(ctx, userID)
	}
	sched, err := p.store.GetMasterSchedule(ctx, userID)
	if err != nil {
		p.shiftMu.Unlock()
		return nil, err
	}
	if sched == nil {
		p.shiftMu.Unlock()
		return nil, errors.New("сначала настройте рабочий график Мастера")
	}
	// Clear any active pause when user explicitly starts the timer
	if sched.PausedUntil != "" {
		sched.PausedUntil = ""
		sched.UpdatedAt = now.Format(time.RFC3339)
		_, _ = p.store.UpsertMasterSchedule(ctx, *sched)
	}
	loc := loadScheduleLocation(sched)
	workedToday := p.workedTodayMinutesLocked(ctx, userID, loc, now)
	autoStop, _, cerr := computeShiftAutoStop(sched, now, workedToday)
	if cerr != nil {
		p.shiftMu.Unlock()
		return nil, cerr
	}
	source := "manual"
	if inWin, _, _, _ := evalScheduleWindow(sched, now); inWin && sched.Enabled {
		source = "auto"
	}
	_, err = p.store.CreateShift(ctx, MasterShift{
		UserID:     userID,
		StartedAt:  now.Format(time.RFC3339),
		AutoStopAt: autoStop.UTC().Format(time.RFC3339),
		Source:     source,
	})
	p.shiftMu.Unlock()
	if err != nil {
		return nil, err
	}
	return p.GetGlobalActiveTimer(ctx, userID)
}

func (p *BlagoPlugin) RecordGlobalShiftActivity(ctx context.Context, componentBlagoID string) {
	p.RecordGlobalShiftTaskActivity(ctx, componentBlagoID, "", "")
}

func (p *BlagoPlugin) RecordGlobalShiftTaskActivity(ctx context.Context, componentBlagoID, taskID, blagoIssueID string) {
	componentBlagoID = strings.TrimSpace(componentBlagoID)
	taskID = strings.TrimSpace(taskID)
	blagoIssueID = strings.TrimSpace(blagoIssueID)
	if componentBlagoID == "" && blagoIssueID == "" && taskID == "" {
		return
	}
	// Reconcile schedules first so an expired shift closes cleanly before recording
	// and a scheduled window starts right away on the first event.
	p.ReconcileAllSchedules(ctx)

	shifts, err := p.store.ListActiveShifts(ctx)
	if err != nil || len(shifts) == 0 {
		return
	}
	for _, sh := range shifts {
		effCompID := componentBlagoID
		if effCompID == "" && blagoIssueID != "" {
			for _, iss := range p.getIssuesForUser(sh.UserID) {
				if iss.ID == blagoIssueID && iss.ComponentID != "" {
					effCompID = iss.ComponentID
					break
				}
			}
		}
		if effCompID != "" && !p.userCanTrackComponent(ctx, sh.UserID, effCompID) {
			continue
		}
		_ = p.store.RecordShiftTaskActivity(ctx, sh.ID, effCompID, taskID, blagoIssueID)
	}
}

func (p *BlagoPlugin) userCanTrackComponent(ctx context.Context, userID, componentBlagoID string) bool {
	if strings.TrimSpace(userID) == "" {
		return true
	}
	acct, err := p.store.GetUserAccount(ctx, userID)
	if err != nil || acct == nil || len(acct.AllowedComponentIDs) == 0 {
		return true
	}
	for _, cid := range acct.AllowedComponentIDs {
		if cid == componentBlagoID {
			return true
		}
	}
	return false
}

func (p *BlagoPlugin) StopGlobalShift(ctx context.Context, userID, note string) (*ShiftStopResult, error) {
	now := p.nowUTC()
	p.shiftMu.Lock()
	sh, err := p.store.GetActiveShift(ctx, userID)
	if err != nil {
		p.shiftMu.Unlock()
		return nil, err
	}
	if sh == nil {
		p.shiftMu.Unlock()
		return &ShiftStopResult{Allocations: []ShiftActivityItem{}}, nil
	}
	// Cap manual stop at auto_stop_at if the shift was already past its scheduled end
	stopAt := now
	if sh.AutoStopAt != "" {
		if parsed, perr := time.Parse(time.RFC3339, sh.AutoStopAt); perr == nil && parsed.Before(stopAt) {
			stopAt = parsed.UTC()
		}
	}
	res, err := p.finishShiftLocked(ctx, sh, stopAt, note)
	if err != nil {
		p.shiftMu.Unlock()
		return nil, err
	}
	// If stopped manually inside an active auto-schedule window, pause until window end
	// so the 30s scheduler does not immediately restart the shift.
	if sched, serr := p.store.GetMasterSchedule(ctx, userID); serr == nil && sched != nil && sched.Enabled {
		if inWin, _, winEnd, _ := evalScheduleWindow(sched, now); inWin && winEnd.After(now) {
			sched.PausedUntil = winEnd.UTC().Format(time.RFC3339)
			sched.UpdatedAt = now.Format(time.RFC3339)
			_, _ = p.store.UpsertMasterSchedule(ctx, *sched)
		}
	}
	p.shiftMu.Unlock()
	return res, nil
}

func (p *BlagoPlugin) buildUserIssueMap(userID string) map[string]BlagoIssue {
	out := make(map[string]BlagoIssue)
	for _, iss := range p.getIssuesForUser(userID) {
		if iss.ID != "" {
			out[iss.ID] = iss
		}
	}
	return out
}

func readIssueTitleStatusFromDisk(blagoDir, issueID string) (title, status string) {
	if blagoDir == "" || issueID == "" {
		return "", ""
	}
	f := findIssueFile(blagoDir, issueID)
	if f == "" {
		return "", ""
	}
	raw, err := os.ReadFile(f)
	if err != nil {
		return "", ""
	}
	meta, _ := parseFrontmatter(raw)
	return metaStr(meta, "title"), strings.ToUpper(strings.TrimSpace(metaStr(meta, "status")))
}

// resolveShiftActivities maps raw shift activity rows to live Blagorost work issues,
// merges multiple cards/events for the same issue, redistributes events from unlinked
// cards to other active work issues in the same shift (preferring the same component),
// and enriches items with component and issue metadata.
func (p *BlagoPlugin) resolveShiftActivities(ctx context.Context, userID string, rawActs []ShiftActivityItem) []ShiftActivityItem {
	if len(rawActs) == 0 {
		return []ShiftActivityItem{}
	}

	issueByID := p.buildUserIssueMap(userID)
	acct, _ := p.store.GetUserAccount(ctx, userID)
	blagoDir := ""
	if acct != nil {
		blagoDir = acct.BlagoDir
	}
	taskToIssue := p.store.ListTaskIssueIDsMap(ctx)
	compMap := make(map[string]Component)
	if comps, err := p.store.ListComponents(ctx, ""); err == nil {
		for _, c := range comps {
			compMap[c.BlagoID] = c
		}
	}

	diskMetaCache := make(map[string][2]string)
	diskExistsCache := make(map[string]bool)
	checkIssueDisk := func(id string) (exists bool, title, status string) {
		if v, ok := diskExistsCache[id]; ok {
			m := diskMetaCache[id]
			return v, m[0], m[1]
		}
		if blagoDir == "" {
			return false, "", ""
		}
		f := findIssueFile(blagoDir, id)
		if f == "" {
			diskExistsCache[id] = false
			return false, "", ""
		}
		raw, err := os.ReadFile(f)
		if err != nil {
			diskExistsCache[id] = true
			return true, "", ""
		}
		meta, _ := parseFrontmatter(raw)
		t := metaStr(meta, "title")
		st := strings.ToUpper(strings.TrimSpace(metaStr(meta, "status")))
		diskExistsCache[id] = true
		diskMetaCache[id] = [2]string{t, st}
		return true, t, st
	}

	isLiveWorkIssue := func(id string) bool {
		id = issueIDTokenRE.FindString(strings.TrimSpace(id))
		if id == "" {
			return false
		}
		if iss, ok := issueByID[id]; ok {
			return !isMasterTimeIssueTitle(iss.Title)
		}
		if blagoDir != "" {
			exists, title, _ := checkIssueDisk(id)
			if !exists {
				return false
			}
			return !isMasterTimeIssueTitle(title)
		}
		return !p.store.IsMasterTimeIssue(ctx, id)
	}

	resolveIssueFromHostTask := func(taskID string) string {
		host := p.Host()
		if host == nil || taskID == "" {
			return ""
		}
		t, err := host.Tasks().Get(ctx, taskID)
		if err != nil || t == nil || t.ArchivedAt != nil {
			return ""
		}
		if metaID := extractIssueIDFromMetadata(t.Metadata); metaID != "" && isLiveWorkIssue(metaID) {
			return metaID
		}
		for _, cid := range extractIssueIDsFromTitle(t.Title) {
			if isLiveWorkIssue(cid) {
				return cid
			}
		}
		return ""
	}

	resolvedByIssue := make(map[string]*ShiftActivityItem)
	unresolvedByComp := make(map[string]*ShiftActivityItem)

	for _, raw := range rawActs {
		ev := raw.EventsCount
		if ev <= 0 {
			ev = 1
		}
		compID := strings.TrimSpace(raw.ComponentBlagoID)
		taskID := strings.TrimSpace(raw.TaskID)
		issueID := issueIDTokenRE.FindString(strings.TrimSpace(raw.BlagoIssueID))

		if issueID == "" && taskID != "" {
			if mapped := issueIDTokenRE.FindString(strings.TrimSpace(taskToIssue[taskID])); mapped != "" {
				issueID = mapped
			}
		}
		if issueID == "" && taskID != "" {
			issueID = resolveIssueFromHostTask(taskID)
		}
		if issueID != "" && !isLiveWorkIssue(issueID) {
			issueID = ""
		}
		if compID == "" && issueID != "" {
			if iss, ok := issueByID[issueID]; ok {
				compID = iss.ComponentID
			}
		}

		if issueID != "" {
			agg, ok := resolvedByIssue[issueID]
			if !ok {
				agg = &ShiftActivityItem{
					ActivityKey:      "issue:" + issueID,
					ComponentBlagoID: compID,
					TaskID:           taskID,
					BlagoIssueID:     issueID,
					EventsCount:      0,
					LastEventAt:      raw.LastEventAt,
				}
				resolvedByIssue[issueID] = agg
			}
			agg.EventsCount += ev
			if raw.LastEventAt > agg.LastEventAt {
				agg.LastEventAt = raw.LastEventAt
				if taskID != "" {
					agg.TaskID = taskID
				}
			}
			if agg.ComponentBlagoID == "" && compID != "" {
				agg.ComponentBlagoID = compID
			}
			if agg.TaskID == "" && taskID != "" {
				agg.TaskID = taskID
			}
		} else if compID != "" {
			agg, ok := unresolvedByComp[compID]
			if !ok {
				agg = &ShiftActivityItem{
					ActivityKey:      "comp:" + compID,
					ComponentBlagoID: compID,
					TaskID:           taskID,
					EventsCount:      0,
					LastEventAt:      raw.LastEventAt,
				}
				unresolvedByComp[compID] = agg
			}
			agg.EventsCount += ev
			if raw.LastEventAt > agg.LastEventAt {
				agg.LastEventAt = raw.LastEventAt
				if taskID != "" {
					agg.TaskID = taskID
				}
			}
		}
	}

	out := make([]ShiftActivityItem, 0, len(resolvedByIssue)+len(unresolvedByComp))
	if len(resolvedByIssue) > 0 {
		// Edge case: redistribute unlinked card events to active issues of the same component
		// so the component preserves its proportional share; if that component has no active
		// issues in this shift, the remaining active shift issues naturally absorb 100% of time.
		for compID, u := range unresolvedByComp {
			if u.EventsCount <= 0 {
				continue
			}
			sameComp := make([]*ShiftActivityItem, 0)
			sumSame := 0
			for _, r := range resolvedByIssue {
				if r.ComponentBlagoID == compID {
					sameComp = append(sameComp, r)
					sumSame += r.EventsCount
				}
			}
			if len(sameComp) == 0 || sumSame <= 0 {
				continue
			}
			sort.Slice(sameComp, func(i, j int) bool {
				if sameComp[i].EventsCount != sameComp[j].EventsCount {
					return sameComp[i].EventsCount > sameComp[j].EventsCount
				}
				return sameComp[i].BlagoIssueID < sameComp[j].BlagoIssueID
			})
			bonus := u.EventsCount
			added := 0
			type remItem struct {
				idx int
				rem float64
			}
			rems := make([]remItem, len(sameComp))
			for i, r := range sameComp {
				exact := float64(bonus) * float64(r.EventsCount) / float64(sumSame)
				inc := int(math.Floor(exact))
				r.EventsCount += inc
				added += inc
				rems[i] = remItem{idx: i, rem: exact - float64(inc)}
			}
			for added < bonus {
				best := 0
				for i := 1; i < len(rems); i++ {
					if rems[i].rem > rems[best].rem {
						best = i
					}
				}
				sameComp[rems[best].idx].EventsCount++
				rems[best].rem = -1
				added++
			}
		}
		for _, r := range resolvedByIssue {
			out = append(out, *r)
		}
	} else {
		// Fallback when the entire shift had zero linked Blagorost issues: keep unresolved
		// component rows so minutes are never silently dropped and can be assigned in History UI.
		for _, u := range unresolvedByComp {
			out = append(out, *u)
		}
	}

	for i := range out {
		if comp, ok := compMap[out[i].ComponentBlagoID]; ok {
			out[i].ComponentTitle = comp.Title
		}
		if out[i].BlagoIssueID != "" {
			if iss, ok := issueByID[out[i].BlagoIssueID]; ok {
				out[i].BlagoIssueTitle = iss.Title
				out[i].BlagoIssueStatus = iss.Status
			} else if _, title, status := checkIssueDisk(out[i].BlagoIssueID); title != "" || status != "" {
				out[i].BlagoIssueTitle = title
				out[i].BlagoIssueStatus = status
			}
		}
	}

	sort.Slice(out, func(i, j int) bool {
		if out[i].EventsCount != out[j].EventsCount {
			return out[i].EventsCount > out[j].EventsCount
		}
		if out[i].LastEventAt != out[j].LastEventAt {
			return out[i].LastEventAt > out[j].LastEventAt
		}
		if out[i].BlagoIssueID != out[j].BlagoIssueID {
			return out[i].BlagoIssueID < out[j].BlagoIssueID
		}
		return out[i].ComponentBlagoID < out[j].ComponentBlagoID
	})
	return out
}

func (p *BlagoPlugin) finishShiftLocked(ctx context.Context, sh *MasterShift, stopAtUTC time.Time, note string) (*ShiftStopResult, error) {
	stopAtUTC = stopAtUTC.UTC()
	totalMinutes := elapsedShiftMinutes(sh.StartedAt, stopAtUTC)
	rawActs, err := p.store.ListShiftActivity(ctx, sh.ID)
	if err != nil {
		return nil, err
	}
	stopStr := stopAtUTC.Format(time.RFC3339)
	if err := p.store.FinishShift(ctx, sh.ID, stopStr, totalMinutes, note); err != nil {
		return nil, err
	}
	sh.StoppedAt = stopStr
	sh.TotalMinutes = totalMinutes
	sh.Note = note

	acts := p.resolveShiftActivities(ctx, sh.UserID, rawActs)
	if len(acts) == 0 || totalMinutes <= 0 {
		return &ShiftStopResult{
			Shift:        sh,
			TotalMinutes: totalMinutes,
			Allocations:  []ShiftActivityItem{},
		}, nil
	}

	allocateShiftMinutes(totalMinutes, acts)

	allocNote := strings.TrimSpace(note)
	if allocNote == "" {
		allocNote = fmt.Sprintf("Смена Мастера (распределено пропорционально из %d мин)", totalMinutes)
	}
	for i := range acts {
		if acts[i].Minutes <= 0 {
			continue
		}
		logID := "mt-" + uuid.NewString()
		issueID := strings.TrimSpace(acts[i].BlagoIssueID)
		_, cerr := p.store.CreateMasterTimeLog(ctx, MasterTimeLog{
			ID:               logID,
			ComponentBlagoID: acts[i].ComponentBlagoID,
			UserID:           sh.UserID,
			TaskID:           acts[i].TaskID,
			BlagoIssueID:     issueID,
			StartedAt:        sh.StartedAt,
			StoppedAt:        stopStr,
			Minutes:          acts[i].Minutes,
			Note:             allocNote,
			SyncedToBlago:    false,
		})
		if cerr == nil && issueID != "" {
			go p.pushMasterTimeAsync(sh.UserID, acts[i].ComponentBlagoID, issueID, logID, acts[i].Minutes, allocNote)
		}
	}

	return &ShiftStopResult{
		Shift:        sh,
		TotalMinutes: totalMinutes,
		Allocations:  acts,
	}, nil
}

func elapsedShiftMinutes(startedAt string, now time.Time) int {
	start, perr := time.Parse(time.RFC3339, startedAt)
	if perr != nil {
		return 1
	}
	diff := now.Sub(start)
	if diff <= 0 {
		return 0
	}
	if m := int(math.Round(diff.Minutes())); m > 0 {
		return m
	}
	return 1
}

// allocateShiftMinutes distributes totalMinutes proportionally across acts
// using largest remainder with a 1-minute floor when totalMinutes >= len(acts).
func allocateShiftMinutes(totalMinutes int, acts []ShiftActivityItem) {
	if len(acts) == 0 || totalMinutes <= 0 {
		return
	}
	totalEvents := 0
	for _, a := range acts {
		if a.EventsCount > 0 {
			totalEvents += a.EventsCount
		}
	}
	if totalEvents == 0 {
		totalEvents = len(acts)
	}
	allocated := 0
	type remItem struct {
		idx int
		rem float64
	}
	rems := make([]remItem, len(acts))
	for i := range acts {
		evCount := acts[i].EventsCount
		if evCount <= 0 {
			evCount = 1
		}
		exact := float64(totalMinutes) * float64(evCount) / float64(totalEvents)
		mins := int(math.Floor(exact))
		if mins == 0 && totalMinutes >= len(acts) {
			mins = 1
		}
		acts[i].Minutes = mins
		allocated += mins
		rems[i] = remItem{idx: i, rem: exact - float64(mins)}
	}
	for allocated < totalMinutes {
		best := 0
		for i := 1; i < len(rems); i++ {
			if rems[i].rem > rems[best].rem {
				best = i
			}
		}
		acts[rems[best].idx].Minutes++
		rems[best].rem = -1
		allocated++
	}
	for allocated > totalMinutes {
		best := -1
		for i := range acts {
			if acts[i].Minutes > 1 && (best == -1 || acts[i].Minutes > acts[best].Minutes) {
				best = i
			}
		}
		if best == -1 {
			break
		}
		acts[best].Minutes--
		allocated--
	}
}

func (p *BlagoPlugin) GetMasterTimeSummary(ctx context.Context, userID, componentID string) (*MasterTimeSummary, error) {
	if _, err := p.store.GetComponent(ctx, componentID); err != nil {
		return nil, err
	}
	logs, err := p.store.ListMasterTimeLogs(ctx, componentID)
	if err != nil {
		return nil, err
	}
	active, _ := p.store.GetActiveMasterTimeLog(ctx, componentID)

	issueByID := p.buildUserIssueMap(userID)
	blagoDir := ""
	if userID != "" {
		if acct, aerr := p.store.GetUserAccount(ctx, userID); aerr == nil && acct != nil {
			blagoDir = acct.BlagoDir
		}
	}
	enrichIssueMeta := func(issueID string) (title, status string) {
		if issueID == "" {
			return "", ""
		}
		if iss, ok := issueByID[issueID]; ok {
			return iss.Title, iss.Status
		}
		return readIssueTitleStatusFromDisk(blagoDir, issueID)
	}

	total := 0
	byIssueMap := make(map[string]*MasterIssueTimeSummary)
	for i := range logs {
		total += logs[i].Minutes
		if logs[i].BlagoIssueID != "" {
			logs[i].BlagoIssueTitle, logs[i].BlagoIssueStatus = enrichIssueMeta(logs[i].BlagoIssueID)
			agg, ok := byIssueMap[logs[i].BlagoIssueID]
			if !ok {
				agg = &MasterIssueTimeSummary{
					BlagoIssueID:     logs[i].BlagoIssueID,
					BlagoIssueTitle:  logs[i].BlagoIssueTitle,
					BlagoIssueStatus: logs[i].BlagoIssueStatus,
				}
				byIssueMap[logs[i].BlagoIssueID] = agg
			}
			agg.Minutes += logs[i].Minutes
			if logs[i].SyncedToBlago {
				agg.SyncedMinutes += logs[i].Minutes
			} else if logs[i].StoppedAt != "" && logs[i].Minutes > 0 {
				agg.UnsyncedCount++
			}
		}
	}
	if active != nil && active.BlagoIssueID != "" {
		active.BlagoIssueTitle, active.BlagoIssueStatus = enrichIssueMeta(active.BlagoIssueID)
	}

	byIssue := make([]MasterIssueTimeSummary, 0, len(byIssueMap))
	for _, agg := range byIssueMap {
		agg.Hours = minutesToFactHours(agg.Minutes)
		byIssue = append(byIssue, *agg)
	}
	sort.Slice(byIssue, func(i, j int) bool {
		if byIssue[i].Minutes != byIssue[j].Minutes {
			return byIssue[i].Minutes > byIssue[j].Minutes
		}
		return byIssue[i].BlagoIssueID < byIssue[j].BlagoIssueID
	})

	return &MasterTimeSummary{
		ComponentBlagoID: componentID,
		ActiveLog:        active,
		TotalMinutes:     total,
		ByIssue:          byIssue,
		Logs:             logs,
	}, nil
}

func (p *BlagoPlugin) StartMasterTimer(ctx context.Context, userID, componentID, issueID string) (*MasterTimeSummary, error) {
	if _, err := p.CheckComponentAccess(ctx, userID, componentID); err != nil {
		return nil, err
	}
	if other, _ := p.store.GetActiveMasterTimeLog(ctx, ""); other != nil && other.ComponentBlagoID != componentID {
		_, _ = p.StopMasterTimer(ctx, userID, other.ComponentBlagoID, "Автостоп при переключении компонента")
	}
	if cur, _ := p.store.GetActiveMasterTimeLog(ctx, componentID); cur != nil {
		return p.GetMasterTimeSummary(ctx, userID, componentID)
	}
	comp, err := p.store.GetComponent(ctx, componentID)
	if err != nil || comp == nil {
		return nil, fmt.Errorf("компонент #%s не найден", componentID)
	}
	cleanIssueID := issueIDTokenRE.FindString(strings.TrimSpace(issueID))
	_, err = p.store.CreateMasterTimeLog(ctx, MasterTimeLog{
		ID:               "mt-" + uuid.NewString(),
		ComponentBlagoID: componentID,
		UserID:           userID,
		BlagoIssueID:     cleanIssueID,
		StartedAt:        time.Now().UTC().Format(time.RFC3339),
	})
	if err != nil {
		return nil, err
	}
	return p.GetMasterTimeSummary(ctx, userID, componentID)
}

func (p *BlagoPlugin) StopMasterTimer(ctx context.Context, userID, componentID, note string) (*MasterTimeSummary, error) {
	if _, err := p.CheckComponentAccess(ctx, userID, componentID); err != nil {
		return nil, err
	}
	active, err := p.store.GetActiveMasterTimeLog(ctx, componentID)
	if err != nil {
		return nil, err
	}
	if active == nil {
		return p.GetMasterTimeSummary(ctx, userID, componentID)
	}
	now := time.Now().UTC()
	minutes := 1
	if start, perr := time.Parse(time.RFC3339, active.StartedAt); perr == nil {
		if m := int(math.Round(now.Sub(start).Minutes())); m > 0 {
			minutes = m
		}
	}
	if err := p.store.FinishMasterTimeLog(ctx, active.ID, active.BlagoIssueID, now.Format(time.RFC3339), minutes, note, false); err != nil {
		return nil, err
	}
	if strings.TrimSpace(active.BlagoIssueID) != "" {
		go p.pushMasterTimeAsync(userID, componentID, active.BlagoIssueID, active.ID, minutes, note)
	}
	return p.GetMasterTimeSummary(ctx, userID, componentID)
}

func (p *BlagoPlugin) LogManualMasterTime(ctx context.Context, userID, componentID, issueID string, minutes int, note string) (*MasterTimeSummary, error) {
	if _, err := p.CheckComponentAccess(ctx, userID, componentID); err != nil {
		return nil, err
	}
	if minutes <= 0 || minutes > 1440 {
		return nil, errors.New("укажите время от 1 до 1440 минут")
	}
	comp, err := p.store.GetComponent(ctx, componentID)
	if err != nil || comp == nil {
		return nil, fmt.Errorf("компонент #%s не найден", componentID)
	}
	cleanIssueID := issueIDTokenRE.FindString(strings.TrimSpace(issueID))
	if cleanIssueID == "" {
		return nil, errors.New("выберите задачу Благороста для записи времени")
	}
	now := time.Now().UTC().Format(time.RFC3339)
	id := "mt-" + uuid.NewString()
	_, err = p.store.CreateMasterTimeLog(ctx, MasterTimeLog{
		ID:               id,
		ComponentBlagoID: componentID,
		UserID:           userID,
		BlagoIssueID:     cleanIssueID,
		StartedAt:        now,
		StoppedAt:        now,
		Minutes:          minutes,
		Note:             note,
		SyncedToBlago:    false,
	})
	if err != nil {
		return nil, err
	}
	go p.pushMasterTimeAsync(userID, componentID, cleanIssueID, id, minutes, note)
	return p.GetMasterTimeSummary(ctx, userID, componentID)
}

func minutesToFactHours(minutes int) float64 {
	if minutes <= 0 {
		return 0
	}
	hrs := math.Round((float64(minutes)/60.0)*100) / 100
	if hrs <= 0 {
		return 0.02
	}
	return hrs
}

func (p *BlagoPlugin) GetMasterTimeHistory(ctx context.Context, userID string, days int, componentID string) (*MasterTimeHistory, error) {
	now := p.nowUTC()
	if userID != "" {
		p.ReconcileUserSchedule(ctx, userID, now)
	}

	sched, _ := p.store.GetMasterSchedule(ctx, userID)
	loc := loadScheduleLocation(sched)
	tzName := loc.String()
	if sched != nil && strings.TrimSpace(sched.Timezone) != "" {
		tzName = sched.Timezone
	}
	localNow := now.In(loc)
	todayDate := localNow.Format("2006-01-02")

	if days < 0 {
		days = 0
	}
	sinceRFC3339 := ""
	if days > 0 {
		y, m, d := localNow.Date()
		sinceRFC3339 = time.Date(y, m, d-(days-1), 0, 0, 0, 0, loc).UTC().Format(time.RFC3339)
	}

	shifts, err := p.store.ListShiftsByUser(ctx, userID, sinceRFC3339, 500)
	if err != nil {
		return nil, err
	}
	logs, err := p.store.ListMasterTimeLogsByUser(ctx, userID, sinceRFC3339, 2000)
	if err != nil {
		return nil, err
	}

	shiftIDs := make([]string, 0, len(shifts))
	for _, sh := range shifts {
		shiftIDs = append(shiftIDs, sh.ID)
	}
	actsByShift, err := p.store.ListShiftActivitiesForShifts(ctx, shiftIDs)
	if err != nil {
		return nil, err
	}

	compMap := make(map[string]Component)
	if comps, cerr := p.store.ListComponents(ctx, ""); cerr == nil {
		for _, c := range comps {
			compMap[c.BlagoID] = c
		}
	}
	projMap := make(map[string]Project)
	if projs, perr := p.store.ListProjects(ctx, false); perr == nil {
		for _, pr := range projs {
			projMap[pr.BlagoID] = pr
		}
	}
	issueByID := p.buildUserIssueMap(userID)
	blagoDir := ""
	if userID != "" {
		if acct, aerr := p.store.GetUserAccount(ctx, userID); aerr == nil && acct != nil {
			blagoDir = acct.BlagoDir
		}
	}
	diskIssueMeta := make(map[string][2]string)
	lookupIssueMeta := func(issueID string) (title, status string) {
		if issueID == "" {
			return "", ""
		}
		if iss, ok := issueByID[issueID]; ok {
			return iss.Title, iss.Status
		}
		if cached, ok := diskIssueMeta[issueID]; ok {
			return cached[0], cached[1]
		}
		t, st := readIssueTitleStatusFromDisk(blagoDir, issueID)
		diskIssueMeta[issueID] = [2]string{t, st}
		return t, st
	}

	enrichAlloc := func(a *MasterHistoryAllocation) {
		if a.BlagoIssueID != "" {
			if a.BlagoIssueTitle == "" || a.BlagoIssueStatus == "" {
				t, st := lookupIssueMeta(a.BlagoIssueID)
				if a.BlagoIssueTitle == "" {
					a.BlagoIssueTitle = t
				}
				if a.BlagoIssueStatus == "" {
					a.BlagoIssueStatus = st
				}
			}
			if a.ComponentBlagoID == "" {
				if iss, ok := issueByID[a.BlagoIssueID]; ok {
					a.ComponentBlagoID = iss.ComponentID
				}
			}
		}
		if comp, ok := compMap[a.ComponentBlagoID]; ok {
			a.ComponentTitle = comp.Title
			a.ProjectBlagoID = comp.ProjectBlagoID
			if pr, okP := projMap[comp.ProjectBlagoID]; okP {
				a.ProjectTitle = pr.Title
			}
		}
		a.Hours = minutesToFactHours(a.Minutes)
	}

	// Group master_time_logs by started_at so shift allocations attach cleanly
	logsByStart := make(map[string][]MasterTimeLog)
	for _, l := range logs {
		logsByStart[l.StartedAt] = append(logsByStart[l.StartedAt], l)
	}
	consumedLogIDs := make(map[string]bool)

	entries := make([]MasterHistoryEntry, 0, len(shifts)+len(logs))

	for _, sh := range shifts {
		rawActs := actsByShift[sh.ID]
		resolvedActs := p.resolveShiftActivities(ctx, userID, rawActs)
		eventsByIssue := make(map[string]int, len(resolvedActs))
		eventsByComp := make(map[string]int, len(resolvedActs))
		totalEvents := 0
		for _, act := range resolvedActs {
			ev := act.EventsCount
			if ev <= 0 {
				ev = 1
			}
			if act.BlagoIssueID != "" {
				eventsByIssue[act.BlagoIssueID] += ev
			}
			eventsByComp[act.ComponentBlagoID] += ev
			totalEvents += ev
		}

		entry := MasterHistoryEntry{
			ID:          sh.ID,
			Kind:        "shift",
			Source:      sh.Source,
			StartedAt:   sh.StartedAt,
			StoppedAt:   sh.StoppedAt,
			AutoStopAt:  sh.AutoStopAt,
			Note:        sh.Note,
			Allocations: make([]MasterHistoryAllocation, 0),
		}

		if sh.StoppedAt == "" {
			entry.Active = true
			capAt := now
			if sh.AutoStopAt != "" {
				if parsed, perr := time.Parse(time.RFC3339, sh.AutoStopAt); perr == nil && parsed.Before(capAt) {
					capAt = parsed.UTC()
				}
			}
			elapsed := elapsedShiftMinutes(sh.StartedAt, capAt)
			entry.TotalMinutes = elapsed

			actsCopy := make([]ShiftActivityItem, len(resolvedActs))
			copy(actsCopy, resolvedActs)
			allocateShiftMinutes(elapsed, actsCopy)
			effTotalEvents := totalEvents
			if effTotalEvents == 0 && len(actsCopy) > 0 {
				effTotalEvents = len(actsCopy)
			}
			for _, a := range actsCopy {
				ev := a.EventsCount
				if ev <= 0 && effTotalEvents > 0 {
					ev = 1
				}
				pct := 0
				if effTotalEvents > 0 {
					pct = int(math.Round(float64(ev) * 100.0 / float64(effTotalEvents)))
				}
				alloc := MasterHistoryAllocation{
					ComponentBlagoID: a.ComponentBlagoID,
					ComponentTitle:   a.ComponentTitle,
					TaskID:           a.TaskID,
					BlagoIssueID:     a.BlagoIssueID,
					BlagoIssueTitle:  a.BlagoIssueTitle,
					BlagoIssueStatus: a.BlagoIssueStatus,
					Minutes:          a.Minutes,
					EventsCount:      a.EventsCount,
					Percent:          pct,
					SyncedToBlago:    false,
					Pending:          true,
				}
				enrichAlloc(&alloc)
				entry.Allocations = append(entry.Allocations, alloc)
			}
		} else {
			entry.TotalMinutes = sh.TotalMinutes
			matchedLogs := logsByStart[sh.StartedAt]
			for _, l := range matchedLogs {
				consumedLogIDs[l.ID] = true
				ev := 0
				if l.BlagoIssueID != "" && eventsByIssue[l.BlagoIssueID] > 0 {
					ev = eventsByIssue[l.BlagoIssueID]
				} else if len(eventsByIssue) == 0 {
					ev = eventsByComp[l.ComponentBlagoID]
				}
				alloc := MasterHistoryAllocation{
					LogID:            l.ID,
					ComponentBlagoID: l.ComponentBlagoID,
					TaskID:           l.TaskID,
					BlagoIssueID:     l.BlagoIssueID,
					Minutes:          l.Minutes,
					EventsCount:      ev,
					SyncedToBlago:    l.SyncedToBlago,
					Note:             l.Note,
				}
				enrichAlloc(&alloc)
				entry.Allocations = append(entry.Allocations, alloc)
			}
			// Compute percentages for finished shift allocations
			sumAlloc := 0
			sumMatchedEvents := 0
			for _, a := range entry.Allocations {
				sumAlloc += a.Minutes
				sumMatchedEvents += a.EventsCount
			}
			for i := range entry.Allocations {
				if sumMatchedEvents > 0 && entry.Allocations[i].EventsCount > 0 {
					entry.Allocations[i].Percent = int(math.Round(float64(entry.Allocations[i].EventsCount) * 100.0 / float64(sumMatchedEvents)))
				} else if sumAlloc > 0 {
					entry.Allocations[i].Percent = int(math.Round(float64(entry.Allocations[i].Minutes) * 100.0 / float64(sumAlloc)))
				}
			}
		}

		if componentID != "" {
			filtered := make([]MasterHistoryAllocation, 0, len(entry.Allocations))
			for _, a := range entry.Allocations {
				if a.ComponentBlagoID == componentID {
					filtered = append(filtered, a)
				}
			}
			if len(filtered) == 0 {
				continue
			}
			entry.Allocations = filtered
		}

		sort.Slice(entry.Allocations, func(i, j int) bool {
			if entry.Allocations[i].Minutes != entry.Allocations[j].Minutes {
				return entry.Allocations[i].Minutes > entry.Allocations[j].Minutes
			}
			if entry.Allocations[i].BlagoIssueID != entry.Allocations[j].BlagoIssueID {
				return entry.Allocations[i].BlagoIssueID < entry.Allocations[j].BlagoIssueID
			}
			return entry.Allocations[i].ComponentBlagoID < entry.Allocations[j].ComponentBlagoID
		})
		for _, a := range entry.Allocations {
			entry.AllocatedMinutes += a.Minutes
			if a.SyncedToBlago {
				entry.SyncedMinutes += a.Minutes
			} else if !a.Pending && a.Minutes > 0 {
				entry.UnsyncedCount++
			}
		}
		entries = append(entries, entry)
	}

	// Remaining standalone master_time_logs (manual entries and component-specific timers)
	for _, l := range logs {
		if consumedLogIDs[l.ID] {
			continue
		}
		if componentID != "" && l.ComponentBlagoID != componentID {
			continue
		}
		kind := "component_timer"
		if l.StoppedAt != "" && l.StartedAt == l.StoppedAt {
			kind = "manual"
		}
		active := l.StoppedAt == ""
		mins := l.Minutes
		if active {
			mins = elapsedShiftMinutes(l.StartedAt, now)
		}
		alloc := MasterHistoryAllocation{
			LogID:            l.ID,
			ComponentBlagoID: l.ComponentBlagoID,
			TaskID:           l.TaskID,
			BlagoIssueID:     l.BlagoIssueID,
			Minutes:          mins,
			Percent:          100,
			SyncedToBlago:    l.SyncedToBlago,
			Pending:          active,
			Note:             l.Note,
		}
		enrichAlloc(&alloc)
		entry := MasterHistoryEntry{
			ID:               l.ID,
			Kind:             kind,
			Source:           "manual",
			StartedAt:        l.StartedAt,
			StoppedAt:        l.StoppedAt,
			Active:           active,
			TotalMinutes:     mins,
			AllocatedMinutes: mins,
			Note:             l.Note,
			Allocations:      []MasterHistoryAllocation{alloc},
		}
		if l.SyncedToBlago {
			entry.SyncedMinutes = mins
		} else if !active && mins > 0 {
			entry.UnsyncedCount = 1
		}
		entries = append(entries, entry)
	}

	sort.Slice(entries, func(i, j int) bool {
		if entries[i].StartedAt != entries[j].StartedAt {
			return entries[i].StartedAt > entries[j].StartedAt
		}
		return entries[i].ID > entries[j].ID
	})

	// Group entries by master's local date
	type dayAccum struct {
		day    MasterTimeHistoryDay
		comps  map[string]*MasterHistoryComponentSummary
		issues map[string]*MasterHistoryIssueSummary
	}
	dayMap := make(map[string]*dayAccum)
	overallComps := make(map[string]*MasterHistoryComponentSummary)
	overallIssues := make(map[string]*MasterHistoryIssueSummary)
	unsyncedCompIDs := make(map[string]bool)
	summary := MasterTimeHistorySummary{
		ByComponent: make([]MasterHistoryComponentSummary, 0),
		ByIssue:     make([]MasterHistoryIssueSummary, 0),
	}

	addCompAgg := func(m map[string]*MasterHistoryComponentSummary, a MasterHistoryAllocation) {
		agg, ok := m[a.ComponentBlagoID]
		if !ok {
			agg = &MasterHistoryComponentSummary{
				ComponentBlagoID: a.ComponentBlagoID,
				ComponentTitle:   a.ComponentTitle,
				ProjectBlagoID:   a.ProjectBlagoID,
				ProjectTitle:     a.ProjectTitle,
				BlagoIssueID:     a.BlagoIssueID,
			}
			m[a.ComponentBlagoID] = agg
		}
		if agg.BlagoIssueID == "" && a.BlagoIssueID != "" {
			agg.BlagoIssueID = a.BlagoIssueID
		}
		agg.Minutes += a.Minutes
		agg.EventsCount += a.EventsCount
		if a.SyncedToBlago {
			agg.SyncedMinutes += a.Minutes
		} else if !a.Pending && a.Minutes > 0 {
			agg.UnsyncedCount++
		}
		if a.Pending {
			agg.HasPending = true
		}
	}

	addIssueAgg := func(m map[string]*MasterHistoryIssueSummary, a MasterHistoryAllocation) {
		key := a.BlagoIssueID
		if key == "" {
			key = "__unassigned__:" + a.ComponentBlagoID
		}
		agg, ok := m[key]
		if !ok {
			agg = &MasterHistoryIssueSummary{
				BlagoIssueID:     a.BlagoIssueID,
				BlagoIssueTitle:  a.BlagoIssueTitle,
				BlagoIssueStatus: a.BlagoIssueStatus,
				ComponentBlagoID: a.ComponentBlagoID,
				ComponentTitle:   a.ComponentTitle,
				ProjectBlagoID:   a.ProjectBlagoID,
				ProjectTitle:     a.ProjectTitle,
			}
			m[key] = agg
		}
		if agg.BlagoIssueTitle == "" && a.BlagoIssueTitle != "" {
			agg.BlagoIssueTitle = a.BlagoIssueTitle
		}
		if agg.BlagoIssueStatus == "" && a.BlagoIssueStatus != "" {
			agg.BlagoIssueStatus = a.BlagoIssueStatus
		}
		agg.Minutes += a.Minutes
		agg.EventsCount += a.EventsCount
		if a.SyncedToBlago {
			agg.SyncedMinutes += a.Minutes
		} else if !a.Pending && a.Minutes > 0 {
			agg.UnsyncedCount++
		}
		if a.Pending {
			agg.HasPending = true
		}
	}

	finalizeCompAgg := func(m map[string]*MasterHistoryComponentSummary, totalAllocated int) []MasterHistoryComponentSummary {
		out := make([]MasterHistoryComponentSummary, 0, len(m))
		for _, agg := range m {
			agg.Hours = minutesToFactHours(agg.Minutes)
			if totalAllocated > 0 {
				agg.Percent = int(math.Round(float64(agg.Minutes) * 100.0 / float64(totalAllocated)))
			}
			out = append(out, *agg)
		}
		sort.Slice(out, func(i, j int) bool {
			if out[i].Minutes != out[j].Minutes {
				return out[i].Minutes > out[j].Minutes
			}
			return out[i].ComponentBlagoID < out[j].ComponentBlagoID
		})
		return out
	}

	finalizeIssueAgg := func(m map[string]*MasterHistoryIssueSummary, totalAllocated int) []MasterHistoryIssueSummary {
		out := make([]MasterHistoryIssueSummary, 0, len(m))
		for _, agg := range m {
			agg.Hours = minutesToFactHours(agg.Minutes)
			if totalAllocated > 0 {
				agg.Percent = int(math.Round(float64(agg.Minutes) * 100.0 / float64(totalAllocated)))
			}
			out = append(out, *agg)
		}
		sort.Slice(out, func(i, j int) bool {
			if out[i].Minutes != out[j].Minutes {
				return out[i].Minutes > out[j].Minutes
			}
			if out[i].BlagoIssueID != out[j].BlagoIssueID {
				return out[i].BlagoIssueID < out[j].BlagoIssueID
			}
			return out[i].ComponentBlagoID < out[j].ComponentBlagoID
		})
		return out
	}

	for _, entry := range entries {
		dateKey := todayDate
		if parsed, perr := time.Parse(time.RFC3339, entry.StartedAt); perr == nil {
			dateKey = parsed.In(loc).Format("2006-01-02")
		}
		acc, ok := dayMap[dateKey]
		if !ok {
			acc = &dayAccum{
				day: MasterTimeHistoryDay{
					Date:    dateKey,
					Entries: make([]MasterHistoryEntry, 0),
				},
				comps:  make(map[string]*MasterHistoryComponentSummary),
				issues: make(map[string]*MasterHistoryIssueSummary),
			}
			dayMap[dateKey] = acc
		}
		acc.day.Entries = append(acc.day.Entries, entry)
		acc.day.TotalShiftMinutes += entry.TotalMinutes
		acc.day.AllocatedMinutes += entry.AllocatedMinutes
		acc.day.SyncedMinutes += entry.SyncedMinutes
		acc.day.UnsyncedCount += entry.UnsyncedCount
		if entry.Kind == "shift" {
			acc.day.ShiftsCount++
			summary.TotalShifts++
		} else {
			acc.day.ManualCount++
			summary.TotalManual++
		}
		if entry.Active {
			acc.day.HasActiveShift = true
		}
		summary.TotalMinutes += entry.TotalMinutes
		summary.AllocatedMinutes += entry.AllocatedMinutes
		summary.SyncedMinutes += entry.SyncedMinutes
		summary.UnsyncedCount += entry.UnsyncedCount

		for _, a := range entry.Allocations {
			addCompAgg(acc.comps, a)
			addCompAgg(overallComps, a)
			addIssueAgg(acc.issues, a)
			addIssueAgg(overallIssues, a)
			if !a.SyncedToBlago && !a.Pending && a.Minutes > 0 && a.ComponentBlagoID != "" {
				unsyncedCompIDs[a.ComponentBlagoID] = true
			}
		}
	}

	daysList := make([]MasterTimeHistoryDay, 0, len(dayMap))
	for _, acc := range dayMap {
		acc.day.Components = finalizeCompAgg(acc.comps, acc.day.AllocatedMinutes)
		acc.day.Issues = finalizeIssueAgg(acc.issues, acc.day.AllocatedMinutes)
		daysList = append(daysList, acc.day)
	}
	sort.Slice(daysList, func(i, j int) bool {
		return daysList[i].Date > daysList[j].Date
	})
	summary.TotalDays = len(daysList)
	summary.ByComponent = finalizeCompAgg(overallComps, summary.AllocatedMinutes)
	summary.ByIssue = finalizeIssueAgg(overallIssues, summary.AllocatedMinutes)

	var issueOptions []MasterHistoryIssueOption
	if len(unsyncedCompIDs) > 0 {
		for _, iss := range issueByID {
			if !unsyncedCompIDs[iss.ComponentID] {
				continue
			}
			if isMasterTimeIssueTitle(iss.Title) {
				continue
			}
			issueOptions = append(issueOptions, MasterHistoryIssueOption{
				ID:          iss.ID,
				Title:       iss.Title,
				Status:      iss.Status,
				ComponentID: iss.ComponentID,
			})
		}
		sort.Slice(issueOptions, func(i, j int) bool {
			openI := !isClosedBlagoStatus(issueOptions[i].Status)
			openJ := !isClosedBlagoStatus(issueOptions[j].Status)
			if openI != openJ {
				return openI
			}
			if issueOptions[i].ComponentID != issueOptions[j].ComponentID {
				return issueOptions[i].ComponentID < issueOptions[j].ComponentID
			}
			return issueOptions[i].ID > issueOptions[j].ID
		})
	}

	return &MasterTimeHistory{
		Timezone:     tzName,
		TodayDate:    todayDate,
		DaysLimit:    days,
		Summary:      summary,
		Days:         daysList,
		IssueOptions: issueOptions,
	}, nil
}

func (p *BlagoPlugin) RetryMasterTimeLogSync(ctx context.Context, userID, logID, overrideIssueID string) (*MasterTimeLog, error) {
	entry, err := p.store.GetMasterTimeLogByID(ctx, logID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil, errors.New("запись учёта времени не найдена")
		}
		return nil, err
	}
	if entry.UserID != "" && userID != "" && entry.UserID != userID {
		return nil, ErrAccessDenied
	}
	if entry.StoppedAt == "" {
		return nil, errors.New("нельзя отправить незавершённую запись")
	}
	if entry.Minutes <= 0 {
		return nil, errors.New("запись с нулевой длительностью не требует отправки")
	}
	if entry.SyncedToBlago {
		return entry, nil
	}
	targetIssueID := issueIDTokenRE.FindString(strings.TrimSpace(overrideIssueID))
	if targetIssueID == "" {
		targetIssueID = issueIDTokenRE.FindString(strings.TrimSpace(entry.BlagoIssueID))
	}
	if targetIssueID == "" {
		return nil, errors.New("выберите задачу Благороста для отправки этой записи")
	}
	if targetIssueID != entry.BlagoIssueID {
		_ = p.store.UpdateMasterTimeLogSync(ctx, entry.ID, targetIssueID, false)
	}
	syncUser := userID
	if syncUser == "" {
		syncUser = entry.UserID
	}
	if err := p.pushMasterTimeSync(ctx, syncUser, entry.ComponentBlagoID, targetIssueID, entry.ID, entry.Minutes, entry.Note); err != nil {
		return nil, err
	}
	return p.store.GetMasterTimeLogByID(ctx, logID)
}

func (p *BlagoPlugin) pushMasterTimeAsync(userID, componentID, issueID, logID string, minutes int, note string) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	if err := p.pushMasterTimeSync(ctx, userID, componentID, issueID, logID, minutes, note); err != nil {
		log.Printf("[blago-plugin] pushMasterTimeAsync(%s, %s): %v", componentID, issueID, err)
	}
}

func (p *BlagoPlugin) pushMasterTimeSync(ctx context.Context, userID, componentID, issueID, logID string, minutes int, note string) error {
	p.syncingLogsMu.Lock()
	if p.syncingLogs == nil {
		p.syncingLogs = make(map[string]bool)
	}
	if p.syncingLogs[logID] {
		p.syncingLogsMu.Unlock()
		return errors.New("отправка этой записи уже выполняется")
	}
	p.syncingLogs[logID] = true
	p.syncingLogsMu.Unlock()
	defer func() {
		p.syncingLogsMu.Lock()
		delete(p.syncingLogs, logID)
		p.syncingLogsMu.Unlock()
	}()

	if existing, gerr := p.store.GetMasterTimeLogByID(ctx, logID); gerr == nil && existing != nil && existing.SyncedToBlago {
		return nil
	}

	tr, acct, err := p.getUserTransport(userID)
	if err != nil {
		return err
	}
	if acct == nil {
		return errors.New("аккаунт Благороста не подключён")
	}
	targetIssueID := issueIDTokenRE.FindString(strings.TrimSpace(issueID))
	if targetIssueID == "" {
		return errors.New("не указана задача Благороста для списания времени — выберите задачу в истории")
	}

	// Mutate frontmatter and push atomically inside the user's FIFO blago CLI queue
	// so concurrent allocations, status changes, or background pulls cannot race on issueFile.
	synced := false
	opErr := tr.Run(ctx, func(_ context.Context, runCLI func(args ...string) (string, error)) error {
		tryPushOnce := func() (string, string, error) {
			issueFile := findIssueFile(acct.BlagoDir, targetIssueID)
			if issueFile == "" {
				return "", "", fmt.Errorf("файл задачи %s не найден в кэше Благороста", targetIssueID)
			}
			rel, rerr := filepath.Rel(acct.BlagoDir, issueFile)
			if rerr != nil {
				return issueFile, "", rerr
			}
			prevRaw, rerr := os.ReadFile(issueFile)
			if rerr != nil {
				return issueFile, rel, rerr
			}
			if uerr := applyFactHoursDelta(issueFile, acct.BlagoUsername, minutes); uerr != nil {
				return issueFile, rel, uerr
			}
			_, _ = runCLI("remove", "--all")
			if _, aerr := runCLI("add", rel); aerr != nil {
				_ = os.WriteFile(issueFile, prevRaw, 0o644)
				return issueFile, rel, aerr
			}
			if _, perr := runCLI("push"); perr != nil {
				_ = os.WriteFile(issueFile, prevRaw, 0o644)
				_, _ = runCLI("remove", rel)
				return issueFile, rel, perr
			}
			return issueFile, rel, nil
		}

		_, rel, pushErr := tryPushOnce()
		if pushErr != nil && rel != "" && isBlagoConflictError(pushErr) {
			// Refresh the stale issue file from Blagorost server and retry once with the same delta.
			if _, restErr := runCLI("restore", rel); restErr == nil {
				_, _, pushErr = tryPushOnce()
			}
		}
		if pushErr != nil {
			return pushErr
		}
		synced = true
		return nil
	})
	_ = p.store.UpdateMasterTimeLogSync(ctx, logID, targetIssueID, synced)
	if opErr != nil {
		return fmt.Errorf("sync failed: %w", opErr)
	}
	return nil
}

func applyFactHoursDelta(issueFile, username string, minutes int) error {
	raw, err := os.ReadFile(issueFile)
	if err != nil {
		return err
	}
	meta, body := parseFrontmatter(raw)
	if meta == nil {
		meta = map[string]any{}
	}
	username = strings.TrimSpace(username)
	if username == "" {
		username = "ant"
	}

	// Ensure username is in creators (required by blago-cli for fact_hours push)
	var creators []string
	hasUser := false
	if rawCreators, ok := meta["creators"]; ok && rawCreators != nil {
		if list, okList := rawCreators.([]any); okList {
			for _, c := range list {
				cs := strings.TrimSpace(fmt.Sprint(c))
				if cs != "" {
					creators = append(creators, cs)
					if cs == username {
						hasUser = true
					}
				}
			}
		}
	}
	if !hasUser {
		creators = append(creators, username)
	}
	meta["creators"] = creators

	// Read existing fact_hours array and add delta hours (rounded to 2 decimals, min 0.02h)
	deltaHours := minutesToFactHours(minutes)
	type fhEntry struct {
		Username string  `yaml:"username"`
		Hours    float64 `yaml:"hours"`
	}
	var entries []fhEntry
	foundFH := false
	if rawFH, ok := meta["fact_hours"]; ok && rawFH != nil {
		if list, okList := rawFH.([]any); okList {
			for _, item := range list {
				if m, okMap := item.(map[string]any); okMap {
					u := strings.TrimSpace(fmt.Sprint(m["username"]))
					var hrs float64
					switch v := m["hours"].(type) {
					case float64:
						hrs = v
					case int:
						hrs = float64(v)
					}
					if u == username {
						hrs = math.Round((hrs+deltaHours)*100) / 100
						foundFH = true
					}
					if u != "" {
						entries = append(entries, fhEntry{Username: u, Hours: hrs})
					}
				}
			}
		}
	}
	if !foundFH {
		entries = append(entries, fhEntry{Username: username, Hours: deltaHours})
	}
	meta["fact_hours"] = entries

	fmBytes, err := yaml.Marshal(meta)
	if err != nil {
		return err
	}
	var out bytes.Buffer
	out.WriteString("---\n")
	out.Write(fmBytes)
	out.WriteString("---\n")
	trimmedBody := strings.TrimRight(body, "\n")
	if trimmedBody != "" {
		out.WriteString(trimmedBody)
		out.WriteString("\n")
	}
	return os.WriteFile(issueFile, out.Bytes(), 0o644)
}

func findIssueFile(blagoDir, issueID string) string {
	var found string
	_ = filepath.WalkDir(blagoDir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() && (strings.HasPrefix(d.Name(), ".") || d.Name() == "rooms") {
			return filepath.SkipDir
		}
		if d.IsDir() || !strings.HasSuffix(d.Name(), ".md") {
			return nil
		}
		if !strings.Contains(path, string(filepath.Separator)+"issues"+string(filepath.Separator)) {
			return nil
		}
		if strings.HasPrefix(d.Name(), issueID+"-") || d.Name() == issueID+".md" {
			found = path
			return filepath.SkipAll
		}
		raw, rerr := os.ReadFile(path)
		if rerr != nil {
			return nil
		}
		meta, _ := parseFrontmatter(raw)
		if metaStr(meta, "id") == issueID {
			found = path
			return filepath.SkipAll
		}
		return nil
	})
	return found
}
