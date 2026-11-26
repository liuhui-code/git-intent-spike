package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

type Command struct {
	Time     string   `json:"time"`
	Cwd      string   `json:"cwd"`
	Argv     []string `json:"argv"`
	ExitCode int      `json:"exit_code"`
	Stdout   string   `json:"stdout"`
	Stderr   string   `json:"stderr"`
}
type Round struct {
	ID              string   `json:"round_id"`
	BaseRef         string   `json:"review_base_ref"`
	Base            string   `json:"review_base_commit_oid"`
	BaseTree        string   `json:"review_base_tree_oid"`
	Candidate       string   `json:"candidate_commit_oid"`
	Tree            string   `json:"candidate_tree_oid"`
	CandidateRef    string   `json:"candidate_ref"`
	Paths           []string `json:"paths"`
	Validation      *Command `json:"validation,omitempty"`
	ValidationValid bool     `json:"validation_valid"`
	Review          *Command `json:"review,omitempty"`
	ReviewState     string   `json:"review_state"`
	CritSession     string   `json:"crit_session,omitempty"`
}
type Snapshot struct {
	Heads     string `json:"local_heads"`
	Worktrees string `json:"worktrees"`
	Remote    string `json:"remote_refs"`
	Config    string `json:"local_config"`
}
type Operation struct {
	ID           string   `json:"operation_record_id"`
	TownIdentity string   `json:"git_town_identity"`
	Before       Snapshot `json:"before"`
	After        Snapshot `json:"after"`
	Complete     bool     `json:"complete"`
	Undone       bool     `json:"undone"`
}
type Task struct {
	Schema        int        `json:"schema"`
	ID            string     `json:"task_id"`
	Name          string     `json:"name"`
	Source        string     `json:"source"`
	Worktree      string     `json:"worktree"`
	Branch        string     `json:"branch"`
	Parent        string     `json:"parent"`
	Start         string     `json:"start_head_oid"`
	State         string     `json:"state"`
	Reason        string     `json:"reason"`
	Created       string     `json:"created"`
	Platform      string     `json:"platform"`
	Commands      []Command  `json:"commands"`
	Rounds        []*Round   `json:"rounds"`
	Operation     *Operation `json:"operation,omitempty"`
	LastError     string     `json:"last_error,omitempty"`
	LastErrorTime string     `json:"last_error_time,omitempty"`
}
type App struct {
	ctx        context.Context
	dir, store string
	task       Task
}

func now() string { return time.Now().UTC().Format(time.RFC3339Nano) }
func id() string {
	var b [12]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b[:])
}
func hash(s string) string { h := sha256.Sum256([]byte(s)); return hex.EncodeToString(h[:]) }
func execute(ctx context.Context, dir string, argv ...string) Command {
	c := Command{Time: now(), Cwd: dir, Argv: argv, ExitCode: -1}
	if len(argv) == 0 {
		c.Stderr = "missing executable"
		return c
	}
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	cmd.Dir = dir
	// No shell, no prompts; no implicit stash. Preserve caller's other environment.
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "GIT_MERGE_AUTOEDIT=no", "GIT_TOWN_INTERACTIVE=false", "CRIT_NO_UPDATE_CHECK=1")
	var out, errout bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errout
	err := cmd.Run()
	c.Stdout = out.String()
	c.Stderr = errout.String()
	if err == nil {
		c.ExitCode = 0
	} else if e, ok := err.(*exec.ExitError); ok {
		c.ExitCode = e.ExitCode()
	} else {
		c.Stderr += err.Error()
	}
	if ctx.Err() != nil {
		c.ExitCode = -1
		c.Stderr += "\n" + ctx.Err().Error()
	}
	return c
}
func git(ctx context.Context, dir string, args ...string) (string, error) {
	c := execute(ctx, dir, append([]string{"git"}, args...)...)
	if c.ExitCode != 0 {
		return "", fmt.Errorf("git %q exit %d: %s%s", args, c.ExitCode, c.Stdout, c.Stderr)
	}
	return strings.TrimRight(c.Stdout, "\r\n"), nil
}
func (a *App) git(args ...string) (string, error) { return git(a.ctx, a.task.Worktree, args...) }
func openApp(ctx context.Context, dir string) (*App, error) {
	root, err := git(ctx, dir, "rev-parse", "--show-toplevel")
	if err != nil {
		return nil, err
	}
	common, err := git(ctx, root, "rev-parse", "--path-format=absolute", "--git-common-dir")
	if err != nil {
		return nil, err
	}
	a := &App{ctx: ctx, dir: root, store: filepath.Join(common, "git-intent")}
	data, err := os.ReadFile(filepath.Join(a.store, "task.json"))
	if err == nil {
		if err = json.Unmarshal(data, &a.task); err != nil {
			return nil, fmt.Errorf("corrupt task record; preserve it: %w", err)
		}
		if a.task.Schema != 1 || a.task.ID == "" || a.task.Worktree == "" {
			return nil, fmt.Errorf("unsupported or incomplete task record")
		}
	} else if !os.IsNotExist(err) {
		return nil, err
	}
	return a, nil
}
func (a *App) save() error {
	data, err := json.MarshalIndent(a.task, "", "  ")
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(a.store, "task-*.tmp")
	if err != nil {
		return err
	}
	name := f.Name()
	defer os.Remove(name)
	if _, err = f.Write(append(data, '\n')); err != nil {
		f.Close()
		return err
	}
	if err = f.Sync(); err != nil {
		f.Close()
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	return os.Rename(name, filepath.Join(a.store, "task.json"))
}
func (a *App) lock() (func(), error) {
	if err := os.MkdirAll(a.store, 0700); err != nil {
		return nil, err
	}
	p := filepath.Join(a.store, "lock")
	if err := os.Mkdir(p, 0700); err != nil {
		return nil, fmt.Errorf("task locked (possibly interrupted); inspect status before manual recovery: %w", err)
	}
	return func() { _ = os.Remove(p) }, nil
}
func (a *App) record(argv ...string) (Command, error) {
	a.task.State = "executing"
	a.task.Reason = "command in progress; interruption leaves result unknown"
	if err := a.save(); err != nil {
		return Command{}, err
	}
	c := execute(a.ctx, a.task.Worktree, argv...)
	a.task.Commands = append(a.task.Commands, c)
	a.task.State = "unknown"
	a.task.Reason = "command result needs postcondition checks"
	if err := a.save(); err != nil {
		return c, err
	}
	return c, nil
}
func (a *App) finish(state, reason string) error {
	a.task.State = state
	a.task.Reason = reason
	return a.save()
}
func (a *App) latest() *Round {
	if len(a.task.Rounds) == 0 {
		return nil
	}
	return a.task.Rounds[len(a.task.Rounds)-1]
}
func clean(ctx context.Context, dir string) error {
	s, err := git(ctx, dir, "status", "--porcelain=v2", "-z", "--untracked-files=all", "--ignore-submodules=none")
	if err != nil {
		return err
	}
	if s != "" {
		return fmt.Errorf("workspace has changes (NUL records shown as lines):\n%s", strings.ReplaceAll(s, "\x00", "\n"))
	}
	for _, name := range []string{"MERGE_HEAD", "rebase-merge", "rebase-apply", "CHERRY_PICK_HEAD", "REVERT_HEAD", "sequencer"} {
		p, err := git(ctx, dir, "rev-parse", "--git-path", name)
		if err != nil {
			return err
		}
		if !filepath.IsAbs(p) {
			p = filepath.Join(dir, p)
		}
		if _, err = os.Stat(p); err == nil {
			return fmt.Errorf("unfinished Git operation: %s", name)
		} else if !os.IsNotExist(err) {
			return err
		}
	}
	flags, err := git(ctx, dir, "ls-files", "-v", "-z")
	if err != nil {
		return err
	}
	for _, entry := range strings.Split(flags, "\x00") {
		if entry != "" && (entry[0] == 'S' || (entry[0] >= 'a' && entry[0] <= 'z')) {
			return fmt.Errorf("unsupported skip-worktree/assume-unchanged flag: %q", entry)
		}
	}
	return nil
}
func (a *App) identity() error {
	common, err := a.git("rev-parse", "--path-format=absolute", "--git-common-dir")
	if err != nil {
		return err
	}
	if filepath.Clean(filepath.Join(common, "git-intent")) != filepath.Clean(a.store) {
		return fmt.Errorf("task worktree belongs to a different repository")
	}
	b, err := a.git("symbolic-ref", "--quiet", "--short", "HEAD")
	if err != nil {
		return err
	}
	if b != a.task.Branch {
		return fmt.Errorf("task branch changed: %s", b)
	}
	return nil
}
func (a *App) check(r *Round) error {
	if err := a.identity(); err != nil {
		return err
	}
	if err := clean(a.ctx, a.task.Worktree); err != nil {
		return err
	}
	for _, v := range [][2]string{{"HEAD^{commit}", r.Candidate}, {r.CandidateRef + "^{commit}", r.Candidate}, {r.BaseRef + "^{commit}", r.Base}, {r.Candidate + "^{tree}", r.Tree}, {r.Base + "^{tree}", r.BaseTree}} {
		actual, err := a.git("rev-parse", "--verify", v[0])
		if err != nil {
			return err
		}
		if actual != v[1] {
			return fmt.Errorf("review stale: %s moved (%s != %s)", v[0], actual, v[1])
		}
	}
	return nil
}
func platform() string { return runtime.GOOS + "/" + runtime.GOARCH }
