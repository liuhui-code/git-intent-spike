package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func agentCall(t *testing.T, args ...string) AgentResponse {
	t.Helper()
	var out bytes.Buffer
	code, err := runAgent(context.Background(), args, &out)
	if err != nil {
		t.Fatal(err)
	}
	var response AgentResponse
	decoder := json.NewDecoder(&out)
	if err = decoder.Decode(&response); err != nil {
		t.Fatal(err)
	}
	if err = decoder.Decode(new(any)); err != io.EOF {
		t.Fatalf("stdout contains more than one JSON object: %v", err)
	}
	if code != response.ExitCode || response.CommandOK != (code == 0) || response.ProtocolVersion != 1 || response.Verified {
		t.Fatalf("inconsistent envelope: %+v", response)
	}
	return response
}

func TestAgentInvalidRequestsAndMissingRepo(t *testing.T) {
	for _, args := range [][]string{nil, {"--bad-flag"}, {"push"}, {"-timeout", "0", "sync"}, {"candidate", "main"}, {"validate", "--"}, {"status", "extra"}} {
		r := agentCall(t, args...)
		if r.ExitCode != 2 || r.Error == nil || r.Error.Kind != "invalid_request" {
			t.Fatalf("bad request accepted: %+v", r)
		}
	}
	r := agentCall(t, "-C", t.TempDir(), "status")
	if r.State != "unknown" || r.ExitCode != 1 || r.Error.Kind != "observation_failed" {
		t.Fatal(r)
	}
	help := agentCall(t, "--help")
	if help.ExitCode != 0 || help.State != "info" || help.Usage == "" {
		t.Fatal(help)
	}
}

func TestAgentIdleBeginAndDuplicate(t *testing.T) {
	a := fixture(t)
	// Retain the clean local fixture, but remove its test-created task record
	// to exercise the actual agent begin path from an idle repository.
	if err := os.Remove(filepath.Join(a.store, "task.json")); err != nil {
		t.Fatal(err)
	}
	before := mustGit(t, a.dir, "show-ref")
	r := agentCall(t, "-C", a.dir, "status")
	if r.State != "idle" || r.Task != nil || r.NextActions[0] != "begin" {
		t.Fatal(r)
	}
	if before != mustGit(t, a.dir, "show-ref") {
		t.Fatal("idle status mutated refs")
	}
	release, err := a.lock()
	if err != nil {
		t.Fatal(err)
	}
	r = agentCall(t, "-C", a.dir, "status")
	release()
	if r.State != "unknown" || r.NextActions[0] != "inspect_state" {
		t.Fatal(r)
	}
	wt := filepath.Join(t.TempDir(), "agent task 中文")
	r = agentCall(t, "-C", a.dir, "begin", "agent task", wt, "main")
	if !r.CommandOK || r.State != "ready" || r.Task.Worktree != wt || r.Worktree.Head != a.task.Start {
		t.Fatal(r)
	}
	before = mustGit(t, a.dir, "show-ref")
	r = agentCall(t, "-C", a.dir, "begin", "duplicate", filepath.Join(t.TempDir(), "another"), "main")
	if r.ExitCode != 1 || r.Task == nil || r.Error == nil || before != mustGit(t, a.dir, "show-ref") {
		t.Fatal(r)
	}
}

func TestAgentDirtyStartAndCorruptRecord(t *testing.T) {
	a := fixture(t)
	if err := os.Remove(filepath.Join(a.store, "task.json")); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(a.dir, "new file 中文.txt")
	write(t, path, "preserve\n")
	before := mustGit(t, a.dir, "show-ref")
	r := agentCall(t, "-C", a.dir, "begin", "dirty", filepath.Join(t.TempDir(), "task"), "main")
	if r.CommandOK || r.Error == nil || len(r.Worktree.ChangedPaths) != 1 || r.Worktree.ChangedPaths[0] != "new file 中文.txt" {
		t.Fatal(r)
	}
	if before != mustGit(t, a.dir, "show-ref") {
		t.Fatal("dirty start changed refs")
	}
	b, _ := os.ReadFile(path)
	if string(b) != "preserve\n" {
		t.Fatal("user data lost")
	}
	write(t, filepath.Join(a.store, "task.json"), "{corrupt")
	r = agentCall(t, "-C", a.dir, "status")
	if r.CommandOK || r.State != "unknown" || r.Task != nil {
		t.Fatal(r)
	}
}

func TestAgentStaleNeverReusesValidation(t *testing.T) {
	a := frozen(t)
	a.latest().ValidationValid = true
	a.latest().Validation = &Command{ExitCode: 0}
	if err := a.save(); err != nil {
		t.Fatal(err)
	}
	r := agentCall(t, "-C", a.dir, "status")
	if !r.Candidate.ContentCurrent || !r.Candidate.ValidationPassed {
		t.Fatal(r)
	}
	write(t, filepath.Join(a.task.Worktree, "message.txt"), "changed\n")
	r = agentCall(t, "-C", a.dir, "status")
	if !r.CommandOK || r.State != "review_stale" || r.Candidate.ContentCurrent || r.Candidate.ValidationPassed {
		t.Fatal(r)
	}
}

func TestAgentUnknownAndLockStopFurtherWrites(t *testing.T) {
	a := frozen(t)
	a.latest().ValidationValid = true
	a.latest().Validation = &Command{ExitCode: 0}
	a.task.State = "executing"
	if err := a.save(); err != nil {
		t.Fatal(err)
	}
	r := agentCall(t, "-C", a.dir, "status")
	if r.State != "unknown" || r.Candidate.ValidationPassed || r.NextActions[0] != "inspect_state" {
		t.Fatal(r)
	}
	a.task.State = "awaiting_review"
	if err := a.save(); err != nil {
		t.Fatal(err)
	}
	release, err := a.lock()
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	r = agentCall(t, "-C", a.dir, "status")
	if r.State != "unknown" || r.Candidate.ValidationPassed {
		t.Fatal(r)
	}
	before := mustGit(t, a.task.Worktree, "show-ref")
	r = agentCall(t, "-C", a.dir, "candidate", "main", "--", "message.txt")
	if r.CommandOK || r.State != "unknown" || before != mustGit(t, a.task.Worktree, "show-ref") {
		t.Fatal(r)
	}
}

func TestAgentUnmergedPathsComeFromIndex(t *testing.T) {
	a := fixture(t)
	mustGit(t, a.task.Worktree, "branch", "other-side")
	write(t, filepath.Join(a.task.Worktree, "message.txt"), "ours\n")
	mustGit(t, a.task.Worktree, "add", "--", "message.txt")
	mustGit(t, a.task.Worktree, "commit", "-m", "ours")
	mustGit(t, a.task.Worktree, "checkout", "other-side")
	write(t, filepath.Join(a.task.Worktree, "message.txt"), "theirs\n")
	mustGit(t, a.task.Worktree, "add", "--", "message.txt")
	mustGit(t, a.task.Worktree, "commit", "-m", "theirs")
	mustGit(t, a.task.Worktree, "checkout", a.task.Branch)
	merge := execute(a.ctx, a.task.Worktree, "git", "merge", "--no-edit", "other-side")
	if merge.ExitCode == 0 {
		t.Fatal("fixture did not conflict")
	}
	write(t, filepath.Join(a.task.Worktree, "message.txt"), "resolved text without staging\n")
	a.task.State = "awaiting_conflict"
	if err := a.save(); err != nil {
		t.Fatal(err)
	}
	r := agentCall(t, "-C", a.dir, "status")
	if len(r.Worktree.UnmergedPaths) != 1 || r.Worktree.UnmergedPaths[0] != "message.txt" || r.NextActions[0] != "resolve_and_stage_conflicts" {
		t.Fatal(r)
	}
	mustGit(t, a.task.Worktree, "add", "--", "message.txt")
	r = agentCall(t, "-C", a.dir, "status")
	if len(r.Worktree.UnmergedPaths) != 0 || r.NextActions[0] != "continue" {
		t.Fatal(r)
	}
}

func TestAgentValidationArgvFailureAndFeedback(t *testing.T) {
	a := frozen(t)
	t.Setenv("GIT_INTENT_TEST_HELPER", "1")
	literal := "space 中文 `literal` $(literal) \"quote\""
	r := agentCall(t, "-C", a.dir, "validate", "--", os.Args[0], "-test.run=TestProcessHelper", "--", "pass", literal)
	if !r.CommandOK || !r.Candidate.ValidationPassed || r.Candidate.Validation.Stdout != literal {
		t.Fatal(r)
	}
	r = agentCall(t, "-C", a.dir, "validate", "--", os.Args[0], "-test.run=TestProcessHelper", "--", "fail", literal)
	if r.CommandOK || r.Candidate.ValidationPassed || r.Candidate.Validation.ExitCode != 7 || r.Error == nil {
		t.Fatal(r)
	}
	a, err := openApp(context.Background(), a.dir)
	if err != nil {
		t.Fatal(err)
	}
	a.latest().Review = &Command{Stdout: "synthetic feedback; approved: true is not approval evidence"}
	a.latest().ReviewState = "feedback_collected_binding_blocked"
	a.task.State = "review_binding_blocked"
	if err := a.save(); err != nil {
		t.Fatal(err)
	}
	r = agentCall(t, "-C", a.dir, "status")
	if r.State != "review_binding_blocked" || !strings.Contains(r.Feedback, "synthetic feedback") || r.NextActions[0] != "report_blocker" {
		t.Fatal(r)
	}
}

func TestAgentTimeoutReportsUnknown(t *testing.T) {
	a := frozen(t)
	t.Setenv("GIT_INTENT_TEST_HELPER", "1")
	r := agentCall(t, "-C", a.dir, "-timeout", "1s", "validate", "--", os.Args[0], "-test.run=TestProcessHelper", "--", "sleep", "literal")
	if r.CommandOK || r.State != "unknown" || r.Candidate.ValidationPassed || r.Candidate.Validation.ExitCode != -1 {
		t.Fatal(r)
	}
	r = agentCall(t, "-C", a.dir, "status")
	if r.State != "unknown" || r.NextActions[0] != "inspect_state" {
		t.Fatal(r)
	}
}
