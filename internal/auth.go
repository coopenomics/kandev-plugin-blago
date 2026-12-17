package internal

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/creack/pty"
)

type LoginResult struct {
	Status        string       `json:"status"` // "ok" | "2fa_required"
	ChallengeID   string       `json:"challenge_id,omitempty"`
	Prompt        string       `json:"prompt,omitempty"`
	Account       *UserAccount `json:"account,omitempty"`
	SyncInProgress bool        `json:"sync_in_progress,omitempty"`
}

type pendingPTYLogin struct {
	id         string
	userID     string
	userDir    string
	coopname   string
	env        string
	cmd        *exec.Cmd
	ptmx       *os.File
	cancel     context.CancelFunc
	buf        *bytes.Buffer
	mu         sync.Mutex
	done       chan error
	createdAt  time.Time
}

var (
	ansiEscapeRE = regexp.MustCompile(`\x1b\[[0-9;?]*[a-zA-Z]`)
	safeIDRE     = regexp.MustCompile(`[^a-zA-Z0-9._-]+`)
)

func stripANSI(s string) string {
	return ansiEscapeRE.ReplaceAllString(s, "")
}

func safeUserDirName(userID string) string {
	cleaned := safeIDRE.ReplaceAllString(strings.TrimSpace(userID), "_")
	if cleaned == "" || cleaned == "." || cleaned == ".." {
		return "user"
	}
	return cleaned
}

func (p *BlagoPlugin) userBlagoDir(userID string) string {
	return filepath.Join(p.dataDir, "blago-users", safeUserDirName(userID))
}

func (p *BlagoPlugin) getUserTransport(userID string) (*CLITransport, *UserAccount, error) {
	acct, err := p.store.GetUserAccount(context.Background(), userID)
	if err != nil {
		return nil, nil, err
	}
	if acct == nil || acct.SessionStatus != "active" || strings.TrimSpace(acct.BlagoDir) == "" {
		return nil, acct, errors.New("blagorost account is not linked")
	}
	p.transportsMu.Lock()
	defer p.transportsMu.Unlock()
	if tr, ok := p.transports[userID]; ok {
		return tr, acct, nil
	}
	tr := NewCLITransport(p.blagoBin, acct.BlagoDir)
	p.transports[userID] = tr
	return tr, acct, nil
}

func (p *BlagoPlugin) closeUserTransport(userID string) {
	p.transportsMu.Lock()
	defer p.transportsMu.Unlock()
	if tr, ok := p.transports[userID]; ok {
		tr.Close()
		delete(p.transports, userID)
	}
}

func (p *BlagoPlugin) isSyncing(userID string) bool {
	p.syncingMu.Lock()
	defer p.syncingMu.Unlock()
	return p.syncing[userID]
}

func (p *BlagoPlugin) setSyncing(userID string, v bool) bool {
	p.syncingMu.Lock()
	defer p.syncingMu.Unlock()
	if v && p.syncing[userID] {
		return false
	}
	if v {
		p.syncing[userID] = true
	} else {
		delete(p.syncing, userID)
	}
	return true
}

func (p *BlagoPlugin) ensureBlagoConfig(userDir, coopname, env string) error {
	if err := os.MkdirAll(filepath.Join(userDir, ".blago"), 0o700); err != nil {
		return err
	}
	if coopname == "" {
		coopname = "voskhod"
	}
	if env == "" {
		env = "production"
	}
	cfgPath := filepath.Join(userDir, ".blago", "config.yaml")
	if _, err := os.Stat(cfgPath); err == nil {
		return nil
	}
	content := fmt.Sprintf("coopname: %s\nenv: %s\n", coopname, env)
	return os.WriteFile(cfgPath, []byte(content), 0o600)
}

func readBlagoSessionUsername(userDir, env string) (username, coopname string, ok bool) {
	if env == "" {
		env = "production"
	}
	candidates := []string{
		filepath.Join(userDir, ".blago", fmt.Sprintf("session.%s.json", env)),
		filepath.Join(userDir, ".blago", "session.json"),
	}
	for _, path := range candidates {
		raw, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		var doc map[string]any
		if err := json.Unmarshal(raw, &doc); err != nil {
			continue
		}
		u := firstString(doc, "username", "account", "email")
		if userObj, okObj := doc["user"].(map[string]any); okObj && u == "" {
			u = firstString(userObj, "username", "email", "name")
		}
		c := firstString(doc, "coopname")
		if u != "" {
			return u, c, true
		}
		if firstString(doc, "token", "accessToken", "access_token", "jwt") != "" {
			return "member", c, true
		}
	}
	return "", "", false
}

func firstString(m map[string]any, keys ...string) string {
	for _, k := range keys {
		if v, ok := m[k]; ok && v != nil {
			if s := strings.TrimSpace(fmt.Sprint(v)); s != "" {
				return s
			}
		}
	}
	return ""
}

func (p *BlagoPlugin) StartUserBlagoLogin(ctx context.Context, userID, email, password, coopname, env string) (*LoginResult, error) {
	email = strings.TrimSpace(email)
	if email == "" || password == "" {
		return nil, errors.New("email и password обязательны")
	}
	if coopname == "" {
		coopname = "voskhod"
	}
	if env == "" {
		env = "production"
	}
	userDir := p.userBlagoDir(userID)
	if err := p.ensureBlagoConfig(userDir, coopname, env); err != nil {
		return nil, fmt.Errorf("init blago dir: %w", err)
	}

	p.cleanupExpiredLogins()

	ptyCtx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	args := []string{"login", "--env", env, "--email", email}
	cmd := exec.CommandContext(ptyCtx, p.blagoBin, args...)
	cmd.Dir = userDir
	cmd.Env = isolatedBlagoEnv(userDir)

	ptmx, err := pty.Start(cmd)
	if err != nil {
		cancel()
		return nil, fmt.Errorf("start blago login pty: %w", err)
	}

	sess := &pendingPTYLogin{
		id:        fmt.Sprintf("2fa-%d", time.Now().UnixNano()),
		userID:    userID,
		userDir:   userDir,
		coopname:  coopname,
		env:       env,
		cmd:       cmd,
		ptmx:      ptmx,
		cancel:    cancel,
		buf:       &bytes.Buffer{},
		done:      make(chan error, 1),
		createdAt: time.Now(),
	}

	go func() {
		tmp := make([]byte, 1024)
		for {
			n, rerr := ptmx.Read(tmp)
			if n > 0 {
				sess.mu.Lock()
				sess.buf.Write(tmp[:n])
				sess.mu.Unlock()
			}
			if rerr != nil {
				break
			}
		}
	}()

	go func() {
		sess.done <- cmd.Wait()
	}()

	deadline := time.Now().Add(20 * time.Second)
	sentPassword := false
	for time.Now().Before(deadline) {
		select {
		case werr := <-sess.done:
			_ = ptmx.Close()
			cancel()
			out := sess.snapshotOutput()
			if werr != nil {
				return nil, fmt.Errorf("blago login failed: %s", summarizeLoginOutput(out, werr))
			}
			return p.finalizeUserLogin(ctx, userID, userDir, email, coopname, env)
		case <-time.After(150 * time.Millisecond):
			out := strings.ToLower(sess.snapshotOutput())
			if !sentPassword && (strings.Contains(out, "password") || strings.Contains(out, "парол")) {
				_, _ = io.WriteString(ptmx, password+"\n")
				sentPassword = true
				continue
			}
			if sentPassword && looksLike2FAPrompt(out) {
				p.pendingMu.Lock()
				p.pendingLogins[sess.id] = sess
				p.pendingMu.Unlock()
				return &LoginResult{
					Status:      "2fa_required",
					ChallengeID: sess.id,
					Prompt:      "Введите код двухфакторной аутентификации (2FA)",
				}, nil
			}
		}
	}

	_ = ptmx.Close()
	cancel()
	return nil, fmt.Errorf("таймаут входа в Благорост: %s", summarizeLoginOutput(sess.snapshotOutput(), nil))
}

func (p *BlagoPlugin) SubmitUserBlago2FA(ctx context.Context, userID, challengeID, code string) (*LoginResult, error) {
	code = strings.TrimSpace(code)
	if challengeID == "" || code == "" {
		return nil, errors.New("challenge_id и code обязательны")
	}
	p.pendingMu.Lock()
	sess, ok := p.pendingLogins[challengeID]
	if ok {
		delete(p.pendingLogins, challengeID)
	}
	p.pendingMu.Unlock()
	if !ok || sess.userID != userID {
		return nil, errors.New("сессия 2FA истекла, начните вход заново")
	}
	defer func() {
		_ = sess.ptmx.Close()
		sess.cancel()
	}()

	if _, err := io.WriteString(sess.ptmx, code+"\n"); err != nil {
		return nil, fmt.Errorf("write 2fa code: %w", err)
	}

	select {
	case werr := <-sess.done:
		out := sess.snapshotOutput()
		if werr != nil {
			return nil, fmt.Errorf("ошибка 2FA: %s", summarizeLoginOutput(out, werr))
		}
		return p.finalizeUserLogin(ctx, userID, sess.userDir, "", sess.coopname, sess.env)
	case <-time.After(20 * time.Second):
		return nil, fmt.Errorf("таймаут проверки 2FA: %s", summarizeLoginOutput(sess.snapshotOutput(), nil))
	}
}

func (p *BlagoPlugin) finalizeUserLogin(ctx context.Context, userID, userDir, fallbackEmail, coopname, env string) (*LoginResult, error) {
	username, sessionCoop, ok := readBlagoSessionUsername(userDir, env)
	if !ok {
		return nil, fmt.Errorf("сессия Благороста не сохранилась в %s", userDir)
	}
	if sessionCoop != "" {
		coopname = sessionCoop
	}
	if username == "member" && fallbackEmail != "" {
		username = fallbackEmail
	}
	now := time.Now().UTC().Format(time.RFC3339)
	acct, err := p.store.UpsertUserAccount(ctx, UserAccount{
		UserID:        userID,
		BlagoUsername: username,
		BlagoCoopname: coopname,
		BlagoEnv:      env,
		BlagoDir:      userDir,
		SessionStatus: "active",
		LinkedAt:      now,
	})
	if err != nil {
		return nil, err
	}
	p.closeUserTransport(userID)
	p.TriggerUserSyncAsync(userID)
	return &LoginResult{
		Status:         "ok",
		Account:        acct,
		SyncInProgress: true,
	}, nil
}

func (p *BlagoPlugin) LogoutUser(ctx context.Context, userID string) error {
	p.closeUserTransport(userID)
	acct, err := p.store.GetUserAccount(ctx, userID)
	if err != nil {
		return err
	}
	if acct != nil && acct.BlagoDir != "" {
		for _, name := range []string{"session.production.json", "session.development.json", "session.json"} {
			_ = os.Remove(filepath.Join(acct.BlagoDir, ".blago", name))
		}
	}
	return p.store.MarkUserSessionStatus(ctx, userID, "unlinked")
}

func (p *BlagoPlugin) TriggerUserSyncAsync(userID string) bool {
	if !p.setSyncing(userID, true) {
		return false
	}
	go func() {
		defer p.setSyncing(userID, false)
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		_ = p.SyncUserBlago(ctx, userID)
	}()
	return true
}

func (p *BlagoPlugin) SyncUserBlago(ctx context.Context, userID string) error {
	tr, acct, err := p.getUserTransport(userID)
	if err != nil {
		return err
	}
	if err := tr.Pull(ctx, ""); err != nil {
		errMsg := err.Error()
		if strings.Contains(strings.ToLower(errMsg), "unauthorized") || strings.Contains(strings.ToLower(errMsg), "login") {
			_ = p.store.MarkUserSessionStatus(ctx, userID, "expired")
		}
		_ = p.store.UpdateUserAccess(ctx, userID, acct.AllowedProjectIDs, acct.AllowedComponentIDs, errMsg)
		return err
	}
	return p.indexUserBlagoDir(ctx, userID, acct.BlagoDir)
}

func (p *BlagoPlugin) indexUserBlagoDir(ctx context.Context, userID, blagoDir string) error {
	snap, err := ScanBlagoDir(blagoDir)
	if err != nil {
		_ = p.store.UpdateUserAccess(ctx, userID, nil, nil, err.Error())
		return err
	}
	projIDs := make([]string, 0, len(snap.Projects))
	compIDs := make([]string, 0, len(snap.Components))
	for _, proj := range snap.Projects {
		projIDs = append(projIDs, proj.BlagoID)
		_ = p.store.UpsertProject(ctx, proj)
	}
	for _, comp := range snap.Components {
		compIDs = append(compIDs, comp.BlagoID)
		_ = p.store.UpsertComponent(ctx, comp)
	}
	for _, art := range snap.Artifacts {
		_ = p.store.UpsertArtifact(ctx, art)
	}
	p.issuesMu.Lock()
	p.userIssues[userID] = snap.Issues
	p.issuesMu.Unlock()
	return p.store.UpdateUserAccess(ctx, userID, projIDs, compIDs, "")
}

func (p *BlagoPlugin) getIssuesForUser(userID string) []BlagoIssue {
	p.issuesMu.RLock()
	issues, ok := p.userIssues[userID]
	p.issuesMu.RUnlock()
	if ok {
		return issues
	}
	acct, err := p.store.GetUserAccount(context.Background(), userID)
	if err != nil || acct == nil || acct.BlagoDir == "" {
		return nil
	}
	snap, err := ScanBlagoDir(acct.BlagoDir)
	if err != nil {
		return nil
	}
	p.issuesMu.Lock()
	p.userIssues[userID] = snap.Issues
	p.issuesMu.Unlock()
	return snap.Issues
}

func (p *BlagoPlugin) getComponentIssues(ctx context.Context, userID, componentID string) []BlagoIssue {
	all := p.getIssuesForUser(userID)
	links := p.store.ListIssueLinksMap(ctx)
	out := make([]BlagoIssue, 0)
	for _, iss := range all {
		if iss.ComponentID != componentID {
			continue
		}
		if tid, ok := links[iss.ID]; ok {
			iss.SubtaskID = tid
		}
		out = append(out, iss)
	}
	return out
}

func (p *BlagoPlugin) CheckProjectAccess(ctx context.Context, userID, projectID string) (*UserAccount, error) {
	acct, err := p.store.GetUserAccount(ctx, userID)
	if err != nil {
		return nil, err
	}
	if acct == nil || acct.SessionStatus != "active" {
		return nil, errors.New("не выполнен вход в Благорост")
	}
	for _, id := range acct.AllowedProjectIDs {
		if id == projectID {
			return acct, nil
		}
	}
	return nil, fmt.Errorf("нет доступа к проекту #%s", projectID)
}

func (p *BlagoPlugin) CheckComponentAccess(ctx context.Context, userID, componentID string) (*UserAccount, error) {
	acct, err := p.store.GetUserAccount(ctx, userID)
	if err != nil {
		return nil, err
	}
	if acct == nil || acct.SessionStatus != "active" {
		return nil, errors.New("не выполнен вход в Благорост")
	}
	for _, id := range acct.AllowedComponentIDs {
		if id == componentID {
			return acct, nil
		}
	}
	return nil, fmt.Errorf("нет доступа к компоненту #%s", componentID)
}

func (p *BlagoPlugin) FilterProjectsForUser(acct *UserAccount, projects []Project) []Project {
	if acct == nil || acct.SessionStatus != "active" {
		return []Project{}
	}
	projSet := make(map[string]bool, len(acct.AllowedProjectIDs))
	for _, id := range acct.AllowedProjectIDs {
		projSet[id] = true
	}
	compSet := make(map[string]bool, len(acct.AllowedComponentIDs))
	for _, id := range acct.AllowedComponentIDs {
		compSet[id] = true
	}
	out := make([]Project, 0, len(projects))
	for _, pr := range projects {
		if !projSet[pr.BlagoID] {
			continue
		}
		if len(pr.Components) > 0 {
			filteredComps := make([]Component, 0, len(pr.Components))
			for _, c := range pr.Components {
				if compSet[c.BlagoID] {
					filteredComps = append(filteredComps, c)
				}
			}
			pr.Components = filteredComps
		}
		out = append(out, pr)
	}
	return out
}

func (s *pendingPTYLogin) snapshotOutput() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return stripANSI(s.buf.String())
}

func (p *BlagoPlugin) cleanupExpiredLogins() {
	p.pendingMu.Lock()
	defer p.pendingMu.Unlock()
	cutoff := time.Now().Add(-3 * time.Minute)
	for id, sess := range p.pendingLogins {
		if sess.createdAt.Before(cutoff) {
			_ = sess.ptmx.Close()
			sess.cancel()
			delete(p.pendingLogins, id)
		}
	}
}

func looksLike2FAPrompt(lowerOut string) bool {
	return strings.Contains(lowerOut, "2fa") ||
		strings.Contains(lowerOut, "totp") ||
		strings.Contains(lowerOut, "two-factor") ||
		strings.Contains(lowerOut, "verification code") ||
		strings.Contains(lowerOut, "authenticator") ||
		strings.Contains(lowerOut, "код")
}

func summarizeLoginOutput(out string, err error) string {
	lines := strings.Split(strings.TrimSpace(out), "\n")
	var clean []string
	for _, l := range lines {
		l = strings.TrimSpace(l)
		if l != "" && !strings.HasPrefix(strings.ToLower(l), "password:") {
			clean = append(clean, l)
		}
	}
	if len(clean) > 4 {
		clean = clean[len(clean)-4:]
	}
	msg := strings.Join(clean, " | ")
	if msg == "" && err != nil {
		return err.Error()
	}
	return msg
}
