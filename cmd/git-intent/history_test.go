package main

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func historyFixture(t *testing.T) (string, string, string) {
	t.Helper()
	root := repoFixture(t)
	old := "旧 逻辑.go"
	current := "校验 space.go"
	write(t, filepath.Join(root, old), "package sample\nfunc check(v int) bool {\n return v > 0\n}\n")
	mustGit(t, root, "add", "--", old)
	mustGit(t, root, "commit", "-m", "add validation")
	mustGit(t, root, "branch", "history-side")
	write(t, filepath.Join(root, old), "package sample\nfunc check(v int) bool {\n return v > 1\n}\n")
	mustGit(t, root, "add", "--", old)
	mustGit(t, root, "commit", "-m", "tighten validation")
	mustGit(t, root, "checkout", "history-side")
	write(t, filepath.Join(root, "other.txt"), "side branch\n")
	mustGit(t, root, "add", "--", "other.txt")
	mustGit(t, root, "commit", "-m", "side change")
	mustGit(t, root, "checkout", "feature")
	mustGit(t, root, "merge", "--no-ff", "--no-edit", "history-side")
	merge := mustGit(t, root, "rev-parse", "HEAD")
	mustGit(t, root, "mv", old, current)
	mustGit(t, root, "commit", "-m", "rename validation")
	write(t, filepath.Join(root, current), "package sample\nfunc check(v int) bool {\n return v > 2\n}\n")
	mustGit(t, root, "add", "--", current)
	mustGit(t, root, "commit", "-m", "adjust threshold")
	head := mustGit(t, root, "rev-parse", "HEAD")
	write(t, filepath.Join(root, "message.txt"), "user dirty edit\n")
	write(t, filepath.Join(root, "untracked 中文.txt"), "keep me\n")
	return root, head, merge
}
func historyFingerprint(t *testing.T, root string) string {
	t.Helper()
	return mustGit(t, root, "status", "--porcelain=v2", "-z", "--untracked-files=all") + mustGit(t, root, "diff", "--binary", "HEAD", "--") + mustGit(t, root, "ls-files", "--stage", "-z") + mustGit(t, root, "show-ref")
}
func TestHistoryGraphDetailsRenameAndRange(t *testing.T) {
	root, head, merge := historyFixture(t)
	ctx := context.Background()
	before := historyFingerprint(t, root)
	graph, err := readHistory(ctx, root, head, HistoryQuery{Kind: "graph", Limit: 2})
	if err != nil {
		t.Fatal(err)
	}
	if !graph.More || len(graph.Commits) != 2 || graph.Commits[0].OID != head || len(graph.Commits[1].Parents) != 1 {
		t.Fatal("graph truncated incorrectly")
	}
	detail, err := readHistory(ctx, root, head, HistoryQuery{Kind: "detail", Commit: merge})
	if err != nil {
		t.Fatal(err)
	}
	if len(detail.Commit.Parents) != 2 || detail.Base != detail.Commit.Parents[0] {
		t.Fatal("merge baseline not explicit")
	}
	second, err := readHistory(ctx, root, head, HistoryQuery{Kind: "detail", Commit: merge, Base: detail.Commit.Parents[1]})
	if err != nil || !strings.Contains(second.Patch, "v > 1") {
		t.Fatal("second-parent comparison incorrect", err)
	}
	file, err := readHistory(ctx, root, head, HistoryQuery{Kind: "file", Path: "校验 space.go"})
	if err != nil {
		t.Fatal(err)
	}
	foundOld := false
	for _, c := range file.Commits {
		if c.Path == "旧 逻辑.go" {
			foundOld = true
		}
	}
	if !foundOld || file.Commits[0].Path != "校验 space.go" {
		t.Fatal("rename history lost historical path")
	}
	lines, err := readHistory(ctx, root, head, HistoryQuery{Kind: "range", Path: "校验 space.go", StartLine: 2, EndLine: 3})
	if err != nil || !strings.Contains(lines.Patch, "v > 2") || len(lines.Commits) == 0 {
		t.Fatal("bounded line history missing", err)
	}
	if historyFingerprint(t, root) != before {
		t.Fatal("read-only history changed repository")
	}
	if _, err = os.Stat(filepath.Join(root, ".git", "git-intent-visual")); !os.IsNotExist(err) {
		t.Fatal("history read created Git metadata")
	}
}
func TestHistoryRejectsInvalidScopeAndHandlesRoot(t *testing.T) {
	root, head, _ := historyFixture(t)
	ctx := context.Background()
	for _, q := range []HistoryQuery{{Kind: "file", Path: "../escape"}, {Kind: "file", Path: "C:/secret"}, {Kind: "file", Path: ".git/config"}, {Kind: "range", Path: "校验 space.go", StartLine: 0, EndLine: 2}, {Kind: "range", Path: "校验 space.go", StartLine: 1, EndLine: 900}, {Kind: "detail", Commit: "--help"}, {Kind: "graph", Limit: 201}} {
		if _, err := readHistory(ctx, root, head, q); err == nil {
			t.Fatalf("invalid query accepted: %+v", q)
		}
	}
	rootOID := mustGit(t, root, "rev-list", "--max-parents=0", head)
	d, err := readHistory(ctx, root, head, HistoryQuery{Kind: "detail", Commit: rootOID})
	if err != nil || d.Base != "" || !strings.Contains(d.Patch, "base") {
		t.Fatal("root commit not compared with empty tree", err)
	}
	mustGit(t, root, "branch", "foreign-head")
	mustGit(t, root, "checkout", "foreign-head")
	write(t, filepath.Join(root, "other.txt"), "future\n")
	mustGit(t, root, "add", "--", "other.txt")
	mustGit(t, root, "commit", "-m", "outside anchor")
	if _, err := readHistory(ctx, root, head, HistoryQuery{Kind: "detail", Commit: "foreign-head"}); err == nil {
		t.Fatal("descendant outside anchor accepted")
	}
}
func TestHistoryMCPSessionReturnsContextWithoutWriting(t *testing.T) {
	root, head, _ := historyFixture(t)
	before := historyFingerprint(t, root)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	manager, err := newVisualManager(ctx, root, true)
	if err != nil {
		t.Fatal(err)
	}
	defer manager.close()
	t1, t2 := mcp.NewInMemoryTransports()
	ss, err := visualMCPServer(manager).Connect(ctx, t1, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer ss.Close()
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "history-fixture", Version: "1"}, nil).Connect(ctx, t2, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer cs.Close()
	raw, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "git_open_history", Arguments: map[string]any{"task_id": "same-context", "path": "校验 space.go", "wait_seconds": 0}})
	if err != nil {
		t.Fatal(err)
	}
	pending := decodeVisualTool(t, raw)
	if pending.Status != "awaiting_user" || pending.Head != head {
		t.Fatal("history did not open")
	}
	manager.mu.Lock()
	session := manager.sessions[pending.SessionID]
	manager.mu.Unlock()
	code, body := viewHTTP(t, session, "POST", "browse", HistoryQuery{Kind: "detail", Commit: head, Path: "校验 space.go"}, true, session.origin)
	if code != 200 {
		t.Fatal(string(body))
	}
	if err = session.submitHistory(ctx, historySubmission{Decision: "select", Selection: &HistorySelection{Commit: head, Path: "校验 space.go", StartLine: 2, EndLine: 3}, Feedback: "explain this change"}); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(root, "message.txt"), "more external edits\n")
	raw, err = cs.CallTool(ctx, &mcp.CallToolParams{Name: "git_ui_result", Arguments: map[string]any{"session_id": pending.SessionID}})
	if err != nil {
		t.Fatal(err)
	}
	result := decodeVisualTool(t, raw)
	if result.Status != "completed" || result.TaskID != "same-context" || result.Selection == nil || result.Selection.Commit != head || result.RepositoryChanged || result.IndexChanged || result.RecordPath != "" {
		t.Fatal("wrong history result", result)
	}
	write(t, filepath.Join(root, "message.txt"), "user dirty edit\n")
	if historyFingerprint(t, root) != before {
		t.Fatal("session changed files/index/refs")
	}
	if _, err = os.Stat(filepath.Join(root, ".git", "git-intent-visual")); !os.IsNotExist(err) {
		t.Fatal("read-only session wrote a record")
	}
	b, _ := json.Marshal(result)
	if strings.Contains(string(b), "approved") {
		t.Fatal("history became approval")
	}
}
func TestHistoryHTTPAuthCloseAndExpiry(t *testing.T) {
	root, _, _ := historyFixture(t)
	m, err := newVisualManager(context.Background(), root, true)
	if err != nil {
		t.Fatal(err)
	}
	defer m.close()
	s, err := m.openHistory(context.Background(), HistoryRequest{})
	if err != nil {
		t.Fatal(err)
	}
	code, _ := viewHTTP(t, s, "GET", "api", nil, false, s.origin)
	if code != http.StatusForbidden {
		t.Fatal("missing credential accepted")
	}
	code, _ = viewHTTP(t, s, "POST", "browse", HistoryQuery{Kind: "graph"}, true, "https://external.invalid")
	if code != http.StatusForbidden {
		t.Fatal("foreign Origin accepted")
	}
	if err = s.submitHistory(context.Background(), historySubmission{Decision: "close"}); err != nil {
		t.Fatal(err)
	}
	r, err := m.result(context.Background(), s.result.SessionID, 0)
	if err != nil || r.UserAction != "close" || r.Selection != nil || r.Status != "completed" {
		t.Fatal("close implied selection", err)
	}
	m.ttl = 25 * time.Millisecond
	s, err = m.openHistory(context.Background(), HistoryRequest{})
	if err != nil {
		t.Fatal(err)
	}
	r, err = m.result(context.Background(), s.result.SessionID, 1)
	if err != nil || r.Status != "expired" {
		t.Fatal("history did not expire", err)
	}
}

func TestHistoryReturnsDeletedPathButRejectsInventedPath(t *testing.T) {
	root := repoFixture(t)
	mustGit(t, root, "rm", "--", "message.txt")
	mustGit(t, root, "commit", "-m", "delete message")
	head := mustGit(t, root, "rev-parse", "HEAD")
	m, err := newVisualManager(context.Background(), root, true)
	if err != nil {
		t.Fatal(err)
	}
	defer m.close()
	s, err := m.openHistory(context.Background(), HistoryRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if err = s.submitHistory(context.Background(), historySubmission{Decision: "select", Selection: &HistorySelection{Commit: head, Path: "missing.txt"}}); err == nil {
		t.Fatal("invented path accepted")
	}
	if err = s.submitHistory(context.Background(), historySubmission{Decision: "select", Selection: &HistorySelection{Commit: head, Path: "message.txt"}}); err != nil {
		t.Fatal("deleted path cannot be discussed", err)
	}
	r, err := m.result(context.Background(), s.result.SessionID, 0)
	if err != nil || r.Selection.Path != "message.txt" || r.RepositoryChanged {
		t.Fatal("wrong deletion context", err)
	}
}

func TestHistoryRejectsShallowAndReplaceBoundaries(t *testing.T) {
	root := repoFixture(t)
	head := mustGit(t, root, "rev-parse", "HEAD")
	write(t, filepath.Join(root, ".git", "shallow"), head+"\n")
	if _, err := readHistory(context.Background(), root, head, HistoryQuery{Kind: "graph"}); err == nil {
		t.Fatal("shallow root treated as complete history")
	}
	if err := os.Remove(filepath.Join(root, ".git", "shallow")); err != nil {
		t.Fatal(err)
	}
	mustGit(t, root, "update-ref", "refs/replace/"+head, head)
	if _, err := readHistory(context.Background(), root, head, HistoryQuery{Kind: "graph"}); err == nil {
		t.Fatal("replacement history treated as original content")
	}
}
