package main

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

// A comment belongs to one immutable comparison, including its actual diff row.
// Path is the displayed new/deleted path; SidePath identifies the file on Side.
type HistoryLineComment struct {
	Commit   string `json:"commit"`
	Base     string `json:"base,omitempty"`
	Path     string `json:"path"`
	SidePath string `json:"side_path,omitempty"`
	Side     string `json:"side"`
	OldLine  int    `json:"old_line,omitempty"`
	NewLine  int    `json:"new_line,omitempty"`
	LineText string `json:"line_text"`
	Body     string `json:"body"`
}
type historyDiffLine struct {
	old, new int
	text     string
	index    int
}

var historyHunk = regexp.MustCompile(`^@@ -(\d+)(?:,\d+)? \+(\d+)(?:,\d+)? @@`)

func historyDiffLines(patch string) []historyDiffLine {
	lines := []historyDiffLine{}
	oldLine, newLine := 0, 0
	inHunk := false
	for index, line := range strings.Split(patch, "\n") {
		if m := historyHunk.FindStringSubmatch(line); m != nil {
			oldLine, _ = strconv.Atoi(m[1])
			newLine, _ = strconv.Atoi(m[2])
			inHunk = true
			continue
		}
		if strings.HasPrefix(line, "diff --git ") {
			inHunk = false
			continue
		}
		if !inHunk || line == "" {
			continue
		}
		row := historyDiffLine{text: line[1:], index: index}
		switch line[0] {
		case ' ':
			row.old = oldLine
			row.new = newLine
			oldLine++
			newLine++
		case '-':
			row.old = oldLine
			oldLine++
		case '+':
			row.new = newLine
			newLine++
		default:
			continue
		}
		lines = append(lines, row)
	}
	return lines
}
func validateHistoryComments(ctx context.Context, root, anchor string, input []HistoryLineComment) ([]HistoryLineComment, error) {
	if len(input) > 50 {
		return nil, fmt.Errorf("at most 50 line comments per session")
	}
	type comparison struct {
		data HistoryData
		rows []historyDiffLine
	}
	cache := map[string]comparison{}
	seen := map[string]bool{}
	out := make([]HistoryLineComment, 0, len(input))
	for _, comment := range input {
		if strings.TrimSpace(comment.Body) == "" || len(comment.Body) > 8000 || !utf8.ValidString(comment.Body) || strings.ContainsRune(comment.Body, 0) || len(comment.LineText) > 64*1024 {
			return nil, fmt.Errorf("line comment must have 1..8000 UTF-8 bytes of text")
		}
		if comment.Side != "old" && comment.Side != "new" {
			return nil, fmt.Errorf("comment side must be old or new")
		}
		if comment.OldLine < 0 || comment.NewLine < 0 || (comment.Side == "old" && comment.OldLine < 1) || (comment.Side == "new" && comment.NewLine < 1) {
			return nil, fmt.Errorf("invalid comment line")
		}
		path, err := historyPath(comment.Path)
		if err != nil {
			return nil, err
		}
		comment.Path = path
		key := comment.Commit + "\x00" + comment.Base + "\x00" + path
		c, ok := cache[key]
		if !ok {
			data, e := readHistory(ctx, root, anchor, HistoryQuery{Kind: "detail", Commit: comment.Commit, Base: comment.Base, Path: path})
			if e != nil {
				return nil, e
			}
			if data.Commit == nil || comment.Commit != data.Commit.OID || comment.Base != data.Base {
				return nil, fmt.Errorf("line comments require exact commit and comparison base OIDs")
			}
			changed := false
			for _, file := range data.Changes {
				if file.Path == path {
					changed = true
					break
				}
			}
			if !changed {
				return nil, fmt.Errorf("commented file is outside this comparison")
			}
			c = comparison{data: data, rows: historyDiffLines(data.Patch)}
			cache[key] = c
		}
		matched := false
		for _, row := range c.rows {
			if row.old == comment.OldLine && row.new == comment.NewLine && row.text == comment.LineText {
				matched = true
				break
			}
		}
		if !matched {
			return nil, fmt.Errorf("comment line or text does not match the anchored diff")
		}
		sidePath := path
		if comment.Side == "old" {
			for _, file := range c.data.Changes {
				if file.Path == path && file.OldPath != "" {
					sidePath = file.OldPath
					break
				}
			}
		}
		if comment.SidePath != "" && comment.SidePath != sidePath {
			return nil, fmt.Errorf("comment side path does not match the diff")
		}
		comment.SidePath = sidePath
		id := fmt.Sprintf("%s\x00%s\x00%d\x00%d", key, comment.Side, comment.OldLine, comment.NewLine)
		if seen[id] {
			return nil, fmt.Errorf("duplicate line comment")
		}
		seen[id] = true
		out = append(out, comment)
	}
	return out, nil
}

// PatchLine is a zero-based row in the returned patch, so mixed range history
// can expose only rows whose original comparison was independently checked.
type HistoryLineAnchor struct {
	PatchLine int    `json:"patch_line"`
	Commit    string `json:"commit"`
	Base      string `json:"base,omitempty"`
	Path      string `json:"path"`
	OldPath   string `json:"old_path,omitempty"`
	OldLine   int    `json:"old_line,omitempty"`
	NewLine   int    `json:"new_line,omitempty"`
	LineText  string `json:"line_text"`
}

func detailLineAnchors(d HistoryData) []HistoryLineAnchor {
	if d.Commit == nil || d.Path == "" {
		return nil
	}
	oldPath := d.Path
	for _, file := range d.Changes {
		if file.Path == d.Path && file.OldPath != "" {
			oldPath = file.OldPath
		}
	}
	out := []HistoryLineAnchor{}
	for _, row := range historyDiffLines(d.Patch) {
		out = append(out, HistoryLineAnchor{PatchLine: row.index, Commit: d.Commit.OID, Base: d.Base, Path: d.Path, OldPath: oldPath, OldLine: row.old, NewLine: row.new, LineText: row.text})
	}
	return out
}
func rangePatchPath(patch string) (string, error) {
	for _, line := range strings.Split(patch, "\n") {
		if strings.HasPrefix(line, "@@") {
			break
		}
		if !strings.HasPrefix(line, "+++ ") {
			continue
		}
		p := strings.TrimPrefix(line, "+++ ")
		if strings.HasPrefix(p, "\"") {
			var err error
			p, err = strconv.Unquote(p)
			if err != nil {
				return "", err
			}
		}
		if !strings.HasPrefix(p, "b/") {
			return "", fmt.Errorf("range history has no current text path")
		}
		return historyPath(strings.TrimPrefix(p, "b/"))
	}
	return "", fmt.Errorf("range history has no file header")
}
