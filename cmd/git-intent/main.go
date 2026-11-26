package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"time"
)

const usage = `git-intent: disposable local-remote spike (not a production Git manager)
  git-intent [-C repo] begin NAME WORKTREE PARENT
  git-intent [-C repo] sync | continue | undo-operation
  git-intent [-C repo] candidate BASE -- PATH...
  git-intent [-C repo] review
  git-intent [-C repo] validate -- EXECUTABLE ARG...
  git-intent [-C repo] status
  git-intent agent [-C repo] [-timeout 2m] ACTION [ARG...]
Task records live under the common Git directory. One task per fixture.
Go >=1.23; Git Town 24.2.0; Crit 0.24.0. No automatic push.
`

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if len(os.Args) > 1 && os.Args[1] == "agent" {
		code, err := runAgent(ctx, os.Args[2:], os.Stdout)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			code = 1
		}
		os.Exit(code)
	}
	if err := runCLI(ctx, os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
func runCLI(ctx context.Context, args []string) error {
	return runCLITo(ctx, args, os.Stdout)
}

type cliOptions struct {
	dir     string
	timeout time.Duration
	args    []string
}

func parseCLIArgs(args []string) (cliOptions, error) {
	fs := flag.NewFlagSet("git-intent", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	dir := fs.String("C", ".", "repository path")
	timeout := fs.Duration("timeout", 2*time.Minute, "maximum command duration (review may need longer)")
	err := fs.Parse(args)
	return cliOptions{*dir, *timeout, fs.Args()}, err
}

func runCLITo(ctx context.Context, args []string, out io.Writer) error {
	opts, err := parseCLIArgs(args)
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			_, err = fmt.Fprint(out, usage)
			return err
		}
		return err
	}
	args = opts.args
	if len(args) == 0 {
		_, err = fmt.Fprint(out, usage)
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, opts.timeout)
	defer cancel()
	a, err := openApp(ctx, opts.dir)
	if err != nil {
		return err
	}
	cmd, args := args[0], args[1:]
	if cmd == "status" {
		if len(args) != 0 {
			return fmt.Errorf("status takes no arguments")
		}
		if a.task.ID == "" {
			return fmt.Errorf("no active task")
		}
		return a.statusTo(out)
	}
	unlock, err := a.lock()
	if err != nil {
		return err
	}
	defer unlock()
	// Reload after taking the repository-wide lock.
	a, err = openApp(ctx, opts.dir)
	if err != nil {
		return err
	}
	if cmd != "begin" && a.task.ID == "" {
		return fmt.Errorf("no active task; use begin")
	}
	switch cmd {
	case "begin":
		if len(args) != 3 {
			return fmt.Errorf("begin NAME WORKTREE PARENT")
		}
		err = a.begin(args[0], args[1], args[2])
	case "candidate":
		if len(args) < 3 || args[1] != "--" {
			return fmt.Errorf("candidate BASE -- PATH...")
		}
		err = a.candidate(args[0], args[2:])
	case "validate":
		if len(args) < 2 || args[0] != "--" {
			return fmt.Errorf("validate -- EXECUTABLE ARG...")
		}
		err = a.validate(args[1:])
	case "sync", "continue", "undo-operation", "review":
		if len(args) != 0 {
			return fmt.Errorf("%s takes no arguments", cmd)
		}
		switch cmd {
		case "review":
			err = a.review()
		default:
			err = a.town(cmd)
		}
	default:
		return fmt.Errorf("unknown command %q\n%s", cmd, usage)
	}
	if err != nil {
		if a.task.ID != "" {
			a.task.LastError = err.Error()
			a.task.LastErrorTime = now()
			if cmd == "sync" && a.task.Operation == nil {
				a.task.State = "failed"
				a.task.Reason = "sync precondition failed; no sync was started"
			}
			if saveErr := a.save(); saveErr != nil {
				return fmt.Errorf("%v; cannot persist failure: %w", err, saveErr)
			}
		}
		return err
	}
	return a.statusTo(out)
}
func (a *App) begin(name, path, parent string) error {
	if a.task.ID != "" {
		return fmt.Errorf("task %s already exists; use a fresh fixture", a.task.ID)
	}
	if err := clean(a.ctx, a.dir); err != nil {
		return err
	}
	if _, err := git(a.ctx, a.dir, "symbolic-ref", "--quiet", "HEAD"); err != nil {
		return err
	}
	if _, err := git(a.ctx, a.dir, "check-ref-format", "--branch", parent); err != nil {
		return err
	}
	if _, err := git(a.ctx, a.dir, "rev-parse", "--verify", "refs/heads/"+parent+"^{commit}"); err != nil {
		return err
	}
	remote, err := localRemote(a.ctx, a.dir)
	if err != nil {
		return err
	}
	_ = remote
	worktree, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	// A task worktree must be outside the source tree and Git metadata.
	if within(a.dir, worktree) || within(filepath.Dir(a.store), worktree) {
		return fmt.Errorf("worktree must be outside source and Git directory")
	}
	if _, err := os.Lstat(worktree); !os.IsNotExist(err) {
		return fmt.Errorf("worktree path must not exist: %s", worktree)
	}
	start, err := git(a.ctx, a.dir, "rev-parse", "--verify", "HEAD^{commit}")
	if err != nil {
		return err
	}
	a.task = Task{Schema: 1, ID: id(), Name: name, Source: a.dir, Worktree: worktree, Parent: parent, Start: start, State: "executing", Created: now(), Platform: platform()}
	a.task.Branch = "intent/" + a.task.ID
	if err = a.save(); err != nil {
		return err
	}
	c := execute(a.ctx, a.dir, "git", "worktree", "add", "-b", a.task.Branch, worktree, start)
	a.task.Commands = append(a.task.Commands, c)
	if c.ExitCode != 0 {
		if e := a.finish("unknown", "worktree creation failed; inspect before retrying"); e != nil {
			return e
		}
		return fmt.Errorf("worktree creation exit %d: %s%s", c.ExitCode, c.Stdout, c.Stderr)
	}
	return a.finish("ready", "task worktree created; sync before freezing a candidate")
}
func within(root, path string) bool {
	rel, err := filepath.Rel(root, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}
func localRemote(ctx context.Context, dir string) (string, error) {
	remotes, err := git(ctx, dir, "remote")
	if err != nil {
		return "", err
	}
	if remotes != "origin" {
		return "", fmt.Errorf("spike requires exactly one local bare remote named origin")
	}
	urls, err := git(ctx, dir, "remote", "get-url", "--all", "origin")
	if err != nil {
		return "", err
	}
	pushes, err := git(ctx, dir, "remote", "get-url", "--push", "--all", "origin")
	if err != nil {
		return "", err
	}
	if urls != pushes || strings.Contains(urls, "\n") || !filepath.IsAbs(urls) {
		return "", fmt.Errorf("spike only accepts an absolute local origin path with identical push URL")
	}
	bare, err := git(ctx, urls, "rev-parse", "--is-bare-repository")
	if err != nil {
		return "", err
	}
	if bare != "true" {
		return "", fmt.Errorf("origin must be a local bare fixture")
	}
	return urls, nil
}
func (a *App) candidate(base string, paths []string) error {
	if err := a.identity(); err != nil {
		return err
	}
	if a.task.State == "executing" || a.task.State == "unknown" {
		return fmt.Errorf("task is unknown/interrupted; inspect evidence before further writes")
	}
	if a.task.Operation == nil || !a.task.Operation.Complete || a.task.Operation.Undone {
		return fmt.Errorf("a completed sync is required before freezing a candidate")
	}
	b, err := a.git("rev-parse", "--verify", "--end-of-options", base+"^{commit}")
	if err != nil {
		return err
	}
	u, err := a.git("ls-files", "--unmerged", "-z")
	if err != nil {
		return err
	}
	if u != "" {
		return fmt.Errorf("unmerged index entries: %q", u)
	}
	scope := map[string]bool{}
	for _, p := range paths {
		if p == "" || p == "." || filepath.IsAbs(p) || filepath.ToSlash(filepath.Clean(p)) != p || p == ".." || strings.HasPrefix(p, "../") || strings.Contains(p, "\\") || strings.EqualFold(strings.Split(p, "/")[0], ".git") {
			return fmt.Errorf("scope requires literal relative file paths: %q", p)
		}
		scope[p] = true
	}
	// Check committed differences as well as all staged, unstaged and untracked paths.
	for _, args := range [][]string{{"diff", "--name-only", "-z", b, "--"}, {"diff", "--cached", "--name-only", "-z", b, "--"}, {"ls-files", "--others", "--exclude-standard", "-z"}} {
		output, e := a.git(args...)
		if e != nil {
			return e
		}
		for _, p := range strings.Split(output, "\x00") {
			if p != "" && !scope[p] {
				return fmt.Errorf("outside candidate scope: %q", p)
			}
		}
	}
	// Unsupported index flags can hide working-tree changes from status.
	flags, err := a.git("ls-files", "-v", "-z")
	if err != nil {
		return err
	}
	for _, entry := range strings.Split(flags, "\x00") {
		if entry != "" && (entry[0] == 'S' || (entry[0] >= 'a' && entry[0] <= 'z')) {
			return fmt.Errorf("unsupported skip-worktree/assume-unchanged index flag: %q", entry)
		}
	}
	for _, p := range paths {
		if st, e := os.Lstat(filepath.Join(a.task.Worktree, p)); e == nil && st.IsDir() {
			return fmt.Errorf("scope must name files, not directories: %s", p)
		}
	}
	c, err := a.record(append([]string{"git", "--literal-pathspecs", "add", "--"}, paths...)...)
	if err != nil {
		return err
	}
	if c.ExitCode != 0 {
		return a.commandFailure(c)
	}
	diff, err := a.git("diff", "--cached", "--name-only", "-z")
	if err != nil {
		return err
	}
	if diff != "" {
		c, err = a.record("git", "commit", "-m", "git-intent candidate")
		if err != nil {
			return err
		}
		if c.ExitCode != 0 {
			return a.commandFailure(c)
		}
	}
	if err = clean(a.ctx, a.task.Worktree); err != nil {
		return err
	}
	head, err := a.git("rev-parse", "HEAD")
	if err != nil {
		return err
	}
	tree, err := a.git("rev-parse", head+"^{tree}")
	if err != nil {
		return err
	}
	bt, err := a.git("rev-parse", b+"^{tree}")
	if err != nil {
		return err
	}
	r := &Round{ID: id(), BaseRef: base, Base: b, BaseTree: bt, Candidate: head, Tree: tree, Paths: paths, ReviewState: "not_reviewed"}
	r.CandidateRef = "refs/git-intent/" + a.task.ID + "/" + r.ID
	c, err = a.record("git", "update-ref", r.CandidateRef, head, strings.Repeat("0", len(head)))
	if err != nil {
		return err
	}
	if c.ExitCode != 0 {
		return a.commandFailure(c)
	}
	a.task.Rounds = append(a.task.Rounds, r)
	if err = a.check(r); err != nil {
		if e := a.finish("review_stale", err.Error()); e != nil {
			return e
		}
		return err
	}
	return a.finish("awaiting_review", "candidate frozen; review and validation must target this round")
}
func (a *App) commandFailure(c Command) error {
	state := "failed"
	if c.ExitCode < 0 {
		state = "unknown"
	}
	reason := fmt.Sprintf("%q exit %d: %s%s", c.Argv, c.ExitCode, c.Stdout, c.Stderr)
	if err := a.finish(state, reason); err != nil {
		return err
	}
	return fmt.Errorf("%s", reason)
}
func (a *App) validate(argv []string) error {
	r := a.latest()
	if r == nil {
		return fmt.Errorf("freeze a candidate first")
	}
	if err := a.check(r); err != nil {
		return err
	}
	r.ValidationValid = false
	c, err := a.record(argv...)
	if err != nil {
		return err
	}
	r.Validation = &c
	if a.ctx.Err() != nil {
		return a.commandFailure(c)
	}
	if err = a.check(r); err != nil {
		if e := a.finish("review_stale", "validation changed candidate: "+err.Error()); e != nil {
			return e
		}
		return err
	}
	if c.ExitCode != 0 {
		return a.commandFailure(c)
	}
	r.ValidationValid = true
	return a.finish("awaiting_review", "validation passed for this candidate; Crit approval binding still required")
}
func (a *App) status() error {
	return a.statusTo(os.Stdout)
}
func (a *App) statusTo(out io.Writer) error {
	state, reason := a.task.State, a.task.Reason
	if state == "executing" {
		state = "unknown"
		reason = "operation active or interrupted; do not repeat it blindly"
	}
	if r := a.latest(); r != nil {
		if err := a.check(r); err != nil {
			state = "review_stale"
			reason = err.Error()
		}
	}
	return json.NewEncoder(out).Encode(struct {
		Task   Task   `json:"task"`
		State  string `json:"observed_state"`
		Reason string `json:"observed_reason"`
	}{a.task, state, reason})
}
