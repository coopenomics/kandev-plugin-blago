package internal

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"sync"
)

type queuedOp struct {
	ctx  context.Context
	fn   func(context.Context) error
	done chan error
}

// CLITransport runs `blago` CLI sequentially in an isolated per-user workspace (HOME=workDir).
type CLITransport struct {
	blagoBin string
	workDir  string
	queue    chan queuedOp
	stopOnce sync.Once
	stopCh   chan struct{}
	wg       sync.WaitGroup
}

func NewCLITransport(blagoBin, workDir string) *CLITransport {
	if blagoBin == "" {
		blagoBin = "blago"
	}
	t := &CLITransport{
		blagoBin: blagoBin,
		workDir:  workDir,
		queue:    make(chan queuedOp, 64),
		stopCh:   make(chan struct{}),
	}
	t.wg.Add(1)
	go t.worker()
	return t
}

func (t *CLITransport) worker() {
	defer t.wg.Done()
	for {
		select {
		case <-t.stopCh:
			return
		case op := <-t.queue:
			if op.ctx.Err() != nil {
				op.done <- op.ctx.Err()
				continue
			}
			op.done <- op.fn(op.ctx)
		}
	}
}

func (t *CLITransport) Close() {
	t.stopOnce.Do(func() {
		close(t.stopCh)
		t.wg.Wait()
	})
}

func (t *CLITransport) enqueue(ctx context.Context, fn func(context.Context) error) error {
	done := make(chan error, 1)
	select {
	case <-t.stopCh:
		return fmt.Errorf("blago transport closed")
	case <-ctx.Done():
		return ctx.Err()
	case t.queue <- queuedOp{ctx: ctx, fn: fn, done: done}:
	}
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		return ctx.Err()
	}
}

func isolatedBlagoEnv(workDir string) []string {
	base := os.Environ()
	out := make([]string, 0, len(base)+3)
	for _, kv := range base {
		if strings.HasPrefix(kv, "HOME=") {
			continue
		}
		out = append(out, kv)
	}
	if workDir != "" {
		out = append(out, "HOME="+workDir)
	}
	out = append(out, "NO_COLOR=1", "TERM=dumb")
	return out
}

func (t *CLITransport) runCLI(ctx context.Context, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, t.blagoBin, args...)
	cmd.Dir = t.workDir
	cmd.Env = isolatedBlagoEnv(t.workDir)
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	if err := cmd.Run(); err != nil {
		return out.String(), fmt.Errorf("blago %s: %w (%s)", strings.Join(args, " "), err, strings.TrimSpace(out.String()))
	}
	return out.String(), nil
}

func (t *CLITransport) Pull(ctx context.Context, target string) error {
	return t.enqueue(ctx, func(opCtx context.Context) error {
		args := []string{"pull"}
		if strings.TrimSpace(target) != "" {
			args = append(args, strings.TrimSpace(target))
		}
		_, err := t.runCLI(opCtx, args...)
		return err
	})
}

func (t *CLITransport) CreateIssue(ctx context.Context, componentID, title, desc string) (string, error) {
	var raw string
	err := t.enqueue(ctx, func(opCtx context.Context) error {
		args := []string{"create", "issue", "--set-self", componentID, title}
		if strings.TrimSpace(desc) != "" {
			args = append(args, desc)
		}
		out, err := t.runCLI(opCtx, args...)
		raw = out
		return err
	})
	return strings.TrimSpace(raw), err
}

func (t *CLITransport) DeleteIssue(ctx context.Context, target string) error {
	target = strings.TrimSpace(target)
	if target == "" {
		return fmt.Errorf("empty issue delete target")
	}
	return t.enqueue(ctx, func(opCtx context.Context) error {
		_, err := t.runCLI(opCtx, "del", "issue", "--force", target)
		return err
	})
}

func (t *CLITransport) CreateRequirement(ctx context.Context, parentID, title, desc string) (string, error) {
	var raw string
	err := t.enqueue(ctx, func(opCtx context.Context) error {
		args := []string{"create", "req", parentID, title}
		if strings.TrimSpace(desc) != "" {
			args = append(args, desc)
		}
		out, err := t.runCLI(opCtx, args...)
		raw = out
		if err != nil {
			return err
		}
		_, err = t.runCLI(opCtx, "push")
		return err
	})
	return strings.TrimSpace(raw), err
}

func (t *CLITransport) Run(ctx context.Context, fn func(opCtx context.Context, runCLI func(args ...string) (string, error)) error) error {
	return t.enqueue(ctx, func(opCtx context.Context) error {
		return fn(opCtx, func(args ...string) (string, error) {
			return t.runCLI(opCtx, args...)
		})
	})
}

func (t *CLITransport) PushPaths(ctx context.Context, targets []string) error {
	if len(targets) == 0 {
		return nil
	}
	return t.enqueue(ctx, func(opCtx context.Context) error {
		_, _ = t.runCLI(opCtx, "remove", "--all")
		if _, err := t.runCLI(opCtx, append([]string{"add"}, targets...)...); err != nil {
			return err
		}
		if _, err := t.runCLI(opCtx, "push"); err != nil {
			_, _ = t.runCLI(opCtx, append([]string{"remove"}, targets...)...)
			return err
		}
		return nil
	})
}
