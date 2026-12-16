package main

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"path"
	"runtime"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

//go:embed history.html
var historyHTML string

//go:embed history_graph.js
var historyGraphJS string

const historyFormat = "%H%x00%P%x00%an%x00%aI%x00%s%x00%D"

type HistoryRequest struct {
	PageSize    int    `json:"page_size,omitempty" jsonschema:"History rows per page, 1..100; default 20"`
	Worktree    string `json:"worktree,omitempty" jsonschema:"Absolute path to the target Git repository or linked worktree, resolved by the AI from the conversation; required unless the server has an explicit legacy -C scope"`
	TaskID      string `json:"task_id,omitempty"`
	Prompt      string `json:"prompt,omitempty"`
	Ref         string `json:"ref,omitempty" jsonschema:"Starting commit or branch; resolved once to a full OID; default HEAD"`
	Path        string `json:"path,omitempty" jsonschema:"Optional repository-relative file path for file history"`
	StartLine   int    `json:"start_line,omitempty"`
	EndLine     int    `json:"end_line,omitempty"`
	WaitSeconds *int   `json:"wait_seconds,omitempty"`
}
type HistoryCommit struct {
	Message string   `json:"message,omitempty"`
	OID     string   `json:"oid"`
	Parents []string `json:"parents"`
	Author  string   `json:"author"`
	Date    string   `json:"date"`
	Subject string   `json:"subject"`
	Refs    string   `json:"refs"`
	Path    string   `json:"path,omitempty"`
}
type HistoryChange struct {
	Status  string `json:"status"`
	Path    string `json:"path"`
	OldPath string `json:"old_path,omitempty"`
}
type HistoryQuery struct {
	FirstPath  bool   `json:"first_path,omitempty"`
	Area       string `json:"area,omitempty"`
	SnapshotID string `json:"snapshot_id,omitempty"`
	Offset     int    `json:"offset,omitempty"`
	Kind       string `json:"kind"`
	Commit     string `json:"commit,omitempty"`
	Base       string `json:"base,omitempty"`
	Path       string `json:"path,omitempty"`
	Limit      int    `json:"limit,omitempty"`
	StartLine  int    `json:"start_line,omitempty"`
	EndLine    int    `json:"end_line,omitempty"`
}
type HistoryData struct {
	LocalChanges     []LocalChange       `json:"local_changes,omitempty"`
	SnapshotID       string              `json:"snapshot_id,omitempty"`
	LocalSelection   *LocalSelection     `json:"local_selection,omitempty"`
	Offset           int                 `json:"offset"`
	Revisions        []HistoryRevision   `json:"revisions,omitempty"`
	OldContent       string              `json:"old_content"`
	NewContent       string              `json:"new_content"`
	OldExists        bool                `json:"old_exists"`
	NewExists        bool                `json:"new_exists"`
	Kind             string              `json:"kind"`
	LineAnchors      []HistoryLineAnchor `json:"line_anchors,omitempty"`
	LocalLineAnchors []LocalLineAnchor   `json:"local_line_anchors,omitempty"`
	Anchor           string              `json:"anchor"`
	CurrentHead      string              `json:"current_head"`
	Commits          []HistoryCommit     `json:"commits"`
	Changes          []HistoryChange     `json:"changes"`
	Commit           *HistoryCommit      `json:"commit,omitempty"`
	Base             string              `json:"base,omitempty"`
	Path             string              `json:"path,omitempty"`
	Patch            string              `json:"patch"`
	More             bool                `json:"more"`
	Limit            int                 `json:"limit"`
	Note             string              `json:"note"`
}
type HistorySelection struct {
	Commit    string `json:"commit"`
	Base      string `json:"base,omitempty"`
	Path      string `json:"path,omitempty"`
	StartLine int    `json:"start_line,omitempty"`
	EndLine   int    `json:"end_line,omitempty"`
}
type historyState struct {
	local   *localState
	anchor  string
	initial HistoryQuery
	data    HistoryData
}
type historySubmission struct {
	LocalSelection    *LocalSelection      `json:"local_selection,omitempty"`
	Decision          string               `json:"decision"`
	Selection         *HistorySelection    `json:"selection,omitempty"`
	Feedback          string               `json:"feedback,omitempty"`
	LineComments      []HistoryLineComment `json:"line_comments,omitempty"`
	LocalLineComments []LocalLineComment   `json:"local_line_comments,omitempty"`
}

func historyGit(ctx context.Context, root string, args ...string) (string, error) {
	return visualGit(ctx, root, append([]string{"-c", "core.quotepath=false"}, args...)...)
}

func historyPath(p string) (string, error) {
	if runtime.GOOS == "windows" {
		p = strings.ReplaceAll(p, "\\", "/")
	}
	if p == "" || !utf8.ValidString(p) || strings.ContainsAny(p, "\x00\\\r\n") || strings.HasPrefix(p, "/") || strings.Contains(p, ":") || p == "." || path.Clean(p) != p || p == ".." || strings.HasPrefix(p, "../") || strings.EqualFold(strings.Split(p, "/")[0], ".git") {
		return "", fmt.Errorf("use a literal repository-relative file path")
	}
	return p, nil
}
func historyOID(ctx context.Context, root, ref string) (string, error) {
	if ref == "" {
		ref = "HEAD"
	}
	if len(ref) > 1024 || strings.ContainsAny(ref, "\x00\r\n") {
		return "", fmt.Errorf("invalid revision")
	}
	return git(ctx, root, "rev-parse", "--verify", "--end-of-options", ref+"^{commit}")
}
func historyCommits(raw string) ([]HistoryCommit, error) {
	out := []HistoryCommit{}
	if raw == "" {
		return out, nil
	}
	fields := strings.Split(strings.TrimSuffix(raw, "\x00"), "\x00")
	if len(fields)%6 != 0 {
		return nil, fmt.Errorf("unexpected NUL-delimited commit output")
	}
	for i := 0; i < len(fields); i += 6 {
		out = append(out, HistoryCommit{OID: fields[i], Parents: strings.Fields(fields[i+1]), Author: fields[i+2], Date: fields[i+3], Subject: fields[i+4], Refs: fields[i+5]})
	}
	return out, nil
}
func historyChanges(ctx context.Context, root, oid, base string) ([]HistoryChange, error) {
	args := []string{"diff-tree", "--no-commit-id", "--name-status", "-r", "-z", "-M", "--no-ext-diff", "--no-textconv"}
	if base == "" {
		args = append(args, "--root", oid)
	} else {
		args = append(args, base, oid)
	}
	raw, err := historyGit(ctx, root, append(args, "--")...)
	if err != nil {
		return nil, err
	}
	return parseHistoryChanges(raw)
}
func parseHistoryChanges(raw string) ([]HistoryChange, error) {
	fields := strings.Split(strings.TrimSuffix(raw, "\x00"), "\x00")
	out := []HistoryChange{}
	if raw == "" {
		return out, nil
	}
	for i := 0; i < len(fields); {
		if i+1 >= len(fields) || fields[i] == "" {
			return nil, fmt.Errorf("unexpected changed-path output")
		}
		c := HistoryChange{Status: fields[i], Path: fields[i+1]}
		i += 2
		if c.Status[0] == 'R' || c.Status[0] == 'C' {
			if i >= len(fields) {
				return nil, fmt.Errorf("missing rename target")
			}
			c.OldPath = c.Path
			c.Path = fields[i]
			i++
		}
		out = append(out, c)
	}
	return out, nil
}
func historyAllowed(ctx context.Context, root, anchor, ref string) (string, error) {
	oid, err := historyOID(ctx, root, ref)
	if err != nil {
		return "", err
	}
	c := execute(ctx, root, "git", "merge-base", "--is-ancestor", oid, anchor)
	if c.ExitCode != 0 {
		return "", fmt.Errorf("revision is outside this session's anchored history")
	}
	return oid, nil
}
func readHistory(ctx context.Context, root, anchor string, q HistoryQuery) (HistoryData, error) {
	d := HistoryData{Kind: q.Kind, Anchor: anchor, Commits: []HistoryCommit{}, Changes: []HistoryChange{}}
	shallow, err := git(ctx, root, "rev-parse", "--is-shallow-repository")
	if err != nil {
		return d, err
	}
	if shallow == "true" {
		return d, fmt.Errorf("shallow history is outside this spike; no fetch was performed")
	}
	replacements, err := git(ctx, root, "for-each-ref", "--format=%(refname)", "refs/replace/")
	if err != nil {
		return d, err
	}
	if replacements != "" {
		return d, fmt.Errorf("replace refs are outside this spike; preserve them and inspect externally")
	}

	if q.Kind == "" {
		q.Kind = "graph"
		d.Kind = q.Kind
	}
	if q.Limit == 0 {
		q.Limit = 40
	}
	if q.Limit < 1 || q.Limit > 200 {
		return d, fmt.Errorf("limit must be 1..200")
	}
	d.Limit = q.Limit
	d.Offset = q.Offset
	if q.Offset < 0 || q.Offset > 10000 {
		return d, fmt.Errorf("offset must be 0..10000")
	}
	if q.Path != "" {
		var err error
		q.Path, err = historyPath(q.Path)
		if err != nil {
			return d, err
		}
		d.Path = q.Path
	}
	d.CurrentHead, _ = historyOID(ctx, root, "HEAD")
	switch q.Kind {
	case "graph", "file":
		args := []string{"log", "--no-show-signature", "--topo-order", "-z", "--format=" + historyFormat, "-n", strconv.Itoa(q.Limit + q.Offset + 1)}
		if q.Kind == "file" {
			if q.Path == "" {
				return d, fmt.Errorf("file history requires a path")
			}
			args = append(args, "--follow")
		}
		args = append(args, anchor, "--")
		if q.Kind == "file" {
			args = append(args, q.Path)
		}
		raw, err := historyGit(ctx, root, args...)
		if err != nil {
			return d, err
		}
		d.Commits, err = historyCommits(raw)
		if err != nil {
			return d, err
		}
		d.More = len(d.Commits) > q.Limit+q.Offset
		if d.More {
			d.Commits = d.Commits[:q.Limit+q.Offset]
		}
		if q.Kind == "file" {
			current := q.Path
			for i := range d.Commits {
				c := &d.Commits[i]
				c.Path = current
				base := ""
				if len(c.Parents) > 0 {
					base = c.Parents[0]
				}
				changes, e := historyChanges(ctx, root, c.OID, base)
				if e != nil {
					return d, e
				}
				for _, change := range changes {
					if change.Path == current && strings.HasPrefix(change.Status, "R") {
						current = change.OldPath
						break
					}
				}
			}
			d.Note = "单文件 --follow 时间线；重命名按首父差异回溯，merge/复制/跨文件重写可能不完整。时间顺序不表示提交父子边。"
		} else {
			d.Note = "图中的边来自真实提交父关系；虚线表示当前范围外的父节点。"
		}
		if q.Offset >= len(d.Commits) {
			d.Commits = []HistoryCommit{}
		} else {
			d.Commits = d.Commits[q.Offset:]
		}
	case "detail":
		oid, err := historyAllowed(ctx, root, anchor, q.Commit)
		if err != nil {
			return d, err
		}
		raw, err := historyGit(ctx, root, "show", "--no-show-signature", "-s", "-z", "--format="+historyFormat, oid, "--")
		if err != nil {
			return d, err
		}
		cs, err := historyCommits(raw)
		if err != nil || len(cs) != 1 {
			return d, fmt.Errorf("cannot read commit metadata")
		}
		d.Commit = &cs[0]
		d.Commit.Message, err = historyGit(ctx, root, "show", "--no-show-signature", "-s", "--format=%B", oid, "--")
		if err != nil {
			return d, err
		}
		base := q.Base
		if base == "" && len(cs[0].Parents) > 0 {
			base = cs[0].Parents[0]
		}
		if base != "" {
			base, err = historyAllowed(ctx, root, anchor, base)
			if err != nil {
				return d, err
			}
		}
		d.Base = base
		d.Changes, err = historyChanges(ctx, root, oid, base)
		if err != nil {
			return d, err
		}
		// The panel needs the list and one comparison, not an all-files patch
		// followed by the same metadata and a second patch request.
		if q.FirstPath && q.Path == "" && len(d.Changes) > 0 {
			q.Path, err = historyPath(d.Changes[0].Path)
			if err != nil {
				return d, err
			}
			d.Path = q.Path
		}
		args := []string{"diff-tree", "--root", "--no-commit-id", "-r", "-p", "--no-ext-diff", "--no-textconv", "--no-color", "-M"}
		if base == "" {
			args = append(args, oid)
		} else {
			args = append(args, base, oid)
		}
		args = append(args, "--")
		if q.Path != "" {
			args = append(args, q.Path)
			for _, change := range d.Changes {
				if change.Path == q.Path && change.OldPath != "" {
					args = append(args, change.OldPath)
				}
			}
		}
		d.Patch, err = historyGit(ctx, root, args...)
		if err != nil {
			return d, err
		}
		if !visualText(d.Patch) {
			return d, fmt.Errorf("non-UTF-8 diff cannot be shown in this text spike")
		}
		d.LineAnchors = detailLineAnchors(d)
		if q.Path != "" {
			if err = historyContents(ctx, root, &d); err != nil {
				return d, err
			}
		}
		d.Note = "差异基线为明确的父提交或所选比较提交；根提交与空树比较。二进制仅显示 Git 摘要。"
	case "range":
		if q.Path == "" || q.StartLine < 1 || q.EndLine < q.StartLine || q.EndLine > 100000 {
			return d, fmt.Errorf("provide path and line range 1 <= start <= end <= 100000")
		}
		raw, err := historyGit(ctx, root, "show", anchor+":"+q.Path)
		if err != nil {
			return d, err
		}
		if !visualText(raw) {
			return d, fmt.Errorf("line history requires a UTF-8 text file")
		}
		if q.EndLine > len(strings.Split(strings.TrimSuffix(raw, "\n"), "\n")) {
			return d, fmt.Errorf("line range is outside anchored file")
		}
		rangeRaw, err := historyGit(ctx, root, "log", "--no-show-signature", "--no-color", "--no-ext-diff", "--no-textconv", "-n", strconv.Itoa(q.Limit+1), "--skip="+strconv.Itoa(q.Offset), "--format=%x00%H%x00%P%x00%an%x00%aI%x00%B%x00", "-L"+strconv.Itoa(q.StartLine)+","+strconv.Itoa(q.EndLine)+":"+q.Path, anchor)
		if err != nil {
			return d, err
		}
		if !visualText(strings.ReplaceAll(rangeRaw, "\x00", "")) {
			return d, fmt.Errorf("non-UTF-8 line history")
		}
		d.Revisions, err = rangeRevisions(ctx, root, anchor, rangeRaw)
		if err != nil {
			return d, err
		}
		d.More = len(d.Revisions) > q.Limit
		if d.More {
			d.Revisions = d.Revisions[:q.Limit]
		}
		for _, r := range d.Revisions {
			d.Commits = append(d.Commits, r.Commit)
		}
		d.Patch, d.LineAnchors = joinedRange(d.Revisions)
		if err != nil {
			return d, err
		}
		d.Note = "Git -L 有界行范围试验，最多 " + strconv.Itoa(q.Limit) + " 条；可能截断，不承诺跨文件重构或语义逻辑的完整追踪。"
	default:
		return d, fmt.Errorf("unknown history query")
	}
	return d, nil
}
func (m *visualManager) openHistory(ctx context.Context, input HistoryRequest) (*visualSession, error) {
	root, common, err := m.worktree(ctx, input.Worktree)
	if err != nil {
		return nil, err
	}
	anchor, err := historyOID(ctx, root, input.Ref)
	if err != nil {
		return nil, err
	}
	size := input.PageSize
	if size == 0 {
		size = 20
	}
	if size < 1 || size > 100 {
		return nil, fmt.Errorf("page_size must be 1..100")
	}
	q := HistoryQuery{Limit: size, Kind: "graph", Path: input.Path, StartLine: input.StartLine, EndLine: input.EndLine}
	if input.Path != "" {
		q.Kind = "file"
	}
	if input.StartLine != 0 || input.EndLine != 0 {
		q.Kind = "range"
	}
	data, err := readHistory(ctx, root, anchor, q)
	if err != nil {
		return nil, err
	}
	snapshot := VisualSnapshot{ID: hash("history\x00" + root + "\x00" + anchor), Worktree: root, View: "history", Head: anchor, Files: []VisualFile{}}
	return m.startSession(ctx, common, snapshot, VisualRequest{Worktree: input.Worktree, TaskID: input.TaskID, Prompt: input.Prompt}, &historyState{anchor: anchor, initial: q, data: data})
}
func decodeHistory(w http.ResponseWriter, r *http.Request, out any) error {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024*1024))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(out); err != nil {
		return err
	}
	if decoder.Decode(new(any)) != io.EOF {
		return fmt.Errorf("expected one JSON object")
	}
	return nil
}
func (s *visualSession) handleHistory(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	endpoint := strings.TrimPrefix(r.URL.Path, s.prefix)
	s.mu.Lock()
	pending := s.result.Status == "awaiting_user"
	s.mu.Unlock()
	if endpoint == "api" && r.Method == http.MethodGet {
		s.mu.Lock()
		result := s.result
		s.mu.Unlock()
		if !pending {
			_ = json.NewEncoder(w).Encode(map[string]any{"result": result})
			return
		}
		data := s.history.data
		_ = json.NewEncoder(w).Encode(map[string]any{"data": data, "prompt": s.input.Prompt, "result": result, "query": s.history.initial})
		return
	}
	if !pending {
		http.Error(w, "session ended", 409)
		return
	}
	if endpoint == "browse" && r.Method == http.MethodPost {
		var q HistoryQuery
		if err := decodeHistory(w, r, &q); err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		var data HistoryData
		var err error
		if s.history.local != nil {
			data, err = s.localDetail(ctx, q)
		} else {
			data, err = readHistory(ctx, s.snapshot.Worktree, s.history.anchor, q)
		}
		if err != nil {
			code := 400
			if s.history.local != nil {
				code = 409
			}
			http.Error(w, err.Error(), code)
			return
		}
		_ = json.NewEncoder(w).Encode(data)
		return
	}
	if endpoint == "submit" && r.Method == http.MethodPost {
		var input historySubmission
		if err := decodeHistory(w, r, &input); err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		if err := s.submitHistory(ctx, input); err != nil {
			http.Error(w, err.Error(), 409)
			return
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		_ = json.NewEncoder(w).Encode(s.result)
		return
	}
	http.NotFound(w, r)
}
func (s *visualSession) submitHistory(ctx context.Context, input historySubmission) error {
	if s.history.local != nil {
		return s.submitLocal(ctx, input)
	}
	if len(input.LocalLineComments) > 0 {
		return fmt.Errorf("local comments do not belong to a history session")
	}
	if input.LocalSelection != nil {
		return fmt.Errorf("local selection does not belong to a history session")
	}
	if len(input.Feedback) > 16000 {
		return fmt.Errorf("feedback too long")
	}
	if input.Decision != "close" && input.Decision != "select" && input.Decision != "cancel" && input.Decision != "comment" {
		return fmt.Errorf("choose close, select, comment or cancel")
	}
	if input.Decision == "comment" && len(input.LineComments) == 0 {
		return fmt.Errorf("line comments required")
	}
	if (input.Decision == "close" || input.Decision == "cancel") && len(input.LineComments) > 0 {
		return fmt.Errorf("closing does not submit line comments")
	}
	comments, err := validateHistoryComments(ctx, s.snapshot.Worktree, s.history.anchor, input.LineComments)
	if err != nil {
		return err
	}
	if input.Decision == "select" {
		if input.Selection == nil {
			return fmt.Errorf("selection required")
		}
		v := input.Selection
		oid, err := historyAllowed(ctx, s.snapshot.Worktree, s.history.anchor, v.Commit)
		if err != nil {
			return err
		}
		v.Commit = oid
		if v.Base != "" {
			v.Base, err = historyAllowed(ctx, s.snapshot.Worktree, s.history.anchor, v.Base)
			if err != nil {
				return err
			}
		}
		if v.Path != "" {
			v.Path, err = historyPath(v.Path)
			if err != nil {
				return err
			}
			if _, err = historyGit(ctx, s.snapshot.Worktree, "cat-file", "-e", oid+":"+v.Path); err != nil {
				detail, e := readHistory(ctx, s.snapshot.Worktree, s.history.anchor, HistoryQuery{Kind: "detail", Commit: oid, Base: v.Base, Path: v.Path})
				found := false
				if e == nil {
					for _, change := range detail.Changes {
						if change.Path == v.Path {
							found = true
							break
						}
					}
				}
				if !found {
					return fmt.Errorf("selected path must exist at the commit or in its comparison")
				}
			}
		}
		if v.StartLine != 0 || v.EndLine != 0 {
			if _, err = readHistory(ctx, s.snapshot.Worktree, oid, HistoryQuery{Kind: "range", Path: v.Path, StartLine: v.StartLine, EndLine: v.EndLine, Limit: 1}); err != nil {
				return err
			}
		}
	} else if input.Selection != nil {
		return fmt.Errorf("close/cancel must not contain a selection")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.result.Status != "awaiting_user" {
		return fmt.Errorf("session already ended")
	}
	s.result.Status = "completed"
	if input.Decision == "cancel" {
		s.result.Status = "cancelled"
	}
	s.result.UserAction = input.Decision
	s.result.Selection = input.Selection
	s.result.Feedback = input.Feedback
	s.result.LineComments = comments
	s.result.ContentCurrent = true
	s.result.AfterSnapshotID = s.result.SnapshotID
	s.result.Message = "History context returned to the same AI; no repository files, index or refs were changed. Closing is not approval."
	s.completeLocked()
	return nil
}
