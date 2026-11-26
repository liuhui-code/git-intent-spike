package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func mustGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	s, e := git(context.Background(), dir, args...)
	if e != nil {
		t.Fatal(e)
	}
	return s
}
func write(t *testing.T, path, text string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), 0600); err != nil {
		t.Fatal(err)
	}
}
func fixture(t *testing.T) *App {
	t.Helper()
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_SYSTEM", os.DevNull)
	root := t.TempDir()
	repo := filepath.Join(root, "source 空格")
	if err := os.Mkdir(repo, 0700); err != nil {
		t.Fatal(err)
	}
	mustGit(t, repo, "init", "--initial-branch=main")
	mustGit(t, repo, "config", "user.name", "Fixture")
	mustGit(t, repo, "config", "user.email", "fixture@example.invalid")
	write(t, filepath.Join(repo, "message.txt"), "base\n")
	write(t, filepath.Join(repo, "other.txt"), "other\n")
	write(t, filepath.Join(repo, ".gitignore"), "ignored.txt\n")
	mustGit(t, repo, "add", "--", "message.txt", "other.txt", ".gitignore")
	mustGit(t, repo, "commit", "-m", "base")
	mustGit(t, repo, "clone", "--bare", repo, filepath.Join(root, "remote.git"))
	mustGit(t, repo, "remote", "add", "origin", filepath.Join(root, "remote.git"))
	mustGit(t, repo, "checkout", "-b", "feature")
	a, e := openApp(context.Background(), repo)
	if e != nil {
		t.Fatal(e)
	}
	if e = os.MkdirAll(a.store, 0700); e != nil {
		t.Fatal(e)
	}
	if e = a.begin("test", filepath.Join(root, "task 中文"), "main"); e != nil {
		t.Fatal(e)
	}
	return a
}
func frozen(t *testing.T) *App {
	t.Helper()
	a := fixture(t)
	// Core state tests supply a completed-operation record; real Git Town paths
	// are exercised separately by demo/run.py, never claimed by this helper.
	a.task.Operation = &Operation{ID: "core-test-only", Complete: true}
	write(t, filepath.Join(a.task.Worktree, "message.txt"), "candidate\n")
	if e := a.candidate("refs/heads/main", []string{"message.txt"}); e != nil {
		t.Fatal(e)
	}
	return a
}
func TestDirtyBeginPreservesState(t *testing.T) {
	for _, mode := range []string{"staged", "unstaged", "untracked"} {
		t.Run(mode, func(t *testing.T) {
			a := fixture(t)
			repo := a.dir
			path := filepath.Join(repo, "message.txt")
			if mode == "untracked" {
				path = filepath.Join(repo, "outside.txt")
			}
			write(t, path, "user content\n")
			if mode == "staged" {
				mustGit(t, repo, "add", "--", "message.txt")
			}
			before := mustGit(t, repo, "status", "--porcelain=v2", "-z", "--untracked-files=all")
			heads := mustGit(t, repo, "show-ref")
			a.task = Task{} // exercise dirty-start check independently of active-task check
			if e := a.begin("second", filepath.Join(t.TempDir(), "task"), "main"); e == nil {
				t.Fatal("accepted dirty start")
			}
			if before != mustGit(t, repo, "status", "--porcelain=v2", "-z", "--untracked-files=all") || heads != mustGit(t, repo, "show-ref") {
				t.Fatal("dirty start altered Git state")
			}
			b, _ := os.ReadFile(path)
			if string(b) != "user content\n" {
				t.Fatal("user file lost")
			}
		})
	}
}
func TestActiveTaskAndLock(t *testing.T) {
	a := fixture(t)
	if e := a.begin("second", filepath.Join(t.TempDir(), "task"), "main"); e == nil {
		t.Fatal("accepted second task")
	}
	release, e := a.lock()
	if e != nil {
		t.Fatal(e)
	}
	defer release()
	if _, e = a.lock(); e == nil {
		t.Fatal("accepted concurrent mutation")
	}
}
func TestStaleCandidate(t *testing.T) {
	cases := map[string]func(*testing.T, *App){
		"worktree": func(t *testing.T, a *App) { write(t, filepath.Join(a.task.Worktree, "message.txt"), "changed\n") },
		"index_only": func(t *testing.T, a *App) {
			p := filepath.Join(a.task.Worktree, "message.txt")
			write(t, p, "staged\n")
			mustGit(t, a.task.Worktree, "add", "--", "message.txt")
			write(t, p, "candidate\n")
		},
		"untracked": func(t *testing.T, a *App) { write(t, filepath.Join(a.task.Worktree, "outside.txt"), "new\n") },
		"candidate_ref": func(t *testing.T, a *App) {
			mustGit(t, a.task.Worktree, "update-ref", a.latest().CandidateRef, a.task.Start)
		},
		"base_ref": func(t *testing.T, a *App) {
			mustGit(t, a.task.Worktree, "update-ref", "refs/heads/main", a.latest().Candidate)
		},
		"hidden_index_flag": func(t *testing.T, a *App) {
			mustGit(t, a.task.Worktree, "update-index", "--assume-unchanged", "message.txt")
			write(t, filepath.Join(a.task.Worktree, "message.txt"), "hidden\n")
		},
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			a := frozen(t)
			if e := a.check(a.latest()); e != nil {
				t.Fatal(e)
			}
			change(t, a)
			if e := a.check(a.latest()); e == nil {
				t.Fatal("accepted stale candidate")
			}
		})
	}
}
func TestScopeAndIgnoredFiles(t *testing.T) {
	a := fixture(t)
	a.task.Operation = &Operation{Complete: true}
	write(t, filepath.Join(a.task.Worktree, "ignored.txt"), "preserve\n")
	write(t, filepath.Join(a.task.Worktree, "new file 中文.txt"), "included\n")
	write(t, filepath.Join(a.task.Worktree, "outside.txt"), "outside\n")
	if e := a.candidate("main", []string{"new file 中文.txt"}); e == nil {
		t.Fatal("accepted outside file")
	}
	if e := os.Remove(filepath.Join(a.task.Worktree, "outside.txt")); e != nil {
		t.Fatal(e)
	}
	if e := a.candidate("main", []string{"new file 中文.txt"}); e != nil {
		t.Fatal(e)
	}
	if mustGit(t, a.task.Worktree, "show", a.latest().Candidate+":new file 中文.txt") != "included" {
		t.Fatal("new file omitted")
	}
	b, e := os.ReadFile(filepath.Join(a.task.Worktree, "ignored.txt"))
	if e != nil || string(b) != "preserve\n" {
		t.Fatal("ignored file lost")
	}
}
func TestOutsideIndexCannotLeakIntoCandidate(t *testing.T) {
	a := fixture(t)
	a.task.Operation = &Operation{Complete: true}
	p := filepath.Join(a.task.Worktree, "other.txt")
	write(t, p, "staged outside\n")
	mustGit(t, a.task.Worktree, "add", "--", "other.txt")
	write(t, p, "other\n")
	write(t, filepath.Join(a.task.Worktree, "message.txt"), "allowed\n")
	before := mustGit(t, a.task.Worktree, "write-tree")
	if e := a.candidate("main", []string{"message.txt"}); e == nil {
		t.Fatal("staged outside scope committed")
	}
	if before != mustGit(t, a.task.Worktree, "write-tree") {
		t.Fatal("rejection changed index")
	}
}
func TestValidationFailureMutationAndArgv(t *testing.T) {
	t.Setenv("GIT_INTENT_TEST_HELPER", "1")
	for _, mode := range []string{"pass", "fail", "mutate"} {
		t.Run(mode, func(t *testing.T) {
			a := frozen(t)
			arg := "literal spaces 中文 `never executed` $(also literal) \"quote\""
			err := a.validate([]string{os.Args[0], "-test.run=TestProcessHelper", "--", mode, arg})
			if mode == "pass" {
				if err != nil || !a.latest().ValidationValid || !strings.Contains(a.latest().Validation.Stdout, arg) {
					t.Fatalf("argv/pass failure: %v", err)
				}
			} else if err == nil || a.latest().ValidationValid {
				t.Fatal("bad validation accepted")
			}
			if a.task.State == "verified" {
				t.Fatal("validation alone became approval")
			}
		})
	}
}
func TestProcessHelper(t *testing.T) {
	if os.Getenv("GIT_INTENT_TEST_HELPER") != "1" {
		return
	}
	args := os.Args
	for len(args) > 0 && args[0] != "--" {
		args = args[1:]
	}
	if len(args) < 3 {
		os.Exit(8)
	}
	switch args[1] {
	case "sleep":
		time.Sleep(10 * time.Second)
	case "fail":
		os.Exit(7)
	case "mutate":
		if os.WriteFile("message.txt", []byte("test mutation\n"), 0600) != nil {
			os.Exit(9)
		}
	}
	os.Stdout.WriteString(args[2])
	os.Exit(0)
}
func TestMissingProcessAndCorruptRecord(t *testing.T) {
	a := fixture(t)
	c := execute(a.ctx, a.task.Worktree, filepath.Join(t.TempDir(), "missing tool"))
	if c.ExitCode != -1 {
		t.Fatal(c)
	}
	write(t, filepath.Join(a.store, "task.json"), "{bad")
	if _, e := openApp(a.ctx, a.dir); e == nil {
		t.Fatal("accepted corrupt record")
	}
}
func TestProcessTimeout(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Nanosecond)
	defer cancel()
	c := execute(ctx, t.TempDir(), "git", "--version")
	if c.ExitCode != -1 {
		t.Fatal("timeout reported success")
	}
}

func TestMissingDependencyPersistsFailure(t *testing.T) {
	a := fixture(t)
	t.Setenv("GIT_INTENT_TOWN", filepath.Join(t.TempDir(), "missing-town"))
	if err := runCLI(context.Background(), []string{"-C", a.dir, "sync"}); err == nil {
		t.Fatal("missing dependency accepted")
	}
	loaded, err := openApp(context.Background(), a.dir)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.task.State != "failed" || loaded.task.LastError == "" || loaded.task.Operation != nil {
		t.Fatal("precondition failure was not preserved")
	}
}
func TestInterruptedValidationRemainsUnknown(t *testing.T) {
	a := frozen(t)
	t.Setenv("GIT_INTENT_TEST_HELPER", "1")
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	a.ctx = ctx
	if err := a.validate([]string{os.Args[0], "-test.run=TestProcessHelper", "--", "sleep", "literal"}); err == nil {
		t.Fatal("interruption accepted")
	}
	if a.task.State != "unknown" || a.latest().ValidationValid {
		t.Fatalf("interruption state: %s", a.task.State)
	}
	a.ctx = context.Background()
	if err := a.check(a.latest()); err != nil {
		t.Fatal("interruption unexpectedly changed candidate", err)
	}
}
