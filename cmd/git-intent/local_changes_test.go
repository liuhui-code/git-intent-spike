package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestCanceledLocalBrowseKeepsSessionUsable(t *testing.T) {
	for _, deadline := range []bool{false, true} {
		t.Run(map[bool]string{false: "cancelled", true: "deadline"}[deadline], func(t *testing.T) {
			root := repoFixture(t)
			write(t, filepath.Join(root, "message.txt"), "first\n")
			_, s := openLocal(t, root, "")
			q := localQuery(s, s.history.local.changes[0])
			ctx, cancel := context.WithCancel(context.Background())
			want := context.Canceled
			if deadline {
				cancel()
				ctx, cancel = context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
				want = context.DeadlineExceeded
			} else {
				cancel()
			}
			defer cancel()
			if _, err := s.localDetail(ctx, q); !errors.Is(err, want) {
				t.Fatalf("interrupted read: %v, want %v", err, want)
			}
			result, err := s.manager.result(context.Background(), s.result.SessionID, 0)
			if err != nil || result.Status != "awaiting_user" || result.ContentCurrent {
				t.Fatalf("cancelled read ended session: %+v %v", result, err)
			}
			data, err := s.localDetail(context.Background(), q)
			if err != nil || data.NewContent != "first\n" {
				t.Fatal("fresh read cannot continue", data.NewContent, err)
			}
			// Cancellation must not mask a real external edit on the next read.
			write(t, filepath.Join(root, "message.txt"), "other\n")
			if _, err = s.localDetail(context.Background(), q); err == nil {
				t.Fatal("external edit accepted")
			}
			result, _ = s.manager.result(context.Background(), s.result.SessionID, 0)
			if result.Status != "stale" {
				t.Fatal(result.Status)
			}
		})
	}
}

func openLocal(t *testing.T, root, path string) (*visualManager, *visualSession) {
	t.Helper()
	m, err := newVisualManager(context.Background(), "", true)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(m.close)
	s, err := m.openChanges(context.Background(), ChangesRequest{Worktree: root, Path: path, TaskID: "same-ai-local"})
	if err != nil {
		t.Fatal(err)
	}
	return m, s
}
func localQuery(s *visualSession, c LocalChange) HistoryQuery {
	return HistoryQuery{Kind: "local_detail", Area: c.Area, Path: c.Path, SnapshotID: s.result.SnapshotID}
}
func gitFileHashes(t *testing.T, root string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(filepath.Join(root, ".git"), func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		b, e := os.ReadFile(path)
		if e != nil {
			return e
		}
		relative, e := filepath.Rel(root, path)
		if e != nil {
			return e
		}
		out[relative] = hash(string(b))
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}
func TestLocalChangesComparisonsAndReadOnly(t *testing.T) {
	root := repoFixture(t)
	write(t, filepath.Join(root, "delete.txt"), "delete me\n")
	mustGit(t, root, "add", "delete.txt")
	mustGit(t, root, "commit", "-m", "deletable")
	write(t, filepath.Join(root, "message.txt"), "staged\n")
	mustGit(t, root, "add", "message.txt")
	write(t, filepath.Join(root, "message.txt"), "working\n")
	mustGit(t, root, "mv", "other.txt", "改名 space.txt")
	if err := os.Remove(filepath.Join(root, "delete.txt")); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(root, "新增 space.txt"), "new content\n")
	write(t, filepath.Join(root, "empty.txt"), "")
	write(t, filepath.Join(root, "binary.dat"), "a\x00b")
	write(t, filepath.Join(root, ".gitignore"), "ignored.txt\n")
	write(t, filepath.Join(root, "ignored.txt"), "private ignored content\n")
	metadata := gitFileHashes(t, root)
	_, s := openLocal(t, root, "")
	expected := map[string][2]string{
		"staged/message.txt":     {"base\n", "staged\n"},
		"unstaged/message.txt":   {"staged\n", "working\n"},
		"staged/改名 space.txt":    {"other\n", "other\n"},
		"unstaged/delete.txt":    {"delete me\n", ""},
		"untracked/新增 space.txt": {"", "new content\n"},
		"untracked/empty.txt":    {"", ""},
	}
	seen := map[string]bool{}
	for _, c := range s.history.local.changes {
		if c.Path == "ignored.txt" {
			t.Fatal("ignored file exposed")
		}
		code, body := viewHTTP(t, s, "POST", "browse", localQuery(s, c), true, s.origin)
		if code != 200 {
			t.Fatal(code, string(body))
		}
		var d HistoryData
		if err := json.Unmarshal(body, &d); err != nil {
			t.Fatal(err)
		}
		k := c.Area + "/" + c.Path
		seen[k] = true
		if want, ok := expected[k]; ok && (d.OldContent != want[0] || d.NewContent != want[1]) {
			t.Fatalf("%s got %q -> %q", k, d.OldContent, d.NewContent)
		}
		if c.Path == "binary.dat" && (!strings.Contains(d.Note, "二进制") || strings.Contains(string(body), "a\\u0000b") || len(d.LocalLineAnchors) > 0) {
			t.Fatal("binary data treated as source text")
		}
		if c.Path == "empty.txt" && (d.OldExists || !d.NewExists || len(d.LocalLineAnchors) > 0) {
			t.Fatal("empty new file lost its existence")
		}
		if c.Path == "delete.txt" && (!d.OldExists || d.NewExists) {
			t.Fatal("deleted file incorrectly exists")
		}
		if c.Path == "改名 space.txt" && (d.LocalSelection.OldPath != "other.txt" || d.Patch != "") {
			t.Fatal("rename identity or unchanged content lost")
		}
		if d.LocalSelection == nil || d.Commit != nil || d.LocalSelection.SnapshotID != s.result.SnapshotID {
			t.Fatal("local content masquerades as historical commit")
		}
	}
	for k := range expected {
		if !seen[k] {
			t.Fatal("missing local comparison", k)
		}
	}
	if err := s.submitHistory(context.Background(), historySubmission{Decision: "close"}); err != nil {
		t.Fatal(err)
	}
	if s.result.RecordPath != "" || s.result.LocalSelection != nil || s.result.RepositoryChanged || s.result.IndexChanged {
		t.Fatal("closing changed repository or returned selection")
	}
	if !reflect.DeepEqual(metadata, gitFileHashes(t, root)) {
		t.Fatal("browsing modified Git metadata (including index/objects/refs)")
	}
	t.Logf("head=%s content_identity=%s comparisons=%d", s.result.Head, s.result.SnapshotID, len(s.history.local.changes))
}
func TestLocalChangesCleanUnbornAndLiteralScope(t *testing.T) {
	root := repoFixture(t)
	_, clean := openLocal(t, root, "")
	if len(clean.history.local.changes) != 0 {
		t.Fatal("clean repository is not empty")
	}
	if err := clean.submitHistory(context.Background(), historySubmission{Decision: "select", LocalSelection: &LocalSelection{SnapshotID: clean.result.SnapshotID, Area: "unstaged", Path: "message.txt"}}); err == nil {
		t.Fatal("selected unchanged file")
	}
	write(t, filepath.Join(root, "[literal].txt"), "literal\n")
	write(t, filepath.Join(root, "l.txt"), "not selected\n")
	_, literal := openLocal(t, root, "[literal].txt")
	if len(literal.history.local.changes) != 1 || literal.history.local.changes[0].Path != "[literal].txt" {
		t.Fatal("pathspec glob escaped scope")
	}
	unborn := t.TempDir()
	mustGit(t, unborn, "init", "--initial-branch=main")
	write(t, filepath.Join(unborn, "new.txt"), "index\n")
	mustGit(t, unborn, "add", "new.txt")
	write(t, filepath.Join(unborn, "new.txt"), "work\n")
	_, s := openLocal(t, unborn, "")
	if s.result.Head != "" || len(s.history.local.changes) != 2 {
		t.Fatal("unborn repository requires fake HEAD")
	}
	for _, c := range s.history.local.changes {
		d, err := s.localDetail(context.Background(), localQuery(s, c))
		if err != nil {
			t.Fatal(err)
		}
		if c.Area == "staged" && (d.OldExists || d.NewContent != "index\n") {
			t.Fatal("unborn staged comparison wrong")
		}
	}
}
func TestLocalChangesRejectSpoofingAndUnsupportedFiles(t *testing.T) {
	root := repoFixture(t)
	write(t, filepath.Join(root, "message.txt"), "working\n")
	_, s := openLocal(t, root, "")
	c := s.history.local.changes[0]
	for _, q := range []HistoryQuery{{Kind: "detail", Area: c.Area, Path: c.Path, SnapshotID: s.result.SnapshotID}, {Kind: "local_detail", Area: c.Area, Path: c.Path, SnapshotID: "forged"}, {Kind: "local_detail", Area: "staged", Path: c.Path, SnapshotID: s.result.SnapshotID}, {Kind: "local_detail", Area: c.Area, Path: "../outside", SnapshotID: s.result.SnapshotID}} {
		if _, err := s.localDetail(context.Background(), q); err == nil {
			t.Fatal("invalid local comparison accepted", q)
		}
	}
	if err := s.submitHistory(context.Background(), historySubmission{Decision: "comment", LineComments: []HistoryLineComment{{Commit: s.result.Head, Path: c.Path, Body: "not a historical line"}}}); err == nil {
		t.Fatal("local content accepted as historical line comment")
	}
	if err := s.submitHistory(context.Background(), historySubmission{Decision: "select", Selection: &HistorySelection{Commit: s.result.Head}}); err == nil {
		t.Fatal("local panel accepted historical selection")
	}
	if _, err := s.manager.openChanges(context.Background(), ChangesRequest{Worktree: root, Path: "../escape"}); err == nil {
		t.Fatal("unsafe file filter accepted")
	}
	write(t, filepath.Join(root, "oversized.txt"), strings.Repeat("x", visualFileLimit+1))
	if _, err := captureLocal(context.Background(), root, ""); err == nil {
		t.Fatal("unbounded working file accepted")
	}
	if _, err := captureLocal(context.Background(), root, "message.txt"); err != nil {
		t.Fatal("unrelated file prevented bounded scope", err)
	}
	if err := os.Symlink(filepath.Join(root, "message.txt"), filepath.Join(root, "link.txt")); err == nil {
		if _, err := captureLocal(context.Background(), root, "link.txt"); err == nil {
			t.Fatal("followed symlink")
		}
	}
}
func TestLocalChangesDetectExternalStateAndRecheckResult(t *testing.T) {
	for _, kind := range []string{"working", "index", "head", "untracked", "after_return", "unknown"} {
		t.Run(kind, func(t *testing.T) {
			root := repoFixture(t)
			write(t, filepath.Join(root, "message.txt"), "first\n")
			_, s := openLocal(t, root, "")
			c := s.history.local.changes[0]
			if kind == "after_return" || kind == "unknown" {
				if err := s.submitHistory(context.Background(), historySubmission{Decision: "select", LocalSelection: &LocalSelection{Area: c.Area, Path: c.Path, SnapshotID: s.result.SnapshotID, WorkingHash: "forged"}}); err != nil {
					t.Fatal(err)
				}
				if s.result.LocalSelection.WorkingHash != hash("first\n") || s.result.Selection != nil {
					t.Fatal("returned unverified identity")
				}
			}
			switch kind {
			case "working", "after_return":
				write(t, filepath.Join(root, "message.txt"), "other\n") // same status and byte length
			case "index":
				mustGit(t, root, "add", "message.txt")
			case "head":
				mustGit(t, root, "commit", "--allow-empty", "-m", "new HEAD")
			case "untracked":
				write(t, filepath.Join(root, "new.txt"), "outside edit\n")
			case "unknown":
				if err := os.Rename(filepath.Join(root, ".git"), filepath.Join(root, ".git-off")); err != nil {
					t.Fatal(err)
				}
			}
			if kind != "after_return" && kind != "unknown" {
				code, _ := viewHTTP(t, s, "POST", "browse", localQuery(s, c), true, s.origin)
				if code != 409 {
					t.Fatal("changed state did not reject browsing", code)
				}
			}
			r, err := s.manager.result(context.Background(), s.result.SessionID, 0)
			if err != nil {
				t.Fatal(err)
			}
			want := "stale"
			if kind == "unknown" {
				want = "unknown"
			}
			if r.Status != want || r.ContentCurrent {
				t.Fatalf("%s got %s current=%v", kind, r.Status, r.ContentCurrent)
			}
		})
	}
	root, _ := visualFixture(t, "text")
	if _, err := captureLocal(context.Background(), root, ""); err == nil || !strings.Contains(err.Error(), "git_resolve_conflicts") {
		t.Fatal("unmerged index not directed to conflict panel", err)
	}
}
