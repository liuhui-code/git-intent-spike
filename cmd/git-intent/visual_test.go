package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func mustGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := git(context.Background(), dir, args...)
	if err != nil {
		t.Fatal(err)
	}
	return out
}
func write(t *testing.T, path, text string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), 0600); err != nil {
		t.Fatal(err)
	}
}
func repoFixture(t *testing.T) string {
	t.Helper()
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_SYSTEM", os.DevNull)
	root := filepath.Join(t.TempDir(), "repo 中文 space")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	mustGit(t, root, "init", "--initial-branch=main")
	mustGit(t, root, "config", "user.name", "Fixture")
	mustGit(t, root, "config", "user.email", "fixture@example.invalid")
	write(t, filepath.Join(root, "message.txt"), "base\n")
	write(t, filepath.Join(root, "other.txt"), "other\n")
	mustGit(t, root, "add", "--", "message.txt", "other.txt")
	mustGit(t, root, "commit", "-m", "base")
	mustGit(t, root, "checkout", "-b", "feature")
	return root
}

func visualFixture(t *testing.T, conflict string) (string, *visualManager) {
	t.Helper()
	root := repoFixture(t)
	if conflict != "" {
		mustGit(t, root, "branch", "visual-incoming")
		ours, theirs := []byte("ours\n"), []byte("theirs\n")
		if conflict == "binary" {
			ours = []byte{1, 0, 2}
			theirs = []byte{3, 0, 4}
		}
		if err := os.WriteFile(filepath.Join(root, "message.txt"), ours, 0644); err != nil {
			t.Fatal(err)
		}
		mustGit(t, root, "add", "--", "message.txt")
		mustGit(t, root, "commit", "-m", "ours")
		mustGit(t, root, "checkout", "visual-incoming")
		if conflict == "delete" {
			mustGit(t, root, "rm", "--", "message.txt")
		} else {
			if err := os.WriteFile(filepath.Join(root, "message.txt"), theirs, 0644); err != nil {
				t.Fatal(err)
			}
			mustGit(t, root, "add", "--", "message.txt")
		}
		mustGit(t, root, "commit", "-m", "incoming")
		mustGit(t, root, "checkout", "feature")
		c := execute(context.Background(), root, "git", "merge", "--no-edit", "visual-incoming")
		if c.ExitCode == 0 {
			t.Fatal("fixture did not conflict")
		}
	} else {
		write(t, filepath.Join(root, "message.txt"), "pending change\n")
	}
	manager, err := newVisualManager(context.Background(), root, true)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(manager.close)
	return root, manager
}
func openView(t *testing.T, m *visualManager, view string) *visualSession {
	t.Helper()
	s, err := m.open(context.Background(), view, VisualRequest{TaskID: "test-task", Prompt: "Please decide"})
	if err != nil {
		t.Fatal(err)
	}
	return s
}
func viewHTTP(t *testing.T, s *visualSession, method, path string, body any, auth bool, origin string) (int, []byte) {
	t.Helper()
	var raw []byte
	var err error
	if body != nil {
		raw, err = json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
	}
	req, err := http.NewRequest(method, s.origin+s.prefix+path, bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	if auth {
		req.Header.Set("Authorization", "Bearer "+s.token)
	}
	if origin != "" {
		req.Header.Set("Origin", origin)
	}
	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return resp.StatusCode, b
}
func TestVisualConflictsHumanRoundTrip(t *testing.T) {
	root, m := visualFixture(t, "text")
	s := openView(t, m, "conflicts")
	f := s.snapshot.Files[0]
	if f.Base != "base\n" || f.Ours != "ours\n" || f.Theirs != "theirs\n" {
		t.Fatalf("index stages not preserved: %#v", f)
	}
	beforeIndex := mustGit(t, root, "ls-files", "--stage", "-z")
	beforeHead := mustGit(t, root, "rev-parse", "HEAD")
	code, _ := viewHTTP(t, s, "GET", "api", nil, false, "")
	if code != 403 {
		t.Fatal("unauthorized view read accepted")
	}
	code, _ = viewHTTP(t, s, "GET", "api", nil, true, "https://evil.example")
	if code != 403 {
		t.Fatal("cross-origin view accepted")
	}
	code, body := viewHTTP(t, s, "GET", "api", nil, true, "")
	if code != 200 || !bytes.Contains(body, []byte("ours\\n")) {
		t.Fatal("could not read visual content")
	}
	original, _ := os.ReadFile(filepath.Join(root, "message.txt"))
	input := VisualSubmission{SnapshotID: s.snapshot.ID, Decision: "save", Feedback: "human confirmed both", Resolutions: []VisualResolution{{Path: "message.txt", Content: "ours and theirs\n"}}}
	code, _ = viewHTTP(t, s, "POST", "submit", input, true, s.origin)
	if code != 200 {
		t.Fatal("human save failed")
	}
	result, err := m.result(context.Background(), s.result.SessionID, 0)
	if err != nil {
		t.Fatal(err)
	}
	if result.Status != "completed" || result.UserAction != "saved_not_staged" || !result.RepositoryChanged || result.IndexChanged || result.TaskID != "test-task" || len(result.FilesWritten) != 1 {
		t.Fatalf("wrong human result: %s %s", result.Status, result.UserAction)
	}
	if mustGit(t, root, "ls-files", "--stage", "-z") != beforeIndex || mustGit(t, root, "rev-parse", "HEAD") != beforeHead {
		t.Fatal("UI staged files or committed")
	}
	current, _ := os.ReadFile(filepath.Join(root, "message.txt"))
	if string(current) != "ours and theirs\n" {
		t.Fatal("human result not saved")
	}
	backup, err := os.ReadFile(filepath.Join(filepath.Dir(result.RecordPath), "before", hash("message.txt")))
	if err != nil || !bytes.Equal(backup, original) {
		t.Fatal("original working content not retained")
	}
	record, err := os.ReadFile(result.RecordPath)
	if err != nil || bytes.Contains(record, []byte(s.token)) {
		t.Fatal("record lost or access token persisted")
	}
	code, _ = viewHTTP(t, s, "POST", "submit", input, true, s.origin)
	if code != 409 {
		t.Fatal("duplicate human submission accepted")
	}
}
func TestVisualRejectsStaleConflictWithoutOverwriting(t *testing.T) {
	root, m := visualFixture(t, "text")
	s := openView(t, m, "conflicts")
	path := filepath.Join(root, "message.txt")
	write(t, path, "later user edit\n")
	err := s.submit(context.Background(), VisualSubmission{SnapshotID: s.snapshot.ID, Decision: "save", Resolutions: []VisualResolution{{Path: "message.txt", Content: "old decision\n"}}})
	if err == nil {
		t.Fatal("stale submission accepted")
	}
	b, _ := os.ReadFile(path)
	if string(b) != "later user edit\n" {
		t.Fatal("later edit overwritten")
	}
	result, _ := m.result(context.Background(), s.result.SessionID, 0)
	if result.Status != "stale" || result.RepositoryChanged {
		t.Fatal("stale decision promoted")
	}
}
func TestVisualInvalidPathsAndBinaryCannotWrite(t *testing.T) {
	root, m := visualFixture(t, "binary")
	s := openView(t, m, "conflicts")
	if s.snapshot.Files[0].Editable {
		t.Fatal("binary treated as editable text")
	}
	before, _ := os.ReadFile(filepath.Join(root, "message.txt"))
	for _, path := range []string{"message.txt", "../outside", ".git/config"} {
		if err := s.submit(context.Background(), VisualSubmission{SnapshotID: s.snapshot.ID, Decision: "save", Resolutions: []VisualResolution{{Path: path, Content: "overwrite"}}}); err == nil {
			t.Fatal("invalid resolution accepted")
		}
	}
	after, _ := os.ReadFile(filepath.Join(root, "message.txt"))
	if !bytes.Equal(before, after) {
		t.Fatal("unsupported file changed")
	}
}
func TestVisualModifyDeleteAndCancellation(t *testing.T) {
	root, m := visualFixture(t, "delete")
	s := openView(t, m, "conflicts")
	if s.snapshot.Files[0].TheirsExists || !s.snapshot.Files[0].OursExists {
		t.Fatal("modify/delete identities lost")
	}
	before := mustGit(t, root, "ls-files", "--stage", "-z")
	if err := s.submit(context.Background(), VisualSubmission{SnapshotID: s.snapshot.ID, Decision: "save", Resolutions: []VisualResolution{{Path: "message.txt", Delete: true}}}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "message.txt")); !os.IsNotExist(err) {
		t.Fatal("explicit deletion not applied")
	}
	if mustGit(t, root, "ls-files", "--stage", "-z") != before {
		t.Fatal("deletion changed index")
	}
	s = openView(t, m, "conflicts")
	if err := s.submit(context.Background(), VisualSubmission{Decision: "cancel", Feedback: "ask me later"}); err != nil {
		t.Fatal(err)
	}
	r, _ := m.result(context.Background(), s.result.SessionID, 0)
	if r.Status != "cancelled" || r.RepositoryChanged || r.Feedback != "ask me later" {
		t.Fatal("cancellation not returned")
	}
}
func TestVisualScopeAndListenerLifecycle(t *testing.T) {
	_, m := visualFixture(t, "text")
	other := repoFixture(t)
	if _, err := m.open(context.Background(), "conflicts", VisualRequest{Worktree: other}); err == nil {
		t.Fatal("foreign repository accepted")
	}
	s := openView(t, m, "conflicts")
	r, err := m.result(context.Background(), s.result.SessionID, 0)
	if err != nil || r.Status != "awaiting_user" {
		t.Fatal("pending treated as approval")
	}
	if err = s.submit(context.Background(), VisualSubmission{Decision: "cancel"}); err != nil {
		t.Fatal(err)
	}
	time.Sleep(1700 * time.Millisecond)
	client := &http.Client{Timeout: time.Second}
	if response, err := client.Get(s.origin + s.prefix); err == nil {
		response.Body.Close()
		t.Fatal("temporary listener remained alive")
	}
	m.ttl = 50 * time.Millisecond
	s = openView(t, m, "conflicts")
	r, err = m.result(context.Background(), s.result.SessionID, 2)
	if err != nil || r.Status != "expired" {
		t.Fatal("view did not expire")
	}
	m.close()
}
func TestVisualSnapshotTracksIndexRefsAndOutsideFiles(t *testing.T) {
	root, _ := visualFixture(t, "text")
	capture := func() VisualSnapshot {
		s, err := captureVisual(context.Background(), root, "conflicts", VisualRequest{})
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	write(t, filepath.Join(root, "other.txt"), "stage me\n")
	before := capture()
	mustGit(t, root, "add", "--", "other.txt")
	after := capture()
	if before.ID == after.ID {
		t.Fatal("index-only change not fingerprinted")
	}
	write(t, filepath.Join(root, "new.txt"), "a\n")
	before = capture()
	write(t, filepath.Join(root, "new.txt"), "b\n")
	after = capture()
	if before.ID == after.ID {
		t.Fatal("untracked content not fingerprinted")
	}
}

func TestVisualRebaseSourcesAndSave(t *testing.T) {
	root, m := visualFixture(t, "text")
	mustGit(t, root, "merge", "--abort")
	c := execute(context.Background(), root, "git", "-c", "core.editor=true", "rebase", "visual-incoming")
	if c.ExitCode == 0 {
		t.Fatal("rebase fixture did not conflict")
	}
	s := openView(t, m, "conflicts")
	f := s.snapshot.Files[0]
	if s.snapshot.Operation != "rebase" || f.Ours != "theirs\n" || f.Theirs != "ours\n" {
		t.Fatal("rebase sources were mislabeled")
	}
	beforeIndex := mustGit(t, root, "ls-files", "--stage", "-z")
	if err := s.submit(context.Background(), VisualSubmission{SnapshotID: s.snapshot.ID, Decision: "save", Resolutions: []VisualResolution{{Path: "message.txt", Content: "combined rebase result\n"}}}); err != nil {
		t.Fatal(err)
	}
	r, err := m.result(context.Background(), s.result.SessionID, 0)
	if err != nil || r.Status != "completed" || r.UserAction != "saved_not_staged" || beforeIndex != mustGit(t, root, "ls-files", "--stage", "-z") {
		t.Fatal("UI continued or staged the rebase")
	}
}

func TestRemovedPanelsAndDecisionsAreRejected(t *testing.T) {
	_, m := visualFixture(t, "text")
	for _, view := range []string{"review", "select"} {
		if _, err := m.open(context.Background(), view, VisualRequest{}); err == nil {
			t.Fatalf("removed panel %s opened", view)
		}
	}
	s := openView(t, m, "conflicts")
	for _, decision := range []string{"approve", "request_changes", "select"} {
		if err := s.submit(context.Background(), VisualSubmission{SnapshotID: s.snapshot.ID, Decision: decision, Resolutions: []VisualResolution{{Path: "message.txt", Content: "merged\n"}}}); err == nil {
			t.Fatalf("removed decision %s accepted", decision)
		}
	}
	if s.result.Status != "awaiting_user" || s.result.RepositoryChanged {
		t.Fatal("rejected action changed the session")
	}
}
