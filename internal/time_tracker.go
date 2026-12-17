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
	active, err := p.store.GetActiveMasterTimeLog(ctx, "")
	if err != nil || active == nil {
		return &GlobalActiveTimer{}, err
	}
	res := &GlobalActiveTimer{ActiveLog: active}
	if comp, err := p.store.GetComponent(ctx, active.ComponentBlagoID); err == nil && comp != nil {
		res.ComponentTitle = comp.Title
		res.ProjectBlagoID = comp.ProjectBlagoID
		if proj, err := p.store.GetProject(ctx, comp.ProjectBlagoID); err == nil && proj != nil {
			res.ProjectTitle = proj.Title
		}
	}
	return res, nil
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
