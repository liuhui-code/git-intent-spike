package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func localCommentFixture(t *testing.T) (string, *visualSession, []LocalLineComment) {
	t.Helper()
	root := repoFixture(t)
	write(t, filepath.Join(root, "message.txt"), "staged\n")
	mustGit(t, root, "add", "message.txt")
	write(t, filepath.Join(root, "message.txt"), "working\n")
	write(t, filepath.Join(root, "新增 space.txt"), "untracked\n")
	_, s := openLocal(t, root, "")
	comments := []LocalLineComment{}
	for _, c := range s.history.local.changes {
		d, err := s.localDetail(context.Background(), localQuery(s, c))
		if err != nil {
			t.Fatal(err)
		}
		for _, a := range d.LocalLineAnchors {
			side, path := "new", a.Comparison.Path
			if a.NewLine == 0 {
				side = "old"
				if a.Comparison.OldPath != "" {
					path = a.Comparison.OldPath
				}
			}
			comments = append(comments, LocalLineComment{Comparison: a.Comparison, Side: side, SidePath: path, OldLine: a.OldLine, NewLine: a.NewLine, LineText: a.LineText, Body: "请解释这行改动"})
		}
	}
	if len(comments) != 5 {
		t.Fatalf("expected added/deleted staged+unstaged and untracked anchors, got %d", len(comments))
	}
	return root, s, comments
}

func TestLocalLineCommentsHTTPAndResultReadOnly(t *testing.T) {
	root, s, comments := localCommentFixture(t)
	before := gitFileHashes(t, root)
	bad := comments[0]
	bad.LineText = "forged"
	code, body := viewHTTP(t, s, "POST", "submit", historySubmission{Decision: "comment", LocalLineComments: []LocalLineComment{bad}}, true, s.origin)
	if code != 409 || s.result.Status != "awaiting_user" {
		t.Fatal("failed submit cannot be retried", code, string(body))
	}
	code, body = viewHTTP(t, s, "POST", "submit", historySubmission{Decision: "comment", LocalLineComments: comments}, true, s.origin)
	if code != 200 {
		t.Fatal(code, string(body))
	}
	var result VisualResult
	if err := json.Unmarshal(body, &result); err != nil {
		t.Fatal(err)
	}
	if result.Status != "completed" || result.UserAction != "comment" || !result.ContentCurrent || !reflect.DeepEqual(result.LocalLineComments, comments) || result.LocalSelection != nil || result.Selection != nil || len(result.LineComments) != 0 || result.RecordPath != "" || result.RepositoryChanged || result.IndexChanged {
		t.Fatalf("incorrect comment result: %+v", result)
	}
	if !reflect.DeepEqual(before, gitFileHashes(t, root)) {
		t.Fatal("comment submission changed Git metadata")
	}
	write(t, filepath.Join(root, "message.txt"), "changed\n")
	result, err := s.manager.result(context.Background(), s.result.SessionID, 0)
	if err != nil || result.Status != "stale" || result.ContentCurrent {
		t.Fatal("comments not rechecked after return", result, err)
	}
	if err := os.Rename(filepath.Join(root, ".git"), filepath.Join(root, ".git-off")); err != nil {
		t.Fatal(err)
	}
	result, err = s.manager.result(context.Background(), s.result.SessionID, 0)
	if err != nil || result.Status != "unknown" || result.ContentCurrent {
		t.Fatal("unreadable comment result not unknown", result, err)
	}
}

func TestLocalLineCommentsRejectForgedAnchorsAndDecisions(t *testing.T) {
	_, s, comments := localCommentFixture(t)
	cases := map[string]func(*LocalLineComment){
		"snapshot":   func(c *LocalLineComment) { c.Comparison.SnapshotID = "forged" },
		"area":       func(c *LocalLineComment) { c.Comparison.Area = "untracked" },
		"path":       func(c *LocalLineComment) { c.Comparison.Path = "../outside" },
		"blob":       func(c *LocalLineComment) { c.Comparison.OldBlob = "forged" },
		"hash":       func(c *LocalLineComment) { c.Comparison.WorkingHash = "forged" },
		"line":       func(c *LocalLineComment) { c.OldLine = 999 },
		"text":       func(c *LocalLineComment) { c.LineText = "forged" },
		"side":       func(c *LocalLineComment) { c.Side = "invalid" },
		"side path":  func(c *LocalLineComment) { c.SidePath = "wrong.txt" },
		"body":       func(c *LocalLineComment) { c.Body = " " },
		"body limit": func(c *LocalLineComment) { c.Body = strings.Repeat("x", 8001) },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			bad := comments[0]
			mutate(&bad)
			if _, err := s.validateLocalComments(context.Background(), []LocalLineComment{bad}); err == nil {
				t.Fatal("forged comment accepted")
			}
		})
	}
	for _, input := range []historySubmission{
		{Decision: "comment"},
		{Decision: "close", LocalLineComments: comments},
		{Decision: "select", LocalLineComments: comments},
		{Decision: "comment", LocalLineComments: []LocalLineComment{comments[0], comments[0]}},
		{Decision: "comment", LocalLineComments: make([]LocalLineComment, 51)},
		{Decision: "comment", LocalLineComments: comments, LocalSelection: &comments[0].Comparison},
	} {
		if err := s.submitHistory(context.Background(), input); err == nil || s.result.Status != "awaiting_user" {
			t.Fatal("invalid submission ended session", input, err)
		}
	}
	root := repoFixture(t)
	m, err := newVisualManager(context.Background(), root, true)
	if err != nil {
		t.Fatal(err)
	}
	defer m.close()
	h, err := m.openHistory(context.Background(), HistoryRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if err = h.submitHistory(context.Background(), historySubmission{Decision: "comment", LocalLineComments: comments}); err == nil {
		t.Fatal("history accepted local comments")
	}
}

func TestLocalLineCommentsRejectChangedContentBeforeSubmit(t *testing.T) {
	for _, change := range []string{"working", "index", "head"} {
		t.Run(change, func(t *testing.T) {
			root, s, comments := localCommentFixture(t)
			switch change {
			case "working":
				write(t, filepath.Join(root, "message.txt"), "changed\n")
			case "index":
				mustGit(t, root, "add", "message.txt")
			case "head":
				mustGit(t, root, "commit", "--allow-empty", "-m", "new head")
			}
			if err := s.submitHistory(context.Background(), historySubmission{Decision: "comment", LocalLineComments: comments}); err == nil || s.result.Status != "stale" || s.result.ContentCurrent {
				t.Fatal("changed content accepted", s.result, err)
			}
		})
	}
}
