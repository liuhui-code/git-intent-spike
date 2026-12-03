package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDynamicRepositoryRequiresExplicitPath(t *testing.T) {
	ctx := context.Background()
	m, err := newVisualManager(ctx, "", true)
	if err != nil {
		t.Fatal(err)
	}
	defer m.close()
	for _, path := range []string{"", ".", "relative/repo", t.TempDir(), filepath.Join(t.TempDir(), "missing")} {
		if _, err := m.openHistory(ctx, HistoryRequest{Worktree: path}); err == nil {
			t.Fatalf("history accepted missing or invalid repository %q", path)
		}
		if _, err := m.open(ctx, "conflicts", VisualRequest{Worktree: path}); err == nil {
			t.Fatalf("conflicts accepted missing or invalid repository %q", path)
		}
	}
	if len(m.sessions) != 0 {
		t.Fatal("invalid repository opened a session")
	}
}

func TestDynamicHistorySessionsKeepTheirRepository(t *testing.T) {
	ctx := context.Background()
	a, b := repoFixture(t), repoFixture(t)
	write(t, filepath.Join(a, "message.txt"), "repository A\n")
	mustGit(t, a, "commit", "-am", "A only")
	write(t, filepath.Join(b, "message.txt"), "repository B\n")
	mustGit(t, b, "commit", "-am", "B only")
	// A linked worktree can also be addressed directly, without a startup scope.
	linked := filepath.Join(t.TempDir(), "linked 中文 space")
	mustGit(t, a, "worktree", "add", "-b", "linked", linked)
	beforeA, beforeB := historyFingerprint(t, a), historyFingerprint(t, b)
	m, err := newVisualManager(ctx, "", true)
	if err != nil {
		t.Fatal(err)
	}
	defer m.close()
	var sessions []*visualSession
	for _, path := range []string{a, b, linked} {
		s, err := m.openHistory(ctx, HistoryRequest{Worktree: path, Path: "message.txt"})
		if err != nil {
			t.Fatal(err)
		}
		sessions = append(sessions, s)
		t.Logf("history fixture worktree=%q head=%s common=%q", s.result.Worktree, s.result.Head, s.common)
	}
	for i, s := range sessions {
		want, reject := "repository A", "repository B"
		if i == 1 {
			want, reject = reject, want
		}
		code, raw := viewHTTP(t, s, "POST", "browse", HistoryQuery{Kind: "detail", Commit: s.result.Head, Path: "message.txt"}, true, s.origin)
		if code != 200 || !strings.Contains(string(raw), want) || strings.Contains(string(raw), reject) {
			t.Fatalf("session read another repository: HTTP %d %s", code, raw)
		}
		r, err := m.result(ctx, s.result.SessionID, 0)
		if err != nil || r.Worktree != s.snapshot.Worktree || r.Head != s.history.anchor {
			t.Fatal("result lost repository identity", err)
		}
	}
	if historyFingerprint(t, a) != beforeA || historyFingerprint(t, b) != beforeB {
		t.Fatal("browsing changed a repository")
	}
	for _, root := range []string{a, b} {
		common := mustGit(t, root, "rev-parse", "--path-format=absolute", "--git-common-dir")
		if _, err := os.Stat(filepath.Join(common, "git-intent-visual")); !os.IsNotExist(err) {
			t.Fatal("history created metadata")
		}
	}
}

func TestDynamicConflictSaveUsesSessionRepositoryAndLock(t *testing.T) {
	ctx := context.Background()
	a, _ := visualFixture(t, "text")
	b, _ := visualFixture(t, "text")
	m, err := newVisualManager(ctx, "", true)
	if err != nil {
		t.Fatal(err)
	}
	defer m.close()
	sa, err := m.open(ctx, "conflicts", VisualRequest{Worktree: a})
	if err != nil {
		t.Fatal(err)
	}
	sb, err := m.open(ctx, "conflicts", VisualRequest{Worktree: b})
	if err != nil {
		t.Fatal(err)
	}
	beforeA := historyFingerprint(t, a)
	t.Logf("conflict fixtures A=%q head=%s B=%q head=%s", sa.result.Worktree, sa.result.Head, sb.result.Worktree, sb.result.Head)
	unlock, err := lockVisual(sa.common)
	if err != nil {
		t.Fatal(err)
	}
	defer unlock()
	// A's lock blocks A, including an already open panel, but must not block B.
	if _, err := m.open(ctx, "conflicts", VisualRequest{Worktree: a}); err == nil {
		t.Fatal("A lock ignored when opening")
	}
	saveA := VisualSubmission{SnapshotID: sa.snapshot.ID, Decision: "save", Resolutions: []VisualResolution{{Path: "message.txt", Content: "saved A\n"}}}
	if err := sa.submit(ctx, saveA); err == nil {
		t.Fatal("A lock ignored when saving")
	}
	indexB := mustGit(t, b, "ls-files", "--stage", "-z")
	saveB := VisualSubmission{SnapshotID: sb.snapshot.ID, Decision: "save", Resolutions: []VisualResolution{{Path: "message.txt", Content: "saved B\n"}}}
	if err := sb.submit(ctx, saveB); err != nil {
		t.Fatal(err)
	}
	if historyFingerprint(t, a) != beforeA {
		t.Fatal("saving B changed A")
	}
	if mustGit(t, b, "ls-files", "--stage", "-z") != indexB {
		t.Fatal("saving B staged changes")
	}
	unlock()
	beforeB := historyFingerprint(t, b)
	if err := sa.submit(ctx, saveA); err != nil {
		t.Fatal(err)
	}
	if historyFingerprint(t, b) != beforeB {
		t.Fatal("saving A changed B")
	}
	for _, item := range []struct {
		s    *visualSession
		want string
	}{{sa, "saved A\n"}, {sb, "saved B\n"}} {
		raw, err := os.ReadFile(filepath.Join(item.s.snapshot.Worktree, "message.txt"))
		if err != nil || string(raw) != item.want {
			t.Fatal("save targeted wrong repository", err)
		}
		r, err := m.result(ctx, item.s.result.SessionID, 0)
		if err != nil || r.Status != "completed" || !r.ContentCurrent {
			t.Fatal("result rechecked wrong repository", err)
		}
		record, err := os.ReadFile(r.RecordPath)
		if err != nil {
			t.Fatal(err)
		}
		var saved VisualResult
		if err := json.Unmarshal(record, &saved); err != nil || saved.Worktree != r.Worktree {
			t.Fatal("record stored wrong repository", err)
		}
	}
}
