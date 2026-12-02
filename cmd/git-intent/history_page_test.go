package main

import (
	"context"
	"strings"
	"testing"
)

func TestHistoryPaginationKeepsRenameAndRangeIdentity(t *testing.T) {
	root, head, _ := historyFixture(t)
	ctx := context.Background()
	before := historyFingerprint(t, root)
	for _, kind := range []string{"graph", "file", "range"} {
		t.Run(kind, func(t *testing.T) {
			q := HistoryQuery{Kind: kind, Limit: 100}
			if kind != "graph" {
				q.Path = "校验 space.go"
			}
			if kind == "range" {
				q.StartLine = 2
				q.EndLine = 3
			}
			all, err := readHistory(ctx, root, head, q)
			if err != nil {
				t.Fatal(err)
			}
			if len(all.Commits) < 3 {
				t.Fatal("fixture needs multiple pages")
			}
			q.Limit = 1
			for offset, want := range all.Commits {
				q.Offset = offset
				page, err := readHistory(ctx, root, head, q)
				if err != nil {
					t.Fatal(err)
				}
				if len(page.Commits) != 1 || page.Commits[0].OID != want.OID || page.Commits[0].Path != want.Path || page.More != (offset+1 < len(all.Commits)) {
					t.Fatalf("offset %d got %+v want %+v", offset, page, want)
				}
				if kind == "range" {
					if len(page.Revisions) != 1 || page.Revisions[0].Commit.OID != want.OID {
						t.Fatal("range comparison lost paged commit")
					}
					for _, a := range page.Revisions[0].LineAnchors {
						side := "new"
						if a.NewLine == 0 {
							side = "old"
						}
						if _, err = validateHistoryComments(ctx, root, head, []HistoryLineComment{anchorComment(a, side)}); err != nil {
							t.Fatal(err)
						}
					}
				}
			}
			q.Offset = len(all.Commits)
			empty, err := readHistory(ctx, root, head, q)
			if err != nil || len(empty.Commits) != 0 || empty.More {
				t.Fatal("end page incorrect", err)
			}
		})
	}
	detail, err := readHistory(ctx, root, head, HistoryQuery{Kind: "detail", Commit: head, Path: "校验 space.go"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(detail.OldContent, "v > 1") || !strings.Contains(detail.NewContent, "v > 2") || detail.Commit.Message == "" || !detail.OldExists || !detail.NewExists {
		t.Fatal("comparison content or commit metadata missing")
	}
	rename := mustGit(t, root, "rev-parse", head+"^")
	detail, err = readHistory(ctx, root, head, HistoryQuery{Kind: "detail", Commit: rename, Path: "校验 space.go"})
	if err != nil {
		t.Fatal(err)
	}
	if detail.OldContent != detail.NewContent || !detail.OldExists || !detail.NewExists || len(detail.LineAnchors) != 0 {
		t.Fatal("pure rename should compare identical contents without false added lines")
	}
	if before != historyFingerprint(t, root) {
		t.Fatal("pagination modified repository")
	}
	for _, q := range []HistoryQuery{{Kind: "graph", Offset: -1}, {Kind: "graph", Offset: 10001}} {
		if _, err = readHistory(ctx, root, head, q); err == nil {
			t.Fatal("invalid page accepted")
		}
	}
}
