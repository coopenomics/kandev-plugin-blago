package internal

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

func parseFrontmatter(raw []byte) (map[string]any, string) {
	meta := map[string]any{}
	trimmed := bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF})
	if !bytes.HasPrefix(trimmed, []byte("---\n")) && !bytes.HasPrefix(trimmed, []byte("---\r\n")) {
		return meta, strings.TrimSpace(string(trimmed))
	}
	rest := trimmed[4:]
	if bytes.HasPrefix(trimmed, []byte("---\r\n")) {
		rest = trimmed[5:]
	}
	idx := bytes.Index(rest, []byte("\n---"))
	if idx < 0 {
		return meta, strings.TrimSpace(string(trimmed))
	}
	fmBytes := rest[:idx]
	bodyStart := idx + 4
	if bodyStart < len(rest) && rest[bodyStart] == '\r' {
		bodyStart++
	}
	if bodyStart < len(rest) && rest[bodyStart] == '\n' {
		bodyStart++
	}
	_ = yaml.Unmarshal(fmBytes, &meta)
	return meta, strings.TrimSpace(string(rest[bodyStart:]))
}

func metaStr(m map[string]any, keys ...string) string {
	for _, k := range keys {
		if v, ok := m[k]; ok && v != nil {
			s := strings.TrimSpace(fmt.Sprint(v))
			if s != "" && s != "<nil>" {
				return s
			}
		}
	}
	return ""
}

func classifyArtifactKind(path, title, metaType string) string {
	low := strings.ToLower(path + " " + title + " " + metaType)
	switch {
	case strings.Contains(low, "prd") || strings.Contains(low, "продуктов"):
		return "prd"
	case strings.Contains(low, "arch") || strings.Contains(low, "архитект"):
		return "arch"
	case strings.Contains(low, "ux") || strings.Contains(low, "дизайн"):
		return "ux"
	case strings.HasSuffix(strings.ToLower(path), ".bpmn") || strings.Contains(low, "bpmn"):
		return "bpmn"
	case strings.HasSuffix(strings.ToLower(path), ".mmd") || strings.Contains(low, "mermaid"):
		return "mermaid"
	default:
		return "other"
	}
}

func ScanBlagoDir(rootDir string) (*BlagoSnapshot, error) {
	snap := &BlagoSnapshot{}
	entries, err := os.ReadDir(rootDir)
	if err != nil {
		return nil, err
	}
	for _, entry := range entries {
		if !entry.IsDir() || strings.HasPrefix(entry.Name(), ".") || entry.Name() == "rooms" {
			continue
		}
		projDir := filepath.Join(rootDir, entry.Name())
		projFile := filepath.Join(projDir, "project.md")
		raw, err := os.ReadFile(projFile)
		if err != nil {
			continue
		}
		meta, body := parseFrontmatter(raw)
		projID := metaStr(meta, "id")
		if projID == "" {
			continue
		}
		proj := Project{
			BlagoID:     projID,
			BlagoHash:   metaStr(meta, "hash"),
			Title:       metaStr(meta, "title"),
			Description: body,
			Status:      metaStr(meta, "status"),
			Slug:        entry.Name(),
			DirPath:     projDir,
			UpdatedAt:   metaStr(meta, "updated_at"),
		}
		if proj.Title == "" {
			proj.Title = entry.Name()
		}
		if proj.Status == "" {
			proj.Status = "ACTIVE"
		}
		snap.Projects = append(snap.Projects, proj)

		snap.Artifacts = append(snap.Artifacts, scanRequirements(projDir, "project", projID)...)
		snap.Issues = append(snap.Issues, scanIssues(projDir, projID, "")...)

		compRoot := filepath.Join(projDir, "components")
		compEntries, _ := os.ReadDir(compRoot)
		for _, ce := range compEntries {
			if !ce.IsDir() || strings.HasPrefix(ce.Name(), ".") {
				continue
			}
			compDir := filepath.Join(compRoot, ce.Name())
			compFile := filepath.Join(compDir, "component.md")
			craw, err := os.ReadFile(compFile)
			if err != nil {
				compFile = filepath.Join(compDir, "project.md")
				craw, err = os.ReadFile(compFile)
				if err != nil {
					continue
				}
			}
			cmeta, cbody := parseFrontmatter(craw)
			compID := metaStr(cmeta, "id")
			if compID == "" {
				continue
			}
			comp := Component{
				BlagoID:        compID,
				BlagoHash:      metaStr(cmeta, "hash"),
				ProjectBlagoID: projID,
				Title:          metaStr(cmeta, "title"),
				Description:    cbody,
				Status:         metaStr(cmeta, "status"),
				Slug:           ce.Name(),
				DirPath:        compDir,
				UpdatedAt:      metaStr(cmeta, "updated_at"),
			}
			if comp.Title == "" {
				comp.Title = ce.Name()
			}
			if comp.Status == "" {
				comp.Status = "ACTIVE"
			}
			snap.Components = append(snap.Components, comp)
			snap.Artifacts = append(snap.Artifacts, scanRequirements(compDir, "component", compID)...)
			snap.Issues = append(snap.Issues, scanIssues(compDir, projID, compID)...)
		}
	}

	sort.Slice(snap.Projects, func(i, j int) bool { return snap.Projects[i].BlagoID < snap.Projects[j].BlagoID })
	sort.Slice(snap.Components, func(i, j int) bool { return snap.Components[i].BlagoID < snap.Components[j].BlagoID })
	return snap, nil
}

func scanRequirements(dir, scope, scopeID string) []Artifact {
	reqDir := filepath.Join(dir, "requirements")
	entries, err := os.ReadDir(reqDir)
	if err != nil {
		return nil
	}
	var out []Artifact
	for _, e := range entries {
		if e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		full := filepath.Join(reqDir, e.Name())
		raw, err := os.ReadFile(full)
		if err != nil {
			continue
		}
		meta, _ := parseFrontmatter(raw)
		title := metaStr(meta, "title")
		if title == "" {
			title = strings.TrimSuffix(e.Name(), filepath.Ext(e.Name()))
		}
		info, _ := e.Info()
		upd := metaStr(meta, "updated_at")
		if upd == "" && info != nil {
			upd = info.ModTime().UTC().Format(time.RFC3339)
		}
		reqID := metaStr(meta, "hash", "id")
		pubStatus := "published"
		if reqID == "" {
			pubStatus = "pending_approval"
		}
		out = append(out, Artifact{
			Scope:         scope,
			ScopeID:       scopeID,
			BlagoReqID:    reqID,
			Kind:          classifyArtifactKind(full, title, metaStr(meta, "type")),
			Title:         title,
			FilePath:      full,
			PublishMode:   "manual",
			PublishStatus: pubStatus,
			UpdatedAt:     upd,
		})
	}
	return out
}

func scanIssues(dir, projectID, componentID string) []BlagoIssue {
	issDir := filepath.Join(dir, "issues")
	entries, err := os.ReadDir(issDir)
	if err != nil {
		return nil
	}
	var out []BlagoIssue
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(strings.ToLower(e.Name()), ".md") {
			continue
		}
		full := filepath.Join(issDir, e.Name())
		raw, err := os.ReadFile(full)
		if err != nil {
			continue
		}
		meta, body := parseFrontmatter(raw)
		id := metaStr(meta, "id")
		if id == "" {
			continue
		}
		status := normalizeBlagoIssueStatus(metaStr(meta, "status"))
		if status == "" {
			status = strings.ToUpper(metaStr(meta, "status"))
		}
		if status == "" {
			status = "BACKLOG"
		}
		out = append(out, BlagoIssue{
			ID:          id,
			Hash:        metaStr(meta, "hash"),
			Title:       metaStr(meta, "title"),
			Status:      status,
			ProjectID:   projectID,
			ComponentID: componentID,
			FilePath:    full,
			Description: body,
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}
