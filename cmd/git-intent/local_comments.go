package main

import (
	"context"
	"fmt"
	"strings"
	"unicode/utf8"
)

// Local comments identify mutable content by its verified comparison, never a
// historical commit identity. Both line numbers identify the actual diff row.
type LocalLineComment struct {
	Comparison LocalSelection `json:"comparison"`
	SidePath   string         `json:"side_path"`
	Side       string         `json:"side"`
	OldLine    int            `json:"old_line,omitempty"`
	NewLine    int            `json:"new_line,omitempty"`
	LineText   string         `json:"line_text"`
	Body       string         `json:"body"`
}

type LocalLineAnchor struct {
	PatchLine  int            `json:"patch_line"`
	Comparison LocalSelection `json:"comparison"`
	OldLine    int            `json:"old_line,omitempty"`
	NewLine    int            `json:"new_line,omitempty"`
	LineText   string         `json:"line_text"`
}

func (s *visualSession) validateLocalComments(ctx context.Context, input []LocalLineComment) ([]LocalLineComment, error) {
	if len(input) > 50 {
		return nil, fmt.Errorf("at most 50 line comments per session")
	}
	cache := map[LocalSelection]HistoryData{}
	seen := map[string]bool{}
	out := make([]LocalLineComment, 0, len(input))
	for _, c := range input {
		if strings.TrimSpace(c.Body) == "" || len(c.Body) > 8000 || !utf8.ValidString(c.Body) || strings.ContainsRune(c.Body, 0) || len(c.LineText) > 64*1024 {
			return nil, fmt.Errorf("line comment must have 1..8000 UTF-8 bytes of text")
		}
		if (c.Side != "old" && c.Side != "new") || c.OldLine < 0 || c.NewLine < 0 || (c.Side == "old" && c.OldLine < 1) || (c.Side == "new" && c.NewLine < 1) {
			return nil, fmt.Errorf("invalid local comment side or line")
		}
		v := c.Comparison
		data, ok := cache[v]
		if !ok {
			var err error
			data, err = s.localDetail(ctx, HistoryQuery{Kind: "local_detail", SnapshotID: v.SnapshotID, Area: v.Area, Path: v.Path})
			if err != nil {
				return nil, err
			}
			if data.LocalSelection == nil || v != *data.LocalSelection {
				return nil, fmt.Errorf("local comment comparison does not match current content identity")
			}
			cache[v] = data
		}
		matched := false
		for _, a := range data.LocalLineAnchors {
			if a.OldLine == c.OldLine && a.NewLine == c.NewLine && a.LineText == c.LineText {
				matched = true
				break
			}
		}
		if !matched {
			return nil, fmt.Errorf("local comment line or text does not match the diff")
		}
		path := v.Path
		if c.Side == "old" && v.OldPath != "" {
			path = v.OldPath
		}
		if c.SidePath != path {
			return nil, fmt.Errorf("local comment side path does not match the diff")
		}
		id := fmt.Sprintf("%s\x00%s\x00%s\x00%d\x00%d", v.Area, v.Path, c.Side, c.OldLine, c.NewLine)
		if seen[id] {
			return nil, fmt.Errorf("duplicate local line comment")
		}
		seen[id] = true
		out = append(out, c)
	}
	return out, nil
}
