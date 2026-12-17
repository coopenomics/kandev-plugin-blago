package internal

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

func (p *BlagoPlugin) resolveProjectDirForUser(ctx context.Context, userID, projectID string) (string, error) {
	acct, err := p.CheckProjectAccess(ctx, userID, projectID)
	if err != nil {
		return "", err
	}
	proj, err := p.store.GetProject(ctx, projectID)
	if err != nil || proj == nil {
		return "", fmt.Errorf("проект #%s не найден", projectID)
	}
	if proj.Slug != "" {
		candidate := filepath.Join(acct.BlagoDir, proj.Slug)
		if info, err := os.Stat(candidate); err == nil && info.IsDir() {
			return candidate, nil
		}
	}
	entries, err := os.ReadDir(acct.BlagoDir)
	if err != nil {
		return "", err
	}
	for _, entry := range entries {
		if !entry.IsDir() || strings.HasPrefix(entry.Name(), ".") || entry.Name() == "rooms" {
			continue
		}
		dir := filepath.Join(acct.BlagoDir, entry.Name())
		raw, rerr := os.ReadFile(filepath.Join(dir, "project.md"))
		if rerr != nil {
			continue
		}
		meta, _ := parseFrontmatter(raw)
		if metaStr(meta, "id") == projectID {
			return dir, nil
		}
	}
	return "", fmt.Errorf("директория проекта #%s не найдена в кэше пользователя", projectID)
}

func (p *BlagoPlugin) QueryProjectChat(ctx context.Context, userID, projectID string, days int, query string) ([]ChatMessageFile, error) {
	dir, err := p.resolveProjectDirForUser(ctx, userID, projectID)
	if err != nil {
		return nil, err
	}
	if days <= 0 {
		days = 14
	}
	msgDir := filepath.Join(dir, "messages")
	entries, err := os.ReadDir(msgDir)
	if err != nil {
		if os.IsNotExist(err) {
			return []ChatMessageFile{}, nil
		}
		return nil, err
	}
	cutoff := time.Now().AddDate(0, 0, -days).Format("2006-01-02")
	qLower := strings.ToLower(strings.TrimSpace(query))
	var out []ChatMessageFile
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".md") {
			continue
		}
		dateStr := strings.TrimSuffix(entry.Name(), ".md")
		if len(dateStr) >= 10 && dateStr[:10] < cutoff && qLower == "" {
			continue
		}
		raw, rerr := os.ReadFile(filepath.Join(msgDir, entry.Name()))
		if rerr != nil {
			continue
		}
		text := string(raw)
		if qLower != "" && !strings.Contains(strings.ToLower(text), qLower) {
			continue
		}
		out = append(out, ChatMessageFile{
			Date:    dateStr,
			File:    entry.Name(),
			Content: text,
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Date > out[j].Date })
	// Cap total payload to stay safely under plugin action response limit
	const maxTotalBytes = 160 * 1024
	total := 0
	trimmed := make([]ChatMessageFile, 0, len(out))
	for _, f := range out {
		if total+len(f.Content) > maxTotalBytes {
			if len(trimmed) == 0 && len(f.Content) > maxTotalBytes {
				f.Content = f.Content[:maxTotalBytes] + "\n\n... (обрезано по лимиту размера)"
				trimmed = append(trimmed, f)
			}
			break
		}
		total += len(f.Content)
		trimmed = append(trimmed, f)
	}
	return trimmed, nil
}

func (p *BlagoPlugin) ListProjectMeetings(ctx context.Context, userID, projectID, meetingName string) ([]MeetingEntry, error) {
	dir, err := p.resolveProjectDirForUser(ctx, userID, projectID)
	if err != nil {
		return nil, err
	}
	meetDir := filepath.Join(dir, "meetings")
	entries, err := os.ReadDir(meetDir)
	if err != nil {
		if os.IsNotExist(err) {
			return []MeetingEntry{}, nil
		}
		return nil, err
	}
	var out []MeetingEntry
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".md") {
			continue
		}
		name := entry.Name()
		if meetingName != "" && name != meetingName {
			continue
		}
		info, _ := entry.Info()
		var size int64
		if info != nil {
			size = info.Size()
		}
		if size == 0 {
			continue
		}
		date := ""
		if len(name) >= 10 {
			date = name[:10]
		}
		item := MeetingEntry{
			Name:      name,
			Date:      date,
			IsMemo:    strings.HasSuffix(name, ".memo.md"),
			SizeBytes: size,
		}
		if meetingName != "" {
			if raw, rerr := os.ReadFile(filepath.Join(meetDir, name)); rerr == nil {
				content := string(raw)
				const maxMeetingBytes = 160 * 1024
				if len(content) > maxMeetingBytes {
					content = content[:maxMeetingBytes] + "\n\n... (обрезано по лимиту размера)"
				}
				item.Content = content
			}
		}
		out = append(out, item)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name > out[j].Name })
	return out, nil
}
