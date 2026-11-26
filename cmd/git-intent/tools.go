package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

func tool(name, env string) (string, error) {
	p := os.Getenv(env)
	if p == "" {
		p = name
	}
	p, err := exec.LookPath(p)
	if err != nil {
		return "", fmt.Errorf("missing %s: %w", name, err)
	}
	return filepath.Abs(p)
}
func (a *App) townTool() (string, error) {
	p, err := tool("git-town", "GIT_INTENT_TOWN")
	if err != nil {
		return "", err
	}
	c := execute(a.ctx, a.task.Worktree, p, "--version")
	if c.ExitCode != 0 || strings.TrimSpace(c.Stdout) != "Git Town 24.2.0" {
		return "", fmt.Errorf("requires Git Town 24.2.0; got %s%s", c.Stdout, c.Stderr)
	}
	return p, nil
}
func (a *App) snapshot() (Snapshot, error) {
	var s Snapshot
	var err error
	if _, err = localRemote(a.ctx, a.task.Worktree); err != nil {
		return s, err
	}
	if s.Heads, err = a.git("for-each-ref", "--format=%(refname) %(objectname)", "refs/heads/"); err != nil {
		return s, err
	}
	if s.Worktrees, err = a.git("worktree", "list", "--porcelain", "-z"); err != nil {
		return s, err
	}
	for _, entry := range strings.Split(s.Worktrees, "\x00") {
		if strings.HasPrefix(entry, "worktree ") {
			if err = clean(a.ctx, strings.TrimPrefix(entry, "worktree ")); err != nil {
				return s, err
			}
		}
	}
	if s.Remote, err = a.git("ls-remote", "origin"); err != nil {
		return s, err
	}
	s.Config, err = a.git("config", "--local", "--null", "--list")
	return s, err
}
func (a *App) townIdentity(p string) (string, error) {
	var identity strings.Builder
	for _, args := range [][]string{{"status", "show"}, {"runlog"}} {
		c := execute(a.ctx, a.task.Worktree, append([]string{p}, args...)...)
		if c.ExitCode != 0 {
			return "", fmt.Errorf("cannot identify Git Town operation: %s%s", c.Stdout, c.Stderr)
		}
		identity.WriteString(c.Stdout)
		identity.WriteString(c.Stderr)
	}
	return hash(identity.String()), nil
}
func (a *App) town(action string) error {
	if err := a.identity(); err != nil {
		return err
	}
	p, err := a.townTool()
	if err != nil {
		return err
	}
	if _, err = localRemote(a.ctx, a.task.Worktree); err != nil {
		return err
	}
	op := a.task.Operation
	switch action {
	case "sync":
		if op != nil {
			return fmt.Errorf("sync already attempted; inspect task instead of repeating it")
		}
		if _, err = a.snapshot(); err != nil {
			return err
		}
		pending := execute(a.ctx, a.task.Worktree, p, "status", "--pending")
		if pending.ExitCode != 0 || strings.TrimSpace(pending.Stdout) != "" {
			return fmt.Errorf("Git Town has a pending or unreadable operation: %s%s", pending.Stdout, pending.Stderr)
		}
		c, e := a.record(p, "set-parent", a.task.Parent, "--non-interactive")
		if e != nil {
			return e
		}
		if c.ExitCode != 0 {
			return a.commandFailure(c)
		}
		before, e := a.snapshot()
		if e != nil {
			return e
		}
		op = &Operation{ID: id(), Before: before}
		a.task.Operation = op
	case "continue":
		if op == nil || op.Complete || a.task.State != "awaiting_conflict" {
			return fmt.Errorf("no recorded conflict to continue")
		}
		identity, e := a.townIdentity(p)
		if e != nil {
			return e
		}
		if identity != op.TownIdentity {
			return fmt.Errorf("Git Town operation changed; refusing continue")
		}
		unmerged, e := a.git("ls-files", "--unmerged", "-z")
		if e != nil {
			return e
		}
		if unmerged != "" {
			return fmt.Errorf("resolve and stage unmerged paths first: %q", unmerged)
		}
		remote, e := a.git("ls-remote", "origin")
		if e != nil {
			return e
		}
		if remote != op.Before.Remote {
			return fmt.Errorf("remote changed since sync; preserve state")
		}
	case "undo-operation":
		if op == nil || !op.Complete || op.Undone {
			return fmt.Errorf("no completed Git Town operation eligible for undo")
		}
		current, e := a.snapshot()
		if e != nil {
			return e
		}
		if current != op.After {
			return fmt.Errorf("state differs from operation end; undo refused, preserving later changes")
		}
		identity, e := a.townIdentity(p)
		if e != nil {
			return e
		}
		if identity != op.TownIdentity {
			return fmt.Errorf("Git Town operation identity changed; undo refused")
		}
	}
	args := []string{p, action}
	if action == "sync" {
		args = append(args, "--no-push", "--non-interactive")
	}
	if action == "undo-operation" {
		args = []string{p, "undo", "--non-interactive"}
	}
	c, err := a.record(args...)
	if err != nil {
		return err
	}
	remote, err := a.git("ls-remote", "origin")
	if err != nil {
		return err
	}
	if remote != op.Before.Remote {
		if e := a.finish("unknown", "remote refs changed during operation"); e != nil {
			return e
		}
		return fmt.Errorf("remote refs changed; no success reported")
	}
	identity, err := a.townIdentity(p)
	if err != nil {
		return err
	}
	op.TownIdentity = identity
	unmerged, err := a.git("ls-files", "--unmerged", "-z")
	if err != nil {
		return err
	}
	if unmerged != "" && action != "undo-operation" {
		if err = a.finish("awaiting_conflict", fmt.Sprintf("Git Town exit %d; unmerged index entries: %q", c.ExitCode, unmerged)); err != nil {
			return err
		}
		return fmt.Errorf("sync paused: resolve and stage conflicts, then run continue")
	}
	if c.ExitCode != 0 {
		return a.commandFailure(c)
	}
	after, err := a.snapshot()
	if err != nil {
		return err
	}
	if action == "undo-operation" {
		if after.Heads != op.Before.Heads || after.Worktrees != op.Before.Worktrees {
			if e := a.finish("unknown", "undo returned success but local branches/worktrees differ from recorded start"); e != nil {
				return e
			}
			return fmt.Errorf("undo postcondition mismatch")
		}
		op.Undone = true
		return a.finish("operation_undone", "only the recorded Git Town operation restored; fetched tracking refs and ignored files are outside this claim")
	}
	pending := execute(a.ctx, a.task.Worktree, p, "status", "--pending")
	if pending.ExitCode != 0 || strings.TrimSpace(pending.Stdout) != "" {
		return fmt.Errorf("Git Town result still pending or unreadable")
	}
	// The configured parent must actually be integrated, independently of exit code.
	ancestor := execute(a.ctx, a.task.Worktree, "git", "merge-base", "--is-ancestor", "refs/heads/"+a.task.Parent, "HEAD")
	if ancestor.ExitCode != 0 {
		return a.commandFailure(ancestor)
	}
	op.After = after
	op.Complete = true
	return a.finish("awaiting_candidate", "sync completed; clean worktrees, parent ancestry and unchanged local remote refs checked")
}
func (a *App) review() error {
	r := a.latest()
	if r == nil {
		return fmt.Errorf("freeze a candidate first")
	}
	if err := a.check(r); err != nil {
		return err
	}
	p, err := tool("crit", "GIT_INTENT_CRIT")
	if err != nil {
		return err
	}
	version := execute(a.ctx, a.task.Worktree, p, "--version")
	if version.ExitCode != 0 || !strings.HasPrefix(version.Stdout, "crit v0.24.0 ") {
		return fmt.Errorf("requires Crit 0.24.0; got %s%s", version.Stdout, version.Stderr)
	}
	c, err := a.record(p, "review", "--range", r.Base+".."+r.Candidate, "--output", filepath.Join(a.store, "crit", r.ID))
	if err != nil {
		return err
	}
	r.Review = &c
	if match := regexp.MustCompile(`session ([a-f0-9]{12})`).FindStringSubmatch(c.Stderr); len(match) == 2 {
		r.CritSession = match[1]
	}
	if a.ctx.Err() != nil {
		r.ReviewState = "failed_or_interrupted"
		return a.commandFailure(c)
	}
	if err = a.check(r); err != nil {
		r.ReviewState = "stale"
		if e := a.finish("review_stale", err.Error()); e != nil {
			return e
		}
		return err
	}
	if c.ExitCode != 0 {
		r.ReviewState = "failed_or_interrupted"
		return a.commandFailure(c)
	}
	// Crit's documented finish contract gives approval but no immutable finish-focus
	// identity. A UI focus switch can change what was reviewed. Do not infer approval
	// for our candidate from exit 0, empty comments, or the hook/CLI approval line.
	r.ReviewState = "feedback_collected_binding_blocked"
	return a.finish("review_binding_blocked", "Crit feedback captured in review.stdout; exact finish base/candidate binding is unproven, so verified is unavailable in this spike")
}
