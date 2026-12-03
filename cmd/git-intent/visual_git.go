package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode/utf8"
)

const visualFileLimit = 1024 * 1024

type VisualRequest struct {
	Worktree    string             `json:"worktree,omitempty" jsonschema:"Absolute path to the target Git repository or linked worktree, resolved by the AI from the conversation; required unless the server has an explicit legacy -C scope"`
	TaskID      string             `json:"task_id,omitempty" jsonschema:"Opaque caller task identifier returned with the human response"`
	Prompt      string             `json:"prompt,omitempty" jsonschema:"Describe the requested conflict editing; shown as text, never executed"`
	Suggestions []VisualSuggestion `json:"suggestions,omitempty" jsonschema:"Optional AI conflict suggestions to display; never applied without the human submitting"`
	WaitSeconds *int               `json:"wait_seconds,omitempty" jsonschema:"Seconds to wait for the human, default 300, maximum 1800; use 0 to return the session immediately"`
}
type VisualSuggestion struct {
	Path        string `json:"path"`
	Content     string `json:"content"`
	Delete      bool   `json:"delete,omitempty"`
	Explanation string `json:"explanation,omitempty"`
}
type VisualFile struct {
	Path         string            `json:"path"`
	BaseOID      string            `json:"base_blob_oid"`
	OursOID      string            `json:"ours_blob_oid"`
	TheirsOID    string            `json:"theirs_blob_oid"`
	IndexOID     string            `json:"index_blob_oid"`
	WorkingHash  string            `json:"working_sha256"`
	Mode         uint32            `json:"mode"`
	Base         string            `json:"base"`
	Ours         string            `json:"ours"`
	Theirs       string            `json:"theirs"`
	Working      string            `json:"working"`
	BaseExists   bool              `json:"base_exists"`
	OursExists   bool              `json:"ours_exists"`
	TheirsExists bool              `json:"theirs_exists"`
	Editable     bool              `json:"editable"`
	Note         string            `json:"note,omitempty"`
	Suggestion   *VisualSuggestion `json:"suggestion,omitempty"`
	original     []byte
	mode         os.FileMode
	existed      bool
}
type VisualSnapshot struct {
	ID        string       `json:"snapshot_id"`
	Worktree  string       `json:"worktree"`
	View      string       `json:"view"`
	Head      string       `json:"head_commit_oid"`
	Operation string       `json:"operation"`
	Files     []VisualFile `json:"files"`
}

func visualGit(ctx context.Context, dir string, args ...string) (string, error) {
	c := execute(ctx, dir, append([]string{"git", "--no-pager", "--literal-pathspecs"}, args...)...)
	if c.ExitCode != 0 {
		return "", fmt.Errorf("git %q exit %d: %s%s", args, c.ExitCode, c.Stdout, c.Stderr)
	}
	if len(c.Stdout) > 8*visualFileLimit {
		return "", fmt.Errorf("Git output exceeds the 8 MiB visual session limit")
	}
	return c.Stdout, nil
}
func visualPath(root, path string) (string, error) {
	if path == "" || filepath.IsAbs(path) || strings.Contains(path, "\\") || filepath.ToSlash(filepath.Clean(path)) != path || path == ".." || strings.HasPrefix(path, "../") || strings.EqualFold(strings.Split(path, "/")[0], ".git") {
		return "", fmt.Errorf("unsafe repository path %q", path)
	}
	current := root
	for _, part := range strings.Split(path, "/") {
		current = filepath.Join(current, part)
		info, err := os.Lstat(current)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return "", err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return "", fmt.Errorf("symlink path requires an external resolver: %s", path)
		}
	}
	return filepath.Join(root, filepath.FromSlash(path)), nil
}
func visualWorking(root, path string) ([]byte, os.FileMode, bool, error) {
	p, err := visualPath(root, path)
	if err != nil {
		return nil, 0, false, err
	}
	info, err := os.Lstat(p)
	if os.IsNotExist(err) {
		return nil, 0644, false, nil
	}
	if err != nil {
		return nil, 0, false, err
	}
	if !info.Mode().IsRegular() {
		return nil, 0, false, fmt.Errorf("not a regular file: %s", path)
	}
	if info.Size() > visualFileLimit {
		return nil, 0, false, fmt.Errorf("file exceeds 1 MiB: %s", path)
	}
	b, err := os.ReadFile(p)
	return b, info.Mode().Perm(), true, err
}
func visualText(s string) bool { return utf8.ValidString(s) && !strings.ContainsRune(s, 0) }
func visualOperation(ctx context.Context, root string) (string, string, error) {
	var evidence []string
	operation := "working_tree"
	for _, name := range []string{"MERGE_HEAD", "REBASE_HEAD", "CHERRY_PICK_HEAD", "REVERT_HEAD", "rebase-merge/onto", "rebase-merge/msgnum", "rebase-apply/onto", "rebase-apply/next", "sequencer/todo"} {
		p, err := git(ctx, root, "rev-parse", "--git-path", name)
		if err != nil {
			return "", "", err
		}
		if !filepath.IsAbs(p) {
			p = filepath.Join(root, p)
		}
		data, err := os.ReadFile(p)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return "", "", err
		}
		evidence = append(evidence, name+":"+string(data))
		switch {
		case strings.HasPrefix(name, "rebase-") || name == "REBASE_HEAD":
			operation = "rebase"
		case name == "CHERRY_PICK_HEAD":
			operation = "cherry_pick"
		case name == "MERGE_HEAD" && operation == "working_tree":
			operation = "merge"
		case name == "REVERT_HEAD":
			operation = "revert"
		}
	}
	return operation, strings.Join(evidence, "\x00"), nil
}
func captureVisual(ctx context.Context, root, view string, input VisualRequest) (VisualSnapshot, error) {
	s := VisualSnapshot{Worktree: root, View: view, Files: []VisualFile{}}
	var err error
	s.Head, err = git(ctx, root, "rev-parse", "--verify", "HEAD^{commit}")
	if err != nil {
		return s, err
	}
	if view != "conflicts" {
		return s, fmt.Errorf("unsupported panel %q", view)
	}
	opEvidence := ""
	s.Operation, opEvidence, err = visualOperation(ctx, root)
	if err != nil {
		return s, err
	}
	index, err := visualGit(ctx, root, "ls-files", "--stage", "-z")
	if err != nil {
		return s, err
	}
	indexOIDs := map[string]string{}
	for _, record := range strings.Split(index, "\x00") {
		left, path, ok := strings.Cut(record, "\t")
		fields := strings.Fields(left)
		if ok && len(fields) == 3 && fields[2] == "0" {
			indexOIDs[path] = fields[1]
		}
	}
	flags, err := visualGit(ctx, root, "ls-files", "-v", "-z")
	if err != nil {
		return s, err
	}
	for _, entry := range strings.Split(flags, "\x00") {
		if entry != "" && (entry[0] == 'S' || (entry[0] >= 'a' && entry[0] <= 'z')) {
			return s, fmt.Errorf("hidden skip-worktree/assume-unchanged index flags require an external review")
		}
	}
	status, err := visualGit(ctx, root, "status", "--porcelain=v2", "-z", "--untracked-files=all", "--ignore-submodules=none")
	if err != nil {
		return s, err
	}
	allDiff, err := visualGit(ctx, root, "diff", "--no-ext-diff", "--no-textconv", "--no-color", "--binary", "HEAD", "--")
	if err != nil {
		return s, err
	}
	type stage struct{ mode, oid string }
	stages := map[string]map[string]stage{}
	unmerged, err := visualGit(ctx, root, "ls-files", "--unmerged", "-z")
	if err != nil {
		return s, err
	}
	for _, record := range strings.Split(unmerged, "\x00") {
		left, path, ok := strings.Cut(record, "\t")
		if !ok {
			continue
		}
		fields := strings.Fields(left)
		if len(fields) != 3 {
			return s, fmt.Errorf("unrecognized unmerged index record")
		}
		if stages[path] == nil {
			stages[path] = map[string]stage{}
		}
		stages[path][fields[2]] = stage{fields[0], fields[1]}
	}
	names := map[string]bool{}
	for path := range stages {
		names[path] = true
	}
	if len(names) == 0 {
		return s, fmt.Errorf("no unmerged index paths; conflict editing is not needed")
	}
	if len(names) > 100 {
		return s, fmt.Errorf("visual session supports up to 100 changed paths")
	}
	paths := make([]string, 0, len(names))
	for path := range names {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	totalBytes := 0
	for _, path := range paths {
		if !utf8.ValidString(path) {
			return s, fmt.Errorf("non-UTF-8 paths require an external resolver")
		}
		f := VisualFile{Path: path, Editable: true, mode: 0644}
		f.original, f.mode, f.existed, err = visualWorking(root, path)
		f.WorkingHash, f.IndexOID = hash(string(f.original)), indexOIDs[path]
		if err != nil {
			f.Editable = false
			f.Note = err.Error()
		} else if !visualText(string(f.original)) {
			f.Editable = false
			f.Note = "binary or non-UTF-8 file; use an external resolver"
		} else {
			f.Working = string(f.original)
		}
		{
			for _, v := range []struct {
				number string
				dest   *string
				exists *bool
			}{{"1", &f.Base, &f.BaseExists}, {"2", &f.Ours, &f.OursExists}, {"3", &f.Theirs, &f.TheirsExists}} {
				entry, ok := stages[path][v.number]
				if !ok {
					continue
				}
				*v.exists = true
				switch v.number {
				case "1":
					f.BaseOID = entry.oid
				case "2":
					f.OursOID = entry.oid
				case "3":
					f.TheirsOID = entry.oid
				}
				if entry.mode != "100644" && entry.mode != "100755" {
					f.Editable = false
					f.Note = "symlink/submodule conflict requires an external resolver"
					continue
				}
				content, e := visualGit(ctx, root, "cat-file", "blob", entry.oid)
				if e != nil {
					return s, e
				}
				if len(content) > visualFileLimit || !visualText(content) {
					f.Editable = false
					f.Note = "binary, non-UTF-8 or oversized conflict"
					continue
				}
				*v.dest = content
				if !f.existed && (v.number == "2" || (v.number == "3" && !f.OursExists)) {
					if entry.mode == "100755" {
						f.mode = 0755
					} else {
						f.mode = 0644
					}
				}
			}
		}
		f.Mode = uint32(f.mode)
		totalBytes += len(f.original) + len(f.Base) + len(f.Ours) + len(f.Theirs) + len(f.Working)
		if totalBytes > 16*visualFileLimit {
			return s, fmt.Errorf("visual content exceeds the 16 MiB session limit")
		}
		s.Files = append(s.Files, f)
	}
	// Bind all tracked diff/index/operation facts plus visible file bytes. Untracked
	// files are fingerprinted too, so changing an unrelated new file expires a view.
	untracked, err := visualGit(ctx, root, "ls-files", "--others", "--exclude-standard", "-z")
	if err != nil {
		return s, err
	}
	extra := map[string]string{}
	for _, path := range strings.Split(untracked, "\x00") {
		if path == "" {
			continue
		}
		b, _, _, e := visualWorking(root, path)
		if e != nil {
			extra[path] = "unreadable:" + e.Error()
		} else {
			extra[path] = hash(string(b))
		}
	}
	payload, err := json.Marshal(struct {
		Snapshot                       VisualSnapshot
		Index, Status, Diff, Operation string
		Untracked                      map[string]string
	}{s, index, status, allDiff, opEvidence, extra})
	if err != nil {
		return s, err
	}
	s.ID = hash(string(payload))
	return s, nil
}
