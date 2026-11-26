package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// AgentResponse is a single command result, not an approval or a workflow runner.
type AgentResponse struct {
	ProtocolVersion int             `json:"protocol_version"`
	Action          string          `json:"action"`
	CommandOK       bool            `json:"command_ok"`
	ExitCode        int             `json:"exit_code"`
	State           string          `json:"state"`
	Reason          string          `json:"reason"`
	Task            *AgentTask      `json:"task"`
	Worktree        *AgentWorktree  `json:"worktree"`
	Candidate       *AgentCandidate `json:"candidate"`
	Feedback        string          `json:"feedback"`
	NextActions     []string        `json:"next_actions"`
	Verified        bool            `json:"verified"`
	Error           *AgentError     `json:"error"`
	Usage           string          `json:"usage,omitempty"`
}
type AgentError struct {
	Kind    string `json:"kind"`
	Message string `json:"message"`
}
type AgentTask struct {
	ID            string `json:"task_id"`
	Worktree      string `json:"worktree"`
	Branch        string `json:"branch"`
	Start         string `json:"start_head_oid"`
	RecordedState string `json:"recorded_state"`
	RecordPath    string `json:"record_path"`
}
type AgentWorktree struct {
	Head          string   `json:"head_commit_oid"`
	Clean         bool     `json:"clean"`
	ChangedPaths  []string `json:"changed_paths"`
	UnmergedPaths []string `json:"unmerged_paths"`
}
type AgentCandidate struct {
	RoundID          string   `json:"round_id"`
	BaseRef          string   `json:"review_base_ref"`
	Base             string   `json:"review_base_commit_oid"`
	BaseTree         string   `json:"review_base_tree_oid"`
	Commit           string   `json:"candidate_commit_oid"`
	Tree             string   `json:"candidate_tree_oid"`
	Paths            []string `json:"paths"`
	ContentCurrent   bool     `json:"content_current"`
	ValidationPassed bool     `json:"validation_passed"`
	Validation       *Command `json:"validation"`
	ReviewState      string   `json:"review_state"`
	CritSession      string   `json:"crit_session"`
}

func runAgent(ctx context.Context, args []string, out io.Writer) (int, error) {
	result := AgentResponse{ProtocolVersion: 1, State: "unknown", NextActions: []string{}}
	opts, err := parseCLIArgs(args)
	if errors.Is(err, flag.ErrHelp) {
		result.State, result.Usage = "info", "git-intent agent [-C REPO] [-timeout 2m] ACTION [ARG...]\n"+usage
	} else {
		if len(opts.args) > 0 {
			result.Action = opts.args[0]
		}
		if err == nil {
			err = agentRequestError(opts)
		}
		if err != nil {
			result.ExitCode = 2
			result.Error = &AgentError{"invalid_request", err.Error()}
		} else {
			// Reuse each existing operation exactly once. Only status has an idle
			// result before begin; observation below handles that without a write.
			if result.Action != "status" {
				err = runCLITo(ctx, args, io.Discard)
			}
			if err != nil {
				result.ExitCode = 1
				result.Error = &AgentError{"operation_failed", err.Error()}
			}
			// An interrupted action may have cancelled its context. Fresh, bounded
			// read-only observation is allowed; the action itself is never retried.
			readCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
			observeErr := result.observe(readCtx, opts.dir)
			cancel()
			if observeErr != nil {
				result.ExitCode, result.State = 1, "unknown"
				result.Reason = observeErr.Error()
				if result.Candidate != nil {
					result.Candidate.ValidationPassed = false
				}
				if result.Error == nil {
					result.Error = &AgentError{"observation_failed", observeErr.Error()}
				}
			}
			result.NextActions = agentNextActions(result)
		}
	}
	result.CommandOK = result.ExitCode == 0
	// Always false until the documented Crit approval binding is implemented.
	if err := json.NewEncoder(out).Encode(result); err != nil {
		return 1, err
	}
	return result.ExitCode, nil
}

func agentRequestError(opts cliOptions) error {
	if opts.timeout <= 0 {
		return fmt.Errorf("timeout must be positive")
	}
	if len(opts.args) == 0 {
		return fmt.Errorf("missing action; see git-intent agent --help")
	}
	args := opts.args[1:]
	switch opts.args[0] {
	case "begin":
		if len(args) == 3 {
			return nil
		}
	case "candidate":
		if len(args) >= 3 && args[1] == "--" {
			return nil
		}
	case "validate":
		if len(args) >= 2 && args[0] == "--" {
			return nil
		}
	case "status", "sync", "continue", "review", "undo-operation":
		if len(args) == 0 {
			return nil
		}
	default:
		return fmt.Errorf("unsupported action %q", opts.args[0])
	}
	return fmt.Errorf("invalid arguments for %s; see git-intent agent --help", opts.args[0])
}

func (r *AgentResponse) observe(ctx context.Context, dir string) error {
	a, err := openApp(ctx, dir)
	if err != nil {
		return err
	}
	_, lockErr := os.Stat(filepath.Join(a.store, "lock"))
	if lockErr != nil && !os.IsNotExist(lockErr) {
		return lockErr
	}
	if a.task.ID == "" {
		r.State, r.Reason = "idle", "no task exists; begin only in an authorized disposable local-remote fixture"
		if lockErr == nil {
			r.State, r.Reason = "unknown", "repository is locked even though no task record exists; inspect before writes"
		}
		r.Worktree, err = readAgentWorktree(ctx, a.dir)
		return err
	}
	r.Task = &AgentTask{a.task.ID, a.task.Worktree, a.task.Branch, a.task.Start, a.task.State, filepath.Join(a.store, "task.json")}
	if err := a.identity(); err != nil {
		return err
	}
	r.Worktree, err = readAgentWorktree(ctx, a.task.Worktree)
	if err != nil {
		return err
	}
	r.State, r.Reason = a.task.State, a.task.Reason
	if round := a.latest(); round != nil {
		current := a.check(round) == nil
		if ctx.Err() != nil {
			return ctx.Err()
		}
		passed := current && round.ValidationValid && round.Validation != nil && round.Validation.ExitCode == 0
		r.Candidate = &AgentCandidate{round.ID, round.BaseRef, round.Base, round.BaseTree, round.Candidate, round.Tree, round.Paths, current, passed, round.Validation, round.ReviewState, round.CritSession}
		if round.Review != nil {
			r.Feedback = round.Review.Stdout
		}
		if !current {
			r.State, r.Reason = "review_stale", "current Git content or review refs differ from the frozen candidate"
		}
	}
	if a.task.State == "executing" || a.task.State == "unknown" || lockErr == nil {
		r.State, r.Reason = "unknown", "operation active, interrupted, or locked; inspect state and processes before further writes"
		if r.Candidate != nil {
			r.Candidate.ValidationPassed = false
		}
	}
	return nil
}

func readAgentWorktree(ctx context.Context, dir string) (*AgentWorktree, error) {
	facts := &AgentWorktree{ChangedPaths: []string{}, UnmergedPaths: []string{}}
	var err error
	facts.Head, err = git(ctx, dir, "rev-parse", "--verify", "HEAD^{commit}")
	if err != nil {
		return nil, err
	}
	status, err := git(ctx, dir, "status", "--porcelain=v2", "-z", "--untracked-files=all", "--ignore-submodules=none")
	if err != nil {
		return nil, err
	}
	facts.Clean = status == ""
	unmerged, err := git(ctx, dir, "ls-files", "--unmerged", "-z")
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	for _, record := range strings.Split(unmerged, "\x00") {
		if _, path, ok := strings.Cut(record, "\t"); ok && !seen[path] {
			facts.UnmergedPaths = append(facts.UnmergedPaths, path)
			seen[path] = true
		}
	}
	seen = map[string]bool{}
	for _, args := range [][]string{{"diff", "--name-only", "-z", "HEAD", "--"}, {"diff", "--cached", "--name-only", "-z", "HEAD", "--"}, {"ls-files", "--others", "--exclude-standard", "-z"}} {
		paths, err := git(ctx, dir, args...)
		if err != nil {
			return nil, err
		}
		for _, path := range strings.Split(paths, "\x00") {
			if path != "" && !seen[path] {
				facts.ChangedPaths = append(facts.ChangedPaths, path)
				seen[path] = true
			}
		}
	}
	sort.Strings(facts.UnmergedPaths)
	sort.Strings(facts.ChangedPaths)
	return facts, nil
}

func agentNextActions(r AgentResponse) []string {
	if r.State == "unknown" {
		return []string{"inspect_state"}
	}
	if r.State == "awaiting_conflict" && r.Worktree != nil {
		if len(r.Worktree.UnmergedPaths) > 0 {
			return []string{"resolve_and_stage_conflicts", "continue"}
		}
		return []string{"continue"}
	}
	if r.Error != nil {
		return []string{"inspect_error"}
	}
	switch r.State {
	case "idle":
		if r.Worktree != nil && !r.Worktree.Clean {
			return []string{"inspect_changes"}
		}
		return []string{"begin"}
	case "ready":
		return []string{"sync"}
	case "awaiting_candidate", "review_stale":
		return []string{"candidate"}
	case "awaiting_review":
		if r.Candidate != nil && !r.Candidate.ValidationPassed {
			return []string{"validate", "review"}
		}
		return []string{"review"}
	case "review_binding_blocked":
		return []string{"report_blocker"}
	case "operation_undone":
		return []string{"report_result"}
	default:
		return []string{"inspect_state"}
	}
}
