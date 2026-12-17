package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

type ChangesRequest struct {
	Worktree    string `json:"worktree,omitempty" jsonschema:"Absolute path to the Git repository or linked worktree resolved by the AI; required unless an explicit legacy -C scope is configured"`
	Path        string `json:"path,omitempty" jsonschema:"Optional literal repository-relative file path; omit to view all local uncommitted changes"`
	TaskID      string `json:"task_id,omitempty"`
	Prompt      string `json:"prompt,omitempty"`
	WaitSeconds *int   `json:"wait_seconds,omitempty" jsonschema:"Seconds to wait, default 0, maximum 1800; use git_ui_result with the returned session_id"`
}
type LocalChange struct {
	Area    string `json:"area"`
	Status  string `json:"status"`
	Path    string `json:"path"`
	OldPath string `json:"old_path,omitempty"`
}
type LocalSelection struct {
	SnapshotID  string `json:"snapshot_id"`
	Area        string `json:"area"`
	Path        string `json:"path"`
	OldPath     string `json:"old_path,omitempty"`
	Status      string `json:"status,omitempty"`
	Head        string `json:"head_commit_oid,omitempty"`
	OldBlob     string `json:"old_blob_oid,omitempty"`
	NewBlob     string `json:"new_blob_oid,omitempty"`
	WorkingHash string `json:"working_sha256,omitempty"`
}
type localState struct {
	id, head, path string
	changes        []LocalChange
}

// These reads must not refresh the index or launch repository fsmonitor hooks.
func localGit(ctx context.Context, root string, args ...string) (string, error) {
	return visualGit(ctx, root, append([]string{"--no-optional-locks", "--no-replace-objects", "-c", "core.fsmonitor=false", "-c", "core.quotepath=false"}, args...)...)
}
func localHead(ctx context.Context, root string) (string, error) {
	c := execute(ctx, root, "git", "--no-replace-objects", "rev-parse", "--verify", "--quiet", "HEAD^{commit}")
	if c.ExitCode == 0 {
		return strings.TrimSpace(c.Stdout), nil
	}
	// Only an unborn symbolic branch may use an empty HEAD; errors are not empty state.
	branch, err := localGit(ctx, root, "symbolic-ref", "-q", "HEAD")
	if err == nil && c.ExitCode == 1 {
		absent := execute(ctx, root, "git", "show-ref", "--verify", "--quiet", strings.TrimSpace(branch))
		if absent.ExitCode == 1 {
			return "", nil
		}
	}
	return "", fmt.Errorf("cannot resolve local HEAD: %s", c.Stderr)
}
func captureLocal(ctx context.Context, root, filter string) (*localState, error) {
	head, err := localHead(ctx, root)
	if err != nil {
		return nil, err
	}
	index, err := localGit(ctx, root, "ls-files", "--stage", "-z")
	if err != nil {
		return nil, err
	}
	unmerged, err := localGit(ctx, root, "ls-files", "--unmerged", "-z")
	if err != nil {
		return nil, err
	}
	if unmerged != "" {
		return nil, fmt.Errorf("unmerged index paths: use git_resolve_conflicts for this repository")
	}
	flags, err := localGit(ctx, root, "ls-files", "-v", "-z")
	if err != nil {
		return nil, err
	}
	for _, flag := range strings.Split(flags, "\x00") {
		if flag != "" && (flag[0] == 'S' || flag[0] >= 'a' && flag[0] <= 'z') {
			return nil, fmt.Errorf("skip-worktree/assume-unchanged files require an external inspection")
		}
	}
	state := &localState{head: head, path: filter, changes: []LocalChange{}}
	for _, area := range []string{"staged", "unstaged"} {
		args := []string{"diff", "--no-ext-diff", "--no-textconv", "--name-status", "-z", "-M", "--ignore-submodules=none"}
		if area == "staged" {
			args = append(args, "--cached")
		}
		raw, err := localGit(ctx, root, append(args, "--")...)
		if err != nil {
			return nil, err
		}
		changes, err := parseHistoryChanges(raw)
		if err != nil {
			return nil, err
		}
		for _, c := range changes {
			if filter == "" || filter == c.Path || filter == c.OldPath {
				state.changes = append(state.changes, LocalChange{area, c.Status, c.Path, c.OldPath})
			}
		}
	}
	raw, err := localGit(ctx, root, "ls-files", "--others", "--exclude-standard", "-z")
	if err != nil {
		return nil, err
	}
	for _, path := range strings.Split(strings.TrimSuffix(raw, "\x00"), "\x00") {
		if path != "" && (filter == "" || filter == path) {
			state.changes = append(state.changes, LocalChange{Area: "untracked", Status: "?", Path: path})
		}
	}
	if len(state.changes) > 200 {
		return nil, fmt.Errorf("at most 200 local comparison entries; supply a file path to narrow the scope")
	}
	type workingIdentity struct {
		Path, Hash string
		Exists     bool
		Mode       uint32
	}
	identities := []workingIdentity{}
	seen := map[string]bool{}
	total := 0
	for _, c := range state.changes {
		for _, path := range []string{c.Path, c.OldPath} {
			if path == "" || seen[path] {
				continue
			}
			seen[path] = true
			if _, err := historyPath(path); err != nil {
				return nil, err
			}
			b, mode, exists, err := visualWorking(root, path)
			if err != nil {
				return nil, err
			}
			total += len(b)
			if total > 8*visualFileLimit {
				return nil, fmt.Errorf("local working content exceeds 8 MiB; supply a file path")
			}
			identities = append(identities, workingIdentity{path, hash(string(b)), exists, uint32(mode)})
		}
	}
	afterIndex, err := localGit(ctx, root, "ls-files", "--stage", "-z")
	if err != nil {
		return nil, err
	}
	afterHead, err := localHead(ctx, root)
	if err != nil {
		return nil, err
	}
	if afterIndex != index || afterHead != head {
		return nil, fmt.Errorf("local Git state changed while reading; reopen the panel")
	}
	identity, _ := json.Marshal(struct {
		Head, Index, Flags, Path string
		Changes                  []LocalChange
		Working                  []workingIdentity
	}{head, index, flags, filter, state.changes, identities})
	state.id = hash(string(identity))
	return state, nil
}
func (m *visualManager) openChanges(ctx context.Context, input ChangesRequest) (*visualSession, error) {
	root, common, err := m.worktree(ctx, input.Worktree)
	if err != nil {
		return nil, err
	}
	if input.Path != "" {
		input.Path, err = historyPath(input.Path)
		if err != nil {
			return nil, err
		}
	}
	state, err := captureLocal(ctx, root, input.Path)
	if err != nil {
		return nil, err
	}
	check, err := captureLocal(ctx, root, input.Path)
	if err != nil {
		return nil, err
	}
	if check.id != state.id {
		return nil, fmt.Errorf("local content changed while opening; retry with the current state")
	}
	data := HistoryData{Kind: "changes", Commits: []HistoryCommit{}, Changes: []HistoryChange{}, LocalChanges: state.changes, SnapshotID: state.id, CurrentHead: state.head, Path: input.Path}
	snapshot := VisualSnapshot{ID: state.id, Worktree: root, Head: state.head, View: "changes", Files: []VisualFile{}}
	return m.startSession(ctx, common, snapshot, VisualRequest{TaskID: input.TaskID, Prompt: input.Prompt}, &historyState{initial: HistoryQuery{Kind: "changes", Path: input.Path}, data: data, local: state})
}
func localBlob(ctx context.Context, root, ref, path string, index bool) (string, string, bool, error) {
	if !index && ref == "" {
		return "", "", false, nil
	}
	args := []string{"ls-tree", "-z", ref, "--", path}
	if index {
		args = []string{"ls-files", "--stage", "-z", "--", path}
	}
	raw, err := localGit(ctx, root, args...)
	if err != nil {
		return "", "", false, err
	}
	if raw == "" {
		return "", "", false, nil
	}
	left, actual, ok := strings.Cut(strings.TrimSuffix(raw, "\x00"), "\t")
	fields := strings.Fields(left)
	if !ok || actual != path || len(fields) != 3 || (fields[0] != "100644" && fields[0] != "100755") {
		return "", "", false, fmt.Errorf("local comparison requires a regular file: %s", path)
	}
	oid := fields[2]
	if index {
		oid = fields[1]
	}
	content, err := localGit(ctx, root, "cat-file", "blob", oid)
	if err != nil {
		return "", "", false, err
	}
	if len(content) > visualFileLimit {
		return "", "", false, fmt.Errorf("local blob exceeds 1 MiB: %s", path)
	}
	return content, oid, true, nil
}
func localPatch(ctx context.Context, old, new string, oldExists, newExists bool, oldPath, path string) (string, error) {
	dir, err := os.MkdirTemp("", "git-intent-diff-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(dir)
	before, after := os.DevNull, os.DevNull
	for _, item := range []struct {
		name, content string
		exists        bool
		target        *string
	}{{"before", old, oldExists, &before}, {"after", new, newExists, &after}} {
		if item.exists {
			*item.target = filepath.Join(dir, item.name)
			if err := os.WriteFile(*item.target, []byte(item.content), 0600); err != nil {
				return "", err
			}
		}
	}
	c := execute(ctx, dir, "git", "--no-pager", "--no-optional-locks", "-c", "core.fsmonitor=false", "diff", "--no-index", "--no-ext-diff", "--no-textconv", "--no-color", "--no-renames", "--", before, after)
	if c.ExitCode != 0 && c.ExitCode != 1 {
		return "", fmt.Errorf("local diff exit %d: %s", c.ExitCode, c.Stderr)
	}
	if len(c.Stdout) > 8*visualFileLimit {
		return "", fmt.Errorf("local patch exceeds 8 MiB")
	}
	lines := strings.Split(c.Stdout, "\n")
	for i, line := range lines {
		if strings.HasPrefix(line, "@@") {
			break
		}
		switch {
		case strings.HasPrefix(line, "diff --git "):
			lines[i] = "diff --git " + strconv.Quote("a/"+oldPath) + " " + strconv.Quote("b/"+path)
		case strings.HasPrefix(line, "--- "):
			lines[i] = "--- /dev/null"
			if oldExists {
				lines[i] = "--- " + strconv.Quote("a/"+oldPath)
			}
		case strings.HasPrefix(line, "+++ "):
			lines[i] = "+++ /dev/null"
			if newExists {
				lines[i] = "+++ " + strconv.Quote("b/"+path)
			}
		}
	}
	return strings.Join(lines, "\n"), nil
}
func (s *visualSession) checkLocal(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	local := s.history.local
	current, err := captureLocal(ctx, s.snapshot.Worktree, local.path)
	// Navigating away cancels a read, not the session's content identity.
	// An interrupted Git command cannot establish stale/unknown repository state.
	if cancelled := ctx.Err(); cancelled != nil {
		return cancelled
	}
	if err == nil && current.id == local.id {
		return nil
	}
	status, message := "stale", "本地改动已变化，请让 AI 重新打开面板。"
	if err != nil {
		status = "unknown"
		message = "无法核验本地改动，请重新检查并打开面板：" + err.Error()
	}
	s.end(status, message)
	return fmt.Errorf("%s", message)
}
func (s *visualSession) localDetail(ctx context.Context, q HistoryQuery) (HistoryData, error) {
	local := s.history.local
	d := HistoryData{Kind: "local_detail", Path: q.Path, SnapshotID: local.id, CurrentHead: local.head, Changes: []HistoryChange{}, Commits: []HistoryCommit{}}
	if q.Kind != "local_detail" || q.SnapshotID != local.id {
		return d, fmt.Errorf("local queries require the current snapshot_id and kind local_detail")
	}
	var found *LocalChange
	for _, c := range local.changes {
		if c.Area == q.Area && c.Path == q.Path {
			copy := c
			found = &copy
			break
		}
	}
	if found == nil {
		return d, fmt.Errorf("selected file/area is outside this local comparison")
	}
	if err := s.checkLocal(ctx); err != nil {
		return d, err
	}
	c := *found
	oldPath := c.Path
	if c.OldPath != "" {
		oldPath = c.OldPath
	}
	v := &LocalSelection{SnapshotID: local.id, Area: c.Area, Path: c.Path, OldPath: c.OldPath, Status: c.Status, Head: local.head}
	var err error
	if c.Area == "staged" {
		d.OldContent, v.OldBlob, d.OldExists, err = localBlob(ctx, s.snapshot.Worktree, local.head, oldPath, false)
		if err == nil {
			d.NewContent, v.NewBlob, d.NewExists, err = localBlob(ctx, s.snapshot.Worktree, "", c.Path, true)
		}
	} else {
		if c.Area == "unstaged" {
			d.OldContent, v.OldBlob, d.OldExists, err = localBlob(ctx, s.snapshot.Worktree, "", oldPath, true)
		}
		if err == nil {
			var b []byte
			b, _, d.NewExists, err = visualWorking(s.snapshot.Worktree, c.Path)
			d.NewContent = string(b)
			v.WorkingHash = hash(string(b))
		}
	}
	if err != nil {
		return d, err
	}
	if visualText(d.OldContent) && visualText(d.NewContent) {
		d.Patch, err = localPatch(ctx, d.OldContent, d.NewContent, d.OldExists, d.NewExists, oldPath, c.Path)
		if err != nil {
			return d, err
		}
		d.Note = "只读比较；文件内容按本次查看核验。"
		for _, row := range historyDiffLines(d.Patch) {
			d.LocalLineAnchors = append(d.LocalLineAnchors, LocalLineAnchor{PatchLine: row.index, Comparison: *v, OldLine: row.old, NewLine: row.new, LineText: row.text})
		}
	} else {
		d.OldContent = ""
		d.NewContent = ""
		d.Note = "二进制或非 UTF-8 文件，仅展示状态与内容身份。"
	}
	if err := s.checkLocal(ctx); err != nil {
		return d, err
	}
	d.LocalSelection = v
	return d, nil
}
func (s *visualSession) submitLocal(ctx context.Context, input historySubmission) error {
	if len(input.Feedback) > 16000 || input.Selection != nil || len(input.LineComments) > 0 {
		return fmt.Errorf("local viewing cannot return historical selections or comments")
	}
	if input.Decision != "close" && input.Decision != "cancel" && input.Decision != "select" && input.Decision != "comment" {
		return fmt.Errorf("choose close, cancel, select or comment")
	}
	if (input.Decision == "comment") != (len(input.LocalLineComments) > 0) {
		return fmt.Errorf("only comment submissions may contain local line comments; comments required")
	}
	comments, err := s.validateLocalComments(ctx, input.LocalLineComments)
	if err != nil {
		return err
	}
	var selected *LocalSelection
	if input.Decision == "select" {
		if input.LocalSelection == nil {
			return fmt.Errorf("local_selection required")
		}
		v := input.LocalSelection
		data, err := s.localDetail(ctx, HistoryQuery{Kind: "local_detail", Area: v.Area, Path: v.Path, SnapshotID: v.SnapshotID})
		if err != nil {
			return err
		}
		selected = data.LocalSelection
	} else if input.LocalSelection != nil {
		return fmt.Errorf("only select returns a local_selection")
	}
	if selected != nil || len(comments) > 0 {
		if err := s.checkLocal(ctx); err != nil {
			return err
		}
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
	s.result.LocalSelection = selected
	s.result.LocalLineComments = comments
	s.result.Feedback = input.Feedback
	s.result.ContentCurrent = selected != nil || len(comments) > 0
	if s.result.ContentCurrent {
		s.result.AfterSnapshotID = s.history.local.id
	}
	s.result.Message = "本地改动查看已返回原 AI；未修改文件、索引或 refs。"
	s.completeLocked()
	return nil
}
