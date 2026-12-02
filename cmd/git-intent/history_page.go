package main

import (
	"context"
	"fmt"
	"strings"
)

type HistoryRevision struct {
	Commit      HistoryCommit       `json:"commit"`
	Base        string              `json:"base,omitempty"`
	Path        string              `json:"path"`
	Patch       string              `json:"patch"`
	LineAnchors []HistoryLineAnchor `json:"line_anchors,omitempty"`
}

func historyBlob(ctx context.Context, root, oid, path string) (string, bool, error) {
	if oid == "" {
		return "", false, nil
	}
	raw, err := historyGit(ctx, root, "ls-tree", "-z", oid, "--", path)
	if err != nil {
		return "", false, err
	}
	if raw == "" {
		return "", false, nil
	}
	if !strings.Contains(strings.SplitN(raw, "\t", 2)[0], " blob ") {
		return "", false, fmt.Errorf("history content is not a regular text blob")
	}
	content, err := historyGit(ctx, root, "show", "--no-ext-diff", "--no-textconv", oid+":"+path)
	if err != nil {
		return "", false, err
	}
	if !visualText(content) {
		return "", false, fmt.Errorf("history content requires UTF-8 text")
	}
	return content, true, nil
}
func historyContents(ctx context.Context, root string, d *HistoryData) error {
	oldPath := d.Path
	for _, f := range d.Changes {
		if f.Path == d.Path && f.OldPath != "" {
			oldPath = f.OldPath
		}
	}
	var err error
	d.OldContent, d.OldExists, err = historyBlob(ctx, root, d.Base, oldPath)
	if err != nil {
		return err
	}
	d.NewContent, d.NewExists, err = historyBlob(ctx, root, d.Commit.OID, d.Path)
	return err
}
func rangeRevisions(ctx context.Context, root, anchor, raw string) ([]HistoryRevision, error) {
	if raw == "" {
		return []HistoryRevision{}, nil
	}
	fields := strings.Split(raw, "\x00")
	if fields[0] != "" || (len(fields)-1)%6 != 0 {
		return nil, fmt.Errorf("unexpected range history metadata")
	}
	out := []HistoryRevision{}
	for i := 1; i+5 < len(fields); i += 6 {
		oid, parents, author, date, message, patch := fields[i], strings.Fields(fields[i+1]), fields[i+2], fields[i+3], strings.TrimSpace(fields[i+4]), strings.TrimLeft(fields[i+5], "\n")
		p, err := rangePatchPath(patch)
		if err != nil {
			return nil, err
		}
		base := ""
		if len(parents) > 0 {
			base = parents[0]
		}
		detail, err := readHistory(ctx, root, anchor, HistoryQuery{Kind: "detail", Commit: oid, Base: base, Path: p})
		if err != nil {
			return nil, err
		}
		r := HistoryRevision{Commit: HistoryCommit{OID: oid, Parents: parents, Author: author, Date: date, Subject: strings.SplitN(message, "\n", 2)[0], Message: message, Path: p}, Base: base, Path: p, Patch: patch}
		for _, row := range historyDiffLines(patch) {
			for _, a := range detail.LineAnchors {
				if a.OldLine == row.old && a.NewLine == row.new && a.LineText == row.text {
					a.PatchLine = row.index
					r.LineAnchors = append(r.LineAnchors, a)
					break
				}
			}
		}
		out = append(out, r)
	}
	return out, nil
}
func joinedRange(revisions []HistoryRevision) (string, []HistoryLineAnchor) {
	var text strings.Builder
	out := []HistoryLineAnchor{}
	offset := 0
	for _, r := range revisions {
		prefix := "commit " + r.Commit.OID + "\n" + r.Commit.Subject + " · " + r.Commit.Author + "\n\n"
		text.WriteString(prefix)
		offset += strings.Count(prefix, "\n")
		for _, a := range r.LineAnchors {
			a.PatchLine += offset
			out = append(out, a)
		}
		text.WriteString(r.Patch)
		offset += strings.Count(r.Patch, "\n")
		if !strings.HasSuffix(r.Patch, "\n") {
			text.WriteString("\n")
			offset++
		}
	}
	return text.String(), out
}
