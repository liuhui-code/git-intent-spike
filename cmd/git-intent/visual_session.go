package main

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

//go:embed visual.html
var visualHTML string

//go:embed panel_lifecycle.js
var panelLifecycleJS string

type VisualComment struct {
	Path string `json:"path"`
	Body string `json:"body"`
}
type VisualResolution struct {
	Path    string `json:"path"`
	Content string `json:"content"`
	Delete  bool   `json:"delete"`
}
type VisualSubmission struct {
	SnapshotID  string             `json:"snapshot_id"`
	Decision    string             `json:"decision"`
	Feedback    string             `json:"feedback"`
	Comments    []VisualComment    `json:"comments"`
	Resolutions []VisualResolution `json:"resolutions"`
}
type VisualResult struct {
	LocalSelection    *LocalSelection      `json:"local_selection,omitempty"`
	SessionID         string               `json:"session_id"`
	TaskID            string               `json:"task_id"`
	View              string               `json:"view"`
	Worktree          string               `json:"worktree"`
	Head              string               `json:"head_commit_oid"`
	FileVersions      []VisualFileVersion  `json:"file_versions"`
	Status            string               `json:"status"`
	UserAction        string               `json:"user_action"`
	SnapshotID        string               `json:"snapshot_id"`
	AfterSnapshotID   string               `json:"after_snapshot_id"`
	ContentCurrent    bool                 `json:"content_current"`
	Selection         *HistorySelection    `json:"selection,omitempty"`
	LineComments      []HistoryLineComment `json:"line_comments,omitempty"`
	LocalLineComments []LocalLineComment   `json:"local_line_comments,omitempty"`
	FilesWritten      []string             `json:"files_written"`
	Comments          []VisualComment      `json:"comments"`
	Feedback          string               `json:"feedback"`
	RepositoryChanged bool                 `json:"repository_changed"`
	IndexChanged      bool                 `json:"index_changed"`
	URL               string               `json:"url,omitempty"`
	ExpiresAt         string               `json:"expires_at"`
	Message           string               `json:"message"`
	RecordPath        string               `json:"record_path"`
}
type VisualFileVersion struct {
	Path        string `json:"path"`
	Base        string `json:"base_blob_oid"`
	Ours        string `json:"ours_blob_oid"`
	Theirs      string `json:"theirs_blob_oid"`
	Index       string `json:"index_blob_oid"`
	WorkingHash string `json:"working_sha256"`
}
type visualManager struct {
	root, common string
	noOpen       bool
	ttl          time.Duration
	mu           sync.Mutex
	sessions     map[string]*visualSession
}
type visualSession struct {
	manager               *visualManager
	common                string
	input                 VisualRequest
	snapshot              VisualSnapshot
	history               *historyState
	token, origin, prefix string
	server                *http.Server
	timer                 *time.Timer
	expires               time.Time
	done                  chan struct{}
	mu                    sync.Mutex
	result                VisualResult
}

func newVisualManager(ctx context.Context, dir string, noOpen bool) (*visualManager, error) {
	m := &visualManager{noOpen: noOpen, ttl: 15 * time.Minute, sessions: map[string]*visualSession{}}
	if dir != "" {
		var err error
		m.root, m.common, err = resolveVisualWorktree(ctx, dir)
		if err != nil {
			return nil, err
		}
	}
	return m, nil
}
func resolveVisualWorktree(ctx context.Context, dir string) (string, string, error) {
	root, err := git(ctx, dir, "rev-parse", "--show-toplevel")
	if err != nil {
		return "", "", err
	}
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		return "", "", err
	}
	common, err := git(ctx, root, "rev-parse", "--path-format=absolute", "--git-common-dir")
	if err != nil {
		return "", "", err
	}
	common, err = filepath.EvalSymlinks(common)
	if err != nil {
		return "", "", err
	}
	return root, common, nil
}
func (m *visualManager) worktree(ctx context.Context, requested string) (string, string, error) {
	if requested == "" {
		requested = m.root
		if requested == "" {
			return "", "", fmt.Errorf("worktree is required: resolve the target repository from the conversation and supply its absolute path")
		}
	}
	if !filepath.IsAbs(requested) {
		return "", "", fmt.Errorf("worktree must be an absolute path")
	}
	root, common, err := resolveVisualWorktree(ctx, requested)
	if err != nil {
		return "", "", err
	}
	if m.common != "" && common != m.common {
		a, aErr := os.Stat(common)
		b, bErr := os.Stat(m.common)
		if aErr != nil || bErr != nil || !os.SameFile(a, b) {
			return "", "", fmt.Errorf("worktree is not in the configured repository")
		}
	}
	return root, common, nil
}
func (m *visualManager) open(ctx context.Context, view string, input VisualRequest) (*visualSession, error) {
	root, common, err := m.worktree(ctx, input.Worktree)
	if err != nil {
		return nil, err
	}
	if _, err = os.Stat(filepath.Join(common, "git-intent-visual", "lock")); err == nil {
		return nil, fmt.Errorf("repository operation is locked; do not open a decision against unknown state")
	} else if !os.IsNotExist(err) {
		return nil, err
	}
	snapshot, err := captureVisual(ctx, root, view, input)
	if err != nil {
		return nil, err
	}
	if len(input.Suggestions) > 100 {
		return nil, fmt.Errorf("too many suggestions")
	}
	suggestionBytes := 0
	byPath := map[string]bool{}
	for i := range snapshot.Files {
		byPath[snapshot.Files[i].Path] = true
	}
	for _, suggestion := range input.Suggestions {
		suggestionBytes += len(suggestion.Content) + len(suggestion.Explanation)
		if suggestionBytes > 4*visualFileLimit {
			return nil, fmt.Errorf("suggestions exceed 4 MiB")
		}
		if view != "conflicts" || !byPath[suggestion.Path] {
			return nil, fmt.Errorf("suggestion must refer to a conflict in this view")
		}
		if len(suggestion.Content) > visualFileLimit || !visualText(suggestion.Content) {
			return nil, fmt.Errorf("invalid suggestion content")
		}
	}
	for i := range snapshot.Files {
		for _, suggestion := range input.Suggestions {
			if suggestion.Path == snapshot.Files[i].Path {
				copy := suggestion
				snapshot.Files[i].Suggestion = &copy
			}
		}
	}
	return m.startSession(ctx, common, snapshot, input, nil)
}
func (m *visualManager) startSession(ctx context.Context, common string, snapshot VisualSnapshot, input VisualRequest, history *historyState) (*visualSession, error) {
	root, view := snapshot.Worktree, snapshot.View
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	sid := id()
	origin := "http://" + listener.Addr().String()
	prefix := "/" + sid + "/"
	token := id() + id()
	gitDir, err := git(ctx, root, "rev-parse", "--absolute-git-dir")
	if err != nil {
		listener.Close()
		return nil, err
	}
	s := &visualSession{manager: m, common: common, input: input, snapshot: snapshot, history: history, token: token, origin: origin, prefix: prefix, done: make(chan struct{})}
	s.result = VisualResult{SessionID: sid, TaskID: input.TaskID, View: view, Worktree: root, Head: snapshot.Head, FileVersions: []VisualFileVersion{}, Status: "awaiting_user", SnapshotID: snapshot.ID, FilesWritten: []string{}, Comments: []VisualComment{}, URL: origin + prefix + "#" + token, ExpiresAt: time.Now().Add(m.ttl).UTC().Format(time.RFC3339Nano), RecordPath: filepath.Join(gitDir, "git-intent-visual", sid, "result.json"), Message: "Waiting for the human in the temporary Git view; do not infer completion"}
	if history != nil {
		s.result.RecordPath = ""
	}
	for _, f := range snapshot.Files {
		s.result.FileVersions = append(s.result.FileVersions, VisualFileVersion{f.Path, f.BaseOID, f.OursOID, f.TheirsOID, f.IndexOID, f.WorkingHash})
	}
	s.server = &http.Server{Handler: http.HandlerFunc(s.handle), ReadHeaderTimeout: 5 * time.Second, IdleTimeout: 30 * time.Second}
	m.mu.Lock()
	m.sessions[sid] = s
	m.mu.Unlock()
	s.mu.Lock()
	s.expires = time.Now().Add(m.ttl)
	s.result.ExpiresAt = s.expires.UTC().Format(time.RFC3339Nano)
	s.timer = time.AfterFunc(m.ttl, s.expire)
	s.mu.Unlock()
	go func() { _ = s.server.Serve(listener) }()
	if !m.noOpen {
		if err = openVisualBrowser(s.result.URL); err != nil {
			s.mu.Lock()
			s.result.Message = "Browser could not be opened automatically; open the supplied local URL: " + err.Error()
			s.mu.Unlock()
		}
	}
	return s, nil
}

// The lease is idle time, not a fixed lifetime. Only explicit browser activity
// renews it; status polling and MCP result reads must not keep abandoned views alive.
func (s *visualSession) expire() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.result.Status != "awaiting_user" {
		return
	}
	if remaining := time.Until(s.expires); remaining > 0 {
		s.timer.Reset(remaining)
		return
	}
	s.expireLocked()
}
func (s *visualSession) expireLocked() {
	s.result.Status = "expired"
	s.result.UserAction = "cancelled"
	s.result.Message = "面板空闲超时，请让原 AI 重新打开；没有自动保存、提交评论或执行 Git 操作。"
	s.completeLocked()
}
func openVisualBrowser(url string) error {
	var args []string
	switch runtime.GOOS {
	case "darwin":
		args = []string{"open", url}
	case "windows":
		args = []string{"rundll32.exe", "url.dll,FileProtocolHandler", url}
	default:
		args = []string{"xdg-open", url}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	c := execute(ctx, ".", args...)
	if c.ExitCode != 0 {
		return fmt.Errorf("browser opener exit %d: %s", c.ExitCode, c.Stderr)
	}
	return nil
}
func (s *visualSession) handle(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self' 'unsafe-inline'; style-src 'self' 'unsafe-inline'; connect-src 'self'; img-src 'self' data:; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
	if r.Host != strings.TrimPrefix(s.origin, "http://") {
		http.Error(w, "invalid host", http.StatusForbidden)
		return
	}
	if r.URL.Path == s.prefix && r.Method == http.MethodGet {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		page := visualHTML
		if s.history != nil {
			page = strings.Replace(historyHTML, "/* GRAPH_LAYOUT */", historyGraphJS, 1)
		}
		page = strings.Replace(page, "/* PANEL_LIFECYCLE */", panelLifecycleJS, 1)
		io.WriteString(w, page)
		return
	}
	if !strings.HasPrefix(r.URL.Path, s.prefix) || r.Header.Get("Authorization") != "Bearer "+s.token {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	if origin := r.Header.Get("Origin"); origin != "" && origin != s.origin {
		http.Error(w, "invalid origin", http.StatusForbidden)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	if r.URL.Path == s.prefix+"status" && r.Method == http.MethodGet || r.URL.Path == s.prefix+"activity" && r.Method == http.MethodPost {
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.result.Status == "awaiting_user" {
			if !time.Now().Before(s.expires) {
				s.expireLocked()
			} else if r.Method == http.MethodPost {
				s.expires = time.Now().Add(s.manager.ttl)
				s.result.ExpiresAt = s.expires.UTC().Format(time.RFC3339Nano)
				s.timer.Reset(s.manager.ttl)
			}
		}
		json.NewEncoder(w).Encode(s.result)
		return
	}
	if s.history != nil {
		s.handleHistory(w, r)
		return
	}
	if r.URL.Path == s.prefix+"api" && r.Method == http.MethodGet {
		s.mu.Lock()
		defer s.mu.Unlock()
		json.NewEncoder(w).Encode(struct {
			Snapshot VisualSnapshot `json:"snapshot"`
			Prompt   string         `json:"prompt"`
			Result   VisualResult   `json:"result"`
		}{s.snapshot, s.input.Prompt, s.result})
		return
	}
	if r.URL.Path != s.prefix+"submit" || r.Method != http.MethodPost {
		http.NotFound(w, r)
		return
	}
	var submission VisualSubmission
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8*visualFileLimit))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&submission); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if decoder.Decode(new(any)) != io.EOF {
		http.Error(w, "expected one submission", http.StatusBadRequest)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	if err := s.submit(ctx, submission); err != nil {
		http.Error(w, err.Error(), http.StatusConflict)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	json.NewEncoder(w).Encode(s.result)
}
func (s *visualSession) persistLocked() error {
	if s.history != nil {
		return nil
	}
	dir := filepath.Dir(s.result.RecordPath)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	copy := s.result
	copy.URL = "" // never persist the temporary access credential
	b, err := json.MarshalIndent(copy, "", "  ")
	if err != nil {
		return err
	}
	file, err := os.CreateTemp(dir, "result-*.tmp")
	if err != nil {
		return err
	}
	name := file.Name()
	defer os.Remove(name)
	if _, err = file.Write(b); err != nil {
		file.Close()
		return err
	}
	if err = file.Sync(); err != nil {
		file.Close()
		return err
	}
	if err = file.Close(); err != nil {
		return err
	}
	return os.Rename(name, s.result.RecordPath)
}
func (s *visualSession) completeLocked() {
	if s.timer != nil {
		s.timer.Stop()
	}
	if err := s.persistLocked(); err != nil {
		s.result.Status = "unknown"
		s.result.Message = "Could not persist human result: " + err.Error()
	}
	// Results retain hashes/OIDs and decisions; release source text when the UI ends.
	s.snapshot.Files = nil
	s.input.Suggestions = nil
	select {
	case <-s.done:
	default:
		close(s.done)
	}
	time.AfterFunc(1500*time.Millisecond, func() { _ = s.server.Close() })
	time.AfterFunc(s.manager.ttl, func() { s.manager.mu.Lock(); delete(s.manager.sessions, s.result.SessionID); s.manager.mu.Unlock() })
}
func (s *visualSession) end(status, message string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.result.Status != "awaiting_user" {
		return
	}
	s.result.Status = status
	s.result.UserAction = "cancelled"
	s.result.Message = message
	s.completeLocked()
}
func (m *visualManager) close() {
	m.mu.Lock()
	list := make([]*visualSession, 0, len(m.sessions))
	for _, s := range m.sessions {
		list = append(list, s)
	}
	m.mu.Unlock()
	for _, s := range list {
		s.end("cancelled", "MCP client disconnected; temporary interaction cancelled")
		_ = s.server.Close()
	}
}
func (s *visualSession) submit(ctx context.Context, input VisualSubmission) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.result.Status != "awaiting_user" {
		return fmt.Errorf("session has already ended")
	}
	if input.Decision == "cancel" {
		s.result.Status = "cancelled"
		s.result.UserAction = "cancelled"
		s.result.Feedback = input.Feedback
		s.result.Message = "Human cancelled; no Git action was performed"
		s.completeLocked()
		return nil
	}
	if input.SnapshotID != s.snapshot.ID {
		return fmt.Errorf("submission does not belong to this content snapshot")
	}
	unlock, err := lockVisual(s.common)
	if err != nil {
		return err
	}
	defer unlock()
	current, err := captureVisual(ctx, s.snapshot.Worktree, s.snapshot.View, s.input)
	if err != nil || current.ID != s.snapshot.ID {
		s.result.Status = "stale"
		s.result.UserAction = "none"
		s.result.Message = "Git content changed while the human was deciding; reopen a fresh view"
		s.completeLocked()
		return fmt.Errorf("view is stale; no writes accepted")
	}
	files := map[string]VisualFile{}
	for _, file := range s.snapshot.Files {
		files[file.Path] = file
	}
	for _, c := range input.Comments {
		if !filesContain(files, c.Path) || strings.TrimSpace(c.Body) == "" || len(c.Body) > 16000 {
			return fmt.Errorf("invalid file comment")
		}
	}
	seen := map[string]bool{}
	if input.Decision != "save" || len(input.Resolutions) == 0 {
		return fmt.Errorf("confirm one or more conflict resolutions before returning")
	}
	for _, resolution := range input.Resolutions {
		f, ok := files[resolution.Path]
		if !ok || !f.Editable || seen[resolution.Path] {
			return fmt.Errorf("invalid or unsupported conflict path")
		}
		seen[resolution.Path] = true
		if !resolution.Delete && (len(resolution.Content) > visualFileLimit || !visualText(resolution.Content)) {
			return fmt.Errorf("invalid resolution text")
		}
		for _, line := range strings.Split(resolution.Content, "\n") {
			if strings.HasPrefix(line, "<<<<<<< ") || strings.HasPrefix(line, ">>>>>>> ") || line == "=======" {
				return fmt.Errorf("resolution still contains conflict markers")
			}
		}
		if _, err := visualPath(s.snapshot.Worktree, resolution.Path); err != nil {
			return err
		}
	}

	s.result.Comments = input.Comments
	if s.result.Comments == nil {
		s.result.Comments = []VisualComment{}
	}
	s.result.Feedback = input.Feedback
	{
		dir := filepath.Dir(s.result.RecordPath)
		if err = os.MkdirAll(filepath.Join(dir, "before"), 0700); err != nil {
			return err
		}
		for _, resolution := range input.Resolutions {
			f := files[resolution.Path]
			if f.existed {
				if err = os.WriteFile(filepath.Join(dir, "before", hash(f.Path)), f.original, 0600); err != nil {
					return err
				}
			}
		}
		for _, resolution := range input.Resolutions {
			f := files[resolution.Path]
			path, e := visualPath(s.snapshot.Worktree, f.Path)
			if e == nil {
				b, _, exists, readErr := visualWorking(s.snapshot.Worktree, f.Path)
				if readErr != nil {
					e = readErr
				} else if exists != f.existed || string(b) != string(f.original) {
					e = fmt.Errorf("file changed during save: %s", f.Path)
				}
			}
			if e == nil {
				if resolution.Delete {
					if f.existed {
						e = os.Remove(path)
					}
				} else {
					e = writeVisualFile(path, []byte(resolution.Content), f.mode)
				}
			}
			if e != nil {
				s.result.Status = "partial"
				s.result.UserAction = "save_failed"
				s.result.RepositoryChanged = len(s.result.FilesWritten) > 0
				s.result.Message = "Stopped after a save failure; inspect files_written and original backups: " + e.Error()
				s.completeLocked()
				return e
			}
			s.result.FilesWritten = append(s.result.FilesWritten, f.Path)
		}
		s.result.RepositoryChanged = true
		s.result.UserAction = "saved_not_staged"
		s.result.Message = "Human results saved to working files only; AI must inspect, stage explicit paths and continue Git if appropriate"
	}

	after, err := captureVisual(ctx, s.snapshot.Worktree, s.snapshot.View, s.input)
	if err != nil {
		s.result.Status = "unknown"
		s.result.Message = "Human action captured but post-save content cannot be checked: " + err.Error()
		s.completeLocked()
		return err
	}
	s.result.AfterSnapshotID = after.ID

	s.result.ContentCurrent = true
	s.result.Status = "completed"
	s.completeLocked()
	return nil
}
func filesContain(files map[string]VisualFile, path string) bool { _, ok := files[path]; return ok }
func writeVisualFile(path string, data []byte, mode os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	file, err := os.CreateTemp(filepath.Dir(path), ".git-intent-merge-*.tmp")
	if err != nil {
		return err
	}
	name := file.Name()
	defer os.Remove(name)
	if err = file.Chmod(mode); err != nil {
		file.Close()
		return err
	}
	if _, err = file.Write(data); err != nil {
		file.Close()
		return err
	}
	if err = file.Sync(); err != nil {
		file.Close()
		return err
	}
	if err = file.Close(); err != nil {
		return err
	}
	return os.Rename(name, path)
}
func (m *visualManager) result(ctx context.Context, sid string, wait int) (VisualResult, error) {
	m.mu.Lock()
	s, ok := m.sessions[sid]
	m.mu.Unlock()
	if !ok {
		return VisualResult{}, fmt.Errorf("unknown visual session")
	}
	if wait < 0 || wait > 1800 {
		return VisualResult{}, fmt.Errorf("wait_seconds must be between 0 and 1800")
	}
	timer := time.NewTimer(time.Duration(wait) * time.Second)
	defer timer.Stop()
	select {
	case <-s.done:
	case <-timer.C:
	case <-ctx.Done():
		return VisualResult{}, ctx.Err()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	result := s.result
	if result.Status == "completed" && s.history != nil && s.history.local != nil && (result.LocalSelection != nil || len(result.LocalLineComments) > 0) {
		current, err := captureLocal(ctx, s.snapshot.Worktree, s.history.local.path)
		if err != nil || current.id != s.history.local.id {
			result.Status = "stale"
			result.ContentCurrent = false
			result.Message = "本地内容在查看返回后变化，请重新打开面板。"
			if err != nil {
				result.Status = "unknown"
				result.Message = "无法重新核验本地内容：" + err.Error()
			}
		}
	}
	if result.Status == "completed" && s.history == nil {
		current, err := captureVisual(ctx, s.snapshot.Worktree, s.snapshot.View, s.input)
		if err != nil || current.ID != result.AfterSnapshotID {
			result.Status = "stale"
			result.ContentCurrent = false
			result.Message = "Git content changed after the human response; keep the response as history and request a fresh decision"
		}
	}
	return result, nil
}
