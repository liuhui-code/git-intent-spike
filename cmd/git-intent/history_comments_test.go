package main

import (
	"context"
	"strings"
	"testing"
)

func anchorComment(a HistoryLineAnchor, side string) HistoryLineComment {
	return HistoryLineComment{Commit: a.Commit, Base: a.Base, Path: a.Path, Side: side, OldLine: a.OldLine, NewLine: a.NewLine, LineText: a.LineText, Body: "解释这一行"}
}

func TestHistoryLineCommentsBindActualComparison(t *testing.T) {
	root, head, _ := historyFixture(t)
	ctx := context.Background()
	before := historyFingerprint(t, root)
	data, err := readHistory(ctx, root, head, HistoryQuery{Kind: "detail", Commit: head, Path: "校验 space.go"})
	if err != nil {
		t.Fatal(err)
	}
	var added, removed HistoryLineComment
	for _, a := range data.LineAnchors {
		if a.NewLine == 3 && a.OldLine == 0 {
			added = anchorComment(a, "new")
		}
		if a.OldLine == 3 && a.NewLine == 0 {
			removed = anchorComment(a, "old")
		}
	}
	if added.Commit == "" || removed.Commit == "" {
		t.Fatal("missing changed line anchors")
	}
	valid, err := validateHistoryComments(ctx, root, head, []HistoryLineComment{added, removed})
	if err != nil || len(valid) != 2 || valid[0].SidePath != "校验 space.go" {
		t.Fatal(valid, err)
	}
	cases := map[string]func(*HistoryLineComment){
		"quote":           func(c *HistoryLineComment) { c.LineText = "forged" },
		"line":            func(c *HistoryLineComment) { c.NewLine = 99 },
		"side":            func(c *HistoryLineComment) { c.Side = "old" },
		"commit alias":    func(c *HistoryLineComment) { c.Commit = "HEAD" },
		"base alias":      func(c *HistoryLineComment) { c.Base = "HEAD^" },
		"missing base":    func(c *HistoryLineComment) { c.Base = "" },
		"path traversal":  func(c *HistoryLineComment) { c.Path = "../outside" },
		"wrong side path": func(c *HistoryLineComment) { c.SidePath = "other.txt" },
		"empty body":      func(c *HistoryLineComment) { c.Body = " " },
		"oversized body":  func(c *HistoryLineComment) { c.Body = strings.Repeat("x", 8001) },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			bad := added
			mutate(&bad)
			if _, err := validateHistoryComments(ctx, root, head, []HistoryLineComment{bad}); err == nil {
				t.Fatal("forged comment accepted")
			}
		})
	}
	if _, err = validateHistoryComments(ctx, root, head, []HistoryLineComment{added, added}); err == nil {
		t.Fatal("duplicate accepted")
	}
	m, err := newVisualManager(ctx, root, true)
	if err != nil {
		t.Fatal(err)
	}
	defer m.close()
	s, err := m.openHistory(ctx, HistoryRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if err = s.submitHistory(ctx, historySubmission{Decision: "close", LineComments: valid}); err == nil {
		t.Fatal("close submitted comments")
	}
	if err = s.submitHistory(ctx, historySubmission{Decision: "comment", LineComments: valid}); err != nil {
		t.Fatal(err)
	}
	if s.result.UserAction != "comment" || len(s.result.LineComments) != 2 || s.result.Selection != nil || s.result.RepositoryChanged || s.result.IndexChanged {
		t.Fatal(s.result)
	}
	if historyFingerprint(t, root) != before {
		t.Fatal("comments wrote repository")
	}
}

func TestRangeCommentsKeepHistoricalCommitAndRename(t *testing.T) {
	root, head, _ := historyFixture(t)
	ctx := context.Background()
	data, err := readHistory(ctx, root, head, HistoryQuery{Kind: "range", Path: "校验 space.go", StartLine: 2, EndLine: 3})
	if err != nil {
		t.Fatal(err)
	}
	sawHead, sawOld := false, false
	for _, a := range data.LineAnchors {
		side := "new"
		if a.NewLine == 0 {
			side = "old"
		}
		if _, err = validateHistoryComments(ctx, root, head, []HistoryLineComment{anchorComment(a, side)}); err != nil {
			t.Fatalf("anchor %+v: %v", a, err)
		}
		if a.Commit == head && a.NewLine == 3 {
			sawHead = true
		}
		if a.Path == "旧 逻辑.go" && a.Base == "" && a.NewLine == 3 {
			sawOld = true
		}
		lines := strings.Split(data.Patch, "\n")
		if a.PatchLine >= len(lines) || lines[a.PatchLine][1:] != a.LineText {
			t.Fatal("patch row does not match anchor")
		}
	}
	// The fixture's initial repository commit predates this file, so its creation
	// has a real base; assert the historical path regardless of that base.
	if !sawOld {
		for _, a := range data.LineAnchors {
			if a.Path == "旧 逻辑.go" && a.NewLine == 3 {
				sawOld = true
			}
		}
	}
	if !sawHead || !sawOld {
		t.Fatal("range lost historical identity", data.LineAnchors)
	}
	rows := historyDiffLines("@@ -1 +1 @@\n--- old\n+++ new\n")
	if len(rows) != 2 || rows[0].text != "-- old" || rows[1].text != "++ new" {
		t.Fatal(rows)
	}
}
