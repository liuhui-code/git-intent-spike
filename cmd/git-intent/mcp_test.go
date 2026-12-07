package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func decodeVisualTool(t *testing.T, r *mcp.CallToolResult) VisualResult {
	t.Helper()
	if r.IsError {
		t.Fatalf("MCP returned tool error: %v", r.Content)
	}
	b, err := json.Marshal(r.StructuredContent)
	if err != nil {
		t.Fatal(err)
	}
	var out VisualResult
	if err = json.Unmarshal(b, &out); err != nil {
		t.Fatal(err)
	}
	return out
}
func TestMCPVisualToolsDiscoverAndReturnHumanDecision(t *testing.T) {
	_, manager := visualFixture(t, "text")
	server := visualMCPServer(manager)
	client := mcp.NewClient(&mcp.Implementation{Name: "visual-fixture-client", Version: "1"}, nil)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	t1, t2 := mcp.NewInMemoryTransports()
	ss, err := server.Connect(ctx, t1, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer ss.Close()
	cs, err := client.Connect(ctx, t2, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer cs.Close()
	listed, err := cs.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	expected := map[string]bool{"git_resolve_conflicts": false, "git_ui_result": false, "git_open_history": false, "git_open_changes": false}
	for _, tool := range listed.Tools {
		if _, ok := expected[tool.Name]; !ok {
			t.Fatalf("not a visual capability: %s", tool.Name)
		}
		expected[tool.Name] = true
	}
	for name, found := range expected {
		if !found {
			t.Fatal("missing", name)
		}
	}
	var wg sync.WaitGroup
	wg.Add(1)
	var response *mcp.CallToolResult
	var callErr error
	go func() {
		defer wg.Done()
		response, callErr = cs.CallTool(ctx, &mcp.CallToolParams{Name: "git_resolve_conflicts", Arguments: map[string]any{"task_id": "same-ai-task", "prompt": "Choose what I should handle next"}})
	}()
	var session *visualSession
	for i := 0; i < 100; i++ {
		manager.mu.Lock()
		for _, s := range manager.sessions {
			session = s
		}
		manager.mu.Unlock()
		if session != nil {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if session == nil {
		t.Fatal("visual tool did not open a session")
	}
	code, _ := viewHTTP(t, session, "POST", "submit", VisualSubmission{SnapshotID: session.snapshot.ID, Decision: "save", Resolutions: []VisualResolution{{Path: "message.txt", Content: "merged\n"}}, Feedback: "keep the same AI context"}, true, session.origin)
	if code != 200 {
		t.Fatal("human interaction failed")
	}
	wg.Wait()
	if callErr != nil {
		t.Fatal(callErr)
	}
	result := decodeVisualTool(t, response)
	if result.Status != "completed" || result.TaskID != "same-ai-task" || result.UserAction != "saved_not_staged" || len(result.FilesWritten) != 1 || result.Feedback != "keep the same AI context" {
		t.Fatal("MCP did not return the human decision")
	}
	response, err = cs.CallTool(ctx, &mcp.CallToolParams{Name: "git_ui_result", Arguments: map[string]any{"session_id": "not-a-session"}})
	if err != nil || !response.IsError {
		t.Fatal("tool failure did not use MCP isError")
	}
}
func TestMCPPendingAndStaleSavedContent(t *testing.T) {
	root, manager := visualFixture(t, "text")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	t1, t2 := mcp.NewInMemoryTransports()
	server := visualMCPServer(manager)
	ss, err := server.Connect(ctx, t1, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer ss.Close()
	client := mcp.NewClient(&mcp.Implementation{Name: "fixture-client", Version: "1"}, nil)
	cs, err := client.Connect(ctx, t2, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer cs.Close()
	response, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "git_resolve_conflicts", Arguments: map[string]any{"wait_seconds": 0}})
	if err != nil {
		t.Fatal(err)
	}
	result := decodeVisualTool(t, response)
	if result.Status != "awaiting_user" || result.URL == "" {
		t.Fatal("pending tool did not return a continuation handle")
	}
	manager.mu.Lock()
	session := manager.sessions[result.SessionID]
	manager.mu.Unlock()
	if err = session.submit(ctx, VisualSubmission{SnapshotID: session.snapshot.ID, Decision: "save", Resolutions: []VisualResolution{{Path: "message.txt", Content: "merged\n"}}}); err != nil {
		t.Fatal(err)
	}
	write(t, root+"/message.txt", "new after conflict save\n")
	response, err = cs.CallTool(ctx, &mcp.CallToolParams{Name: "git_ui_result", Arguments: map[string]any{"session_id": result.SessionID}})
	if err != nil {
		t.Fatal(err)
	}
	result = decodeVisualTool(t, response)
	if result.Status != "stale" || result.ContentCurrent {
		t.Fatal("MCP propagated stale saved content")
	}
}
func TestMCPStdioHelper(t *testing.T) {
	if os.Getenv("GIT_INTENT_MCP_HELPER") != "1" {
		return
	}
	if err := runMCP(context.Background(), []string{"--no-open"}); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	os.Exit(0)
}
func TestMCPRealStdioHandshake(t *testing.T) {
	root, _ := visualFixture(t, "text")
	other := repoFixture(t)
	var stderr bytes.Buffer
	cmd := exec.Command(os.Args[0], "-test.run=^TestMCPStdioHelper$")
	cmd.Env = append(os.Environ(), "GIT_INTENT_MCP_HELPER=1")
	cmd.Dir = t.TempDir() // MCP startup must work outside any Git repository.
	cmd.Stderr = &stderr
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	client := mcp.NewClient(&mcp.Implementation{Name: "stdio-fixture", Version: "1"}, nil)
	session, err := client.Connect(ctx, &mcp.CommandTransport{Command: cmd}, nil)
	if err != nil {
		t.Fatal(err, stderr.String())
	}
	tools, err := session.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(tools.Tools) != 4 {
		t.Fatal("unexpected tools over real stdio")
	}
	for _, repo := range []string{root, other} {
		response, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "git_open_history", Arguments: map[string]any{"worktree": repo, "wait_seconds": 0}})
		if err != nil {
			t.Fatal(err)
		}
		result := decodeVisualTool(t, response)
		canonical, err := filepath.EvalSymlinks(repo)
		if err != nil {
			t.Fatal(err)
		}
		if result.Worktree != canonical || result.Head != mustGit(t, repo, "rev-parse", "HEAD") || result.Status != "awaiting_user" {
			t.Fatalf("stdio call targeted wrong repository: %+v", result)
		}
	}
	response, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "git_resolve_conflicts", Arguments: map[string]any{"worktree": root, "wait_seconds": 0}})
	if err != nil {
		t.Fatal(err)
	}
	result := decodeVisualTool(t, response)
	if len(result.FileVersions) != 1 || result.FileVersions[0].Path != "message.txt" {
		t.Fatal("dynamic conflict call lost repository scope")
	}
	response, err = session.CallTool(ctx, &mcp.CallToolParams{Name: "git_open_changes", Arguments: map[string]any{"worktree": other, "wait_seconds": 0}})
	if err != nil {
		t.Fatal(err)
	}
	local := decodeVisualTool(t, response)
	if local.View != "changes" || local.Status != "awaiting_user" || local.SnapshotID == "" {
		t.Fatal("local changes tool did not open over stdio")
	}
	if err = session.Close(); err != nil {
		t.Fatal(err)
	}
}
