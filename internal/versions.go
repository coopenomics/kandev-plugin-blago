package internal

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
)

type CreateComponentVersionRequest struct {
	ComponentID       string `json:"component_id"`
	Mode              string `json:"mode,omitempty"`       // "minor" | "major" | "custom"
	SetVersion        string `json:"set_version,omitempty"` // "X.Y"
	BaseTitle         string `json:"base_title,omitempty"`
	CopyInvitations   *bool  `json:"copy_team_invitations,omitempty"`
	MoveUnfinished    *bool  `json:"move_unfinished_issues,omitempty"`
	CopyMetrics       *bool  `json:"copy_metrics,omitempty"`
	CopyRepoURL       *bool  `json:"copy_development_repository_url,omitempty"`
}

type CreatedComponentRef struct {
	ID           *int   `json:"id,omitempty"`
	ProjectHash  string `json:"project_hash"`
	Title        string `json:"title"`
	VersionMajor *int   `json:"version_major,omitempty"`
	VersionMinor *int   `json:"version_minor,omitempty"`
}

type CreateComponentVersionResult struct {
	Component          CreatedComponentRef `json:"component"`
	InvitationsCreated int                 `json:"invitations_created"`
	MovedIssuesCount   int                 `json:"moved_issues_count"`
	SkippedIssuesCount int                 `json:"skipped_issues_count"`
	CopiedMetricsCount int                 `json:"copied_metrics_count"`
	CopiedRepoIDs      []string            `json:"copied_repo_ids,omitempty"`
}

type CheckReleaseVersionRequest struct {
	RepositoryURL   string `json:"repository_url"`
	ReleaseVersion  string `json:"release_version"`
	AllowPrerelease bool   `json:"allow_prerelease,omitempty"`
}

type ReleaseVersionVerdict struct {
	OK              bool    `json:"ok"`
	Code            string  `json:"code"`
	Message         string  `json:"message"`
	RepositoryURL   *string `json:"repository_url,omitempty"`
	ReleaseVersion  *string `json:"release_version,omitempty"`
	ComponentID     *int    `json:"component_id,omitempty"`
	ComponentHash   *string `json:"component_hash,omitempty"`
	ComponentTitle  *string `json:"component_title,omitempty"`
	ComponentStatus *string `json:"component_status,omitempty"`
	LegalVersion    *string `json:"legal_version,omitempty"`
}

// CreateComponentVersion runs `blago version next` for the given component, refreshes
// the local Blagorost catalog index, and copies bound Kandev repository IDs from the
// source component onto the newly created version (FD9-1).
func (p *BlagoPlugin) CreateComponentVersion(
	ctx context.Context,
	userID string,
	req CreateComponentVersionRequest,
) (*CreateComponentVersionResult, error) {
	compID := strings.TrimSpace(req.ComponentID)
	if compID == "" {
		return nil, fmt.Errorf("component_id is required")
	}
	if _, err := p.CheckComponentAccess(ctx, userID, compID); err != nil {
		return nil, err
	}

	var prevRepoIDs []string
	if prevComp, err := p.store.GetComponent(ctx, compID); err == nil && prevComp != nil && len(prevComp.RepoIDs) > 0 {
		prevRepoIDs = append([]string(nil), prevComp.RepoIDs...)
	}

	tr, _, err := p.getUserTransport(userID)
	if err != nil {
		return nil, err
	}

	args := buildVersionNextCLIArgs(compID, req)
	var rawOut string
	if err := tr.Run(ctx, func(_ context.Context, runCLI func(args ...string) (string, error)) error {
		out, runErr := runCLI(args...)
		rawOut = out
		return runErr
	}); err != nil {
		return nil, err
	}

	var res CreateComponentVersionResult
	if err := json.Unmarshal([]byte(extractLastJSONLine(rawOut)), &res); err != nil {
		return nil, fmt.Errorf("parse blago version next output: %w (raw: %s)", err, strings.TrimSpace(rawOut))
	}

	// Re-index local blago directory so the new component appears in SQLite immediately.
	_ = p.indexUserBlagoDir(ctx, userID, p.userBlagoDir(userID))

	if res.Component.ID != nil && *res.Component.ID > 0 && len(prevRepoIDs) > 0 {
		newCompID := strconv.Itoa(*res.Component.ID)
		if err := p.store.UpdateComponentRepos(ctx, newCompID, prevRepoIDs); err == nil {
			res.CopiedRepoIDs = prevRepoIDs
		}
	}

	return &res, nil
}

// CheckReleaseVersion invokes `blago version check --json` as a programmatic release gate.
func (p *BlagoPlugin) CheckReleaseVersion(
	ctx context.Context,
	userID string,
	req CheckReleaseVersionRequest,
) (*ReleaseVersionVerdict, error) {
	repoURL := strings.TrimSpace(req.RepositoryURL)
	relVer := strings.TrimSpace(req.ReleaseVersion)
	if repoURL == "" || relVer == "" {
		return nil, fmt.Errorf("repository_url and release_version are required")
	}
	tr, _, err := p.getUserTransport(userID)
	if err != nil {
		return nil, err
	}

	args := []string{"version", "check", "--repo", repoURL, "--version", relVer, "--json"}
	if req.AllowPrerelease {
		args = append(args, "--allow-prerelease")
	}

	var rawOut string
	var cliErr error
	_ = tr.Run(ctx, func(_ context.Context, runCLI func(args ...string) (string, error)) error {
		rawOut, cliErr = runCLI(args...)
		return nil
	})

	jsonLine := extractLastJSONLine(rawOut)
	if jsonLine != "" {
		var verdict ReleaseVersionVerdict
		if err := json.Unmarshal([]byte(jsonLine), &verdict); err == nil && verdict.Code != "" {
			return &verdict, nil
		}
	}

	if cliErr != nil {
		var exitErr *exec.ExitError
		if errors.As(cliErr, &exitErr) && exitErr.ExitCode() == 3 {
			return &ReleaseVersionVerdict{
				OK:      false,
				Code:    "GATE_REJECTED",
				Message: strings.TrimSpace(rawOut),
			}, nil
		}
		return nil, cliErr
	}
	return nil, fmt.Errorf("unexpected empty output from blago version check")
}

func buildVersionNextCLIArgs(compID string, req CreateComponentVersionRequest) []string {
	args := []string{"version", "next", compID, "--json"}
	if v := strings.TrimSpace(req.SetVersion); v != "" {
		args = append(args, "--set", v)
	} else if strings.EqualFold(strings.TrimSpace(req.Mode), "major") {
		args = append(args, "--major")
	} else {
		args = append(args, "--minor")
	}
	if bt := strings.TrimSpace(req.BaseTitle); bt != "" {
		args = append(args, "--base-title", bt)
	}
	if req.CopyInvitations != nil && !*req.CopyInvitations {
		args = append(args, "--no-invite")
	}
	if req.MoveUnfinished != nil && !*req.MoveUnfinished {
		args = append(args, "--no-move-issues")
	}
	if req.CopyMetrics != nil && !*req.CopyMetrics {
		args = append(args, "--no-metrics")
	}
	if req.CopyRepoURL != nil && !*req.CopyRepoURL {
		args = append(args, "--no-repo")
	}
	return args
}

func extractLastJSONLine(raw string) string {
	lines := strings.Split(strings.TrimSpace(raw), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		line := strings.TrimSpace(lines[i])
		if strings.HasPrefix(line, "{") && strings.HasSuffix(line, "}") {
			return line
		}
	}
	return ""
}
