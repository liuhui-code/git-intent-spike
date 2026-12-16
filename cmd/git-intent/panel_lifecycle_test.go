package main

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestPanelActivityRenewsIdleLeaseButStatusDoesNot(t *testing.T) {
	root := repoFixture(t)
	m, err := newVisualManager(context.Background(), root, true)
	if err != nil {
		t.Fatal(err)
	}
	defer m.close()
	m.ttl = time.Minute
	s, err := m.openHistory(context.Background(), HistoryRequest{})
	if err != nil {
		t.Fatal(err)
	}
	// Put the original deadline close to now without timing-sensitive sleeps.
	s.mu.Lock()
	s.expires = time.Now().Add(time.Second)
	before := s.expires
	s.mu.Unlock()
	code, _ := viewHTTP(t, s, "POST", "activity", nil, false, s.origin)
	if code != http.StatusForbidden {
		t.Fatal("unauthenticated renewal accepted")
	}
	code, _ = viewHTTP(t, s, "POST", "activity", nil, true, "https://external.invalid")
	if code != http.StatusForbidden {
		t.Fatal("foreign origin renewal accepted")
	}
	code, raw := viewHTTP(t, s, "GET", "status", nil, true, s.origin)
	if code != 200 {
		t.Fatal(code, string(raw))
	}
	s.mu.Lock()
	unchanged := s.expires.Equal(before)
	s.mu.Unlock()
	if !unchanged {
		t.Fatal("passive status extended lease")
	}
	code, raw = viewHTTP(t, s, "POST", "activity", nil, true, s.origin)
	var result VisualResult
	if err := json.Unmarshal(raw, &result); err != nil {
		t.Fatal(err)
	}
	if code != 200 || result.Status != "awaiting_user" {
		t.Fatal(code, string(raw))
	}
	s.mu.Lock()
	extended := s.expires.After(before)
	s.mu.Unlock()
	if !extended {
		t.Fatal("activity did not extend lease")
	}
	// A previously queued timer must respect the renewed deadline.
	s.expire()
	s.mu.Lock()
	status := s.result.Status
	s.expires = time.Now().Add(-time.Second)
	s.mu.Unlock()
	if status != "awaiting_user" {
		t.Fatal("old timer expired active view")
	}
	code, raw = viewHTTP(t, s, "POST", "activity", nil, true, s.origin)
	if err := json.Unmarshal(raw, &result); err != nil {
		t.Fatal(err)
	}
	if code != 200 || result.Status != "expired" || result.RepositoryChanged || result.ContentCurrent {
		t.Fatal("late activity resurrected expired view", string(raw))
	}
	code, raw = viewHTTP(t, s, "GET", "status", nil, true, s.origin)
	if code != 200 || !strings.Contains(string(raw), `"status":"expired"`) {
		t.Fatal("terminal status unavailable", code, string(raw))
	}
}

func TestFirstDetailReturnsOneFileAndFullChangeList(t *testing.T) {
	root := repoFixture(t)
	write(t, root+"/a.txt", "first\n")
	write(t, root+"/b.txt", "second\n")
	mustGit(t, root, "add", "--", "a.txt", "b.txt")
	mustGit(t, root, "commit", "-m", "two files")
	head := mustGit(t, root, "rev-parse", "HEAD")
	d, err := readHistory(context.Background(), root, head, HistoryQuery{Kind: "detail", Commit: head, FirstPath: true})
	if err != nil {
		t.Fatal(err)
	}
	if d.Path != "a.txt" || len(d.Changes) != 2 || d.NewContent != "first\n" || strings.Contains(d.Patch, "second") || len(d.LineAnchors) == 0 {
		t.Fatalf("first detail incomplete: %+v", d)
	}
	d, err = readHistory(context.Background(), root, head, HistoryQuery{Kind: "detail", Commit: head, Path: "b.txt", FirstPath: true})
	if err != nil || d.Path != "b.txt" || d.NewContent != "second\n" {
		t.Fatal("explicit path overridden", d, err)
	}
}
