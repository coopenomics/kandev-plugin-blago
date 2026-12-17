package internal

import (
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func (p *BlagoPlugin) GetGlobalActiveTimer(ctx context.Context, userID string) (*GlobalActiveTimer, error) {
	res := &GlobalActiveTimer{}
	if sh, err := p.store.GetActiveShift(ctx, userID); err == nil && sh != nil {
		res.ActiveShift = sh
		acts, _ := p.store.ListShiftActivity(ctx, sh.ID)
		for i := range acts {
			if comp, cerr := p.store.GetComponent(ctx, acts[i].ComponentBlagoID); cerr == nil && comp != nil {
				acts[i].ComponentTitle = comp.Title
			}
		}
		res.Activities = acts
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
	if existing, _ := p.store.GetActiveShift(ctx, userID); existing != nil {
		return p.GetGlobalActiveTimer(ctx, userID)
	}
	_, err := p.store.CreateShift(ctx, MasterShift{
		ID:        fmt.Sprintf("sh-%d", time.Now().UnixNano()),
		UserID:    userID,
		StartedAt: time.Now().UTC().Format(time.RFC3339),
	})
	if err != nil {
		return nil, err
	}
	return p.GetGlobalActiveTimer(ctx, userID)
}

func (p *BlagoPlugin) RecordGlobalShiftActivity(ctx context.Context, componentBlagoID string) {
	if strings.TrimSpace(componentBlagoID) == "" {
		return
	}
	sh, err := p.store.GetActiveShift(ctx, "")
	if err != nil || sh == nil {
		return
	}
	_ = p.store.RecordShiftActivity(ctx, sh.ID, componentBlagoID)
}

func (p *BlagoPlugin) StopGlobalShift(ctx context.Context, userID, note string) (*ShiftStopResult, error) {
	sh, err := p.store.GetActiveShift(ctx, userID)
	if err != nil {
		return nil, err
	}
	if sh == nil {
		return &ShiftStopResult{Allocations: []ShiftActivityItem{}}, nil
	}
	now := time.Now().UTC()
	totalMinutes := 1
	if start, perr := time.Parse(time.RFC3339, sh.StartedAt); perr == nil {
		if m := int(math.Round(now.Sub(start).Minutes())); m > 0 {
			totalMinutes = m
		}
	}
	acts, err := p.store.ListShiftActivity(ctx, sh.ID)
	if err != nil {
		return nil, err
	}
	if err := p.store.FinishShift(ctx, sh.ID, now.Format(time.RFC3339), totalMinutes, note); err != nil {
		return nil, err
	}
	sh.StoppedAt = now.Format(time.RFC3339)
	sh.TotalMinutes = totalMinutes
	sh.Note = note

	if len(acts) == 0 {
		return &ShiftStopResult{
			Shift:        sh,
			TotalMinutes: totalMinutes,
			Allocations:  []ShiftActivityItem{},
		}, nil
	}

	// Proportional distribution with largest remainder (minimum 1 min if enough total minutes)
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
		exact := float64(totalMinutes) * float64(acts[i].EventsCount) / float64(totalEvents)
		mins := int(math.Floor(exact))
		if mins == 0 && totalMinutes >= len(acts) {
			mins = 1
		}
		acts[i].Minutes = mins
		allocated += mins
		rems[i] = remItem{idx: i, rem: exact - float64(mins)}
	}
	// Adjust remainder so sum(minutes) == totalMinutes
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

	nowStr := now.Format(time.RFC3339)
	allocNote := strings.TrimSpace(note)
	if allocNote == "" {
		allocNote = fmt.Sprintf("Смена Мастера (распределено пропорционально из %d мин)", totalMinutes)
	}
	for i := range acts {
		comp, _ := p.store.GetComponent(ctx, acts[i].ComponentBlagoID)
		if comp != nil {
			acts[i].ComponentTitle = comp.Title
		}
		if acts[i].Minutes <= 0 {
			continue
		}
		logID := fmt.Sprintf("mt-%d-%d", time.Now().UnixNano(), i)
		issueID := ""
		if comp != nil {
			issueID = comp.MasterTimeIssueID
		}
		_, cerr := p.store.CreateMasterTimeLog(ctx, MasterTimeLog{
			ID:               logID,
			ComponentBlagoID: acts[i].ComponentBlagoID,
			UserID:           userID,
			BlagoIssueID:     issueID,
			StartedAt:        sh.StartedAt,
			StoppedAt:        nowStr,
			Minutes:          acts[i].Minutes,
			Note:             allocNote,
			SyncedToBlago:    false,
		})
		if cerr == nil {
			go p.pushMasterTimeAsync(userID, acts[i].ComponentBlagoID, logID, acts[i].Minutes, allocNote)
		}
	}

	return &ShiftStopResult{
		Shift:        sh,
		TotalMinutes: totalMinutes,
		Allocations:  acts,
	}, nil
}

func (p *BlagoPlugin) GetMasterTimeSummary(ctx context.Context, componentID string) (*MasterTimeSummary, error) {
	comp, err := p.store.GetComponent(ctx, componentID)
	if err != nil {
		return nil, err
	}
	logs, err := p.store.ListMasterTimeLogs(ctx, componentID)
	if err != nil {
		return nil, err
	}
	active, _ := p.store.GetActiveMasterTimeLog(ctx, componentID)
	total := 0
	for _, l := range logs {
		total += l.Minutes
	}
	issueID := ""
	if comp != nil {
		issueID = comp.MasterTimeIssueID
	}
	return &MasterTimeSummary{
		ComponentBlagoID:  componentID,
		MasterTimeIssueID: issueID,
		ActiveLog:         active,
		TotalMinutes:      total,
		Logs:              logs,
	}, nil
}

func (p *BlagoPlugin) StartMasterTimer(ctx context.Context, userID, componentID string) (*MasterTimeSummary, error) {
	if _, err := p.CheckComponentAccess(ctx, userID, componentID); err != nil {
		return nil, err
	}
	if other, _ := p.store.GetActiveMasterTimeLog(ctx, ""); other != nil && other.ComponentBlagoID != componentID {
		_, _ = p.StopMasterTimer(ctx, userID, other.ComponentBlagoID, "Автостоп при переключении компонента")
	}
	if cur, _ := p.store.GetActiveMasterTimeLog(ctx, componentID); cur != nil {
		return p.GetMasterTimeSummary(ctx, componentID)
	}
	comp, err := p.store.GetComponent(ctx, componentID)
	if err != nil || comp == nil {
		return nil, fmt.Errorf("компонент #%s не найден", componentID)
	}
	_, err = p.store.CreateMasterTimeLog(ctx, MasterTimeLog{
		ID:               fmt.Sprintf("mt-%d", time.Now().UnixNano()),
		ComponentBlagoID: componentID,
		UserID:           userID,
		BlagoIssueID:     comp.MasterTimeIssueID,
		StartedAt:        time.Now().UTC().Format(time.RFC3339),
	})
	if err != nil {
		return nil, err
	}
	return p.GetMasterTimeSummary(ctx, componentID)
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
		return p.GetMasterTimeSummary(ctx, componentID)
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
	go p.pushMasterTimeAsync(userID, componentID, active.ID, minutes, note)
	return p.GetMasterTimeSummary(ctx, componentID)
}

func (p *BlagoPlugin) LogManualMasterTime(ctx context.Context, userID, componentID string, minutes int, note string) (*MasterTimeSummary, error) {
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
	now := time.Now().UTC().Format(time.RFC3339)
	id := fmt.Sprintf("mt-%d", time.Now().UnixNano())
	_, err = p.store.CreateMasterTimeLog(ctx, MasterTimeLog{
		ID:               id,
		ComponentBlagoID: componentID,
		UserID:           userID,
		BlagoIssueID:     comp.MasterTimeIssueID,
		StartedAt:        now,
		StoppedAt:        now,
		Minutes:          minutes,
		Note:             note,
		SyncedToBlago:    false,
	})
	if err != nil {
		return nil, err
	}
	go p.pushMasterTimeAsync(userID, componentID, id, minutes, note)
	return p.GetMasterTimeSummary(ctx, componentID)
}

func (p *BlagoPlugin) pushMasterTimeAsync(userID, componentID, logID string, minutes int, note string) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	tr, acct, err := p.getUserTransport(userID)
	if err != nil || acct == nil {
		return
	}
	comp, err := p.store.GetComponent(ctx, componentID)
	if err != nil || comp == nil {
		return
	}
	issueID := comp.MasterTimeIssueID
	if issueID == "" {
		for _, iss := range p.getIssuesForUser(userID) {
			if iss.ComponentID == componentID &&
				(strings.Contains(iss.Title, "Управление производством") || strings.Contains(iss.Title, "[MASTER]")) {
				issueID = iss.ID
				break
			}
		}
	}
	if issueID == "" {
		title := fmt.Sprintf("Управление производством: %s", comp.Title)
		desc := "Учёт времени Мастера на координацию и приёмку компонента в BLAGODEV."
		createdID, cerr := tr.CreateIssue(ctx, componentID, title, desc)
		if cerr != nil {
			return
		}
		issueID = createdID
	}
	if issueID != "" && issueID != comp.MasterTimeIssueID {
		_ = p.store.UpdateComponentMasterTimeIssue(ctx, componentID, issueID)
	}
	if issueID == "" {
		return
	}

	// Find issue markdown file in user's BlagoDir and append time log entry, then push
	issueFile := findIssueFile(acct.BlagoDir, issueID)
	if issueFile != "" {
		entry := fmt.Sprintf("\n- **%s** (+%d мин): %s\n", time.Now().Format("2006-01-02 15:04"), minutes, strings.TrimSpace(note))
		if f, oerr := os.OpenFile(issueFile, os.O_APPEND|os.O_WRONLY, 0o644); oerr == nil {
			_, _ = f.WriteString(entry)
			_ = f.Close()
			if rel, rerr := filepath.Rel(acct.BlagoDir, issueFile); rerr == nil {
				if perr := tr.PushPaths(ctx, []string{rel}); perr == nil {
					_ = p.store.FinishMasterTimeLog(ctx, logID, issueID, time.Now().UTC().Format(time.RFC3339), minutes, note, true)
					return
				}
			}
		}
	}
	_ = p.store.FinishMasterTimeLog(ctx, logID, issueID, time.Now().UTC().Format(time.RFC3339), minutes, note, false)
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
		if strings.HasPrefix(d.Name(), issueID) || strings.Contains(d.Name(), issueID) {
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
